---
prd: docs/dev/project-management/prds/wip/00034-operator-converging-reconcile-v1.md
review: 2
date: 2026-12-25
head_sha: 37c62e43979677c7f47c9bc67a8e94fd85ece8d9
codex_thread_id: 01a2ae47-d5f7-7dd0-93ed-d548e55dad90
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 17bfa851
  carl: 36e6c1dc
---

# Review: 00034-operator-converging-reconcile-v1

Diff range: `658f3f848b6980f65d6935a742698bcf60b6d587..37c62e43979677c7f47c9bc67a8e94fd85ece8d9`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: incremental, rework task 6. Context pack: ok. Fail-first replay: not run by the tool (pytest only, this suite is Go). Tautological-shape check: Python only, no Go test was checked.

Consolidation: script output (11 rows plus 1 auto-dismissed), then hand-corrected to 12 rows, some shortened. Bob's dry-run finding was joined to R1, at his severity. Bob's DeepCopy finding (R6) and Blake's suspend finding (R11) were split out of rows about other defects. R3 cites line 175; Alice's line 332 does not exist in that 184-line file.

Cycle 1 findings: R2, R3 and R5 are fixed. R1 is fixed for Invalid only; the rest is R1 here. The code before the rework deleted the pod with no check at all, so the remaining gap is not new behavior.

Verification-check queue: none written; no reviewer emitted a VERIFY item.

Not verified: R1 and R2 were read from the code, not reproduced.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [3/3] | 🟠 | The dry run blocks the delete only on Invalid. A permanent Forbidden (LimitRange maximum, Pod Security or webhook denial) or an unchecked result (timeout, throttling, webhook outage) still deletes the working pod, and the real create can then fail. The dry-run error is not logged. Delete only on success, AlreadyExists or an exceeded-quota Forbidden, return every other error, and test that the pod UID survives them. | apps/koolna-operator/internal/controller/converge.go:59 | 6 | ALICE, BLAKE, BOB |
| R2 | [2/3] | 🟡 | A labelled pod that has the name of the Koolna but is not controlled by it is now skipped, so Create returns AlreadyExists on every retry. That is transient, so status is never written and the Service is never reconciled; the code before the rework replaced this pod. Return a terminal error before Create, as the Service path does, and test it. | apps/koolna-operator/internal/controller/koolna_controller.go:551 | 6 | ALICE, BLAKE |
| R3 | [2/3] | 🟡 | The race test discards the reconcile error, so it accepts a reported or a swallowed UID conflict. Assert `apierrors.IsConflict(err)` and that the previous status survives. | apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:175 | 6 | ALICE, BOB |
| R4 | [1/3] | 🟡 | `controlledPod` selects the first controlled pod regardless of its name. A second controlled pod with the same label can divert drift handling. Require the name of the Koolna as well. | apps/koolna-operator/internal/controller/converge.go:37 | 6 | BOB |
| R5 | [1/3] | 🟡 | The equal-memory-limit test passes against the previous controller, which deleted without validation. Assert in the `beforeDelete` hook that the dry run already examined the replacement. | apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:68 | 6 | BOB |
| R6 | [1/3] | 🟡 | `replacement.DeepCopy()` duplicates a freshly built pod that the caller discards. Pass `replacement` directly to the dry-run create. | apps/koolna-operator/internal/controller/converge.go:59 | 6 | BOB |
| R7 | [1/3] | 🟡 | reconcileService adds a terminal rejection the spec does not ask for: a same-named Service with no controller ownerReference sets the Koolna to Failed while the pod is healthy. | apps/koolna-operator/internal/controller/koolna_controller.go:461 | general | BLAKE |
| R8 | [1/3] | ⚪ | The dry-run gate is behavior beyond the spec: on an Invalid replacement the old pod is kept, and status shows Failed with PodName and IP cleared although that pod is still running. | apps/koolna-operator/internal/controller/converge.go:57 | general | BLAKE |
| R9 | [1/3] | ⚪ | The Service is reconciled only after reconcilePod succeeds, so a persistent pod error also stops Service convergence. | apps/koolna-operator/internal/controller/koolna_controller.go:172 | general | BLAKE |
| R10 | [1/3] | ⚪ | The controller does not watch Services, so a drifted Service is restored only at the next 60s requeue or an unrelated event. | apps/koolna-operator/internal/controller/koolna_controller.go:1114 | general | BLAKE |
| R11 | [1/3] | ⚪ | The suspend path deletes every pod that carries the name label with no ownership check. | apps/koolna-operator/internal/controller/koolna_controller.go:543 | general | BLAKE |
| R12 | [1/3] | ⚪ | Status.CurrentBranch is still copied from spec.branch when the running pod or checkout is on another branch. | apps/koolna-operator/internal/controller/koolna_controller.go:198 | general | BLAKE |

### Auto-dismissed (ledger)

- [BLAKE] ⚪ The [Unreleased] section has duplicate "### Added" and "### Changed" blocks, File: apps/koolna-operator/CHANGELOG.md:18. Reason: single-voice; pre-existing, PRD 00041 merges the blocks.

## Alice

