package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sahil87/tu/internal/source/ccusage"
)

// Corpus is an ordered list of fixture alias directories (first hit wins),
// the lookup structure behind the fake ccusage.
type Corpus struct {
	aliases []aliasCorpus
}

type aliasCorpus struct {
	name     string
	dir      string
	manifest *Manifest
}

// Hit is a resolved fixture: the recorded stdout/stderr bytes, the recorded
// exit code, and the "<alias>/<file>" label for the call log.
type Hit struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Matched  string
}

// LoadCorpus reads the manifest of each dir in order. A directory without a
// manifest is skipped (it is not an alias dir); a manifest that exists but
// fails to parse is an error.
func LoadCorpus(dirs []string) (*Corpus, error) {
	c := &Corpus{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		m, err := ReadManifest(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		c.aliases = append(c.aliases, aliasCorpus{name: filepath.Base(dir), dir: dir, manifest: m})
	}
	return c, nil
}

// lookup resolves (source, period, flags) against the corpus in order; flags
// are order-insensitive (sorted inside Key). A manifest entry matches only on
// exact key equality — a miss is deliberately loud in the caller.
func (c *Corpus) lookup(source, period string, flags []string) (Hit, bool) {
	key := Key(source, period, flags)
	for _, a := range c.aliases {
		for _, fx := range a.manifest.Fixtures {
			if Key(fx.Source, fx.Period, fx.Args) != key {
				continue
			}
			hit := Hit{ExitCode: fx.ExitCode, Matched: a.name + "/" + fx.File}
			raw, err := os.ReadFile(filepath.Join(a.dir, filepath.FromSlash(fx.File)))
			if err != nil {
				continue // manifest/file mismatch — try the next alias
			}
			hit.Stdout = raw
			if fx.StderrFile != "" {
				sraw, err := os.ReadFile(filepath.Join(a.dir, filepath.FromSlash(fx.StderrFile)))
				if err != nil {
					continue // stderr sidecar missing — manifest/fixture mismatch, try the next alias
				}
				hit.Stderr = sraw
			}
			return hit, true
		}
	}
	return Hit{}, false
}

// Replay resolves a daily --since request against the base fixture and
// filters its rows. The match still identifies the base fixture for logging.
func (c *Corpus) Replay(source, period string, flags []string) (Hit, bool, error) {
	index := slices.Index(flags, "--since")
	if period != "daily" || index < 0 {
		hit, ok := c.lookup(source, period, flags)
		return hit, ok, nil
	}
	if index+1 >= len(flags) {
		return Hit{}, false, fmt.Errorf("--since requires a YYYYMMDD date")
	}
	since, err := time.Parse("20060102", flags[index+1])
	if err != nil {
		return Hit{}, false, fmt.Errorf("--since requires a YYYYMMDD date, got %q", flags[index+1])
	}
	base := slices.Delete(slices.Clone(flags), index, index+2)
	hit, ok := c.lookup(source, period, base)
	if ok && hit.ExitCode == 0 {
		hit.Stdout, err = filterDailySince(hit.Stdout, since.Format(time.DateOnly))
		if err != nil {
			return hit, true, fmt.Errorf("%s: %w", hit.Matched, err)
		}
	}
	return hit, ok, nil
}

func filterDailySince(raw []byte, since string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') || !json.Valid(raw) {
		return nil, fmt.Errorf("invalid daily fixture JSON object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var field json.RawMessage
		if err := dec.Decode(&field); err != nil {
			return nil, err
		}
		if key != "daily" {
			continue
		}
		filtered, err := dailyRowsSince(field, since)
		if err != nil {
			return nil, err
		}
		if filtered == nil {
			return raw, nil
		}
		// Replace only the array. tu ignores the totals object, which stays
		// verbatim along with all other fields and the retained row tokens.
		end := int(dec.InputOffset())
		out := append(bytes.Clone(raw[:end-len(field)]), filtered...)
		return append(out, raw[end:]...), nil
	}
	return nil, fmt.Errorf("daily fixture has no daily array")
}

func dailyRowsSince(raw []byte, since string) ([]byte, error) {
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, fmt.Errorf("daily fixture has no daily array")
	}
	kept := make([][]byte, 0, len(rows))
	for _, row := range rows {
		var day struct {
			Date string `json:"date"`
		}
		if err := json.Unmarshal(row, &day); err != nil {
			return nil, err
		}
		date := ccusage.NormalizeLabel(day.Date)
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return nil, fmt.Errorf("invalid daily fixture date %q", day.Date)
		}
		if date >= since {
			kept = append(kept, row)
		}
	}
	if len(kept) == len(rows) {
		return nil, nil
	}
	return append(append([]byte{'['}, bytes.Join(kept, []byte{','})...), ']'), nil
}

// Version is the ccusage_version recorded in the first manifest found, for
// the fake's `--version`.
func (c *Corpus) Version() string {
	if len(c.aliases) == 0 {
		return ""
	}
	return c.aliases[0].manifest.CcusageVersion
}
