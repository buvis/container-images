---
catchup: force
---

# Packaging hygiene and reproducibility

## Overview

### Problem Statement
The packaging-only images carry the fleet's fix-magnet and reproducibility risk (distinct from the supply-chain-security fixes in PRD 00042). Confirmed in source:

1. **Unpinned resolution drives fix-storms.** The pip extensions are pinned in `apps/mopidy/requirements.txt`, but `apps/mopidy/Dockerfile:52` installs apt `mopidy` unpinned: the root cause of mopidy's ~39 fix-commits, because upstream drift lands on `master` and goss only checks port 6680. The requirements file also carries dead `youtube-dl==2021.12.17`: Mopidy-YouTube 4.0.4 requires `yt-dlp` and its default config is `youtube_dl_package = yt_dlp` (read from the 4.0.4 wheel, 2026-12-25), so pip installs `yt-dlp` unpinned as a transitive package and nothing imports `youtube-dl`.
2. **A dead patch that reports success.** `apps/mopidy/patches/fix-gstreamer-structurewrapper.py` replaces two strings in mopidy's `scan.py`, prints "Patched" and exits 0 even when both `str.replace` calls change nothing. The image runs Mopidy 4, and Mopidy 4.0.5 already has the fix (`_get_structure_name` is in its `scan.py`) and holds neither target string (checked against the upstream source at tag `v4.0.5`, 2026-12-25). The Dockerfile comment at line 67 says "remove when ... Mopidy >= 4.0". So the patch changes nothing today.
3. **Silent build no-op.** `apps/vifm/Dockerfile:25-26` has a broken `&&` chain: `update-ca-certificates -f \` then a bare `chown -R kah /app \`. The `chown` words become arguments of `update-ca-certificates`, which prints its usage and exits 0, so neither the certificate refresh nor the `chown` runs (the `chmod` on the next line does run). Benign only because debian-slim already gives `/app` to `kah`.
4. **The daemon never gets SIGTERM.** `apps/mopidy/entrypoint.sh:2`, `apps/vifm/entrypoint.sh:2` and `apps/kube-exec/entrypoint.sh:2` start the program without exec. In mopidy and vifm, tini (the base image entrypoint) is PID 1 and sends SIGTERM to bash, not to the program, so the program ends without a clean shutdown. In kube-exec there is no tini: bash is PID 1 and ignores SIGTERM, so the pod waits for the kill timeout.
5. **kube-exec hardening + compile gate.** `apps/kube-exec/Dockerfile` runs as root with no `USER`, and no CI step compiles `apps/kube-exec/scripts/kube_exec.py` (its 7 fixes were all day-one import/path typos a compile step would have caught).
6. **debian-slim pinning theater + dep-map gap.** `base/debian-slim/Dockerfile:1` has a digest default that CI always overrides with the dated tag from VERSION, so the fleet's root base builds from a tag with no digest. `.github/dep-map.json` omits debian-slim's consumers (mopidy, rompr, snapserver, vifm), so a debian-slim change starts no build of them.

### Target Users
The maintainer: fewer blind fix-storms, reproducible builds, clean pod shutdown.

### Success Metrics
- mopidy pip and apt versions are pinned and Renovate-tracked; `rg -c 'mopidy=\$\{MOPIDY_VERSION\}' apps/mopidy/Dockerfile` prints 1.
- The dead GStreamer patch is gone: `git ls-files apps/mopidy/patches` prints nothing.
- vifm's certificate refresh and `chown` run; the last line of the three entrypoints starts with `exec`; kube-exec runs as uid 65534 and CI compiles its script.
- A debian-slim change starts a build of its four consumers; the root base builds from a digest in a tracked file.

## Functional Decomposition

### Capability: Reproducible packaging
Pin what installs; delete what does nothing; forward signals; complete the dependency graph.

#### Feature: Pinned mopidy dependencies and dead patch removal
- **Description**: apt `mopidy` and pip `yt-dlp` are pinned; the dead GStreamer patch is deleted; goss asserts that an extension answers.
- **Inputs**: `apps/mopidy/requirements.txt`; the mopidy apt repository (`https://apt.mopidy.com`, suite `trixie`, component `main`).
- **Outputs**: a reproducible mopidy image with no patch step.
- **Behavior**: `apps/mopidy/Dockerfile` installs `mopidy=${MOPIDY_VERSION}` with `ARG MOPIDY_VERSION=4.0.5-1` (the version in the apt repository on 2026-12-25) under a Renovate comment. `yt-dlp==2026.12.12` replaces `youtube-dl==2021.12.17`; `apps/mopidy/config/mopidy.conf` does not change. The patch file, its `COPY` and `RUN` lines and the comments that name a patched `scan.py` are removed. goss checks that the Iris web client answers HTTP 200.

