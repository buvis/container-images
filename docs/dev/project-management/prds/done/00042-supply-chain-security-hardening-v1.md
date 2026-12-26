---
catchup: force
---

# Supply-chain security hardening

## State of the branch (2026-12-26)

An earlier run built this PRD and stopped before the review, because `chmod` was refused. The mode is now fixed in b2e3f1f2 and `bats tests/shell/` passes. The code is in these commits: cecf883e, a6548389, 148a8d05, 6fade5f5, 292cd0d6, 7ba4c0e9, b2e3f1f2. Commit 7783ffbf repairs the seven scrapers that a6548389 broke, so review it too.

Do not build a task again when its acceptance already passes: check it and close it. Build only what is missing. The review covers all the commits above, because none of them had a review.

## Problem

Three confirmed supply-chain exposures let untrusted input reach an executable or a privileged token:

1. **Shell injection from scraped upstream versions.** `.github/workflows/get-latest-versions.yaml:56` interpolates `${{ matrix.version }}` straight into a `run:` line: `echo "${{ matrix.version }}" > "./${{ matrix.category }}/${{ matrix.app }}/VERSION"`. That value comes from `latest-version.sh` scraping upstream release names (rompr/tqm/vifm parse a redirect header). A hostile upstream tag executes arbitrary shell in a job that holds `${{ secrets.BOT_TOKEN }}`. The two jobs also have no timeouts and the scrapers set no time limit on their download, so one hung upstream ties a job up for the 6h default.
2. **rompr fetches executable PHP with certificate checks off.** `apps/rompr/Dockerfile:38` runs `curl -k -L -o rompr.zip …` (`-k` disables certificate verification) and unzips it into `/app`, so a MITM can swap the PHP payload. rompr also never drops root (`Dockerfile:6` `USER root`, no later `USER`). rompr and kube-exec are the two service images that run as root; PRD 00044 fixes kube-exec.
3. **tqm downloads a release tarball with no checksum** (`apps/tqm/Dockerfile:6-8`). It is otherwise the best-hardened image in the fleet (distroless, nonroot, multi-stage).

One more defect shows while rompr is changed. `apps/rompr/config/nginx_default:22` passes PHP requests to `/var/run/php/php8.2-fpm.sock`, a path with the PHP version in it. The base image is Debian trixie (`apps/mopidy/Dockerfile:24` uses the trixie package list on the same base digest), and the `php-fpm` package there installs a newer PHP, so that socket path is stale. goss checks only that port 8123 listens, so CI does not see it. Not verified by a run (no Docker in the review session); the new goss check below proves the result.

## Solution

Move the version check into `.github/scripts/validate-version.sh` with a bats test, pass the matrix values to the shell through `env:`, add `timeout-minutes` to both jobs and `--max-time 30` to each scraper `curl`.

rompr: drop `-k`; the download stays TLS only, with no checksum. Upstream publishes no checksum: releases 2.16 to 2.29 of fatg3erman/RompR hold only the zip and no hash in their notes (checked 2026-12-10). A hash that the scraper writes beside VERSION would come from the same place as the zip, at the same moment, so it adds nothing over TLS (the asset digest that the GitHub API reports has the same origin). Run rompr as the base image's user `kah` (uid 568) with the exact contract of the rompr module below, and give php-fpm a socket path with no PHP version in it.

tqm: download the checksums file of the same release (`tqm_${VERSION}_checksums.txt`; autobrr/tqm names it so, checked on v1.20.0) and run `sha256sum -c` on the tarball's line from it; no hash is pinned in the repo, so a version bump needs no hand edit. (goss and dgoss download integrity is PRD 00040, not this PRD.)

## Requirements

### Must have
- `get-latest-versions.yaml` holds no `${{ matrix.* }}` value inside a `run:` block; the version passes through `env:`, is quoted, and is checked by `.github/scripts/validate-version.sh` before the VERSION file is written.
- Both jobs of the workflow have `timeout-minutes`; each `curl` in a `latest-version.sh` has `--max-time 30`.
- The detect step logs a `::warning::` line for each `latest-version.sh` that gives no version, so a broken scraper is visible.
- rompr's download uses TLS verification (`-k` removed), with no checksum (see Solution); the rompr container runs as `kah`, and a PHP page answers HTTP 200 in the goss run.
- tqm's tarball download is integrity-checked with `sha256sum -c` against the checksums file of the same release; no hash is pinned in the repo.
- CHANGELOG entries for rompr and tqm.

### Nice to have
- None.

## Implementation

