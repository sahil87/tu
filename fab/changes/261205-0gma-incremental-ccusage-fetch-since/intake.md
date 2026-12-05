# Intake: Incremental ccusage Fetch (`--since` cutoff, ccusage 20.1.2, telemetry off)

**Change**: 261205-0gma-incremental-ccusage-fetch-since
**Created**: 2026-12-05

## Origin

Conversational, out of a `/fab-discuss` session. The user's opening complaint:

> Find out why "tu dh" take so long on this computer. Once is ok - but it takes so long every days - the gans from yesterday aren't forwarded to today - it acts like O(n) every time - instead of taking time only on the new diffs.

After the diagnosis (below) and a check of the latest ccusage release, the user's instruction:

> Ok, yes whenever tu uses ccuage, it should set its (ccusage's) telemetry off.
> So go ahead, bump ccusage, and add the "--since" argument to the ccusage call.

Three explicit user decisions: (1) bump ccusage to the latest release, (2) add `--since` to the ccusage call, (3) ccusage's telemetry is off whenever tu runs it. Everything else in this intake is design derived from measurements and code reading during the discussion.

**Naming hazard for downstream agents**: tu already has its own user-facing `--since`/`-s` and `--until` flags — a client-side display window (`query.Window(raw, req.Flags.Since, req.Flags.Until)`). This change is about a different thing: the `--since` argument tu passes **to the ccusage binary's argv**. Throughout this intake, "the cutoff" or "ccusage `--since`" means the argv value; tu's own flag is untouched.

## Why

**The problem.** `tu dh` (and every other data command) re-parses every agent transcript on disk on every run. tu calls `ccusage <tool> daily --json` with no date arguments for all six registry tools (`internal/source/ccusage/registry.go` `argv`, called from `command.fetchLive` with `extraArgs == nil`), and ccusage parses all history each time. The only cache tu has is the 60-second output cache in `~/.tu/cache`, which is useless a day later.

Measured on a development machine with a network-attached disk (~40 MB/s observed):

| Condition | `tu dh --fresh` wall time |
|---|---|
| Transcripts in the OS page cache | 1.1 s |
| Transcripts evicted from the page cache | 72 s (11% CPU — waiting on disk) |

Data volume: several gigabytes of transcripts across three agents. Normal memory pressure evicts them from the OS page cache between sessions, so they are reliably cold by the next day's first run. That is the user's "takes so long every day".

**Why nothing carries forward today.** In multi mode the per-day totals for past days are already persisted in the metrics repo (`{user}/{year}/{machine}/{tool}-{date}.jsonl`), but `gatherOwn` (`internal/command/run.go`) does the full live fetch first and only afterwards `MaxMerge`s with the machine's own stored day-files. The stored days are never used to skip work.

**Why the bump is required for the fix.** In the vendored ccusage 20.0.19, `--since` only filters output: `claude daily --json --since 20261204` used the same CPU as a full run (3.2 s vs 3.3 s user). In 20.1.2 it skips old files:

| Claude transcripts, warm | 20.0.19 | 20.1.2 |
|---|---|---|
| Full history | 0.90 s wall, 4.3 s CPU | 0.41 s wall, 2.4 s CPU |
| `--since 20261203` | 0.88 s wall, 4.4 s CPU | 0.25 s wall, 0.8 s CPU |

Cold, a 20.1.2 `--since 20261203` run pulled only 0.53 GB of the 1.94 GB of Claude transcripts back off disk. Codex prunes the same way; Kimi does not (same time with or without `--since`), so the gain there is nil but nothing breaks. The cold wall-time gain was measured once on a busy disk (47 s vs 58 s) and is not established — the byte reduction is.

**Why telemetry off.** ccusage 20.1.2 adds a once-per-UTC-day ping to `https://telemetry.ccusage.com/v1/ping` (fields: event, random install ID, version, os, arch, first command name), on by default after a stderr notice, with state in `~/.config/ccusage/telemetry.json`. tu is a wrapper the user did not consent on behalf of; the user's decision is that tu always disables it. ccusage honours `CCUSAGE_TELEMETRY_DISABLED=1` (also `DO_NOT_TRACK`, and auto-off in CI).

**If we don't fix it.** Cost grows with transcript volume forever (bounded only by each agent's own retention), every watch-mode poll repeats the full scan, and bumping ccusage without this change would silently start sending telemetry from every tu user's machine.

