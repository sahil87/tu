---
type: memory
description: "Shared usage telemetry for the shipped tu CLI. Covers invocation eligibility, the daily report and retries, the terminal notice, opt-out and state files, and test isolation."
---
# Shared Telemetry

**Domain**: toolkit

## Overview

The shipped `tu` binary uses the HexoKit toolkit's shared sender. The sender follows the [telemetry contract](https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md).

## Requirements

### Requirement: Command lifecycle

`runCounted` in `src/go/cmd/tu/telemetry.go` starts eligible requests with tool name `tu`, the ldflags-stamped `main.version`, and the original arguments. The request runs alongside `run` with a 5-second request deadline. After `run` returns, `Wait` gives the sender up to 300 ms to finish before cancelling an in-flight request. `main` exits with `run`'s code. A watch session makes this decision once at startup. See the [command entry point](/command/entry-point.md). (b8bm)

### Requirement: Invocation eligibility

`skipUsagePing` uses `command.Parse`. A successful parse skips the sender for a version request (`--version`, `-V`, or `-v`) or when `telemetry.Housekeeping` recognizes the parsed command. The rule covers `help`, `help-dump`, `update`, and `shell-init` even with global flags before the verb. Usage errors and all other invocations reach `telemetry.Start`, which applies its own housekeeping rules to the original arguments. Data commands, `status`, `skill`, setup, `sync`, and watch are eligible uses. (b8bm)

#### Scenario: Flags precede a housekeeping command

- **GIVEN** an eligible release build with telemetry enabled
- **WHEN** `tu --skip-brew-update update` or `tu update --skip-brew-update` runs
- **THEN** `runCounted` skips `telemetry.Start` and returns the update command's result

### Requirement: Daily limit and notice

The sender accepts `x.y.z` release versions with an optional leading `v`. A non-empty `CI`, a non-empty `DO_NOT_TRACK` value other than `0`, or `shll telemetry disable` suppresses sending. The first eligible run can print the toolkit's one-time notice directly to terminal stderr. Sending starts at least 24 hours after the shared notice is recorded. The sender returns no command error. (b8bm)

Each UTC day is recorded at most once for `tu`. A successful response or permanent rejection closes the day. A timeout, rate limit, or server error leaves the day open, with a 15-minute retry interval before a later eligible run can attempt again. (b8bm)

### Requirement: Shared state and isolated tests

`$HOME/.config/shll/telemetry.json` holds the shared install ID and opt-out. The sender keeps `notice.json` and the tool's `tu.json` state under `$XDG_STATE_HOME/shll/telemetry/` when `XDG_STATE_HOME` is absolute and under `$HOME/.local/state/shll/telemetry/` otherwise. (b8bm)

`telemetry_test.go` uses `telemetrytest.Isolate` for a temporary home and a local `httptest` collector, and `telemetrytest.SetNow` to pin the sender's clock. The collector records request counts and the `User-Agent` header. The wiring tests check the UTC day boundary, skipped invocations, a watch session, and parity with `run`'s streams and exit code. The differential and live harnesses set `DO_NOT_TRACK=1` for their `tu` children. See the [harness environment](/harness/matrix-and-staging.md). (b8bm)

## Design Decisions

### Use the parsed request for housekeeping

**Decision**: Ask the shared sender about the parsed command and handle parsed version requests at the command edge.
**Why**: The grammar strips global flags before finding the verb. The toolkit version standard requires the version path to be purely local, including the `-v` and `-V` shorthands.
**Rejected**: Classifying valid commands by the raw first argument misses commands with leading global flags. Copying the housekeeping verbs into `tu` creates a second list to maintain.
*Introduced by*: 261206-b8bm-telemetry-ping
