---
type: memory
description: Multi-mode record composition — per-tool stored-day cutoffs, own-machine writes and chronological merges, repo-only user paths, the snapshot label rule, and the auto-clone guard.
---
# Multi Mode

**Domain**: command

## Overview

Multi mode turns the per-machine live views into one per-user (and, with `-u all`, one per-org) view by reading the metrics-repo clone. `command.gather` (`internal/command/run.go`) picks one of four record paths by mode and `-u` and returns stamped, un-collapsed daily records; the snapshot/history tails then run identically on every path — the mode changes only where the daily records come from.

## Requirements

### Requirement: The data path runs with the post-guard config
`config.MetricsDirGuard` decides the effective mode before any record is read: it may demote `Mode` to `Single` (missing metrics dir plus a fresh `.clone-failed` marker or a failed quiet clone) or leave it `Multi` after a successful quiet clone, and `command.Run` receives the demoted config — the record-path selection and the leaderboard gate see the same mode. The guard sits between `config.Load` and the reserved-user check in [cmd/tu](/command/entry-point.md) and runs on the data path only — setup commands never clone here (`status` only reads; `init-metrics` has its own interactive clone) ([metrics-dir-guard](/config/metrics-dir-guard.md)). (xivf)

### Requirement: gather selects the record path by mode and -u
`gather(ctx, req, cfg, deps)` (`internal/command/run.go`) iterates tools in registry order (all `fact.Tools`, or the one requested tool via `fact.Lookup`) and selects the record path by mode and `-u`:

- **single** — fetch full daily history with `FetchAll` or `Fetch`, honoring the cache policy and collecting errors into `Result.Warnings` ([ccusage-adapter](/source/ccusage-adapter.md)).
- **multi, `-u ""` or `-u == cfg.User`** — `gatherOwn` reads each requested tool's cutoff and fetches live records. In registry order it passes the fetched rows to `Writer.Write` when wired, reads `Repo.Read(cfg.User, tool)` again, and splits on `Machine == cfg.Machine`. It merges the own-machine rows and appends other machines in walk order. A write error propagates through `Run` to stderr and exit 1. Omitting `-u` and supplying the configured user produce identical output. ([day-file-writer](/sync/day-file-writer.md))
- **multi, `-u all`** — `gatherAllUsers`: for each `u` in `Repo.Users()`, `Repo.Read(u, tool)` per tool — no live fetch, no source errors.
- **multi, `-u <other>`** — `gatherUser`: `Repo.Read(user) (tool)` per tool — no live fetch, no source errors.

The repo-only paths make no ccusage call at all ([metrics-reader](/source/metrics-reader.md), [ccusage-adapter](/source/ccusage-adapter.md)). Both leaderboards are a fifth repo-only consumer: `lb`/`lbh` read `gatherAllUsers(deps.Repo, tools)` directly — no live fetch, no source warnings, no writes ([guards](/command/guards.md), [leaderboard](/view/leaderboard.md)). (xivf) (lsml) (2gbb)

#### Scenario: The repo-only paths never fetch
- **GIVEN** multi mode and `tu cc -u other-user` or `tu -u all`
- **WHEN** `gather` runs
- **THEN** zero ccusage calls are made and no source warnings are produced

### Requirement: Per-tool stored-day cutoff
`command.gatherOwn` and `sync.FullSync` read the configured user's metrics for each tool before fetching when using cutoffs. The shared pure helper `query.StoredDayCutoff` in `internal/query/cutoff.go` takes the latest valid ISO day for that tool and machine, clamps it to today in the supplied clock's local calendar, then subtracts one calendar day. History with no usable day or a cutoff before year zero yields a full fetch. `source.SinceArgs` formats a usable cutoff as inclusive ccusage argv `--since YYYYMMDD`. tu's own `--since` and `--until` filter the display after gathering. ([dry-run-report](/sync/dry-run-report.md))

