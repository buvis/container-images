---
prd: docs/dev/project-management/prds/wip/00034-operator-converging-reconcile-v1.md
review: 1
date: 2026-12-25
head_sha: 658f3f848b6980f65d6935a742698bcf60b6d587
codex_thread_id: 01a2ae47-d5f7-7dd0-93ed-d548e55dad90
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 253a8995
  carl: dd9c3cc5
---

# Review: 00034-operator-converging-reconcile-v1

Diff range: `1d7b42604a38365b8609a1f1e2678ec909cd52cf..658f3f848b6980f65d6935a742698bcf60b6d587`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: full, 5 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, this suite is Go). Tautological-shape check: Python only, no Go test was checked.

Consolidation: script output (17 rows), then hand-corrected. The script merged findings on different defects because their citations share a file: Bob's UID precondition (R3) and Blake's Service refusal (R7) are separate rows here. Bob's name-collision finding was joined to R4. Some rows are shortened; the full text is in each reviewer's section.

Verification-check queue: none written. Bob's codegen check (R18) is not queued: command shape. No file under apps/koolna-operator/api or apps/koolna-operator/config changed in the range; `make manifests generate` was not run.

Not verified: the rejected-replacement scenario (R1) was read from the code (`resolveContainerResources` keeps the 512Mi default request), not reproduced. golangci-lint was not run (blocked for the reviewer).

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [3/3] | 🟠 | The drift path deletes a working pod before the replacement is known to be admissible. Example: `resources.koolna.limits.memory: 256Mi` merges with the default 512Mi request, so the API server rejects the new pod as Invalid; the old pod is already gone and the environment stays down. Validate the replacement before the delete (for example a server-side dry-run create) and test that the running pod's UID survives a rejected edit. | apps/koolna-operator/internal/controller/koolna_controller.go:580 | 2 | ALICE, BLAKE, BOB |
| R2 | [3/3] | 🟠 | The drift path deletes the first pod that carries the `koolna.buvis.net/name` label without a controller-ownership check. A foreign pod with that label is deleted, and while it sorts first the real pod is not compared. Restrict drift handling to the pod controlled by this Koolna and test foreign pods. | apps/koolna-operator/internal/controller/koolna_controller.go:576 | 2 | ALICE, BLAKE, BOB |
| R3 | [1/3] | 🟠 | Drift deletion has no UID precondition. A stale cached observation can delete a replacement pod that already occupies the same name. Pass `client.Preconditions{UID: &pod.UID}` and test the replacement race. | apps/koolna-operator/internal/controller/koolna_controller.go:580 | 2 | BOB |
| R4 | [3/3] | 🟡 | A permanent AlreadyExists (a pod named like the Koolna but without the name label) counts as transient forever: status is never written, so Phase, PodName, IP and LastError stay stale or empty where it used to show Failed. This follows the PRD's classification. | apps/koolna-operator/internal/controller/koolna_controller.go:192 | 4 | ALICE, BLAKE, BOB |
| R5 | [2/3] | 🟡 | `reconcilePod` grew from 47 to 59 lines, over the 50-line limit. Extract the two image resolutions into a helper such as `resolvePodImages(koolna) (podImages, error)`; behavior stays the same. | apps/koolna-operator/internal/controller/koolna_controller.go:536 | 2 | ALICE, BOB |
| R6 | [2/3] | ⚪ | The controller file is 1129 lines, over the 800-line limit. This predates the change; PRD 00038 already plans the split. | apps/koolna-operator/internal/controller/koolna_controller.go:1 | general | ALICE, BOB |
| R7 | [1/3] | 🟡 | CreateOrUpdate refuses any existing Service that this Koolna does not control, including one with no ownerReference, and returns a new terminal error. The spec asks only for CreateOrUpdate as used for the SSH ConfigMap, which adopts an orphan. | apps/koolna-operator/internal/controller/koolna_controller.go:461 | 3 | BLAKE |
| R8 | [1/3] | 🟡 | `convergeExpectGoneOrTerminating` is an either-or assert (NotFound, or same UID and terminating). Replace it with the existing `convergeExpectNoPod(name)`. | apps/koolna-operator/internal/controller/koolna_converge_test.go:153 | 2 | ALICE |
| R9 | [1/3] | 🟡 | The same Koolna literal (repo, branch, image, storage) is built in both `convergeStart` and `convergeForeignService`. Extract one `convergeNewKoolna(name)` constructor. | apps/koolna-operator/internal/controller/koolna_converge_test.go:558 | 3 | ALICE |
| R10 | [1/3] | 🟡 | The SSH rotation fixtures differ only in their comment. The assertions accept a mount on either container and never inspect the ConfigMap payload. Use distinct public keys and assert the session-manager mount, referenced ConfigMap and updated authorized_keys value. | apps/koolna-operator/internal/controller/koolna_converge_test.go:396 | 2 | BOB |
| R11 | [1/3] | 🟡 | The drift-delete error tests omit the required NotFound case. Inject `apierrors.NewNotFound` on Delete and assert successful reconciliation without a same-cycle Create. | apps/koolna-operator/internal/controller/koolna_converge_test.go:240 | 2 | BOB |
| R12 | [1/3] | 🟡 | The unchanged-pod test also passes against the old create-only controller. Start with a completed drift replacement, then assert that repeated reconciles preserve its UID and issue no pod writes. | apps/koolna-operator/internal/controller/koolna_converge_test.go:260 | 2 | BOB |
| R13 | [1/3] | 🟡 | The Service restoration test derives its expected ports and selector from the implementation's initial output. Assert the required TCP ports 3000 and 2222, their target ports and the exact selector independently. | apps/koolna-operator/internal/controller/koolna_converge_test.go:459 | 3 | BOB |
| R14 | [1/3] | 🟡 | `convergeKeepPorts` manually implements slice filtering. Replace it with `slices.DeleteFunc` in the two table entries. | apps/koolna-operator/internal/controller/koolna_converge_test.go:479 | 3 | BOB |
| R15 | [1/3] | 🟡 | `validationError` constructs a scheme, fake client and reconciler solely to obtain a validation error. Call `validateSpec(spec)` directly in the classifier test. | apps/koolna-operator/internal/controller/converge_test.go:232 | 4 | BOB |
| R16 | [1/3] | ⚪ | [Unreleased] has two `### Added` blocks and two `### Changed` blocks. Duplicate blocks corrupt cut release notes. This may predate this PRD. | apps/koolna-operator/CHANGELOG.md:18 | 5 | BLAKE |
| R17 | [1/3] | ⚪ | The README implies every running pod restarts when a default image changes. Explicit per-CR image overrides keep the resolved hash unchanged. Qualify the statement. | apps/koolna-operator/README.md:129 | 5 | BOB |
| R18 | [1/3] | ⚪ | Generated manifest and deepcopy consistency is not verified statically. Run `make manifests generate` and check for drift in config and api. | N/A | 5 | BOB |

