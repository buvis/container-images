---
prd: docs/dev/project-management/prds/wip/00030-ci-fail-closed-test-gate-v1.md
review: 1
date: 2026-12-24
head_sha: 48610d363c1081dc6c7dd210aff16ad56d510b63
codex_thread_id: 01a2aa2f-6cbe-7cf2-b4c7-110fd4f240fb
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: edb9b542
  carl: 2717613b
---

# Review: 00030-ci-fail-closed-test-gate-v1

Diff range: `d4aba4e699ea6a611209ba544643bfcefd7d1a12..48610d363c1081dc6c7dd210aff16ad56d510b63`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: full, 1 completed task. Context pack: ok. Fail-first replay: not run (the replay tool is pytest only, this suite is bats). Tautological-shape check: no findings.

Consolidation: script output, then hand-merged. The script left Alice's and Blake's `continue-on-error` finding split; it is R2 here. R1's wording drops Alice's code sample (kept in her section) because its pipes break the table.

Verification: Bob's VERIFY item (R5) was run in this review: `yamllint -c .github/yamllint.config.yaml .github/workflows/test.yaml` exited 0 with no output. No verification-check queue was written.

Not verified: the behavior of the gate on GitHub Actions. The PRD defers that to the next real CI run.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | `job_block` repeats the `jobs:` section scan that `jobs_section` already does. Pipe `jobs_section` into its awk filter and remove the duplicate section tracking (same behavior, one place that finds the section). | tests/shell/ci_gate.bats:16 | 1 | ALICE, BOB |
| R2 | [2/3] | ⚪ | The gate tests still pass if `continue-on-error: true` is added to the gate step or to a needed job, which would turn "Test" green despite a failed job. Assert that the workflow has no `continue-on-error` there. The current workflow has no such setting. | tests/shell/ci_gate.bats:51 | 1 | ALICE, BLAKE |
| R3 | [2/3] | ⚪ | Tests 3 ("gate always runs under the required check name") and 4 ("changes job cannot be skipped") pass against the pre-change workflow, which fails rubric rule R2 as literally worded. The design asks for both as invariant guards and each can still fail if its invariant is broken; both reviewers recommend keeping them. | tests/shell/ci_gate.bats:64 | 1 | ALICE, BOB |
| R4 | [1/3] | 🟡 | The `changes` guard misses valid YAML such as `if : false`. Allow whitespace before the colon for both guarded keys. | tests/shell/ci_gate.bats:76 | 1 | BOB |
| R5 | [1/3] | ⚪ | Confirm the required workflow lint with `yamllint -c .github/yamllint.config.yaml .github/workflows/test.yaml`. | .github/workflows/test.yaml:279 | 1 | BOB |

## Alice

[ALICE] 🟡 `job_block` repeats the `jobs:` section scan that `jobs_section` already does. Replace its body with `jobs_section | awk -v header="  $1:" '/^  [A-Za-z0-9_-]+:$/ { inside = ($0 == header); next } inside'` (same behavior, one place that finds the section). | File: tests/shell/ci_gate.bats:16 | Task: 1
[ALICE] ⚪ Tests 3 ("gate always runs under the required check name") and 4 ("changes job cannot be skipped") pass against the pre-change workflow, which fails R2 as literally worded. The design asks for both as invariant guards and each can still fail if its invariant is broken, so I recommend keeping them and recording this as accepted. | File: tests/shell/ci_gate.bats:64 | Task: 1
[ALICE] ⚪ The gate test still passes if `continue-on-error: true` is added to the gate step, which would turn "Test" green despite a failed job. Also assert that the `test-success` block has no `continue-on-error` line. | File: tests/shell/ci_gate.bats:51 | Task: 1
R1: pass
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

## Blake

[BLAKE] ⚪ The gate tests do not reject `continue-on-error: true` on the gate step or on a needed job (tests/shell/ci_gate.bats:51). Either edit would let a failure pass while the tests stay green; the current workflow has no such setting | File: tests/shell/ci_gate.bats:51 | Task: general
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
- [BOB] 🟡 The `changes` guard misses valid YAML such as `if : false`. Allow whitespace before the colon for both guarded keys. | File: tests/shell/ci_gate.bats:76 | Task: 1
- [BOB] 🟡 `job_block` duplicates the `jobs:` section parser. Pipe `jobs_section` into its AWK filter and remove the duplicate section tracking. | File: tests/shell/ci_gate.bats:17 | Task: 1

VERIFY:
- [BOB] ⚪ Confirm the required workflow lint with `yamllint -c .github/yamllint.config.yaml .github/workflows/test.yaml`. | File: .github/workflows/test.yaml:279 | Task: 1

KNOWN:
- [BOB] ⚪ Tests 3 and 4 pass against the original workflow. They protect unchanged invariants explicitly required by the design, so changing them solely to satisfy the fail-first rubric would weaken the review. | File: tests/shell/ci_gate.bats:64 | Task: 1

R1: pass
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
Tests: 31 passed, 0 failed, 1 skipped (suite run this cycle)
