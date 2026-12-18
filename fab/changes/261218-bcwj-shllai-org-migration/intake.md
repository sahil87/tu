# Intake: shllai Org Migration (Plan Step U1)

**Change**: 261218-bcwj-shllai-org-migration
**Created**: 2026-12-18

## Origin

> Execute step U1 (Update maintenance scripts, update.go (shll.ai/install), docs, embedded skill.md, fish completion & golden fixture) of the plan at /home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md. Read the whole plan first (Decisions and Rules bind you), then implement only the U1 Brief.

One-shot invocation derived from the cross-repo migration plan `/home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md` (Step **U1** for `/home/sahil/code/shllai/tu`).

**Binding plan decisions and guardrails (do not reopen):**
- **Canonical install & link URLs**: Use `https://shll.ai/install` and `https://shll.ai/link` everywhere (update messages, CLI hints, READMEs, `docs/site/install.md`) — never `hexokit.com/install` or `hexokit.com/link`.
- **GitHub org & repo renames**: `github.com/sahil87/tu` → `github.com/shllai/tu`; `github.com/sahil87/shll` → `github.com/shllai/shll-cli`.
- **Deprecated Homebrew tap (`sahil87/homebrew-tap`)**: Do NOT move to `shllai`. Keep legacy Homebrew Cellar fallback code intact (`/Cellar/tu/` gate, `Brew` seam, `--skip-brew-update` compatibility). Replace all new-install / primary-update hints and docs with `shll` / `https://shll.ai/install`.
- **Go module paths**: Out of scope for this plan — do NOT touch `src/go/go.mod` (`module github.com/sahil87/tu`), `src/go/go.sum`, Go import paths, or `github.com/sahil87/shll/src/telemetry v0.2.1`.

## Why

All toolkit repositories were transferred from `github.com/sahil87/*` to `github.com/shllai/*` (with `sahil87/shll` renamed to `shllai/shll-cli` and `sahil87/homebrew-tap` deprecated/frozen under `sahil87`). Within `tu`:

1. **Maintenance scripts depend on GitHub transfer redirects**: `scripts/dogfood-install.sh` and `scripts/ci-gate-ruleset.sh` still hardcode `sahil87/tu`. Updating them to `shllai/tu` avoids fragile redirects and ensures `gh` CLI queries target the live canonical repo directly.
2. **Runtime `tu update` messages point at a legacy URL**: `src/go/internal/toolkit/update.go` emits `curl -fsSL https://hexokit.com/install | sh` in both `NotManagedInstallLines` and `msgShllNotFound`. `shll.ai` owns ecosystem plumbing, so `https://shll.ai/install` is the canonical URL.
3. **Public docs, embedded skill bundle, and fish completion still direct users to deprecated Homebrew installation and `sahil87/*` URLs**: `README.md`, `docs/site/install.md`, `docs/site/skill.md` (plus its synced `go:embed` copy `src/go/internal/toolkit/skill.md`), `src/go/internal/toolkit/completions/tu.fish`, and `fab/project/constitution.md` still carry `sahil87/tu`, `sahil87/shll`, or primary "via Homebrew" install/update instructions.
4. **Differential harness golden fixtures pin both `skill` and `shell-init fish`**: Updating `skill.md` and `tu.fish` requires updating their committed golden stdout snapshots under `harness/golden/run/` so `just go-diff --placeholder` remains green.

## What Changes

### 1. Maintenance Scripts

- **`scripts/dogfood-install.sh` (line 11)**:
  - Change `REPO="sahil87/tu"` → `REPO="shllai/tu"`.
- **`scripts/ci-gate-ruleset.sh` (line 33)**:
  - Change `REPO_DEFAULT="sahil87/tu"` → `REPO_DEFAULT="shllai/tu"`.

### 2. `tu update` Install URL (`update.go` & Tests)

- **`src/go/internal/toolkit/update.go`**:
  - Line 186 (`NotManagedInstallLines`):
    ```go
    "Update manually, or reinstall with: curl -fsSL https://shll.ai/install | sh",
    ```
  - Line 219 (`msgShllNotFound`):
    ```go
    msgShllNotFound  = "Error: shll not found on PATH. Add shll to PATH or reinstall with: curl -fsSL https://shll.ai/install | sh"
    ```
