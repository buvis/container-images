---
prd: docs/dev/project-management/prds/wip/00029-operator-retain-pvc-data-loss-v1.md
review: 1
date: 2026-12-24
head_sha: 2e0e75dc1700e75db31cff3efc687ed1a4032c3d
codex_thread_id: 01a2aa15-ea51-7d10-8a9a-ab49a08f457d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: cd4f6b86
  carl: a6154a77
---

# Review: 00029-operator-retain-pvc-data-loss-v1

Diff range: `76e7c7bd99c8fc7f09dcfc0e12fb27fe89d09a28..2e0e75dc1700e75db31cff3efc687ed1a4032c3d`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: 1 completed task. Context pack: ok. Fail-first replay: not run (the replay tool is pytest only, this suite is Go).

Not run: `make manifests generate` and `gofmt`. The warden command filter blocked `controller-gen` and `gofmt`, so generated-manifest drift is unverified. The test gate ran `go test` over api, cmd and internal with the envtest 1.36 binaries of the main checkout, not `make test`.

Consolidation: script output, then hand-merged. The script left these pairs split because the reviewers cited different files or lines: unknown deletionPolicy (Alice, Bob), cleanupKoolna reuse (Alice, Bob), Delete branch shape (Alice, Bob). Alice's finding on two untested branches was split: the NotFound half merged with Bob's, the live-reconcile half kept as its own row.

Verification-check queue: none written. Bob's manifest check is not queued (command shape: chained).

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | Some new or changed tests pass against the pre-change code: PVC sizing (line 209), Pod/Service ownership (line 220), invalid spec creates no PVCs (line 234), the Delete-policy entries (lines 375 and 445) and the added nil DeletionTimestamp asserts in koolna_controller_test.go; most are deliberate invariant guards, but the sizing test covers nothing this diff changes and can be dropped | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:209 | 1 | ALICE, BOB |
| R2 | [2/3] | 🟡 | No test sets an unknown non-empty deletionPolicy, so the fail-safe "any other value retains" (design item 5) is unguarded: a mutant using `!= Retain` to delete passes every current test and would delete data on a typo like "retain" (the CRD has no enum); add a Retain-deletion entry with such a value that verifies both legacy PVCs survive and lose their Koolna owner references | apps/koolna-operator/internal/controller/koolna_controller.go:320 | 1 | ALICE, BOB |
| R3 | [2/3] | 🟡 | `createOwnershipKoolna` cleanup reimplements the `cleanupKoolna` closure (apps/koolna-operator/internal/controller/koolna_controller_test.go:52), which the design names for teardown, and discards every deletion and reconciliation error; lift `cleanupKoolna` to package level, call it from `DeferCleanup`, and surface unexpected cleanup failures | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:73 | 1 | ALICE, BOB |
| R4 | [2/3] | 🟡 | The Delete branch nests Get and Delete error handling, and with the PVC ownerRefs gone GC no longer backstops a PVC the cached `Get` has not seen yet (NotFound, finalizer removed, PVC leaks); calling `r.Delete` on a name/namespace-only PVC with `client.IgnoreNotFound` closes this and drops the nested if/else | apps/koolna-operator/internal/controller/koolna_controller.go:321 | 1 | ALICE, BOB |
| R5 | [2/3] | 🟡 | No test covers the tolerated NotFound from `r.Delete` (a PVC disappearing between Get and Delete). Inject a NotFound response from Delete and assert successful finalizer removal and cleanup of the other PVC | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:419 | 1 | ALICE, BOB |
| R6 | [2/3] | ⚪ | Guardrails are now stale: line 11 still lists the PVC ownerRef problem as an open gap (PRD 00029), and line 16 says only the workspace PVC must survive under Retain, while the code and tests now keep the cache PVC too; the design review log asked to update these with this change | CLAUDE.md:16 | 1 | ALICE, BLAKE |
| R7 | [1/3] | 🟠 | Starting the upgraded operator does not guarantee migration has finished. Foreground deletion can still destroy legacy PVCs. Tell users to verify both PVCs have no Koolna owner reference before deletion. | apps/koolna-operator/CHANGELOG.md:42 | 1 | BOB |
| R8 | [1/3] | 🟡 | The Retain deletion tests check presence and deletion timestamps but permit replacement PVCs with lost data. Record both original UIDs and assert they remain unchanged. | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:361 | 1 | BOB |
| R9 | [1/3] | 🟡 | The new default-policy tests create fresh PVCs only. Pre-create same-name PVCs without owner references and verify an empty policy deletes both adopted claims. | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:375 | 1 | BOB |
| R10 | [1/3] | ⚪ | A `releasePVCs` failure on the live-reconcile path is untested (the injected failures all run on a deleted CR, so swallowing the error here would pass) | apps/koolna-operator/internal/controller/koolna_controller.go:131 | 1 | ALICE |
| R11 | [1/3] | ⚪ | README says `kubectl delete koolna` wipes the cache PVC, which is no longer true under `deletionPolicy: Retain`; qualify it as line 60 does | apps/koolna-session-manager/README.md:52 | general | ALICE |
| R12 | [1/3] | ⚪ | `Reconcile` spans lines 79-189, over the 50-line limit, and koolna_controller.go (1128 lines) and koolna_controller_test.go (1778 lines) exceed the 800-line limit; all were already over before this diff | apps/koolna-operator/internal/controller/koolna_controller.go:79 | general | ALICE |
| R13 | [1/3] | ⚪ | `releasePVCs` runs before every other reconcile step, so any PVC Get/Update error (a transient write conflict, or a ClusterRole without `update` on PVCs) sets the Koolna to `Failed`, clears PodName/IP/PVCName, and blocks pod create, suspend and Service until it clears. The CHANGELOG warns only to apply the ClusterRole first. | apps/koolna-operator/internal/controller/koolna_controller.go:131 | Phase 0 | BLAKE |
| R14 | [1/3] | ⚪ | The Delete branch removes PVCs by name only, with no label or ownership check. With an empty `deletionPolicy`, a hand-made PVC named `<koolna>-workspace` or `<koolna>-cache` is destroyed. This matches the PRD and is documented in the README and CHANGELOG. | apps/koolna-operator/internal/controller/koolna_controller.go:320 | Phase 0 | BLAKE |
| R15 | [1/3] | ⚪ | `deletionPolicy` has no CRD enum, so a typo such as `delete` or `retain` is accepted and silently takes the retain branch. This loses no data, but it can leave PVCs that a same-named Koolna later adopts. The PRD does not require the validation. | apps/koolna-operator/api/v1alpha1/koolna_types.go:75 | general | BLAKE |
| R16 | [1/3] | ⚪ | Confirm generated manifest consistency by running `make manifests generate && git diff --exit-code HEAD -- config/rbac config/crd api` from the operator module. | apps/koolna-operator/config/rbac/role.yaml:30 | 1 | BOB |
| R17 | [1/3] | ⚪ | Envtest has no garbage collector. Real foreground deletion ordering remains outside the PRD's envtest acceptance scope. | apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:196 | 1 | BOB |

