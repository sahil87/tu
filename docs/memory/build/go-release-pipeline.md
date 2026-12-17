---
type: memory
description: "Go release pipeline — four cross-compiled tu-go-<os>-<arch>.tar.gz assets (flat: tu + vendored platform ccusage + tu.default.conf) plus tu-go-SHA256SUMS and checksums.txt, the CCUSAGE_VERSION sole pin, npm-registry curl fetch, tag-driven GitHub Release publishing, and the per-PR cross-compile lane"
---
# Go Release Pipeline

**Domain**: build

## Overview

The release pipeline for the Go binary shipped via direct GitHub Release installs (`shll`): `just go-build-all` cross-compiles four targets, `just go-package` packs each binary with the target platform's vendored ccusage and `tu.default.conf` into a flat `tu-go-<os>-<arch>.tar.gz` plus `dist/tu-go-SHA256SUMS` and `dist/checksums.txt`, and `release.yml` uploads the six assets to the GitHub Release (0118, efli, cgcn). Maintainers can install a specific build with `just dogfood-install [tag]`. The recipes sit beside the dev recipes documented in [toolchain](/build/toolchain.md); the vendor-first resolution the layouts satisfy is in [ccusage-adapter](/source/ccusage-adapter.md).

## Requirements

### Requirement: The `tu-go-*` asset contract
Each release carries four archives `tu-go-<os>-<arch>.tar.gz` for `darwin arm64`, `darwin amd64`, `linux arm64`, `linux amd64` (Go's GOOS/GOARCH spellings) plus `tu-go-SHA256SUMS` and `checksums.txt`. Every archive is **flat** — no top-level directory — and contains exactly three file members: `tu` (0755), `vendor/ccusage/bin/ccusage` (0755), and `tu.default.conf` (a copy of the repo-root file, for layout parity with the Node formula's `libexec/`; the Go binary reads its `go:embed`ded copy). Both checksum files use standard `sha256sum` format — `<sha>  tu-go-<os>-<arch>.tar.gz`, two spaces, bare filenames, one line per archive — produced with `shasum -a 256` (present on macOS and Linux); `dist/checksums.txt` lists the four archives in `LC_ALL=C` sorted order for `shll`'s fail-closed release verifier while `dist/tu-go-SHA256SUMS` is retained for `scripts/dogfood-install.sh` and existing consumers. This layout is what `ccusage.ResolveBinary` expects: the vendor tree sits beside the real binary (0118, efli).

#### Scenario: Archive member check
- **GIVEN** the four archives were built
- **WHEN** `tar tzf` lists each archive's non-directory members
- **THEN** they are exactly `tu`, `tu.default.conf`, `vendor/ccusage/bin/ccusage`; any deviation fails `scripts/package-go.sh` with the member-contract error on stderr

### Requirement: `CCUSAGE_VERSION` is the sole ccusage pin
The repo-root file `CCUSAGE_VERSION` pins vendored ccusage to `20.1.2` on one newline-terminated line. `scripts/package-go.sh` reads the pin before any network fetch. The generated placeholder corpus represents the same release. ([placeholder-corpus](/harness/placeholder-corpus.md)) (0118) (6wpm) (0gma)

### Requirement: ccusage fetch from the npm registry
For each platform the script maps Go arch to npm arch — `amd64`→`x64`, `arm64` unchanged, os unchanged — and fetches `https://registry.npmjs.org/@ccusage/ccusage-<npm_os>-<npm_arch>/-/ccusage-<npm_os>-<npm_arch>-<CCUSAGE_VERSION>.tgz` with `curl -fsSL` into `dist/ccusage-tarballs/`, skipping a tarball that is already cached there. A non-2xx response removes the partial file and fails the script with `error: failed to fetch <url>` on stderr. Exactly `package/bin/ccusage` is extracted from the tarball into the staging tree. No node/npm is involved in the fetch — `curl` only (0118).

#### Scenario: A version the registry does not have
- **GIVEN** `CCUSAGE_VERSION` names an unpublished version
- **WHEN** `just go-package` runs
- **THEN** curl fails, the failing URL is on stderr, the script exits non-zero, and no partial archive for that platform is left in `dist/`

### Requirement: Cross-compile and packaging recipes
`just go-build-target <os> <arch>` writes `dist/bin/tu-<os>-<arch>` with `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch>` and `-ldflags "-X main.version={{go_version}}"` for `./cmd/tu` only — `turepair` is a maintainer tool, not shipped. The skill drift guard lives in the private `_go-skill-guard` recipe shared by `go-build` and `go-build-target`. `just go-build-all` runs the four targets. `just go-package` runs `scripts/package-go.sh`, which requires the four `dist/bin/tu-<os>-<arch>` binaries (`ERROR: Missing dist/bin/tu-<os>-<arch> — run 'just go-build-all' first.`, exit 1), stages `dist/staging-tu-go-<os>-<arch>/`, writes the archive via `COPYFILE_DISABLE=1 tar czf … -C <staging> tu vendor tu.default.conf`, prints `  tu-go-<os>-<arch>.tar.gz (<bytes> bytes)`, then writes the sums file and runs the **host smoke test**: the archive matching `uname -s`/`uname -m` is extracted to a temp dir and must print exactly `tu version $(git describe --tags --always 2>/dev/null || echo dev)` from `./tu --version` — the same expression the justfile stamped, so it agrees by construction; at release the checkout is the tag, so the string is `tu version vX.Y.Z` — and exit 0 from `./vendor/ccusage/bin/ccusage --version` — the one pre-release execution of the tarball layout against vendor-first resolution; the other three archives are checked structurally only. `just go-dist` is the local aggregate (`go-build-all` → `go-package`) — everything the release job runs minus the uploads (0118, cgcn).

