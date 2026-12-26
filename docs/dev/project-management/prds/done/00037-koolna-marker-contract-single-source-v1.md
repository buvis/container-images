---
catchup: force
---

# Single-source the koolna bootstrap marker-file contract

## Problem

The `/cache/.koolna/{phase,ready,failed,pid,bootstrap.sh}` protocol is the contract between three images and four codebases, but every path/name is hardcoded independently:

- `apps/koolna-git-clone/bootstrap.sh` (writer: phase/ready/failed/pid)
- `apps/koolna-git-clone/clone.sh` (writer: bootstrap.sh)
- `apps/koolna-session-manager/entrypoint.sh` (reader: pid/ready/phase/failed; `apps/koolna-session-manager/lib.sh` reads them through the variables `READY_MARKER`, `PHASE_FILE` and `FAILED_MARKER` that entrypoint.sh sets)
- `apps/koolna-operator/internal/controller/koolna_controller.go` (in `buildPodSpec`: the `GIT_CONFIG_GLOBAL` value `/cache/.koolna/.gitconfig` and the main-container command `exec /cache/.koolna/bootstrap.sh`) + its tests

Nothing binds the sidecar's reader literals to bootstrap's writer literals, so a rename in one image silently breaks bootstrap across the others. This is the drift risk behind several past bootstrap fixes.

State of the batch branch (checked 2026-12-25):

- PRD 00032 already made the credential HTTP path run in the tests: `tests/shell/lib/credentials.bash` stubs `curl` and the read of the service-account token, `tests/shell/credentials.bats` holds the case "upsert_secret: returns 1 when PATCH, or POST after a 404, gets 503", and no bats file holds a `skip`. The last sentence of `tests/shell/README.md` (it starts with "Some `upsert_secret` tests skip") is false now.
- The code of PRD 00032 is on the branch (the PRD waits in `prds/hold/` with review findings). PRD 00033 is in `prds/hold/` and is not built. This PRD works on the files as they are when it runs. A later PRD that adds a marker path must use the names of this PRD.

## Solution

Establish one canonical definition of the marker protocol and single-source it per codebase: one shell env file, committed as one byte-identical copy per image (`apps/koolna-git-clone/koolna-markers.env` and `apps/koolna-session-manager/koolna-markers.env`) with a bats test that fails when the two copies differ, and one Go const block in a package of its own (used by the pod-spec builder and its tests), plus one protocol doc (extend `apps/koolna-git-clone/README.md`, already the closest thing to canonical). Add bats cases that run bootstrap.sh to its end and then read its markers through the sidecar's copy of the env file and `lib.sh`, so the writer and reader names are proven to agree. Fix the false README sentence.

CI builds each image from its own directory (`context: ./<category>/<container>`, `.github/workflows/test.yaml:141`), so one shared file cannot reach both images without a build-context change; this PRD makes no CI build-context change. bootstrap.sh runs in the main container, which has neither image's file system, so clone.sh copies the env file next to bootstrap.sh on the cache PVC.

## Requirements

### Must have
- The marker names/paths are defined once for shell (one env file, committed as two byte-identical copies, one per image, bound by a bats test) and once for Go (a const block); no script and no Go file hardcodes them independently.
- Bats cases run `apps/koolna-git-clone/bootstrap.sh` to its end (not `BOOTSTRAP_TEST_MODE`) and then read the markers through `apps/koolna-session-manager/koolna-markers.env` and `wait_for_bootstrap` of `apps/koolna-session-manager/lib.sh`, in one shared tmpdir, for a successful and for a failed bootstrap. `entrypoint.sh` cannot run in bats (it needs `nsenter`, `tmux` and `/proc`); the reader side of the test is the env file and `lib.sh`.
- A bats case fails when a script under `apps/koolna-git-clone` or `apps/koolna-session-manager` holds a marker path literal, and a bats case fails when `KoolnaDir` in the Go const block differs from the default of `KOOLNA_DIR` in the env file. Both run in the `shell-tests` CI job with the other bats files.
- `tests/shell/README.md` accurately states what runs in CI.
- The protocol is documented in one place (koolna-git-clone README) and the other sources reference it.

### Nice to have
- None.

## Implementation

