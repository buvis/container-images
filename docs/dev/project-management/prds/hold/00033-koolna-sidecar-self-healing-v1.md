---
catchup: force
---

# Koolna sidecar self-healing on main-container restart

## Overview

### Problem Statement
The session-manager sidecar locates the main container's PID via `/cache/.koolna/pid` and `nsenter`s into it. Two failure modes leave the pod reporting Ready while the terminal is broken, recoverable only by a manual pod delete:

1. **Stale-PID latch.** `apps/koolna-git-clone/bootstrap.sh:31` runs `rm -f` on `READY`, `FAILED` and `PHASE` (the `ready`/`failed`/`phase` markers) but **not** `pid`.
   The pid file persists on the cache PVC across pod recreation.
   With `ShareProcessNamespace` set to true (`apps/koolna-operator/internal/controller/koolna_controller.go:868`), pod-namespace PIDs are small and recur.
   So the sidecar's `[ -d /proc/$pid ]` poll that sets `TARGET_PID` (`apps/koolna-session-manager/entrypoint.sh:13-27`) can pass on a **coincidental** process while the real main image is still pulling — then nsenter targets the wrong container. A stale `ready` marker can compound this.

2. **No self-heal after a main-container restart.** The sidecar latches `TARGET_PID` once (`apps/koolna-session-manager/entrypoint.sh:13-39`) and bakes it into `NSENTER_CMD`, `/tmp/koolna-web-remote-cmd`, and the live tmux session.
   If the main container OOMs/restarts, that PID is dead; the tmux pane-died hook that runs respawn-pane (`apps/koolna-session-manager/entrypoint.sh:238`) then respawns a dead-PID nsenter in a loop.
   Readiness stays green because the `StartupProbe` and the `ReadinessProbe` both run `test -f /tmp/koolna-ready` (`apps/koolna-operator/internal/controller/koolna_controller.go:902-920`), and that tmpfs file is cleared only on a **sidecar** restart, not a main-container restart. There is **no LivenessProbe**.

3. **tmux new-session TOCTOU.** `apps/koolna-session-manager/entrypoint.sh:248` runs `tmux new-session -d -s web-remote` unguarded under `set -eu`. A webui `koolna-attach` exec (`apps/koolna-webui/handlers/terminal.go:68`, which works before readiness) landing in the window between the cmd-file write (`:245`) and this line creates the session first → duplicate-session error kills the sidecar at the finish line. This is the unabsorbed sibling of the a0e77a6 koolna-attach fix.

### Target Users
The koolna user, whose terminal silently connects to the wrong container or wedges after any main-container OOM/restart, with the pod still showing Ready.

### Success Metrics
- A recreated pod never latches onto a stale PID from a prior incarnation.
- A main-container restart makes the sidecar LivenessProbe fail and restarts the sidecar within 30 s (3 failed probes at a 10 s period), instead of looping forever on a dead PID.
- A concurrent `koolna-attach` during session creation does not kill the sidecar.

## Functional Decomposition

### Capability: Sidecar liveness correctness
Ensure the sidecar's target-process assumptions are validated and self-healing.

#### Feature: Race-free stale-signal clearing
- **Description**: All signal files (including `pid`) are cleared before either container can read them, at pod start and again at every main-container start.
- **Inputs**: cache PVC state from a prior incarnation or from a prior run of the main container.
- **Outputs**: a clean `/cache/.koolna/` at pod start; cleared ready, failed and phase markers at every main-container start.
- **Behavior**: Add one `rm -f` of the four markers (ready, failed, phase, pid under `/cache/.koolna/`) to `apps/koolna-git-clone/clone.sh`. The init container runs before both the main container and the sidecar at pod start, so a recreated pod never shows a stale pid. Keep the existing clear of `READY`, `FAILED` and `PHASE` at `apps/koolna-git-clone/bootstrap.sh:31`: an init container does not run again when only the main container restarts (the OOM case of Problem item 2), so bootstrap.sh must still clear those markers before it writes its fresh pid.

#### Feature: PID numeric validation
- **Description**: The sidecar refuses a non-numeric or clearly-invalid pid file.
- **Inputs**: `/cache/.koolna/pid` contents.
- **Outputs**: continue polling vs latch.
- **Behavior**: Validate the pid matches `^[0-9]+$` and is the expected process before latching. The expected process is the one the sidecar LivenessProbe accepts: `/proc/<pid>` exists and the pid still equals the content of `/cache/.koolna/pid` when the file is read again just before the latch. The sidecar then never latches a pid that its own LivenessProbe rejects.