- **`src/go/internal/toolkit/update_test.go` (line 274)**:
  - Update `TestNotManagedInstallLines` expected second line to `"Update manually, or reinstall with: curl -fsSL https://shll.ai/install | sh"`.
- **`src/go/cmd/tu/main_test.go` (line 338)**:
  - Update `TestRunUpdateOffManaged` expected stdout second line to `"Update manually, or reinstall with: curl -fsSL https://shll.ai/install | sh\n"`.
  - Note: `TestRunUpdateDispatch` already asserts against `toolkit.ShllNotFoundMessage()+"\n"`, so it picks up line 219 automatically; optionally verify `msgShllNotFound` contains `https://shll.ai/install` in `update_test.go` as well.

### 3. `README.md` & `docs/site/install.md`

- **`README.md`** (must stay conformant with `shll standards readme-extraction`):
  - Line 3: Keep `> Part of [HexoKit](https://hexokit.com) — see all projects there.` unchanged (required by `readme-extraction`).
  - Line 5: Update all three shields/links from `sahil87/tu` → `shllai/tu`:
    ```markdown
    [![Latest release](https://img.shields.io/github/v/release/shllai/tu)](https://github.com/shllai/tu/releases) [![Downloads](https://img.shields.io/github/downloads/shllai/tu/total)](https://github.com/shllai/tu/releases) [![Stars](https://img.shields.io/github/stars/shllai/tu?style=social)](https://github.com/shllai/tu/stargazers)
    ```
  - Line 16: Remove `"via Homebrew, handling tap trust automatically"` prose → e.g. `Installs tu (plus the shll meta-CLI). To install the entire shll toolkit instead:`
  - Line 39: Update `shll shell-install` link from `https://github.com/sahil87/shll#shll-shell-install--wire-the-rc-file-recommended` → `https://github.com/shllai/shll-cli#shll-shell-install--wire-the-rc-file-recommended`.
  - Lines 43–47 (`## Update`): Remove the stale `# brew update` / `# brew upgrade tu` comment lines (leaving `tu update`, optionally `# or: shll update tu`).
  - Line 107 (Telemetry): Update contract link from `https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md` → `https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md`. Keep `[telemetry.hexokit.com](https://telemetry.hexokit.com)` unchanged.
  - Line 114 (CI workflow): Update `https://github.com/sahil87/tu/blob/main/.github/workflows/ci.yml` → `https://github.com/shllai/tu/blob/main/.github/workflows/ci.yml`.
  - Line 130 (`ci-gate-ruleset.sh`): Update `https://github.com/sahil87/tu/blob/main/scripts/ci-gate-ruleset.sh` → `https://github.com/shllai/tu/blob/main/scripts/ci-gate-ruleset.sh`.

- **`docs/site/install.md`**:
  - Lines 5–16: Replace the `## Install with Homebrew` section (`brew tap sahil87/tap` / `brew install tu`) with `shll`-based primary install instructions:
    - Installing `tu` with the `shll` installer: `curl -fsSL https://shll.ai/install | sh -s -- tu` (or `shll install tu` if `shll` is already installed), plus `curl -fsSL https://shll.ai/install | sh` for the full toolkit.
  - Lines 24–35 (`## Updating`): Replace the Homebrew-primary update prose (`brew update` / `brew upgrade tu`) with `shll`-managed update prose (`tu update` delegates to `shll update tu`; `shll update tu` also works directly; note `--skip-brew-update` only if referencing legacy Homebrew fallback, without recommending `brew upgrade tu` as primary).
  - Line 59: Replace ``Have other `sahil87` tools?`` and `https://github.com/sahil87/shll#shll-shell-install--wire-the-rc-file-recommended` with `shll` tools and `https://github.com/shllai/shll-cli#shll-shell-install--wire-the-rc-file-recommended`.

### 4. Embedded Skill Bundle & Golden Fixture

