# Intake: Delegate `tu update` to `shll` & Upload Release `checksums.txt`

**Change**: 261216-efli-shll-update-delegate-and-checksums
**Created**: 2026-12-16

## Origin

> Execute step U5 (Flip tu update to delegate up to shll update tu + upload checksums.txt in .github/workflows/release.yml) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md. Read the whole plan first (Decisions and Rules bind you), then implement only the U5 Brief.

Initiated as Wave 4 step **U5** of the cross-repo Fast Host Linking & Direct Binary Installs plan (`26-12-16-fast-host-link-and-direct-install.md`), following completion of `shll` Option 2 direct installs (`S1`/`RS1`, live at `shll v0.3.10`). Checked against `shll standards update` (v0.3.10) per Constitution › Toolkit Standards.

## Why

1. **Direct installs replaced Homebrew as the primary toolkit distribution mechanism.** Under `shll` Option 2, `tu` is installed into `${XDG_DATA_HOME:-$HOME/.local/share}/shll/libexec/tu/<version>/` with a `bin/tu` symlink pointing to `../libexec/tu/current/tu`. Today `tu update` only recognizes `/Cellar/tu/` (Homebrew), so running `tu update` on a `shll`-installed binary prints `"tu vX.Y.Z was not installed via Homebrew."` and refuses to upgrade.
2. **Legacy Homebrew installs should migrate seamlessly.** Users still running a Homebrew-installed `tu` who have `shll` on `PATH` should be able to run `tu update` and let `shll update tu` handle the direct download, SHA256 verification, atomic swap, and legacy Homebrew tap cleanup — without duplicating download/verification logic inside `tu`.
3. **Fail-closed checksum verification requires `checksums.txt`.** `shll`'s direct download engine verifies every release asset against GitHub Release API digests and falls back to `checksums.txt` whenever API metadata is unavailable or rate-limited (`versions.json` fallback). Today `tu`'s releases upload `tu-go-SHA256SUMS` only, not `checksums.txt`.

## What Changes

### 1. Delegate `tu update` up to `shll update tu` (`src/go/internal/toolkit/update.go`, `src/go/cmd/tu/main.go`)

- **Install classification (`internal/toolkit/update.go`)**:
  - Add `IsShllInstall(resolvedExe string) bool` — normalizes separators via `filepath.ToSlash(resolvedExe)` and returns `true` when the path contains `"/shll/libexec/"` or `"/shll/bin/"` (matches live layout `/home/sahil/.local/share/shll/libexec/tu/0.12.10/tu` and direct binaries under `shll/bin/`).
  - Keep `IsBrewInstall(resolvedExe string) bool` unchanged (`strings.Contains(resolvedExe, "/Cellar/tu/")`).
  - Add helper `ShllSiblingBinary(resolvedExe string) string` (or equivalent pure helper) that, given a path containing `"/shll/libexec/"` or `"/shll/bin/"`, derives `<prefix>/shll/bin/shll` so a `shll`-managed `tu` invoked via absolute path without `shll/bin` in `PATH` can still locate its sibling `shll` binary if present on disk.

- **`Shll` driver seam (`internal/toolkit/update.go`)**:
  - Mirror the existing `Brew` / `BrewExec` pattern (Constitution Go Conventions: no direct `os.Stdout`/`os.Stderr` writes under `internal/`; streams passed through; injectable fake in tests):
    ```go
    type Shll interface {
        LookPath() (string, error)
        Update(ctx context.Context, shllPath string, stdin io.Reader, stdout, stderr io.Writer) error
    }

    type ShllExec struct{}
    ```
  - `ShllExec.LookPath()` calls `exec.LookPath("shll")`.
  - `ShllExec.Update(ctx, shllPath, stdin, stdout, stderr)` builds `shllUpdateCmd(ctx, shllPath)` → `exec.CommandContext(ctx, shllPath, "update", "tu")`, attaches `stdin`, `stdout`, `stderr`, and calls `cmd.Run()`.
  - Export a helper (e.g., `ShllExitCode(err error) (int, *UpdateError)`) that returns `(0, nil)` on `err == nil`, `(exitErr.ExitCode(), nil)` when `err` is `*exec.ExitError` (with fallback to `1` if `ExitCode() <= 0`, since `shll` already wrote its own diagnostic to `stderr`), and `(1, &UpdateError{Message: "Error: failed to run shll update tu: " + err.Error()})` when exec fails to start.