[ALICE] 🟡 The dry run blocks the delete only on Invalid. LimitRange and Pod Security denials are Forbidden, so an edit above a LimitRange memory max still deletes the working pod and the real create then fails. A timeout, 429 or webhook outage on the dry run also deletes the pod with the replacement unchecked, and the dry-run error is not logged. Delete on nil, AlreadyExists or an "exceeded quota" Forbidden, and return other errors | File: apps/koolna-operator/internal/controller/converge.go:59 | Task: 6
[ALICE] 🟡 A labelled, uncontrolled pod with the Koolna's own name (for example an orphaned one) is now skipped, so Create returns AlreadyExists on every retry. That is transient, so status is never written and the Service is never reconciled; the previous code replaced this pod. The operator lists this pod, so it can return a terminal "exists and is not controlled by this Koolna" error before Create, as the Service path does, without changing the PRD's classification. No test covers this case | File: apps/koolna-operator/internal/controller/koolna_controller.go:551 | Task: 6
[ALICE] ⚪ The race test discards the reconcile error and accepts either a reported or a swallowed precondition failure. The code returns the Conflict, so assert `apierrors.IsConflict(err)`; a change that made it terminal or dropped it would now pass | File: apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:332 | Task: 6

R1: fail
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: pass
R13: fail

## Blake

[BLAKE] 🟡 A pod named after the Koolna that it does not control (orphaned or restored without ownerReference), or its own pod with the name label removed, sends reconcilePod to Create, which returns AlreadyExists. That is classed transient, so updateStatus writes nothing: no phase change and no LastError, retries never end, and Service convergence is never reached. No test covers a foreign pod with the Koolna's own name (the foreign-pod tests use an "aaa-" prefix) | File: apps/koolna-operator/internal/controller/koolna_controller.go:577 | Task: general
[BLAKE] 🟡 The drift-delete guard keeps the pod only when the dry-run create returns Invalid. Permanent rejections such as a LimitRange max or an admission webhook denial (Forbidden or 400), and a webhook or API outage (500 or timeout), still delete the running pod, after which the real create fails and the environment stays down. The guard fails open on every non-Invalid error | File: apps/koolna-operator/internal/controller/converge.go:59 | Task: general
[BLAKE] 🟡 reconcileService adds a terminal rejection the spec does not ask for (spec says CreateOrUpdate, as for the SSH ConfigMap). A same-named Service with no controller ownerReference (orphaned or restored), which the old create-only path accepted, now sets the Koolna to Failed and clears PodName and IP while the pod is healthy | File: apps/koolna-operator/internal/controller/koolna_controller.go:461 | Task: general
[BLAKE] ⚪ Spec says a differing hash means delete-and-recreate. The code instead keeps the old pod when the replacement is Invalid, then reports Phase=Failed with PodName and IP cleared although that pod is still running. This dry-run gate is behaviour beyond the spec | File: apps/koolna-operator/internal/controller/converge.go:57 | Task: general
[BLAKE] ⚪ The Service is reconciled only after reconcilePod succeeds, so any persistent pod error (Invalid edit, AlreadyExists, quota) also stops Service drift from converging | File: apps/koolna-operator/internal/controller/koolna_controller.go:172 | Task: general
[BLAKE] ⚪ The controller does not watch Services (only Pods are in Owns), so a drifted Service is restored only at the next 60s requeue or an unrelated event | File: apps/koolna-operator/internal/controller/koolna_controller.go:1114 | Task: general
[BLAKE] ⚪ The suspend path deletes every pod carrying the name label with no ownership check, while the drift path protects pods the Koolna does not control | File: apps/koolna-operator/internal/controller/koolna_controller.go:543 | Task: general
[BLAKE] ⚪ Status.CurrentBranch is still copied from spec.branch, including when the old pod is kept after an Invalid edit and when the recreated pod keeps the old checkout on the PVC. The problem statement names this misreport; switching the checkout itself is out of scope | File: apps/koolna-operator/internal/controller/koolna_controller.go:198 | Task: general
[BLAKE] ⚪ The [Unreleased] section has duplicate "### Added" and "### Changed" blocks, which the repo guardrails say corrupt cut release notes | File: apps/koolna-operator/CHANGELOG.md:18 | Task: general

B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: fail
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
[BOB] 🟠 The replacement check protects against Invalid but silently ignores every other dry-run error. A permanent admission denial or API timeout still triggers deletion of the working pod. Allow the expected AlreadyExists response and propagate other failures before deletion. Update the dry-run tests to require the original UID to survive Forbidden and transient errors. | File: apps/koolna-operator/internal/controller/converge.go:59 | Task: 6
[BOB] 🟡 `controlledPod` selects the first controlled pod regardless of its name. A second controlled pod with the same label can still divert drift handling from the intended pod. Require `pods[i].Name == koolna.Name` alongside the ownership check and test two controlled pods. | File: apps/koolna-operator/internal/controller/converge.go:37 | Task: 6
[BOB] 🟡 The replacement-race test explicitly discards the reconcile error. It would pass if the controller swallowed the UID conflict and lost the required retry. Assert `apierrors.IsConflict(err)` and verify that the previous status survives. | File: apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:175 | Task: 6
[BOB] 🟡 The equal-memory-limit test passes against the previous controller, which deleted without validation. Use the recorder's `beforeDelete` hook to assert that the dry run already examined the replacement with equal requests and limits. | File: apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:68 | Task: 6
[BOB] 🟡 `replacement.DeepCopy()` duplicates a freshly built pod that the caller discards immediately after `deleteDriftedPod` returns. Pass `replacement` directly to the dry-run create. | File: apps/koolna-operator/internal/controller/converge.go:59 | Task: 6

VERIFY:
- (none)

KNOWN:
- (none)

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: pass
R9: fail
R10: fail
R11: pass
R12: pass
R13: pass
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 12 findings
Tests: 219 passed, 0 failed, 0 skipped (reused from last-verification.json at 53030e4)
