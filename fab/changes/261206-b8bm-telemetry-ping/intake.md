# Intake: Shared Telemetry Ping

**Change**: 261206-b8bm-telemetry-ping
**Created**: 2026-12-06

## Origin

Adopted from the branch `261206-b8bm-telemetry-ping` (created as the `wt` worktree branch `telemetry-ping` from `origin/main` @ `e4ebb01`; no PR existed at adoption). The code was authored off-pipeline and is being brought in via `/fab-adopt`.

The request, one-shot, from the toolkit orchestrator acting for the maintainer:

> Add the shared telemetry ping to the `tu` CLI. Every tool in the HexoKit toolkit reports, at most once per UTC day it is used, that it ran: its name, version, the machine's OS and CPU type, how it was installed, and a random ID shared by the tools on that machine. The rules live in one Go library that each tool imports (`github.com/sahil87/shll/src/telemetry` v0.1.0). Only the shipped `tu` binary pings. Start the ping in `main` with tool name `tu` and the ldflags-stamped version, call `Wait` on every path that ends the process, put the two calls behind one small function a test can drive. Find invocations another program makes that are not use of the tool. Make no other behaviour change. Add a short README note. Record the constitution's Principle IV reasoning and update the sentence that lists the only non-stdlib modules.

The human-confirmation checkpoint of `/fab-adopt` was answered by the orchestrator's brief: the maintainer was not available, and the facts in the brief are treated as confirmed. Decisions the brief left to the implementer are recorded as graded assumptions below.

## Why

The toolkit has no way to know which of its tools are used, on what platforms, at which versions. Each tool reporting one small daily ping answers that, and the numbers are public at https://telemetry.hexokit.com.

The rules of that ping are a privacy promise: what is sent, how often, when nothing is sent, how to turn it off, and that a notice comes first. If each of the eight tools implemented them separately they would drift, and a drift is a broken promise. So the rules exist once, in a dependency-free Go module that every tool imports, pinned to a public contract (`contract-v1.md`). `tu` adopts that module instead of writing its own sender.

Without this change `tu` is the gap in the toolkit's numbers, or, worse, gets a hand-rolled sender later that disagrees with the other seven.

## What Changes

### The wiring: `src/go/cmd/tu/telemetry.go` (new), `src/go/cmd/tu/main.go`

`main` now exits through one function that brackets `run` with the two library calls:

```go
const telemetryTool = "tu"

func runCounted(args []string, stdout, stderr io.Writer) int {
	var ping *telemetry.Run // Wait is a no-op on a nil Run
	if !skipUsagePing(args) {
		ping = telemetry.Start(telemetryTool, version, args)
	}
	code := run(args, stdout, stderr)
	ping.Wait()
	return code
}

func skipUsagePing(args []string) bool {
	req, usageErr := command.Parse(args)
	if usageErr != nil {
		return false
	}
	return req.Version || (req.Command != "" && telemetry.Housekeeping([]string{req.Command}))
}

func main() { os.Exit(runCounted(os.Args[1:], os.Stdout, os.Stderr)) }
```

- `Start` returns at once. When a ping is due it runs in a goroutine under the library's 5 s request deadline. `Wait` gives it at most 300 ms.
- `main` holds the only `os.Exit` in `cmd/tu` and `internal/`, and `run` and everything below it return exit codes, so every path that ends the process normally passes `Wait`: one-shot data commands, the setup and sync commands, usage errors, and the watch loop when it hands the terminal back.
- `run` is unchanged. Existing tests call `run` directly and never reach the sender.
- Only `cmd/tu` imports the module. `fakeccusage`, `fakegit`, `tudiff` and `turepair` do not ping.

### What counts as use

