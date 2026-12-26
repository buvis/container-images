# Design: build-image composite action (PRD 00040)

## Architecture fit

CI layer only (`.github/`), plus one bats test under `tests/shell/`. No image, operator or webui code changes. The four build jobs in `test.yaml` and `release.yaml` keep their ids, names, matrices, `if`/`needs` and checkout step; everything after the checkout moves into one composite action that runs as steps inside the caller's job. The `test-success` gate and the `changes`, `hadolint`, `shell-tests`, `koolna-operator-go` and `release` jobs are not touched.

## Module placement

- New: `.github/actions/build-image/action.yaml`
- New: `tests/shell/build_image_action.bats`
- Edit: `.github/workflows/test.yaml` (`build-base`, `build-stack`, remove workflow `env: GOSS_SLEEP`; drop the whole `env:` block)
- Edit: `.github/workflows/release.yaml` (same; keep `permissions:`)
- Edit: `tests/shell/README.md` (one table row for the new test file)
- No CHANGELOG entry: CI only, no image changes.

## Interfaces & contracts

`runs.using: composite`. Inputs:

| input | required | default |
|---|---|---|
| `container` | true | - |
| `push` | true | - (string `'true'` or `'false'`) |
| `mise-github-token` | false | `''` |
| `docker-user` | false | `''` |
| `docker-pass` | false | `''` |
| `ghcr-token` | false | `''` |
| `cache-registry` | false | `''` |
| `goss-sleep` | false | `'30'` |

Steps in this order. Every `run` step has `shell: bash`. No `secrets.` reference anywhere in the file, comments included.

1. `Prepare` (`id: prep`): the release job's script with `${{ matrix.container }}` replaced by `${{ inputs.container }}`; outputs `category`, `version`, `platform`, `goss`. Test builds now read `PLATFORM` too; all 20 images have the file.
2. `Set up QEMU` - `if: inputs.push == 'true'`, `docker/setup-qemu-action@99012661954931238ded8c8b007157a8430204e1 # v4`, `platforms: amd64,arm64,arm`
3. `Login to Docker Hub` - `if: inputs.push == 'true'`, `docker/login-action@8aa5831fb8d48d8f76594c7ddde61ae58019f550 # v4`, `username: ${{ inputs.docker-user }}`, `password: ${{ inputs.docker-pass }}`
4. `Login to GHCR` - `if: inputs.push == 'true'`, same action, `registry: ghcr.io`, `username: ${{ github.actor }}`, `password: ${{ inputs.ghcr-token }}`
5. `Set up Docker Buildx` - `docker/setup-buildx-action@f87e5991a6d7451dcb8d9637bfbc97413f497069 # v4`, `version: latest`, `driver-opts: image=moby/buildkit:latest` (the unused `id: buildx` is dropped)
6. `Cache Docker layers` - `if: inputs.push == 'true'`, `actions/cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6`, `path: /tmp/.buildx-cache`, `key` and `restore-keys`: `${{ inputs.cache-registry }}/${{ github.repository_owner }}/${{ inputs.container }}`
7. `Set up goss/dgoss` - `if: steps.prep.outputs.goss == 'true'`, script:

```bash
GOSS_VERSION=v0.3.16
base="https://github.com/goss-org/goss/releases/download/${GOSS_VERSION}"
curl -fsSL "${base}/goss-linux-amd64" -o /tmp/goss
curl -fsSL "${base}/dgoss" -o /tmp/dgoss
sha256sum -c - <<'EOF'
827e354b48f93bce933f5efcd1f00dc82569c42a179cf2d384b040d8a80bfbfb  /tmp/goss
384d5f6eb5a8f11df0da838cb059f0fdfb272469f275c5ce17d00ac2ae34ef05  /tmp/dgoss
EOF
install -m 0755 /tmp/goss /tmp/dgoss /usr/local/bin/
```

`v0.3.16` occurs once in the whole file (no comment repeats it). `shell: bash` runs with `-eo pipefail`, so a failed check stops before `install`.

8. `Build test image` - `if: steps.prep.outputs.goss == 'true'`, `docker/build-push-action@c3c9e263c25d99ce0380d002d59b67737d91b0dc # v7`:
   - `build-args: VERSION=${{ steps.prep.outputs.version }}`
   - `secrets: ${{ inputs.mise-github-token != '' && format('github_token={0}', inputs.mise-github-token) || '' }}`
   - `context` / `file`: `./${{ steps.prep.outputs.category }}/${{ inputs.container }}` (+ `/Dockerfile`)
   - `load: true`, `tags: ghcr.io/${{ github.repository_owner }}/${{ inputs.container }}:test`
   - `cache-from: ${{ inputs.push == 'true' && 'type=local,src=/tmp/.buildx-cache' || '' }}`
   - `cache-to: ${{ inputs.push == 'true' && 'type=local,dest=/tmp/.buildx-cache,mode=max' || '' }}`
9. `Run GOSS tests` - `if: steps.prep.outputs.goss == 'true'`, env `GOSS_FILE: ./${{ steps.prep.outputs.category }}/${{ inputs.container }}/goss.yaml` and `GOSS_SLEEP: ${{ inputs.goss-sleep }}`; `dgoss run ghcr.io/${{ github.repository_owner }}/${{ inputs.container }}:test`
10. `Build` - same action, `build-args`, `secrets`, `context`, `file`, `cache-from`, `cache-to` as step 8, plus:
    - `push: ${{ inputs.push }}`
    - `platforms: ${{ inputs.push == 'true' && steps.prep.outputs.platform || '' }}`
    - `tags` as a literal block, one expression per line, each empty on a test build (the action skips empty lines):

