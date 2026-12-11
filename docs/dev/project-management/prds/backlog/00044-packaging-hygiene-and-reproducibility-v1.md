# Packaging hygiene and reproducibility

## Overview

### Problem Statement
The packaging-only images carry the fleet's fix-magnet and reproducibility risk (distinct from the supply-chain-security fixes in PRD 00042). Confirmed in source:

1. **Unpinned resolution drives fix-storms.** The pip extensions are already pinned in `apps/mopidy/requirements.txt`, but it still carries dead `youtube-dl==2021.12.17`, and `apps/mopidy/Dockerfile:52` installs apt `mopidy` unpinned — the root cause of mopidy's ~39 fix-commits: upstream drift lands as master fix-storms because goss only checks port 6680. Its GStreamer patch (`apps/mopidy/patches/fix-gstreamer-structurewrapper.py:26-40`) prints "Patched" and exits 0 even when its `str.replace` no-ops, so a future mopidy bump can ship an unpatched scanner with green CI.
2. **Silent build no-op.** `apps/vifm/Dockerfile:24-25` has a broken `&&` chain — `update-ca-certificates -f \` then bare `chown -R kah /app \` — so chown/chmod become no-op args to `update-ca-certificates` (usage-exits 0, build stays green). Benign only because debian-slim pre-chowns `/app`.
3. **Non-PID1 processes.** `apps/mopidy/entrypoint.sh:2`, `apps/vifm/entrypoint.sh:2`, `apps/kube-exec/entrypoint.sh:2` do not exec the daemon, leaving bash as PID1 so SIGTERM is not forwarded → slow pod termination.
4. **kube-exec hardening + compile gate.** `apps/kube-exec/Dockerfile` runs as root with no `USER` and there is no py_compile/ruff gate on `kube_exec.py` (its 7 fixes were all day-one import/path typos a compile step would have caught).
5. **debian-slim pinning theater + dep-map gap.** `base/debian-slim/Dockerfile:1` has a digest default that CI always overrides with a floating tag from VERSION, so the fleet's root base builds from a floating tag. `.github/dep-map.json` omits debian-slim's consumers (mopidy/rompr/snapserver/vifm), so a debian-slim change triggers no dependent test.

### Target Users
The maintainer — fewer blind fix-storms, reproducible builds, faster pod shutdown.

### Success Metrics
- mopidy pip/apt versions are pinned and Renovate-tracked; drift arrives as a red Renovate PR, not a blind master fix.
- A mopidy source change that breaks the GStreamer patch fails the build loudly.
- vifm's chown/chmod actually run; mopidy/vifm/kube-exec forward SIGTERM; kube-exec is non-root and compile-gated.
- A debian-slim change triggers its dependent images in CI; the root base is digest-pinned.

## Functional Decomposition

### Capability: Reproducible packaging
Pin what installs; fail loudly on drift; forward signals; complete the dependency graph.

#### Feature: Pinned mopidy dependencies and honest patch
- **Description**: mopidy pip/apt versions pinned; the GStreamer patch fails if it can't apply; goss asserts an extension loads.
- **Inputs**: a Renovate-managed pinned `requirements.txt`; apt version pin.
- **Outputs**: a reproducible mopidy image; a patch that exits non-zero on a no-op.
- **Behavior**: In the existing pinned `requirements.txt`, drop `youtube-dl` (prefer `yt-dlp`); pin apt `mopidy=`; make the patch assert both replacements occurred; extend goss beyond the port check.

#### Feature: Correct vifm build
- **Description**: vifm's `&&` chain is repaired so chown/chmod run.
- **Inputs**: the current `apps/vifm/Dockerfile:24-25`.
- **Outputs**: a build where chown/chmod actually execute.
- **Behavior**: Insert the missing `&&`.

#### Feature: PID1 signal forwarding
- **Description**: mopidy/vifm/kube-exec entrypoints `exec` the process so SIGTERM reaches it.
- **Inputs**: the three entrypoint scripts.
- **Outputs**: the daemon as PID1.
- **Behavior**: Prefix the final command with `exec`.

#### Feature: kube-exec hardening and compile gate
- **Description**: kube-exec runs non-root and is compile-checked in CI.
- **Inputs**: `apps/kube-exec/Dockerfile`, `kube_exec.py`, CI.
- **Outputs**: a non-root image; a py_compile/ruff CI step.
- **Behavior**: Add a non-root `USER`; add a compile/lint step to the test workflow for kube-exec.

#### Feature: Complete build graph
- **Description**: debian-slim is digest-pinned and its consumers are in dep-map.
- **Inputs**: `base/debian-slim/Dockerfile`, `.github/dep-map.json`, `renovate.json`, `.github/workflows/test.yaml`, `.github/workflows/release.yaml`.
- **Outputs**: a digest-pinned root base; a complete dep-map.
- **Behavior**: Add `base/debian-slim/DIGEST`, one line `sha256:<64 hex>`: the digest of `debian:stable-slim`. A new regex entry in `customManagers` of `renovate.json` tracks it (datasource `docker`, depName `debian`, current value `stable-slim`, the file's `sha256:` line as `currentDigest`), like the existing entry that tracks `currentDigest` in the koolna images ConfigMap. The CI prep steps read the file and pass it as the build arg `DIGEST`; `base/debian-slim/Dockerfile` builds `FROM debian:${VERSION}@${DIGEST}`. VERSION keeps the scraped tag and never holds a digest (it becomes the image tag `v${VERSION}`). Add debian-slim→{mopidy,rompr,snapserver,vifm} edges to dep-map.

## Structural Decomposition

### Repository Structure

```
apps/
├── mopidy/           # Feature: Pinned mopidy dependencies (Dockerfile, requirements.txt, patches/, goss.yaml, entrypoint.sh)
├── vifm/             # Feature: Correct vifm build + PID1 (Dockerfile, entrypoint.sh)
└── kube-exec/        # Feature: kube-exec hardening (Dockerfile, entrypoint.sh)
base/debian-slim/     # Feature: Complete build graph (Dockerfile, DIGEST NEW)
renovate.json         # Feature: Complete build graph (regex manager for base/debian-slim/DIGEST)
.github/
├── dep-map.json      # Feature: Complete build graph
└── workflows/
    ├── test.yaml     # Feature: kube-exec compile gate; Complete build graph (DIGEST build arg)
    └── release.yaml  # Feature: Complete build graph (DIGEST build arg)