The library decides the shared rules: at most one ping per UTC day; nothing from a development build (a version that is not `x.y.z`, leading `v` accepted — so `just go-build`'s `git describe` stamp between tags, e.g. `v0.12.4-10-ge4ebb01`, never sends), when `CI` is set, when `DO_NOT_TRACK` is set to anything but `0`, or after `shll telemetry disable`; nothing until 24 hours after a one-time notice; and nothing for housekeeping invocations (`telemetry.Housekeeping`: first argument `shell-init`, `completion`, `__complete`, `help-dump`, `help`, `version`, `update`, or any `--help`/`-h`/`--version`).

Invocations of `tu` made by another program were audited:

| Invocation | Made by | Counted? |
|---|---|---|
| `tu shell-init <shell>` | the user's rc file / `shll shell-init` in every new shell | No — library housekeeping |
| `tu --version` | `shll version`, `shll doctor`, `shll telemetry status`, the install probe, `scripts/package-go.sh` smoke test | No — library housekeeping |
| `tu update` | `shll update` | No — library housekeeping |
| `tu help-dump` | the site's help pull | No — library housekeeping |
| `tu -v`, `tu -V`, and any housekeeping command written after a global flag (`tu --no-color help`) | a person; the same version, help, update paths | No — tu's own rule, see below |
| `tu skill` | `shll skill tu`, when an agent asks for tu's usage bundle | Yes — see assumption 4 |
| every data command, `status`, `sync`, `init-*`, `-w` | a person or an agent | Yes |

The emitted completion scripts are static: they call `compgen`/`_values` over fixed word lists and never run `tu`, so pressing Tab invokes nothing. tu installs no prompt hook, status-line hook, or scheduled job, and it never re-invokes itself (it executes only `ccusage`, `git` and `brew`).

**tu's own rule.** The library looks for a housekeeping verb in the first raw argument. tu's grammar strips global flags before it finds the command, so `tu --no-color help`, `tu --skip-brew-update update` and `tu --json help-dump` are the same invocations as their flag-last forms, and `-v` and `-V` are version requests exactly like `--version` (the library's list holds only `--version`, because `-v` means something else in other tools). `skipUsagePing` therefore decides from the parsed request: no ping when `command.Parse` succeeds and the request is a version request (the toolkit `version` standard says the version path must do no network I/O) or its command is one the library's own `Housekeeping` names. The library is asked with the parsed command, so the verb list is not copied into tu. A usage error leaves the decision to the library on the raw arguments. `internal/command` is not changed.

The first version of this change compared raw arguments only; review found that flag-first housekeeping could ping, and the rule above is the rework.

### Output Stability

No command's stdout, stderr or exit code changes. The one new thing a user can see is the library's one-time notice: printed to stderr, once per machine across all toolkit tools, only by a release build, only when stderr is a terminal, and never for a housekeeping or version invocation. Piped and captured runs are byte-identical to before.

### The harness is made telemetry-inert: `src/go/internal/harness/diff.go`, `src/go/cmd/tudiff/live.go`

The differential harness builds each child's environment from scratch, so neither `CI` nor `DO_NOT_TRACK` reaches the `tu` it runs, and its tty cases give `tu` a terminal for stderr. A `bin/tu` built on an exact release tag (`git describe` prints `v0.12.5`) is a release build. Measured before the fix: against a `v0.12.5`-stamped binary, 75 of 76 tty cases went red because the notice printed into the transcript.

`harness.TelemetryOff` (`"DO_NOT_TRACK=1"`) is now part of `BuildEnv` and of the live runner's `childEnv`. After the fix the same `v0.12.5`-stamped binary is 454/454 green. This is maintainer tooling; it changes nothing the shipped binary does.

### The module: `src/go/go.mod`, `src/go/go.sum`

`require github.com/sahil87/shll/src/telemetry v0.1.0`. The module is standard-library only (`go 1.21`), so the dependency graph gains exactly one node.

Cost, measured with the release recipe's flags (`CGO_ENABLED=0 go build -ldflags "-X main.version=…" ./cmd/tu`, go 1.27.4), same version stamp before and after:

| Target | Before | After | Growth |
|---|---|---|---|
| linux/amd64 | 6,685,712 | 11,923,784 | +5,238,072 (+78%) |
| linux/arm64 | 6,290,321 | 10,989,404 | +4,699,083 (+75%) |
| darwin/arm64 | 6,202,898 | 11,278,306 | +5,075,408 (+82%) |
| darwin/amd64 | 6,589,216 | 12,054,960 | +5,465,744 (+83%) |

The growth is `net/http` and `crypto/tls`, which `tu` did not link before. Startup of `tu --version` moved from about 1.5 ms to about 1.7 ms.

### Tests: `src/go/cmd/tu/telemetry_test.go` (new), `src/go/internal/harness/diff_test.go`

All through `runCounted`, with `telemetrytest.Isolate` (a local `httptest` collector as the endpoint, a temporary `HOME`, `CI` and `DO_NOT_TRACK` cleared) and `telemetrytest.SetNow`:

- a release build pings once per day: second run the same day sends nothing, the next day sends again; the request's `User-Agent` is `tu/1.2.3`;
- a table of what counts: the usage snapshot, `status`, `skill` (each also after a global flag), `DO_NOT_TRACK=0` and an unknown argument send one; `DO_NOT_TRACK=1`, a `dev` build, a `git describe` build, and `shell-init`, `help`, `-h`, `help-dump`, `update`, `--version`, `-v`, `-V` in both flag orders send none and leave no telemetry file;
- every row asserts `runCounted`'s streams and exit code equal `run`'s;
- a watch session (through the existing watch seams) sends one.

`TestBuildEnvExact` pins `DO_NOT_TRACK=1` in the harness environment. No payload is read, printed or logged anywhere.

### Governance and docs: `fab/project/constitution.md`, `fab/project/context.md`, `README.md`

- Constitution Principle IV listed `x/term` and `x/sys` as "the only non-stdlib modules today". That sentence now names the telemetry module and its stated reason, and one sentence describes the ping's place in the startup rule. The Go Conventions sentence that says the process streams are opened only in `cmd/tu` gains the one exception (the sender's notice). Version 2.0.0 → 2.1.0, amended 2026-12-06.
- `context.md`'s stack line lists the third module.
- README gains a `## Telemetry` section above `## CI / branch protection`: what is sent, that no usage or cost data is, the two ways to turn it off, and absolute links to the dashboard and the contract (readme-extraction standard rule 5).

### How the constitution's rules are met

- **I. Single-Purpose CLI.** The ping is not a feature of `tu`: it adds no command, flag or output. It is the toolkit's shared instrumentation.
- **II. Graceful Degradation.** The library never returns an error, recovers its own panics, and never blocks beyond `Wait`'s 300 ms; an unreachable collector costs one wait per 15 minutes, not one per run.
- **III. Single Static Binary.** `CGO_ENABLED=0` builds for all four targets; the linux binary is `statically linked` (`file`), `not a dynamic executable` (`ldd`). No runtime dependency is added to the formula.
- **IV. Fast Startup.** The library has no `init()` and its package-level variables are tables, a sentinel error, function values and an `http.Client` literal: no I/O, exec or network at package initialization. `Start` reads the shared config and tu's send marker (and, on the first run of a day, the notice record) and returns; the request runs beside the command under a 5 s deadline; `Wait` holds the exit at most 300 ms on the run that sends. Stated reason for the module: the telemetry rules must be identical in all eight tools and are a privacy promise, so they are one shared, dependency-free library.
- **Go Conventions.** "Errors are returned, not printed" and code-quality's "swallowing errors silently" are about tu's own code; the library's API returns no error by contract, so there is nothing for `cmd/tu` to swallow. `telemetryTool` is a named constant.
- **Files outside tu's own directories.** The sender keeps `~/.config/shll/telemetry.json` (install ID and opt-out; a fixed path, not XDG, matching the config-home standard's determinism rule) and droppable send markers under `$XDG_STATE_HOME/shll/telemetry/` (default `~/.local/state/shll/telemetry/`). They belong to the shared library, not to tu's config root `~/.config/tu/`.

