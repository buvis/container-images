---
prd: docs/dev/project-management/prds/wip/00057-operator-keep-pod-when-replacement-is-refused-v1.md
review: 1
date: 2026-12-26
head_sha: 4de541f71d3cc75dab7975fd29de19fc5ba38877
codex_thread_id: 01a2b1d8-cbe8-7440-ad20-7e50fad85323
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e5c3e096
  carl: 4e5c3192
---

# Review: 00057-operator-keep-pod-when-replacement-is-refused-v1

Diff range: `bf176409d10caabd2c055b7873635909f703edb4..4de541f71d3cc75dab7975fd29de19fc5ba38877`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run; the range has no frontend file. The retry has dispatch row c5fb79d7.

Reviewed: full, tasks 1 and 2. Context pack: ok. Fail-first replay: not run (no replay command for Go). The tautological-shape check covered no file, because it reads only Python.

Consolidation: the script ran and printed 7 rows. No row was merged or removed by hand. One edit by hand: the R1 text quoted a Go "or" operator, whose pipes break the table, so it now says "the `err == nil` term". R2 and R7 describe the same case; the script kept them apart.

Changelog check (R6): `sh .github/scripts/lint-changelog.sh apps/koolna-operator/CHANGELOG.md` ran in this cycle and exited 0. It is not in a verification-check queue, because it already ran.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | ⚪ | No test reaches the `err == nil` branch of `clearsAfterDelete`, which is the PRD's "no error" delete case. In the drift tests a nil `dryRunErr` falls through to envtest, where the same-named dry run should answer AlreadyExists (inferred, not run). Dropping the `err == nil` term would then leave the suite green, while a successful dry run would return nil and never delete the pod. Add a direct assertion that `clearsAfterDelete(nil)` is true | apps/koolna-operator/internal/controller/converge.go:75 | 1 | ALICE, BOB |
| R2 | [1/3] | 🟡 | The pod is still deleted for an edit whose requests can never fit the ResourceQuota (for example a memory request above the quota's hard limit). The API server answers Forbidden "exceeded quota" both for that and for a quota held only by the old pod, so `clearsAfterDelete` deletes, the real create then fails each time, and the environment stays down. This follows the Must-have text but contradicts the Solution ("delete only when the replacement can be created after the delete"), and the comment "a refusal that the delete clears" overstates what the check knows. No test covers this case | apps/koolna-operator/internal/controller/converge.go:76 | general | BLAKE |
| R3 | [1/3] | 🟡 | A kept pod is reported as down. A non-transient refusal (LimitRange, Pod Security, webhook denial or outage) goes through the existing error handling, which sets Phase=Failed and clears PodName and IP. The webui disables "Open shell" and "Mount" unless the phase is Running (apps/koolna-webui/frontend/src/components/KoolnaList.tsx:74), so the pod that survived cannot be opened from the UI until the edit is reverted or the refusal clears. The spec asks for the existing handling, but this undercuts "leaves the environment running" | apps/koolna-operator/internal/controller/koolna_controller.go:201 | general | BLAKE |
| R4 | [1/3] | 🟡 | While a refusal persists, `Reconcile` returns at the `reconcilePod` error and never reaches `reconcileService` or `reconcileCredentials`. Credentials are synced only from Koolna reconciles, so if no other healthy Koolna is in the namespace, rotated or renewed tokens never reach the shared secret of the pod that was kept running | apps/koolna-operator/internal/controller/koolna_controller.go:168 | general | BLAKE |
| R5 | [1/3] | 🟡 | The transient-error test checks only Phase and LastError. Clearing PodName, IP or Conditions would pass. Replace both assertions with `Expect(status).To(Equal(before))`, following the existing status tests. | apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:120 | 1 | BOB |
| R6 | [1/3] | ⚪ | Cannot statically verify changelog lint. Run `sh .github/scripts/lint-changelog.sh apps/koolna-operator/CHANGELOG.md` and confirm exit 0. | apps/koolna-operator/CHANGELOG.md:21 | 2 | BOB |
| R7 | [1/3] | ⚪ | A replacement that exceeds quota by itself still costs the running pod. The PRD explicitly requires deletion for this response and excludes quota comparison. | apps/koolna-operator/internal/controller/converge.go:76 | 1 | BOB |

## Alice

One finding: R1.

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
R12: pass
R13: pass

## Blake

Three findings: R2, R3, R4.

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

FIX: R5, R1. VERIFY: R6. KNOWN: R7.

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
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 7 findings
Tests: 242 passed, 0 failed, 0 skipped (reused from last-verification.json at 8e35014)
