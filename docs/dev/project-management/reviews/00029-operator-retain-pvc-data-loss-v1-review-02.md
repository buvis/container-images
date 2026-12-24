---
prd: docs/dev/project-management/prds/wip/00029-operator-retain-pvc-data-loss-v1.md
review: 2
date: 2026-12-24
head_sha: 30f9b502aca8c50148c3f90b2dfee4956a1ea214
codex_thread_id: 01a2aa15-ea51-7d10-8a9a-ab49a08f457d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: b36b612a
  carl: bf6cff3d
---

# Review: 00029-operator-retain-pvc-data-loss-v1

Diff range: `2e0e75dc1700e75db31cff3efc687ed1a4032c3d..30f9b502aca8c50148c3f90b2dfee4956a1ea214`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: incremental, 3 rework tasks. Blake reviewed the whole implementation against the PRD. Context pack: ok. Fail-first replay: not run (the replay tool is pytest only, this suite is Go).

Not run: `make manifests generate` and `gofmt` (blocked by the warden command filter, deferred in cycle 1). The test gate is `go test` over api, cmd and internal, not `make test`.

Consolidation: script output, then hand-merged. The script left Alice's and Bob's stale-cache test finding split because they cited different files; it is R1 here. No finding matched the ledger by script. R3 restates two cycle 1 discards.

Prior findings: no reviewer reported a cycle 1 fix (R1-R7) as unresolved. R1 below is a test gap in the R4 fix.

Verification-check queue: none written (Bob's VERIFY bucket is empty).

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | No test guards the new delete-without-Get behavior: restoring Get-then-Delete passes every current test, including the new "already gone" table, so the stale-cache PVC leak can come back unnoticed; add a Delete-policy case whose interceptor returns NotFound from Get for the existing PVCs and assert that the API still receives their deletion | apps/koolna-operator/internal/controller/koolna_controller.go:322 | 4 | ALICE, BOB |
| R2 | [1/3] | 🟡 | The lifted `cleanupKoolna` builds a `KoolnaReconciler` identical to the one in `reconcileKoolnaWith` (apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:60); extract one `newTestReconciler(client)` helper and use it in both | apps/koolna-operator/internal/controller/koolna_controller_test.go:43 | 3 | ALICE |
| R3 | [1/3] | ⚪ | A failed legacy-ownerRef release (PVC update conflict, or ClusterRole not yet granting `update`) aborts the whole reconcile, including suspend and pod recreation. The deferred status update then marks a possibly running workspace Failed and blanks PodName, IP and both PVC names. No test covers this non-deletion failure path. | apps/koolna-operator/internal/controller/koolna_controller.go:131 | 3 | BLAKE |
| R4 | [1/3] | ⚪ | The guardrail requires no owner references, although migration deliberately preserves unrelated owners. Specify no owner reference to the reconciled Koolna. | CLAUDE.md:11 | 2 | BOB |
| R5 | [1/3] | ⚪ | The upgrade check rejects legitimate references to another Koolna. Require absence of the matching group, kind and name, and specify the target namespace in the command. | apps/koolna-operator/CHANGELOG.md:42 | 2 | BOB |

## Alice

[ALICE] 🟡 No test guards the new delete-without-Get behavior: restoring Get-then-Delete passes every current test, including the new "already gone" table, so the stale-cache PVC leak can come back unnoticed; add a Delete-policy case whose interceptor returns NotFound from Get for the PVCs and assert both are still deleted | File: apps/koolna-operator/internal/controller/koolna_controller.go:322 | Task: 4
[ALICE] 🟡 The lifted `cleanupKoolna` builds a `KoolnaReconciler` identical to the one in `reconcileKoolnaWith` (apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:60); extract one `newTestReconciler(client)` helper and use it in both | File: apps/koolna-operator/internal/controller/koolna_controller_test.go:43 | Task: 3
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
R12: fail
R13: fail

## Blake

[BLAKE] ⚪ A failed legacy-ownerRef release (PVC update conflict, or ClusterRole not yet granting `update`) aborts the whole reconcile, including suspend and pod recreation. The deferred status update then marks a possibly running workspace Failed and blanks PodName, IP and both PVC names. No test covers this non-deletion failure path. | File: apps/koolna-operator/internal/controller/koolna_controller.go:131 | Task: 3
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
- [BOB] 🟡 The new Delete NotFound test also passes against the previous Get-then-Delete implementation. Simulate a stale cached Get returning NotFound for the other existing PVC and assert that the API receives its deletion. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:404 | Task: 4
- [BOB] ⚪ The guardrail requires no owner references, although migration deliberately preserves unrelated owners. Specify no owner reference to the reconciled Koolna. | File: CLAUDE.md:11 | Task: 2
- [BOB] ⚪ The upgrade check rejects legitimate references to another Koolna. Require absence of the matching group, kind and name, and specify the target namespace in the command. | File: apps/koolna-operator/CHANGELOG.md:42 | Task: 2

VERIFY:
- (none)

KNOWN:
- (none)

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: pass
R13: pass
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 5 findings
Tests: 164 passed, 0 failed, 0 skipped (reused from last-verification.json at 12df4e9)
