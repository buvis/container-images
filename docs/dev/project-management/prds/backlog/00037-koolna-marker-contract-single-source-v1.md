---
catchup: force
---

# Single-source the koolna bootstrap marker-file contract

## Problem

The `/cache/.koolna/{phase,ready,failed,pid,bootstrap.sh}` protocol is the contract between three images and four codebases, but every path/name is hardcoded independently:

- `apps/koolna-git-clone/bootstrap.sh` (writer: phase/ready/failed/pid)
- `apps/koolna-git-clone/clone.sh` (writer: bootstrap.sh)
- `apps/koolna-session-manager/entrypoint.sh` + `lib.sh` (reader: pid/ready/phase)
- `apps/koolna-operator/internal/controller/koolna_controller.go` (mount paths `:798,876`) + its tests

Nothing binds the sidecar's reader literals to bootstrap's writer literals, so a rename in one image silently breaks bootstrap across the others. Worse, the sole test of the credential HTTP path (`tests/shell/credentials.bats:123-128`) **skips** `upsert_secret` when the SA token file is absent — which is exactly the case on GitHub ubuntu runners — so `tests/shell/README.md`'s claim that these run in CI is false for that path and the PATCH→404→POST flow has zero executed coverage. This is the drift risk behind several past bootstrap fixes.

## Solution

Establish one canonical definition of the marker protocol and single-source it per codebase: one shell env file, committed as one byte-identical copy per image (`apps/koolna-git-clone/koolna-markers.env` and `apps/koolna-session-manager/koolna-markers.env`) with a bats test that fails when the two copies differ, and one Go const block (used by the controller and its tests), plus one protocol doc (extend `apps/koolna-git-clone/README.md`, already the closest thing to canonical). Add one cross-image end-to-end bats test that drives bootstrap.sh (test mode) and lib.sh against the same tmpdir so the writer and reader literals are proven to agree, and stub the SA-token path so the credential HTTP flow actually executes in CI. Fix the false README sentence.

CI builds each image from its own directory (`context: ./<category>/<container>`, `.github/workflows/test.yaml:141`), so one shared file cannot reach both images without a build-context change; this PRD makes no CI build-context change. bootstrap.sh runs in the main container, which has neither image's file system, so clone.sh copies the env file next to bootstrap.sh on the cache PVC.

This PRD should land **after** the safety fixes in 00032/00033 (which touch the same shell files) and absorb their now-scattered literals into the single source.

## Requirements

### Must have
- The five marker names/paths are defined once for shell (one env file, committed as two byte-identical copies, one per image, bound by a bats test) and once for Go (a const block); no image hardcodes them independently.
- One bats test drives bootstrap.sh (test mode) and session-manager lib.sh/entrypoint.sh against a shared tmpdir, asserting the reader observes exactly what the writer wrote (cross-image contract, not per-script units).
- The credential HTTP path (`upsert_secret` PATCH→404→POST) executes in CI by stubbing the SA token, instead of being skipped.
- `tests/shell/README.md` accurately states what runs in CI.
- The protocol is documented in one place (koolna-git-clone README) and the other sources reference it.

### Nice to have
- A tiny CI check that greps for stray literal `/cache/.koolna/` occurrences outside the single-source files, to catch future drift.

## Implementation

### Module: shell marker env
- **Location**: two byte-identical copies, `apps/koolna-git-clone/koolna-markers.env` and `apps/koolna-session-manager/koolna-markers.env`; their consumers `apps/koolna-git-clone/Dockerfile`, `apps/koolna-git-clone/clone.sh`, `apps/koolna-git-clone/bootstrap.sh`, `apps/koolna-session-manager/Dockerfile`, `apps/koolna-session-manager/entrypoint.sh`; the copy-equality test `tests/shell/markers_contract.bats`.
- **Responsibility**: define `KOOLNA_DIR` (default `${KOOLNA_DIR:-/cache/.koolna}`, so the bats tests can override it), `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`, `PID_FILE`, `BOOTSTRAP_SH` once. `READY_MARKER`, `PHASE_FILE` and `FAILED_MARKER` are the names `lib.sh` reads today (set at `apps/koolna-session-manager/entrypoint.sh:194-196`). Each Dockerfile copies its image's copy to `/koolna-markers.env`. clone.sh sources it and copies it to `$KOOLNA_DIR/koolna-markers.env`, next to bootstrap.sh; bootstrap.sh sources the file next to itself (`$(dirname "$0")/koolna-markers.env`), which also works when the bats tests run it from `apps/koolna-git-clone/`. entrypoint.sh sources `/koolna-markers.env` before it sources `/lib.sh`; lib.sh keeps reading the variables from its caller.
- **Exports**: the env variables.
- New symbols: `BOOTSTRAP_SH`