### Module: get-latest-versions workflow
- **Location**: `.github/workflows/get-latest-versions.yaml`, `.github/scripts/validate-version.sh` (new; PRD 00041 creates `.github/scripts/` first, create the directory when it is absent), `tests/shell/validate_version.bats` (new), `tests/shell/README.md`, and the seven scrapers `apps/rompr/latest-version.sh`, `apps/tqm/latest-version.sh`, `apps/vifm/latest-version.sh`, `apps/snapserver/latest-version.sh`, `apps/mopidy/latest-version.sh`, `apps/kube-exec/latest-version.sh`, `base/debian-slim/latest-version.sh`
- **Responsibility**: inject-safe VERSION write; job timeouts; scraper time limit; a warning for a scraper with no result. `validate-version.sh <version>` exits 0 when the argument matches `^[0-9a-zA-Z][0-9a-zA-Z._-]*$` as a whole and is at most 64 characters long; otherwise it prints `invalid version: <argument>` to stderr and exits 1. No argument also exits 1.
- **Exports**: the scheduled update workflow; the script.
- New symbols: `validate-version.sh`, `validate_version.bats`

### Module: rompr image
- **Location**: `apps/rompr/Dockerfile`, `apps/rompr/entrypoint.sh`, `apps/rompr/config/nginx_default`, `apps/rompr/goss.yaml`, `apps/rompr/CHANGELOG.md`
- **Responsibility**: verified TLS download (no checksum; upstream publishes none); non-root runtime. The contract (the settings come from the php-fpm and nginx documentation and were not run, because the session has no Docker; the goss check in CI is the proof) (unverified library claim):
  - The build steps stay under `USER root`. `USER kah` is set after the last `RUN` and before `CMD`.
  - `/app` is owned by `kah:kah` (in place of `www-data:www-data`).
  - php-fpm, in the `RUN` step that knows `PHP_VERSION`: in `/etc/php/${PHP_VERSION}/fpm/pool.d/www.conf` set `listen = /run/php/rompr-fpm.sock` and delete the lines that start with `listen.owner` and `listen.group` (a non-root php-fpm stops when it cannot `chown` its socket); in `/etc/php/${PHP_VERSION}/fpm/php-fpm.conf` set `pid = /run/php/php-fpm.pid` and `error_log = /proc/self/fd/2`; `chown -R kah:kah /run/php`.
  - nginx: in `/etc/nginx/nginx.conf` set `pid /tmp/nginx.pid;`; `chown -R kah:kah /var/lib/nginx /var/log/nginx`.
  - `apps/rompr/config/nginx_default`: `fastcgi_pass unix:/run/php/rompr-fpm.sock;`. Port 8123 is unchanged.
  - `apps/rompr/entrypoint.sh`: `set -e` is the first command; the `rm /run/nginx.pid` line is removed; php-fpm starts with `"/usr/sbin/php-fpm${PHP_VERSION}" --daemonize` in place of the init script (the init script needs root); the last line stays `exec /usr/sbin/nginx -g 'daemon off;'`.
  - `apps/rompr/goss.yaml` keeps the port check and adds an `http` check: `http://localhost:8123/phpinfo.php` answers status 200 (the Dockerfile writes that file).
- **Exports**: the rompr image.

### Module: tqm image
- **Location**: `apps/tqm/Dockerfile`, `apps/tqm/CHANGELOG.md`
- **Responsibility**: checksum the release tarball against the checksums file of the same release.
- **Exports**: the tqm image.

### Dependencies
- get-latest-versions workflow: No dependencies (foundation).
- rompr image: No dependencies.
- tqm image: No dependencies.

## Tasks