- **Off-managed install guidance (`internal/toolkit/update.go`)**:
  - Update the off-managed guidance helper (e.g., `NotManagedInstallLines(version string) []string`, replacing or updating `NotBrewInstallLines`) to reflect both `shll` and Homebrew:
    ```go
    []string{
        "tu " + DisplayVersion(version) + " was not installed via shll or Homebrew.",
        "Update manually, or reinstall with: curl -fsSL https://hexokit.com/install | sh",
    }
    ```

- **Dispatch order in `cmd/tu`'s `runUpdate` (`src/go/cmd/tu/main.go`)**:
  Extract a testable helper (e.g., `runUpdateWith(req, resolvedExe, resolveErr, shll, brew, stdin, stdout, stderr) int`) called by `runUpdate` so every branch is unit-tested in `cmd/tu` without spawning real `shll` or `brew`:
  1. **`--help` / `-h` anywhere in `req.Args`**: print `command.FullHelp` to `stdout`, return `0` (unchanged; runs neither `shll` nor `brew`).
  2. **Resolve executable**: `os.Executable()` → `filepath.EvalSymlinks(exe)`. Classify `isShll := err == nil && toolkit.IsShllInstall(resolved)` and `isBrew := err == nil && toolkit.IsBrewInstall(resolved)`.
  3. **If `isShll || isBrew`**:
     - Look up `shllPath, lookErr := shll.LookPath()`.
     - If `lookErr != nil && isShll`: probe the sibling `<shll-root>/bin/shll` path (if executable/present on disk, use it).
     - **If `shllPath != ""`**: run `shll.Update(ctx, shllPath, stdin, stdout, stderr)` streaming stdio cleanly and returning `shll`'s exit code (`--skip-brew-update` is silently accepted as a no-op).
     - **Else if `isBrew`**: run the existing Homebrew fallback sequence (`CurrentVersionLine`, `CheckLatest(ctx, brew, req.Flags.SkipBrewUpdate)`, `UpToDate`, `UpdatingLine`, `Upgrade`, `UpdatedLine`) — keeping SIGTERM-graceful 600s/60s metadata bounds, unbounded `brew upgrade tu` with `HOMEBREW_NO_ASK=1`, `--skip-brew-update` tap-refresh skip, and frozen Homebrew error messages completely intact.
     - **Else** (`isShll` with no `shll` on `PATH` and no sibling binary): write an actionable error to `stderr` (`Error: shll not found on PATH. Add shll to PATH or reinstall with: curl -fsSL https://hexokit.com/install | sh`) and return `command.ExitOperational` (`1`).
  4. **Otherwise** (dev build, `go test` binary, `~/.local/lib/tu-go/` dogfood install, or resolution failure): write `NotManagedInstallLines(version)` to `stdout` and return `0`.

- **Compatibility & frozen surfaces**:
  - Keep `--skip-brew-update` accepted by `command.Parse`, documented in `command.FullHelp`, and present in shell completions so older `shll` versions passing `tu update --skip-brew-update` never fail with an unknown-flag error.
  - Leave `command.FullHelp`, `completions/tu.{bash,zsh,fish}`, and `docs/site/skill.md` / `src/go/internal/toolkit/skill.md` unchanged so `just go-diff` against `harness/golden/run/` remains 100% green (`tu update` itself is not in `harness/matrix.json`).

### 2. Generate and upload `checksums.txt` (`scripts/package-go.sh`, `.github/workflows/release.yml`)

