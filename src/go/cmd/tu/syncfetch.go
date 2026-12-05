package main

import (
	"context"
	"slices"
	"time"

	"github.com/sahil87/tu/internal/command"
	"github.com/sahil87/tu/internal/fact"
	"github.com/sahil87/tu/internal/query"
	"github.com/sahil87/tu/internal/source"
)

// syncFetch records the daily fetch FullSync makes so the one-shot display
// can reuse it after the writes and git sync.
type syncFetch struct {
	display syncDisplaySource
}

func (s *syncFetch) FetchAll(ctx context.Context, period string, argsByTool map[string][]string, fresh bool) ([]fact.Record, []*source.Error) {
	s.display.argsByTool = argsByTool
	s.display.records, s.display.warnings = s.display.live.FetchAll(ctx, period, argsByTool, fresh)
	return s.display.records, s.display.warnings
}

type syncDisplaySource struct {
	live       command.Fetcher
	argsByTool map[string][]string
	records    []fact.Record
	warnings   []*source.Error
}

func (s syncDisplaySource) Fetch(ctx context.Context, tool fact.Tool, period string, args []string, fresh bool) ([]fact.Record, *source.Error) {
	if !fresh && period == source.PeriodDaily {
		if since, covered := coveredSyncWindow(s.argsByTool[tool.Key], args); covered {
			for _, warning := range s.warnings {
				if warning.Tool == tool.Key {
					return nil, warning
				}
			}
			records := query.ByTool(s.records, tool.Key)
			if since != "" {
				records = query.Window(records, since, "")
			}
			return records, nil
		}
	}
	return s.live.Fetch(ctx, tool, period, args, fresh)
}

func (s syncDisplaySource) FetchAll(ctx context.Context, period string, argsByTool map[string][]string, fresh bool) ([]fact.Record, []*source.Error) {
	if fresh || period != source.PeriodDaily {
		return s.live.FetchAll(ctx, period, argsByTool, fresh)
	}
	return source.FetchAll(func(tool fact.Tool) ([]fact.Record, *source.Error) {
		return s.Fetch(ctx, tool, period, argsByTool[tool.Key], false)
	})
}

// coveredSyncWindow returns the ISO lower bound to apply to reused records.
// If the repo changed during the pull and the requested window grew, the
// display fetches the affected tool with the new args.
func coveredSyncWindow(fetched, requested []string) (string, bool) {
	if slices.Equal(fetched, requested) {
		return "", true
	}
	if len(requested) != 2 || requested[0] != "--since" {
		return "", false
	}
	if len(fetched) != 0 && (len(fetched) != 2 || fetched[0] != "--since" || fetched[1] > requested[1]) {
		return "", false
	}
	since, err := time.Parse("20060102", requested[1])
	if err != nil {
		return "", false
	}
	return since.Format(time.DateOnly), true
}