### Module: shell marker env
- **Location**: two byte-identical copies, `apps/koolna-git-clone/koolna-markers.env` and `apps/koolna-session-manager/koolna-markers.env`; their consumers `apps/koolna-git-clone/Dockerfile`, `apps/koolna-git-clone/clone.sh`, `apps/koolna-git-clone/bootstrap.sh`, `apps/koolna-session-manager/Dockerfile`, `apps/koolna-session-manager/entrypoint.sh`; the bats file `tests/shell/bootstrap.bats` (three cases need the env file beside their `run.sh`).
- **Responsibility**: define the names once. The file holds one comment line that points to the protocol section of `apps/koolna-git-clone/README.md`, then exactly these six assignments: `KOOLNA_DIR="${KOOLNA_DIR:-/cache/.koolna}"` (the default form lets the bats tests override it), `READY_MARKER="$KOOLNA_DIR/ready"`, `PHASE_FILE="$KOOLNA_DIR/phase"`, `FAILED_MARKER="$KOOLNA_DIR/failed"`, `PID_FILE="$KOOLNA_DIR/pid"`, `BOOTSTRAP_SH="$KOOLNA_DIR/bootstrap.sh"`. `READY_MARKER`, `PHASE_FILE` and `FAILED_MARKER` are the names `lib.sh` reads today. Each Dockerfile copies its image's copy to `/koolna-markers.env`. clone.sh sources `/koolna-markers.env` and copies it to `$KOOLNA_DIR/koolna-markers.env`, next to bootstrap.sh. bootstrap.sh sources the file next to itself (`$(dirname "$0")/koolna-markers.env`), which also works when a bats case runs `sh apps/koolna-git-clone/bootstrap.sh`. entrypoint.sh sources `/koolna-markers.env` as its first step, before the PID wait and before `/lib.sh`; lib.sh keeps reading the variables from its caller.
- **Exports**: the env variables.
- New symbols: `BOOTSTRAP_SH`

### Module: Go marker constants
- **Location**: `apps/koolna-operator/internal/markers/markers.go` (a new package `markers` that imports nothing, so `internal/controller` today and the `internal/podspec` package of PRD 00038 can both import it); the consumers `apps/koolna-operator/internal/controller/koolna_controller.go`, `apps/koolna-operator/internal/controller/podspec_test.go` and `apps/koolna-operator/internal/controller/koolna_controller_test.go`.
- **Responsibility**: define the paths the pod spec uses: `KoolnaDir = "/cache/.koolna"`, `BootstrapScript = KoolnaDir + "/bootstrap.sh"`, `GitConfig = KoolnaDir + "/.gitconfig"`. A comment points to the protocol section of `apps/koolna-git-clone/README.md`.
- **Exports**: the three consts.
- New symbols: `KoolnaDir`, `BootstrapScript`, `GitConfig`

### Module: cross-image contract test
- **Location**: `tests/shell/markers_contract.bats`, `tests/shell/lib/common.bash`, `tests/shell/README.md`, `apps/koolna-git-clone/README.md`
- **Responsibility**: prove writer/reader agreement end-to-end; prove the two env-file copies are identical; bind the Go const block to the env file; catch a new literal.
- **Exports**: `tests/shell/markers_contract.bats`; the helpers `stub_installer` and `run_full_bootstrap` in `tests/shell/lib/common.bash` (moved from `tests/shell/bootstrap.bats`, unchanged); corrected `tests/shell/README.md`.

### Dependencies
- shell marker env: No dependencies (foundation).
- Go marker constants: No dependencies; independent of the shell env.
- cross-image contract test: Depends on [shell marker env, Go marker constants].

## Tasks

### Phase 0: Foundation
- [ ] Create `apps/koolna-git-clone/koolna-markers.env` and a byte-identical `apps/koolna-session-manager/koolna-markers.env` with the content given in the module block. Add `COPY koolna-markers.env /koolna-markers.env` to `apps/koolna-git-clone/Dockerfile` and `apps/koolna-session-manager/Dockerfile`. clone.sh sources `/koolna-markers.env` and copies it to `$KOOLNA_DIR/koolna-markers.env`; bootstrap.sh sources `$(dirname "$0")/koolna-markers.env`; entrypoint.sh sources `/koolna-markers.env` first. Replace the old names and assignments: `READY`, `PHASE`, `FAILED` and the `KOOLNA_DIR=` and `PID_FILE=` assignments in bootstrap.sh; `KOOLNA_PID_FILE`, the `KOOLNA_DIR=`, `READY_MARKER=`, `PHASE_FILE=` and `FAILED_MARKER=` assignments and the `/cache/.koolna/ssh` literal (it becomes `$KOOLNA_DIR/ssh`) in entrypoint.sh; `BOOTSTRAP` and the `KOOLNA_DIR=` assignment in clone.sh. Paths that are not markers (`.gitconfig`, `.git-credentials`, `ssh`) stay derived from `$KOOLNA_DIR` in their script. In `tests/shell/bootstrap.bats`, the three cases that source bootstrap.sh from a generated `run.sh` copy `apps/koolna-git-clone/koolna-markers.env` next to that `run.sh` first (there `$0` is `run.sh`) - Acceptance: `rg -n '^[^#]*/cache/\.koolna' apps/koolna-git-clone apps/koolna-session-manager -g '*.sh'` returns nothing (only the two env files, which are not `*.sh`, hold the path); `rg -n '^[^#]*KOOLNA_DIR/(ready|failed|phase|pid|bootstrap\.sh)' apps/koolna-git-clone apps/koolna-session-manager -g '*.sh'` returns nothing; `cmp apps/koolna-git-clone/koolna-markers.env apps/koolna-session-manager/koolna-markers.env` exits 0; `bats tests/shell/bootstrap.bats tests/shell/wait_for_bootstrap.bats` passes.
- [ ] Add `tests/shell/markers_contract.bats` with the case "koolna-markers.env copies are identical": it runs `cmp` on the two copies (no deps) - Acceptance: the case passes on identical copies; with one byte changed in `apps/koolna-session-manager/koolna-markers.env` it fails (change reverted after the check).
- [ ] Add `apps/koolna-operator/internal/markers/markers.go` with `KoolnaDir`, `BootstrapScript` and `GitConfig`. In `buildPodSpec`, build the `GIT_CONFIG_GLOBAL` value and the `exec` command of the main container from them; in `apps/koolna-operator/internal/controller/podspec_test.go` and `apps/koolna-operator/internal/controller/koolna_controller_test.go`, the assertions on those two values use the consts. Add to `tests/shell/markers_contract.bats` the case "markers.go agrees with koolna-markers.env": it reads the string literal of `KoolnaDir` from `markers.go` and the default of `KOOLNA_DIR` from the env file with `sed`, and compares them - Acceptance: `rg -n '"[^"]*/cache/\.koolna' apps/koolna-operator -g '*.go'` shows only lines of `apps/koolna-operator/internal/markers/markers.go`; `go build ./...` passes in `apps/koolna-operator`; the new bats case passes, and fails with `KoolnaDir` changed to `/cache/.koolna2` (change reverted after the check).

