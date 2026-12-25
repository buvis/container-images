---
catchup: force
---

# Extract the duplicated CI build jobs into one composite action

## Problem

The image build+goss pipeline exists as **four near-identical copies**: the steps of `build-base` and `build-stack` in both `.github/workflows/test.yaml` and `.github/workflows/release.yaml`. The goss v0.3.16 curl-install is repeated 4× and fetched with **no integrity check**. This duplication is the churn engine behind `release.yaml`'s 114 changes: every pipeline fix (changelog-push race, tag-exists guard, jq/quoting) had to land in multiple blocks, and each Renovate action bump rewrites the same pinned `uses:` line four times.

## Solution

Decided 2026-12-25: one composite action, `.github/actions/build-image/action.yaml`, not a reusable workflow. A composite action runs as steps inside the caller's job, so the jobs, their ids and names (`build-base` "Build base", `build-stack` "Build stack"), the matrix, the `if` and `needs` conditions and the "Test" gate stay in the two workflows unchanged. (A reusable workflow would add a nested job to each check name and move the matrix.) The action holds the steps after the checkout: prepare, QEMU, registry logins, buildx, layer cache, goss install with `sha256sum -c`, test build, goss run, final build. `test.yaml` calls it with `push: 'false'`, `release.yaml` with `push: 'true'`. This is a behavior-preserving refactor whose payoff is that the next pipeline fix lands once.

A composite action cannot read the `secrets` context, so each caller passes the secrets it uses today as inputs.

## Requirements

### Must have
- One composite action holds the build steps; each of the four jobs keeps its checkout step and then has exactly one `uses: ./.github/actions/build-image` step.
- The goss and dgoss downloads are checked with `sha256sum -c` against the two hashes that this PRD gives, before the binaries are installed. No other install in the workflows is hash-checked today, so there is no pattern to copy.
- No behavior change: a test build has no QEMU, no registry login, no layer cache, no `platforms` and `push: false`; a release build keeps QEMU, both logins, the layer cache, `platforms` from the image's `PLATFORM` file, the four tags and `push: true`. A stack build passes the mise token as the build secret `github_token`; a base build passes no build secret.
- Job ids, job names, matrices, `if` and `needs` lines of the callers and the whole `test-success` job are unchanged; `tests/shell/ci_gate.bats` passes.
- Third-party actions remain SHA-pinned, each exactly once, in the action file.

### Nice to have
- None.

## Implementation

### Module: build-image composite action
- **Location**: `.github/actions/build-image/action.yaml`
- **Responsibility**: build one image (+goss) with push-or-not, integrity-checked goss. Inputs: `container` (required); `push` (required, the string `'true'` or `'false'`); `mise-github-token` (default `''`; when not empty, both build steps get `secrets: github_token=<value>`); `docker-user`, `docker-pass`, `ghcr-token` and `cache-registry` (default `''`; used only when `push` is `'true'`: the Docker Hub login, the GHCR login with `github.actor`, and the cache key `<cache-registry>/<owner>/<container>`); `goss-sleep` (default `'30'`, set as `GOSS_SLEEP` on the goss step). Steps, in this order, with the pinned SHAs that the workflows use today: Prepare (category, version, platform and goss detection, as in the release jobs); Set up QEMU (`push` only); Login to Docker Hub (`push` only); Login to GHCR (`push` only); Set up Docker Buildx; Cache Docker layers (`push` only); Set up goss/dgoss (when the image has a `goss.yaml`); build and load the `:test` image (goss only); Run GOSS tests (goss only); final build (`push: false` with no tags for a test build; `push: true` with `platforms` and the four tags for a release build). Each `run` step sets `shell: bash`. Each step reads `inputs.container` where the jobs read `matrix.container` today.
- **Exports**: the action interface above.
- New symbols: `mise-github-token`, `docker-user`, `docker-pass`, `ghcr-token`, `cache-registry`, `goss-sleep`

### Module: test.yaml / release.yaml callers
- **Location**: `.github/workflows/test.yaml`, `.github/workflows/release.yaml`
- **Responsibility**: call the action in the dynamic matrix instead of inlining the build steps. `test.yaml` passes `container: ${{ matrix.container }}` and `push: 'false'`; its `build-stack` also passes `mise-github-token: ${{ secrets.MISE_GITHUB_TOKEN }}`. `release.yaml` passes `container`, `push: 'true'`, `docker-user: ${{ secrets.DOCKER_USER }}`, `docker-pass: ${{ secrets.DOCKER_PASS }}`, `ghcr-token: ${{ secrets.GITHUB_TOKEN }}` and `cache-registry: ${{ secrets.DOCKER_REGISTRY }}`; its `build-stack` also passes `mise-github-token`. The workflow-level `env: GOSS_SLEEP: 30` is removed from both files (the action input holds the value).
- **Exports**: unchanged job ids and names (the "Test" gate contract).

