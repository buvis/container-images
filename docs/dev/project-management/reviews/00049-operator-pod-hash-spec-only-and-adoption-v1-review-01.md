---
prd: docs/dev/project-management/prds/wip/00049-operator-pod-hash-spec-only-and-adoption-v1.md
review: 1
date: 2026-12-26
head_sha: acbe8fc198386c647945f46ffdab7553eee58937
codex_thread_id: 01a2b03d-118b-7f52-b585-d8b69e830454
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 0a007f9e
  carl: 94d99d3c
---

# Review: 00049-operator-pod-hash-spec-only-and-adoption-v1

Diff range: `51699abbed2c51550af6e6d7fbf5c2d2287191f0..acbe8fc198386c647945f46ffdab7553eee58937`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run; the range has no frontend file. The retry has dispatch row af765923.

Reviewed: full, tasks 1 to 3. Context pack: ok. Fail-first replay: not run (no replay command for Go). Tautological-shape check: 0 Python test files.

Consolidation: the script ran and printed 14 rows. The orchestrator then merged by hand one Alice row and one Bob row that name the same untested NotFound branch (R2). This table has 13 rows.

Not run: `make test` (its controller-gen download is denied here). The gate is `go test` over api, cmd and internal with the envtest 1.36 binaries of the main checkout. The range changes no API type.

Verification-check queue: none. Bob's two VERIFY items (R11, R12) were not queued: command shape (each needs a temporary code change before the test run). Neither negative control was run in this cycle.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [3/3] | 🟡 | The README states only one of the three restart rules (a new default image restarts nothing). It does not say that a pod-shaping spec edit, `spec.images` included, recreates the pod, or that an operator upgrade adopts older pods without a restart. The diff also removed "A spec edit that affects the pod recreates it", which is still true. The PRD must-have and success criterion require README and CHANGELOG to state what restarts and what does not. Add one sentence for each of the two missing rules | apps/koolna-operator/README.md:129 | 3 | ALICE, BLAKE, BOB |
| R2 | [2/3] | 🟡 | The adoption patch handles NotFound explicitly, but the error tests cover only Conflict and Forbidden. Delete the pod through `adoptRunPatch` before the patch reaches the API server. Assert successful reconciliation, no immediate replacement and successful creation on the next reconcile. | apps/koolna-operator/internal/controller/converge.go:66 | 2 | ALICE, BOB |
| R3 | [1/3] | 🟡 | The override test also passes with the old resolved-image hash because the override differs from the default. Add a case that explicitly pins the current default and expects a new UID. This distinguishes an override edit from an effective image change. | apps/koolna-operator/internal/controller/koolna_converge_test.go:279 | 1 | BOB |
| R4 | [1/3] | 🟡 | The default-image test checks the retained session-manager image but omits the retained git-clone image. Compare `kept.Spec.InitContainers` with `old.Spec.InitContainers` before the spec edit. Kubernetes permits image updates without changing the pod UID. | apps/koolna-operator/internal/controller/koolna_converge_test.go:267 | 1 | BOB |
| R5 | [1/3] | 🟡 | The running-pod status test excludes three phases but accepts unrelated phases, including Suspended. Assert the exact expected phase for the seeded pod status. | apps/koolna-operator/internal/controller/koolna_adopt_test.go:160 | 2 | BOB |
| R6 | [1/3] | 🟡 | `convergeExpectAdopted` already compares all annotations, labels and owner references against the original pod. Remove the repeated individual assertions from the unrelated-metadata test and retain its fixture and helper call. | apps/koolna-operator/internal/controller/koolna_adopt_test.go:177 | 2 | BOB |
| R7 | [1/3] | 🟡 | The upgraded image references are constructed twice in the adoption and default-image tests. Extract one shared test helper that configures the upgraded reconciler from a supplied client. | apps/koolna-operator/internal/controller/koolna_adopt_test.go:52 | general | BOB |
| R8 | [1/3] | ⚪ | The CHANGELOG says "a pod-shaping spec field (`spec.images` included)" but never lists the fields, although the docs task asks for the PRD 00034 list. A reader cannot tell which edits restart (for example `shell` or `resources`) and which do not (`storage`, `cacheSize`, `cacheStorageClass`, `deletionPolicy`) | apps/koolna-operator/CHANGELOG.md:21 | 4 | BLAKE |
| R9 | [1/3] | ⚪ | Adoption uses `client.MergeFromWithOptions(..., MergeFromWithOptimisticLock{})`, not the specified plain `client.MergeFrom`. Any concurrent pod write, including a kubelet status update, therefore makes adoption return a conflict and wait for a retry. No restart or data loss results, and the adopt tests assert the conflict behaviour | apps/koolna-operator/internal/controller/converge.go:63 | 2 | BLAKE |
| R10 | [1/3] | ⚪ | The changelog limits deferred edits to those made before the upgrade. Adoption also records edits made after upgrade but before the first successful adoption. Describe the cutoff as adoption. | apps/koolna-operator/CHANGELOG.md:21 | 3 | BOB |
| R11 | [1/3] | ⚪ | The supplied task report lacks the required negative-control result. Restore resolved images as hash inputs temporarily and run the Ginkgo spec matching `a new default image does not restart a running pod`. Confirm failure on the retained UID or write assertions. | apps/koolna-operator/internal/controller/koolna_converge_test.go:252 | 1 | BOB |
| R12 | [1/3] | ⚪ | The supplied task report lacks the adoption fail-first result. Run the changed adoption table against the Phase 0 implementation and confirm the missing-annotation case fails because the reconciler deletes the pod. | apps/koolna-operator/internal/controller/koolna_converge_test.go:359 | 2 | BOB |
| R13 | [1/3] | ⚪ | The separate adoption test file departs from the design's edits-only placement. It preserves the controller package boundary and keeps the existing convergence suite manageable. Moving it adds no behavioral coverage. | apps/koolna-operator/internal/controller/koolna_adopt_test.go:1 | 2 | BOB |

## Alice

Two findings: R1, R2.

R1: fail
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

Three findings: R1, R8, R9.

B1: fail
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

FIX: R1, R2, R3, R4, R5, R6, R7, R10. VERIFY: R11, R12. KNOWN: R13.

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

Verdict: 13 findings
Tests: 234 passed, 0 failed, 0 skipped (suite run this cycle)
