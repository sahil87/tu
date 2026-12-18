# Plan: shllai Org Migration (Plan Step U1)

**Change**: 261218-bcwj-shllai-org-migration
**Intake**: `intake.md`

## Requirements

### Build: Maintenance Scripts

#### R1: Target `shllai/tu` in maintenance scripts
`scripts/dogfood-install.sh` and `scripts/ci-gate-ruleset.sh` MUST default to `shllai/tu` rather than `sahil87/tu` so GitHub CLI release queries and ruleset fallback defaults hit the canonical repository directly without relying on transfer redirects.

- **GIVEN** `scripts/dogfood-install.sh` and `scripts/ci-gate-ruleset.sh`
- **WHEN** `REPO` (line 11 of `dogfood-install.sh`) and `REPO_DEFAULT` (line 33 of `ci-gate-ruleset.sh`) are inspected or evaluated in dry-run mode
- **THEN** both default to `"shllai/tu"`
- **AND** neither script contains a `sahil87/tu` reference

### Toolkit: Self-Update Install URL

#### R2: Emit canonical `https://shll.ai/install` in `tu update` messages
`src/go/internal/toolkit/update.go` MUST emit `https://shll.ai/install` (never `https://hexokit.com/install`) in both `NotManagedInstallLines` and `msgShllNotFound`, while preserving legacy Homebrew `/Cellar/tu/` fallback (`IsBrewInstall`, `Brew` seam, `--skip-brew-update`) and the `"was not installed via shll or Homebrew."` first line. Unit tests in `src/go/internal/toolkit/update_test.go` and `src/go/cmd/tu/main_test.go` MUST assert the updated URL.

- **GIVEN** a non-managed `tu` binary (e.g., dev build or test binary) or a `shll`-managed binary where `shll` is not found
- **WHEN** `tu update` runs
- **THEN** `NotManagedInstallLines` prints `"Update manually, or reinstall with: curl -fsSL https://shll.ai/install | sh"` on line 2 (exit 0)
- **AND** `ShllNotFoundMessage()` returns `"Error: shll not found on PATH. Add shll to PATH or reinstall with: curl -fsSL https://shll.ai/install | sh"` (exit 1)
- **AND** `go test ./...` passes across `internal/toolkit` and `cmd/tu`

### Toolkit: Embedded Skill Bundle & Golden Fixture

#### R3: Update `skill.md` to `shll`-first update prose and keep embed + golden synced
`docs/site/skill.md` MUST replace its Homebrew-only `tu update` descriptions (lines 52, 64, and 75) with accurate `shll update tu` delegation prose (mentioning legacy Homebrew fallback only where accurate), staying within the 150-line budget with a single trailing newline. `src/go/internal/toolkit/skill.md` MUST be refreshed byte-identically via `scripts/sync-skill.sh`, and `harness/golden/run/skill/single/default/pipe/fixed/stdout` MUST match `docs/site/skill.md` byte-for-byte.

- **GIVEN** `docs/site/skill.md`, `src/go/internal/toolkit/skill.md`, and `harness/golden/run/skill/single/default/pipe/fixed/stdout`
- **WHEN** `just go-build`, `just go-test`, and `just go-diff --placeholder` run
- **THEN** `_go-skill-guard` (`cmp -s`), `TestSkillDriftGuard`, `TestSkillShape`, and the `tudiff` `skill` case all pass
- **AND** `tu skill` no longer describes `tu update` as Homebrew-only

### Toolkit: Fish Completion & Golden Fixture

#### R4: Remove Homebrew phrasing from fish completion and keep golden synced
`src/go/internal/toolkit/completions/tu.fish` (line 11) MUST describe the `update` subcommand as `'update tu to latest version'` instead of `'update tu via Homebrew'`, preserving the header line, single trailing newline, and all frozen completion tokens. `harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout` MUST match byte-for-byte.

- **GIVEN** `src/go/internal/toolkit/completions/tu.fish` and `harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout`
- **WHEN** `tu shell-init fish` runs via `go test ./internal/toolkit` and `just go-diff --placeholder`
- **THEN** line 11 reads `complete -c tu -n '__fish_use_subcommand' -a 'update' -d 'update tu to latest version'`
- **AND** `shellinit_test.go` and the `tudiff` `shell-init-fish` case both pass

