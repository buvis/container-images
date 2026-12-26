---
catchup: force
---

# Koolna sidecar self-healing on main-container restart

## Overview

### Problem Statement
The session-manager sidecar reads the PID of the main container from the `PID_FILE` marker and enters that process with `nsenter`. Three failure modes leave the terminal broken. The user must then delete the pod by hand.

1. **Stale PID.** `apps/koolna-git-clone/bootstrap.sh:11` clears the ready, failed and phase markers, but not the PID. The PID file is on the cache PVC and survives pod recreation. The containers share a process namespace, so PIDs are small and repeat. The poll in `apps/koolna-session-manager/entrypoint.sh:14-30` can then accept an unrelated process while the main image is still pulled.
2. **No self-heal after a main-container restart.** The sidecar records `TARGET_PID` once. When the main container restarts, that PID is dead, and the tmux pane restarts a dead `nsenter` in a loop.
   The pod stays Ready, because both probes check only `/tmp/koolna-ready` (`apps/koolna-operator/internal/podspec/podspec.go:322-340`). There is no liveness probe.
3. **Race at session creation.** `apps/koolna-session-manager/entrypoint.sh:245` runs `tmux new-session` without a guard under `set -eu`. A webui `koolna-attach` that runs between the write of the command file and this line creates the session first. The sidecar then exits with a duplicate-session error.

### Target Users
The koolna user, whose terminal stops after a main-container restart while the pod still shows Ready.

### Success Metrics
- A recreated pod never uses a PID from an earlier pod.
- After a main-container restart, three failed probes at a 10 s period restart the sidecar, and it finds the new PID.
- A concurrent `koolna-attach` does not stop the sidecar.
- A sidecar image that is older than this change gets no restart loop from the new probe.

## Functional Decomposition

### Capability: Sidecar liveness correctness
The sidecar checks its target process and recovers when that process changes.

#### Feature: Stale-marker clearing in the init container
- **Description**: The init container removes all four state markers at each pod start.
- **Inputs**: a cache PVC from an earlier pod.
- **Outputs**: no ready, failed, phase or PID marker when the main container and the sidecar start.
- **Behavior**: `apps/koolna-git-clone/clone.sh` runs `rm -f "$READY_MARKER" "$FAILED_MARKER" "$PHASE_FILE" "$PID_FILE"` on the line after `mkdir -p "$KOOLNA_DIR"`. The clear in `apps/koolna-git-clone/bootstrap.sh` stays: init containers do not run again when only the main container restarts.

#### Feature: Target PID validation
- **Description**: The sidecar accepts only a numeric PID of a live process that the PID file still names.
- **Inputs**: `PID_FILE`.
- **Outputs**: `TARGET_PID`, and the same value in `/tmp/koolna-target-pid`.
- **Behavior**: a new function `wait_for_target_pid` in `apps/koolna-session-manager/lib.sh`. Its contract:
  - Variables: `PID_FILE` (required), `TARGET_PID_FILE`, `PROC_DIR`, `PID_WAIT_ATTEMPTS`, `POLL_INTERVAL` (defaults `/tmp/koolna-target-pid`, `/proc`, `60`, `1`).
  - Each attempt reads the file only when `[ -f "$PID_FILE" ]`. It rejects a failed read, an empty value and a value with a character that is not a digit. It requires `[ -d "$PROC_DIR/<value>" ]`. It then reads the file again and requires the same value.
  - On success it sets `TARGET_PID`, writes the value to `TARGET_PID_FILE`, and returns 0. A failed write returns 1.
  - After `PID_WAIT_ATTEMPTS` attempts it prints one line that starts with `timeout:` and names the PID file and the last value read, and returns 1.
  - It checks each status explicitly, because a caller with `||` disables errexit inside the function.