## Alice

[ALICE] 🟡 Drift delete removes a working pod before the replacement is known to be admissible. Example: `resources.koolna.limits.memory: 256Mi` merges with the default 512Mi request, so Create returns Invalid; the old pod is already gone and the environment stays down (before this change it kept running). Quota or LimitRange rejections do the same. Validate the replacement before the delete (for example a `client.DryRunAll` create that treats AlreadyExists as pass), or record the risk as accepted; design review note d1 did neither | File: apps/koolna-operator/internal/controller/koolna_controller.go:580 | Task: 2
[ALICE] 🟡 `reconcilePod` grew from 47 to 59 lines, over the 50-line limit. Extract the two image resolutions into a helper such as `resolvePodImages(koolna) (podImages, error)`; behavior stays the same | File: apps/koolna-operator/internal/controller/koolna_controller.go:536 | Task: 2
[ALICE] 🟡 `convergeExpectGoneOrTerminating` is an either-or assert (NotFound, or same UID and terminating). The design says envtest removes an unscheduled pod on delete, so replace it with the existing `convergeExpectNoPod(name)` | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:153 | Task: 2
[ALICE] 🟡 The same Koolna literal (repo, branch, image, storage) is built in both `convergeStart` and `convergeForeignService`. Extract one `convergeNewKoolna(name)` constructor, as `newOwnershipKoolna` does for the PVC specs | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:558 | Task: 3
[ALICE] ⚪ The drift path deletes any pod that carries the `koolna.buvis.net/name` label, without a controller-ownership check. Before this change such a pod was only read, and the Service path now refuses foreign objects. Check `metav1.IsControlledBy` before the delete | File: apps/koolna-operator/internal/controller/koolna_controller.go:576 | Task: 2
[ALICE] ⚪ A permanent AlreadyExists (a pod named like the Koolna but without the label, for example after someone removes the label) now counts as transient forever: status is never written and `LastError` stays stale or empty, where it used to show Failed. This follows the PRD's classification, so record it as a known limit or surface it in status | File: apps/koolna-operator/internal/controller/koolna_controller.go:192 | Task: 4
[ALICE] ⚪ The file is 1129 lines, over the 800-line limit. This predates the change, which adds a few lines; PRD 00038 already plans the split, so no action here | File: apps/koolna-operator/internal/controller/koolna_controller.go:1 | Task: general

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
R13: fail