```

### Module: packaging Dockerfiles and entrypoints
- **Maps to capability**: Reproducible packaging
- **Responsibility**: pinning, patch honesty, `&&`, `exec`, non-root.
- **Exports**: the mopidy/vifm/kube-exec images.

### Module: base + CI wiring
- **Maps to capability**: Reproducible packaging
- **Responsibility**: digest-pin debian-slim through a Renovate-tracked `base/debian-slim/DIGEST`; complete dep-map; kube-exec compile gate.
- **Exports**: `base/debian-slim/Dockerfile`, `base/debian-slim/DIGEST`, a `customManagers` entry in `renovate.json`, the `DIGEST` build arg in `.github/workflows/test.yaml` and `.github/workflows/release.yaml`, `.github/dep-map.json`, a `test.yaml` step.
- New symbols: `DIGEST`, `datasourceTemplate`, `depNameTemplate`, `currentValueTemplate`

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
- [ ] Add debian-slim→{mopidy,rompr,snapserver,vifm} to `.github/dep-map.json` (no deps) - Acceptance: `jq` shows a `debian-slim` key listing the four consumers.
- [ ] Digest-pin debian-slim through `base/debian-slim/DIGEST`. (1) Add `base/debian-slim/DIGEST` holding one line, the `sha256:` digest from the current `ARG VERSION` default in `base/debian-slim/Dockerfile`. (2) In `base/debian-slim/Dockerfile`, change the first line to `ARG VERSION=stable-slim`, add `ARG DIGEST` (no default), and build `FROM debian:${VERSION}@${DIGEST}`; a local build passes `--build-arg DIGEST=$(cat base/debian-slim/DIGEST)`. (3) In `renovate.json`, add a `customManagers` entry: `customType` `regex`, `managerFilePatterns` matching `base/debian-slim/DIGEST`, a `matchStrings` regex that captures the `sha256:` line as `currentDigest`, `datasourceTemplate` `docker`, `depNameTemplate` `debian`, `currentValueTemplate` `stable-slim`. (4) In the prep steps of `.github/workflows/test.yaml` (the two that read VERSION) and `.github/workflows/release.yaml` (the two build prep steps), also output `digest` from `DIGEST` in the container directory (empty when the file is absent), and add `DIGEST=${{ steps.prep.outputs.digest }}` beside each `VERSION=${{ steps.prep.outputs.version }}` build arg (4 in each file); images without a DIGEST file get an empty, unused arg (no deps) - Acceptance: `rg -n '^sha256:[a-f0-9]{64}$' base/debian-slim/DIGEST` matches; `rg -n -F 'FROM debian:${VERSION}@${DIGEST}' base/debian-slim/Dockerfile` matches; `rg -n sha256 base/debian-slim/VERSION` returns nothing; `jq -e '.customManagers[] | select(.managerFilePatterns[] | test("debian-slim/DIGEST"))' renovate.json` exits 0; `rg -c -F 'DIGEST=${{ steps.prep.outputs.digest }}' .github/workflows/test.yaml` and the same on `.github/workflows/release.yaml` each print 4; `yamllint .github/workflows` passes; hadolint passes on `base/debian-slim/Dockerfile`; build confirmation deferred to CI.
- [ ] Add a py_compile/ruff step for kube-exec to `test.yaml` (no deps) - Acceptance: yamllint passes; the step runs `python -m py_compile` (or ruff) on `kube_exec.py`.

### Phase 1: Core
**Goal**: Pin, repair, and harden the images.

**Tasks**:
- [ ] mopidy: in the existing pinned `apps/mopidy/requirements.txt`, drop `youtube-dl==2021.12.17` (add yt-dlp), pin apt `mopidy=`, and make the GStreamer patch exit non-zero if a replacement did not apply (depends on: none) - Acceptance: versions pinned + Renovate-tracked (grep); the patch script takes the file path as an argument; run on a fixture without the two target strings it exits non-zero, with them zero.
- [ ] vifm: insert the missing `&&` at `Dockerfile:24-25` (depends on: none) - Acceptance: the RUN chain is a single `&&`-joined command; hadolint passes; build confirmation deferred to CI.
- [ ] Add `exec` to the mopidy, vifm, and kube-exec entrypoints; add a non-root `USER` to kube-exec (depends on: none) - Acceptance: each entrypoint's final line starts with `exec`; kube-exec Dockerfile has a non-root `USER`.

### Phase 2: Integration
**Goal**: Prove reproducibility with smoke tests.

**Tasks**:
- [ ] Extend mopidy goss to assert an extension loads (not just port 6680) (depends on: Phase 1) - Acceptance: hadolint passes; `goss.yaml` contains the new check (rg); build and goss confirmation deferred to CI.
- [ ] CHANGELOG entries per touched image (depends on: Phase 1) - Acceptance: mopidy/vifm/kube-exec/debian-slim `[Unreleased]` updated.

**Exit Criteria**: pinned mopidy with an honest patch, correct vifm build, PID1 forwarding, non-root+compile-gated kube-exec, digest-pinned debian-slim, complete dep-map.

## Test Strategy

### Critical Scenarios
- **Happy path**: each image builds green with pinned inputs; goss passes; SIGTERM shuts the daemon promptly.
- **Edge case**: a mopidy source drift that breaks the patch → build fails loudly (was: green with an unpatched scanner).
- **Error case**: a typo in `kube_exec.py` → the compile gate fails the PR (was: shipped, fixed post-hoc).

## Risks

- **Pinning increases mopidy Renovate PR volume** — intended: drift becomes visible/reviewable instead of a blind fix-storm.
- **Scope spans several images** but each task is a small independent per-file edit; if the session runs long, Phase 1 images can be tackled sequentially without cross-dependencies.
- **debian-slim digest pin interacts with Renovate**: the digest lives in `base/debian-slim/DIGEST`, which the new regex manager tracks, so it still auto-bumps; the regex manager's digest-only update is not tested here and shows itself on the first Renovate run. VERSION (the scraped dated tag) and DIGEST (the current `stable-slim`) can name different dates; when a reference has both, Docker pulls by digest, so the tag only names the release.
