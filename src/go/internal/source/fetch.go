package source

import (
	"strings"
	"sync"
	"time"

	"github.com/sahil87/tu/internal/fact"
)

// PeriodDaily is the one period every adapter is asked for: tu fetches daily
// records only and rolls up client-side (query.RollUp).
const PeriodDaily = "daily"

// DefaultTimeout is the per-invocation deadline the command edge puts on the
// context it hands to a Fetcher. Adapters impose no deadline of their own;
// they honor the given context only.
const DefaultTimeout = 120 * time.Second

// FetchAll runs one fetch per registry tool concurrently and waits for all
// of them. Records and warnings are returned in registry order.
func FetchAll(fetch func(fact.Tool) ([]fact.Record, *Error)) ([]fact.Record, []*Error) {
	type result struct {
		records []fact.Record
		warning *Error
	}
	results := make([]result, len(fact.Tools))

	var wg sync.WaitGroup
	for i, tool := range fact.Tools {
		wg.Go(func() {
			results[i].records, results[i].warning = fetch(tool)
		})
	}
	wg.Wait()

	var records []fact.Record
	var warnings []*Error
	for _, result := range results {
		records = append(records, result.records...)
		if result.warning != nil {
			warnings = append(warnings, result.warning)
		}
	}
	return records, warnings
}

// SinceArgs converts an ISO day cutoff to the compact ccusage argv date.
func SinceArgs(cutoff string) []string {
	if cutoff == "" {
		return nil
	}
	return []string{"--since", strings.ReplaceAll(cutoff, "-", "")}
}
