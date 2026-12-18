---
type: memory
description: "Shared usage telemetry for the shipped tu CLI. Covers invocation eligibility, the local use record and the background uploader, the terminal notice, opt-out and state files, the no-network-code guard, and test isolation."
---
# Shared Telemetry

**Domain**: toolkit

## Overview

The shipped `tu` binary uses the HexoKit toolkit's shared telemetry library (`github.com/sahil87/shll/src/telemetry`). `tu` makes no network request for telemetry: the library records a use in a local file and starts `shll telemetry flush` in the background, and that uploader sends the report defined by the [telemetry contract](https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md).

## Requirements

### Requirement: Command lifecycle

`runCounted` in `src/go/cmd/tu/telemetry.go` calls `telemetry.Start` for eligible requests with tool name `tu`, the ldflags-stamped `main.version`, and the original arguments, then runs `run`, then calls `Wait`. `Start` returns at once and makes no network request. `Wait` has nothing to wait for in the shipped binary, so `tu` does not wait at exit. `main` exits with `run`'s code. A watch session makes this decision once at startup. See the [command entry point](/command/entry-point.md). (b8bm)

### Requirement: Local record and background uploader

For a counted run, `Start` writes the use into `tu.json` in the telemetry state directory (the UTC day, the release version, and the install channel) and starts `shll telemetry flush` as a detached child process in its own session, with the null device for its input and output. `tu` never waits for that process or reads its output. The library looks `shll` up on `PATH` and starts nothing when it is absent.

The uploader is started at most once per UTC day for `tu`, and again only after 15 minutes while the use is still unsent; the library keeps the time of the last start beside the recorded use. `shll telemetry flush` and the HexoKit daemon send recorded uses. On a machine with neither, or with an `shll` too old to know `telemetry flush`, the use is recorded and never sent. A use that is not sent on its own UTC day is dropped. The install ID is created by the uploader, not by `tu`.

#### Scenario: No shll on the machine

- **GIVEN** an eligible release build with telemetry enabled and no `shll` on `PATH`
- **WHEN** `tu` runs a counted command
- **THEN** the use is recorded in `tu.json`, no process is started, no request is made, and the command's output and exit code are unchanged

### Requirement: No network code in the binary

The tool-side telemetry package links no network code, and nothing else in `cmd/tu` makes a network request. `TestTuLinksNoNetworkCode` in `src/go/cmd/tu/telemetry_test.go` runs `go list -deps ./cmd/tu` for the four release targets with `CGO_ENABLED=0` and fails when `net/http` or `crypto/tls` appears. See [toolchain](/build/toolchain.md).

### Requirement: Invocation eligibility

`skipUsagePing` uses `command.Parse`. A successful parse skips the library for a version request (`--version`, `-V`, or `-v`) or when `telemetry.Housekeeping` recognizes the parsed command. The rule covers `help`, `help-dump`, `skill`, `update`, and `shell-init` even with global flags before the verb. Usage errors and all other invocations reach `telemetry.Start`, which applies its own housekeeping rules to the original arguments (a first argument that is a housekeeping verb or `-v`, or any `--help`, `-h`, or `--version`). Data commands, `status`, setup, `sync`, and watch are eligible uses. An invocation that is not counted records nothing and starts no process. (b8bm)

#### Scenario: Flags precede a housekeeping command

- **GIVEN** an eligible release build with telemetry enabled
- **WHEN** `tu --skip-brew-update update` or `tu update --skip-brew-update` runs
- **THEN** `runCounted` skips `telemetry.Start` and returns the update command's result

#### Scenario: The skill bundle after a global flag

- **GIVEN** an eligible release build with telemetry enabled
- **WHEN** `tu skill` or `tu --no-color skill` runs
- **THEN** `runCounted` skips `telemetry.Start`, no use is recorded, and the bundle is printed

### Requirement: Daily limit and notice

The library accepts `x.y.z` release versions with an optional leading `v`. A non-empty `CI`, a non-empty `DO_NOT_TRACK` value other than `0`, or `shll telemetry disable` suppresses both recording and sending; each rule applies when `tu` records and again when the uploader sends. The first eligible run can print the toolkit's one-time notice directly to terminal stderr. Recording starts at least 24 hours after the shared notice is recorded. The library returns no command error. (b8bm)

Each UTC day is counted at most once for `tu`. A successful response or permanent rejection to the uploader closes the day. A timeout, rate limit, or server error leaves the day open, and a later eligible run starts the uploader again once 15 minutes have passed. (b8bm)

### Requirement: Shared state and isolated tests

`$HOME/.config/shll/telemetry.json` holds the shared install ID and opt-out. The library keeps `notice.json` and the tool's `tu.json` state under `$XDG_STATE_HOME/shll/telemetry/` when `XDG_STATE_HOME` is absolute and under `$HOME/.local/state/shll/telemetry/` otherwise. `tu.json` holds the last day answered for and, until it is sent, the recorded use. (b8bm)

`telemetry_test.go` uses `telemetrytest.Isolate` for a temporary home and a local `httptest` collector, and `telemetrytest.SetNow` to pin the library's clock. Under `Isolate` the upload runs inside the test process instead of a background `shll`, so a recorded use arrives at the collector as one request, and `Wait` gives that in-process upload up to 300 ms. The collector records request counts and the `User-Agent` header. The wiring tests check the UTC day boundary, skipped invocations (which leave neither `tu.json` nor an install ID behind), a watch session, and parity with `run`'s streams and exit code. The differential and live harnesses set `DO_NOT_TRACK=1` for their `tu` children, which keeps harness runs from recording uses and starting the uploader. See the [harness environment](/harness/matrix-and-staging.md). (b8bm)

## Design Decisions

### Use the parsed request for housekeeping

**Decision**: Ask the shared library about the parsed command and handle parsed version requests at the command edge.
**Why**: The grammar strips global flags before finding the verb, and the library sees only the original arguments. The toolkit version standard requires the version path to be purely local, including the `-v` and `-V` shorthands, so a version request records nothing and starts no process.
**Rejected**: Classifying valid commands by the raw first argument misses commands with leading global flags. Copying the housekeeping verbs into `tu` creates a second list to maintain.
*Introduced by*: 261206-b8bm-telemetry-ping
