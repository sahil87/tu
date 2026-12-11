# Plan: Add Pi and Popular Agent Sources (`pi`, `amp`, `droid`, `goose`, `kilo`, `qwen`)

**Change**: 261211-klxl-add-pi-popular-agent-sources
**Intake**: `intake.md`

## Requirements

### fact & source: 12-Tool Registry and ccusage Invocations

#### R1: 12-tool ordered registry (`fact.Tools`)
`fact.Tools` (`src/go/internal/fact/tool.go`) SHALL hold 12 `fact.Tool` entries in this exact order:
1. `{Key: "cc", Name: "Claude Code"}`
2. `{Key: "codex", Name: "Codex"}`
3. `{Key: "oc", Name: "OpenCode"}`
4. `{Key: "gemini", Name: "Gemini"}`
5. `{Key: "copilot", Name: "Copilot"}`
6. `{Key: "kimi", Name: "Kimi"}`
7. `{Key: "pi", Name: "Pi"}`
8. `{Key: "amp", Name: "Amp"}`
9. `{Key: "droid", Name: "Droid"}`
10. `{Key: "goose", Name: "Goose"}`
11. `{Key: "kilo", Name: "Kilo"}`
12. `{Key: "qwen", Name: "Qwen"}`

`fact.Lookup(key)` SHALL match all 12 registry keys and return `(Tool{}, false)` for aliases (`co`, `gem`, `cop`, `ki`) and unknown strings.

- **GIVEN** `fact.Tools` iterated in slice order
- **WHEN** `Key` and `Name` are read
- **THEN** they match the 12-entry sequence `cc, codex, oc, gemini, copilot, kimi, pi, amp, droid, goose, kilo, qwen` and `Claude Code, Codex, OpenCode, Gemini, Copilot, Kimi, Pi, Amp, Droid, Goose, Kilo, Qwen` (`tool_test.go` `TestToolsOrderAndShape`, `TestLookup`)

#### R2: Per-agent ccusage invocation map (`ccusage.invocations`)
`invocations` in `src/go/internal/source/ccusage/registry.go` SHALL map each of the 12 `fact.Tool.Key` values to its per-agent `ccusage` subcommand and `labelKey: "date"` (`pi`→`["pi"]`, `amp`→`["amp"]`, `droid`→`["droid"]`, `goose`→`["goose"]`, `kilo`→`["kilo"]`, `qwen`→`["qwen"]`). `FetchAll` SHALL run all 12 tools concurrently and return records and errors in `fact.Tools` order.

- **GIVEN** the 12 registry tools in `fact.Tools`
- **WHEN** `TestInvocationsMatchRegistry` and `FetchAll` run against the placeholder fixtures
- **THEN** the invocation key set equals `fact.Tools` keys, `argv` composes `<subcommand> <period> --json`, and `FetchAll` returns 36 records (12 tools × 3 days) in registry order (`registry_test.go`, `source_test.go`)

### command & toolkit: CLI Grammar, Help Text, Shell Completions, and Skill Bundle

#### R3: Command grammar and help text (`command/parse.go`, `command/request.go`)
`knownSources` in `src/go/internal/command/parse.go` SHALL include `"pi"`, `"amp"`, `"droid"`, `"goose"`, `"kilo"`, and `"qwen"`. `sourceAliases` SHALL remain `{"co": "codex", "gem": "gemini", "cop": "copilot", "ki": "kimi"}` with no aliases added for the 6 new tools. `FullHelp` in `src/go/internal/command/request.go` SHALL list:
`Sources: cc (Claude Code), codex/co (Codex), oc (OpenCode), gemini/gem (Gemini), copilot/cop (Copilot), kimi/ki (Kimi), pi (Pi), amp (Amp), droid (Droid), goose (Goose), kilo (Kilo), qwen (Qwen), all (default)`

- **GIVEN** invocations `tu pi`, `tu amp dh`, `tu droid m`, `tu goose`, `tu kilo`, `tu qwen -j`
- **WHEN** `command.Parse` runs
- **THEN** `Request.Source` is set to the respective tool key without error (`parse_test.go`)

#### R4: Shell completions and skill bundle (`toolkit/completions/*`, `docs/site/skill.md`, `toolkit/skill.md`)
`tu.bash`, `tu.zsh`, and `tu.fish` under `src/go/internal/toolkit/completions/` SHALL include `pi`, `amp`, `droid`, `goose`, `kilo`, and `qwen` in the source completion list (`tu.fish` with their display names as descriptions). `docs/site/skill.md` and the embedded copy `src/go/internal/toolkit/skill.md` SHALL document all 12 sources and remain byte-identical.

- **GIVEN** `tu shell-init bash|zsh|fish` and `just _go-skill-guard`
- **WHEN** `shellinit_test.go` and `skill_test.go` run
- **THEN** all completion scripts contain the 12 source keys (and 4 aliases) and `docs/site/skill.md` matches `src/go/internal/toolkit/skill.md` byte-for-byte

### harness & docs: Placeholder Corpus, Golden Files, and Specifications