## Alice

[ALICE] 🟡 No test sets an unknown non-empty deletionPolicy, so the fail-safe "any other value retains" (design item 5) is unguarded: a mutant using `!= Retain` to delete passes every current test and would delete data on a typo like "retain" (the CRD has no enum); add a Retain-deletion entry with such a value | File: apps/koolna-operator/internal/controller/koolna_controller.go:320 | Task: 1
[ALICE] 🟡 `createOwnershipKoolna` cleanup reimplements the `cleanupKoolna` closure (apps/koolna-operator/internal/controller/koolna_controller_test.go:52), which the design names for teardown; lift `cleanupKoolna` to package level and call it from `DeferCleanup` | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:73 | Task: 1
[ALICE] ⚪ Two new error branches are untested: a `releasePVCs` failure on the live-reconcile path (the injected failures all run on a deleted CR, so swallowing the error here would pass) and the tolerated NotFound from `r.Delete` at line 324 | File: apps/koolna-operator/internal/controller/koolna_controller.go:131 | Task: 1
[ALICE] ⚪ Some new or changed tests pass against the pre-change code: PVC sizing (line 209), Pod/Service ownership (line 220), invalid spec creates no PVCs (line 234), the Delete-policy entries (lines 375 and 445) and the added nil DeletionTimestamp asserts in koolna_controller_test.go; most are deliberate invariant guards, but the sizing test covers nothing this diff changes and can be dropped | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:209 | Task: 1
[ALICE] ⚪ With the PVC ownerRefs gone, GC no longer backstops a PVC the cached `Get` has not seen yet (NotFound, finalizer removed, PVC leaks); calling `r.Delete` on a name/namespace-only PVC with `client.IgnoreNotFound` closes this and drops the nested if/else (the design contract currently says Get then Delete) | File: apps/koolna-operator/internal/controller/koolna_controller.go:321 | Task: 1
[ALICE] ⚪ Guardrails are now stale: line 11 still lists the PVC ownerRef problem as an open gap (PRD 00029), and line 16 says only the workspace PVC must survive under Retain, while the code and tests now keep the cache PVC too; the design review log asked to update these with this change | File: CLAUDE.md:16 | Task: 1
[ALICE] ⚪ README says `kubectl delete koolna` wipes the cache PVC, which is no longer true under `deletionPolicy: Retain`; qualify it as line 60 does | File: apps/koolna-session-manager/README.md:52 | Task: general
[ALICE] ⚪ `Reconcile` spans lines 79-189, over the 50-line limit; it was already over and this diff adds 6 lines | File: apps/koolna-operator/internal/controller/koolna_controller.go:79 | Task: general
[ALICE] ⚪ Changed files exceed the 800-line limit, both already over before this diff: koolna_controller.go (1128 lines) and koolna_controller_test.go (1778 lines) | File: apps/koolna-operator/internal/controller/koolna_controller.go:1 | Task: general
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
R12: fail
R13: fail

