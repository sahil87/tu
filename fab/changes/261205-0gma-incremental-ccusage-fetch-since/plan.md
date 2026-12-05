# Plan: Incremental ccusage Fetch (`--since` cutoff, ccusage 20.1.2, telemetry off)

**Change**: 261205-0gma-incremental-ccusage-fetch-since
**Intake**: [intake.md](intake.md)

## Requirements

### Build: Vendored ccusage and fixture provenance

#### R1: ccusage 20.1.2
The packaged binary and generated placeholder manifest MUST pin ccusage 20.1.2. The corpus MUST be regenerated through the placeholder generator with its existing human confirmation provenance and content hashes verified.

- **GIVEN** the six placeholder fixtures and their confirmation ledger
- **WHEN** the corpus is regenerated
- **THEN** it declares 20.1.2 and every fixture hash and recorded confirmation matches its input

### Source: Fetch behavior

#### R2: Telemetry opt-out
Every shipped ccusage invocation MUST override the inherited `CCUSAGE_TELEMETRY_DISABLED` to `1`. Capture MUST apply the same override to the version probe and fixture invocations.

- **GIVEN** a parent environment with `CCUSAGE_TELEMETRY_DISABLED=0`
- **WHEN** tu runs ccusage or tudiff captures a fixture
- **THEN** the child sees `1` and continues to inherit other environment variables

#### R3: Per-tool cutoff
The cutoff MUST be the latest valid ISO day for the selected tool and machine, clamped to the supplied clock's local calendar day, minus one calendar day. Empty or unreadable history and histories with no valid date MUST yield a full fetch. The ccusage argv MUST encode a present cutoff as `--since YYYYMMDD`.

- **GIVEN** Claude Code's own latest day is December 3, Codex has only other-machine records, and today is December 5
- **WHEN** the arguments are computed
- **THEN** Claude Code receives `--since 20261202` and Codex receives no cutoff

#### R4: Per-tool fetch arguments
The all-tools fetch seam MUST accept arguments keyed by tool, with nil and missing keys producing the existing argv. Concurrent fetches MUST continue to return records and warnings in registry order.

- **GIVEN** all tools are fetched with arguments for Claude Code and Codex
- **WHEN** the adapter starts its children
- **THEN** each receives its own arguments and the remaining four receive the base argv

#### R5: Bounded fetch cache
The cache MUST remove superseded argument-key entries for a tool and period after a successful write, best effort. Other tools and periods, the 60-second TTL, and the envelope check retain their behavior.

- **GIVEN** a prior date-bearing key for daily Claude Code and a cached Codex result
- **WHEN** a later Claude Code cutoff is cached
- **THEN** the superseded entry is gone and both the new entry and Codex entry are readable

### Command and sync: Store-backed fetches

#### R6: Incremental own-user data commands
Multi-mode own-user requests MUST read stored records before fetching, derive each cutoff, and keep the write-then-read and never-shrink merge behavior. The merge MUST retain old days, preserve same-data JSON summation and machine grouping order, and keep other machines in walk order. Explicit `--fresh` or `-f` MUST bypass both the cache and cutoff. Watch MUST bypass the cache on each poll while retaining the cutoff unless the request explicitly asked for `--fresh`. Single-mode and repo-only paths keep their fetch behavior.

- **GIVEN** a warm multi-mode store and a watch request for Claude Code
- **WHEN** two polls run
- **THEN** both invoke ccusage with a cutoff and the resulting history includes stored days older than the cutoff
- **WHEN** the same watch request specifies `--fresh`
- **THEN** both polls invoke ccusage with the full-history argv

#### R7: Incremental sync
Live and dry-run `FullSync` MUST use the same per-tool cutoff and apply decisions only to fetched rows. Dry run MUST remain read-only, and live sync MUST retain its writer, warnings, and git behavior.

- **GIVEN** a store caught up through January 7 and an older January 5 fixture row
- **WHEN** `tu sync --dry-run` runs
- **THEN** the report skips January 5, the stored file stays byte-identical, and the only git call inspects status

### Harness: Replay and differential verification