- **`scripts/package-go.sh`**:
  - Keep generating `dist/tu-go-SHA256SUMS` (so `scripts/dogfood-install.sh` and existing consumers remain unbroken).
  - Also generate `dist/checksums.txt` covering all four platform archives in `LC_ALL=C` sorted order in standard two-space `sha256sum` format:
    ```bash
    CHECKSUMS_FILE="dist/checksums.txt"
    (cd dist && LC_ALL=C shasum -a 256 \
      "${ASSET_PREFIX}-darwin-amd64.tar.gz" \
      "${ASSET_PREFIX}-darwin-arm64.tar.gz" \
      "${ASSET_PREFIX}-linux-amd64.tar.gz" \
      "${ASSET_PREFIX}-linux-arm64.tar.gz") > "$CHECKSUMS_FILE"
    echo "  $(basename "$CHECKSUMS_FILE") written"
    ```
  - Using explicit platform filenames avoids picking up stray archives in a dirty local `dist/`, and `shasum -a 256` works identically on both macOS and Linux (emitting the exact `<64-hex>  <filename>` format as `sha256sum`).

- **`.github/workflows/release.yml`**:
  - Attach `dist/checksums.txt` in the `Create GitHub Release` step alongside the four platform tarballs and `dist/tu-go-SHA256SUMS`:
    ```yaml
    gh release create "${{ steps.version.outputs.tag }}" \
      --title "tu ${{ steps.version.outputs.tag }}" \
      --notes-file dist/release-notes.md \
      dist/tu-go-darwin-arm64.tar.gz \
      dist/tu-go-darwin-amd64.tar.gz \
      dist/tu-go-linux-arm64.tar.gz \
      dist/tu-go-linux-amd64.tar.gz \
      dist/tu-go-SHA256SUMS \
      dist/checksums.txt
    ```

### 3. Tests (`src/go/internal/toolkit/update_test.go`, `src/go/cmd/tu/main_test.go`)

- Unit tests in `internal/toolkit/update_test.go`:
  - `TestIsShllInstall` (positive cases for `shll/libexec` and `shll/bin`, negative cases for `/Cellar/tu/`, `/usr/local/bin/tu`, dogfood path, empty string).
  - `TestShllSiblingBinary` (deriving `<prefix>/shll/bin/shll` from `libexec` and `bin` paths, empty on non-shll paths).
  - `TestShllCommandShape` (verifying `shllUpdateCmd` builds `[shllPath, "update", "tu"]`).
  - `TestShllExitCode` (`nil` → `0`, `*exec.ExitError` → child exit code without duplicate error message, non-ExitError → `1` + `*UpdateError`).
  - Updated `TestNotManagedInstallLines` covering stamped and `"dev"` versions.
  - Existing Homebrew unit tests (`TestCheckLatestSequence`, `TestHomebrewSequence`, `TestUpToDate`, `TestIsBrewInstall`, `TestBrewCommandShapes`) retained and passing.
- Unit tests in `cmd/tu/main_test.go`:
  - Update `TestRunUpdateOffHomebrew` (or rename to `TestRunUpdateOffManaged`) for the new `shll or Homebrew` guidance lines.
  - Add branch-matrix tests against `runUpdateWith` covering all 7 paths:
    1. `--help` / `-h` → `FullHelp`, exit 0, neither `shll` nor `brew` invoked.
    2. `shll`-managed + `shll` on `PATH` → delegates to `shll update tu`, streams output, returns `0` (and preserves non-zero exit code on failure).
    3. `shll`-managed + `--skip-brew-update` + `shll` on `PATH` → delegates cleanly (`--skip-brew-update` is a no-op).
    4. Homebrew `/Cellar/tu/` + `shll` on `PATH` → delegates to `shll update tu` (migrates off Homebrew; `brew` never called).
    5. Homebrew `/Cellar/tu/` + `shll` absent → falls back to Homebrew (`CheckLatest` + `Upgrade`, honoring `--skip-brew-update`).
    6. `shll`-managed + `shll` absent (no `PATH`, no sibling) → stderr error, exit 1.
    7. Unmanaged/dev binary → `NotManagedInstallLines` on stdout, empty stderr, exit 0.
