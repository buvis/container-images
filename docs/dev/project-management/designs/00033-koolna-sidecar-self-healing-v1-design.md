# Design: koolna sidecar self-healing on main-container restart

## Architecture fit

- `apps/koolna-git-clone/clone.sh` (init container): runs before both the main container and the sidecar on every pod start. It owns the pod-start reset of the marker protocol in `/cache/.koolna/`.
- `apps/koolna-git-clone/bootstrap.sh` (main container PID): unchanged. It keeps clearing `ready`/`failed`/`phase` and then writes `pid` on every main-container start.
- `apps/koolna-session-manager/{entrypoint.sh,lib.sh}` (sidecar): latches the main PID, records it in `/tmp`, creates the tmux session. Testable logic lives in `lib.sh` (existing pattern).
- `apps/koolna-operator/internal/controller/koolna_controller.go` `buildPodSpec`: declares the sidecar probes.

## Module placement

All edits, no new source files.

| File | Change |
|------|--------|
| `apps/koolna-git-clone/clone.sh` | one `rm -f` right after `mkdir -p "$KOOLNA_DIR"` |
| `apps/koolna-session-manager/lib.sh` | two new functions: `wait_for_target_pid`, `create_web_remote_session`. No change to existing functions |
| `apps/koolna-session-manager/entrypoint.sh` | move `. /lib.sh` (with its comment) above the PID wait; replace the PID loop and the `new-session` line with the two calls |
| `apps/koolna-operator/internal/controller/koolna_controller.go` | `LivenessProbe` on `session-manager` |
| `apps/koolna-operator/internal/controller/podspec_test.go` | `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` |
| `tests/shell/target_pid.bats`, `tests/shell/web_remote_session.bats`, `tests/shell/clone.bats` | new tests |
| `tests/shell/README.md` | rows for the new test files |
| `apps/{koolna-git-clone,koolna-session-manager,koolna-operator}/CHANGELOG.md` | one `[Unreleased]` `Fixed` bullet each |

## Interfaces & contracts

### clone.sh

Line directly after `mkdir -p "$KOOLNA_DIR"`:

```sh
rm -f "$KOOLNA_DIR/ready" "$KOOLNA_DIR/failed" "$KOOLNA_DIR/phase" "$KOOLNA_DIR/pid"
```

`bootstrap.sh` line `rm -f "$READY" "$FAILED" "$PHASE"` stays as is.

### lib.sh: `wait_for_target_pid`

- Env (all optional): `KOOLNA_PID_FILE` (default `/cache/.koolna/pid`), `TARGET_PID_FILE` (default `/tmp/koolna-target-pid`), `PID_WAIT_ATTEMPTS` (default `60`), `POLL_INTERVAL` (default `1`), `PROC_DIR` (default `/proc`; the `-d` check reads `$PROC_DIR/$candidate`, for tests on hosts without `/proc`).
- Sets the global `TARGET_PID` (call it directly, never in `$(...)`).
- Each attempt: read `candidate` from `$KOOLNA_PID_FILE`; reject unless it is non-empty and all digits (`case "$candidate" in ''|*[!0-9]*)`); require `[ -d "${PROC_DIR:-/proc}/$candidate" ]`; read the file again (both reads use `cat`) and require the same value; then latch.
- On latch: `printf '%s\n' "$TARGET_PID" > "$TARGET_PID_FILE" || return 1`, return `0`.
- After `PID_WAIT_ATTEMPTS` attempts: print `timeout: koolna PID file not found after ${PID_WAIT_ATTEMPTS} attempts`, return `1`.
- Read only when `[ -f "$KOOLNA_PID_FILE" ]`. Both `cat` reads must succeed (`2>/dev/null`, exit status checked); a failed read discards the candidate for that attempt. A `||` caller disables errexit inside the function, so check statuses explicitly.
- The timeout message names the file and the last value read.

entrypoint.sh assigns `KOOLNA_PID_FILE=/cache/.koolna/pid`, `TARGET_PID_FILE=/tmp/koolna-target-pid`, `PROC_DIR=/proc` and `PID_WAIT_ATTEMPTS=60` before the call, so user env secrets cannot move them. Call: `wait_for_target_pid || exit 1`. The EXIT trap is not yet installed there, same as today.

### lib.sh: `create_web_remote_session`

Signature: `create_web_remote_session <command> <tmux-conf-path>`.

