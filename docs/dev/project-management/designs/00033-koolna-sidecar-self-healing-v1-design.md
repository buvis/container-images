# Design: koolna sidecar self-healing on main-container restart

Regenerated 2026-12-26. It replaces the 2026-12-25 design, which had a strict probe and file paths from before PRDs 00037 and 00038.

## Architecture fit

- `apps/koolna-git-clone/clone.sh` (init container) runs before the main container and the sidecar at each pod start. It owns the pod-start reset of the marker files.
- `apps/koolna-git-clone/bootstrap.sh` (PID 1 of the main container's command) is unchanged. It clears ready, failed and phase, then writes the PID at each main-container start.
- `apps/koolna-session-manager/lib.sh` holds testable functions; `entrypoint.sh` calls them.
- `apps/koolna-operator/internal/podspec/podspec.go` declares the probes. `internal/markers/markers.go` is the only Go source of marker paths.
- Marker paths come from `koolna-markers.env` (PRD 00037). `tests/shell/markers_contract.bats` forbids a marker path literal, the name `KOOLNA_PID_FILE` and an assignment of a contract name in any script. `TARGET_PID_FILE` is allowed: the check requires a non-word character before `PID_FILE`.

## Module placement

New files: `tests/shell/target_pid.bats`, `tests/shell/web_remote_session.bats`. All other changes are edits.

| File | Change |
|------|--------|
| `apps/koolna-git-clone/clone.sh` | one `rm -f` line after `mkdir -p "$KOOLNA_DIR"` |
| `apps/koolna-session-manager/lib.sh` | add `wait_for_target_pid`, `create_web_remote_session` |
| `apps/koolna-session-manager/entrypoint.sh` | source `lib.sh` earlier; replace the PID loop and the `new-session` line |
| `apps/koolna-operator/internal/markers/markers.go` | add `PidFile` |
| `apps/koolna-operator/internal/podspec/podspec.go` | add `LivenessProbe` to `session-manager`; update the probe comment |
| `apps/koolna-operator/internal/podspec/podspec_test.go` | add `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` |
| `tests/shell/markers_contract.bats` | marker-clear case; `PidFile` in the case "markers.go agrees with koolna-markers.env" |
| `tests/shell/README.md`, `apps/koolna-git-clone/README.md` | docs |
| `apps/{koolna-git-clone,koolna-session-manager,koolna-operator}/CHANGELOG.md` | one bullet each in the existing `### Fixed` block of `[Unreleased]` |

## Interfaces & contracts

### `apps/koolna-git-clone/clone.sh`

The line directly after `mkdir -p "$KOOLNA_DIR"`:

```sh
rm -f "$READY_MARKER" "$FAILED_MARKER" "$PHASE_FILE" "$PID_FILE"
```

A one-line comment above `rm` may say why (the cache PVC survives pod recreation). `bootstrap.sh` does not change.

### `apps/koolna-session-manager/lib.sh`: `wait_for_target_pid`

No arguments. Call it directly, never in `$(...)`, because it sets `TARGET_PID`.

- Variables: `PID_FILE` (required), `TARGET_PID_FILE` (default `/tmp/koolna-target-pid`), `PROC_DIR` (default `/proc`), `PID_WAIT_ATTEMPTS` (default `60`), `POLL_INTERVAL` (default `1`).
- Each attempt, in order; a failed step ends the attempt:
  1. `[ -f "$PID_FILE" ]`.
  2. Read the value with `cat`; a non-zero status rejects the attempt.
  3. Reject an empty value and a value that matches `*[!0-9]*`.
  4. `[ -d "$PROC_DIR/<value>" ]`.
  5. Read the file again with `cat`; require status 0 and the same value.
- Success: set `TARGET_PID`, write `printf '%s\n' "$TARGET_PID"` to `TARGET_PID_FILE`, return 0. A failed write returns 1.
- It sleeps `POLL_INTERVAL` between attempts, not before the first one.
- After `PID_WAIT_ATTEMPTS` attempts: print one line `timeout: no live koolna PID in <PID_FILE> after <n> attempts (last value: '<value>')`, return 1, write no target file.
- Each status is checked explicitly (a `||` caller disables errexit inside the function).

### `apps/koolna-session-manager/lib.sh`: `create_web_remote_session`

```sh
# create_web_remote_session <command> <tmux config path>
create_web_remote_session() {
  if tmux -f "$2" new-session -d -s web-remote "$1"; then
    return 0
  fi
  # A concurrent koolna-attach can create the session first, from a server
  # that started without our config.
  tmux has-session -t web-remote || return 1
  tmux source-file "$2" || echo "tmux config reload failed rc=$?"
  return 0
}
```

The stderr of `new-session` stays visible: when both commands fail, it is the only cause in the log.

### `apps/koolna-session-manager/entrypoint.sh`

Order of the start of the file:

1. `set -eu`, `unset KOOLNA_DIR`, `. /koolna-markers.env` (unchanged, pinned as the first three code lines).
2. `. /lib.sh` with its comment, moved here from its place before `set_bootstrap_step`. The comment must stay true at the new place.
3. The comment about the PID file and the `echo` line that prints `$PID_FILE` (kept).
4. These lines replace the loop (`i=0` to `done`):

```sh
TARGET_PID_FILE=/tmp/koolna-target-pid
PROC_DIR=/proc
PID_WAIT_ATTEMPTS=60
POLL_INTERVAL=1
wait_for_target_pid || exit 1
```

5. `echo "found koolna main container process at PID $TARGET_PID"` (kept).

The assignments override values from an env Secret (`envFrom`). `POLL_INTERVAL` also feeds `wait_for_bootstrap`; 1 is its default there. The EXIT trap is not installed yet at this point, as today.

The `new-session` line becomes:

```sh
create_web_remote_session "$NSENTER_CMD" /tmp/tmux.conf
```

It is a bare call: under `set -e` a return of 1 stops the entrypoint and the EXIT trap reports it.

The `printf` that writes `/tmp/koolna-web-remote-cmd` moves, with its comment, to the line directly after this call. Until that file exists, `koolna-attach` exits 1 with `missing; cannot recreate session` and cannot start the tmux server. This matters because the process that starts the server gives it its environment: `koolna-attach` runs by pod exec with the sidecar's default `HOME` and `PATH`, not the detected ones, and `source-file` does not repair that. The move also leaves almost no window for a read of a half-written command file: an attach would have to check `has-session` before the session exists and read the file during the write, and its `new-session` then fails as a duplicate. The comment says why the order matters. The fallback in `create_web_remote_session` stays, as the PRD specifies, for a session from any other process.

The `codepoint-widths` and `rm -f /tmp/tmux.conf` lines after it do not change.

### `apps/koolna-operator/internal/markers/markers.go`

```go
PidFile         = KoolnaDir + "/pid"
```

### `apps/koolna-operator/internal/podspec/podspec.go`

On the `session-manager` container, after `ReadinessProbe`:

```go
LivenessProbe: &corev1.Probe{
	ProbeHandler: corev1.ProbeHandler{
		Exec: &corev1.ExecAction{
			Command: []string{"sh", "-c", `p=$(cat /tmp/koolna-target-pid 2>/dev/null) || exit 0; [ -d "/proc/$p" ] && [ "$p" = "$(cat ` + markers.PidFile + `)" ]`},
		},
	},
	InitialDelaySeconds: 60,
	PeriodSeconds:       10,
	FailureThreshold:    3,
	TimeoutSeconds:      5,
},
```

The resulting script is exactly:

```
p=$(cat /tmp/koolna-target-pid 2>/dev/null) || exit 0; [ -d "/proc/$p" ] && [ "$p" = "$(cat /cache/.koolna/pid)" ]
```

The comment above `StartupProbe` says: startup and readiness check the sentinel file; liveness checks that the recorded PID is still the main container; an absent PID record passes, because an older sidecar image never writes it. `StartupProbe` and `ReadinessProbe` do not change. No API type changes, so no generated file changes.

### CHANGELOG bullets (one line each, `### Fixed` in `[Unreleased]`)

- git-clone: stale bootstrap markers, the PID included, are removed at each pod start, so a recreated pod never uses a PID from an earlier pod.
- session-manager: the sidecar accepts only a live numeric PID and records it for the operator's liveness probe; a concurrent terminal attach no longer stops the sidecar.
- operator: the sidecar restarts when the main container restarts, so the terminal recovers without a pod delete. The bullet also says: a sidecar image older than this change is not restarted by the probe; a running environment gets the probe at its next recreate; a sidecar restart ends its open tmux sessions.

## Data flow

1. Pod start: `clone.sh` removes the four markers.
2. Main container: `bootstrap.sh` removes three markers and writes its PID.
3. Sidecar: `wait_for_target_pid` validates the PID and writes `/tmp/koolna-target-pid`. The sidecar waits for ready, creates the session, then touches `/tmp/koolna-ready`.
4. The startup probe passes; the kubelet starts the liveness probe.
5. Main-container restart: `bootstrap.sh` writes a new PID. The probe fails three times and the kubelet restarts the sidecar with a new container file system. Step 3 runs again.

## Reuse inventory

- `apps/koolna-session-manager/lib.sh` `wait_for_bootstrap`: the shape for a polling function with `POLL_INTERVAL`.
- `apps/koolna-session-manager/koolna-attach.sh:24`: the `new-session || has-session` pattern.
- `tests/shell/lib/common.bash`: `setup_isolated_dirs`, `use_stubs`, `install_stub`.
- `tests/shell/koolna_attach.bats` `install_tmux_stub`: model for the tmux stub. The new stub must find the subcommand anywhere in the arguments, because the first argument here is `-f`.
- `tests/shell/markers_contract.bats`: `relocate`, `line_of`, `assert_line_order`, `code_lines`.
- `apps/koolna-operator/internal/podspec/podspec_test.go`: `minimalKoolna`, `containerByName`.
- PID validation helper: nothing found, greps tried: `rg "TARGET_PID|/proc/|kill -0" apps/koolna-session-manager apps/koolna-git-clone tests/shell`.

## Alternatives considered

1. **Smallest diff: edit the loop and the `new-session` line inline in `entrypoint.sh`.** Same behavior, but bats cannot run that script, so neither fix gets a regression test. Rejected.
2. **Chosen: two functions in `lib.sh` and a kubelet probe.** About 25 more lines; both fixes are testable.
3. **The sidecar watches the PID and exits itself.** No operator change, but it needs a second long-lived loop beside `exec sleep infinity`. The PRD specifies a probe. Rejected.
4. **Strict probe that fails on an absent record.** Each older sidecar image restarts without end. The user decided against it on 2026-12-25.

## Risks & edge cases

- **Version skew:** no combination of old and new images starts a restart loop or is worse than today, but each protection needs its own image. A new operator with an old sidecar passes the probe (no record) and does not heal. An old operator with a new sidecar has no probe. An old git-clone image leaves the stale markers on the PVC, so the stale-PID race stays, whatever the sidecar version; the double read cannot detect a reused PID. Full protection needs all three images. No release order is required, because each step only adds protection. A per-CR `spec.images` pin to an older image stays unprotected.
- **Rollback:** revert any of the three images alone. That removes its protection and breaks nothing else. No persistent state changes format.
- **Observability:** the kubelet records an `Unhealthy` event and the restart count of `session-manager`; the timeout line names the file and the last value.
- **Main container in a crash loop:** the sidecar stops after 60 attempts with exit 1. The kubelet backoff (at most 5 minutes) bounds the restarts.
- **Main container restarts while the sidecar waits for ready:** the sidecar holds a dead PID, then either fails at an `nsenter` or becomes ready and fails liveness. Both end in a restart.
- **PID file during a write:** `echo "$$" >` truncates first. One probe can read an empty value; the threshold of 3 absorbs it. The second read in `wait_for_target_pid` absorbs a partial value.
- **PID reuse:** a dead PID that a new process reuses still differs from the marker after the main container writes its new PID.
- **Session made by another process:** the command file now comes after the session, so `koolna-attach` cannot make it first. If another process does, `source-file` sets the global options, `remain-on-exit` and the `pane-died` hook included, so they apply to the existing session. `default-terminal` applies to new panes only.
- **Open tmux sessions end at a sidecar restart.** They point at a dead process. The CHANGELOG says so.
- **Running environments** get the probe at the next recreate, because the pod hash covers the spec only (PRD 00049).
- **Likely next changes:** PRD 00057 edits pod replacement in `converge.go`; Renovate bumps the sidecar digest in the `koolna-images` ConfigMap; more tmux settings. This design blocks none of them.

## Test strategy outline

- `target_pid.bats` sources `lib.sh` under `set -eu` with temporary `PID_FILE`, `TARGET_PID_FILE`, `PROC_DIR`, `POLL_INTERVAL=0`, `PID_WAIT_ATTEMPTS=3`. Rejected: an empty file, `self` with a directory `self`, a PID without a directory (status 1, no target file, one line that starts with `timeout:`). Accepted: a live PID (status 0, target file and `TARGET_PID` hold it). A `cat` stub changes the value between the two reads: with `PID_WAIT_ATTEMPTS=1` it is rejected. A static case checks each assignment before the call in `entrypoint.sh`.
- `web_remote_session.bats`: a tmux stub logs its arguments. Three behavior cases from the PRD, `source-file` failure included, and static cases: the call exists, no `tmux` line holds `new-session` in `entrypoint.sh`, and the write of `/tmp/koolna-web-remote-cmd` comes after the call.
- `markers_contract.bats`: the four markers exist before `clone.sh` runs and are gone after it; the `PidFile` suffix equals the env file's.
- Go: exact command, four values, and four runs of the script with replaced paths (absent record, live and equal, no directory, different from the marker).
- Each new test fails on the old code.

## Review log

- blocker (fixed): a session adopted from `koolna-attach` had the wrong HOME and PATH. The command file is now written after the session.
- non-blocker: the sidecar's own restart can hide the main container's `OOMKilled` reason in the `Bootstrapped` condition while the pod is not Running (`internal/status/abnormal_termination.go:DetectAbnormalTermination`).
- non-blocker: three probe timeouts under CPU throttling (sidecar limit 500m) would restart a healthy sidecar and end live sessions. Not measured.
- non-blocker: `POLL_INTERVAL` can still come from an env Secret; add `POLL_INTERVAL=1` to the assignment block in `entrypoint.sh`.
- non-blocker: `line_of` and `assert_line_order` live in `markers_contract.bats`, so the new files need a local check. Behavior cases must run in `sh -c 'set -eu; . lib.sh; ...'`, because bats `run` on a function suppresses errexit.
- non-blocker: the `lib.sh` header says NSENTER_USER, NSENTER_ROOT, KOOLNA_UID and KOOLNA_GID must be set when `entrypoint.sh` sources it; after the move they are needed only at call time.
- non-blocker: CHANGELOG bullets need the prefixes `**koolna-git-clone**:`, `**koolna-session-manager**:`, `**koolna-operator**:`.
dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 6, question 0
- cardinal-sin (rejected, out of scope): `clone.sh` stores the git token on the cache PVC. It predates this PRD, the PRD keeps the credentials on purpose (Risks: "the git credentials ... stay"), and this design does not touch it.
- blocker (fixed): the version-skew and rollback bullets claimed more than an old git-clone image gives.
- non-blocker (fixed in the contract, raised twice): `POLL_INTERVAL=1` joins the assignment block.
- non-blocker (text corrected): the command-file write is not atomic; a duplicate-session failure contains the effect.
- non-blocker: `new-session` that succeeds on a server started by another process does not load the config. No such process exists in the image.
- non-blocker: the probe also passes for an unreadable record, and for an empty record with an empty marker. The sidecar exits when the record write fails, so neither lasts.
- non-blocker: add PID test cases for an absent PID file, a failed `cat` that printed digits and an unwritable target file; call the function as `wait_for_target_pid || exit 1` in `sh -c 'set -eu'`; export `PID_FILE`, because `setup_isolated_dirs` does not.
- non-blocker: an adopted session can end between `has-session` and `source-file`. The PRD fixes the non-fatal reload.
dispatch 2 (codex): cardinal-sin 1, blocker 1, non-blocker 6, question 0
dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 0, question 0