### Phase 0: Foundation
- [ ] Add `.github/scripts/validate-version.sh` (POSIX `sh`, executable) per the module block, and `tests/shell/validate_version.bats`: `stable-20260623-slim`, `2.29` and `v1.20.0` are accepted; `1.0;rm -rf /`, `$(id)`, `1.0 2.0`, a value that starts with `-`, the empty string, no argument and a 65-character value are rejected with exit 1. Add a row for the bats file to the Layout table of `tests/shell/README.md` (no deps) - Acceptance: `bats tests/shell/validate_version.bats` passes; `shellcheck .github/scripts/validate-version.sh` passes.
- [ ] In `.github/workflows/get-latest-versions.yaml`: (1) the step "Update VERSION file" gets `env:` with `VERSION: ${{ matrix.version }}`, `CATEGORY: ${{ matrix.category }}`, `APP: ${{ matrix.app }}`, and its `run:` block has two commands: `.github/scripts/validate-version.sh "$VERSION"` and `printf '%s\n' "$VERSION" > "./${CATEGORY}/${APP}/VERSION"`; (2) `detect-updates` gets `timeout-minutes: 15` and `create-pr` gets `timeout-minutes: 10`; (3) in the detect loop, a `latest-version.sh` that fails or prints nothing or `null` gives the line `::warning::<category>/<app>: latest-version.sh gave no version` and the loop goes on to the next image (the step runs under `bash -e`, so guard the call: `latest=$(bash "<script>") || latest=""`). Change nothing in the pull request step (depends on: script) - Acceptance: `yamllint -c .github/yamllint.config.yaml .github/workflows/get-latest-versions.yaml` passes; `rg -n 'run:.*matrix\.' .github/workflows/get-latest-versions.yaml` returns nothing; `rg -c 'matrix\.(version|category|app)' .github/workflows/get-latest-versions.yaml` prints 6 (the three `env` lines and the `branch`, `title` and `commit-message` inputs); `rg -c 'timeout-minutes' .github/workflows/get-latest-versions.yaml` prints 2; `rg -n 'gave no version' .github/workflows/get-latest-versions.yaml` matches.
- [ ] Add `--max-time 30` to the `curl` call in each of the seven `latest-version.sh` files of the module block; change nothing else in them (no deps) - Acceptance: `rg -c -e '--max-time 30' apps base -g 'latest-version.sh'` lists seven files with count 1; `rg -c 'curl' apps base -g 'latest-version.sh'` lists the same seven files with count 1.

### Phase 1: Core
- [ ] rompr: remove `-k` from the download and apply the non-root contract of the rompr module block to `apps/rompr/Dockerfile`, `apps/rompr/entrypoint.sh`, `apps/rompr/config/nginx_default` and `apps/rompr/goss.yaml` (depends on: none) - Acceptance: `rg -n 'curl -k' apps/rompr/Dockerfile` returns nothing; the last `USER` line of the Dockerfile is `USER kah` and no `RUN` follows it; `rg -n 'www-data' apps/rompr/Dockerfile` returns nothing; `rg -n 'rompr-fpm.sock' apps/rompr/Dockerfile apps/rompr/config/nginx_default` matches in both files; `rg -n 'php8\.2' apps/rompr` returns nothing; `rg -n 'init.d|nginx.pid' apps/rompr/entrypoint.sh` returns nothing; `rg -n 'phpinfo.php' apps/rompr/goss.yaml` matches; `hadolint apps/rompr/Dockerfile` reports no error; `shellcheck apps/rompr/entrypoint.sh` passes; the build and the goss run are deferred to CI (the session has no Docker).
- [ ] tqm: in `apps/tqm/Dockerfile`, replace the `curl | tar` pipe with: `WORKDIR /tmp`; download `tqm_${VERSION}_linux_${TARGETARCH}.tar.gz` and `tqm_${VERSION}_checksums.txt` from the same release into `/tmp` under those file names; write the tarball's line of the checksums file to a file with `grep` (no match fails the build); run `sha256sum -c` on that file in `/tmp`; then extract into `/tmp`. The `COPY --from=download /tmp/tqm` line stays (depends on: none) - Acceptance: `rg -n 'checksums.txt' apps/tqm/Dockerfile` and `rg -n 'sha256sum -c' apps/tqm/Dockerfile` both match; `rg -n 'SHA256' apps/tqm/Dockerfile` returns nothing (no hash is stored in the repo; the `FROM` digests are lower-case `sha256`); `rg -n 'curl.*\| *tar' apps/tqm/Dockerfile` returns nothing; `hadolint apps/tqm/Dockerfile` reports no error; the build is deferred to CI.

### Phase 2: Integration
- [ ] Add CHANGELOG entries under `[Unreleased]`, each prefixed with the image name. `apps/rompr/CHANGELOG.md`: a `### Security` bullet (download verifies the TLS certificate), a `### Changed` bullet (the container runs as user `kah`, uid 568, not root; a volume mounted at `/app` that an older image wrote is owned by `www-data`, uid 33, and its owner must change to 568 before the upgrade), a `### Fixed` bullet (PHP requests no longer depend on the PHP version in the socket path). `apps/tqm/CHANGELOG.md`: a `### Security` bullet (the release tarball is checked against the release checksums file). Read each file first; add to an existing block of the same name and do not make a second one (depends on: Phase 1) - Acceptance: each of the four bullets is in its file; for each file, no `### ` heading is twice inside `[Unreleased]`; `bats tests/shell/` passes.

## Success Criteria

- A hostile upstream version string cannot inject shell in the scheduled workflow, which now also times out and names a broken scraper.
- rompr and tqm downloads are TLS-verified; tqm's is also checked against its release checksums file; rompr runs as `kah` and its goss run proves that PHP answers.
- The images ship the same upstream versions as before; only how they are fetched and run changes.