#### R8: Faithful cutoff replay
The fake ccusage MUST remove a daily `--since YYYYMMDD` argument for base-fixture lookup, filter rows inclusively by date, and preserve surviving row bytes. It MUST log the actual argv and matched base fixture. Without a cutoff it MUST still replay fixture bytes verbatim.

- **GIVEN** an unconfirmed daily fixture with a date on either side of the cutoff
- **WHEN** the fake is invoked with the cutoff
- **THEN** it returns only qualifying rows and the log still identifies the unconfirmed base fixture

#### R9: Verified release surfaces
The lint, Go tests, and differential run and live lanes MUST pass. Every changed golden MUST be attributable to an intake-approved behavior change, with its case and reason recorded in this plan and the apply result.

- **GIVEN** the updated binary and committed replay inputs
- **WHEN** the full matrix and live lanes are compared
- **THEN** every unchanged output and metrics tree agrees with its committed golden and every updated case has a documented reason

## Tasks

### Phase 1: Setup

- [x] T001 Bump `CCUSAGE_VERSION` and `src/go/internal/harness/placeholder.go`, regenerate `harness/fixtures/_placeholder/manifest.json` through tudiff, and verify the corpus and provenance tests. <!-- R1 -->
- [x] T002 Set and test the child environment in `src/go/internal/source/ccusage/exec.go`, `src/go/internal/source/ccusage/source_test.go`, and `src/go/internal/harness/capture{,_test}.go`. Confirm the shipped ccusage exec sites by search. <!-- R2 -->

### Phase 2: Core Implementation

- [x] T003 Implement and test the shared pure cutoff in `src/go/internal/query/cutoff{,_test}.go` and the ccusage date argument in `src/go/internal/source/fetch.go`. <!-- R3 -->
- [x] T004 Update `src/go/internal/source/ccusage/source{,_test}.go`, the consumer interfaces in `src/go/internal/command/run.go` and `src/go/internal/sync/flow.go`, and sibling test doubles to accept per-tool arguments. Keep the edge assertions in `src/go/cmd/tu/main.go` compiling. <!-- R4 -->
- [x] T005 Bound argument-key cache entries in `src/go/internal/source/cache/cache{,_test}.go`. <!-- R5 --> <!-- rework: cache.Put must publish the replacement envelope atomically (temp file in Dir + rename) before pruning siblings; a failed refresh of an existing key must leave the prior entry readable (A-017) --> <!-- rework: cycle 3 — prune a sibling only when its name is exactly what Key.Filename can produce for this tool+period: the 16 characters between the prefix and ".json" must be lowercase hexadecimal; a file such as cc-daily-preserved-backup.json must survive -->
- [x] T006 Wire store-backed fetching and merge order in `src/go/internal/command/run{,_test}.go` and separate the watch cache bypass in `src/go/cmd/tu/main.go` and `src/go/cmd/tu/e2e_test.go`. <!-- R6 --> <!-- rework: own-machine merged records must be ordered by ascending ISO date on EVERY path (cutoff or not, fresh or not) so identical daily records give byte-identical --json output with and without --fresh, independent of which days ccusage still has transcripts for (A-010) -->
- [x] T007 Apply the cutoff in `src/go/internal/sync/flow{,_test}.go` and verify sync and dry-run integration in `src/go/cmd/tu/e2e_test.go`. <!-- R7 -->

### Phase 3: Integration & Edge Cases

- [x] T008 Implement and test cutoff-aware lookup in `src/go/internal/harness/replay{,_test}.go` and wire it into `src/go/cmd/fakeccusage/main{,_test}.go`. <!-- R8 --> <!-- rework: the --since row filter must apply the adapter's daily label normalization (normalize.go) when comparing dates, keeping retained rows' original bytes (A-008, A-020) -->
- [x] T009 Verify cutoff and fresh coverage in `harness/matrix.json` and the `src/go/cmd/tu/e2e_test.go` argv assertions. Compare `harness/golden/` with the new binary, regenerate only justified cases, record the results below, and run all gates from `justfile`. <!-- R9 --> <!-- rework: re-run all gates after the rework; list and explain any golden that changes --> <!-- rework: cycle 2 — re-run all gates --> <!-- rework: cycle 3 — re-run all gates; the apply-result summary must name every golden changed across ALL cycles with its reason (R9) -->
- [x] T010 After `--sync`, the immediate non-fresh display in `src/go/cmd/tu/main.go` reuses the sync's successful per-tool fetch results (and replays its per-tool errors so stderr bytes are unchanged) instead of launching ccusage again when the writes advanced the cutoff; explicit `--fresh` and watch polls still fetch. Cover with a test asserting six ccusage launches, not twelve, for a `--sync` run whose writes advance the cutoff. <!-- R6 R7 --> <!-- rework: review should-fix — sync followed by display launched 12 ccusage processes for six tools --> <!-- rework: cycle 2 — syncDisplaySource.FetchAll must run uncovered (fallback) per-tool fetches concurrently, collecting records and warnings in registry order, while still reusing covered tools; serial fallbacks share one deadline and can drop later tools -->

