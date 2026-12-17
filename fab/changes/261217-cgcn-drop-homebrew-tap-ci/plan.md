# Plan: Drop Homebrew Tap CI and Formula Helpers

**Change**: 261217-cgcn-drop-homebrew-tap-ci
**Intake**: `intake.md`

## Requirements

### Build: Go Release Pipeline

#### R1: Release workflow publishes GitHub Release assets without generating or pushing a Homebrew formula
`.github/workflows/release.yml` MUST retain cross-compilation (`just go-build-all`), archive packaging (`just go-package`), release-notes generation (`just release-notes`), and `gh release create` uploading all six assets (`dist/tu-go-darwin-arm64.tar.gz`, `dist/tu-go-darwin-amd64.tar.gz`, `dist/tu-go-linux-arm64.tar.gz`, `dist/tu-go-linux-amd64.tar.gz`, `dist/tu-go-SHA256SUMS`, `dist/checksums.txt`) in fail-loud-first order. It MUST NOT invoke `just go-formula`, read `dist/tu.rb`, reference `secrets.HOMEBREW_TAP_TOKEN`, clone `sahil87/homebrew-tap`, or push `Formula/tu.rb`. Workflow comments MUST accurately describe the GitHub-Release-only pipeline.

- **GIVEN** `.github/workflows/release.yml` after this change
- **WHEN** the workflow steps and comments are inspected
- **THEN** `Generate Go formula` and `Update Homebrew tap` steps are absent, no reference to `HOMEBREW_TAP_TOKEN`, `homebrew-tap`, `go-formula`, or `dist/tu.rb` remains, and `Create GitHub Release` is the final step uploading all six `tu-go-*` / checksum assets

#### R2: Formula template and generation script are deleted
`.github/formula-template.rb` and `scripts/go-formula.sh` MUST be removed from the repository, and no tracked script, recipe, or workflow MUST reference either file.

- **GIVEN** the repository working tree
- **WHEN** `.github/formula-template.rb` and `scripts/go-formula.sh` are checked
- **THEN** neither file exists and no script, `justfile` recipe, or `.github/workflows/` file references them

#### R3: `justfile` drops `go-formula` recipe and call site while keeping `go-dist` functional
`justfile` MUST remove the `go-formula` recipe and remove `just go-formula` from `go-dist` so `go-dist` runs `go-build-all` followed by `just go-package`. Stale comments in `justfile` referencing the Homebrew formula or Homebrew's matrix MUST be updated to reflect direct GitHub Release archives.

- **GIVEN** `justfile` after this change
- **WHEN** `just --list` and `just --show go-dist` run
- **THEN** `go-formula` is absent from the recipe list, `go-dist` depends on `go-build-all` and runs only `just go-package`, and `justfile` parses cleanly

#### R4: Release helper script and project context drop Homebrew tap push claims
`scripts/release.sh` MUST update its header comment and completion message so they no longer claim CI updates the Homebrew tap. `fab/project/context.md` MUST update its `Distribution` bullet to describe direct GitHub Release assets (`tu-go-<os>-<arch>.tar.gz`, `tu-go-SHA256SUMS`, `checksums.txt`) installed via `shll` rather than a generated Homebrew formula.

- **GIVEN** `scripts/release.sh` and `fab/project/context.md`
- **WHEN** inspected after this change
- **THEN** neither file claims releases generate a Homebrew formula or push to `sahil87/homebrew-tap`

### Deprecated Requirements

#### Generated Homebrew formula (`dist/tu.rb`) and `just go-formula`
**Reason**: `shll` v0.3.10+ installs and upgrades `tu` directly from GitHub Release tarballs verified against `checksums.txt`, and `sahil87/homebrew-tap` is frozen as a read-only migration bridge.
**Migration**: Direct GitHub Release installation via `shll` (`curl -fsSL https://shll.ai/install | sh -s -- tu`).

#### `Update Homebrew tap` CI step in `.github/workflows/release.yml`
**Reason**: Pushing `Formula/tu.rb` on every release adds CI failure surface and `HOMEBREW_TAP_TOKEN` secret-management overhead for a frozen tap.
**Migration**: Releases terminate at `Create GitHub Release`; `shll.ai/versions.json` picks up new GitHub Releases automatically on its 2-hour cron.

### Non-Goals

- **`src/go/` runtime `tu update` Homebrew fallback** — preserved so legacy `/Cellar/tu/` installs keep migrating via `shll` or the frozen tap.
- **`README.md` and `docs/site/install.md`** — neither mentions automatic tap pushes; prose edits require a separate `shll standards` audit per Constitution § Toolkit Standards.
- **`fab/project/constitution.md`** — Principle III governance amendments are outside this CI-retirement change.
- **Deleting the `HOMEBREW_TAP_TOKEN` GitHub repository secret** — handled as post-Wave-2 operator housekeeping across all 8 repos after merges complete.

### Design Decisions