- **`docs/site/skill.md`** (must stay ≤ 150 lines with a single trailing newline per `TestSkillShape`):
  - Line 52: Replace `- \`tu update\` — update \`tu\` via Homebrew.` with `shll` / direct update wording, e.g.:
    `- \`tu update\` — update \`tu\` to the latest version (delegates to \`shll update tu\`).`
  - Line 64: Replace `- **Shells out to \`brew\`** for \`tu update\` (Homebrew-installed builds only).` with:
    `- **Shells out to \`shll\`** for \`tu update\` (delegating to \`shll update tu\`, with legacy Homebrew fallback when installed via \`brew\` without \`shll\`).`
  - Line 75: Replace `Homebrew, missing/misconfigured metrics repo — retry or fix the` with:
    `\`shll\`/update, missing/misconfigured metrics repo — retry or fix the`
- **`src/go/internal/toolkit/skill.md`**:
  - Refresh byte-identically from `docs/site/skill.md` by running `scripts/sync-skill.sh` (verified by `TestSkillDriftGuard` and `just _go-skill-guard`).
- **`harness/golden/run/skill/single/default/pipe/fixed/stdout`**:
  - Update to match the updated `docs/site/skill.md` byte-for-byte so `just go-diff --placeholder` passes on the `skill` case.

### 5. Fish Completion & Golden Fixture

- **`src/go/internal/toolkit/completions/tu.fish` (line 11)**:
  - Change:
    ```fish
    complete -c tu -n '__fish_use_subcommand' -a 'update' -d 'update tu via Homebrew'
    ```
    to:
    ```fish
    complete -c tu -n '__fish_use_subcommand' -a 'update' -d 'update tu to latest version'
    ```
  - Preserve the `# tu(1) fish completion` header, single trailing newline, and all frozen completion tokens (verified by `shellinit_test.go`).
- **`harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout` (line 11)**:
  - Update line 11 identically so `just go-diff --placeholder` passes on the `shell-init-fish` case.

### 6. Project Constitution & Context

- **`fab/project/constitution.md` (line 46)**:
  - Change `sahil87/shll` → `shllai/shll-cli`:
    `If shll is unavailable, the canonical sources are the shllai/shll-cli repository's docs/site/standards/ tree (rendered on https://shll.ai).`
  - **Do NOT alter** line 15 (`github.com/sahil87/shll/src/telemetry`) or line 22 (`module github.com/sahil87/tu`) — those document the actual Go module paths in `src/go/go.mod`, which are explicitly out of scope.
- **`fab/project/context.md` (line 5)**:
  - Inspected directly: line 5 contains only `module github.com/sahil87/tu` and `github.com/sahil87/shll/src/telemetry`, which are the exact Go module paths in `src/go/go.mod`. Per the binding Plan Decision ("do NOT touch `go.mod` module paths or `github.com/sahil87/shll/src/telemetry v0.2.1` imports"), leave line 5 unchanged so `context.md` stays truthful to `src/go/go.mod`. (Line 9 already reflects direct GitHub Releases via `shll`.)

### 7. Explicit Non-Changes (Binding Guardrails)

- **Go module & imports**: Do NOT touch `src/go/go.mod`, `src/go/go.sum`, or any `github.com/sahil87/tu/...` / `github.com/sahil87/shll/src/telemetry` Go import paths.
- **Legacy Homebrew fallback**: Do NOT remove `IsBrewInstall` (`/Cellar/tu/`), `Brew` / `BrewExec`, `--skip-brew-update`, or the off-managed message phrasing `"was not installed via shll or Homebrew."`.
- **Historical/unrelated artifacts**: Do NOT rewrite `fab/plans/sahil/26-09-15-go-port.md` or `fab/backlog.md`.

### 8. Verification

Run the full local CI gate (note `justfile` defines `go-*` recipes, not `just test`):
```bash
just go-lint
just go-build
just go-test
just go-diff --placeholder
just go-live
```

## Affected Memory