#### Feature: Tolerant liveness probe
- **Description**: Kubernetes restarts the sidecar when its recorded PID is no longer the main container.
- **Inputs**: `/tmp/koolna-target-pid`, the PID marker, `/proc`.
- **Outputs**: probe success or failure.
- **Behavior**: `BuildPodSpec` gives the `session-manager` container a `LivenessProbe` with the exec command `sh -c` and this script, where the last path is the Go constant `markers.PidFile`:
  `p=$(cat /tmp/koolna-target-pid 2>/dev/null) || exit 0; [ -d "/proc/$p" ] && [ "$p" = "$(cat /cache/.koolna/pid)" ]`
  Values: `InitialDelaySeconds` 60, `PeriodSeconds` 10, `FailureThreshold` 3, `TimeoutSeconds` 5.
  The probe passes when `/tmp/koolna-target-pid` is absent (decided by the user on 2026-12-25). The probe is in the operator image and the file comes from the sidecar image, and the two release separately. With a probe that fails on an absent file, each older sidecar restarts in a loop and loses its tmux sessions. The new sidecar writes the file before it creates `/tmp/koolna-ready`, and Kubernetes starts the liveness check only after the startup probe passes. The tolerance therefore hides no fault of the new sidecar.

#### Feature: Race-free session creation
- **Description**: The sidecar accepts a `web-remote` session that a concurrent `koolna-attach` made.
- **Inputs**: a concurrent `koolna-attach`.
- **Outputs**: one `web-remote` session with the sidecar's tmux settings.
- **Behavior**: a new function `create_web_remote_session <command> <tmux config path>` in `apps/koolna-session-manager/lib.sh`. It runs `tmux -f <config> new-session -d -s web-remote <command>`. When that fails, it runs `tmux has-session -t web-remote` and returns 1 when that fails too. When the session exists, it runs `tmux source-file <config>`, because the other process started the server without the settings. A failed `source-file` is logged and does not change the return value.

## Structural Decomposition

### Repository Structure

```
apps/
├── koolna-git-clone/
│   ├── clone.sh                      # Maps to: Stale-marker clearing in the init container
│   ├── README.md                     # Maps to: Stale-marker clearing in the init container
│   └── CHANGELOG.md
├── koolna-session-manager/
│   ├── lib.sh                        # Maps to: Target PID validation, Race-free session creation
│   ├── entrypoint.sh                 # Maps to: Target PID validation, Race-free session creation
│   └── CHANGELOG.md
└── koolna-operator/
    ├── internal/markers/markers.go   # Maps to: Tolerant liveness probe
    ├── internal/podspec/podspec.go   # Maps to: Tolerant liveness probe
    ├── internal/podspec/podspec_test.go
    └── CHANGELOG.md
tests/
└── shell/
    ├── target_pid.bats               # Maps to: Target PID validation
    ├── web_remote_session.bats       # Maps to: Race-free session creation
    ├── markers_contract.bats         # Maps to: Stale-marker clearing in the init container
    └── README.md
```

### Module: git-clone init container
- **Maps to capability**: Sidecar liveness correctness
- **Location**: `apps/koolna-git-clone/clone.sh`, `apps/koolna-git-clone/README.md`, `apps/koolna-git-clone/CHANGELOG.md`
- **Responsibility**: clear the four markers at pod start.
- **Exports**: `clone.sh`.

### Module: session-manager
- **Maps to capability**: Sidecar liveness correctness
- **Location**: `apps/koolna-session-manager/lib.sh`, `apps/koolna-session-manager/entrypoint.sh`, `apps/koolna-session-manager/CHANGELOG.md`
- **Responsibility**: validate and record the target PID; create the session.
- **Exports**: `wait_for_target_pid`, `create_web_remote_session`.
- New symbols: `wait_for_target_pid`, `create_web_remote_session`, `TARGET_PID_FILE`, `PROC_DIR`, `PID_WAIT_ATTEMPTS`