### Module: Go marker constants
- **Location**: `apps/koolna-operator/internal/controller/` (a `markers.go` const block)
- **Responsibility**: define the same paths for the controller + tests.
- **Exports**: exported consts used at `:798,876`.

### Module: cross-image contract test
- **Location**: `tests/shell/`
- **Responsibility**: prove writer/reader agreement end-to-end; prove the two env-file copies are identical; execute the credential HTTP path in CI.
- **Exports**: a new `.bats` file for the writer/reader contract; `tests/shell/markers_contract.bats` (copy equality); updated `credentials.bats`; corrected `README.md`.

### Dependencies
- shell marker env: No dependencies (foundation).
- Go marker constants: No dependencies; independent of the shell env.
- cross-image contract test: Depends on [shell marker env, Go marker constants].

## Tasks

### Phase 0: Foundation
- [ ] Create `apps/koolna-git-clone/koolna-markers.env` and a byte-identical `apps/koolna-session-manager/koolna-markers.env` that set `KOOLNA_DIR`, `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`, `PID_FILE`, `BOOTSTRAP_SH`. Add `COPY koolna-markers.env /koolna-markers.env` to `apps/koolna-git-clone/Dockerfile` and `apps/koolna-session-manager/Dockerfile`. clone.sh sources `/koolna-markers.env` and copies it to `$KOOLNA_DIR/koolna-markers.env`; bootstrap.sh sources the copy next to itself; entrypoint.sh sources `/koolna-markers.env` before `/lib.sh`. Rename the old names (`READY`, `PHASE`, `FAILED` in bootstrap.sh, `KOOLNA_PID_FILE` in entrypoint.sh, `BOOTSTRAP` in clone.sh) to the env-file names and remove the duplicated literals (absorbing any introduced by 00032/00033) - Acceptance: `rg -n '^[^#]*/cache/\.koolna' apps/koolna-git-clone apps/koolna-session-manager -g '*.sh'` returns nothing (only the two env files, which are not `*.sh`, hold the path); `cmp apps/koolna-git-clone/koolna-markers.env apps/koolna-session-manager/koolna-markers.env` exits 0; the existing bats files in `tests/shell/` pass.
- [ ] Add `tests/shell/markers_contract.bats` with the case "koolna-markers.env copies are identical": it runs `cmp` on the two copies (no deps) - Acceptance: the case passes on identical copies; with one byte changed in `apps/koolna-session-manager/koolna-markers.env` it fails (change reverted after the check).
- [ ] Add the Go const block and use it at `apps/koolna-operator/internal/controller/koolna_controller.go:798,876` and in the tests - Acceptance: the controller and tests reference the consts, not string literals.

### Phase 1: Core
- [ ] Add the cross-image bats test driving bootstrap.sh (test mode) + lib.sh against a shared tmpdir (depends on: Phase 0) - Acceptance: the test fails if a marker name is changed in only one source, passes when consistent.
- [ ] Stub the SA-token path so `credentials.bats` exercises `upsert_secret` PATCH→404→POST in CI instead of skipping (depends on: Phase 0) - Acceptance: the previously-skipped assertion runs and passes on an ubuntu runner.

### Phase 2: Integration
- [ ] Fix the `tests/shell/README.md` CI claim; document the protocol canonically in koolna-git-clone README; optional stray-literal grep check (depends on: Phase 1) - Acceptance: README accurate; `shell-tests` job green with the new coverage.

## Success Criteria

- Renaming a marker requires editing exactly one shell file and one Go file; the contract test catches any single-sided change.
- The credential HTTP path is actually executed in CI.
- No image hardcodes marker paths independently; the protocol has one documented home.
