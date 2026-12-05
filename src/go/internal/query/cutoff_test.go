package query

import (
	"testing"
	"time"

	"github.com/sahil87/tu/internal/fact"
)

func TestStoredDayCutoff(t *testing.T) {
	// The UTC calendar is still on February 29 at this local instant.
	now := time.Date(2024, time.March, 1, 0, 30, 0, 0, time.FixedZone("east", 3*60*60))
	stored := func(date string) fact.Record {
		return fact.Record{Tool: "cc", Machine: "local", Date: date}
	}
	for _, tc := range []struct {
		name    string
		records []fact.Record
		want    string
	}{
		{name: "no history"},
		{name: "invalid history", records: []fact.Record{stored("2024-02-31"), stored("2024-02"), stored("20240228")}},
		{name: "latest matching tool and machine", records: []fact.Record{
			stored("2024-02-28"),
			{Tool: "codex", Machine: "local", Date: "2024-03-01"},
			{Tool: "cc", Machine: "remote", Date: "2024-03-02"},
			stored("2024-02-20"),
			stored("2024-02-30"),
		}, want: "2024-02-27"},
		{name: "future clamped to local calendar", records: []fact.Record{stored("2024-03-02")}, want: "2024-02-29"},
		{name: "year boundary", records: []fact.Record{stored("2024-01-01")}, want: "2023-12-31"},
		{name: "Go zero time is a valid stored day", records: []fact.Record{stored("0001-01-01")}, want: "0000-12-31"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := StoredDayCutoff(tc.records, "cc", "local", now); got != tc.want {
				t.Errorf("StoredDayCutoff = %q, want %q", got, tc.want)
			}
		})
	}
}