```yaml
tags: |
  ${{ inputs.push == 'true' && format('buvis/{0}:latest', inputs.container) || '' }}
  ${{ inputs.push == 'true' && format('buvis/{0}:v{1}', inputs.container, steps.prep.outputs.version) || '' }}
  ${{ inputs.push == 'true' && format('ghcr.io/{0}/{1}:latest', github.repository_owner, inputs.container) || '' }}
  ${{ inputs.push == 'true' && format('ghcr.io/{0}/{1}:v{2}', github.repository_owner, inputs.container, steps.prep.outputs.version) || '' }}
```

Callers, each a single step after checkout with `uses: ./.github/actions/build-image`:

- test `build-base`: `container: ${{ matrix.container }}`, `push: 'false'`
- test `build-stack`: the same plus `mise-github-token: ${{ secrets.MISE_GITHUB_TOKEN }}`
- release `build-base`: `container`, `push: 'true'`, `docker-user: ${{ secrets.DOCKER_USER }}`, `docker-pass: ${{ secrets.DOCKER_PASS }}`, `ghcr-token: ${{ secrets.GITHUB_TOKEN }}`, `cache-registry: ${{ secrets.DOCKER_REGISTRY }}`
- release `build-stack`: release `build-base` inputs plus `mise-github-token`

## Data flow

Workflow secrets -> caller `with:` -> action `inputs` -> login / build steps. `matrix.container` -> `inputs.container` -> `prep` outputs -> build, goss and tag expressions. Secret values stay masked in logs when passed as inputs.

Empty mise token (Dependabot PR): the old line passed `github_token=`, which build-push-action rejects with a warning and drops; the new expression passes nothing. Same build.

## Reuse inventory

- Existing step bodies and pinned SHAs: `.github/workflows/release.yaml` `build-base`/`build-stack` - move as they are.
- Existing composite action or `.github/actions/` directory: nothing found, searches tried: `rg --files .github`.
- Hash-checked download in workflows: none (PRD states it; `rg -n sha256 .github` is the check).
- Workflow tests: `tests/shell/ci_gate.bats` parses `test.yaml` with awk; the new test follows that style.
- Action updates: Renovate's default `github-actions` manager matches `action.yaml` files; `.github/dependabot.yml` covers npm only. No config change.

## Alternatives considered

1. Smallest diff: only add `sha256sum -c` to the four inline copies. Rejected: the duplication, the point of the PRD, stays.
2. Composite action (chosen, PRD decision 2026-12-25): one definition, job and check names unchanged.
3. Reusable workflow: rejected by the PRD; it nests check names and moves the matrix.

## Risks & edge cases

- PR CI cannot exercise the action unless a file under `apps/` or `base/` also changes; the release path first runs on the merge to `master`. Rollback: revert the commit (no stateful change).
- `actions/cache`, buildx and login have post steps; the runner runs post steps of actions nested in a composite action.
- `release.yaml` does not trigger on `.github/` changes, so merging this alone releases nothing.
- Likely next changes: goss version bump (one variable plus two hashes in one step), more build inputs, arm64 runners. A composite action cannot choose the runner or matrix; that stays in the callers, which is intended.
- The test-image build ignores `platforms` in both paths, as before.

## Test strategy outline

- `tests/shell/build_image_action.bats`: extract the goss step's `run:` script from the action with awk, run it with `bash -eo pipefail` and stubbed `curl` (writes wrong bytes to the `-o` path) and `install` (records a call) on `PATH`; assert non-zero exit and no `install` call. Second case: stub `sha256sum` to succeed and assert `install` is called. Name tests for the rule (`goss install is refused when a hash differs`).
- `bats tests/shell/` passes, including `ci_gate.bats`.
- `yamllint -c .github/yamllint.config.yaml .github/workflows .github/actions`.
- The `rg` counts in the PRD tasks.
- Deferred to CI: real test build and real release build.

## Review log

- non-blocker: `ci_gate.bats` "no job or step may continue on error" scans only `test.yaml`; add the same check on `action.yaml` in `build_image_action.bats`.
- non-blocker: the mismatch test must also assert both downloads and a `FAILED` line for goss and for dgoss, so it cannot pass for the wrong reason.
- non-blocker: the bats test must rewrite `/tmp/` to its own temp dir in the extracted script and use `tests/shell/lib/common.bash` helpers; strip YAML indentation so the heredoc marker is found.
- non-blocker: rollback by revert starts no release run; after a broken release, a commit touching each unreleased image is also needed.
- non-blocker: this branch's PR runs the action for changed images, none with a `goss.yaml` or in the stack set, so goss and mise-token steps first run in a later PR.
- question: action `name`, `description` and input descriptions are unspecified; include them, without `secrets.`, a second `v0.3.16` or a second `sha256sum -c`.
dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 5, question 1
- non-blocker: test builds now read `PLATFORM`; a missing file would fail a test build (PRD asks for the release-job Prepare; all 20 images have the file).
- non-blocker: with `sha256sum` stubbed, the success test accepts a swapped URL/hash mapping; assert exact URL, destination, hash mapping, installed paths and mode.
- non-blocker: add bats assertions for each caller's `push` value, stack-only token, and the release-only conditions on QEMU, logins and cache.
- question: "each action exactly once" (PRD) means each logical step once; the two login and two build-push references are intended.
dispatch 2 (codex): cardinal-sin 0, blocker 0, non-blocker 3, question 1