```sh
create_web_remote_session() {
  tmux -f "$2" new-session -d -s web-remote "$1" 2>/dev/null || {
    tmux has-session -t web-remote || return 1
    # A concurrent koolna-attach may have started the server without our config.
    tmux source-file "$2" || echo "tmux config reload failed rc=$?"
  }
}
```

When both `new-session` and `has-session` fail it returns non-zero, so the sidecar exits.

entrypoint.sh call: `create_web_remote_session "$NSENTER_CMD" /tmp/tmux.conf`. The write of `/tmp/koolna-web-remote-cmd` stays before it.

### Operator probe

Field on the `session-manager` container:

```go
LivenessProbe: &corev1.Probe{
	ProbeHandler: corev1.ProbeHandler{
		Exec: &corev1.ExecAction{
			Command: []string{"sh", "-c", "p=$(cat /tmp/koolna-target-pid) && [ -d \"/proc/$p\" ] && [ \"$p\" = \"$(cat /cache/.koolna/pid)\" ]"},
		},
	},
	InitialDelaySeconds: 60,
	PeriodSeconds:       10,
	FailureThreshold:    3,
	TimeoutSeconds:      5,
},
```

Update the probe comment above `StartupProbe` to cover the liveness probe.

`StartupProbe` and `ReadinessProbe` are unchanged. No CRD type change, so `make manifests generate` produces no diff.

## Data flow

1. Pod start: `clone.sh` removes `ready`, `failed`, `phase`, `pid`.
2. Main container: `bootstrap.sh` removes `ready`, `failed`, `phase`, writes `pid`.
3. Sidecar: `wait_for_target_pid` latches, writes `/tmp/koolna-target-pid`; waits for `ready`; creates the session; touches `/tmp/koolna-ready`.
4. StartupProbe passes; the kubelet then starts the liveness check.
5. Main container restart: `bootstrap.sh` writes a new `pid`; the probe fails 3 times; the kubelet restarts the sidecar with a fresh `/tmp`; step 3 repeats.

## Reuse inventory

- `apps/koolna-session-manager/lib.sh` `wait_for_bootstrap`: shape for an env-parameterized polling function with `POLL_INTERVAL` override.
- `apps/koolna-session-manager/koolna-attach.sh:24`: the `new-session ... 2>/dev/null || has-session` absorber.
- `tests/shell/lib/common.bash` (`setup_isolated_dirs`, `use_stubs`, `install_stub`): test scaffolding.
- `tests/shell/koolna_attach.bats` `install_tmux_stub`: model for the tmux stub.
- PID validation helper: nothing found, greps tried: `rg "TARGET_PID|koolna/pid" tests/shell apps/koolna-session-manager`.

## Alternatives considered

1. **Smallest diff: all inline in entrypoint.sh.** Same behavior, but the PID check and the absorber cannot be run by bats without the whole entrypoint. Rejected.
2. **Chosen: two functions in lib.sh.** About the same line count, and both are testable with the existing harness.
3. **Entrypoint watches the PID and exits itself (no operator change).** Would heal without a probe, but the script ends in `exec sleep infinity` and the PRD specifies a kubelet LivenessProbe. Rejected.
4. **TOCTOU: write the cmd file after session creation.** Closes the window without an absorber, but `koolna-attach` then errors in that window and the PRD specifies the absorber. Rejected.

## Risks & edge cases

- **Operator and sidecar version skew.** A new operator with a session-manager image that does not write `/tmp/koolna-target-pid` fails liveness forever and restarts the sidecar in a loop. The default sidecar image is a digest in the `koolna-images` ConfigMap, and a CR can override it. The probe command is fixed by the PRD, so the control is a two-step merge, because `release.yaml` publishes every changed image on a master push with no order between them and `manager.yaml` runs `koolna-operator:latest`:
  1. The operator probe (Go change, Go test, operator CHANGELOG) is one commit of its own that touches only `apps/koolna-operator/`, so it can be held back.
  2. First merge: everything except that commit. It releases the new session-manager; Renovate then bumps the digest in `config/manager/koolna-images-configmap.yaml` (never hand-edited).
  3. Second merge, only after both the session-manager and the git-clone digests (the latter carries the init-time clear; an old one keeps the stale-PID race) are bumped on master AND deployed: read the cluster's `koolna-images` ConfigMap and every CR's `spec.images.gitClone` / `spec.images.sessionManager` override, and update or remove older ones. Only then merge the operator probe commit, which rolls the operator out.
  4. Rollback order: operator first, recreate pods, then the image pins.
  The loop itself only commits locally, so nothing is released before the user merges; the merge order is recorded as a deferred item for batch-end review. A per-CR `spec.images.sessionManager` override that pins an older image stays exposed and is named in the operator CHANGELOG bullet. Rejected alternative: a probe that passes when the file is absent covers every order, but contradicts the PRD ("The probe fails when the target-pid file is absent"); it is offered to the user in the deferred item.
