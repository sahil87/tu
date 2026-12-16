# Plan: Delegate `tu update` to `shll` & Upload Release `checksums.txt`

**Change**: 261216-efli-shll-update-delegate-and-checksums
**Intake**: `intake.md`

## Requirements

### Toolkit: `tu update` Delegation and Fallback

#### R1: Install classification and `Shll` driver seam
`internal/toolkit/update.go` MUST classify `shll`-managed installs via `IsShllInstall(resolvedExe string) bool` — returning `true` when `filepath.ToSlash(resolvedExe)` contains `"/shll/libexec/"` or `"/shll/bin/"` — and MUST preserve the narrow `IsBrewInstall(resolvedExe string) bool` predicate (`strings.Contains(resolvedExe, "/Cellar/tu/")`). It MUST provide a `ShllSiblingBinary(resolvedExe string) string` helper that derives `<prefix>/shll/bin/shll` from a `shll`-managed path (or `""` otherwise), and an injected `Shll` driver interface (`LookPath() (string, error)` and `Update(ctx context.Context, shllPath string, stdin io.Reader, stdout, stderr io.Writer) error`) with `ShllExec` running `exec.CommandContext(ctx, shllPath, "update", "tu")` with streams passed through and no direct stdout/stderr writes in `internal/`.

- **GIVEN** a resolved executable path `/home/user/.local/share/shll/libexec/tu/0.12.10/tu` or `/home/user/.local/share/shll/bin/tu`
- **WHEN** `IsShllInstall` and `ShllSiblingBinary` are called
- **THEN** `IsShllInstall` returns `true` and `ShllSiblingBinary` returns `/home/user/.local/share/shll/bin/shll`
- **AND** for `/opt/homebrew/Cellar/tu/0.12.10/bin/tu`, `IsShllInstall` returns `false` and `IsBrewInstall` returns `true`

#### R2: Delegate `tu update` up to `shll update tu`
When `tu update` runs on a `shll`-managed or Homebrew-installed binary and `shll` is available on `PATH` (or at the sibling `<shll-root>/bin/shll` path for a `shll`-managed binary when `shll` is absent from `PATH`), `cmd/tu` MUST delegate to `shll update tu` streaming `stdin`, `stdout`, and `stderr` cleanly and returning `shll`'s exit code (`0` on success, child's exit code on `*exec.ExitError`, or `1` with an error line on `stderr` if `shll` fails to start). When delegating, `--skip-brew-update` MUST be accepted silently as a no-op and MUST NOT be forwarded to `shll`.

- **GIVEN** `tu` resolves under `/shll/libexec/` or `/Cellar/tu/` and `shll` is found on `PATH`
- **WHEN** `tu update` or `tu update --skip-brew-update` runs
- **THEN** `shll update tu` is executed with stdio passed through, `brew` is never invoked, and `tu` exits with `shll`'s exit code

- **GIVEN** `tu` resolves under `/shll/libexec/` and `shll` is neither on `PATH` nor present at the sibling `<shll-root>/bin/shll`
- **WHEN** `tu update` runs
- **THEN** an actionable error naming `shll` and `https://hexokit.com/install` is written to `stderr` and `tu` exits `1`

#### R3: Preserve standalone Homebrew fallback and `--help` / `--skip-brew-update` contracts
When `tu update --help` or `tu update -h` is invoked (with `-h`/`--help` anywhere in args), `cmd/tu` MUST print `command.FullHelp` to `stdout` and exit `0` without invoking `shll` or `brew`. When `tu` resolves under `/Cellar/tu/` and `shll` is NOT on `PATH`, `cmd/tu` MUST run the existing Homebrew update flow (`CurrentVersionLine`, `CheckLatest`, `UpToDate`, `UpdatingLine`, `Upgrade`, `UpdatedLine`) preserving SIGTERM-graceful metadata timeouts (600s/60s + 10s `WaitDelay`), unbounded `brew upgrade tu` with `HOMEBREW_NO_ASK=1`, `--skip-brew-update` tap-refresh skip, and frozen error messages.

- **GIVEN** `tu` resolves under `/opt/homebrew/Cellar/tu/0.12.10/bin/tu` and `shll` is not on `PATH`
- **WHEN** `tu update --skip-brew-update` runs
- **THEN** `brew update` is skipped, `brew info --json=v2 tu` runs, and if outdated `brew upgrade tu` runs with `HOMEBREW_NO_ASK=1`

