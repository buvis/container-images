---
prd: docs/dev/project-management/prds/wip/00040-ci-reusable-build-workflow-v1.md
review: 1
date: 2026-12-26
head_sha: ca4aaa295ae10c7719b15fa09a84f7716059481a
codex_thread_id: 01a2af8f-85f4-7263-b333-d47aa8bff04b
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 0a7675c6
  carl: c7d75421
---

# Review: 00040-ci-reusable-build-workflow-v1

Diff range: `bfe79e08e443e30443a2ff545a6480dc5e0a2aa6..ca4aaa295ae10c7719b15fa09a84f7716059481a`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run.

Reviewed: full, 4 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, this suite is bats). Tautological-shape check: Python only, no test here was checked.

Verification-check queue: none. Bob's one VERIFY item (R5) is not queued: it names no single local command, it needs a real pull request and release run.

Test gate: bats tests/shell/. yamllint on .github/workflows and .github/actions also exited 0.

Blake downloaded both goss v0.3.16 files and confirmed that the pinned hashes match.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | No test pins the final Build step's push-mode expressions (`push`, `platforms`, the four tags, `cache-from`/`cache-to`, the mise `secrets`) or the release callers' `docker-user`, `docker-pass`, `ghcr-token` and `cache-registry` inputs, and the release path first runs on the merge to `master`; add parity assertions for them | tests/shell/build_image_action.bats:149 | 4 | ALICE, BOB |
| R2 | [1/3] | 🟡 | `job_block` copies the jobs-section and job-block awk from `tests/shell/ci_gate.bats:8`; move one `job_block <workflow> <job>` helper into `tests/shell/lib/common.bash` and use it from both files | tests/shell/build_image_action.bats:71 | 4 | ALICE |
| R3 | [1/3] | 🟡 | The mismatch test depends on English checksum diagnostics and an installed `sha256sum`. Set `LC_ALL=C` and use a `shasum -a 256` compatibility wrapper when `sha256sum` is absent on macOS. | tests/shell/build_image_action.bats:103 | 1 | BOB |
| R4 | [1/3] | 🟡 | `job_block` pipes one awk program into another to select a job. Combine the two state checks in one awk program and retain the `jobs:` boundary. | tests/shell/build_image_action.bats:71 | 4 | BOB |
| R5 | [1/3] | ⚪ | Confirm runtime parity in GitHub Actions. Check a PR changing a stack image with `goss.yaml` for successful GOSS execution and no push. Check the subsequent release run for both registries, four tags and the expected platforms. | .github/actions/build-image/action.yaml:110 | 4 | BOB |

## Alice

[ALICE] 🟡 No test pins the final Build step's push-mode expressions (`push`, `platforms`, the four tags, `cache-from`/`cache-to`, the mise `secrets`) or the release callers' `docker-user`, `docker-pass`, `ghcr-token` and `cache-registry` inputs, and the release path first runs on the merge to `master`; add parity assertions for them | File: tests/shell/build_image_action.bats:149 | Task: 4
[ALICE] 🟡 `job_block` copies the jobs-section and job-block awk from `tests/shell/ci_gate.bats:8`; move one `job_block <workflow> <job>` helper into `tests/shell/lib/common.bash` and use it from both files | File: tests/shell/build_image_action.bats:71 | Task: 4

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

Bob failed R7 and R8 but raised no issue line for them, so they have no table row.

FIX:
- [BOB] 🟡 The parity tests check caller inputs but never check that the final build consumes `push`, or that both builds conditionally forward the mise token and cache settings. Add assertions for these expressions and the release-only platforms and tags. | File: tests/shell/build_image_action.bats:149 | Task: 4
- [BOB] 🟡 The mismatch test depends on English checksum diagnostics and an installed `sha256sum`. Set `LC_ALL=C` and use a `shasum -a 256` compatibility wrapper when `sha256sum` is absent on macOS. | File: tests/shell/build_image_action.bats:103 | Task: 1
- [BOB] 🟡 `job_block` pipes one awk program into another to select a job. Combine the two state checks in one awk program and retain the `jobs:` boundary. | File: tests/shell/build_image_action.bats:71 | Task: 4

VERIFY:
- [BOB] ⚪ Confirm runtime parity in GitHub Actions. Check a PR changing a stack image with `goss.yaml` for successful GOSS execution and no push. Check the subsequent release run for both registries, four tags and the expected platforms. | File: .github/actions/build-image/action.yaml:110 | Task: 4

KNOWN:
- (none)

R1: fail
R2: pass
R3: pass
R4: pass
R6: pass
R7: fail
R8: fail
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
Tests: 103 passed, 0 failed, 0 skipped (suite run this cycle)
