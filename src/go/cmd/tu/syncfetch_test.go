package main

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sahil87/tu/internal/fact"
	"github.com/sahil87/tu/internal/source"
)

func TestCoveredSyncWindow(t *testing.T) {
	jan5 := []string{"--since", "20260105"}
	jan6 := []string{"--since", "20260106"}
	for _, tc := range []struct {
		name               string
		fetched, requested []string
		since              string
		covered            bool
	}{
		{"same window", jan5, jan5, "", true},
		{"full history covers cutoff", nil, jan6, "2026-01-06", true},
		{"advanced cutoff", jan5, jan6, "2026-01-06", true},
		{"earlier cutoff after pull", jan6, jan5, "", false},
		{"removed cutoff after pull", jan6, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			since, ok := coveredSyncWindow(tc.fetched, tc.requested)
			if since != tc.since || ok != tc.covered {
				t.Errorf("coveredSyncWindow = %q, %t, want %q, %t", since, ok, tc.since, tc.covered)
			}
		})
	}
}

type syncFallbackFetcher func(context.Context, fact.Tool, string, []string, bool) ([]fact.Record, *source.Error)

func (f syncFallbackFetcher) Fetch(ctx context.Context, tool fact.Tool, period string, args []string, fresh bool) ([]fact.Record, *source.Error) {
	return f(ctx, tool, period, args, fresh)
}

func (syncFallbackFetcher) FetchAll(context.Context, string, map[string][]string, bool) ([]fact.Record, []*source.Error) {
	panic("unexpected live FetchAll during sync reuse")
}

func TestSyncDisplayFetchAllOverlapsUncoveredTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	cutoff := []string{"--since", "20260106"}
	requested := map[string][]string{
		"cc": cutoff, "gemini": cutoff, "oc": {"--since", "20260105"},
	}
	reusedRecord := fact.Record{Tool: "cc", Date: "2026-01-07"}
	reusedWarning := &source.Error{Tool: "gemini", Kind: source.KindExec}
	liveWarning := &source.Error{Tool: "oc", Kind: source.KindExec}

	const wantFallbacks = 10
	var started atomic.Int32
	ready := make(chan struct{})
	display := syncDisplaySource{
		argsByTool: map[string][]string{
			"cc": cutoff, "codex": cutoff, "oc": cutoff,
			"gemini": cutoff, "copilot": cutoff, "kimi": cutoff,
			"pi": cutoff, "amp": cutoff, "droid": cutoff,
			"goose": cutoff, "kilo": cutoff, "qwen": cutoff,
		},
		records:  []fact.Record{reusedRecord},
		warnings: []*source.Error{reusedWarning},
		live: syncFallbackFetcher(func(ctx context.Context, tool fact.Tool, period string, args []string, fresh bool) ([]fact.Record, *source.Error) {
			if tool.Key == "cc" || tool.Key == "gemini" || period != source.PeriodDaily || fresh || !slices.Equal(args, requested[tool.Key]) {
				t.Errorf("unexpected live fetch for %s: period=%s args=%v fresh=%t", tool.Key, period, args, fresh)
			}
			if started.Add(1) == wantFallbacks {
				close(ready)
			}
			// A serial fallback cannot reach the barrier before the deadline.
			select {
			case <-ready:
			case <-ctx.Done():
				return nil, &source.Error{Tool: tool.Key, Kind: source.KindTimeout}
			}
			if tool.Key == liveWarning.Tool {
				return nil, liveWarning
			}
			return []fact.Record{{Tool: tool.Key, Date: "2026-01-05"}}, nil
		}),
	}

	records, warnings := display.FetchAll(ctx, source.PeriodDaily, requested, false)
	wantRecords := []fact.Record{
		reusedRecord,
		{Tool: "codex", Date: "2026-01-05"},
		{Tool: "copilot", Date: "2026-01-05"},
		{Tool: "kimi", Date: "2026-01-05"},
		{Tool: "pi", Date: "2026-01-05"},
		{Tool: "amp", Date: "2026-01-05"},
		{Tool: "droid", Date: "2026-01-05"},
		{Tool: "goose", Date: "2026-01-05"},
		{Tool: "kilo", Date: "2026-01-05"},
		{Tool: "qwen", Date: "2026-01-05"},
	}
	if !slices.Equal(records, wantRecords) {
		t.Errorf("records = %v, want %v in registry order", records, wantRecords)
	}
	if want := []*source.Error{liveWarning, reusedWarning}; !slices.Equal(warnings, want) {
		t.Errorf("warnings = %v, want %v in registry order", warnings, want)
	}
	if n := started.Load(); n != wantFallbacks {
		t.Errorf("started %d live fetches, want %d", n, wantFallbacks)
	}
}