#### R4: Degrade cleanly for unmanaged / dev builds
When `tu` resolves outside both `shll` and `/Cellar/tu/` (or `os.Executable()` / `EvalSymlinks` fails), `tu update` MUST print `NotManagedInstallLines(version)` to `stdout`, leave `stderr` empty, invoke neither `shll` nor `brew`, and exit `0`:
```
tu <DisplayVersion> was not installed via shll or Homebrew.
Update manually, or reinstall with: curl -fsSL https://hexokit.com/install | sh
```

- **GIVEN** `tu` runs from a dev build, `go test` binary, or dogfood install outside `shll/` and `/Cellar/tu/`
- **WHEN** `tu update` runs
- **THEN** stdout contains the two `NotManagedInstallLines` lines, stderr is empty, and exit code is `0`

### Build: Release `checksums.txt` Asset

#### R5: Generate and attach `checksums.txt` in release pipeline
`scripts/package-go.sh` MUST generate `dist/checksums.txt` covering all four platform archives (`tu-go-darwin-amd64.tar.gz`, `tu-go-darwin-arm64.tar.gz`, `tu-go-linux-amd64.tar.gz`, `tu-go-linux-arm64.tar.gz`) in `LC_ALL=C` sorted order using standard two-space `sha256sum` format (`<64-hex>  <filename>`) while retaining `dist/tu-go-SHA256SUMS`. `.github/workflows/release.yml` MUST attach `dist/checksums.txt` to the GitHub Release in `gh release create` alongside the four tarballs and `dist/tu-go-SHA256SUMS`.

- **GIVEN** `just go-package` runs after `just go-build-all`
- **WHEN** packaging finishes
- **THEN** `dist/checksums.txt` exists with 4 lines in `LC_ALL=C` sorted order matching the four `tu-go-<os>-<arch>.tar.gz` archives and `dist/tu-go-SHA256SUMS` remains present
- **AND** `.github/workflows/release.yml` uploads `dist/checksums.txt` in `gh release create`

### Non-Goals

- Changing `command.FullHelp`, shell completion scripts (`completions/tu.{bash,zsh,fish}`), or `docs/site/skill.md` / `src/go/internal/toolkit/skill.md` — all are pinned byte-for-byte by `harness/golden/run/` under `just go-diff`.
- Removing `dist/tu-go-SHA256SUMS` — retained for `scripts/dogfood-install.sh` and existing consumers.
- Adding new Go module dependencies (`src/go/go.mod` remains unchanged).

### Design Decisions

#### Injected `Shll` driver seam beside `Brew`
**Decision**: Add a `Shll` interface (`LookPath`, `Update`) with `ShllExec` in `internal/toolkit/update.go` and a pure `runUpdateWith` dispatch helper in `cmd/tu/main.go`.
**Why**: Preserves the constitution's Go Conventions (I/O seams below `cmd/tu`, nothing under `internal/` prints to `os.Stdout`/`os.Stderr`) and makes all 7 update branches deterministically unit-testable without invoking real `shll` or `brew`.
**Rejected**: Calling `exec.LookPath`/`exec.Command` directly in `cmd/tu`'s `runUpdate` (untestable across all path classifications without mutating real `PATH` or symlinks).
*Introduced by*: 261216-efli-shll-update-delegate-and-checksums

#### Sibling `shll` fallback before failing on `shll`-managed installs
**Decision**: When `IsShllInstall(resolved)` is true and `shll` is not on `PATH`, probe the sibling `<shll-root>/bin/shll` path before failing with exit 1 on stderr.
**Why**: Invoking `/path/to/shll/bin/tu update` without `shll/bin` on `PATH` still works seamlessly, while a genuinely missing `shll` binary reports a truthful error instead of falsely claiming `tu` was not installed via `shll`.
**Rejected**: Falling through to `NotManagedInstallLines` (exit 0) for a binary clearly living under `shll/libexec/` (misleading message and false success).
*Introduced by*: 261216-efli-shll-update-delegate-and-checksums

## Tasks

### Phase 1: Core Implementation

- [x] T001 Implement `IsShllInstall`, `ShllSiblingBinary`, `Shll`/`ShllExec`, `shllUpdateCmd`, `ShllExitCode`, and `NotManagedInstallLines` in `src/go/internal/toolkit/update.go`, with unit tests in `src/go/internal/toolkit/update_test.go` <!-- R1, R2, R4 -->
- [x] T002 Update `runUpdate` and extract testable `runUpdateWith` in `src/go/cmd/tu/main.go` to wire `shll` delegation, sibling probe, Homebrew fallback, and off-managed guidance, with full branch-matrix tests in `src/go/cmd/tu/main_test.go` <!-- R1, R2, R3, R4 -->
- [x] T003 [P] Generate `dist/checksums.txt` alongside `dist/tu-go-SHA256SUMS` in `scripts/package-go.sh` and attach `dist/checksums.txt` in `.github/workflows/release.yml` <!-- R5 -->

