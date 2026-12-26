---
prd: docs/dev/project-management/prds/wip/00060-koolna-report-a-refused-edit-without-losing-the-pod-v1.md
review: 1
date: 2026-12-26
head_sha: b978c54289d7d246e32096e3843ce6a063a90e27
codex_thread_id: 01a2b407-3d5e-71c3-80c1-c8e1fabea31d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: a4039d8b
  carl: 10789ab1
---

# Review: 00060-koolna-report-a-refused-edit-without-losing-the-pod-v1

Diff range: `2f53366d9f9d6255b0d8ff770d5b763d30068911..b978c54289d7d246e32096e3843ce6a063a90e27`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The retry has dispatch row 2e270430. The frontend lens did not run, and this diff has a frontend file (KoolnaList.tsx).

Reviewed: full, tasks 1 to 3. Context pack: ok. Bob got the code diff inlined without the loop bookkeeping files under docs/dev.

Not run: the changelog lint (`lint-changelog.sh`, warden blocks it; Blake read both heading lists and saw no repeated heading), and a browser check of the new error text. The fail-first replay did not run (pytest only), and the tautological-shape check covered no file.

Run in this cycle by Blake: `go test ./...` in apps/koolna-webui (cached results), `npm run lint` and `npm run build` in the frontend. All passed.

Consolidation: the script printed 16 rows. Two rows were the same defect at KoolnaList.tsx:258 (Alice low, Bob medium) and were merged by hand as R3. That leaves 15 rows.

Check of R4: `validateSpec` does quote the rejected `dotfilesRepo`, and this PRD is what sends `lastError` to the webui. The webui API did not return `dotfilesRepo` of a Koolna before. The path is narrow: the operator pattern equals the CRD pattern, so only a value stored before the new CRD can reach it (for example a plain-http URL that holds a login). An https URL that holds a login is not rejected and so is not quoted.

R13 is not queued as a check: it names no exact command.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | `Reconcile` now has three copies of the "unable to reconcile pod" log call, with nested checks. Log once right after `reconcilePod` (`if err != nil { log.Error(...); if pod == nil { return ctrl.Result{}, err } }`). On `svcErr`, log it and set `pod, err = nil, svcErr`, then use one `if err != nil { return ctrl.Result{}, err }`. Log order and behaviour stay the same | apps/koolna-operator/internal/controller/koolna_controller.go:167 | 1 | ALICE, BOB |
| R2 | [2/3] | 🟡 | The new Go test is hard to read: parallel `want` and `phase` maps, an inline map lookup for the IP, lines over 200 characters and a clock-derived message suffix. One table of `{name, phase, ip, lastError}` structs with fixed strings would test the same thing | apps/koolna-webui/handlers/api_test.go:450 | 2 | ALICE, BOB |
| R3 | [2/3] | 🟡 | No frontend regression test covers the new error display or shell availability. Render a Running fixture with `lastError` and assert both views show literal error text and enable Open shell. | apps/koolna-webui/frontend/src/components/KoolnaList.tsx:258 | 2 | ALICE, BOB |
| R4 | [1/3] | 🟠 | `lastError` can expose rejected `dotfilesRepo` values, including embedded credentials, through both API responses. Remove the raw URL from validation errors and test that rejected credentials remain absent. | apps/koolna-operator/internal/controller/koolna_controller.go:533 | general | BOB |
| R5 | [1/3] | 🟡 | This diff pushes `updateStatus` from 48 to 52 lines and `reconcilePod` from 50 to 55, past the 50-line limit (`Reconcile` was already over and is now 120). Keeping the required signatures, move the drift replacement at apps/koolna-operator/internal/controller/koolna_controller.go:503-511 into a small helper (`replacePod(ctx, current, replacement) (*corev1.Pod, error)`), and move the Failed-status branch of `updateStatus` into a `writeFailedStatus` helper | apps/koolna-operator/internal/controller/koolna_controller.go:195 | 1 | ALICE |
| R6 | [1/3] | 🟡 | The transient refusal cases still pass against the old implementation. Delete the Service before reconciliation and assert its restoration alongside unchanged status. | apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:174 | 1 | BOB |
| R7 | [1/3] | 🟡 | The kept-pod assertions accept an unrelated phase and `Ready=Unknown`. Assert the expected phase from `PhaseFromPodStatus` and the exact Ready status. | apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:179 | 1 | BOB |
| R8 | [1/3] | 🟡 | The foreign-Service test checks the returned error but leaves the stored `lastError` unchecked. Assert `status.LastError == err.Error()` and the `ReconcileFailed` condition reason. | apps/koolna-operator/internal/controller/koolna_converge_drift_test.go:272 | 1 | BOB |
| R9 | [1/3] | ⚪ | `api.go` is 1160 lines, over the 800-line limit. This was already so before the diff, which adds only 2 lines | apps/koolna-webui/handlers/api.go:113 | 2 | ALICE |
| R10 | [1/3] | ⚪ | While a refusal persists, Reconcile returns before reconcileCredentials, so this Koolna no longer merges updated credential Secrets into the shared Secret, although its pod keeps running. If it is the only Koolna in the namespace, rotated tokens do not reach that Secret until the edit is resolved. The early return existed before this change, and the spec asks only for the Service step. | apps/koolna-operator/internal/controller/koolna_controller.go:182 | 2 | BLAKE |
| R11 | [1/3] | ⚪ | PRD gap: the quota hint tells the user to suspend and resume even when the edit is larger than the whole quota. Following it then removes the running pod and the replacement cannot be created. The changelog gives this caveat but lastError in the webui does not. The spec fixes this suffix. | apps/koolna-operator/internal/controller/converge.go:86 | 1 | BLAKE |
| R12 | [1/3] | ⚪ | PRD gap: an edit that the API server accepts but validateSpec rejects (for example dotfilesMethod bare-git with no dotfilesRepo, as I found no cross-field rule in the CRD) still reports Failed with an empty pod name and IP while the pod runs, so the shell button is disabled. This matches the "each other reconcile error" requirement. | apps/koolna-operator/internal/controller/koolna_controller.go:131 | general | BLAKE |
| R13 | [1/3] | ⚪ | Cannot statically verify: mobile error wrapping. Render a 512-character unbroken error at a 320px viewport and check that the card has no horizontal overflow or overlapping text. | apps/koolna-webui/frontend/src/components/KoolnaList.tsx:288 | 2 | BOB |
| R14 | [1/3] | ⚪ | `Reconcile` and `KoolnaList` already exceed the function-size limit. Splitting these existing functions exceeds the scope of the refused-edit change. | apps/koolna-operator/internal/controller/koolna_controller.go:165 | general | BOB |
| R15 | [1/3] | ⚪ | A refused branch edit reports the desired branch as `CurrentBranch` while the retained pod runs the previous branch. The design records this limitation and excludes branch tracking from this change. | apps/koolna-operator/internal/controller/koolna_controller.go:202 | 1 | BOB |

## Alice

Five findings: R1, R2, R3, R5, R9.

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

Three findings, all low: R10, R11, R12.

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

FIX: R4, R6, R7, R8, R1, R2, R3. VERIFY: R13. KNOWN: R14, R15.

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
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 15 findings
Tests: 456 passed, 0 failed, 0 skipped (reused from last-verification.json at 3460d24)
