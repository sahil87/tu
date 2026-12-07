---
type: memory
description: "The cmd/tu process entry point, telemetry wrapper and terminal notice, routing order from parsing through command dispatch, setup, sync and watch branches, and exit codes."
---
# Entry Point

**Domain**: command

## Overview

`main` in `src/go/cmd/tu/main.go` exits with the result of `runCounted`, which wraps command execution with [shared telemetry](/toolkit/telemetry.md). `run(args, stdout, stderr) int` dispatches on the parsed [Request](/command/request-and-parse.md), wires adapters into `command.Deps`, and writes command output. See [run-and-result](/command/run-and-result.md). (b8bm)

## Requirements

### Requirement: The routing order
`run` dispatches in a fixed order (`main.go`):

1. `command.Parse` — a usage error prints the message, then `ShortUsage` when `ShowUsage`, exit `ExitUsage` (2). Parse precedes the `$HOME` check, so `tu bogus` with `$HOME` unset still exits 2.
2. `Version` → the version line on stdout, exit 0 ([version-and-help-dump](/toolkit/version-and-help-dump.md)); `var version` is stamped via `-ldflags -X main.version=…` at build time ([toolchain](/build/toolchain.md)).
3. `Command != ""` → `runCommand` (below).
4. `config.ResolvePaths(os.Getenv("HOME"))` — an error prints its message on stderr, exit 1 ([cascade](/config/cascade.md)).
5. `config.Load(paths, env, Overrides{})` — the cascade warnings print on stderr before anything else.
6. `config.MetricsDirGuard(cfg, config.StateDir(paths.Home), time.Now(), metricsync.Exec{})` — the auto-clone guard runs HERE, between `Load` and the reserved-user check, on the data path only; its lines go to stderr in order ([metrics-dir-guard](/config/metrics-dir-guard.md)).
7. The reserved-user check — `cfg.User == "all"` → `Error: config user "all" is reserved (used by -u all)` on stderr, exit 2 ([guards](/command/guards.md)).
8. Deps wiring: `&ccusage.Source{Cache, User, Machine}`, `metrics.Source{Dir: cfg.MetricsDir}`, `metricsync.Writer{Dir: cfg.MetricsDir}` — the compile-time `command.Fetcher`/`Repo`/`Writer` assertions sit beside the assignment — plus `Now: time.Now`, `ansi.Colors{Enabled: !NoColor && os.Getenv("NO_COLOR") == ""}`, `Width: terminalWidth(stdout)`, and `LastSync` as a closure over `config.LastSync` evaluated only on the lb path.
9. The `--sync` block, then the `-w` watch branch, then one-shot `command.Run`.
10. Output: `Result.Notices` to stderr (before any fetch warning), then `source.WriteWarnings(stderr, res.Warnings)`, then the lines to stdout, exit 0. `ErrUnported` → the placeholder line on stderr, exit 1, empty stdout; any other error → its text on stderr, exit 1 ([errors-and-warnings](/source/errors-and-warnings.md)).

(4fs0) (xivf) (lsml) (2gbb)

#### Scenario: Usage errors outrank a missing HOME
- **GIVEN** `tu bogus` with `$HOME` unset
- **WHEN** `run` executes
- **THEN** the unknown-argument message and `ShortUsage` print on stderr, exit 2 — the `$HOME` error never surfaces

