# Design: single-source the koolna bootstrap marker contract

## Architecture fit

Three koolna units share the protocol: `apps/koolna-git-clone` (clone.sh installs bootstrap.sh; bootstrap.sh writes the markers), `apps/koolna-session-manager` (entrypoint.sh and lib.sh read them) and `apps/koolna-operator` (pod spec names `bootstrap.sh` and `.gitconfig`). Each image builds from its own directory, so shell has one env file per image (byte-identical, test-bound) and Go has one leaf package. No runtime behavior, path or CI build context changes.

## Module placement

New files:
- `apps/koolna-git-clone/koolna-markers.env`
- `apps/koolna-session-manager/koolna-markers.env` (byte-identical)
- `apps/koolna-operator/internal/markers/markers.go`
- `tests/shell/markers_contract.bats`

Edits:
- `apps/koolna-git-clone/{Dockerfile,clone.sh,bootstrap.sh,README.md}`
- `apps/koolna-session-manager/{Dockerfile,entrypoint.sh}` (`lib.sh` code unchanged)
- `apps/koolna-operator/internal/controller/{koolna_controller.go,podspec_test.go,koolna_controller_test.go}`
- `tests/shell/{bootstrap.bats,lib/common.bash,README.md}`

## Interfaces & contracts

`koolna-markers.env`, exact content:

```sh
# Koolna bootstrap markers: see the protocol section of apps/koolna-git-clone/README.md.
KOOLNA_DIR="${KOOLNA_DIR:-/cache/.koolna}"
READY_MARKER="$KOOLNA_DIR/ready"
PHASE_FILE="$KOOLNA_DIR/phase"
FAILED_MARKER="$KOOLNA_DIR/failed"
PID_FILE="$KOOLNA_DIR/pid"
BOOTSTRAP_SH="$KOOLNA_DIR/bootstrap.sh"
```

Dockerfiles (both): `COPY koolna-markers.env /koolna-markers.env`.

clone.sh: after `set -eu`, `unset KOOLNA_DIR` then `. /koolna-markers.env` (production paths stay fixed; only bootstrap.sh honors an inherited override, as today); delete `KOOLNA_DIR=` and `BOOTSTRAP=`; after `mkdir -p "$KOOLNA_DIR"` as before, at the bootstrap install step:
```sh
cp /koolna-markers.env "$KOOLNA_DIR/koolna-markers.env"
cp /bootstrap.sh "$BOOTSTRAP_SH"
chmod 0755 "$BOOTSTRAP_SH"
```
The env file is copied first, so a bootstrap.sh that needs it never exists without it. `CRED` and `GC` stay derived from `$KOOLNA_DIR`.

bootstrap.sh: `. "$(dirname "$0")/koolna-markers.env"` replaces the `KOOLNA_DIR=`, `READY=`, `PHASE=`, `FAILED=`, `PID_FILE=` lines; uses become `$READY_MARKER`, `$PHASE_FILE`, `$FAILED_MARKER`, `$PID_FILE`. The `phase()` function keeps its name. The header protocol comment shrinks to a pointer to the README section.

entrypoint.sh: `unset KOOLNA_DIR` and then `. /koolna-markers.env` are the first commands after `set -eu` (before the PID wait and `. /lib.sh`). `KOOLNA_PID_FILE` becomes `PID_FILE` (assignment deleted); delete `KOOLNA_DIR=`, `READY_MARKER=`, `PHASE_FILE=`, `FAILED_MARKER=`; `SSH_HOST_KEY_DIR="$KOOLNA_DIR/ssh"`; `KOOLNA_GC="$KOOLNA_DIR/.gitconfig"` stays.

`markers.go`:
```go
// Package markers holds the koolna bootstrap paths the pod spec uses.
// Protocol: see apps/koolna-git-clone/README.md.
package markers

const (
	KoolnaDir       = "/cache/.koolna"
	BootstrapScript = KoolnaDir + "/bootstrap.sh"
	GitConfig       = KoolnaDir + "/.gitconfig"
)
```
The package imports nothing. In `buildPodSpec`: `Value: markers.GitConfig` and `Command: []string{"sh", "-c", "exec " + markers.BootstrapScript}`. Test assertions on those two values use the consts. Test description and failure-message strings that quote the path (the `It(...)` title near koolna_controller_test.go:1515, the `t.Errorf` near podspec_test.go:98) are reworded to use no literal, so `rg -n '"[^"]*/cache/\.koolna' apps/koolna-operator -g '*.go'` shows only markers.go.

`setup_isolated_dirs` in common.bash stops hardcoding the names: after exporting `KOOLNA_DIR` it sources `apps/koolna-git-clone/koolna-markers.env` and exports `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`. `bootstrap.bats` uses `$PID_FILE` for the pid file.

README section: replace the "three files" text with rows for all six names with writer and reader columns, move the header-comment detail (session-manager waits for `ready` before tmux and `/tmp/koolna-ready`) into it, and say `KOOLNA_DIR` is a test override that must not be set in an env Secret.

`tests/shell/lib/common.bash` also gains `stub_installer` and `run_full_bootstrap`, moved unchanged. `run_full_bootstrap` reads `$BOOTSTRAP`, so every bats file that calls it sets `BOOTSTRAP="$REPO_ROOT/apps/koolna-git-clone/bootstrap.sh"`.

