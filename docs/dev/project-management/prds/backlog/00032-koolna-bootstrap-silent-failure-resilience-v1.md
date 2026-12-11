# Koolna bootstrap and credential-sync silent-failure resilience

## Overview

### Problem Statement
The koolna runtime keeps re-fixing one bug class: shell that fails silently under `set -eu`, leaving a pod that looks healthy but isn't. Three confirmed instances remain:

1. **Credential-sync loop dies on any transient failure.** `apps/koolna-session-manager/entrypoint.sh:223-229` runs the `sync_credentials` loop `( while true; do sleep 30; sync_credentials; restore_credentials; done ) &`. The subshell inherits `set -eu`. Inside `lib.sh`, `TOKEN=$(cat /var/run/secrets/.../token)` (`:62`) and `resp=$(curl -s …)` (`:66-68`) are unguarded, so a single network blip (curl rc≠0) exits the subshell and the loop is gone for the pod's lifetime — with no log. Prior fixes guarded only `upsert_secret` (4a22b63) and hash recording (07ab1a9), not the loop body.

2. **mise self-install failure is invisible.** `apps/koolna-git-clone/bootstrap.sh:70-77` installs `mise` with `curl -fsSL https://mise.run | sh`. In POSIX sh there is no `pipefail`; if curl dies, `sh` reads empty input and exits 0, `set -e` never fires, and the later `mise config ls | grep -q` (`:130`) silently goes false. Result: phase reaches "Ready" with zero tools installed.

3. **Dotfiles bare-git cache never hits.** `apps/koolna-git-clone/bootstrap.sh:87` tests `[ ! -d "$bare_dir/HEAD" ]`, but in a bare repo `HEAD` is a **file**, so `-d` is always false and `! -d` always true. The clone-and-`cp` branch runs every boot, `rm -rf`ing and re-cloning `/cache/dotfiles`; the `fetch`/`merge --ff-only` fast path (`:104-108`) is dead code, and the cache never accelerates a restart.