## Blake

[BLAKE] 🟡 The new drift delete has no ownership check. Any pod with label koolna.buvis.net/name=<name> and no matching hash annotation is deleted, including pods this Koolna does not control. Only Items[0] is examined, so a foreign pod that sorts first is deleted (repeatedly, if something recreates it) and the real pod is not compared while it is there. The Service path got an IsControlledBy guard (:461) and the pod path did not. No test covers a foreign pod | File: apps/koolna-operator/internal/controller/koolna_controller.go:580 | Task: 2
[BLAKE] 🟡 A drifted pod is deleted before anything shows that its replacement can be created. Example: set spec.resources.koolna.limits.memory=256Mi alone. The merge keeps the default request of 512Mi, so the API server rejects the new pod as Invalid. The running environment is already gone and the CR stays Failed until the user edits the spec again. A server-side dry-run create before the delete would prevent this | File: apps/koolna-operator/internal/controller/koolna_controller.go:580 | Task: 2
[BLAKE] 🟡 Behaviour beyond the spec: CreateOrUpdate now refuses any existing Service that this Koolna does not control, including one with no ownerReference, and returns a new terminal error. The spec asks only for CreateOrUpdate as used for the SSH ConfigMap, which adopts an orphan. A Service that lost its ownerReference (orphan delete and re-create, or a restore) is never converged. The CR goes Failed with PodName and IP cleared although the pod runs, where the old create-only path left it working | File: apps/koolna-operator/internal/controller/koolna_controller.go:461 | Task: 3
[BLAKE] ⚪ PRD gap: AlreadyExists is always transient and a transient error skips the whole status write. A permanent collision (a pod named <koolna> without the name label, so List misses it and Create always fails) leaves the old Phase, PodName and IP, or an empty status, with no LastError and no Failed, forever | File: apps/koolna-operator/internal/controller/koolna_controller.go:192 | Task: 4
[BLAKE] ⚪ [Unreleased] has two "### Added" blocks (lines 5 and 18) and two "### Changed" blocks (lines 10 and 30). The repo guardrail says duplicate blocks corrupt cut release notes. This may predate this PRD | File: apps/koolna-operator/CHANGELOG.md:18 | Task: 5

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
B12: fail
B13: pass
B14: pass
B15: pass
B16: pass
B17: pass
B18: pass
B19: pass

## Bob

