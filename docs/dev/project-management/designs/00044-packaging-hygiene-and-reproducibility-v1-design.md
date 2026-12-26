# Design: 00044 packaging hygiene and reproducibility

## Architecture fit

Leaf image directories (`apps/mopidy`, `apps/vifm`, `apps/kube-exec`), the root base (`base/debian-slim`), and the shared CI wiring (`.github/dep-map.json`, `.github/actions/build-image/action.yaml`, `.github/workflows/test.yaml`, `renovate.json`). No operator, webui or koolna marker-contract code.

The dep-map edge moves mopidy, rompr, snapserver and vifm from the `build-base` matrix to the `build-stack` matrix in `test.yaml` and `release.yaml` (`STACK_NAMES` is every dep-map child). Both `build-stack` jobs already use `always()`, so a skipped `build-base` does not skip them.

## Module placement

New file: `base/debian-slim/DIGEST`.

Edits: `.github/dep-map.json`, `base/debian-slim/{Dockerfile,README.md,CHANGELOG.md}`, `renovate.json`, `.github/actions/build-image/action.yaml`, `.github/workflows/test.yaml`, `tests/shell/build_image_action.bats`, `apps/mopidy/{Dockerfile,requirements.txt,entrypoint.sh,goss.yaml,CHANGELOG.md}`, `apps/vifm/{Dockerfile,entrypoint.sh,CHANGELOG.md}`, `apps/kube-exec/{Dockerfile,entrypoint.sh,scripts/kube_exec.py,CHANGELOG.md}`, `CLAUDE.md`.

Deleted: `apps/mopidy/patches/fix-gstreamer-structurewrapper.py`.

`.github/actions/build-image/action.yaml` exists, so the PRD's fallback (editing eight build args in the workflows) does not apply.

## Interfaces & contracts

`.github/dep-map.json` gains, beside the unchanged `koolna-base` key:

```json
"debian-slim": ["mopidy", "rompr", "snapserver", "vifm"]
```

`base/debian-slim/DIGEST`: exactly one line plus newline:

```
sha256:09afc6087a444deec19abd798c3329eb75ced50e45e37455e4fe638ef4bc84db
```

(Copy it from the current `ARG VERSION` default in `base/debian-slim/Dockerfile`, not from this doc.)

`base/debian-slim/Dockerfile` head:

```dockerfile
ARG VERSION=stable-slim
ARG DIGEST

FROM debian:${VERSION}@${DIGEST}
```

The later `ARG VERSION` after `FROM` stays. `base/debian-slim/VERSION` is unchanged and never holds a digest.

`base/debian-slim/README.md` gains: a local build passes `--build-arg DIGEST=$(cat base/debian-slim/DIGEST)`.

`renovate.json`, second entry of `customManagers`:

```json
{
  "customType": "regex",
  "managerFilePatterns": ["/^base/debian-slim/DIGEST$/"],
  "matchStrings": ["^(?<currentDigest>sha256:[a-f0-9]{64})\\s*$"],
  "datasourceTemplate": "docker",
  "depNameTemplate": "debian",
  "currentValueTemplate": "stable-slim"
}
```

`action.yaml`, Prepare step, appended:

```bash
echo "digest=$(cat "./${CATEGORY}/${{ inputs.container }}/DIGEST" 2>/dev/null)" >> $GITHUB_OUTPUT
```

A missing file gives an empty value and the step still succeeds (the status is that of `echo`). Both build steps (`Build test image`, `Build`) use:

```yaml
build-args: |
  VERSION=${{ steps.prep.outputs.version }}
  DIGEST=${{ steps.prep.outputs.digest }}
```

`tests/shell/build_image_action.bats` changes in the same task as `action.yaml`:

- In the test "build-image final build publishes, tags and caches only when pushing", the awk key alternation becomes `(build-args|secrets|push|platforms|tags|cache-from|cache-to)`, and the expected block starts with `build-args: |`, `VERSION=${{ steps.prep.outputs.version }}`, `DIGEST=${{ steps.prep.outputs.digest }}`.
- New test "both build steps pass the version and the digest": each of `VERSION=...` and `DIGEST=...` occurs exactly twice in the action.
- New test for the Prepare step's `digest` output: run its `run:` block (extracted as `extract_goss_script` does, with `${{ inputs.container }}` substituted) in a temp tree, once with a `DIGEST` file (`digest=sha256:...`) and once without (`digest=`, exit 0).

`test.yaml`, job `shell-tests`, new step; no new job, `test-success.needs` unchanged:

```yaml
- name: Compile kube-exec
  run: python3 -m py_compile apps/kube-exec/scripts/kube_exec.py
```

`apps/mopidy/Dockerfile`, above the `# hadolint ignore=` line of the "Install Mopidy" step, so that the pragma stays adjacent to `RUN` (the Renovate comment and `ARG` lines are adjacent):

```dockerfile
# renovate: datasource=deb depName=mopidy versioning=deb registryUrl=https://apt.mopidy.com?suite=trixie&components=main&binaryArch=amd64
ARG MOPIDY_VERSION=4.0.5-1
```

and the package line `mopidy` becomes `mopidy=${MOPIDY_VERSION}`. The patch comment, `COPY` and `RUN` lines are removed. The comment above the extensions install drops "and a PyPI Mopidy would shadow the patched scan.py" and keeps the pygobject reason and the "shadow apt" warning.

`apps/mopidy/requirements.txt`: `youtube-dl==2021.12.17` becomes `yt-dlp==2026.12.12`; the header's parenthesis becomes `(pygobject cannot be built in this image, and a PyPI Mopidy would shadow the apt one)`. Neither file contains the word "patch" afterwards.

`apps/mopidy/goss.yaml`, added beside `port`:

```yaml
http:
  http://localhost:6680/iris/:
    status: 200
```

`apps/vifm/Dockerfile`: the line `  chown -R kah /app \` becomes `  && chown -R kah /app \`.

Entrypoint last lines:

- mopidy: `exec /usr/bin/mopidy --config /config/mopidy.conf`
- vifm: `exec /usr/bin/vifm`
- kube-exec: `exec python ./kube_exec.py`

`apps/kube-exec/Dockerfile`: `USER 65534:65534` on the line after `RUN pip install --no-cache-dir -r requirements.txt`.

`apps/kube-exec/scripts/kube_exec.py`, head:

```python
import signal
import sys
from os import environ as env

from kubernetes import client, config
from kubernetes.stream import stream

signal.signal(signal.SIGTERM, lambda signum, frame: sys.exit(143))
```

`CLAUDE.md`, "CI / release" bullet: delete the parenthesis `(incomplete for debian-slim → PRD 00042)`, and state that debian-slim cascades to mopidy, rompr, snapserver and vifm.

CHANGELOG entries go under `[Unreleased]` as the PRD's Phase 2 lists them, each prefixed with the bold image name, with no duplicate `###` heading.

## Data flow

Renovate updates the line in `DIGEST` -> push under `base/**` -> `changes` job selects debian-slim and, through dep-map, its four consumers -> `build-base` builds debian-slim with `DIGEST` read by the Prepare step -> `build-stack` builds the consumers against the base digest pinned in their `FROM` lines. The new base reaches them only through the later Renovate update of those lines.

On pod shutdown: SIGTERM -> tini (mopidy, vifm) -> the program that replaced bash. In kube-exec, Python is PID 1 and its handler exits 143.

## Reuse inventory

- `renovate.json` `customManagers` entry for `koolna-images-configmap.yaml`: same regex-manager shape with `currentDigest`.
- `.github/actions/build-image/action.yaml` Prepare step: already outputs per-directory file contents (`VERSION`, `PLATFORM`); `digest` follows it.
- `.github/dep-map.json` `koolna-base` edge: the existing cascade, reused with no workflow change.
- Preset `customManagers:dockerfileVersions` (already extended): reads the `# renovate:` + `ARG *_VERSION` form.
- Compile gate or SIGTERM handler elsewhere: nothing found, greps tried: `py_compile`, `signal` over `.github` and `apps/kube-exec`.