### Docs & Governance: Org Migration & `shll` Install Prose

#### R5: Migrate `README.md`, `docs/site/install.md`, and `fab/project/constitution.md`
`README.md`, `docs/site/install.md`, and `fab/project/constitution.md` MUST migrate all repository URLs and badges from `sahil87/tu` → `shllai/tu` and `sahil87/shll` → `shllai/shll-cli`, replace primary Homebrew install/update prose with `shll` (`curl -fsSL https://shll.ai/install | sh` / `shll install tu` / `tu update`), and remain conformant with `shll standards readme-extraction`.

- **GIVEN** `README.md`, `docs/site/install.md`, and `fab/project/constitution.md`
- **WHEN** inspected for `sahil87` and Homebrew install/update instructions
- **THEN** all `README.md` badges and GitHub links target `shllai/tu` or `shllai/shll-cli`, line 3 preserves `> Part of [HexoKit](https://hexokit.com) — see all projects there.`, and Homebrew-primary install/update prose is removed
- **AND** `docs/site/install.md` documents `shll` (`curl -fsSL https://shll.ai/install | sh -s -- tu` / `shll install tu`) as the primary install path and `tu update` (`shll update tu`) for updates, with `shllai/shll-cli` links
- **AND** `fab/project/constitution.md` line 46 references `shllai/shll-cli` while preserving Go module path references on lines 15 and 22

### Non-Goals

- **Go module path migration** — Do NOT modify `src/go/go.mod`, `src/go/go.sum`, Go `import` paths (`github.com/sahil87/tu/...`, `github.com/sahil87/shll/src/telemetry`), or their factual documentation in `fab/project/context.md:5` and `fab/project/constitution.md:15,22`.
- **Legacy Homebrew fallback removal** — Do NOT alter `IsBrewInstall` (`/Cellar/tu/`), `Brew`/`BrewExec`, `--skip-brew-update`, or the `"was not installed via shll or Homebrew."` phrasing in `update.go`.
- **Historical artifacts** — Do NOT rewrite `fab/plans/sahil/26-09-15-go-port.md` or `fab/backlog.md`.
- **Live dashboard & HexoKit banner URLs** — Keep `https://hexokit.com` in the `readme-extraction` blockquote and `https://telemetry.hexokit.com` in `README.md`.

## Tasks

### Phase 1: Scripts, Runtime, and Embedded Assets

- [x] T001 [P] Update `REPO="shllai/tu"` in `scripts/dogfood-install.sh` (line 11) and `REPO_DEFAULT="shllai/tu"` in `scripts/ci-gate-ruleset.sh` (line 33), and verify `scripts/ci-gate-ruleset.sh` dry-run output <!-- R1 -->
- [x] T002 [P] Update `https://hexokit.com/install` → `https://shll.ai/install` in `src/go/internal/toolkit/update.go` (lines 186 and 219), update assertions in `src/go/internal/toolkit/update_test.go` (line 274, plus verify `ShllNotFoundMessage()` contains `https://shll.ai/install`) and `src/go/cmd/tu/main_test.go` (line 338), and run `go test ./internal/toolkit ./cmd/tu` <!-- R2 -->
- [x] T003 [P] Update Homebrew-only update prose in `docs/site/skill.md` (lines 52, 64, 75), run `scripts/sync-skill.sh` to refresh `src/go/internal/toolkit/skill.md`, and update `harness/golden/run/skill/single/default/pipe/fixed/stdout` to match byte-for-byte <!-- R3 -->
- [x] T004 [P] Update `src/go/internal/toolkit/completions/tu.fish` (line 11) from `'update tu via Homebrew'` to `'update tu to latest version'` and update `harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout` (line 11) to match byte-for-byte <!-- R4 -->

### Phase 2: Documentation, Governance, and Full Verification