## Execution Order

T008 MUST land before running the replay-dependent tests for T004, T006, and T007. The pure cutoff, fetch interface, and cache changes precede the command and sync wiring.

## Acceptance

### Functional Completeness

- [x] A-001 R1: The release pin and generated placeholder manifest use 20.1.2 with valid fixture hashes and confirmation provenance.
- [x] A-002 R2: The shipped adapter and capture paths override the child telemetry value.
- [x] A-003 R3: Both callers share the same per-tool, per-machine cutoff and compact argv date.
- [x] A-004 R4: Per-tool arguments reach the correct process and result ordering stays in registry order.
- [x] A-005 R5: Cache file growth is bounded per tool and period.
- [x] A-006 R6: Multi-mode data combines stored and live rows and distinguishes explicit fresh from watch cache bypass.
- [x] A-007 R7: Live sync and dry-run limit decisions to the fetched window.
- [x] A-008 R8: Replay filters qualifying raw rows and logs the actual argv and base match.
- [x] A-009 R9: All four gates pass and changed golden cases are individually justified.

### Behavioral Correctness

- [x] A-010 R6: The same records yield byte-identical machine breakdowns and unrounded JSON totals.
- [x] A-011 R7: Dry run writes no day files and does not advance the sync marker.
- [x] A-012 R8: Surviving JSON rows retain the fixture's original number spellings and whitespace.

### Scenario Coverage

- [x] A-013 R6: A staged multi-mode history drops a live row and recovers it from the store, and explicit fresh sends the full-history argv.
- [x] A-014 R6: Watch invokes ccusage on consecutive polls with the appropriate argv for both request modes.
- [x] A-015 R7: A repeated sync dry run omits decisions for dates before the cutoff.

### Edge Cases & Error Handling

- [x] A-016 R3: Invalid dates, future dates, local calendar boundaries, and missing own-tool history produce the expected windows.
- [x] A-017 R5: A failed cache write leaves prior entries usable, and stale or mismatched envelopes miss.
- [x] A-018 R8: An empty filtered window encodes a daily array and malformed cutoff calls fail clearly.

### Code Quality

- [x] A-019: Go naming and structure follow the neighboring packages.
- [x] A-020: Shared date, merge, and file-reader behavior reuses existing utilities where applicable.
- [x] A-021: Functions remain focused and tests use the standard library.
- [x] A-022: Dependency direction, pure query functions, fact types, and edge-owned output follow the constitution.
- [x] A-023: Daily fetch, write, and merge reuse one path across requests.
- [x] A-024: New I/O is lazy and best-effort cache failures leave live fetch results available.
- [x] A-025: Release and runtime constants are named where they carry meaning.

## Notes

