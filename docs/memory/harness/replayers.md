---
type: memory
description: "The harness replayers: fakeccusage fixture matching and daily cutoff emulation, scripted fakegit responses, and the shared call log used by the unconfirmed-fixture gate."
---
# Replayers

**Domain**: harness

## Overview

`src/go/cmd/fakeccusage` and `src/go/cmd/fakegit` are the two replayer binaries `tudiff run` places first on the child `PATH` (built into `bin/harness/` by `just harness-build`); both append to the shared call log via `harness.LogCall`. The per-case environment that configures them is built in [matrix-and-staging](/harness/matrix-and-staging.md).

## Requirements

### Requirement: Fake ccusage
`src/go/cmd/fakeccusage` (built as `bin/harness/ccusage`) is a static binary configured through the environment. `TUDIFF_FIXTURES` is an OS-path-list of alias directories searched in order, first hit wins. An unset or empty value prints `fakeccusage: TUDIFF_FIXTURES not set` and exits 2. For regular `<source> <period> [flags…]` calls the key `(source, period, sorted flags)` matches a manifest entry exactly. The fake replays stdout, stderr, and exit code from the match. A miss prints `fakeccusage: no fixture for argv […]` and exits 2. A sole `--version` or `-v` prints `ccusage <ccusage_version>` from the first manifest and exits 0, or exits 2 when no manifest is found.

For daily `--since YYYYMMDD` calls, `Corpus.Replay` strips the flag and date for base-fixture lookup. For a successful base fixture it compares daily dates after applying the adapter's `ccusage.NormalizeLabel` and keeps rows on or after the cutoff. It preserves retained rows' raw JSON bytes and the other fields, including `totals`. An empty result uses `"daily":[]`, and an unchanged row set returns the original bytes. The log records the actual argv and the base fixture's match. Invalid dates, missing cutoff values, and errors filtering a successful base fixture exit 2 with a diagnostic. ([ccusage-json-shapes](/source/ccusage-json-shapes.md)) (0gma)

#### Scenario: Verbatim replay and loud miss
- **GIVEN** `TUDIFF_FIXTURES=harness/fixtures/<local-capture>:harness/fixtures/_placeholder` (or `_placeholder` alone on a machine without a local capture)
- **WHEN** `bin/harness/ccusage claude daily --json` runs
- **THEN** stdout is byte-identical to the first alias's `claude/daily.json` and the exit code is 0
- **GIVEN** the same environment
- **WHEN** `bin/harness/ccusage kimi weekly --json` runs
- **THEN** the exit code is 2 and stderr starts with `fakeccusage: no fixture for argv`

#### Scenario: Inclusive daily cutoff
- **GIVEN** the Claude placeholder fixture for January 5–7
- **WHEN** `claude daily --json --since 20260106` is replayed
- **THEN** stdout contains the January 6–7 rows, and the call log includes the cutoff argv and `_placeholder/claude/daily.json` match

### Requirement: Fake git
`src/go/cmd/fakegit` (built as `bin/harness/git`) sits first on `PATH` so every git invocation tu makes is intercepted (the shipped binary reaches `git` through `PATH`). It SHALL log every invocation to the shared call log with `tool: "git"`, then answer from `TUDIFF_GIT_SCRIPT` when set: a JSON array of rules `{"match":[…],"stdout":"…","stderr":"…","exit":n}` where `match` is a prefix match on argv after stripping a leading `-C <dir>` pair; the first matching rule wins. With no script or no matching rule it MUST write nothing to stdout or stderr and exit 0. It MUST perform no filesystem or network operations beyond the call log, and MUST accept (not special-case or reject) every argv shape tu issues: `rebase --abort`, `add <user>/`, `status --porcelain <user>/`, `commit -m <msg>`, `pull --rebase origin main`, `push`, `rev-parse --git-dir`, `clone <url> <dir>`.

#### Scenario: Scripted and unscripted responses
- **GIVEN** `TUDIFF_GIT_SCRIPT='[{"match":["status","--porcelain"],"stdout":" M u/x\n","exit":0}]'`
- **WHEN** `git -C /tmp/m status --porcelain u/` runs
- **THEN** stdout is ` M u/x\n`, exit 0, and the call-log line has `argv` equal to `["-C","/tmp/m","status","--porcelain","u/"]`
- **GIVEN** no script
- **WHEN** `git -C /tmp/m pull --rebase origin main` runs
- **THEN** stdout and stderr are empty and exit is 0

### Requirement: Shared call log
Both fakes SHALL append one JSON line per invocation to the file named by `TUDIFF_CALL_LOG` when set (create if absent, append otherwise), via the shared `harness.LogCall`. Line shape: `{"tool":"ccusage"|"git","argv":[…],"cwd":"…","matched":"<alias>/<file>"}` — `matched` is present only for fake-ccusage hits. A missing or unwritable log path MUST NOT change a fake's exit code or output (best-effort, errors swallowed silently — the fake impersonates a tool whose stderr is being compared). The Go side's log feeds the unconfirmed-fixture gate (`UnconfirmedReplays`) and lands in the report as `cases/<id>/go.calls.jsonl` ([differential-harness](/harness/differential-harness.md)).

#### Scenario: Append to existing log
- **GIVEN** `TUDIFF_CALL_LOG=/tmp/x/calls.jsonl` and an existing file with 2 lines
- **WHEN** the fake ccusage is invoked once
- **THEN** the file has 3 lines and the last decodes with `tool == "ccusage"` and a 3-element `argv`

### Requirement: PATH-first placement reaches the shipped binary
The fakes need no staging beyond sitting first on the child's `PATH`: the shipped binary resolves ccusage vendor-first relative to `os.Executable()` and falls back to `PATH` when no vendored copy exists beside it (the dev `bin/tu` has none), and it reaches `git` through `PATH` directly.

## Design Decisions

### Replay a cutoff against the base daily fixture
**Decision**: share adapter date normalization and filter only the raw `daily` array for a cutoff replay.
**Why**: the replay models the inclusive live window while preserving number spellings, row formatting, and base-fixture identity for the confirmation gate. tu reads the daily rows and ignores the original totals.
**Rejected**: ignoring the cutoff, which makes older live rows appear in incremental test cases, or re-encoding kept rows, which alters their bytes.
*Introduced by*: 261205-0gma-incremental-ccusage-fetch-since

### Fakes are separate env-configured Go binaries
**Decision**: `cmd/fakeccusage` and `cmd/fakegit`, built under the impersonated names into `bin/harness/`, configured only by `TUDIFF_*` env vars.
**Why**: Their argv belongs to tu; separate mains read better than an argv[0]-dispatch trick; a static binary placed first on `PATH` impersonates the tool portably, which a shell shim cannot do under `script(1)`.
**Rejected**: Busybox-style single binary dispatching on `os.Args[0]`; shell shims exec'ing `tudiff fake-…`.
*Introduced by*: 260915-r7dh-harness-fixture-capture
