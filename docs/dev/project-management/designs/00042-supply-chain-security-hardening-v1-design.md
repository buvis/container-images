# Design: supply-chain security hardening (PRD 00042)

## Architecture fit

Three independent leaf changes, no shared code: the scheduled CI workflow (`.github/workflows/get-latest-versions.yaml`, helper in `.github/scripts/` beside `release-notes.sh` and `lint-changelog.sh`, bats in `tests/shell/`), the `apps/rompr` image and the `apps/tqm` image. rompr inherits `base/debian-slim`: user `kah` (uid 568), `ENTRYPOINT ["/usr/bin/tini","--"]`, `WORKDIR /app`, `ENV UMASK=0002`. Image builds and goss run only in CI (`.github/actions/build-image`, goss v0.3.16, `GOSS_SLEEP` 30).

## Module placement

New files:
- `.github/scripts/validate-version.sh` (mode 0755)
- `tests/shell/validate_version.bats`

Edits:
- `.github/workflows/get-latest-versions.yaml`
- `apps/{rompr,tqm,vifm,snapserver,mopidy,kube-exec}/latest-version.sh`, `base/debian-slim/latest-version.sh`
- `apps/rompr/{Dockerfile,entrypoint.sh,config/nginx_default,goss.yaml,CHANGELOG.md}`
- `apps/tqm/{Dockerfile,CHANGELOG.md}`
- `tests/shell/README.md` (one Layout row)

## Interfaces & contracts

### validate-version.sh

`validate-version.sh <version>`, `#!/bin/sh`, `set -eu`, `LC_ALL=C`. Exit 0 when the whole argument matches `^[0-9a-zA-Z][0-9a-zA-Z._-]*$` and is at most 64 characters. Otherwise print `invalid version: <argument>` to stderr as exactly one line and exit 1: the argument is printed unchanged except that control characters (newline and CR included) are replaced by `?`, so no part of it can start a line and become a `::` workflow command: `printf 'invalid version: %s\n' "$(printf '%s' "$v" | tr '[:cntrl:]' '?')" >&2`. Bats cases assert that `v#1` prints `invalid version: v#1` and that `1.0<newline>::error::x` produces exactly one stderr line. Residual, accepted: the legacy `##[` form is not filtered; the runner's state-changing legacy commands are disabled. No argument exits 1 (read it as `${1:-}`). Match the whole string with a `case` pattern (`''|[!0-9a-zA-Z]*|*[!0-9a-zA-Z._-]*`) and `${#v} -le 64`, not line-based `grep`, so an embedded newline is rejected.

Bats cases: accept `stable-20260623-slim`, `2.29`, `v1.20.0`; reject `1.0;rm -rf /`, `$(id)`, `1.0 2.0`, `-x`, empty string, no argument, a 65-character value, and `1.0<newline>x`.

### Workflow

- Step "Update VERSION file": `env:` holds `VERSION: ${{ matrix.version }}`, `CATEGORY: ${{ matrix.category }}`, `APP: ${{ matrix.app }}`; `run:` is a block with exactly two commands:
  - `.github/scripts/validate-version.sh "$VERSION"`
  - `printf '%s\n' "$VERSION" > "./${CATEGORY}/${APP}/VERSION"`
- Job `detect-updates`: `timeout-minutes: 15`. Job `create-pr`: `timeout-minutes: 10`.
- Detect loop: `latest=$(bash "./${category}/${app}/latest-version.sh") || latest=""`; when `latest` is empty or `null`, `echo "::warning::${category}/${app}: latest-version.sh gave no version"` and `continue`; otherwise the existing `!= current` comparison.
- The pull request step and auto-merge step do not change.
- Each of the seven `latest-version.sh`: add `--max-time 30` to its single `curl`; nothing else.

### rompr