### Module: operator pod spec
- **Maps to capability**: Sidecar liveness correctness
- **Location**: `apps/koolna-operator/internal/markers/markers.go`, `apps/koolna-operator/internal/podspec/podspec.go`, `apps/koolna-operator/internal/podspec/podspec_test.go`, `apps/koolna-operator/CHANGELOG.md`
- **Responsibility**: declare the liveness probe.
- **Exports**: `BuildPodSpec`, `markers.PidFile`.
- New symbols: `LivenessProbe`, `TimeoutSeconds`, `PidFile`, `markers.PidFile`, `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID`

### Module: shell tests
- **Maps to capability**: Sidecar liveness correctness
- **Location**: `tests/shell/target_pid.bats`, `tests/shell/web_remote_session.bats`, `tests/shell/markers_contract.bats`, `tests/shell/README.md`
- **Responsibility**: regression tests for the shell behavior.
- **Exports**: none.

## Dependency Graph

### Foundation Layer (Phase 0)
No dependencies - built first.

- **git-clone init container**: the marker clear.
- **session-manager**: the two functions and their calls.

### Core Layer (Phase 1)
- **operator pod spec**: Depends on [session-manager] - the probe reads the file that the sidecar writes.

### Integration Layer (Phase 2)
- **CHANGELOG and README texts**: Depends on [git-clone init container, session-manager, operator pod spec].

## Implementation Phases

### Phase 0: Foundation
**Goal**: remove the stale-PID race and the session race.

**Tasks**:
- [ ] In `apps/koolna-git-clone/clone.sh`, add `rm -f "$READY_MARKER" "$FAILED_MARKER" "$PHASE_FILE" "$PID_FILE"` on the line after `mkdir -p "$KOOLNA_DIR"`; leave `apps/koolna-git-clone/bootstrap.sh` unchanged (no deps) - Acceptance: a new case in `tests/shell/markers_contract.bats` puts the four marker files in the marker directory, runs `clone.sh` with the existing `relocate` helper, and finds none of the four afterwards; the case fails without the new line; `bats tests/shell/markers_contract.bats` passes.
- [ ] Add `wait_for_target_pid` to `apps/koolna-session-manager/lib.sh` with the contract of the feature "Target PID validation" (no deps) - Acceptance: `tests/shell/target_pid.bats` sources `lib.sh` with a temporary `PID_FILE`, `TARGET_PID_FILE` and `PROC_DIR`, `POLL_INTERVAL=0` and `PID_WAIT_ATTEMPTS=3`. An empty file, the value `self` (with a directory `self` in `PROC_DIR`) and a PID with no directory in `PROC_DIR` each return 1, write no target file and print a line that starts with `timeout:`. A live PID returns 0 and the target file holds it. A value that changes between the two reads is not accepted in that attempt.
- [ ] Add `create_web_remote_session` to `apps/koolna-session-manager/lib.sh` with the contract of the feature "Race-free session creation" (no deps) - Acceptance: `tests/shell/web_remote_session.bats` uses a `tmux` stub that logs its arguments. When `new-session` succeeds, the function returns 0 and calls neither `has-session` nor `source-file`. When `new-session` fails and `has-session` succeeds, it returns 0 under `set -eu` and calls `source-file` with the config path, also when `source-file` fails. When both fail, it returns 1.
- [ ] In `apps/koolna-session-manager/entrypoint.sh`, move `. /lib.sh` with its comment to a place after `. /koolna-markers.env` and before the PID wait; keep the line that prints `$PID_FILE`; replace the PID loop with the assignments `TARGET_PID_FILE=/tmp/koolna-target-pid`, `PROC_DIR=/proc`, `PID_WAIT_ATTEMPTS=60` and the call `wait_for_target_pid || exit 1`; replace the `new-session` line with `create_web_remote_session "$NSENTER_CMD" /tmp/tmux.conf` (depends on: the two function tasks) - Acceptance: a case in `tests/shell/target_pid.bats` finds each assignment before the call in `entrypoint.sh`; a case in `tests/shell/web_remote_session.bats` finds the call and no `tmux` line with `new-session` in `entrypoint.sh`; `bats tests/shell/markers_contract.bats tests/shell/credentials.bats` passes.