- **Running pods keep the old spec** (reconcile is create-only, PRD 00034). They get the probe on recreation.
- **Main container in a crash loop:** the restarted sidecar times out after 60 attempts and exits 1; kubelet backoff can delay the re-latch by up to 5 minutes after the main container recovers.
- **Main restart while the sidecar still waits for `ready`:** it latches a dead PID; session setup either fails (sidecar restarts) or succeeds, after which liveness restarts it. Both converge.
- **Tmux sessions are lost on sidecar restart.** They already point at a dead PID.
- **Rollback:** revert the three image changes; no persisted state changes format.
- Likely next changes: single-sourcing marker paths (PRD 00037) will touch the new defaults and the probe string; drift reconcile (PRD 00034) will roll the probe out to running pods.

## Test strategy outline

- `target_pid.bats`: garbage, empty and dead-PID files do not latch and return 1 after `PID_WAIT_ATTEMPTS=3`; a live PID latches and writes `TARGET_PID_FILE`; a value that changes between the two reads is not latched. Tests needing `/proc` use a `PROC_DIR` override (default `/proc`), since macOS has no `/proc`.
- `web_remote_session.bats`: stub tmux where `new-session` fails and `has-session` succeeds: exit 0 under `set -eu`, config sourced; both fail: non-zero. Static check that entrypoint.sh calls the function.
- `clone.bats`: the marker `rm -f` names all four files and precedes `cp /bootstrap.sh`.
- Go: `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` asserts the command and the three values.
- Each new test fails on the old code.

## Review log

- non-blocker: probe has no `TimeoutSeconds` (1 s default); a false positive kills live sessions. Suggest `TimeoutSeconds: 5` plus test assertion.
- non-blocker: unguarded `tmux source-file` can kill the sidecar (bad config line, or server exits in the race path). Suggest calling it only when `new-session` failed, guarded with a logged `||`.
- non-blocker: `create_web_remote_session` is correct only when called bare; suggest `|| return 1` on the first line.
- non-blocker: env-overridable `TARGET_PID_FILE`/`PROC_DIR`/`KOOLNA_PID_FILE` can be set by user secrets via `envFrom`; suggest entrypoint.sh assigns the paths explicitly.
- non-blocker: add tests that entrypoint.sh calls `wait_for_target_pid` and that the latch path in lib.sh matches the Go probe string. A tmux stub here must not switch on `$1` (it is `-f`).
- non-blocker: timeout message should name the file and the last value, not "file not found".
- non-blocker: shells that outlive the main container are killed by the sidecar restart and unsaved work is lost (the Risks bullet on lost sessions is incomplete); mention in CHANGELOG.
- non-blocker: git-clone README "Bootstrap state protocol" and the `koolna_controller.go` probe comment go stale; update both.
- question: which `/proc` path is checked (answered: `$PROC_DIR`, contract corrected above).
dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 8, question 1
- note: the first codex run could not read files (sandbox); it was rerun with the documents and code inlined.
- non-blocker: `/tmp/koolna-web-remote-cmd` is written in place, so a concurrent attach can read it empty; write to a temp file and `mv`.
- non-blocker: "restart within 30 s" is steady-state detection only; StartupProbe gating and container restart add time.
- non-blocker: a garbage-pid test passes without the digit check unless `$PROC_DIR/<garbage>` exists (use `self`).
- non-blocker: a user `KOOLNA_DIR` in `envFrom` redirects bootstrap.sh away from the probe's fixed paths; suggest setting it in the koolna container `Env`.
dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 4, question 0
- non-blocker: rollback order: roll back the operator, verify it runs, then restore pins and overrides, then recreate pods (supersedes step 4's order).
- non-blocker: keep the `[ -f "$KOOLNA_PID_FILE" ]` guard before reading (a FIFO would block `cat`).
- non-blocker: require both pid reads to succeed; discard the candidate on a failed `cat`.
- non-blocker: negative tests must not pass when the helper is missing: assert tmux call order and status; supply garbage first, then a valid pid.
- question: what rolls out the operator? An unchanged `:latest` tag does not change the Deployment; verify the running image digest (deferred item).
dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 4, question 1