#### Feature: Sidecar LivenessProbe tied to the real target
- **Description**: The pod goes un-Ready / restarts the sidecar when the latched main PID is dead.
- **Inputs**: latched PID (written to `/tmp`), `/cache/.koolna/pid`, `/proc` liveness.
- **Outputs**: liveness success/failure.
- **Behavior**: The operator adds a `LivenessProbe` to the `session-manager` container. The entrypoint writes the latched PID to `/tmp/koolna-target-pid`; bootstrap.sh writes the main-container PID to `/cache/.koolna/pid`. Exact probe: exec command `sh -c 'p=$(cat /tmp/koolna-target-pid) && [ -d "/proc/$p" ] && [ "$p" = "$(cat /cache/.koolna/pid)" ]'`, `initialDelaySeconds: 60`, `periodSeconds: 10`, `failureThreshold: 3`. The probe fails when the target-pid file is absent, the latched process is gone, or bootstrap.sh published a different PID. Three failures restart the sidecar, which re-latches. The kubelet runs no liveness check before the existing StartupProbe passes, and that probe passes only after the entrypoint writes `/tmp/koolna-ready`, after the latch.

#### Feature: TOCTOU-absorbed session creation
- **Description**: `tmux new-session` tolerates a concurrent create.
- **Inputs**: concurrent `koolna-attach` exec.
- **Outputs**: exactly one `web-remote` session; no sidecar death.
- **Behavior**: `tmux new-session … 2>/dev/null || tmux has-session -t web-remote` — the same absorber shape as a0e77a6.

## Structural Decomposition

### Repository Structure

```
apps/
├── koolna-git-clone/
│   └── clone.sh                  # Maps to: Race-free stale-signal clearing (init-container); bootstrap.sh:31 keeps its clear, unchanged
├── koolna-session-manager/
│   └── entrypoint.sh             # Maps to: PID numeric validation, TOCTOU-absorbed session creation, /tmp latched-PID file
└── koolna-operator/
    └── internal/controller/
        ├── koolna_controller.go  # Maps to: Sidecar LivenessProbe (near :902-920)
        └── podspec_test.go       # Maps to: Sidecar LivenessProbe (TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID)
```

### Module: koolna-git-clone clone.sh
- **Maps to capability**: Sidecar liveness correctness
- **Responsibility**: Clear all four signal files in the init container, race-free, before writing anything. `apps/koolna-git-clone/bootstrap.sh` keeps its own clear of ready, failed and phase for main-container restarts.
- **Exports**: `clone.sh`.

### Module: koolna-session-manager entrypoint.sh
- **Maps to capability**: Sidecar liveness correctness
- **Responsibility**: Validate the pid before latching; persist the latched PID to `/tmp` for the liveness probe; absorb the session-create TOCTOU.
- **Exports**: `entrypoint.sh`.

### Module: koolna-operator controller
- **Maps to capability**: Sidecar liveness correctness
- **Responsibility**: Add the sidecar LivenessProbe to the constructed pod spec.
- **Exports**: `buildPodSpec` sidecar container.
- New symbols: `LivenessProbe`, `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID`

## Dependency Graph

### Foundation Layer (Phase 0)
No dependencies - built first.

- **koolna-git-clone clone.sh**: add the four-marker clear here; bootstrap.sh keeps its own clear.
- **koolna-session-manager entrypoint.sh (pid validate + /tmp latch file + TOCTOU)**: shell-only.

### Core Layer (Phase 1)
- **koolna-operator controller**: Depends on [entrypoint.sh writing the latched-PID `/tmp` file] — the probe reads what the entrypoint writes.

### Integration Layer (Phase 2)
- **tests**: Depends on [clone.sh, entrypoint.sh, controller]

## Implementation Phases

### Phase 0: Foundation
**Goal**: Remove the stale-PID race and absorb the session TOCTOU (shell-only).

