---
prd: docs/dev/project-management/prds/wip/00039-webui-operator-type-drift-elimination-v1.md
review: 1
date: 2026-12-26
head_sha: 7c86f684790e8d225d129719d01190fa5ba43990
codex_thread_id: 01a2af76-1885-75a2-a755-7b10997ac5a3
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: a5a62fba
  carl: a9342bbd
---

# Review: 00039-webui-operator-type-drift-elimination-v1

Diff range: `e756142dce0096bb3bc2c73dfc6dc878f565ce5d..7c86f684790e8d225d129719d01190fa5ba43990`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run.

Reviewed: full, 3 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, these suites are Go and vitest). Tautological-shape check: Python only, no test here was checked.

Verification-check queue: none (Bob's VERIFY bucket is empty).

Test gate: webui go build, vet and test, plus npm build, lint and test.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | The webui guardrail is now false: it says the webui hand-mirrors the operator CRD in `k8s/types.go` (deleted by this work), advises importing operator types (rejected by the PRD) and still lists PRD 00039 as an open gap. Every agent session loads it. Rewrite it to say that phases come from `phases.gen.ts`, refreshed and checked by `go test -count=1 ./k8s/` (not run in CI), and that handlers address CR fields by string path. | CLAUDE.md:29 | general | ALICE, BLAKE |
| R2 | [2/3] | 🟡 | No test covers the new `Object.hasOwn` fallback in `badgeStyle`, so a revert to `??` (which lets a dynamic phase such as `constructor` skip the bootstrapping style) would pass tests, build and lint. The task contract bars exporting `badgeStyle` only for a test and I found no component test harness, so the gap is minor. | apps/koolna-webui/frontend/src/components/KoolnaList.tsx:29 | 3 | ALICE, BOB |
| R3 | [1/3] | 🟡 | `renderPhasesTS` inserts unescaped Go string values into TypeScript literals. An apostrophe breaks generation, and a backslash can silently change the phase value. Escape TypeScript literals while preserving the current four-line output. Add regression cases for both characters. | apps/koolna-webui/k8s/phases_sync_test.go:106 | 2 | BOB |
| R4 | [1/3] | 🟡 | `phaseValue` traverses `spec.Names` separately for prefix detection and diagnostic names. Collect both in one loop and remove the `slices` import. | apps/koolna-webui/k8s/phases_sync_test.go:74 | 2 | BOB |
| R5 | [1/3] | ⚪ | CI does not run the webui phase sync test. The PRD explicitly accepts local and loop enforcement and excludes CI changes. | apps/koolna-webui/k8s/phases_sync_test.go:23 | general | BOB |

## Alice

[ALICE] 🟡 The webui guardrail is now false: it says the webui hand-mirrors the operator CRD in `k8s/types.go` (deleted by this work), advises importing operator types (rejected by the PRD) and still lists PRD 00039 as an open gap. Every agent session loads it. Rewrite it to say that phases come from `phases.gen.ts`, refreshed and checked by `go test -count=1 ./k8s/` (not run in CI), and that handlers address CR fields by string path. | File: CLAUDE.md:29 | Task: general
[ALICE] ⚪ No test covers the new `Object.hasOwn` fallback in `badgeStyle`, so a revert to `??` (which lets a dynamic phase such as `constructor` skip the bootstrapping style) would pass tests, build and lint. The task contract bars exporting `badgeStyle` only for a test and I found no component test harness, so the gap is minor. | File: apps/koolna-webui/frontend/src/components/KoolnaList.tsx:29 | Task: 3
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

## Blake

[BLAKE] ⚪ The project guardrail still says webui hand-mirrors the operator CRD in `k8s/types.go` and lists this as an open gap (PRD 00039), but this change deletes that file and generates the phase union, so agents that load the guardrail get a false instruction | File: CLAUDE.md:29 | Task: general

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
- [BOB] 🟡 `renderPhasesTS` inserts unescaped Go string values into TypeScript literals. An apostrophe breaks generation, and a backslash can silently change the phase value. Escape TypeScript literals while preserving the current four-line output. Add regression cases for both characters. | File: apps/koolna-webui/k8s/phases_sync_test.go:106 | Task: 2
- [BOB] 🟡 The new `Object.hasOwn` fallback lacks a regression test. Render `KoolnaList` with `constructor` and an ordinary bootstrap step. Assert both receive the bootstrapping style without exporting `badgeStyle`. | File: apps/koolna-webui/frontend/src/components/KoolnaList.tsx:28 | Task: 3
- [BOB] 🟡 `phaseValue` traverses `spec.Names` separately for prefix detection and diagnostic names. Collect both in one loop and remove the `slices` import. | File: apps/koolna-webui/k8s/phases_sync_test.go:74 | Task: 2

VERIFY:
- (none)

KNOWN:
- [BOB] ⚪ CI does not run the webui phase sync test. The PRD explicitly accepts local and loop enforcement and excludes CI changes. | File: apps/koolna-webui/k8s/phases_sync_test.go:23 | Task: general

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

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 5 findings
Tests: 137 passed, 0 failed, 0 skipped (reused from last-verification.json at 351728e)