#### R5: Placeholder corpus, unit goldens, and differential harness goldens (`harness/*`, `src/go/**`)
`harness.DefaultSources` (`src/go/internal/harness/capture.go`) SHALL list all 12 `ccusage` subcommands in registry order: `claude, codex, opencode, gemini, copilot, kimi, pi, amp, droid, goose, kilo, qwen`. `harness/fixtures/_placeholder/confirmed.json` SHALL record confirmation entries for the 6 new sources, and `tudiff placeholder` SHALL generate their `<source>/daily.json` fixtures and updated `manifest.json`. All unit test golden files (`src/go/internal/render/.../testdata/*.golden`), unit/e2e tests (`run_test.go`, `e2e_test.go`, `syncfetch_test.go`), and differential harness goldens (`harness/golden/` via `tudiff run --update` and `tudiff live --update`) SHALL reflect the 12-tool registry and pass with 0 unexpected diffs and 0 unconfirmed replays.

- **GIVEN** the updated 12-tool registry, placeholder corpus, and refreshed goldens
- **WHEN** `just go-lint`, `just go-test`, `just go-diff --placeholder`, and `just go-live` run
- **THEN** all four gates exit 0 with 454 green matrix cases and 9 green live steps

#### R6: Specifications and site workflows (`docs/specs/usage.md`, `docs/specs/layouts.md`, `docs/site/workflows.md`)
`docs/specs/usage.md`, `docs/specs/layouts.md`, and `docs/site/workflows.md` SHALL be updated to reflect the 12-tool registry, the updated `Sources:` help line, and the 12-tool JSON/CSV/table examples where all registry tools are enumerated.

- **GIVEN** `docs/specs/usage.md`, `docs/specs/layouts.md`, and `docs/site/workflows.md`
- **WHEN** inspected against the 12-tool registry and `FullHelp`
- **THEN** the source tables, registry order lists, help mockups, and all-tools CSV/JSON shapes include `pi`, `amp`, `droid`, `goose`, `kilo`, and `qwen`

### Non-Goals

- Adding short aliases for `pi`, `amp`, `droid`, `goose`, `kilo`, or `qwen` — the keys are already 2–5 characters.
- Changing the 4-color stacked bar palette in `render/ansi` — it colors the first 4 visible tools in the window (`green`, `magenta`, `blue`, `cyan`).

### Design Decisions

#### Append 6 tools in order after Kimi with no new aliases
**Decision**: Append `pi`, `amp`, `droid`, `goose`, `kilo`, `qwen` after `kimi` in `fact.Tools`, map each to its matching `ccusage` subcommand with `labelKey: "date"`, and add no short aliases in `sourceAliases`.
**Why**: Preserves Output Stability for existing columns (`cc` through `kimi` keep positions 1–6), covers `pi` (`pi-coding-agent` including Google Vertex sessions) plus the five major coding CLIs supported by vendored `ccusage` 20.1.2, and avoids unnecessary 2-letter alias clutter when the tool keys are already short.
**Rejected**: Adding all 9 remaining `ccusage` subcommands including niche ones (`codebuff`, `hermes`, `openclaw`) which would add 3 more concurrent Node process spawns on every cold fetch; reordering existing tools alphabetically (breaks Output Stability).
*Introduced by*: 261211-klxl-add-pi-popular-agent-sources

## Tasks

### Phase 1: Core Registry, Adapter, Grammar & Toolkit

- [x] T001 Update `src/go/internal/fact/tool.go`, `src/go/internal/fact/fact.go`, `src/go/internal/fact/tool_test.go`, `src/go/internal/source/ccusage/registry.go`, `src/go/internal/source/ccusage/registry_test.go`, and `src/go/internal/source/ccusage/source_test.go` to add `pi`, `amp`, `droid`, `goose`, `kilo`, `qwen` to `fact.Tools` and `ccusage.invocations` <!-- R1 -->
- [x] T002 Update `src/go/internal/command/parse.go`, `src/go/internal/command/parse_test.go`, `src/go/internal/command/request.go`, `src/go/internal/toolkit/completions/tu.bash`, `src/go/internal/toolkit/completions/tu.zsh`, `src/go/internal/toolkit/completions/tu.fish`, `src/go/internal/toolkit/shellinit_test.go`, `docs/site/skill.md`, and `src/go/internal/toolkit/skill.md` for the 12 sources <!-- R3 -->

### Phase 2: Harness Corpus, Unit Tests & Golden Refresh

- [x] T003 Update `src/go/internal/harness/capture.go` and `harness/fixtures/_placeholder/confirmed.json`, run `tudiff placeholder` to generate placeholder fixtures and `manifest.json` for all 12 sources, and update `src/go/internal/command/run_test.go`, `src/go/cmd/tu/e2e_test.go`, `src/go/cmd/tu/syncfetch_test.go`, and `src/go/internal/render/...` tests + golden files (`-update`) <!-- R5 -->
- [x] T004 Rebuild `bin/tu` and `bin/harness/*`, run `bin/harness/tudiff run --update` and `bin/harness/tudiff live --update` to refresh `harness/golden/`, and verify `just go-lint`, `just go-test`, `just go-diff --placeholder`, and `just go-live` all pass <!-- R5 -->