### Target Users
The koolna dev-environment user (the operator's end user), who otherwise gets pods that report Ready but have stale credentials, no tools, or slow cold-boot on every restart — failures that surface minutes-to-hours later with no signal.

### Success Metrics
- A transient curl failure in the credential loop is logged and the loop survives (0% silent-death).
- A failed mise install fails the bootstrap loudly (phase shows `Failed:`), never "Ready".
- The dotfiles cache is reused on a second boot (no re-clone when `/cache/dotfiles` is present and valid).

## Functional Decomposition

### Capability: Fail-loud bootstrap
Make each silent-failure path either self-heal or fail loudly with a phase/log signal.

#### Feature: Resilient credential-sync loop
- **Description**: The 30s polling loop survives transient sync/restore failures and logs them.
- **Inputs**: `sync_credentials`, `restore_credentials` exit codes; network/API availability.
- **Outputs**: A running loop; a stderr/stdout log line on each failed iteration.
- **Behavior**: Wrap each call so a non-zero rc is caught and logged, not fatal: `sync_credentials || echo "[cred] sync failed rc=$?"` and likewise for restore; guard the unguarded `TOKEN=$(cat …)` and `curl` inside `lib.sh` with `|| return`/`|| rc=$?` so `set -e` cannot kill the subshell.

#### Feature: Loud mise-install failure
- **Description**: A failed `mise` self-install aborts bootstrap with a `Failed:` phase instead of proceeding to Ready.
- **Inputs**: presence of the `mise` binary after the installer block.
- **Outputs**: `phase "Failed: mise install"` + non-zero exit, or normal continuation.
- **Behavior**: After the `curl … | sh` block (`apps/koolna-git-clone/bootstrap.sh:70-77`), add `command -v mise >/dev/null || { phase "Failed: mise install"; exit 1; }`.

#### Feature: Working dotfiles bare-git cache
- **Description**: The bare-repo existence check is correct so the cache path is reused.
- **Inputs**: presence of `$bare_dir` / `$cache` as bare repos.
- **Outputs**: cache reused on warm boot; clone only on cold boot.
- **Behavior**: Test the bare marker as a **file** (`[ ! -f "$bare_dir/HEAD" ]` and `[ ! -f "$cache/HEAD" ]`), enabling the existing fetch/ff-only warm path (`:104-108`).

## Structural Decomposition

### Repository Structure

```
apps/
├── koolna-session-manager/       # Maps to: Fail-loud bootstrap
│   ├── entrypoint.sh             # Maps to: Resilient credential-sync loop (loop body :223-229)
│   └── lib.sh                    # Maps to: Resilient credential-sync loop (:62,66 guards)
├── koolna-git-clone/
│   └── bootstrap.sh              # Maps to: Loud mise-install failure (:70-77), dotfiles cache (:87)
tests/
└── shell/                        # Maps to: regression coverage
    ├── bootstrap.bats
    └── credentials.bats
```

### Module: koolna-session-manager scripts
- **Maps to capability**: Fail-loud bootstrap
- **Responsibility**: The credential loop and its helpers survive transient failure and log it.
- **Exports**: `entrypoint.sh` loop; `lib.sh` `sync_credentials`, `restore_credentials`.

### Module: koolna-git-clone bootstrap.sh
- **Maps to capability**: Fail-loud bootstrap
- **Responsibility**: mise install and dotfiles cache behave loudly/correctly.
- **Exports**: `bootstrap.sh` (baked to `/bootstrap.sh`, copied to `/cache/.koolna/bootstrap.sh`).

## Dependency Graph

### Foundation Layer (Phase 0)
No dependencies - built first.

- **koolna-git-clone bootstrap.sh**: the three bootstrap.sh fixes are independent one-liners.

### Core Layer (Phase 1)
- **koolna-session-manager scripts**: Depends on [nothing structural]; independent of the bootstrap.sh fixes but shares the bats harness.

### Integration Layer (Phase 2)
- **tests/shell**: Depends on [koolna-git-clone bootstrap.sh, koolna-session-manager scripts]

## Implementation Phases

### Phase 0: Foundation
**Goal**: Fix the two bootstrap.sh silent-failure paths and the dotfiles cache bug.

**Tasks**:
- [ ] Add `command -v mise >/dev/null || { phase "Failed: mise install"; exit 1; }` after `apps/koolna-git-clone/bootstrap.sh:77` (no deps) - Acceptance: a bats test that stubs a failing installer asserts phase ends `Failed: mise install` and rc≠0.
- [ ] Change `[ ! -d "$bare_dir/HEAD" ]` and `[ ! -d "$cache/HEAD" ]` to `-f` at `apps/koolna-git-clone/bootstrap.sh:87-88` (no deps) - Acceptance: a bats test with a pre-existing bare `$cache` asserts no re-clone occurs (fetch/ff-only path taken).

### Phase 1: Core
**Goal**: Make the credential loop unkillable by transient failures.

**Tasks**:
- [ ] Wrap `sync_credentials`/`restore_credentials` in the loop body (`apps/koolna-session-manager/entrypoint.sh:226-227`) so non-zero rc is logged, not fatal (depends on: Phase 0) - Acceptance: a bats test that makes `sync_credentials` return non-zero asserts the loop performs a second iteration.
- [ ] Guard the unguarded `TOKEN=$(cat …)` and `curl` capture (`apps/koolna-session-manager/lib.sh:62,66`) so a failure returns non-zero from the function rather than exiting under `set -e` (depends on: Phase 0) - Acceptance: `credentials.bats` covers a curl-failure path returning non-zero without aborting the caller.

### Phase 2: Integration
**Goal**: Lock the three fixes with regression tests that fail against the old code.

**Tasks**:
- [ ] Add/extend bats cases in `tests/shell/` for all three features (depends on: Phase 1) - Acceptance: each new test fails when reverted to the old line and passes with the fix; `shell-tests` job green.
- [ ] Add CHANGELOG Fixed entries for koolna-session-manager and koolna-git-clone (depends on: Phase 1) - Acceptance: both `[Unreleased]` sections carry one Fixed bullet in user terms.

**Exit Criteria**: `tests/shell/` passes; the three silent-failure paths now log/heal/fail-loud.

## Test Strategy

### Critical Scenarios
- **Happy path**: mise present, network up → bootstrap reaches Ready, cache reused on second boot.
- **Edge case**: `/cache/dotfiles` already a bare repo → warm path fetches, does not re-clone.
- **Error case**: curl to the credential API fails once → loop logs and continues; mise install fails → phase `Failed: mise install`, pod not Ready.

## Risks

- **Over-guarding hides real failures**: log every caught failure so a persistently-failing sync is visible in pod logs, not swallowed. Mitigation: mandatory log line on each caught rc.
- **`-d`→`-f` change alters cold-boot behavior**: covered by the pre-existing-cache bats test; cold boot (no cache) path is unchanged.
