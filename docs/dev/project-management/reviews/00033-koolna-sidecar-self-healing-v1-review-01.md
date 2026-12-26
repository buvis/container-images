---
prd: docs/dev/project-management/prds/wip/00033-koolna-sidecar-self-healing-v1.md
review: 1
date: 2026-12-26
head_sha: be2bf28f3b719daa740a7cf9bf146d46e2b1f023
codex_thread_id: 01a2b1c5-e8c3-7f73-a7e7-117105e50602
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: b774efd3
  carl: 015edbc3
---

# Review: 00033-koolna-sidecar-self-healing-v1

Diff range: `1ad63909c72373328982a9264d00dcfc26275481..be2bf28f3b719daa740a7cf9bf146d46e2b1f023`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run; the range has no frontend file. The retry has dispatch row ee3686c8.

Reviewed: full, tasks 1 to 4. Context pack: ok. Fail-first replay: not run (no replay command for bats and Go). Tautological-shape check: no finding.

Consolidation: the script ran and printed 15 rows. No row was merged or removed by hand. R1 joins a low Alice row and a high Blake row about the same defect; the script kept the higher severity.

Test gate: 13 failures, all in `tests/shell/validate_version.bats`. This range does not touch that file or its script. Cause: `.github/scripts/validate-version.sh` has mode 100644. PRD 00042 (hold) owns it, and the batch 202612242238 deferred record holds it.

Changelog check (R11, R14): `sh .github/scripts/lint-changelog.sh` on the three CHANGELOG files ran in this cycle and exited 0. It is not in a verification-check queue, because it already ran.

Not run: gofmt and controller-gen (denied in the build session). No API type changed in the range.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟠 | The suite is still red, from a cause outside this diff: the 13 failures I reproduced in the shell tests are all in tests/shell/validate_version.bats, and the script is tracked with mode 100644. The worktree plan already records this under PRD 00042 | .github/scripts/validate-version.sh:1 | general | ALICE, BLAKE |
| R2 | [1/3] | 🟡 | The main-container user can write the PID file, and the new probe restarts the sidecar on demand to re-read it; the sidecar accepts any live numeric PID, exports that process's PATH (which can point into `/workspace`) and runs `nsenter` as root with SYS_ADMIN, so uid 1000 code can reach root in the sidecar (the PID and PATH trust looks older than this change; the on-demand trigger is new; from reading the code, not reproduced) | apps/koolna-session-manager/entrypoint.sh:31 | general | BLAKE |
| R3 | [1/3] | 🟡 | The timeout reports the first PID read when the second read differs. Preserve the latest successful read and assert that the changing-PID test reports `1112`. | apps/koolna-session-manager/lib.sh:311 | 2 | BOB |
| R4 | [1/3] | 🟡 | A malformed PID containing a newline splits the required single-line timeout. Replace CR and LF before logging, use `printf`, and apply `assert_timed_out` to the existing multiline case. | apps/koolna-session-manager/lib.sh:324 | 2 | BOB |
| R5 | [1/3] | 🟡 | The marker cleanup test protects `git-credentials` and `.koolna/dotfiles` instead of the actual `.git-credentials` and `/cache/dotfiles`. Use the real relocated paths so accidental deletion fails the test. | tests/shell/markers_contract.bats:236 | 1 | BOB |
| R6 | [1/3] | 🟡 | The probe test inserts temporary paths directly into shell source. A temporary directory containing spaces breaks both `cat` calls. Pass paths as quoted positional parameters to `sh -c`. | apps/koolna-operator/internal/podspec/podspec_test.go:325 | 4 | BOB |
| R7 | [1/3] | 🟡 | The successful and failed config reload tests duplicate the same three-command expectation. Extract `assert_session_reload_calls` with the command and config arguments. | tests/shell/web_remote_session.bats:82 | 3 | BOB |
| R8 | [1/3] | ⚪ | `/tmp/koolna-target-pid` is a new contract between the sidecar and operator images, and no test compares the two sides; because the probe passes on an absent file, a one-sided rename would turn self-healing off without any error. Add an assertion in tests/shell/markers_contract.bats that the path in podspec.go equals `TARGET_PID_FILE` in entrypoint.sh | apps/koolna-operator/internal/podspec/podspec.go:344 | 4 | ALICE |
| R9 | [1/3] | ⚪ | `BuildPodSpec` was already far over the 50-line limit and this diff adds 11 more lines; move the probe literal into a helper such as `sessionManagerLivenessProbe()`, with no change in behavior | apps/koolna-operator/internal/podspec/podspec.go:194 | 4 | ALICE |
| R10 | [1/3] | ⚪ | Beyond the PRD, the write of `/tmp/koolna-web-remote-cmd` now comes after session creation, so an early `koolna-attach` fails with "cannot recreate session", and the PRD's lost-race branch (`has-session`, `source-file`) can no longer be triggered by `koolna-attach` in a fresh sidecar | apps/koolna-session-manager/entrypoint.sh:234 | general | BLAKE |
| R11 | [1/3] | ⚪ | The acceptance command `lint-changelog.sh` on the three CHANGELOGs was not run because the warden hook blocked it; by reading the script and the headings, no section repeats a `###` heading | .github/scripts/lint-changelog.sh:12 | general | BLAKE |
| R12 | [1/3] | ⚪ | The failed-sleep return path has no regression test. Make `stub_sleep` exit nonzero and assert immediate failure without a target file. | tests/shell/target_pid.bats:55 | 2 | BOB |
| R13 | [1/3] | ⚪ | The fallback comment still says a concurrent `koolna-attach` can create the session first. Update it to describe another process creating the session, consistent with the new command-file ordering. | apps/koolna-session-manager/lib.sh:370 | 3 | BOB |
| R14 | [1/3] | ⚪ | Confirm changelog acceptance with `sh .github/scripts/lint-changelog.sh apps/koolna-git-clone/CHANGELOG.md apps/koolna-session-manager/CHANGELOG.md apps/koolna-operator/CHANGELOG.md`. | N/A | general | BOB |
| R15 | [1/3] | ⚪ | The suite reports 400 passed, 13 failed and 0 skipped. All failures predate this change and belong to held PRD 00042, outside this review. | tests/shell/validate_version.bats:1 | general | BOB |

## Alice

Three findings: R1, R8, R9.

R1: pass
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: fail
R13: pass

## Blake

Four findings: R1, R2, R10, R11. Blake raised R1 as high. Blake ran the full suite once by mistake.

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

FIX: R3, R4, R5, R6, R7, R12, R13. VERIFY: R14. KNOWN: R15.

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: fail
R9: fail
R10: pass
R11: pass
R12: pass
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 15 findings
Tests: 400 passed, 13 failed, 0 skipped (suite run this cycle, exit 1, treated as failed)