#### Direct GitHub Release distribution replaces Homebrew tap pushes
**Decision**: Remove formula generation (`.github/formula-template.rb`, `scripts/go-formula.sh`, `just go-formula`) and the `Update Homebrew tap` step from `.github/workflows/release.yml`, terminating releases at `Create GitHub Release` with the six `tu-go-*` / checksum assets.
**Why**: `shll` installs and updates directly from GitHub Releases using `checksums.txt`, and `sahil87/homebrew-tap` is frozen as a legacy migration bridge; keeping tap pushes would fail once `HOMEBREW_TAP_TOKEN` is revoked and adds CI fragility for zero value.
**Rejected**: Gating the tap step with an `if:` condition or keeping `just go-formula` as dead local tooling — retains obsolete template/script maintenance and risks bitrot.
*Introduced by*: 261217-cgcn-drop-homebrew-tap-ci

## Tasks

### Phase 1: Core Removals & Workflow Updates

- [x] T001 Remove `Generate Go formula` and `Update Homebrew tap` steps and update stale tap/formula comments in `.github/workflows/release.yml` <!-- R1 -->
- [x] T002 [P] Delete `.github/formula-template.rb` and `scripts/go-formula.sh` <!-- R2 -->
- [x] T003 [P] Remove `go-formula` recipe, remove `just go-formula` call site from `go-dist`, and update stale Homebrew formula comments in `justfile` <!-- R3 -->
- [x] T004 [P] Update `scripts/release.sh` comment and completion echo to drop Homebrew tap update wording, and update the `Distribution` bullet in `fab/project/context.md` <!-- R4 -->

### Phase 2: Verification

- [x] T005 Validate YAML/justfile syntax, confirm zero remaining references to removed formula/tap artifacts across CI/scripts/justfile, and run `just go-lint`, `just go-build`, `just go-test`, `just go-diff --placeholder`, and `just go-live` <!-- R1 -->

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `.github/workflows/release.yml` retains `just go-build-all`, `just go-package`, `just release-notes`, and `gh release create` with all six assets (`tu-go-{darwin,linux}-{arm64,amd64}.tar.gz`, `tu-go-SHA256SUMS`, `checksums.txt`) as the final step
- [ ] A-002 R3: `justfile` parses cleanly, `just --list` omits `go-formula`, and `just --show go-dist` invokes `just go-package` without `just go-formula`
- [ ] A-003 R4: `scripts/release.sh` comments/echo and `fab/project/context.md` `Distribution` bullet no longer claim CI updates the Homebrew tap or distributes via a generated formula

### Behavioral Correctness

- [ ] A-004 R1: All existing CI gates (`just go-lint`, `just go-build`, `just go-test`, `just go-diff --placeholder`, `just go-live`) pass with no regressions and zero changes under `src/go/` or `harness/`

### Removal Verification

- [ ] A-005 R1: `.github/workflows/release.yml` contains neither `Generate Go formula` nor `Update Homebrew tap`, nor any reference to `HOMEBREW_TAP_TOKEN`, `homebrew-tap`, `go-formula`, or `dist/tu.rb`
- [ ] A-006 R2: `.github/formula-template.rb` and `scripts/go-formula.sh` are deleted and unreferenced by any script, `justfile`, or workflow under `.github/`

### Scenario Coverage

- [ ] A-007 R3: `just --list`, `just --show go-dist`, and YAML parsing of `.github/workflows/release.yml` succeed cleanly

### Edge Cases & Error Handling

- [ ] A-008 R4: `scripts/release.sh` remains syntactically valid (`bash -n scripts/release.sh`) and preserves its dirty-tree, detached-HEAD, and tag-only behavior unchanged

### Code Quality

- [ ] A-009 Pattern consistency: Edits to `.github/workflows/release.yml`, `justfile`, `scripts/release.sh`, and `fab/project/context.md` follow existing formatting, comment style, and conventions
- [ ] A-010 No unnecessary duplication: No redundant steps, dead helpers, or leftover formula comments remain in modified files
- [ ] A-011 Readability and minimal pathways (`fab/project/code-quality.md`): Release pipeline follows one clean path (build → package → release notes → GitHub Release) without dead branches

### Security

- [ ] A-012 R1: `.github/workflows/release.yml` no longer references `secrets.HOMEBREW_TAP_TOKEN` or constructs authenticated `x-access-token` clone URLs

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Terminate `release.yml` at `Create GitHub Release` with all 6 assets intact | Directly required by plan T5 and `shll` release verifier (`checksums.txt`) + `dogfood-install` (`tu-go-SHA256SUMS`) | S:95 R:95 A:95 D:95 |
| 2 | Certain | Keep `just go-dist` as `go-build-all` → `just go-package` | Matches `justfile` doc ("everything the release job runs minus the uploads") after removing `go-formula` | S:90 R:95 A:95 D:95 |
| 3 | Certain | Preserve `scripts/release.sh` behavior verbatim and update only its tap-update comment and completion echo | Keeps tag-only release semantics intact while removing stale Homebrew tap output | S:85 R:95 A:90 D:90 |

3 assumptions (3 certain, 0 confident, 0 tentative).
