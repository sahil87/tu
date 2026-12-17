# Intake: Drop Homebrew Tap CI and Formula Helpers

**Change**: 261217-cgcn-drop-homebrew-tap-ci
**Created**: 2026-12-17

## Origin

Initiated via `/fab-new` as step **T5** of the cross-repo ecosystem plan at `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md` (*Consolidate Ecosystem Plumbing into `shll` (`shll.ai`) & Retire Homebrew Tap CI*). All architectural decisions in the plan are locked; this change implements only the `tu` (T5) brief.

> Execute step T5 (Remove Update Homebrew tap and Generate Go formula steps from .github/workflows/release.yml, delete .github/formula-template.rb, remove go-formula recipe and call site in justfile and scripts/go-formula.sh) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md. Read the whole plan first (Decisions and Rules bind you), then implement only the T5 Brief for tu.

## Why

1. **Homebrew tap pushes are obsolete and add CI fragility.** `shll` v0.3.10+ installs and upgrades `tu` directly from GitHub Releases (`tu-go-<os>-<arch>.tar.gz` verified against `checksums.txt`), and `sahil87/homebrew-tap` is frozen at `shll 0.3.12` + `hexokit 3.44.0` as a read-only migration bridge for legacy Homebrew users. Continuing to generate `dist/tu.rb` and push `Formula/tu.rb` on every `tu` release adds failure surface and requires maintaining the `HOMEBREW_TAP_TOKEN` secret for zero user value.
2. **Consequence of leaving it in place.** Keeping the tap step and formula helpers leaves dead CI code dependent on a soon-to-be-revoked `HOMEBREW_TAP_TOKEN` secret (which would break future releases once the secret is deleted in post-Wave-2 housekeeping) and keeps `just go-dist` coupled to a retired Homebrew formula template.
3. **Why full removal of formula generation + tap push.** Unlike a feature flag or conditional skip, removing the `Generate Go formula` and `Update Homebrew tap` steps along with `.github/formula-template.rb`, `scripts/go-formula.sh`, and `just go-formula` eliminates dead code cleanly while preserving all six GitHub Release assets (`tu-go-{darwin,linux}-{arm64,amd64}.tar.gz`, `tu-go-SHA256SUMS`, `checksums.txt`) required by `shll` and `just dogfood-install`.

## What Changes

### 1. `.github/workflows/release.yml` — Remove formula generation and Homebrew tap push

- Remove the `Generate Go formula (dist/tu.rb — pushed to the tap below)` step:
  ```yaml
      - name: Generate Go formula (dist/tu.rb — pushed to the tap below)
        run: |
          just go-formula "${{ steps.version.outputs.tag }}"
          cat dist/tu.rb
  ```
- Remove the `Update Homebrew tap` step (and its preceding rollback/tap comment block) that clones `sahil87/homebrew-tap` with `secrets.HOMEBREW_TAP_TOKEN` and pushes `Formula/tu.rb`.
- Update workflow comments to match the resulting pipeline:
  - Top header comment: remove the claim that the Homebrew tap depends on the tag (retain tag-driven release notes).
  - `release` job comment: state that the job builds and uploads the six `tu-go-*` Go assets (four tarballs + `tu-go-SHA256SUMS` + `checksums.txt`) to the GitHub Release, with no reference to `dist/tu.rb` or the Homebrew tap.
  - Fail-loud section comment: describe cross-compiling, packaging the `tu-go-*` tarballs, and generating release notes before `Create GitHub Release` (no formula step).
- Preserve all other steps unchanged: `checkout`, `setup-go`, `Create tag (manual dispatch)`, `Extract version from tag`, `setup-just`, `Cross-compile Go binaries` (`just go-build-all`), `Package tu-go assets` (`just go-package`), `Generate release notes` (`just release-notes "${{ steps.version.outputs.tag }}"`), and `Create GitHub Release` (`gh release create` uploading all six assets: `dist/tu-go-darwin-arm64.tar.gz`, `dist/tu-go-darwin-amd64.tar.gz`, `dist/tu-go-linux-arm64.tar.gz`, `dist/tu-go-linux-amd64.tar.gz`, `dist/tu-go-SHA256SUMS`, `dist/checksums.txt`).

### 2. Delete `.github/formula-template.rb`

- Delete `.github/formula-template.rb` from the repository. No remaining script or workflow references it.

### 3. Delete `scripts/go-formula.sh`

- Delete `scripts/go-formula.sh` from the repository.

### 4. `justfile` — Remove `go-formula` recipe, call site, and stale formula comments

- Remove the `go-formula` recipe and its preceding doc comment:
  ```just
  # Generate the Go Homebrew formula into dist/tu.rb (echoed in the release log;
  # release.yml pushes it to the tap as the last release step — plan row X1).
  go-formula tag="":
      scripts/go-formula.sh {{tag}}
  ```
- Remove the `just go-formula` call site from `go-dist`:
  ```just
  # Local end-to-end release pipeline: everything the release job runs minus the
  # uploads (fab-kit's `dist` recipe shape).
  go-dist: go-build-all
      just go-package
  ```
- Update stale comments in `justfile`:
  - Line 12: replace "what the Homebrew formula ships" with release-artifact wording (e.g. "what the release archives ship").
  - Line 43: remove "Homebrew's matrix:" from the `go-build-all` comment (`# The four release targets (darwin/linux x arm64/amd64).`).

