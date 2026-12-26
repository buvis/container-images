---
prd: docs/dev/project-management/prds/wip/00037-koolna-marker-contract-single-source-v1.md
review: 1
date: 2026-12-25
head_sha: c2afbf80ecfe2a79ae2da9fb2cb7ae11d9fe13fe
codex_thread_id: 01a2af30-6293-7281-88bc-03bb8943121d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: f3bb9bb7
  carl: c66ede45
---

# Review: 00037-koolna-marker-contract-single-source-v1

Diff range: `b43472a6e121e1a792bc712d95fa9cc0e719497e..c2afbf80ecfe2a79ae2da9fb2cb7ae11d9fe13fe`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: full, 5 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, these suites are bats and Go). Tautological-shape check: Python only, no test here was checked.

Consolidation: script output, with one sentence added to R2 from Bob's finding (derive the install path and the scan patterns).

Verification-check queue: none (Bob's VERIFY bucket is empty).

Test gate: the bats suite plus the operator unit and envtest suites, the Ginkgo specs included.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [3/3] | 🟡 | The GitConfig binding loop checks only clone.sh and entrypoint.sh, but apps/koolna-git-clone/bootstrap.sh:19 also derives `"$KOOLNA_DIR/.gitconfig"` and overrides the pod's GIT_CONFIG_GLOBAL. A suffix rename that misses bootstrap.sh passes this case while the main container reads the old file. Add `"$git_clone/bootstrap.sh"` to the loop. | tests/shell/markers_contract.bats:229 | 3 | ALICE, BLAKE, BOB |
| R2 | [2/3] | 🟠 | The "copies are identical" case also hardcodes all six assignments, including `/cache/.koolna`, so renaming a marker now needs a third edit in the test. This breaks PRD success criterion 1, and the design review log explicitly rejected asserting the v1 names independently. Delete the `expected` block and its comparison (tests/shell/markers_contract.bats:157-169) and keep the `cmp` and the README-pointer check. The same holds for the other copies of these names in this file: derive the install path in `assert_clone_installs_env_and_bootstrap` and the patterns of the literal scan from the env file, so that a coordinated rename needs no edit of the test. | tests/shell/markers_contract.bats:157 | 2 | ALICE, BOB |
| R3 | [2/3] | ⚪ | The PRD requires this README to state accurately what runs in CI, but the Layout table still omits `renovate.bats` and `koolna_attach.bats`, which `bats tests/shell/` runs. The omission predates this diff. Add the two rows. | tests/shell/README.md:17 | 5 | ALICE, BLAKE |
| R4 | [1/3] | 🟡 | Simplification: the static checks for bootstrap.sh sourcing and the clone.sh `unset` and `cp` order (tests/shell/markers_contract.bats:199-204) duplicate behavior tests. The writer/reader cases fail if bootstrap.sh does not load the env file, and `assert_clone_installs_env_and_bootstrap` fails on a missing `unset` or a wrong copy order. Delete those lines and the then-unused `line_of` and `assert_line_order` helpers (lines 19-36). | tests/shell/markers_contract.bats:199 | 4 | ALICE |
| R5 | [1/3] | 🟡 | The second grep can hide a recursive grep error when other scripts remain readable. Capture the recursive grep output and check its status before filtering comments. | tests/shell/markers_contract.bats:50 | 4 | BOB |
| R6 | [1/3] | 🟡 | The PID check matches the startup log even if the polling loop reads another file. Check the file test and the `cat` command directly. | tests/shell/markers_contract.bats:196 | 4 | BOB |
| R7 | [1/3] | 🟡 | The numeric PID assertion accepts a file containing one numeric line and additional invalid lines. Validate the entire value that `entrypoint.sh` reads. | tests/shell/markers_contract.bats:127 | 4 | BOB |
| R8 | [1/3] | 🟡 | `read_markers` uses `eval` to select between two known variables. Use an explicit `case` to select the terminal marker. | tests/shell/markers_contract.bats:124 | 4 | BOB |
| R9 | [1/3] | ⚪ | The protocol section says clone.sh installs bootstrap.sh but not that it also installs `koolna-markers.env` next to it on the cache PVC. bootstrap.sh cannot start without that file, and in-pod users with write access to the directory are not told about it. Add one sentence. | apps/koolna-git-clone/README.md:38 | 5 | ALICE |
| R10 | [1/3] | ⚪ | The marker-protocol guardrail is now stale: it says names and paths are duplicated across the images and operator tests and that single-sourcing is still pending in PRD 00037. Point it at the two env files, markers.go and the README protocol section. | CLAUDE.md:23 | general | ALICE |
| R11 | [1/3] | ⚪ | tests/shell/README.md:32 says bootstrap.sh takes READY_MARKER, PHASE_FILE and FAILED_MARKER from env vars, but bootstrap.sh:5 sources the env file, which overwrites all three; only KOOLNA_DIR overrides its paths | tests/shell/README.md:32 | 5 | BLAKE |
| R12 | [1/3] | ⚪ | Writer and reader treat an inherited KOOLNA_DIR differently: clone.sh and entrypoint.sh unset it, bootstrap.sh honors it, and the main container gets envFrom Secrets; a Secret that sets it moves the markers and PID file away from the sidecar, which times out after 60s (only a README sentence warns against it) | apps/koolna-git-clone/bootstrap.sh:5 | 1 | BLAKE |
| R13 | [1/3] | ⚪ | A persisted PID can identify a different live process before bootstrap clears stale markers. The ordering comment overstates the guarantee. Changing the existing startup protocol exceeds this PRD's scope. | apps/koolna-git-clone/bootstrap.sh:7 | general | BOB |
| R14 | [1/3] | ⚪ | The existing `buildPodSpec` exceeds the function limit, and the controller and its test exceed the file limit. Splitting them exceeds this marker-only change. | apps/koolna-operator/internal/controller/koolna_controller.go:895 | general | BOB |

## Alice

[ALICE] 🟡 The "copies are identical" case also hardcodes all six assignments, including `/cache/.koolna`, so renaming a marker now needs a third edit in the test. This breaks PRD success criterion 1, and the design review log explicitly rejected asserting the v1 names independently. Delete the `expected` block and its comparison (tests/shell/markers_contract.bats:157-169) and keep the `cmp` and the README-pointer check. | File: tests/shell/markers_contract.bats:157 | Task: 2
[ALICE] 🟡 The GitConfig binding loop checks only clone.sh and entrypoint.sh, but apps/koolna-git-clone/bootstrap.sh:19 also derives `"$KOOLNA_DIR/.gitconfig"` and overrides the pod's GIT_CONFIG_GLOBAL. A suffix rename that misses bootstrap.sh passes this case while the main container reads the old file. Add `"$git_clone/bootstrap.sh"` to the loop. | File: tests/shell/markers_contract.bats:229 | Task: 3
[ALICE] 🟡 Simplification: the static checks for bootstrap.sh sourcing and the clone.sh `unset` and `cp` order (tests/shell/markers_contract.bats:199-204) duplicate behavior tests. The writer/reader cases fail if bootstrap.sh does not load the env file, and `assert_clone_installs_env_and_bootstrap` fails on a missing `unset` or a wrong copy order. Delete those lines and the then-unused `line_of` and `assert_line_order` helpers (lines 19-36). | File: tests/shell/markers_contract.bats:199 | Task: 4
[ALICE] ⚪ The protocol section says clone.sh installs bootstrap.sh but not that it also installs `koolna-markers.env` next to it on the cache PVC. bootstrap.sh cannot start without that file, and in-pod users with write access to the directory are not told about it. Add one sentence. | File: apps/koolna-git-clone/README.md:38 | Task: 5
[ALICE] ⚪ The marker-protocol guardrail is now stale: it says names and paths are duplicated across the images and operator tests and that single-sourcing is still pending in PRD 00037. Point it at the two env files, markers.go and the README protocol section. | File: CLAUDE.md:23 | Task: general
[ALICE] ⚪ The PRD requires this README to state accurately what runs in CI, but the Layout table still omits `renovate.bats` and `koolna_attach.bats`, which `bats tests/shell/` runs. The omission predates this diff. Add the two rows. | File: tests/shell/README.md:17 | Task: 5
R1: pass
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: fail
R10: pass
R11: pass
R12: pass
R13: pass

## Blake

[BLAKE] ⚪ tests/shell/README.md:32 says bootstrap.sh takes READY_MARKER, PHASE_FILE and FAILED_MARKER from env vars, but bootstrap.sh:5 sources the env file, which overwrites all three; only KOOLNA_DIR overrides its paths | File: tests/shell/README.md:32 | Task: 5
[BLAKE] ⚪ The README Layout table omits koolna_attach.bats and renovate.bats, which run in CI through `bats tests/shell/`, although the PRD requires the README to state accurately what runs in CI | File: tests/shell/README.md:17 | Task: 5
[BLAKE] ⚪ Writer and reader treat an inherited KOOLNA_DIR differently: clone.sh and entrypoint.sh unset it, bootstrap.sh honors it, and the main container gets envFrom Secrets; a Secret that sets it moves the markers and PID file away from the sidecar, which times out after 60s (only a README sentence warns against it) | File: apps/koolna-git-clone/bootstrap.sh:5 | Task: 1
[BLAKE] ⚪ The GitConfig agreement check covers only clone.sh and entrypoint.sh, so a changed `.gitconfig` name at bootstrap.sh:19 (the writer side's third copy) passes the contract test | File: tests/shell/markers_contract.bats:229 | Task: 3
B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: pass
B7: pass
B8: pass
B9: pass
B10: pass
B11: pass
B12: pass
B13: pass
B14: pass
B15: pass
B16: pass
B17: pass
B18: pass
B19: pass

## Bob

FIX:
- [BOB] 🟠 The test duplicates all six assignments in `expected`. A coordinated marker rename still fails, contrary to the PRD. Keep `cmp`, remove the duplicate fixture, and derive the installation paths and literal scan from the definitions. | File: tests/shell/markers_contract.bats:157 | Task: 2
- [BOB] 🟡 The GitConfig check omits `bootstrap.sh`, which overwrites `GIT_CONFIG_GLOBAL`. Add it to the script loop so a one-sided change fails. | File: tests/shell/markers_contract.bats:229 | Task: 3
- [BOB] 🟡 The second grep can hide a recursive grep error when other scripts remain readable. Capture the recursive grep output and check its status before filtering comments. | File: tests/shell/markers_contract.bats:50 | Task: 4
- [BOB] 🟡 The PID check matches the startup log even if the polling loop reads another file. Check the file test and the `cat` command directly. | File: tests/shell/markers_contract.bats:196 | Task: 4
- [BOB] 🟡 The numeric PID assertion accepts a file containing one numeric line and additional invalid lines. Validate the entire value that `entrypoint.sh` reads. | File: tests/shell/markers_contract.bats:127 | Task: 4
- [BOB] 🟡 `read_markers` uses `eval` to select between two known variables. Use an explicit `case` to select the terminal marker. | File: tests/shell/markers_contract.bats:124 | Task: 4

VERIFY:
- (none)

KNOWN:
- [BOB] ⚪ A persisted PID can identify a different live process before bootstrap clears stale markers. The ordering comment overstates the guarantee. Changing the existing startup protocol exceeds this PRD's scope. | File: apps/koolna-git-clone/bootstrap.sh:7 | Task: general
- [BOB] ⚪ The existing `buildPodSpec` exceeds the function limit, and the controller and its test exceed the file limit. Splitting them exceeds this marker-only change. | File: apps/koolna-operator/internal/controller/koolna_controller.go:895 | Task: general

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: fail
R10: fail
R11: pass
R12: fail
R13: fail
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 14 findings
Tests: 313 passed, 0 failed, 0 skipped (suite run this cycle)