`tests/shell/markers_contract.bats`, case names:
- `koolna-markers.env copies are identical` (`cmp`)
- `markers.go agrees with koolna-markers.env` (`sed` extracts `KoolnaDir` and the env default of `KOOLNA_DIR`, and the quoted suffix of `BootstrapScript` and the suffix of `BOOTSTRAP_SH`; assert each of the four is non-empty, then both pairs equal; also extract the suffix of `GitConfig` and assert it is non-empty and that both clone.sh and entrypoint.sh hold `$KOOLNA_DIR/<suffix>`)
- `writer and reader agree on a successful bootstrap`
- `writer and reader agree on a failed bootstrap`
- `no script holds a marker path literal`
- `both images ship and load the env file` (static `grep`: the `COPY koolna-markers.env /koolna-markers.env` line in both Dockerfiles; the `. /koolna-markers.env` line in clone.sh and entrypoint.sh, each preceded by `unset KOOLNA_DIR`; in clone.sh the env-file `cp` line comes before the bootstrap.sh `cp` line)

The last case runs `grep -rnE --include='*.sh'` over the two app directories for `^[^#]*/cache/\.koolna` and `^[^#]*KOOLNA_DIR\}?/(ready|failed|phase|pid|bootstrap\.sh)` (also catches `${KOOLNA_DIR}/ready`). It asserts grep status 1, so a grep error does not pass.

The file sets `export BATS_TEST_TIMEOUT=60` at top level, so a reader that polls a wrong path fails instead of hanging.

The two agreement cases run the reader in a fresh `sh` with `set -eu`, the same `KOOLNA_DIR`, and `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`, `PID_FILE` unset (`env -u`), because `setup_isolated_dirs` exports them and an inherited value would hide a missing assignment in the env file. It sources the session-manager env file and lib.sh, defines `set_bootstrap_step`, asserts the terminal marker file exists before calling `wait_for_bootstrap` (no endless poll), then asserts the return code (0, or 1 with `bootstrap failed: Failed: mise install (exit 1)`). The success case also asserts `$PID_FILE` holds a number.

## Data flow

clone.sh (init container) writes `koolna-markers.env` and `bootstrap.sh` to the cache PVC. bootstrap.sh (main container) sources the sibling env file and writes pid, phase, then ready or failed. entrypoint.sh (sidecar) sources its image's env file, waits on pid, then `wait_for_bootstrap` reads ready, phase and failed. The operator pod spec starts `markers.BootstrapScript`.

## Reuse inventory

- `tests/shell/lib/common.bash` `setup_isolated_dirs`, `use_stubs`, `install_stub`, `teardown_isolated_dirs`: use as is.
- `tests/shell/bootstrap.bats` `stub_installer`, `run_full_bootstrap`: move to common.bash.
- `apps/koolna-session-manager/lib.sh` `wait_for_bootstrap`: the real reader, already reads the variables from its caller.
- Existing shared marker definition in shell or Go: nothing found, greps tried: `cache/\.koolna|KOOLNA_DIR|PID_FILE|READY|PHASE|FAILED|BOOTSTRAP` over apps/koolna-* and tests/shell.

## Alternatives considered

1. Smallest diff: a bats test that greps both images for the same literals, no env file. Rejected: the literals stay duplicated and the PRD requires one definition per codebase.
2. One shared env file with a repo-root build context. Rejected: changes CI build context, which the PRD excludes.
3. Chosen: one env file per image, byte-identical and test-bound, plus a Go leaf package. The extra size buys a single edit point per codebase and an end-to-end writer/reader test.

## Risks & edge cases

- A missing env file makes `.` abort the script under POSIX sh, loudly. clone.sh and the Dockerfiles ship it with the scripts that need it.
- Existing PVCs: the init container rewrites both files on every start, so no migration. A rollback to the old images leaves an unused env file on the PVC.
- The two images release separately; names and paths do not change, so mixed versions agree.
- A `KOOLNA_DIR` set in a container's environment: clone.sh and entrypoint.sh unset it, so their paths stay fixed as today. bootstrap.sh still honors it, as today; `envSecretRef` can reach it, so the README says it is a test override that must not be set in an env Secret.
- bats cases that source bootstrap.sh from a generated `run.sh` must copy the env file next to it (`$0` is run.sh).
- `tests/shell/credentials.bats` extracts the post-bootstrap block of entrypoint.sh by anchors this change does not touch.
- Likely next changes: a new marker (edit both env files; add a Go const only if the pod spec uses it); PRD 00038's `internal/podspec` imports `markers`; PRD 00033 must use these names.

## Test strategy outline

The six bats cases above; existing `bootstrap.bats` and `wait_for_bootstrap.bats` stay green; `go build ./...` and `make test` in the operator. Each new binding case is proven to fail once by a one-sided edit, then reverted. No image build is run locally; CI builds both images.

## Review log
dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 4, question 1
- fixed: BootstrapScript suffix bound to BOOTSTRAP_SH (blocker); delivery case, harness names, override wording, README content adopted.
- non-blocker (open): CLAUDE.md line about duplicated marker names goes stale after this PRD.
dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 3, question 1
- codex could not read files (nested sandbox); it reviewed the design text only.
- fixed: unset KOOLNA_DIR in clone.sh and entrypoint.sh (blocker); GitConfig suffix binding and BATS_TEST_TIMEOUT adopted.
- non-blocker (rejected): assert the v1 names independently; the PRD wants a rename to need only the definitions.
- question (answered): CI runs `bats tests/shell/` (test.yaml shell-tests job).
dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 3, question 0
- non-blocker: the markers.go comparison must match the whole expression (`KoolnaDir + "..."`, `"$KOOLNA_DIR/..."`), not the suffix alone.
- non-blocker: run the writer (bootstrap.sh) with the four marker variables unset too, keeping KOOLNA_DIR.
- non-blocker: Reuse inventory says setup_isolated_dirs is used as is; Interfaces changes it (Interfaces is correct).