### 5. `scripts/release.sh` — Remove tap-update messaging

- Update header comment (line 7) from `"create the GitHub Release, and update the Homebrew tap formula."` to `"and create the GitHub Release."`
- Update final echo (line 105) from:
  ```bash
  echo "Done — $new_tag pushed. CI will cross-compile, create the GitHub Release, and update the Homebrew tap."
  ```
  to:
  ```bash
  echo "Done — $new_tag pushed. CI will cross-compile, package, and create the GitHub Release."
  ```

### 6. `fab/project/context.md` — Update Distribution summary

- Update the `- **Distribution**:` bullet to reflect direct GitHub Release distribution (`tu-go-<os>-<arch>.tar.gz` + `tu-go-SHA256SUMS` + `checksums.txt`, installed via `shll`) rather than Homebrew tap / generated formula.

### Out of Scope (Explicitly Preserved)

- **`src/go/` runtime code** (including `tu update`'s Homebrew `/Cellar/tu/` fallback and `Brew` seam) — preserved so legacy Homebrew installs continue migrating cleanly via `shll` or the frozen tap.
- **`README.md` and `docs/site/install.md`** — neither references automatic tap pushes; updating install prose requires a separate `shll standards` conformance check per Constitution § Toolkit Standards.
- **`fab/project/constitution.md`** — Principle III mentions the generated Homebrew formula; constitutional governance amendments are outside T5's scope.
- **`HOMEBREW_TAP_TOKEN` repository secret** — revoked as post-Wave-2 operator housekeeping after all 8 tool repos merge (Plan Operator Execution Rule #3).

## Affected Memory

- `build/go-release-pipeline`: (modify) Remove the generated Homebrew formula (`dist/tu.rb`, `.github/formula-template.rb`, `scripts/go-formula.sh`, `just go-formula`) and `Update Homebrew tap` step from `release.yml`, update `just go-dist` to `go-build-all` → `go-package`, and remove retired tap-push/formula-layout design decisions and rollback prose.
- `build/toolchain`: (modify) Remove `just go-formula [tag]` (`scripts/go-formula.sh`), `dist/tu.rb`, and Homebrew tap push references from the recipes and tag-anchored release requirements.
- `toolkit/update`: (modify) Remove the stale "and the Homebrew formula" phrase from the overview's cross-reference to `build/go-release-pipeline` (no change to `tu update` runtime contracts).

## Impact

- **CI / Release pipeline**: `.github/workflows/release.yml` no longer depends on `secrets.HOMEBREW_TAP_TOKEN`, `.github/formula-template.rb`, or `just go-formula`; finishes after `Create GitHub Release`.
- **Developer/maintainer recipes**: `just go-formula` is removed; `just go-dist` runs `go-build-all` + `go-package` only; `scripts/release.sh` output no longer mentions Homebrew tap updates.
- **Go module & tests**: Zero changes under `src/go/` or `harness/`; `just go-lint`, `just go-build`, `just go-test`, `just go-diff --placeholder`, and `just go-live` must all remain green.

## Open Questions

None — all decisions are locked by the T5 brief in `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Remove `Update Homebrew tap` and `Generate Go formula` steps from `.github/workflows/release.yml`, delete `.github/formula-template.rb` and `scripts/go-formula.sh`, and remove `go-formula` recipe and its `go-dist` call site from `justfile` | Explicitly mandated by plan T5 brief and user prompt | S:95 R:95 A:95 D:95 |
| 2 | Certain | Keep all six GitHub Release assets (`tu-go-{darwin,linux}-{arm64,amd64}.tar.gz`, `tu-go-SHA256SUMS`, `checksums.txt`) and `gh release create` unchanged | Required by `shll` direct-download installer and `just dogfood-install`; plan retires only Homebrew tap pushes | S:90 R:95 A:95 D:95 |
| 3 | Certain | Leave `src/go/` runtime `tu update` Homebrew fallback (`/Cellar/tu/` detection and `Brew` seam) untouched | `sahil87/homebrew-tap` remains frozen as a migration bridge; T5 is strictly release-CI and formula-helper retirement | S:90 R:95 A:95 D:95 |
| 4 | Certain | Update `scripts/release.sh` comment/echo and `fab/project/context.md` Distribution line to drop tap-update claims | Directly coupled to the removed `release.yml` step; no test pins `scripts/release.sh` output | S:75 R:95 A:90 D:85 |
| 5 | Confident | Leave `README.md`, `docs/site/install.md`, and `fab/project/constitution.md` untouched | Neither `README.md` nor `docs/site/install.md` references automatic tap pushes (and both are governed by `shll standards` per Constitution); amending `constitution.md` Principle III is a separate governance action outside T5 | S:65 R:90 A:75 D:75 |
| 6 | Certain | Do not delete the `HOMEBREW_TAP_TOKEN` GitHub repository secret in this change | Plan Operator Execution Rule #3 specifies revoking the secret as post-Wave-2 housekeeping after all 8 repos merge | S:90 R:95 A:95 D:95 |

6 assumptions (5 certain, 1 confident, 0 tentative, 0 unresolved).