- Download: `curl -L -o rompr.zip https://github.com/fatg3erman/RompR/releases/download/${VERSION}/rompr-${VERSION}.zip` (no `-k`, no checksum).
- `/app`: `chown -R kah:kah /app` replaces `www-data:www-data`.
- In the "Configure web server" `RUN` (which knows `PHP_VERSION`), add:
  - `/etc/php/${PHP_VERSION}/fpm/pool.d/www.conf`: `listen = /run/php/rompr-fpm.sock`; delete lines starting `listen.owner` and `listen.group`
  - `/etc/php/${PHP_VERSION}/fpm/php-fpm.conf`: `pid = /run/php/php-fpm.pid`, `error_log = /proc/self/fd/2`
  - `/etc/nginx/nginx.conf`: `pid /tmp/nginx.pid;`
  - `chown -R kah:kah /run/php /var/lib/nginx /var/log/nginx`
  - remove `update-rc.d php${PHP_VERSION}-fpm defaults` (no init script is used)
- `USER kah` after the last `RUN`, before `CMD`; `USER root` stays at the top.
- `config/nginx_default`: `fastcgi_pass unix:/run/php/rompr-fpm.sock;`; port 8123 unchanged.
- `entrypoint.sh`:
  ```bash
  #!/usr/bin/env bash
  set -e

  PHP_VERSION=$(php -v | head -n 1 | tail -n 1 | cut -d " " -f 2 | cut -c 1-3)

  "/usr/sbin/php-fpm${PHP_VERSION}" --daemonize
  exec /usr/sbin/nginx -g 'daemon off;'
  ```
- `goss.yaml`, added beside the port check:
  ```yaml
  http:
    http://localhost:8123/phpinfo.php:
      status: 200
  ```

### tqm

The download stage becomes:

```dockerfile
WORKDIR /tmp

# hadolint ignore=DL3018
RUN apk add --no-cache curl tar \
 && base="https://github.com/autobrr/tqm/releases/download/v${VERSION}" \
 && file="tqm_${VERSION}_linux_${TARGETARCH}.tar.gz" \
 && curl -fsSLO "${base}/${file}" \
 && curl -fsSLO "${base}/tqm_${VERSION}_checksums.txt" \
 && grep " ${file}\$" "tqm_${VERSION}_checksums.txt" > tarball.sha256 \
 && sha256sum -c tarball.sha256 \
 && tar xzf "${file}" -C /tmp
```

(the `hadolint ignore` line only if hadolint reports it). `COPY --from=download /tmp/tqm /usr/local/bin/tqm` stays.

### CHANGELOG bullets, under `[Unreleased]`

- rompr `### Security`: `**rompr**: the release download verifies the TLS certificate`
- rompr `### Changed`: `**rompr**: the container runs as user kah (uid 568), not root; a volume at or below /app written by an older image is owned by www-data (uid 33): back it up and change its owner to 568 before the upgrade (`chown -R 568:568 <volume path>`); to go back to an older image, run `chown -R 33:33 <volume path>``
- rompr `### Fixed`: `**rompr**: PHP requests no longer depend on the PHP version in the socket path`
- tqm `### Security`: `**tqm**: the release tarball is checked against the release checksums file`

## Data flow

Scraper prints a version -> detect step warns and skips on none, else adds it to the JSON matrix -> `create-pr` passes it through `env:` -> `validate-version.sh` gates it (a failure stops the job before the `BOT_TOKEN` pull request step) -> VERSION file -> pull request.

rompr request: nginx (kah, :8123) -> `/run/php/rompr-fpm.sock` (kah, mode 0660) -> php-fpm (kah).

tqm build: tarball and checksums file -> the tarball's line -> `sha256sum -c` -> extract.

## Reuse inventory

- `.github/scripts/release-notes.sh`, `lint-changelog.sh`: location and bats pattern for a new CI script (`tests/shell/release_notes.bats`, `lint_changelog.bats`; helpers in `tests/shell/lib/common.bash`).
- `.github/actions/build-image/action.yaml` `sha256sum -c -` step: the repo's checksum idiom (pinned hashes there; tqm reads the release file instead).
- `base/debian-slim` user `kah`: no new user needed.
- Version validator: nothing found, greps tried: `rg -n "validate|sanitiz|version" .github/scripts`, `ls .github/scripts`.