## Blake

[BLAKE] ⚪ `releasePVCs` runs before every other reconcile step, so any PVC Get/Update error (a transient write conflict, or a ClusterRole without `update` on PVCs) sets the Koolna to `Failed`, clears PodName/IP/PVCName, and blocks pod create, suspend and Service until it clears. The CHANGELOG warns only to apply the ClusterRole first. | File: apps/koolna-operator/internal/controller/koolna_controller.go:131 | Task: Phase 0
[BLAKE] ⚪ The Delete branch removes PVCs by name only, with no label or ownership check. With an empty `deletionPolicy`, a hand-made PVC named `<koolna>-workspace` or `<koolna>-cache` is destroyed. This matches the PRD and is documented in the README and CHANGELOG. | File: apps/koolna-operator/internal/controller/koolna_controller.go:320 | Task: Phase 0
[BLAKE] ⚪ `deletionPolicy` has no CRD enum, so a typo such as `delete` or `retain` is accepted and silently takes the retain branch. This loses no data, but it can leave PVCs that a same-named Koolna later adopts. The PRD does not require the validation. | File: apps/koolna-operator/api/v1alpha1/koolna_types.go:75 | Task: general
[BLAKE] ⚪ Project guardrails are stale: this bug is still marked as an open gap (PRD 00029), and line 16 says the cache-PVC wipe on CR delete is by design with only the workspace PVC surviving `Retain`. The code and the PRD Must-have now keep both PVCs under `Retain`. | File: CLAUDE.md:11 | Task: general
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
- [BOB] 🟠 Starting the upgraded operator does not guarantee migration has finished. Foreground deletion can still destroy legacy PVCs. Tell users to verify both PVCs have no Koolna owner reference before deletion. | File: apps/koolna-operator/CHANGELOG.md:42 | Task: 1
- [BOB] 🟡 The Delete branch nests Get and Delete error handling. Use the same early-continue pattern as releasePVCs and client.IgnoreNotFound for Delete. | File: apps/koolna-operator/internal/controller/koolna_controller.go:322 | Task: 1
- [BOB] 🟡 Test teardown duplicates cleanupKoolna and discards every deletion and reconciliation error. Reuse the existing helper and surface unexpected cleanup failures. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:76 | Task: 1
- [BOB] 🟡 The workspace sizing test passes against the old implementation and covers unrelated behavior. Remove it from this change. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:209 | Task: 1
- [BOB] 🟡 The Retain deletion tests check presence and deletion timestamps but permit replacement PVCs with lost data. Record both original UIDs and assert they remain unchanged. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:361 | Task: 1
- [BOB] 🟡 No test covers an unrecognized non-empty deletionPolicy. Add a table entry that verifies both legacy PVCs survive and lose their Koolna owner references. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:334 | Task: 1
- [BOB] 🟡 No test covers a PVC disappearing between Get and Delete. Inject a NotFound response from Delete and assert successful finalizer removal and cleanup of the other PVC. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:419 | Task: 1
- [BOB] 🟡 The new default-policy tests create fresh PVCs only. Pre-create same-name PVCs without owner references and verify an empty policy deletes both adopted claims. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:375 | Task: 1

VERIFY:
- [BOB] ⚪ Confirm generated manifest consistency by running `make manifests generate && git diff --exit-code HEAD -- config/rbac config/crd api` from the operator module. | File: apps/koolna-operator/config/rbac/role.yaml:30 | Task: 1

KNOWN:
- [BOB] ⚪ Envtest has no garbage collector. Real foreground deletion ordering remains outside the PRD's envtest acceptance scope. | File: apps/koolna-operator/internal/controller/koolna_pvc_ownership_test.go:196 | Task: 1

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: fail
R11: pass
R12: pass
R13: pass
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 17 findings
Tests: 162 passed, 0 failed, 0 skipped (suite run this cycle)