## Alternatives considered

1. Smallest diff for the base pin: keep the digest in the `ARG VERSION` default and stop CI passing `VERSION` for debian-slim. Rejected: VERSION also names the image tag and the release, so the action would need a per-image special case.
2. Write `tag@digest` into `base/debian-slim/VERSION`. Rejected: VERSION becomes the image tag `v${VERSION}`, and the version scraper overwrites it.
3. Chosen: a separate `DIGEST` file. It costs one file, one regex manager and two action lines, and Renovate keeps the digest current.

## Risks & edge cases

- A new apt mopidy removes the pinned one and breaks the build. Intended.
- The mopidy Renovate comment and the DIGEST regex manager are not proven until a Renovate run.
- The mopidy pin was checked against the apt `Packages` index (amd64, `mopidy 4.0.5-1`, `Architecture: all`, 2026-12-26).
- A scraped VERSION bump no longer changes debian-slim content; only a DIGEST update does. Tag date and digest date can differ.
- A debian-slim change now re-pushes the four consumers on release under their unchanged version tags, the same as the koolna-base edge. The release step edits their existing releases from their latest dated CHANGELOG section.
- An empty `DIGEST` makes `FROM debian:x@` invalid, so a build without the arg fails loudly.
- `python3 -m py_compile` leaves `__pycache__` locally; do not stage it.
- Likely next changes: digest files for other bases (the action already supports any directory); more apt pins in mopidy (same comment form). Nothing here boxes them in.

## Test strategy outline

No Docker in the session: image builds and goss run in CI. Local checks: `hadolint`, `shellcheck`, `yamllint -c .github/yamllint.config.yaml`, `jq`, `python3 -m py_compile`, `bats tests/shell/`, and the PRD's `rg` acceptance lines. The kube-exec SIGTERM handler has no test (the script talks to a cluster at import time).

## Review log

non-blocker: (resolved) Prepare step digest and build args had no test; covered by the bats changes.
non-blocker: (resolved) Renovate comment placement would separate the hadolint pragma from RUN.
non-blocker: SIGTERM during the kubernetes imports is dropped by PID 1; registering the handler after the stdlib imports and before the kubernetes imports closes the window.
non-blocker: the apt pin and the new dep-map edge couple mopidy and debian-slim: a stale MOPIDY_VERSION fails any debian-slim change and skips its release; a build-base failure skips the four consumers. Recovery: merge the MOPIDY_VERSION bump first.
question: the CLAUDE.md sentence must say that consumers rebuild against their pinned base and get the new base through the Renovate update of their FROM digest.
dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 4, question 1
non-blocker: a DIGEST update lands in the shared non-major Renovate group, which has stalled before; an own groupName packageRule for base/debian-slim/DIGEST (and one for mopidy deb) avoids shipping new dated tags on an old base and unblocks a mopidy bump.
non-blocker: tests/shell/README.md row and the build_image_action.bats header comment should name the new coverage.
non-blocker: the CLAUDE.md "Packaging" bullet (line 44) still lists the mopidy, USER and exec gaps this PRD closes.
non-blocker: `bats tests/shell/` has a baseline of 13 failures in validate_version.bats (validate-version.sh is mode 644, held PRD 00042); accept no failure outside that file and do not change the mode.
non-blocker: the Prepare-step bats test needs a step-name parameter for the extractor, VERSION and PLATFORM files in the temp tree, `bash -eo pipefail`, and a subshell for the `cd`.
dispatch 2: codex unavailable, Claude fallback
dispatch 2 (claude-fallback): cardinal-sin 0, blocker 0, non-blocker 6, question 0
