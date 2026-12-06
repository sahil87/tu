# Plan: Shared Telemetry Ping

**Change**: 261206-b8bm-telemetry-ping
**Intake**: `intake.md`

> Adopted change — code authored off-pipeline. Apply was skipped; this plan is reverse-engineered from the branch diff to feed hydrate.

## Requirements

### The usage ping at the edge (`src/go/cmd/tu/`)

`main` exits through `runCounted` (`telemetry.go`), which starts the toolkit's shared usage ping, runs `run`, and waits for the ping before returning the exit code. The ping is sent by `github.com/sahil87/shll/src/telemetry` v0.1.0 with tool name `tu` and the ldflags-stamped `main.version`. `run` itself is unchanged, and only the shipped `tu` binary imports the module.

The library owns the shared rules: at most one ping per UTC day, nothing from a development build, nothing when `CI` is set or `DO_NOT_TRACK` is anything but `0`, nothing after `shll telemetry disable`, nothing until 24 hours after its one-time stderr notice, and nothing for housekeeping invocations (`shell-init`, `help`, `help-dump`, `update`, `--help`, `-h`, `--version`). It returns no error and prints nothing but that notice, so every command's stdout, stderr and exit code are what they were.

tu decides housekeeping from the parsed request, not from the first raw argument, because tu's grammar strips global flags before it finds the command: `tu --no-color help`, `tu --skip-brew-update update` and `tu --json help-dump` are the same help, update and help-dump invocations as their flag-last forms. `runCounted` starts no ping when `command.Parse` succeeds and the request is a version request (`--version`, `-V` or `-v` anywhere; the toolkit `version` standard keeps the version path free of network I/O) or its command is one the sender's own `telemetry.Housekeeping` names (`help`, `-h`, `--help`, `help-dump`, `shell-init`, `update`). The sender is asked with the parsed command, so the verb list stays in the library. A usage error leaves the decision to the sender on the raw arguments. Everything else counts as use, including `tu skill`, `tu status`, the sync and setup commands, and a `-w` watch session.

`src/go/internal/command/parse.go` is not changed by this change.

### The harness never pings (`src/go/internal/harness/diff.go`, `src/go/cmd/tudiff/live.go`)

Every `tu` child the differential and live harnesses run gets `DO_NOT_TRACK=1` (`harness.TelemetryOff`) in its from-scratch environment. Without it, a binary built on an exact release tag prints the telemetry notice into the tty transcripts and the goldens go red.

### Tests (`src/go/cmd/tu/telemetry_test.go`, `src/go/internal/harness/diff_test.go`)

The wiring is tested through `runCounted` against a local collector, isolated with `telemetrytest.Isolate` and `telemetrytest.SetNow`: once per day for a release build; nothing for `DO_NOT_TRACK=1`, development builds, housekeeping invocations in both flag orders and the version shorthands; one for a watch session; and `runCounted`'s streams and exit code equal `run`'s in every case. The harness environment test pins the new entry.

### Governance and docs (`fab/project/constitution.md`, `fab/project/context.md`, `README.md`)

The constitution (now 2.1.0) names the telemetry module among the non-stdlib modules with its stated reason, describes the ping's place in the Fast Startup rule, and records the sender's notice as the one exception to the rule that the process streams are opened only in `cmd/tu`. `context.md` lists the third module. The README has a short Telemetry section: what is sent, how to turn it off, and links to the public numbers and the contract.

## Tasks

- [x] Adopted: implementation authored outside the pipeline (see branch `261206-b8bm-telemetry-ping`). <!-- rework: review cycle 1 — housekeeping was decided from argv[0], so `tu --no-color help` and `tu --skip-brew-update update` could ping; decide it from the parsed request and cover both flag orders. README: separate the daily count from request retries. -->

## Acceptance

- [x] Adopted: code already authored; a diff-only review runs in this pipeline.

## Assumptions

0 assumptions.

## Deferred Findings

- should-fix — `docs/memory/command/entry-point.md:55` — Three reference pages still describe the previous behavior. Document the sender’s one-time stderr notice at the command edge, include the telemetry module in docs/memory/build/toolchain.md:17 and its dependency decision, and include DO_NOT_TRACK=1 in the exact harness environment at docs/memory/harness/matrix-and-staging.md:48.
