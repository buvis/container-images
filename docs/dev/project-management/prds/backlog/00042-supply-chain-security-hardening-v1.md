# Supply-chain security hardening

## Problem

Three confirmed supply-chain exposures let untrusted input reach an executable or a privileged token:

1. **Shell injection from scraped upstream versions.** `.github/workflows/get-latest-versions.yaml:56` interpolates `${{ matrix.version }}` straight into a `run:` line: `echo "${{ matrix.version }}" > "./${{ matrix.category }}/${{ matrix.app }}/VERSION"`. That value comes from `latest-version.sh` scraping upstream release names (rompr/tqm/vifm parse a redirect header). A hostile upstream tag executes arbitrary shell in a job that holds `${{ secrets.BOT_TOKEN }}`. The job also has no timeouts, so one hung upstream ties it up for the 6h default.
2. **rompr fetches executable PHP over TLS-disabled HTTP.** `apps/rompr/Dockerfile:38` runs `curl -k -L -o rompr.zip …` (`-k` disables certificate verification) and unzips it into `/app` — a MITM can swap the PHP payload. rompr also never drops root (`Dockerfile:6` `USER root`, no later `USER`), the only service image in the fleet running as root.
3. **tqm downloads a release tarball with no checksum** (`apps/tqm/Dockerfile:6-8`) — otherwise the best-hardened image in the fleet (distroless, nonroot, multi-stage).

## Solution

Pass `${{ matrix.version }}` through `env:` and quote it (`echo "$VER" > …`), and validate it against `^[0-9a-zA-Z][0-9a-zA-Z._-]*$` before use; add `timeout-minutes` to the job and `curl --max-time` to the scrapers. Drop `-k` in rompr; its download stays TLS only, with no checksum. Upstream publishes no checksum: releases 2.16 to 2.29 of fatg3erman/RompR hold only the zip and no hash in their notes (checked 2026-12-10). A hash that the scraper writes beside VERSION would come from the same place as the zip, at the same moment, so it adds nothing over TLS (the asset digest that the GitHub API reports has the same origin). Add a non-root `USER` to rompr, mirroring its sibling images. For tqm, download the checksums file of the same release (`tqm_${VERSION}_checksums.txt`; autobrr/tqm names it so, checked on v1.20.0) and run `sha256sum -c` on the tarball's line from it; no hash is pinned in the repo, so a version bump needs no hand edit. (Note: goss/dgoss download integrity is handled by PRD 00040, not here.)

## Requirements

### Must have
- `get-latest-versions.yaml` no longer interpolates a scraped version into a shell line; the value passes via `env:`, is quoted, and is validated against a strict pattern; a version string containing shell metacharacters cannot execute.
- The `detect-updates` job has `timeout-minutes` and the scrapers use `curl --max-time`.
- rompr's download uses TLS verification (`-k` removed); it is TLS only, with no checksum (see Solution); rompr runs as a non-root `USER` like its siblings.
- tqm's tarball download is integrity-checked with `sha256sum -c` against the checksums file of the same release; no hash is pinned in the repo.

### Nice to have
- Log which `latest-version.sh` scripts were skipped (empty/failed) so a permanently-broken scraper is visible rather than silently skipped forever.
- CHANGELOG entries for rompr and tqm.

## Implementation

### Module: get-latest-versions workflow
- **Location**: `.github/workflows/get-latest-versions.yaml`
- **Responsibility**: inject-safe VERSION write; job timeout; scraper max-time.
- **Exports**: the scheduled update workflow.

### Module: rompr image
- **Location**: `apps/rompr/Dockerfile`, `apps/rompr/entrypoint.sh`
- **Responsibility**: verified TLS download (no checksum; upstream publishes none); non-root runtime.
- **Exports**: the rompr image.

### Module: tqm image
- **Location**: `apps/tqm/Dockerfile`
- **Responsibility**: checksum the release tarball against the checksums file of the same release.
- **Exports**: the tqm image.

### Dependencies
- get-latest-versions workflow: No dependencies (foundation).
- rompr image: No dependencies.
- tqm image: No dependencies.

## Tasks

### Phase 0: Foundation
- [ ] Rewrite `.github/workflows/get-latest-versions.yaml:56` to pass `${{ matrix.version }}` via `env:`, quote it, and validate `^[0-9a-zA-Z][0-9a-zA-Z._-]*$` before writing VERSION; add `timeout-minutes` to the job and `curl --max-time` to the scrapers - Acceptance: yamllint passes; a search with rg confirms no `${{ matrix.version }}` inside a `run:` shell line; a bats case feeds `stable-20260623-slim`, `2.29` and `1.0;rm -rf /` to the validation snippet and asserts accept, accept, reject.

### Phase 1: Core
- [ ] rompr: remove `-k` (TLS only, no checksum: upstream publishes none) and add a non-root `USER` mirroring a sibling image (e.g. snapserver) - Acceptance: `grep -n 'curl -k' apps/rompr/Dockerfile` returns nothing; the Dockerfile has a non-root `USER`; hadolint/build stays green.
- [ ] tqm: in `apps/tqm/Dockerfile`, replace the `curl | tar` pipe with: download `tqm_${VERSION}_linux_${TARGETARCH}.tar.gz` and `tqm_${VERSION}_checksums.txt` from the same release into `/tmp`, write the tarball's line of the checksums file to a file with `grep` (no match fails the build), run `sha256sum -c` on that file, then extract - Acceptance: `rg -n 'checksums.txt' apps/tqm/Dockerfile` and `rg -n 'sha256sum -c' apps/tqm/Dockerfile` both match; `rg -n 'SHA256' apps/tqm/Dockerfile` returns nothing (no hash is stored in the repo; the `FROM` digests are lower-case `sha256`); hadolint passes; build confirmation deferred to CI.

### Phase 2: Integration
- [ ] Add CHANGELOG entries (Security/Fixed) for rompr and tqm; confirm rompr still serves under the non-root user (goss/build) - Acceptance: CHANGELOGs updated; rompr build + any goss checks pass.

## Success Criteria

- A hostile upstream version string cannot inject shell in the scheduled workflow, which now also times out instead of hanging.
- rompr and tqm downloads are TLS-verified; tqm's is also checked against its release checksums file; rompr runs non-root.
- No behavior change to what the images ultimately ship (same versions), only how they are fetched and run.