### Phase 2: Verification

- [x] T004 Run `just go-lint`, `just go-test`, `just go-diff`, `just go-build`, and `bash -n scripts/package-go.sh` and verify all checks pass cleanly <!-- R1, R2, R3, R4, R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `IsShllInstall`, `ShllSiblingBinary`, `Shll`/`ShllExec`, and `ShllExitCode` exist in `src/go/internal/toolkit/update.go` with `IsBrewInstall` (`/Cellar/tu/`) preserved
- [x] A-002 R2: `tu update` delegates to `shll update tu` with stdio passed through and exit code preserved when `shll` is found and binary is `shll`-managed or Homebrew-installed
- [x] A-003 R3: `tu update` preserves `--help`/`-h` discovery and `/Cellar/tu/` Homebrew fallback (including `--skip-brew-update`, SIGTERM bounds, and `HOMEBREW_NO_ASK=1`) when `shll` is absent
- [x] A-004 R4: Unmanaged/dev binaries print `NotManagedInstallLines(version)` to stdout, empty stderr, exit 0
- [x] A-005 R5: `scripts/package-go.sh` generates `dist/checksums.txt` over all 4 platform tarballs in `LC_ALL=C` sorted order while retaining `dist/tu-go-SHA256SUMS`, and `.github/workflows/release.yml` attaches `dist/checksums.txt` in `gh release create`

### Behavioral Correctness

- [x] A-006 R2: `--skip-brew-update` is silently accepted as a no-op when delegating to `shll update tu` (not forwarded to `shll`)
- [x] A-007 R3: `just go-diff` passes with zero golden drift (`command.FullHelp`, `completions/*`, and `skill.md` untouched)

### Scenario Coverage

- [x] A-008 R1: Unit tests in `src/go/internal/toolkit/update_test.go` cover `IsShllInstall`, `ShllSiblingBinary`, `shllUpdateCmd`, `ShllExitCode`, and `NotManagedInstallLines`
- [x] A-009 R2: Unit tests in `src/go/cmd/tu/main_test.go` cover all `runUpdateWith` branches (help, shll+PATH, shll+--skip-brew-update, shll non-zero exit, brew+shll migration, brew without shll fallback, shll without shll binary error, dev/unmanaged)

### Edge Cases & Error Handling

- [x] A-010 R2: `shll`-managed binary with `shll` absent from `PATH` probes sibling `<shll-root>/bin/shll` first, and if still missing prints an actionable error on stderr and exits 1
- [x] A-011 R2: Failed `shll` start (non-`*exec.ExitError`) writes an error to stderr and exits 1; `*exec.ExitError` preserves the child's exit code without duplicating stderr noise

### Code Quality

- [x] A-012 Pattern consistency: New code follows existing `Brew`/`BrewExec` seam style, Go Conventions (no printing to `os.Stdout`/`os.Stderr` in `internal/`, no I/O in `init()`), and passes `just go-lint`
- [x] A-013 No unnecessary duplication: Existing helpers (`DisplayVersion`, `BrewExec`, `CheckLatest`, `Upgrade`, `writeLines`) are reused; functions remain focused (<50 lines)
- [x] A-014 Test integrity: Tests verify the specified behavior using standard `testing` package without new dependencies

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None — this change adds new functionality without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `Shll` interface + `ShllExec` in `internal/toolkit/update.go` and `runUpdateWith` in `cmd/tu/main.go` | Mirrors `Brew`/`BrewExec` precedent and satisfies Constitution Go Conventions (no printing in `internal/`, unit-testable without real `shll`/`brew`) | S:85 R:90 A:95 D:90 |
| 2 | Confident | Probe sibling `<shll-root>/bin/shll` via injectable `fileExists` / `os.Stat` before failing with exit 1 when `IsShllInstall` is true and `LookPath` fails | Keeps direct `/path/to/shll/bin/tu update` working without `PATH`, and makes the sibling check deterministically testable | S:60 R:85 A:85 D:70 |
| 3 | Confident | Rename `NotBrewInstallLines` to `NotManagedInstallLines` (no callers outside `cmd/tu/main.go` and `update_test.go`) | Clean naming with zero dead code or unused compatibility wrappers | S:70 R:95 A:90 D:80 |

3 assumptions (1 certain, 2 confident, 0 tentative).