#### Scenario: Host smoke test
- **GIVEN** the four archives built on linux/amd64 at a tagged checkout `v0.12.3`
- **WHEN** the smoke test runs
- **THEN** `tu-go-linux-amd64.tar.gz` is extracted, `./tu --version` prints `tu version v0.12.3` byte-for-byte, the vendored ccusage runs, and the temp dir is removed

The packaging smoke test invokes the extracted ccusage binary's `--version` directly with the shell's inherited environment. tu's runtime and `tudiff capture` apply their child telemetry override in their own exec paths. ([ccusage-adapter](/source/ccusage-adapter.md), [fixture-corpus](/harness/fixture-corpus.md))

### Requirement: `release.yml` builds the Go assets and publishes the GitHub Release
The `release` job runs in exactly two cases: a `v*` tag push and `workflow_dispatch` (which runs `scripts/release.sh "${{ inputs.bump }}"` — tag only, no commit — then reads the new tag back via `git tag --sort=-v:refname | head -1`); its checkout uses `fetch-depth: 0` and `ref:` the pushed tag or `main` on dispatch. It runs `actions/setup-go` (same pinned SHA as `ci.yml`, `go-version-file: src/go/go.mod`, `cache: false`), then `just go-build-all`, `just go-package`, and `just release-notes "<tag>"` — all **before** "Create GitHub Release". No step carries `continue-on-error`: a Go failure aborts the run before the Release is touched (the job's fail-loud-first ordering). `gh release create` is the final step and uploads the six assets (`dist/tu-go-darwin-arm64.tar.gz`, `dist/tu-go-darwin-amd64.tar.gz`, `dist/tu-go-linux-arm64.tar.gz`, `dist/tu-go-linux-amd64.tar.gz`, `dist/tu-go-SHA256SUMS`, `dist/checksums.txt`). `release.yml` does not generate a Homebrew formula or push to `sahil87/homebrew-tap` (0118, 6wpm, efli, cgcn).

#### Scenario: A green release publishes the six Go assets
- **GIVEN** a `v*` tag push
- **WHEN** the `release` job runs
- **THEN** the Go build, packaging, and release-notes steps run before `gh release create`, and the Release carries the four `tu-go-*.tar.gz` archives plus `tu-go-SHA256SUMS` and `checksums.txt` as its final step

### Requirement: CI cross-compiles on every PR
`ci.yml`'s `go-build-and-test` lane runs a `Cross-compile` step (`just go-build-all`) after `just go-build` — no network — so GOOS-specific compile breaks surface on every PR. The network-dependent packaging runs at release time and via `just go-dist` locally, not in the PR gate (a registry hiccup must not block merges). `go-diff` and `ci-gate` are unchanged (0118).

#### Scenario: A PR touching src/go
- **GIVEN** a pull request against main
- **WHEN** CI runs
- **THEN** all four release targets compile in the `go-build-and-test` lane

## Design Decisions

### Release artifacts live under `dist/`, the dev binary stays in `bin/`
**Decision**: Cross-compiled binaries go to `dist/bin/tu-<os>-<arch>`; archives and checksum files go to `dist/`; `bin/tu` remains the harness's dev binary.
**Why**: Matches sibling toolkit repos (`dist/bin/` for binaries, `dist/` for release archives); `tu` is not published to a package registry so no `files`-sweep concern applies to release artifacts.
**Rejected**: `bin/release/` — diverges from every sibling's layout for no gain; `dist/go/` — extra nesting for no benefit.
*Introduced by*: 260917-0118-go-release-pipeline

### ccusage tarballs come from the npm registry via curl, pinned by `CCUSAGE_VERSION`
**Decision**: `curl -fsSL` the `@ccusage/ccusage-<os>-<arch>` tarball URL and extract `package/bin/ccusage`; no node/npm in the fetch path; no separate upstream integrity check.
**Why**: The fetch needs no runtime beyond curl; `tu-go-SHA256SUMS` and `checksums.txt` over the repo's own archives are what installs verify; the registry's integrity field comes from the same source.
**Rejected**: `npm pack` — needs node; `npm install` of the host package — vendors only the host's platform.
*Introduced by*: 260917-0118-go-release-pipeline

### Direct GitHub Release distribution replaces Homebrew tap pushes
**Decision**: `release.yml` terminates at `Create GitHub Release` with the six `tu-go-*` / checksum assets, with no formula template, formula generation script, or `Update Homebrew tap` step.
**Why**: `shll` installs and updates `tu` directly from GitHub Release tarballs verified against `checksums.txt`, and `sahil87/homebrew-tap` is frozen as a migration bridge; dropping tap pushes removes `HOMEBREW_TAP_TOKEN` management and CI failure surface across releases.
**Rejected**: Gating the tap step with an `if:` condition or retaining `just go-formula` as unused local tooling — keeps dead template/script maintenance and risks bitrot.
*Introduced by*: 261217-cgcn-drop-homebrew-tap-ci