### Phase 1: Core
- [ ] Move `stub_installer` and `run_full_bootstrap` from `tests/shell/bootstrap.bats` to `tests/shell/lib/common.bash`, unchanged. Add two cases to `tests/shell/markers_contract.bats`. "writer and reader agree on a successful bootstrap": with an isolated `KOOLNA_DIR`, run bootstrap.sh to its end with the installer stub of the existing case "bootstrap.sh: reaches Ready when the installer puts a working mise on PATH"; then run a new `sh` that has the same `KOOLNA_DIR`, sources `apps/koolna-session-manager/koolna-markers.env` and `apps/koolna-session-manager/lib.sh`, defines `set_bootstrap_step` to record its argument, asserts `[ -f "$READY_MARKER" ]` first (so a name mismatch fails at once and cannot make `wait_for_bootstrap` poll without end), and then asserts that `wait_for_bootstrap` returns 0 and that `$PID_FILE` holds a number. "writer and reader agree on a failed bootstrap": the installer stub outputs nothing; the reader shell asserts `[ -f "$FAILED_MARKER" ]` first, then that `wait_for_bootstrap` returns 1 and prints `bootstrap failed: Failed: mise install (exit 1)`. Add the case "no script holds a marker path literal": it runs the two searches of the Phase 0 acceptance with `grep -rnE` (no `rg` on the CI runner) and fails on a match (depends on: Phase 0) - Acceptance: the three cases pass; with the file name `ready` changed to another name in `apps/koolna-session-manager/koolna-markers.env` only, the successful-bootstrap case fails (change reverted after the check); `bats tests/shell/bootstrap.bats` still passes after the move.

### Phase 2: Integration
- [ ] In `tests/shell/README.md`, delete the last sentence (it starts with "Some `upsert_secret` tests skip") and add a row for `tests/shell/markers_contract.bats` to the Layout table. In `apps/koolna-git-clone/README.md`, document the protocol in the section that describes the bootstrap state: the six names, who writes and who reads each, and that the two env files and `markers.go` are the only places that hold the paths. This PRD changes no behavior that a user sees, so it adds no CHANGELOG entry (depends on: Phase 1) - Acceptance: `rg -n 'tests skip' tests/shell/README.md` returns nothing; `rg -n markers_contract tests/shell/README.md` matches; `rg -n 'koolna-markers.env' apps/koolna-git-clone/README.md` matches; `rg -n 'apps/koolna-git-clone/README.md' apps/koolna-git-clone/koolna-markers.env apps/koolna-operator/internal/markers/markers.go` matches in both files; `bats tests/shell/` passes and reports no skipped test; `make test` passes in `apps/koolna-operator`.

## Success Criteria

- Renaming a marker needs an edit of the two env-file copies (kept identical by a test) and, for a path the pod spec uses, of `markers.go`; the contract cases catch a change on one side only.
- `rg -n '^[^#]*/cache/\.koolna' apps/koolna-git-clone apps/koolna-session-manager -g '*.sh'` returns nothing, and `rg -n '"[^"]*/cache/\.koolna' apps/koolna-operator -g '*.go'` shows only `markers.go`.
- `bats tests/shell/` reports no skipped test, and `tests/shell/README.md` says nothing else.