## Affected Memory

- `toolkit/telemetry`: (new) the usage ping — `runCounted`, tool name and version source, what counts and what does not, tu's `-v`/`-V` rule, the notice, the files the sender keeps, how tests isolate it
- `command/entry-point`: (modify) `main` exits through `runCounted`; the "only writer of the process streams" statement gains the sender's notice as its one exception
- `build/toolchain`: (modify) three direct dependencies, not two; the binary-size cost of the third
- `harness/matrix-and-staging`: (modify) `BuildEnv` adds `DO_NOT_TRACK=1` (`harness.TelemetryOff`)
- `harness/live`: (modify) the live runner's `childEnv` adds the same entry

## Impact

- Shipped binary: `cmd/tu` only. One new file (`telemetry.go`, 38 lines) and a one-line change in `main`.
- Harness: one constant and two environment entries; one test line.
- Tests: one new file, three test functions, 27 table rows.
- Dependencies: one module, standard-library only. Binary grows by about 5 MB per target.
- Governance: constitution 2.1.0.
- Not touched: help text, completions, `docs/site/skill.md`, golden files, the release scripts and workflows. No tag, no release.

## Open Questions

- A `tu -w` session that stays open across UTC midnight is counted on the day it started only: `Start` is called once per process. Counting each day would need a second call inside the watch loop, which the library's CLI API does not describe. Left as is.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Tool name `tu`, version from `main.version`, module `github.com/sahil87/shll/src/telemetry` v0.1.0, only `cmd/tu` pings | Stated in the request; `tu` is in the contract's tool allowlist | S:95 R:90 A:95 D:95 |
| 2 | Certain | One wrapper around `run` is enough for "every path that ends the process" | `main` holds the only `os.Exit` outside the harness; verified by grep over `cmd/tu` and `internal/` | S:85 R:90 A:95 D:90 |
| 3 | Confident | Version requests (`--version`, `-v`, `-V`) and housekeeping commands are recognised from the parsed request, in any flag order | tu's grammar finds the command after stripping flags; the toolkit `version` standard forbids network I/O on the version path; the library checks only the first raw argument and only `--version` | S:60 R:90 A:85 D:75 |
| 4 | Confident | `tu skill` counts as use | The request says to count when unsure and skip only clear plumbing; `skill` is a toolkit-wide verb absent from the shared housekeeping list, so skipping it in tu alone would make tu disagree with the other tools. Whether it belongs on that list is a library decision | S:55 R:90 A:60 D:55 |
| 5 | Certain | The harness sets `DO_NOT_TRACK=1` for the `tu` it runs | Measured: a release-stamped binary turns 75 tty cases red without it; the harness is maintainer tooling and its environment is already built from scratch | S:50 R:90 A:90 D:80 |
| 6 | Confident | Constitution version 2.1.0, not 2.0.1 | The amendment names a new sanctioned module and one exception to the single-writer rule, which is more than a wording fix; earlier additions were minor bumps | S:50 R:95 A:70 D:60 |
| 7 | Confident | The Go Conventions single-writer sentence is amended, not only Principle IV | The request asks for any rule the change touches to be handled the same way; a notice written by the library would otherwise contradict "opened only in `cmd/tu`" | S:55 R:95 A:75 D:65 |
| 8 | Confident | The wiring lives in its own file `telemetry.go` with `telemetry_test.go` beside it | The Test Location clause pairs a test file with the file it tests; `syncfetch.go`/`syncfetch_test.go` is the precedent in `cmd/tu` | S:50 R:95 A:85 D:75 |
| 9 | Confident | A multi-day `tu -w` session is counted once | The library's CLI API is one `Start` per process; a per-day call inside the loop would be new design | S:40 R:80 A:50 D:45 |

9 assumptions (3 certain, 6 confident, 0 tentative, 0 unresolved).