- `toolkit/update`: (modify) Update documented `NotManagedInstallLines` and `ShllNotFoundMessage` URLs from `https://hexokit.com/install` to `https://shll.ai/install`.
- `build/dogfood-install`: (modify) Update documented default release repo in `scripts/dogfood-install.sh` from `sahil87/tu` to `shllai/tu`.
- `toolkit/telemetry`: (modify) Update the telemetry contract link from `https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md` to `https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md`.

## Impact

- **Maintenance scripts**: `scripts/dogfood-install.sh`, `scripts/ci-gate-ruleset.sh`
- **Go source & tests**: `src/go/internal/toolkit/update.go`, `src/go/internal/toolkit/update_test.go`, `src/go/cmd/tu/main_test.go`
- **Embedded assets**: `src/go/internal/toolkit/skill.md`, `src/go/internal/toolkit/completions/tu.fish`
- **Differential harness golden fixtures**: `harness/golden/run/skill/single/default/pipe/fixed/stdout`, `harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout`
- **Documentation & governance**: `README.md`, `docs/site/install.md`, `docs/site/skill.md`, `fab/project/constitution.md`
- **Toolkit standards affected**: `readme-extraction`, `skill`, `update`, `shell-init` (all conformance guards stay satisfied)

## Open Questions

None. All scope boundaries, target URLs, and guardrails are settled by the migration plan (`/home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md`) and verified against the current repository.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `https://shll.ai/install` in `update.go` (`NotManagedInstallLines`, `msgShllNotFound`), tests, `README.md`, and `docs/site/install.md` | Binding plan decision: `shll.ai/install` is the canonical install URL everywhere; never `hexokit.com/install` | S:95 R:90 A:100 D:95 |
| 2 | Certain | Keep `src/go/go.mod`, `src/go/go.sum`, Go import paths, and their references in `fab/project/context.md:5` and `fab/project/constitution.md:15,22` untouched | Binding plan decision: Go module path migration is explicitly out of scope; project docs must remain truthful to `src/go/go.mod` | S:95 R:90 A:100 D:95 |
| 3 | Certain | Preserve legacy Homebrew `/Cellar/tu/` fallback, `Brew` seam, and `--skip-brew-update` in `update.go` | Binding plan decision: keep legacy Homebrew Cellar fallback intact while removing primary Homebrew install/update prose from docs, skill, and completions | S:95 R:90 A:95 D:95 |
| 4 | Certain | Update both `harness/golden/run/skill/single/default/pipe/fixed/stdout` and `harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout` in lockstep with `skill.md` and `tu.fish` | Verified in repo: `just go-diff --placeholder` byte-diffs both `skill` and `shell-init-fish` against `harness/golden/run/`; updating only one would break CI | S:90 R:95 A:100 D:95 |
| 5 | Certain | Change fish completion `update` description from `'update tu via Homebrew'` to `'update tu to latest version'` | Matches `command.FullHelp` (`Update tu to latest version` in `src/go/internal/command/request.go:111`) and drops stale Homebrew phrasing without altering frozen tokens | S:80 R:95 A:90 D:80 |
| 6 | Certain | Keep `README.md` line 3 (`> Part of [HexoKit](https://hexokit.com) — see all projects there.`) and `https://telemetry.hexokit.com` while migrating all `github.com/sahil87/*` URLs to `shllai/*` (`shll-cli` for `shll`) | `shll standards readme-extraction` mandates the exact HexoKit blockquote and `telemetry.hexokit.com` remains a live dashboard; only `hexokit.com/install` and `sahil87/*` repo links migrate | S:85 R:95 A:90 D:85 |
| 7 | Certain | Reword `docs/site/skill.md` lines 52, 64, and 75 to describe `shll update tu` delegation with legacy Homebrew fallback, synced via `scripts/sync-skill.sh` | Reflects actual implemented `tu update` behavior (`docs/memory/toolkit/update.md`), stays within the 150-line budget (`TestSkillShape`), and satisfies `TestSkillDriftGuard` | S:80 R:95 A:90 D:80 |

7 assumptions (7 certain, 0 confident, 0 tentative, 0 unresolved).