## Alternatives considered

1. Smallest diff: only `env:` plus quoting in the workflow, only drop `-k`. Closes the injection but leaves hostile values in VERSION (a path or newline reaches build args and tags), root in rompr and an unchecked tqm tarball.
2. Chosen: validator script, non-root rompr, same-release checksum for tqm. The extra size buys a testable input gate, no root service and detection of a corrupted or swapped tarball.
3. Pin hashes in the repo: rejected, a version bump would need a hand edit (Renovate/scraper cannot co-bump), and upstream RompR publishes no checksum.

## Risks & edge cases

- Non-root nginx and php-fpm settings are from documentation and not run (no Docker). The goss http check in CI is the proof. nginx's `user` directive and the pool's `user`/`group` are ignored with a notice when not root.
- `error_log = /proc/self/fd/2` needs a reopenable stderr (docker pipe). If a runtime gives a socket, php-fpm fails to start and `set -e` stops the container loudly.
- Existing `/app` volumes owned by uid 33 keep old ownership and old app files; documented in CHANGELOG, no migration in the entrypoint.
- Rollback: the workflow and tqm changes revert with `git revert`. rompr is rolled back by deploying the previous image tag and, when the volume owner was changed, `chown -R 33:33` on it. The image change writes no data and converts no format, so the ownership is the only state to restore; a volume with mixed owners is restored from the backup. The repo owner (tbouska) operates this.
- The same-release checksum does not protect against a compromised release; it only binds the tarball to what the release lists. Accepted by the PRD.
- A scraped tag with `+` or `/` is rejected by the validator: the `create-pr` job fails visibly. No current scraper yields one.
- `curl --max-time 30` on a timeout gives empty output, which now warns.
- Likely next changes: kube-exec non-root (PRD 00044), more scrapers (they get the warning and validator for free), a PHP major bump (socket path no longer depends on it).

## Test strategy outline

- `bats tests/shell/validate_version.bats`, then `bats tests/shell/`.
- `shellcheck` on the script and `entrypoint.sh`; `hadolint` on both Dockerfiles; `yamllint -c .github/yamllint.config.yaml` on the workflow.
- The PRD's `rg` acceptance checks.
- Image builds and goss: CI only.

## Review log

- non-blocker: goss does not prove `/app/rompr/{prefs,albumart}` are writable by kah (phpinfo.php is read-only and root-owned).
- non-blocker: rompr volume note should say "at or below /app" and how to go back to an older image (owner back to 33).
- non-blocker: editing seven scrapers rebuilds and republishes their images on merge (`release.yaml` path filter `apps/**`, `base/**`).
- non-blocker: arm builds of rompr are first built at release, not in PR CI (snapserver already downloads with TLS on the same base).
- question: the exact `sed` expressions are not given; anchor each pattern (`^listen = `, `^listen\.(owner|group)`, `^pid `, `^error_log = `).
dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 4, question 1
- non-blocker: a scraper pipeline may hide a curl timeout with partial output; the validator and the pull request review are the remaining gates.
- non-blocker: php-fpm may be unable to reopen stderr as uid 568 even on a pipe; the CI goss run is the proof.
- non-blocker: HTTP 200 alone does not prove PHP executed (a dead php-fpm gives 502); a body check would be stronger.
- non-blocker: `grep` treats dots in the file name as wildcards; the PRD asks for `grep`, and `sha256sum -c` checks every matched line.
- question: matrix failure isolation (answered: `create-pr` already has `fail-fast: false`).
dispatch 2 (codex): cardinal-sin 1, blocker 1, non-blocker 4, question 1
dispatch 3 (codex): cardinal-sin 0, blocker 1, non-blocker 0, question 0
- dispatch 3 confirmed the rollback and injection findings closed. Its blocker (replacing `#` broke the PRD's stderr message) is fixed by replacing control characters only; that last edit was not re-reviewed (dispatch ceiling). The per-task and PRD reviews see it in code.