### Dependencies
- build-image composite action: No dependencies (foundation).
- callers: Depend on [build-image composite action].

## Tasks

### Phase 0: Foundation
- [ ] Create `.github/actions/build-image/action.yaml` (`runs.using: composite`) with the inputs and steps of the module block. The goss step downloads `https://github.com/goss-org/goss/releases/download/v0.3.16/goss-linux-amd64` to `/tmp/goss` and `https://github.com/goss-org/goss/releases/download/v0.3.16/dgoss` to `/tmp/dgoss`, checks both with one `sha256sum -c -` that reads the lines `827e354b48f93bce933f5efcd1f00dc82569c42a179cf2d384b040d8a80bfbfb  /tmp/goss` and `384d5f6eb5a8f11df0da838cb059f0fdfb272469f275c5ce17d00ac2ae34ef05  /tmp/dgoss` (the hashes of the v0.3.16 release files, fetched 2026-12-25; use these exact values), and only then installs them to `/usr/local/bin` with mode 0755. The version `v0.3.16` appears in one variable of that step - Acceptance: `yamllint -c .github/yamllint.config.yaml .github/actions` passes; `rg -c 'sha256sum -c' .github/actions/build-image/action.yaml` prints 1; `rg -n '827e354b48f93bce933f5efcd1f00dc82569c42a179cf2d384b040d8a80bfbfb|384d5f6eb5a8f11df0da838cb059f0fdfb272469f275c5ce17d00ac2ae34ef05' .github/actions/build-image/action.yaml` shows both hashes; `rg -c 'v0\.3\.16' .github/actions/build-image/action.yaml` prints 1; `rg -n 'secrets\.' .github/actions/build-image/action.yaml` returns nothing; each `uses:` line in the file ends with a 40-character SHA and a version comment.

### Phase 1: Core
- [ ] In `.github/workflows/test.yaml`, replace the steps after the checkout in `build-base` and `build-stack` with one `uses: ./.github/actions/build-image` step with the inputs of the callers module block; remove the workflow-level `GOSS_SLEEP`. Change no job id, name, `if`, `needs` or `strategy` line and nothing in `test-success` (depends on: Phase 0) - Acceptance: `rg -c 'uses: ./.github/actions/build-image' .github/workflows/test.yaml` prints 2; `rg -n 'docker/build-push-action|goss-org/goss|GOSS_SLEEP' .github/workflows/test.yaml` returns nothing; `bats tests/shell/ci_gate.bats` passes; `git diff` of the file shows no changed line in the `changes`, `hadolint`, `shell-tests`, `koolna-operator-go` and `test-success` jobs.
- [ ] In `.github/workflows/release.yaml`, replace the steps after the checkout in `build-base` and `build-stack` with one call with the release inputs; remove the workflow-level `GOSS_SLEEP`. Leave the `changes` and `release` jobs untouched (depends on: Phase 0) - Acceptance: `rg -c 'uses: ./.github/actions/build-image' .github/workflows/release.yaml` prints 2; `rg -n 'docker/build-push-action|docker/login-action|docker/setup-qemu-action|goss-org/goss|GOSS_SLEEP' .github/workflows/release.yaml` returns nothing; `rg -c 'secrets.DOCKER_PASS' .github/workflows/release.yaml` prints 2; `git diff` of the file shows no changed line in the `changes` and `release` jobs.

### Phase 2: Integration
- [ ] Confirm parity between the action and the old inline steps (depends on: Phase 1) - Acceptance: `yamllint -c .github/yamllint.config.yaml .github/workflows .github/actions` passes; in `.github/actions/build-image/action.yaml`, `rg -c 'docker/build-push-action@'` prints 2 and each of `docker/setup-qemu-action@`, `docker/setup-buildx-action@`, `actions/cache@` prints 1 and `docker/login-action@` prints 2; `rg -n "inputs.push == 'true'" .github/actions/build-image/action.yaml` shows the QEMU, the two login and the cache steps; the four release tags (`buvis/<container>:latest`, `buvis/<container>:v<version>` and the two `ghcr.io` ones) are in the file; `bats tests/shell/` passes. The behavior check is deferred to CI: a pull request that changes only files under `.github/` starts the Test workflow, but its `changes` job selects no container, so no job runs the action. The first real run is a pull request that also changes a file under `apps/` or `base/`; the release path first runs on the merge to `master`.

## Success Criteria

- The build steps are defined once: `rg -c 'docker/build-push-action@' .github/workflows` prints nothing, and `.github/actions/build-image/action.yaml` holds the two build steps.
- The goss and dgoss downloads fail the job when a hash differs.
- `bats tests/shell/ci_gate.bats` passes with unchanged job ids and an unchanged `test-success` job.