**Why this approach.** Alternatives considered and rejected during the discussion:
- *Staging directory of recent transcripts via `CLAUDE_CONFIG_DIR`* — works only with real copies (ccusage's walker did not follow symlinks), is per-agent, and is unnecessary now that 20.1.2 prunes by itself.
- *tu parsing transcripts itself* — abandons the ccusage adapter architecture.
- *A new local ledger for single mode* — a separate, larger feature; out of scope (see Non-Goals).

## What Changes

### 1. Bump the vendored ccusage: 20.0.19 → 20.1.2

- `CCUSAGE_VERSION` → `20.1.2`. `scripts/package-go.sh` derives the per-platform npm tarball URL from it (`https://registry.npmjs.org/@ccusage/ccusage-{os}-{arch}/-/ccusage-{os}-{arch}-${CCUSAGE_VERSION}.tgz`); no script change expected.
- Verified compatible against the real binaries on real data, for all six tools (`claude`, `codex`, `opencode`, `gemini`, `copilot`, `kimi`):
  - top-level JSON keys and per-row keys of `<tool> daily --json` are identical between 20.0.19 and 20.1.2;
  - every `<tool> daily` subcommand accepts `--since <YYYYMMDD>` and exits 0;
  - an empty window returns `{"daily": [], "totals": {…}}` (the existing empty-agent shape `Parse` already accepts).
- The harness pins `20.0.19` in: `harness/fixtures/_placeholder/manifest.json`, `harness/fixtures/_placeholder/confirmed.json`, `src/go/internal/harness/{capture.go,placeholder.go}` and their tests (`manifest_test.go`, `capture_test.go`, `placeholder_test.go`, `replay_test.go`), `src/go/cmd/tudiff/{main_test.go,run_test.go,live_test.go}`, `src/go/cmd/fakeccusage/main_test.go`. Update consistently — follow the placeholder-corpus regeneration discipline documented in `docs/memory/harness/placeholder-corpus.md` and `fixture-corpus.md` (manifests are sha256-pinned and `confirmed.json` is a human-owned ledger; do not hand-edit hashes). Where a test uses `20.0.19` only as an arbitrary sample string, leaving it is acceptable; where it mirrors the real pin, bump it.

### 2. Telemetry off on every ccusage exec

`internal/source/ccusage/exec.go` `run` builds `exec.CommandContext(ctx, binary, args...)` and inherits the parent environment. It MUST set the child environment to the parent's plus `CCUSAGE_TELEMETRY_DISABLED=1`:

```go
cmd := exec.CommandContext(ctx, binary, args...)
cmd.Env = append(os.Environ(), "CCUSAGE_TELEMETRY_DISABLED=1")
```

- This applies to every exec of ccusage made by the shipped `tu` binary. `run` is the only known site; the plan MUST confirm by search that no other shipped code path execs ccusage (a version probe, `status`, `update`).
- A user who has explicitly set `CCUSAGE_TELEMETRY_DISABLED` to something else in their shell is still overridden to `1` — the user decision is unconditional ("whenever tu uses ccusage, it should set telemetry off"). With duplicate keys in `cmd.Env`, Go's `os/exec` uses the last value, so appending is sufficient.
- Maintainer tooling that execs the real ccusage (`tudiff capture` in `internal/harness/capture.go`) SHOULD set the same variable so recording fixtures never pings either.
- Test: assert the child process sees the variable (the existing exec tests run a stand-in binary/script; extend one to echo its environment).

### 3. Per-tool ccusage `--since` cutoff from the store (multi mode)

**Rule.** For each tool being fetched on the multi-mode own-user path:

1. `own` = the records from `Repo.Read(cfg.User, tool)` with `Machine == cfg.Machine` (this machine's own stored day-files for that tool).
2. If `own` is empty → no `--since` (full fetch). This is the base case for a new machine, a new tool, or a fresh clone.
3. Otherwise `L` = the greatest `Date` in `own` (ISO `YYYY-MM-DD`, lexical max is chronological), **clamped to today** (`deps.Now()` in the local zone, the same clock the rest of `command` uses) so a future-dated or bogus file can never push the cutoff past today and blind the fetch.
4. Cutoff = `L − 1 day`, passed to ccusage as `--since YYYYMMDD` (the format ccusage's help documents). A `Date` that does not parse as an ISO day is ignored when computing `L`; if none parse, no `--since`.

Example: own stored `cc` day-files run through `2026-12-03`, today is `2026-12-05` → argv is `claude daily --json --since 20261202`. Days up to Dec 1 come from the store; Dec 2 onward comes from ccusage and is written back.

**Why per tool and not one global date.** A single-source request (`tu dh cc`) fetches and writes only that tool. A global "latest stored day" would advance on `cc` writes and then skip days of `codex` that were never fetched. Each tool's cutoff comes only from that tool's own stored files.

**Correctness argument (state this in memory at hydrate).** Every run that fetches a tool re-fetches from that tool's last stored day onward and writes the results. So after a run at time T, every day before T's date is complete in the store for that tool, and the tool's `L ≤ date(T)`. The next run's fetch window `[L−1, now]` therefore covers every day that could have changed since. The one-day margin covers timezone shifts and clock skew. ccusage emits `daily` rows ascending by date and `sync.Write` writes in record order, so a crash mid-write cannot store a later day while leaving an earlier one unwritten.

**No new merge code.** `gatherOwn` already does `query.MaxMerge(live, own)`, which keeps `live`'s records and appends `own`'s unmatched ones. With a partial `live`, days before the cutoff simply come from `own`. Record order changes for those days (they now arrive from the `own` side, after the live records) — callers `Collapse` then stable-sort by date for the main table, but the plan MUST check every consumer of `gather`'s raw record order (the `--by-machine` breakdowns and the `--json` float-summation order noted in `gather`'s doc comment) and keep output byte-identical where the data is identical.

**Order of operations in `gatherOwn` changes.** Today: live fetch → per tool {write, read store, merge}. The cutoff needs the store read *before* the fetch. New shape: read own stored records per tool → derive per-tool cutoff → live fetch with per-tool args → per tool {write, re-read or reuse, merge}. Note the write precedes the read today so that the merge sees the just-written files; preserve an equivalent result (re-reading after the write is the simplest way to keep one code path — see `fab/project/code-quality.md` "keep minimum pathways").

**Both callers.**
- `command.gatherOwn` — data commands in multi mode with `-u ""` or `-u == cfg.User`.
- `sync.FullSync` (`internal/sync/flow.go`) — `tu sync`, `--sync`, and `--dry-run`; it does `FetchAll(PeriodDaily, nil, false)` then `Write` per tool. It MUST use the same cutoff rule. `sync` depends on `fact` and `source/metrics` (never on the ccusage adapter), and `FullSync` has `in.Config.MetricsDir`, so it can read the store itself; put the cutoff computation in one place both callers reach without violating the dependency direction (Constitution § Go Conventions) — a pure function over `[]fact.Record` + `time.Time` returning the cutoff is the natural shape, living in a package both `command` and `sync` may import.

**Unaffected paths.** Single mode (no store → no `--since`, unchanged). Multi mode `-u <other>` and `-u all` (repo-only, no live fetch).

### 4. Fetcher seam: per-tool extra args

`Fetch(ctx, tool, period, extraArgs, fresh)` already takes args for one tool. `FetchAll(ctx, period, extraArgs, fresh)` applies one `extraArgs` to all six tools; it needs per-tool args. The exact shape is the plan's call — e.g. `argsFor func(fact.Tool) []string`, or `map[string][]string` keyed by `fact.Tool.Key`, with nil meaning "no extra args for any tool". Constraints:

- `command.Fetcher`, `sync.Fetcher`, `*ccusage.Source`, and the compile-time assertions in `cmd/tu/main.go` (`var _ command.Fetcher = (*ccusage.Source)(nil)`, `var _ metricsync.Fetcher = …`) stay consistent.
- `argv` composition is unchanged: `<prefix> <period> --json <extra...>`.
- Test doubles for `Fetcher` across `command`, `sync` and `watch` tests are updated to the new signature.

### 5. `--fresh` means full rescan; watch's cache bypass keeps the cutoff

- A **user-typed** `--fresh`/`-f` omits the ccusage `--since` for every tool (and bypasses the 60 s cache, as today). This is the recovery path when stored days are wrong or incomplete: late-arriving transcripts, a hand-edited or partially deleted store, wanting a re-price.
- Watch mode (`cmd/tu/main.go` `runWatchBranch`) sets `reqFresh.Flags.Fresh = true` on every poll purely to bypass the 60 s cache. That MUST NOT disable the cutoff — watch polls repeatedly and is where the full scan hurts most. Separate the two meanings: "bypass the output cache" vs "full rescan (no cutoff)". The plan chooses the mechanism (e.g. a distinct non-grammar field alongside `Deps.Live`, or a second boolean on the request set only by the parser); `Request` is the parse tree, so render/poll state belongs in `Deps` per the existing `LiveOptions` precedent.
- `tu <cmd> --fresh --watch` typed by the user: every poll is a full rescan (today's behavior). Acceptable.
- `sync.FullSync` has no fresh flag today (`fresh=false` hard-coded) and gets no new flag; it always uses the cutoff. A user wanting a full re-sync runs a data command with `--fresh` first (which writes the store), then syncs.
- The `--fresh` help line (`internal/command/request.go:129`, mirrored in `README.md:81`, `docs/site/workflows.md`, `docs/site/skill.md`) stays byte-identical: "Bypass cache, fetch fresh data" remains true, and the help output is pinned by goldens and the toolkit `help-dump`/readme standards.

### 6. Cache: no unbounded growth from date-bearing keys

`cache.Key` hashes `Args` into the filename (`{tool}-{period}-{sha256[:16]}.json`), so each distinct cutoff date yields a new file in `~/.tu/cache`, and superseded ones are never removed (the TTL only makes them misses). The cache MUST NOT grow without bound. Mechanism is the plan's call; the simplest is for `Store.Put` to remove the other `{tool}-{period}-*.json` files in `Dir` after a successful write (best-effort, errors ignored — graceful degradation). Envelope verification on read is unchanged, so correctness never depends on the pruning.

### 7. Harness: fakeccusage emulates `--since`; goldens refreshed

`cmd/fakeccusage` serves fixture bytes for an exact `(source, period, flags)` key and exits 2 on a miss (`harness.Corpus.Lookup`), and the `tudiff` lane gates CI. With this change tu sends `--since YYYYMMDD` in multi-mode own-user and sync cases, with a date that depends on the seeded store (`harness/metrics-repo`) and the pinned clock (`TUDIFF_NOW`).

- The fake MUST emulate `--since` faithfully rather than ignore it: strip `--since <date>` from the flags, look up the fixture for the remaining key, and serve it with `daily` rows whose date is before the cutoff removed. Serving the unfiltered fixture would make the goldens describe behavior real ccusage 20.1.2 does not have.
- Fixture bytes are otherwise served verbatim, and downstream float formatting depends on exact number text — the row filter MUST preserve the surviving rows' bytes (operate on raw JSON tokens / `json.RawMessage`, never decode-and-re-encode numbers). The `totals` object is ignored by tu's `Parse` (`ccusage-json-shapes.md`), so it may be passed through unmodified; say so in a comment.
- The call log (`TUDIFF_CALL_LOG`) records the real argv including `--since`; the unconfirmed-fixture gate keys on the matched fixture — keep it matching the base fixture.
- Goldens under `harness/golden/` (run and live) are regenerated with the documented `--update` discipline (`docs/memory/harness/golden-corpus.md`, `differential-harness.md`). Expected, legitimate changes: multi-mode own-user and sync cases where the seeded store's latest own day precedes fixture rows — those old days are no longer re-fetched, so they are no longer upgraded by the never-shrink writer and no longer listed in the dry-run report. Every changed case MUST be accounted for in the plan/review (which cases changed and why); an unexplained golden diff is a failure, not something to bless. `harness/expected-diffs.json` is for known divergences keyed by DC id — do not use it to hide diffs from this change.
- If the matrix has no case that exercises a cutoff strictly inside the fixture's date range (so that rows are actually dropped), add one, and one for `--fresh` in multi mode proving the argv has no `--since`.

### Known behavior changes (must be recorded in memory at hydrate)

- **Past days are frozen at their stored values.** A later pricing change in ccusage or a late-arriving transcript for a day before the cutoff no longer updates that day unless `--fresh` is used. Before, every run re-derived all history and the never-shrink writer upgraded any day whose live cost exceeded the stored one.
- **`tu sync --dry-run` report gets shorter**: decisions are listed only for fetched days. Constitution § Output Stability applies — this is an output change that needs a minor version bump at release (not part of this change; note it for the release).
- **Totals differ slightly between ccusage versions on the same transcripts** (observed on one day of Claude data: about 3% higher on 20.1.2; an adjacent day differed by a few cents). Cause not investigated. Consequence with the cutoff: days at/after the cutoff are re-derived with 20.1.2's numbers (never-shrink keeps the higher), earlier stored days keep 20.0.19's.

### Non-Goals

- No local ledger for single mode; single mode still does a full fetch.
- No caching of empty per-tool results (a separate finding: tools with no data are never cached, so they re-exec on every run).
- No fix for `tu status` printing "single (no ~/.config/tu/tu.conf)" when multi mode comes from `TU_METRICS_REPO` (separate finding).
- No change to tu's own `--since`/`--until` flags, the CLI grammar, help output, or completions.
- No tu release or version bump.
- No edits to `docs/specs/` (human-curated). Hydrate should surface a suggested wording for `docs/specs/usage.md` lines 79 and 229 (`--fresh` also forces a full rescan in multi mode; ccusage is invoked with a per-tool `--since` in multi mode) for the user to apply or reject.

## Affected Memory

- `source/ccusage-adapter`: (modify) telemetry-off child environment; per-tool extra args on `FetchAll`; the ccusage `--since` argv
- `source/cache`: (modify) date-bearing keys and the pruning of superseded entries
- `source/ccusage-json-shapes`: (modify) pinned version 20.1.2; shapes verified unchanged
- `command/multi-mode`: (modify) `gatherOwn`'s read-before-fetch order, the per-tool cutoff rule and its correctness argument, frozen past days
- `command/run-and-result`: (modify) `Deps`/`Fetcher` seam change; cache-bypass vs full-rescan separation
- `command/entry-point`: (modify) watch branch no longer conflates cache bypass with full rescan
- `sync/` (the flow and dry-run report files — resolve exact names from `docs/memory/sync/index.md`): (modify) `FullSync` uses the cutoff; dry-run report covers fetched days only
- `harness/replayers`: (modify) fakeccusage `--since` emulation
- `harness/fixture-corpus`: (modify) version pin
- `harness/placeholder-corpus`: (modify) version pin
- `harness/golden-corpus`: (modify) refreshed goldens and which cases changed
- `harness/matrix-and-staging`: (modify) any added matrix cases
- `build/go-release-pipeline`: (modify) vendored ccusage version

## Impact

- **Code**: `CCUSAGE_VERSION`; `src/go/internal/source/ccusage/{exec.go,source.go}`; `src/go/internal/source/cache/cache.go`; `src/go/internal/command/run.go` (`Fetcher`, `Deps`, `gather`, `fetchLive`, `gatherOwn`); `src/go/internal/sync/flow.go` (`Fetcher`, `FullSync`); `src/go/cmd/tu/main.go` (assertions, watch branch); `src/go/cmd/fakeccusage/main.go`; `src/go/internal/harness/{replay.go,capture.go,placeholder.go}`; a small pure cutoff function in a package importable by both `command` and `sync` (e.g. `query` or `fact` — both are pure and below both callers).
- **Tests**: sibling `_test.go` files for all of the above (table-driven, standard `testing`, no new frameworks); harness goldens under `harness/golden/`; `harness/matrix.json`; `harness/fixtures/_placeholder/`.
- **Constitution checks**: II Graceful Degradation (a store read failure or unparseable dates → no cutoff → full fetch, never an error); IV Fast Startup (no I/O at init; the store read happens inside the command); V Consistent Data Model (cutoff function is pure over `fact.Record`); Go Conventions (pure stages stay pure — the cutoff function takes values and returns a value; `query`/`view`/`render` still import no `os`); Test Integrity (tests follow the spec, goldens change only for explained output changes); Output Stability (dry-run report change noted for release).
- **Gates**: `just go-lint`, `just go-test`, and the `tudiff` lane (`just` recipes around `bin/harness/tudiff run` / `live`) must be green.
- **No new dependencies.**
- **Runtime**: users on multi mode get partial fetches from the second run onward; the first run after upgrade is unchanged in cost (existing stores satisfy the invariant because every prior run was a full fetch).

## Open Questions

None blocking. Resolved by assumption (see table): the one-day margin, `--fresh` as the full-rescan switch, help wording unchanged, cache pruning mechanism, and where the cutoff function lives.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Bump `CCUSAGE_VERSION` to 20.1.2 | Discussed — user said "bump ccusage" after being shown 20.1.2 is the latest; JSON shapes and `--since` support verified on all six tools | S:95 R:90 A:95 D:95 |
| 2 | Certain | Set `CCUSAGE_TELEMETRY_DISABLED=1` on every ccusage exec, unconditionally | Discussed — user: "whenever tu uses ccusage, it should set telemetry off"; env var confirmed in ccusage docs and binary strings | S:95 R:95 A:90 D:90 |
| 3 | Confident | Cutoff is derived from this machine's own stored day-files, so it applies in multi mode only; single mode is unchanged | User accepted the framing "past days come from the stored day-files and ccusage is only asked for recent days"; single mode has no store to supply earlier days | S:70 R:75 A:80 D:65 |
| 4 | Confident | Cutoff is per tool: latest own stored day for that tool, clamped to today, minus one day; no stored days → no `--since` | Derived from code: single-source requests fetch/write one tool, so a global date is incorrect; margin covers timezone shifts; clamp guards a bogus future-dated file | S:60 R:80 A:85 D:70 |
| 5 | Confident | User-typed `--fresh` forces a full rescan (no `--since`); watch's per-poll cache bypass keeps the cutoff | `--fresh` already means "don't trust saved results"; adds no CLI surface; watch sets Fresh only to bypass the 60 s cache (code comment in `runWatchBranch`) | S:55 R:80 A:75 D:65 |
| 6 | Confident | `sync.FullSync` uses the same cutoff and gets no new flag | It is the second FetchAll→Write caller; leaving it full would keep `tu sync`/`--sync` O(n) | S:60 R:80 A:80 D:70 |
| 7 | Confident | fakeccusage emulates `--since` by filtering fixture rows (bytes of surviving rows preserved) and goldens are regenerated with each changed case explained | Faithful emulation keeps the CI gate meaningful; ignoring the flag would bless behavior real ccusage does not have | S:55 R:70 A:80 D:65 |
| 8 | Confident | Cache pruning: `Put` removes superseded `{tool}-{period}-*.json` siblings, best-effort | Smallest mechanism that bounds growth; correctness never depends on it (envelope verified on read) | S:50 R:90 A:80 D:65 |
| 9 | Confident | `--fresh` help line, README and docs/site wording stay byte-identical; spec wording is only suggested at hydrate | Avoids help-golden/README/standards churn; "fetch fresh data" still true — but the user may prefer the new full-rescan meaning to be visible in help | S:40 R:85 A:55 D:50 |
| 10 | Confident | Past days frozen at stored values (no retroactive re-price / late transcripts without `--fresh`) is accepted | Inherent to using `--since`, which the user asked for; told to the user in discussion as the trade-off, no objection | S:65 R:70 A:65 D:70 |

10 assumptions (2 certain, 8 confident, 0 tentative, 0 unresolved).