- Verify `just go-lint`, `just go-test`, `just go-diff`, `just go-build`, and `bash -n scripts/package-go.sh`.

## Affected Memory

- `toolkit/update`: (modify) Update contract for `shll update tu` delegation (shll-managed and brew-managed installs when `shll` is on `PATH`), `Shll` driver seam, `IsShllInstall`, `/Cellar/tu/` Homebrew fallback when `shll` is absent, `--skip-brew-update` no-op compatibility, and updated off-managed message.
- `build/go-release-pipeline`: (modify) Document `dist/checksums.txt` generation in `scripts/package-go.sh` and attachment in `.github/workflows/release.yml` alongside `dist/tu-go-SHA256SUMS`.
- `toolkit/standards-audit`: (modify) Record re-audit of the `update` surface against `shll v0.3.10` (`shll standards update` Option 2 direct-install standard).

## Impact

- `src/go/internal/toolkit/update.go` & `src/go/internal/toolkit/update_test.go`
- `src/go/cmd/tu/main.go` & `src/go/cmd/tu/main_test.go`
- `scripts/package-go.sh`
- `.github/workflows/release.yml`
- No new Go module dependencies (`src/go/go.mod` untouched — Constitution IV).
- No changes to `harness/golden/`, `command.FullHelp`, `completions/`, or `docs/site/skill.md`.

## Open Questions

None. All design decisions are settled by the cross-repo plan (`26-12-16-fast-host-link-and-direct-install.md`), `shll standards update` (v0.3.10), and `tu`'s constitution.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Flip `tu update` to delegate up to `shll update tu` when `shll` is present and upload `checksums.txt` in `release.yml` | Explicitly mandated by plan Decisions Already Taken, U5 Brief, and `shll standards update` v0.3.10 | S:95 R:85 A:95 D:95 |
| 2 | Certain | Retain `dist/tu-go-SHA256SUMS` alongside `dist/checksums.txt` in `scripts/package-go.sh` and `release.yml` | `scripts/dogfood-install.sh` and `docs/memory/build/go-release-pipeline.md` depend on `tu-go-SHA256SUMS`; adding `checksums.txt` is strictly additive | S:85 R:95 A:95 D:90 |
| 3 | Certain | Keep `command.FullHelp`, `completions/*`, and `docs/site/skill.md` unchanged | All three are pinned byte-for-byte by `harness/golden/run/` (`just go-diff`), and U5 explicitly keeps `--skip-brew-update` without requesting help/completion copy changes | S:85 R:90 A:95 D:90 |
| 4 | Certain | Preserve the narrow `/Cellar/tu/` Homebrew gate and inject a `Shll` interface seam in `internal/toolkit/update.go` | Matches Constitution Go Conventions (I/O seams below `cmd/tu`, no printing in `internal/`) and existing `/Cellar/tu/` design decision in `docs/memory/toolkit/update.md` | S:80 R:90 A:95 D:90 |
| 5 | Certain | Detect `shll`-managed installs via `"/shll/libexec/"` or `"/shll/bin/"` on slash-normalized resolved executable path | Matches U5 Brief ("under `shll/libexec` or `shll/bin`"), `shll standards update`, and live install layout (`~/.local/share/shll/libexec/tu/<ver>/tu`) | S:80 R:90 A:85 D:80 |
| 6 | Confident | For a `shll`-managed binary when `shll` is absent from `PATH`, probe sibling `<shll-root>/bin/shll` first; if still absent, write an actionable error to stderr and exit 1 | Recovers cleanly when invoked by absolute path without `shll/bin` in `PATH`, and avoids falsely reporting a `shll`-managed binary as "not installed via shll or Homebrew" | S:55 R:85 A:80 D:65 |
| 7 | Confident | Update off-managed stdout message from Homebrew-only to mention `shll or Homebrew` and `https://hexokit.com/install` | Matches `shll standards update` guidance; `tu update` is excluded from `harness/matrix.json` and only unit tests pin the off-managed text | S:70 R:90 A:80 D:70 |

7 assumptions (5 certain, 2 confident, 0 tentative, 0 unresolved).
