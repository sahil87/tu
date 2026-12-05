package query

import (
	"time"

	"github.com/sahil87/tu/internal/fact"
)

// StoredDayCutoff returns the ISO day before the latest valid stored day for
// the tool and machine, clamped to the local calendar day of now. An empty
// result means there is no stored history to use as a cutoff.
func StoredDayCutoff(records []fact.Record, tool, machine string, now time.Time) string {
	var latest time.Time
	found := false
	for _, r := range records {
		if r.Tool != tool || r.Machine != machine {
			continue
		}
		if day, err := time.Parse(time.DateOnly, r.Date); err == nil && (!found || day.After(latest)) {
			latest = day
			found = true
		}
	}
	if !found {
		return ""
	}
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if latest.After(today) {
		latest = today
	}
	cutoff := latest.AddDate(0, 0, -1)
	if cutoff.Year() < 0 {
		return ""
	}
	return cutoff.Format(time.DateOnly)
}