### Phase 3: Documentation & Specifications

- [x] T005 Update `docs/specs/usage.md`, `docs/specs/layouts.md`, and `docs/site/workflows.md` for the 12-tool registry <!-- R6 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `fact.Tools` contains all 12 tools in order (`cc, codex, oc, gemini, copilot, kimi, pi, amp, droid, goose, kilo, qwen`) and `fact.Lookup` resolves each key <!-- review: verified `tool.go:15-28` (12 entries); `TestToolsOrderAndShape`/`TestLookup` pass -->
- [x] A-002 R2: `ccusage.invocations` maps all 12 tool keys to their per-agent `ccusage` subcommands with `labelKey: "date"` <!-- review: verified `registry.go:19-32`; `TestInvocationMetadata` + key-set test pass -->
- [x] A-003 R3: `command.Parse` accepts `pi`, `amp`, `droid`, `goose`, `kilo`, `qwen` as source positionals and `command.FullHelp` lists all 12 sources <!-- review: verified `parse.go:35-41`, `request.go:91`; `TestParseValid` covers all 6 tokens -->
- [x] A-004 R4: Bash, Zsh, and Fish completions include the 6 new sources and `docs/site/skill.md` matches `src/go/internal/toolkit/skill.md` <!-- review: verified bash/zsh/fish source lists; `cmp -s` skill guard passes (go-build) -->
- [x] A-005 R5: `harness/fixtures/_placeholder/` holds confirmed daily fixtures for all 12 sources and `harness/golden/` is refreshed and green <!-- review: 6 new `<source>/daily.json` + ledger entries; `just go-diff --placeholder` 454/454 green, `just go-live` 9/9 green -->
- [x] A-006 R6: `docs/specs/usage.md`, `docs/specs/layouts.md`, and `docs/site/workflows.md` document the 12 tools <!-- review: verified source tables, registry order, help mockup, JSON/CSV shapes in all three docs -->

### Behavioral Correctness

- [x] A-007 R2: `FetchAll` fetches all 12 tools concurrently and returns records and errors in `fact.Tools` slice order <!-- review: `TestFetchAllDaily` asserts 36 records in `fact.Tools[i/3]` order; `syncfetch_test` asserts registry order -->
- [x] A-008 R3: `sourceAliases` remains unchanged (`co`, `gem`, `cop`, `ki`) and `fact.Lookup` rejects aliases <!-- review: `sourceAliases` unchanged at `parse.go:32`; `TestLookup` rejects aliases -->

### Scenario Coverage

- [x] A-009 R1: `go test ./internal/fact/... ./internal/source/... ./internal/command/... ./internal/toolkit/...` passes <!-- review: `just go-test` all packages ok -->
- [x] A-010 R5: `just go-lint`, `just go-test`, `just go-diff --placeholder`, and `just go-live` all exit 0 <!-- review: go-lint, go-test, go-diff --placeholder (454 green), go-live (9 green) all exit 0 -->

### Edge Cases & Error Handling

- [x] A-011 R5: `TestCorpus` passes with zero unconfirmed placeholder fixtures and matching SHA-256 sums in `harness/fixtures/_placeholder/manifest.json` <!-- review: `TestCorpus` passes; 0 unconfirmed replays reported by tudiff -->

### Code Quality

- [x] A-012 Pattern consistency: New code follows naming and structural patterns of surrounding code (`gofmt`-clean and `go vet`-clean) <!-- review: gofmt/vet clean; additions mirror existing registry/alias/completion patterns -->
- [x] A-013 No unnecessary duplication: Existing registry, adapter, and placeholder mechanisms are reused without new abstractions <!-- review: pure data-table additions; no new abstractions -->
- [x] A-014 Pure middle stages: `query`, `view`, and `render` remain pure and free of I/O or global state <!-- review: no changes to `query`/`view`/`render` non-test code -->
- [x] A-015 No I/O in init: No `init()` or package-level initializer performs I/O, exec, or network access <!-- review: only compile-time table literals added -->

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Deferred Findings

- scope — `README.md:63` — README `Sources:` line still lists only the original six tools (and the line-24 screenshot alt text names six); the Toolkit Standards require README to be checked when the CLI surface changes, but README is not in R6's scope

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Append `pi`, `amp`, `droid`, `goose`, `kilo`, `qwen` in that exact order after `kimi` in `fact.Tools` with display names `Pi`, `Amp`, `Droid`, `Goose`, `Kilo`, `Qwen` and no new aliases | Confirmed by user in discussion prior to `/fab-proceed` | S:95 R:90 A:95 D:95 |
| 2 | Certain | Record live confirmation entries in `harness/fixtures/_placeholder/confirmed.json` with `ccusage_version: "20.1.2"` and date `"2026-12-11"` on this machine | Live-probed all 6 subcommands against vendored `ccusage` 20.1.2 during `/fab-discuss` | S:90 R:90 A:95 D:95 |

2 assumptions (2 certain, 0 confident, 0 tentative).