#### Feature: Correct vifm build
- **Description**: vifm's `&&` chain is repaired so the certificate refresh and the `chown` run.
- **Inputs**: the current `apps/vifm/Dockerfile:25-26`.
- **Outputs**: a build where each command of the chain runs.
- **Behavior**: Insert the missing `&&` before `chown -R kah /app`.

#### Feature: PID1 signal forwarding
- **Description**: the mopidy, vifm and kube-exec entrypoints `exec` the program so SIGTERM reaches it; kube-exec handles SIGTERM.
- **Inputs**: the three entrypoint scripts; `apps/kube-exec/scripts/kube_exec.py`.
- **Outputs**: the program replaces bash; kube-exec stops on SIGTERM.
- **Behavior**: Prefix the last command of each entrypoint with `exec`. In kube-exec, Python then is PID 1, and PID 1 ignores a signal that has no handler, so `kube_exec.py` installs a SIGTERM handler that exits with status 143.

#### Feature: kube-exec hardening and compile gate
- **Description**: kube-exec runs non-root and is compile-checked in CI.
- **Inputs**: `apps/kube-exec/Dockerfile`, `apps/kube-exec/scripts/kube_exec.py`, `.github/workflows/test.yaml`.
- **Outputs**: a non-root image; a `py_compile` CI step.
- **Behavior**: `USER 65534:65534` after the `pip install` step. A step in the `shell-tests` job (it runs on each pull request, and the runner has `python3`) runs `python3 -m py_compile apps/kube-exec/scripts/kube_exec.py`. No new job, so the `needs` list of `test-success` does not change.