**Tasks**:
- [ ] Add `rm -f "$KOOLNA_DIR/ready" "$KOOLNA_DIR/failed" "$KOOLNA_DIR/phase" "$KOOLNA_DIR/pid"` to `apps/koolna-git-clone/clone.sh` on the line after `mkdir -p "$KOOLNA_DIR"` (`apps/koolna-git-clone/clone.sh:29`, it holds `KOOLNA_DIR`). Keep the clear of `READY`, `FAILED` and `PHASE` at `apps/koolna-git-clone/bootstrap.sh:31` unchanged (no deps) - Acceptance: `rg -n 'rm -f' apps/koolna-git-clone/clone.sh` shows one line that names ready, failed, phase and pid, before the `cp /bootstrap.sh` line; the existing bats case "bootstrap.sh: clears stale ready/failed/phase before publishing PID" in `tests/shell/bootstrap.bats` still passes.
- [ ] Add `^[0-9]+$` validation and an expected-process check before the sidecar latches `TARGET_PID` (`apps/koolna-session-manager/entrypoint.sh:13-39`). Expected process: `/proc/<pid>` exists and the pid equals the content of `/cache/.koolna/pid` when the file is read again just before the latch, the same test the LivenessProbe runs (no deps) - Acceptance: a bats test with a non-numeric/garbage pid file asserts the sidecar keeps polling, does not latch.
- [ ] Persist the latched PID to a `/tmp/koolna-target-pid` file after latching (no deps) - Acceptance: the file exists with the latched PID after latch.
- [ ] Change `tmux new-session -d -s web-remote …` (`apps/koolna-session-manager/entrypoint.sh:248`) to `… 2>/dev/null || tmux has-session -t web-remote` (no deps) - Acceptance: a bats/koolna_attach test simulating a pre-existing session asserts the sidecar does not exit non-zero.

### Phase 1: Core
**Goal**: Add the operator LivenessProbe that ties readiness to the real target.

**Tasks**:
- [ ] In `buildPodSpec`, give the `session-manager` container a `LivenessProbe` with exec command `[]string{"sh", "-c", "p=$(cat /tmp/koolna-target-pid) && [ -d \"/proc/$p\" ] && [ \"$p\" = \"$(cat /cache/.koolna/pid)\" ]"}`, `InitialDelaySeconds: 60`, `PeriodSeconds: 10`, `FailureThreshold: 3` (depends on: Phase 0 `/tmp` file) - Acceptance: the new unit test `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` in `apps/koolna-operator/internal/controller/podspec_test.go` asserts that exact command and the three values on the generated pod spec; `make manifests generate` clean.

### Phase 2: Integration
**Goal**: Regression coverage.

**Tasks**:
- [ ] bats coverage for pid validation and TOCTOU absorb; operator unit test `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` for the probe (the clone.sh clear is checked by the Phase 0 `rg`) (depends on: Phase 1) - Acceptance: each fails against old code, passes with fix; `shell-tests` + `koolna-operator-go` green.
- [ ] CHANGELOG Fixed entries for koolna-git-clone, koolna-session-manager, koolna-operator (depends on: Phase 1) - Acceptance: three `[Unreleased]` Fixed bullets.

**Exit Criteria**: recreated pods never latch stale PIDs; a killed main PID drives liveness failure; concurrent attach is harmless.

## Test Strategy

### Critical Scenarios
- **Happy path**: fresh pod → init clears signals → bootstrap writes pid → sidecar validates and latches the correct PID.
- **Edge case**: pod recreated with a stale pid on the cache PVC → init clears it → sidecar latches the new PID only.
- **Error case**: main container OOM/restart → bootstrap.sh clears ready, failed and phase and writes a new pid → latched PID dead or different → LivenessProbe fails 3 times → sidecar restarts and re-latches; concurrent `koolna-attach` during create → single session, sidecar survives.

## Risks

- **LivenessProbe flapping** if the check is too strict during the normal main-image pull window. Mitigation: the kubelet runs no liveness check until the existing StartupProbe passes (60 s delay, 240 probes at 10 s), and that probe passes only after the sidecar latched the PID and wrote `/tmp/koolna-target-pid`. After that, 3 failures at a 10 s period are needed, so one slow `cat` does not restart the sidecar.
- **Init-container clear vs a legitimately-resumed workspace**: only signal files under `/cache/.koolna/` are cleared, never workspace or dotfiles cache. Mitigation: scope the `rm -f` to exactly the four markers.
