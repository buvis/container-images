---
prd: docs/dev/project-management/prds/wip/00060-koolna-report-a-refused-edit-without-losing-the-pod-v1.md
review: 2
date: 2026-12-26
head_sha: 8eb0c7a46d18060c0f32f54d3ed4e0074a4e516b
codex_thread_id: 01a2b407-3d5e-71c3-80c1-c8e1fabea31d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 49d89626
  carl: 2ca80813
---

# Review: 00060-koolna-report-a-refused-edit-without-losing-the-pod-v1

Diff range: `1327b7fc31aa80dde77d7972a691ceec897f0172..8eb0c7a46d18060c0f32f54d3ed4e0074a4e516b`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The retry has dispatch row a4eaec98. The frontend lens did not run in either cycle; the rework diff has no frontend file.

Reviewed: incremental, the rework of cycle 1 (tasks 4 and 5). Context pack: ok. Bob got the code diff inlined without the loop bookkeeping files under docs/dev.

Prior findings: no reviewer reports a cycle-1 rework finding (R1, R2, R4) as open.

Not run: a browser check of the new error text, and the changelog lint. The fail-first replay did not run (pytest only), and the tautological-shape check covered no file.

Consolidation: the script printed 6 rows. Two rows were the same defect at koolna_controller_test.go:1366 (Alice low, Bob medium) and were merged by hand as R1. That leaves 5 rows.

Verification-check queue: none.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | The credential regression test claims that appending ` $(id)` makes the URL unparsable. Go accepts these characters in a URL path. Use an invalid percent escape such as `%zz` to exercise the intended malformed URL case. | apps/koolna-operator/internal/controller/koolna_controller_test.go:1366 | 4 | ALICE, BOB |
| R2 | [1/3] | ⚪ | The rework grew this file from 799 to 813 lines, past the 800-line limit. Move `TestKoolnaResponses_ReturnStatusLastErrorAndOmitItWhenEmpty` into its own file, for example `handlers/api_lasterror_test.go` | apps/koolna-webui/handlers/api_test.go:449 | 5 | ALICE |
| R3 | [1/3] | ⚪ | The rewritten lastError test is 51 lines (449-499), past the 50-line limit; it was 37 before the rework. Writing the `spec` map literal at line 466 on one line brings it to 47 | apps/koolna-webui/handlers/api_test.go:449 | 5 | ALICE |
| R4 | [1/3] | ⚪ | Previously stored validation errors can still contain rejected URLs until the operator updates status. Qualify the changelog entry and advise upgrading the operator before deploying the webui. | apps/koolna-operator/CHANGELOG.md:42 | 4 | BOB |
| R5 | [1/3] | ⚪ | The controller test file already exceeds 800 lines. Splitting the existing suite exceeds the scope of this credential regression fix. | apps/koolna-operator/internal/controller/koolna_controller_test.go:1358 | 4 | BOB |

## Alice

[ALICE] ⚪ The rework grew this file from 799 to 813 lines, past the 800-line limit. Move `TestKoolnaResponses_ReturnStatusLastErrorAndOmitItWhenEmpty` into its own file, for example `handlers/api_lasterror_test.go` | File: apps/koolna-webui/handlers/api_test.go:449 | Task: 5
[ALICE] ⚪ The rewritten lastError test is 51 lines (449-499), past the 50-line limit; it was 37 before the rework. Writing the `spec` map literal at line 466 on one line brings it to 47 | File: apps/koolna-webui/handlers/api_test.go:449 | Task: 5
[ALICE] ⚪ The comment says the `carol` value does not parse as a URL, but `net/url` accepts a space in the path, so it parses and the unparseable case is not exercised. The fix itself is unaffected because the message no longer includes the value. Use a suffix that fails to parse, such as `%zz`, or drop the comment and the case | File: apps/koolna-operator/internal/controller/koolna_controller_test.go:1366 | Task: 4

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

[BLAKE] ✅ No issues found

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
- [BOB] 🟡 The credential regression test claims that appending ` $(id)` makes the URL unparsable. Go accepts these characters in a URL path. Use an invalid percent escape such as `%zz` to exercise the intended malformed URL case. | File: apps/koolna-operator/internal/controller/koolna_controller_test.go:1366 | Task: 4
- [BOB] ⚪ Previously stored validation errors can still contain rejected URLs until the operator updates status. Qualify the changelog entry and advise upgrading the operator before deploying the webui. | File: apps/koolna-operator/CHANGELOG.md:42 | Task: 4

VERIFY:
- (none)

KNOWN:
- [BOB] ⚪ The controller test file already exceeds 800 lines. Splitting the existing suite exceeds the scope of this credential regression fix. | File: apps/koolna-operator/internal/controller/koolna_controller_test.go:1358 | Task: 4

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
R13: fail
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 5 findings
Tests: 457 passed, 0 failed, 0 skipped (reused from last-verification.json at d0e552d)