#### Feature: Complete build graph
- **Description**: debian-slim is digest-pinned and its consumers are in dep-map.
- **Inputs**: `base/debian-slim/Dockerfile`, `.github/dep-map.json`, `renovate.json`, `.github/actions/build-image/action.yaml` (made by PRD 00040).
- **Outputs**: a digest-pinned root base; a complete dep-map.
- **Behavior**: Add `base/debian-slim/DIGEST`, one line `sha256:<64 hex>`: the digest of `debian:stable-slim`. A new regex entry in `customManagers` of `renovate.json` tracks it (datasource `docker`, depName `debian`, current value `stable-slim`, the file's `sha256:` line as `currentDigest`), like the existing entry that tracks `currentDigest` in the koolna images ConfigMap. The build action reads the file and passes it as the build arg `DIGEST`; `base/debian-slim/Dockerfile` builds `FROM debian:${VERSION}@${DIGEST}`. VERSION keeps the scraped tag and never holds a digest (it becomes the image tag `v${VERSION}`). Add the edge debian-slim to mopidy, rompr, snapserver, vifm in dep-map. What the edge does: a debian-slim change builds the four consumers in the same run, in the `build-stack` job (the workflows put each dep-map child in the stack matrix). What it does not do: the consumers pin debian-slim by digest in their `FROM` line, so that build uses the pinned base, not the changed one; the new base reaches them through the Renovate digest update of their `FROM` line. This is the same as the existing koolna-base edge.

## Structural Decomposition

### Repository Structure

```
apps/
├── mopidy/           # Feature: Pinned mopidy dependencies and dead patch removal; PID1 (Dockerfile, requirements.txt, patches/, goss.yaml, entrypoint.sh, CHANGELOG.md)
├── vifm/             # Feature: Correct vifm build + PID1 (Dockerfile, entrypoint.sh, CHANGELOG.md)
└── kube-exec/        # Feature: kube-exec hardening + PID1 (Dockerfile, entrypoint.sh, scripts/kube_exec.py, CHANGELOG.md)
base/debian-slim/     # Feature: Complete build graph (Dockerfile, DIGEST NEW, README.md, CHANGELOG.md)
renovate.json         # Feature: Complete build graph (regex manager for base/debian-slim/DIGEST)
.github/
├── dep-map.json      # Feature: Complete build graph
├── actions/
│   └── build-image/  # Feature: Complete build graph (DIGEST build arg in action.yaml, from PRD 00040)
└── workflows/
    ├── test.yaml     # Feature: kube-exec compile gate (step in shell-tests); DIGEST fallback
    └── release.yaml  # DIGEST fallback only (when PRD 00040 did not run)
```

### Module: packaging Dockerfiles and entrypoints
- **Maps to capability**: Reproducible packaging
- **Responsibility**: pinning, patch removal, `&&`, `exec`, SIGTERM handler, non-root.
- **Exports**: the mopidy, vifm and kube-exec images.
- New symbols: `MOPIDY_VERSION`

### Module: base + CI wiring
- **Maps to capability**: Reproducible packaging
- **Responsibility**: digest-pin debian-slim through a Renovate-tracked `base/debian-slim/DIGEST`; complete dep-map; kube-exec compile gate.
- **Exports**: `base/debian-slim/Dockerfile`, `base/debian-slim/DIGEST`, a `customManagers` entry in `renovate.json`, the `DIGEST` build arg in `.github/actions/build-image/action.yaml`, `.github/dep-map.json`, a `test.yaml` step.
- New symbols: `DIGEST`, `datasourceTemplate`, `depNameTemplate`, `currentValueTemplate`, `py_compile`

## Dependency Graph

### Foundation Layer (Phase 0)
No dependencies - built first.

- **base + CI wiring** (dep-map, debian-slim digest, kube-exec compile gate): JSON/Dockerfile/workflow edits.

### Core Layer (Phase 1)
- **packaging Dockerfiles and entrypoints**: independent per-image edits; no cross-image dependency.

### Integration Layer (Phase 2)
- **goss + CHANGELOGs**: Depends on [packaging Dockerfiles and entrypoints].

## Implementation Phases

### Phase 0: Foundation
**Goal**: Fix the build graph and add the compile gate.

**Tasks**:
- [ ] Add the key `"debian-slim": ["mopidy", "rompr", "snapserver", "vifm"]` to `.github/dep-map.json` (no deps) - Acceptance: `jq -e '."debian-slim" == ["mopidy","rompr","snapserver","vifm"]' .github/dep-map.json` exits 0; `jq -e '."koolna-base" | length == 4' .github/dep-map.json` exits 0.
- [ ] Digest-pin debian-slim through `base/debian-slim/DIGEST`. (1) Add `base/debian-slim/DIGEST` holding one line, the `sha256:` digest from the current `ARG VERSION` default in `base/debian-slim/Dockerfile`. (2) In `base/debian-slim/Dockerfile`, change the first line to `ARG VERSION=stable-slim`, add `ARG DIGEST` (no default), and build `FROM debian:${VERSION}@${DIGEST}`; add one line to `base/debian-slim/README.md`: a local build passes `--build-arg DIGEST=$(cat base/debian-slim/DIGEST)`. (3) In `renovate.json`, add a `customManagers` entry: `customType` `regex`, `managerFilePatterns` `["/^base/debian-slim/DIGEST$/"]`, `matchStrings` `["^(?<currentDigest>sha256:[a-f0-9]{64})\\s*$"]`, `datasourceTemplate` `docker`, `depNameTemplate` `debian`, `currentValueTemplate` `stable-slim`. (4) In `.github/actions/build-image/action.yaml`, the Prepare step also outputs `digest`: the content of `DIGEST` in the container directory, empty when the file is absent; both build steps pass `DIGEST=${{ steps.prep.outputs.digest }}` on a second `build-args` line. An image without a DIGEST file gets an empty, unused arg. Premise: PRD 00040 made the action file; re-check with `test -f .github/actions/build-image/action.yaml`. When it is absent, make the same change in the four Prepare steps and beside each of the eight `VERSION=${{ steps.prep.outputs.version }}` build args of `.github/workflows/test.yaml` and `.github/workflows/release.yaml`, and report it (no deps) - Acceptance: `rg -n '^sha256:[a-f0-9]{64}$' base/debian-slim/DIGEST` matches; `rg -n -F 'FROM debian:${VERSION}@${DIGEST}' base/debian-slim/Dockerfile` matches; `rg -n sha256 base/debian-slim/VERSION` returns nothing; `jq -e '.customManagers[] | select(.managerFilePatterns[] | test("debian-slim/DIGEST"))' renovate.json` exits 0; `rg -c -F 'DIGEST=${{ steps.prep.outputs.digest }}' .github/actions/build-image/action.yaml` prints 2 (fallback: the same command prints 4 for each of the two workflow files); `yamllint -c .github/yamllint.config.yaml .github` passes; `hadolint base/debian-slim/Dockerfile` reports no error; build confirmation deferred to CI.
- [ ] Add the step "Compile kube-exec" to the `shell-tests` job of `.github/workflows/test.yaml`: `run: python3 -m py_compile apps/kube-exec/scripts/kube_exec.py` (no deps) - Acceptance: `rg -n 'py_compile apps/kube-exec/scripts/kube_exec.py' .github/workflows/test.yaml` matches; `yamllint -c .github/yamllint.config.yaml .github/workflows` passes; `bats tests/shell/ci_gate.bats` passes; `python3 -m py_compile apps/kube-exec/scripts/kube_exec.py` exits 0.

### Phase 1: Core
**Goal**: Pin, repair, and harden the images.

**Tasks**:
- [ ] mopidy pins. In `apps/mopidy/requirements.txt`, replace the line `youtube-dl==2021.12.17` with `yt-dlp==2026.12.12`. In `apps/mopidy/Dockerfile`, add above the "Install Mopidy" step the two lines `# renovate: datasource=deb depName=mopidy versioning=deb registryUrl=https://apt.mopidy.com?suite=trixie&components=main&binaryArch=amd64` and `ARG MOPIDY_VERSION=4.0.5-1`, and install `mopidy=${MOPIDY_VERSION}` in place of `mopidy`. The preset `customManagers:dockerfileVersions`, which `renovate.json` already extends, reads this comment form (unverified library claim: no Renovate run in this PRD) (depends on: none) - Acceptance: `rg -n 'youtube-dl' apps/mopidy` returns nothing; `rg -n '^yt-dlp==2026\.12\.12$' apps/mopidy/requirements.txt` matches; `rg -c 'mopidy=\$\{MOPIDY_VERSION\}' apps/mopidy/Dockerfile` prints 1; `rg -n -A1 'renovate: datasource=deb depName=mopidy' apps/mopidy/Dockerfile` shows the `ARG MOPIDY_VERSION=4.0.5-1` line directly below the comment; `hadolint apps/mopidy/Dockerfile` reports no error; build confirmation deferred to CI.
- [ ] Delete the dead GStreamer patch: `git rm apps/mopidy/patches/fix-gstreamer-structurewrapper.py`; remove from `apps/mopidy/Dockerfile` the comment, the `COPY` and the `RUN` line of the patch (lines 67-69 today); reword the comment in the Dockerfile and the comment at the top of `apps/mopidy/requirements.txt` that name "the patched scan.py" so that they give the other reasons only. Premise: the pinned apt mopidy is version 4 (it has the fix); re-check with `rg -n 'MOPIDY_VERSION=4\.' apps/mopidy/Dockerfile`; skip and report when false (depends on: mopidy pins) - Acceptance: `git ls-files apps/mopidy/patches` prints nothing; `rg -n -i 'patch' apps/mopidy/Dockerfile apps/mopidy/requirements.txt` returns nothing; `hadolint apps/mopidy/Dockerfile` reports no error.
- [ ] vifm: insert the missing `&&` before `chown -R kah /app` at `apps/vifm/Dockerfile:25-26` (depends on: none) - Acceptance: `rg -n '^  chown' apps/vifm/Dockerfile` returns nothing and `rg -n '&& chown -R kah /app' apps/vifm/Dockerfile` matches; `hadolint apps/vifm/Dockerfile` reports no error; build confirmation deferred to CI.
- [ ] Add `exec` to the last command of `apps/mopidy/entrypoint.sh`, `apps/vifm/entrypoint.sh` and `apps/kube-exec/entrypoint.sh`. In `apps/kube-exec/Dockerfile`, add `USER 65534:65534` after the `RUN pip install` line. In `apps/kube-exec/scripts/kube_exec.py`, add `import signal` and `import sys`, and directly after the imports `signal.signal(signal.SIGTERM, lambda signum, frame: sys.exit(143))` (depends on: none) - Acceptance: the last line of each of the three entrypoints starts with `exec ` (`rg -c '^exec ' <file>` prints 1 for each); `rg -n '^USER 65534:65534$' apps/kube-exec/Dockerfile` matches on a line after the `pip install` line; `rg -n 'signal.signal\(signal.SIGTERM' apps/kube-exec/scripts/kube_exec.py` matches; `python3 -m py_compile apps/kube-exec/scripts/kube_exec.py` exits 0; `shellcheck apps/mopidy/entrypoint.sh apps/vifm/entrypoint.sh apps/kube-exec/entrypoint.sh` passes; `hadolint apps/kube-exec/Dockerfile` reports no new error.

### Phase 2: Integration
**Goal**: Prove an extension loads and record the changes.

**Tasks**:
- [ ] Extend `apps/mopidy/goss.yaml`: keep the port check and add an `http` check that `http://localhost:6680/iris/` answers status 200 (Mopidy-Iris is the extension whose version is the image VERSION) (depends on: Phase 1) - Acceptance: `rg -n 'localhost:6680/iris/' apps/mopidy/goss.yaml` matches; `yamllint -c .github/yamllint.config.yaml apps/mopidy/goss.yaml` passes; the goss run is deferred to CI.
- [ ] CHANGELOG entries under `[Unreleased]`, each prefixed with the image name; read each file first, add to an existing block of the same name and make no second one. `apps/mopidy/CHANGELOG.md`: Changed (apt mopidy is pinned; `yt-dlp` is pinned and replaces the unused `youtube-dl`), Removed (the GStreamer patch that Mopidy 4 no longer needs), Fixed (mopidy gets SIGTERM and shuts down cleanly). `apps/vifm/CHANGELOG.md`: Fixed (the certificate refresh and the `chown` of `/app` now run in the build; vifm gets SIGTERM). `apps/kube-exec/CHANGELOG.md`: Changed (runs as uid 65534, not root), Fixed (stops on SIGTERM). `base/debian-slim/CHANGELOG.md`: Changed (builds from the Debian digest in the tracked `DIGEST` file) (depends on: Phase 1) - Acceptance: each bullet above is in its file; for each of the four files, no `### ` heading is twice inside `[Unreleased]`; `bats tests/shell/` passes.

**Exit Criteria**: pinned mopidy with no dead patch, correct vifm build, SIGTERM reaches the three programs, non-root and compile-gated kube-exec, digest-pinned debian-slim, complete dep-map.

## Test Strategy

### Critical Scenarios
- **Happy path**: each image builds green with pinned inputs and its goss run passes (in CI: the session has no Docker). The local checks are `hadolint`, `shellcheck`, `yamllint`, `jq`, `py_compile` and `bats tests/shell/`.
- **Edge case**: upstream publishes a new apt mopidy. The apt repository keeps one version, so the pinned version is gone and the mopidy build fails at `apt-get install`; the Renovate update of `MOPIDY_VERSION` repairs it (was: the new version landed unseen).
- **Error case**: a typo in `kube_exec.py` fails the "Compile kube-exec" step of the pull request (was: shipped, fixed post-hoc).
- **Not tested**: the SIGTERM handler of `kube_exec.py` has no test. The script talks to a cluster at import time, and no test harness for it exists.

## Risks

- **A pinned apt mopidy breaks the build when upstream moves**: intended. Drift becomes a red build and a Renovate pull request in place of a blind fix-storm. If Renovate cannot read the mopidy apt repository, the pin still holds and the update is a hand edit of one line.
- **Scope spans several images**, but each task is a small independent per-file edit with no cross-image dependency.
- **debian-slim digest pin interacts with Renovate**: the digest lives in `base/debian-slim/DIGEST`, which the new regex manager tracks, so it still auto-bumps; the regex manager's digest-only update is not tested here and shows itself on the first Renovate run. VERSION (the scraped dated tag) and DIGEST (the current `stable-slim`) can name different dates; when a reference has both, Docker pulls by digest, so the tag only names the release.
- **The four debian-slim consumers move to the `build-stack` job**: they then build after `build-base` and get the mise token as an unused build secret. No image content changes.
- **kube-exec as uid 65534**: the script only reads its files and the service account token, which is world-readable by default. A pod that sets a stricter `fsGroup` or file mode for the token must allow uid 65534.