### Phase 1: Core
**Goal**: restart a sidecar that holds a dead PID.

**Tasks**:
- [ ] Add `PidFile = KoolnaDir + "/pid"` to `apps/koolna-operator/internal/markers/markers.go` and compare it with the `PID_FILE` line of the env file in the case "markers.go agrees with koolna-markers.env" (no deps) - Acceptance: `bats tests/shell/markers_contract.bats` passes, and it fails when the suffix in `markers.go` changes.
- [ ] Add the `LivenessProbe` of the feature "Tolerant liveness probe" to the `session-manager` container in `apps/koolna-operator/internal/podspec/podspec.go`, build the script with `markers.PidFile`, and update the comment above `StartupProbe` (depends on: the `PidFile` task) - Acceptance: `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` in `apps/koolna-operator/internal/podspec/podspec_test.go` asserts the exact command and the four values. The same test runs the script with `sh -c` after it replaces `/tmp/koolna-target-pid`, `/proc` and `markers.PidFile` with temporary paths: exit 0 for an absent target file and for a live equal PID, exit not 0 for a PID with no directory and for a PID that differs from the marker. `go test ./internal/podspec/ ./internal/markers/` in `apps/koolna-operator` passes. No API type changes, so no generated file changes and `make manifests` is not needed.

### Phase 2: Integration
**Goal**: release notes and docs.

**Tasks**:
- [ ] Add one bullet to the existing `### Fixed` block of `[Unreleased]` in `apps/koolna-git-clone/CHANGELOG.md`, `apps/koolna-session-manager/CHANGELOG.md` and `apps/koolna-operator/CHANGELOG.md`; add no heading (depends on: Phase 1) - Acceptance: `sh .github/scripts/lint-changelog.sh` with the three files as arguments exits 0. The operator bullet says that a sidecar image older than this change is not restarted by the probe, that a running environment gets the probe at its next recreate, and that a sidecar restart ends its open tmux sessions.
- [ ] In `apps/koolna-git-clone/README.md`, say in the `PID_FILE`, `READY_MARKER`, `PHASE_FILE` and `FAILED_MARKER` rows that `clone.sh` removes a stale file at pod start, and name the operator liveness probe as a reader of `PID_FILE`; add rows for the two new test files to `tests/shell/README.md` (depends on: Phase 1) - Acceptance: `rg -c 'clone.sh' apps/koolna-git-clone/README.md` is higher than before the change, and `rg -n 'target_pid.bats|web_remote_session.bats' tests/shell/README.md` prints two lines.

**Exit Criteria**: `bats tests/shell/target_pid.bats tests/shell/web_remote_session.bats tests/shell/markers_contract.bats` and the Go tests above pass.

## Test Strategy

### Critical Scenarios
- **Happy path**: the init container clears the markers, bootstrap.sh writes its PID, the sidecar validates and records it.
- **Edge case**: a pod is recreated with a stale PID on the cache PVC. The init container removes it, and the sidecar waits for the new one.
- **Error case**: the main container restarts. bootstrap.sh writes a new PID, the probe fails three times, and the sidecar restarts and finds the new PID.
- **Version skew**: a new operator with an older sidecar. The target file is absent and the probe passes.

## Risks

- **Sessions end at a sidecar restart.** They already point at a dead process. The CHANGELOG says so.
- **Main container in a crash loop.** The restarted sidecar waits 60 attempts and exits 1. The kubelet backoff can delay the recovery by some minutes.
- **An older sidecar does not heal.** This is the behavior of today. It ends when Renovate bumps the image digest in the `koolna-images` ConfigMap.
- **The marker clear removes too much.** It names exactly four marker files. The workspace, the git credentials and the dotfiles cache stay.