- Release needs a minor version bump for the narrower dry-run report, as specified in the intake.
- Shipped exec search found ccusage only in `internal/source/ccusage/exec.go`. The other production exec sites in the shipped dependency paths invoke git or brew. The capture tool has separate version and fixture invocations.
- The stdlib Go patterns in the touched packages are small plain structs, injected clocks and consumers' interfaces, typed fetch warnings, graceful missing-store reads, and registry-ordered output. The existing metrics reader, ISO date layout, and `query.MaxMerge` remain the basis of the implementation.
- Rework orders merged own-machine ISO days by date for every display fetch, with non-day labels following in merge order. The regression test compares monthly machine JSON across cutoff and fresh runs when January 5 is available only in the store.
- Cache refresh writes a private temporary file in the cache directory and closes it before publishing by rename. The size-limit regression verifies that a partial write leaves the old same-key envelope readable and cleans up the temporary file.
- The one-shot display reuses the sync fetch and its per-tool warnings at the CLI edge. A newly widened window fetches the affected tool when the sync window does not cover it. The all-tools launch count is six, and the regression tests cover exact warning bytes, fresh rescans, and watch polls.
- Added golden case `cc-monthly-incremental/multi/default/pipe/fixed` to verify that the January 6 cutoff keeps the stored January 5 cost of $0.25.
- Added golden case `cc-monthly-fresh/multi/default/pipe/fixed` to verify that the full fetch rescans January 5 and writes $0.50. The golden manifest records both added cases. All 452 original run cases and 9 live steps still match their original bytes and trees.
- Rework verification passed `just go-lint`, `just go-test`, `just go-diff` (454 cases), and `just go-live` (9 steps).
- The real ccusage 20.1.2 binary accepted `--since` for all six tools and returned empty daily arrays in a temporary home during the initial apply.
- Cycle 2 review reproduced a post-pull regression in `tu dh --sync --json`. A staged pull removed the latest stored day for six tools. All six sync fetches overlapped, then the six full-history display fetches ran serially. With six 60 ms fetches under one 250 ms test deadline, the display returned four tool records and two timeout warnings.
- Cycle 2 shares the concurrent registry fetch loop between ccusage and the post-sync display. The regression test requires four uncovered tools to start before any can finish, reuses a covered record and warning, and checks record and warning order. It failed on the serial path and passed 20 runs under the race detector. The harness's exact-match lookup is now private.
- Cycle 2 passed `just go-lint`, `just go-test`, `just go-diff` (454 cases), and `just go-live` (9 steps). Changed golden cases in this cycle — none. The full golden directory checksum matches its value before cycle 2.
- Cycle 3 review passed all four gates and 20 race-detector runs of the post-sync concurrency test. All 1,776 pre-existing run and live golden files match their HEAD blob IDs. The paired cases logged `claude daily --json --since 20260106` and `claude daily --json`, respectively. A synthetic three-day transcript also confirmed that ccusage 20.1.2 includes January 6 and excludes January 5 with this cutoff.
- Cycle 3 apply verifies that cache pruning preserves similarly named files outside the lowercase hexadecimal key format. All four gates passed with 454 run cases and 9 live steps. The golden directory checksum stayed the same, and the cumulative apply result records both added cases above.
- Cycle 4 review passed lint, the Go suite, 454 matrix cases, and 9 live steps. All 1,776 existing run and live golden files matched their HEAD blobs. The new cases both matched the base Claude fixture. The incremental run passed `--since 20260106`, kept January 5 at $0.25, and reported $1.90 for the month. The fresh run used `claude daily --json`, wrote $0.50 for January 5, and reported $2.15. The apply result names both cases and explains the difference.
- In a separate cache stress check, each round began with one readable full-history entry. Concurrent full-history and cutoff writes both succeeded, but in 6 of 3,000 rounds each writer removed the other's entry. The next read then needed another fetch. Refreshing an existing mode-0644 entry also published it with mode 0600.

## Deletion Candidates

- None. `Corpus.Replay` still uses `Corpus.lookup` for exact fixture matching, and both fetch adapters use the shared registry loop.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Key the fetch arguments by tool and represent watch cache bypass in command dependencies | Callers can build the arguments ahead of concurrent fetches and the request stays the parsed CLI input | S:75 R:85 A:85 D:80 |
| 2 | Certain | Order merged own-machine ISO days chronologically for all fetch paths | Rework specifies a common addition order for stored and live days | S:95 R:80 A:95 D:95 |
| 3 | Confident | Retain the human ledger's original dates and versions and record shape compatibility in the new generated corpus provenance | The ledger records the historical confirmation events and the intake records the 20.1.2 comparison | S:70 R:90 A:85 D:75 |
| 4 | Confident | Stage a January 7 day-file for the paired monthly matrix cases | The one-shot display now reuses sync's first fetch, so the paired seed exercises and distinguishes the narrow and full windows directly | S:75 R:85 A:90 D:75 |

4 assumptions (1 certain, 3 confident, 0 tentative).