### Requirement: Non-data command dispatch
`runCommand` answers the toolkit commands — `help`/`-h`/`--help`, `help-dump`, `skill`, `shell-init`, `update` — for real BEFORE path resolution: none of them needs `$HOME` ([version-and-help-dump](/toolkit/version-and-help-dump.md), [skill-bundle](/toolkit/skill-bundle.md), [shell-init-and-completions](/toolkit/shell-init-and-completions.md), [update](/toolkit/update.md)). `init-conf`, `init-metrics`, `status`, and `sync` resolve paths first ([setup-commands](/config/setup-commands.md), [status](/config/status.md)). Data flags on a non-data command are ignored — `Parse` sets `Command` regardless of flags and the handlers never look at `Format`/`Flags` (except `sync`, which reads only `--dry-run`). The `init-metrics` clone runs at the edge with the process streams passed through to git (its chatter reaches the user's stderr); a non-exit failure reports exit code 1. Every other command name keeps the placeholder as defense, exit 1. (4fs0) (vcur) (gzrn)

### Requirement: The sync and --dry-run branches
`tu sync` (`runSync`) runs `config.Load`, the reserved-user check, the single-mode gate, and `MetricsDirGuard` in that order. A reserved user exits 2. The single-mode gate prints the two-line `tu sync requires metrics_repo to be set.` message and exits 1. A demotion prints the guard's lines and exits 1. The guard can clone a missing metrics directory for either sync mode. Dry-run prints the report on stdout and exits 0. Live sync prints its lines to stderr, then `Synced to {tilde-path}` on stdout and exits 0 on success. An unsuccessful git sync prints `Error: sync failed — check network and remote config.` and exits 1. A filesystem failure prints `err.Error()` and exits 1. ([dry-run-report](/sync/dry-run-report.md), [git-flow](/sync/git-flow.md)) (lsml)

On a multi-mode data command, `--sync` runs `FullSync` under `source.DefaultTimeout` before watch or one-shot display. Its stderr lines precede `Run`'s notices, starting with `syncing metrics... ` (no trailing newline) and ending with `synced.` or `sync failed — using local data.`. Single mode skips the sync block.

### Requirement: One-shot display can reuse the sync fetch
`syncFetch` in `cmd/tu/syncfetch.go` captures the sync's per-tool arguments, daily records, and warnings. For a one-shot display without `--fresh`, `syncDisplaySource` reuses covered tools' results, including warnings. A full-history sync fetch covers a cutoff request, and an earlier cutoff covers a later one. Reused rows are filtered to the requested cutoff when it advances. If a pull widens the requested window beyond the sync's coverage, the display uses the regular fetcher for that tool. All-tools display fetches uncovered tools concurrently and returns records and warnings in registry order. Explicit `--fresh` and watch polls use the regular fetcher. (0gma)

### Requirement: The watch branch
When `Flags.Watch` is set, `runWatchBranch` normalizes once at the edge and prints the notices before entering the alt screen. The single-mode leaderboard gate also runs before entering and prints `ErrLeaderboardMode` with exit 1. Each poll copies `deps`, fills `Width` and `LiveOptions` from the frame, and sets `Deps.BypassCache = true`. A nil `Prev` becomes an empty map on leaderboards so the first frame reserves the indicator column. The poll passes the parsed request to `Run`, which keeps the stored cutoff unless the user specified `--fresh`. It discards per-poll notices, prints warnings to stderr, and returns lines plus `watch.Stats`. On loop exit the edge prints the last rendered lines to stdout and returns exit 0. The test seams are `newWatchTerminal` and `runWatchLoop`. ([loop-and-terminal](/watch/loop-and-terminal.md), [run-and-result](/command/run-and-result.md)) (4pze) (0gma)

#### Scenario: Notice once, before the alt screen
- **GIVEN** `tu -u bob -w` in single mode
- **WHEN** the binary starts
- **THEN** stderr receives the `-u` notice once, before the alt-screen enter sequence, and no notice repeats on later polls

### Requirement: Process streams and exit codes
`cmd/tu` owns the command streams and passes writers to `internal/` packages. The shared telemetry library writes its one-time notice directly to stderr when stderr is a terminal; the background uploader it starts has the null device for its input and output. `main` owns `os.Exit` and passes it the code from `runCounted`, which returns `run`'s code. The [exit codes](/command/request-and-parse.md) are 0 for success (including benign no-ops and warn-and-continue guards), 1 for operational failure (including the placeholder), and 2 for usage errors. Command errors surface as text on stderr. `shell-init` keeps stdout EMPTY on its usage errors — stdout may be eval'd — and writes its script with no added newline ([shell-init-and-completions](/toolkit/shell-init-and-completions.md)). (4fs0) (8h6g) (b8bm)

### Requirement: Width probe and timezone data
`terminalWidth` probes stdout with `golang.org/x/term` (`IsTerminal` + `GetSize` on the descriptor) and returns the column count, or the `defaultWidth` constant `80` when stdout is not a TTY (a pipe, a test buffer, a probe error); `COLUMNS` is never consulted, and only `cmd/tu` probes — renderers receive the width as a value ([ansi](/render/ansi.md)). `main.go` imports `_ "time/tzdata"` so `TZ` names resolve on hosts without a system zoneinfo database; Go consults the embed only when the system database is missing. (9ax5) (4fs0)

## Design Decisions

### Reuse per-tool sync coverage for the immediate display
**Decision**: retain the sync fetch's results at the command edge and use the shared concurrent fetch loop for a display that needs uncovered tools.
**Why**: a day-file write can advance the cutoff and change the cache key even when the sync already fetched the display's whole window. A pull can also move a cutoff backward or remove it. Fetching those wider windows concurrently gives each tool time under the shared context deadline.
**Rejected**: relying on an exact cache-key hit after sync, or fetching wider windows serially under the same deadline.
*Introduced by*: 261205-0gma-incremental-ccusage-fetch-since

### Toolkit commands answer before $HOME resolution
**Decision**: `help`, `help-dump`, `skill`, `shell-init`, and `update` are dispatched BEFORE `config.ResolvePaths`; config path resolution is lazy, at dispatch/read time, so only the config-reading commands (data commands, `init-conf`, `init-metrics`, `sync`, `status`) fail on a missing `$HOME`.
**Why**: none of the toolkit commands needs config; a user with `$HOME` unset (or a broken config) can still get help, completions, the skill bundle, and the version.
**Rejected**: resolving paths once at startup — every command would fail on a missing `$HOME`, including `--help`.
*Introduced by*: gzrn

### Terminal width via golang.org/x/term at the edge
**Decision**: `cmd/tu` probes stdout with `x/term` (`IsTerminal` + `GetSize` on the descriptor) and hands `Deps.Width` (80 when not a TTY) down; render never probes, and `COLUMNS` is never read.
**Why**: the 80-column pipe default is a fixed byte contract; the watch mode and the sibling toolkit tools build on `x/term`; a stdlib ioctl needs per-OS build tags for five lines.
**Rejected**: hardcoding 80 (bars invisible in a real terminal); a stdlib `TIOCGWINSZ` probe (build-tag surface for no gain).
*Introduced by*: 260916-9ax5-history-and-periods