Days before the cutoff retain their stored values. To pick up historical pricing changes, late transcripts, or gaps in stored history, an explicit `--fresh` data request fetches full available history and applies the same never-shrink write guard. Watch polls bypass the cache and use the stored cutoff unless the request includes `--fresh`. (0gma)

### Requirement: Own-machine high-water merge and ordering
Per key `(Date, Tool, User, Machine)`, `query.MaxMerge(live, own)` keeps the whole record with the greater `TotalCost`, breaking ties in favor of live rows. Days present in only one input carry through. `mergeOwn` sorts valid ISO days in ascending date order on every own-machine path, including full fetches and explicit `--fresh`. Non-day labels follow in merge order. ([aggregation](/query/aggregation.md)) (srmi) (0gma)

#### Scenario: Both arms of the max-merge
- **GIVEN** live `cc` records `2026-01-05..07` at `$0.50`, stored own-machine day-files `2026-01-05` (`$0.25`) and `2026-01-06` (`$0.75`), and another machine's `$0.40` on `2026-01-06`
- **WHEN** `tu cc h --since 2026-01-01 --until 2026-01-31 --fresh` runs in multi mode
- **THEN** the rows are `$0.50` (live wins), `$1.15` (stored `$0.75` wins, plus the other machine's `$0.40`), `$0.50`; the Total is `$2.15`

### Requirement: Un-collapsed records with a caller-side collapse
`gather` returns stamped, un-collapsed records. For each tool on the own-user path, the sorted own-machine merge precedes the other machines in walk order. For `-u all`, users are read in ascending order. The callers apply `query.Collapse(recs, Tool, Date)` and a stable date sort before `Window`/`RollUp`/`GroupBy`. The `--by-machine` breakdown groups the raw records by machine or user. ([aggregation](/query/aggregation.md), [breakdown](/view/breakdown.md), [snapshot](/view/snapshot.md)) (xivf) (pmsd)

### Requirement: The snapshot label rule is keyed on mode
`runSnapshot` clears every `ToolTotals.Label` only when `Mode == Single && Source == "" && Period == Daily && !Flags.ByMachine` — the bare-label behavior is a single-mode artifact of the all-tools daily fetch. In multi mode every snapshot builds from merged entries, so a tool with a record on the current label carries `label` in `--json`; `tu cc --json` (any period) and `tu m --json` carry it in single mode too. Under `--by-machine` the clear does not apply even in single mode. (3am6) (pmsd)

#### Scenario: The mode-keyed label
- **GIVEN** multi mode with a record on today's label, and single mode, both with the same data
- **WHEN** `tu --json` runs in each
- **THEN** the multi-mode output carries `"label"` for the tool with a current record; the single-mode output carries no `"label"` key at all

### Requirement: The 3-month cap windows stored records identically
The cap ([guards](/command/guards.md)) defaults the floor before `gather` runs, and `query.Window` applies to the collapsed daily records after the merge — repo-sourced records are windowed by the same floor as live ones: a stored day-file older than the floor does not appear in `tu h` and does appear in `tu h --full`. (yuuj) (xivf)

## Design Decisions

### Write before the final own-user read
**Decision**: `gatherOwn` passes fetched records through `Deps.Writer` before its final repo read and whole-record max merge. A nil writer skips the write.
**Why**: the write makes each machine's high-water snapshots available for sync. The final read sees accepted updates, and the max merge preserves fuller stored snapshots when retained transcripts provide only part of a day's usage.
**Rejected**: a read-only port (a binary in a mixed fleet would contribute nothing to the shared repo; the worst field failure is a bad sync write, gated by the harness's `tree` channel and live runs).
*Introduced by*: 260610-srmi (max-merge), 260916-lsml-sync-metrics-writer (write seam)

### Fetch from each tool and machine's stored day
**Decision**: use the locally clamped latest stored day with a one-day overlap for both display and sync.
**Why**: a full fetch seeds the store, and each later fetch refreshes the most recent stored day and following days. The overlap accommodates local day-boundary shifts and clock skew. Completed earlier days come from the stored snapshots. The writer consumes each tool's rows in fetch order, so an interrupted write of chronologically ordered daily rows cannot persist a later row ahead of an earlier unwritten row in the same batch. The cutoff assumes complete earlier history and leaves late changes outside the window to explicit full rescans.
**Rejected**: a global latest day across tools or machines, which can skip days that the selected tool and machine have yet to fetch.
*Introduced by*: 261205-0gma-incremental-ccusage-fetch-since

### Chronological own-machine merge
**Decision**: sort the merged own-machine ISO days on both incremental and full fetch paths.
**Why**: a cutoff fetch cannot determine which earlier days ccusage would still return from retained transcripts. Summing the same dates in the same order keeps the machine breakdown and its unrounded JSON floats stable.
**Rejected**: preserving live-first merge order, which associates floating-point additions differently when an early row comes from the store instead of the live fetch.
*Introduced by*: 261205-0gma-incremental-ccusage-fetch-since

### Daily collapse before roll-up, for float parity
**Decision**: `runSnapshot`/`runHistory` run `SortByDate(Collapse(recs, Tool, Date))` on `gather`'s un-collapsed records; the `Window` → `RollUp` → `GroupBy` tail is unchanged.
**Why**: `--json` prints costs as raw floats, so the association of additions is a byte surface. The reference sums per day across machines first and rolls days into periods second; roll-up then group would sum each machine's days first and the machines second — a different float association that can differ in the last bit and therefore in the bytes. Collapsing at the daily level reproduces the association; running it in single mode too keeps one pathway.
**Rejected**: changing `RollUp` to ignore User/Machine (breaks the per-machine breakdown, which groups the raw records); accepting the association drift (a `2.1500000000000004` is a byte divergence).
*Introduced by*: 260916-xivf-metrics-source-and-multi-mode

### lbh values as a tool-major left fold
**Decision**: per user, the `lbh` series is `GroupBy(Relabel(Window(ByUser(raw, u))), Date)` over the gather-ordered records — one left fold in record input order (tool-major, walk order within a tool) — not `Collapse(Tool, Date)` then `RollUp`.
**Why**: the reference aggregates each tool's unmerged machine-major entries into the period and then adds the tools in registry order — one left fold over the same ordered sequence; the main history's collapse-then-roll-up is a different fold and would differ in the last bit, and the `lbh --json` doubles are byte surfaces.
**Rejected**: reusing `runHistory`'s tail — byte drift in `lbh --json`.
*Introduced by*: 260916-2gbb-leaderboard-lb-lbh

### Spec per-label sums on the -u <other> path
**Decision**: `Collapse(Tool, Date)` runs on every path, including `-u <other>`, so an other user with the same tool and date on two machines gets plain per-label sums — the spec contract.
**Why**: the reference never merges on that branch — a multi-machine other user renders duplicate-label daily rows and sums machine-major, an unreconciled quirk no shipped fixture observes. The spec is the contract, and one collapse path keeps the summation order uniform.
**Rejected**: dropping the collapse on that one path to reproduce the quirk byte-for-byte — duplicate rows are a bug, not a surface.
*Introduced by*: 260916-xivf-metrics-source-and-multi-mode

### Reproduce the JSON label quirk
**Decision**: `runSnapshot` clears `ToolTotals.Label` only on the single-mode daily-all path; every other path (any explicit source, any non-daily period, multi mode, `--by-machine`) keeps the label.
**Why**: the label omission on the bare single-mode daily JSON is a harness-compared byte surface; parity with the frozen golden corpus (`/harness/golden-corpus.md`, the retired TypeScript implementation's bytes).
**Rejected**: reproducing nothing (a harness red on populated data); clearing labels everywhere (breaks `tu cc --json` and every multi-mode snapshot).
*Introduced by*: 260916-3am6-query-view-render-snapshot