- [x] T005 Update `README.md`, `docs/site/install.md`, and `fab/project/constitution.md` (line 46) for `shllai/tu`, `shllai/shll-cli`, and `shll`/`https://shll.ai/install` install & update prose, then run the full CI gate (`just go-lint`, `just go-build`, `just go-test`, `just go-diff --placeholder`, `just go-live`) <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `scripts/dogfood-install.sh` line 11 sets `REPO="shllai/tu"` and `scripts/ci-gate-ruleset.sh` line 33 sets `REPO_DEFAULT="shllai/tu"`, with zero `sahil87/tu` occurrences in either script
- [x] A-002 R2: `src/go/internal/toolkit/update.go` emits `https://shll.ai/install` in both `NotManagedInstallLines` and `msgShllNotFound`, with zero `hexokit.com/install` occurrences anywhere in `src/go/`
- [x] A-003 R3: `docs/site/skill.md`, `src/go/internal/toolkit/skill.md`, and `harness/golden/run/skill/single/default/pipe/fixed/stdout` are byte-identical, ≤ 150 lines with a single trailing newline, and describe `tu update` as delegating to `shll update tu` (with legacy Homebrew fallback)
- [x] A-004 R4: `src/go/internal/toolkit/completions/tu.fish` line 11 and `harness/golden/run/shell-init-fish/single/default/pipe/fixed/stdout` line 11 both read `complete -c tu -n '__fish_use_subcommand' -a 'update' -d 'update tu to latest version'`
- [x] A-005 R5: `README.md`, `docs/site/install.md`, and `fab/project/constitution.md` line 46 use `shllai/tu`, `shllai/shll-cli`, and `shll` / `https://shll.ai/install` install/update prose with no stale `sahil87/tu`, `sahil87/shll`, or `brew tap sahil87/tap` primary install instructions

### Behavioral Correctness

- [x] A-006 R2: Legacy Homebrew fallback (`IsBrewInstall` `/Cellar/tu/`, `Brew` seam, `--skip-brew-update`) and `"was not installed via shll or Homebrew."` first line remain intact and passing in `go test`
- [x] A-007 R5: `src/go/go.mod`, `src/go/go.sum`, Go import paths, `fab/project/context.md:5`, and `fab/project/constitution.md:15,22` remain untouched (Go module paths out of scope)

### Scenario Coverage

- [x] A-008 R2: `src/go/internal/toolkit/update_test.go` and `src/go/cmd/tu/main_test.go` explicitly assert `https://shll.ai/install` for both `NotManagedInstallLines` and `ShllNotFoundMessage()`
- [x] A-009 R3: `just go-build` (`_go-skill-guard`), `just go-test` (`TestSkillDriftGuard`, `TestSkillShape`, `shellinit_test.go`), `just go-diff --placeholder` (`skill` and `shell-init-fish` cases), and `just go-live` all exit 0

### Code Quality

- [x] A-010 Pattern consistency: All Go edits are `gofmt`-clean and `go vet`-clean (`just go-lint` passes) and match surrounding style and constants
- [x] A-011 No unnecessary duplication: Shared install URL in `update.go` uses consistent phrasing across `NotManagedInstallLines` and `msgShllNotFound` with no dead code or stray edits outside U1 scope
- [x] A-012 Readme-extraction conformance: `README.md` retains the exact `# tu` → `> Part of [HexoKit](https://hexokit.com) — see all projects there.` → badges head structure and valid absolute external links

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Group work into 5 cohesive tasks (T001–T005) matching the five distinct areas in intake (`R1`–`R5`), triggering the light lane (≤ 5 tasks) | Clean 1:1 traceability between requirements, tasks, and file areas with no artificial splitting or lumping | S:95 R:95 A:95 D:95 |
| 2 | Certain | Keep `fab/project/context.md:5` unchanged because it documents literal `go.mod` module paths (`github.com/sahil87/tu` and `github.com/sahil87/shll/src/telemetry`) | Binding plan guardrail forbids changing Go module paths; editing `context.md:5` would create doc-vs-code drift | S:95 R:90 A:100 D:95 |
| 3 | Certain | Add an explicit unit assertion on `ShllNotFoundMessage()` in `src/go/internal/toolkit/update_test.go` alongside the updated `TestNotManagedInstallLines` assertion | Ensures both line 186 and line 219 of `update.go` have direct literal URL assertions under `go test` | S:85 R:95 A:95 D:90 |

3 assumptions (3 certain, 0 confident, 0 tentative).