FIX:
[BOB] 🟠 The drift path deletes the first label-matching pod without checking its name or controller UID. An unrelated pod with the same label and no hash can be deleted during ordinary reconciliation. Restrict drift handling to the expected pod controlled by this Koolna and test foreign pods. | File: apps/koolna-operator/internal/controller/koolna_controller.go:576 | Task: 2
[BOB] 🟠 Drift deletion has no UID precondition. A stale cached observation can delete a replacement pod that already occupies the same name. Pass `client.Preconditions{UID: &pod.UID}` and test the replacement race. | File: apps/koolna-operator/internal/controller/koolna_controller.go:580 | Task: 2
[BOB] 🟠 A resource edit can destroy a working environment before Kubernetes rejects its replacement. For example, a 256Mi memory limit conflicts with the inherited 512Mi request. Validate merged requests against limits before deleting the running pod and test that its UID survives rejection. | File: apps/koolna-operator/internal/controller/koolna_controller.go:580 | Task: 2
[BOB] 🟡 The SSH rotation fixtures differ only in their comment. The assertions accept a mount on either container and never inspect the ConfigMap payload. Use distinct public keys and assert the session-manager mount, referenced ConfigMap and updated authorized_keys value. | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:396 | Task: 2
[BOB] 🟡 The drift-delete error tests omit the required NotFound case. Inject `apierrors.NewNotFound` on Delete and assert successful reconciliation without a same-cycle Create. | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:240 | Task: 2
[BOB] 🟡 The unchanged-pod test also passes against the old create-only controller. Start with a completed drift replacement, then assert that repeated reconciles preserve its UID and issue no pod writes. | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:260 | Task: 2
[BOB] 🟡 The Service restoration test derives its expected ports and selector from the implementation's initial output. Incorrect desired port numbers or target ports would pass. Assert the required TCP ports 3000 and 2222, their target ports and the exact selector independently. | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:459 | Task: 3
[BOB] 🟡 `convergeKeepPorts` manually implements slice filtering. Replace it with `slices.DeleteFunc` in the two table entries, using predicates that name the port to remove. | File: apps/koolna-operator/internal/controller/koolna_converge_test.go:479 | Task: 3
[BOB] 🟡 `validationError` constructs a scheme, fake client and reconciler solely to obtain a validation error. Call `validateSpec(spec)` directly in the classifier test. | File: apps/koolna-operator/internal/controller/converge_test.go:232 | Task: 4
[BOB] 🟡 `reconcilePod` exceeds the 50-line limit. Extract the paired image resolution into `resolvePodImages`, preserving both error returns and the existing evaluation order. | File: apps/koolna-operator/internal/controller/koolna_controller.go:536 | Task: 2
[BOB] ⚪ The README implies every running pod restarts when a default image changes. Explicit per-CR image overrides keep the resolved hash unchanged. Qualify the statement to cover environments using the changed default. | File: apps/koolna-operator/README.md:129 | Task: 5

VERIFY:
[BOB] ⚪ Cannot statically verify: generated manifest and deepcopy consistency. Run `cd apps/koolna-operator && make manifests generate && git diff --exit-code -- config api` outside the restricted agent session. | File: N/A | Task: 5

KNOWN:
[BOB] 🟡 A same-named pod missing the selection label produces persistent AlreadyExists retries while status remains stale. The approved PRD explicitly requires label-based discovery and transient treatment of AlreadyExists. Track name-collision handling separately. | File: apps/koolna-operator/internal/controller/koolna_controller.go:538 | Task: 4
[BOB] ⚪ The existing controller file exceeds 800 lines. The dedicated controller split belongs to PRD 00038 and exceeds this incremental review's scope. | File: apps/koolna-operator/internal/controller/koolna_controller.go:1 | Task: general

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: pass
R9: pass
R10: pass
R11: pass
R12: fail
R13: fail
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 18 findings
Tests: 209 passed, 0 failed, 0 skipped (reused from last-verification.json at de329a3)
