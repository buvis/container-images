---
prd: docs/dev/project-management/prds/wip/00035-webui-exec-surface-hardening-v1.md
review: 2
date: 2026-12-25
head_sha: b3e24595d2b8867d363975084b1b42ca1ca7bf4b
codex_thread_id: 01a2aeb3-8182-7641-b1ba-bdf886a8d29b
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 1b8d0085
  carl: 82fb09b6
---

# Review: 00035-webui-exec-surface-hardening-v1

Diff range: `939f949cd75096db0db7f2d21fd4f2d66a464f80..b3e24595d2b8867d363975084b1b42ca1ca7bf4b`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: incremental, the rework of cycle 1 (tasks 6, 7, 8); Blake judged the whole spec at HEAD. Context pack: ok. Fail-first replay: not run by the tool (pytest only, these suites are Go and vitest).

Consolidation: script output, unchanged. No row is critical or high, and every row has one voice. The high finding of cycle 1 on user information in the repository URL is fixed; Alice reports no open prior finding.

Verification-check queue: none. The build that Bob names in the last row ran in this session and exited 0.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [1/3] | 🟡 | Prior R3 remains partly open. The loader tests call `load` directly, so removing the token-field blur callback leaves every test green. Add a form-level test that blurs the token field and checks the second listing receives the trimmed token. | apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:370 | 7 | BOB |
| R2 | [1/3] | 🟡 | The shared repository pattern accepts URLs containing user information that the handler now rejects. The form shows no validation error and silently clears suggestions. Reject user information before lookup and test that no request runs. | apps/koolna-webui/frontend/src/api/branchLoader.ts:3 | 7 | BOB |
| R3 | [1/3] | 🟡 | The new token matrix repeats every existing invalid-URL case against unchanged validation. Those additional cases pass before the fix and never check whether the typed token appears in the response. Restrict the matrix to the new user-information cases and assert both credential markers are absent. | apps/koolna-webui/handlers/api_branches_test.go:219 | 6 | BOB |
| R4 | [1/3] | 🟡 | Ordinary success tests construct manually controlled promises and wait for timers unnecessarily. Use `mockResolvedValueOnce` for immediate results and reserve `nextListing` for tests that control completion order. | apps/koolna-webui/frontend/src/api/branchLoader.test.ts:45 | 7 | BOB |
| R5 | [1/3] | ⚪ | With a token the git env also gets GIT_CONFIG_NOSYSTEM=1 and GIT_CONFIG_GLOBAL=/dev/null; the spec adds only GIT_CONFIG_COUNT, KEY_0 and VALUE_0. So proxy, CA or insteadOf settings in system or global git config apply to anonymous listings but not to token listings. | apps/koolna-webui/handlers/api.go:591 | general | BLAKE |
| R6 | [1/3] | ⚪ | Behavior beyond the spec: repo URLs with userinfo or an empty hostname are rejected (api.go:613), and GIT_DIR is stripped from the env (api.go:575). The default git call also adds Dir="/", process-group kill and WaitDelay (api.go:65-69). | apps/koolna-webui/handlers/api.go:613 | general | BLAKE |
| R7 | [1/3] | ⚪ | New module not in the spec's repository structure: it drops stale listing responses and clears suggestions without sending a request when the repo URL fails a regex. The spec asks only that fetchBranches pass the typed token. | apps/koolna-webui/frontend/src/api/branchLoader.ts:5 | general | BLAKE |
| R8 | [1/3] | ⚪ | Confirm the extracted loader and its new test compile through the full frontend build with `npm --prefix apps/koolna-webui/frontend run build`. | apps/koolna-webui/frontend/src/api/branchLoader.test.ts:1 | 7 | BOB |

### Auto-dismissed (ledger)

- [BLAKE] ⚪ A cancel or timeout SIGKILLs the process group. If it lands while git-credential-store is rewriting the file, `<credFile>.lock` can survive with the token in it, because the handler removes only credFile. The window is very narrow (from reading the code, not reproduced). | File: apps/koolna-webui/handlers/api.go:622 — single-voice
- [BLAKE] ⚪ Spec gap: a token-less call still reads system and global git config and netrc, so a credential helper there would authenticate a listing the spec calls anonymous. The task text forbids adding GIT_CONFIG_* without a token, and the shipped image has no such config. | File: apps/koolna-webui/handlers/api.go:580 — Requirements conflict inside the PRD: its task text forbids any `GIT_CONFIG_*` variable on a tokenless call, and the reviewed design follows that text. Not reachable today: the shipped image holds no git binary.
- [BLAKE] ⚪ A failed git ls-remote (bad token, unknown repo, timeout) returns 500, while the feature's stated outputs are "branch list or 4xx". | File: apps/koolna-webui/handlers/api.go:632 — single-voice; the reviewed design sets 500.

## Alice

[ALICE] ✅ No issues found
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

## Blake

[BLAKE] ⚪ With a token the git env also gets GIT_CONFIG_NOSYSTEM=1 and GIT_CONFIG_GLOBAL=/dev/null; the spec adds only GIT_CONFIG_COUNT, KEY_0 and VALUE_0. So proxy, CA or insteadOf settings in system or global git config apply to anonymous listings but not to token listings. | File: apps/koolna-webui/handlers/api.go:591 | Task: general
[BLAKE] ⚪ Behavior beyond the spec: repo URLs with userinfo or an empty hostname are rejected (api.go:613), and GIT_DIR is stripped from the env (api.go:575). The default git call also adds Dir="/", process-group kill and WaitDelay (api.go:65-69). | File: apps/koolna-webui/handlers/api.go:613 | Task: general
[BLAKE] ⚪ New module not in the spec's repository structure: it drops stale listing responses and clears suggestions without sending a request when the repo URL fails a regex. The spec asks only that fetchBranches pass the typed token. | File: apps/koolna-webui/frontend/src/api/branchLoader.ts:5 | Task: general
[BLAKE] ⚪ A cancel or timeout SIGKILLs the process group. If it lands while git-credential-store is rewriting the file, `<credFile>.lock` can survive with the token in it, because the handler removes only credFile. The window is very narrow (from reading the code, not reproduced). | File: apps/koolna-webui/handlers/api.go:622 | Task: general
[BLAKE] ⚪ Spec gap: a token-less call still reads system and global git config and netrc, so a credential helper there would authenticate a listing the spec calls anonymous. The task text forbids adding GIT_CONFIG_* without a token, and the shipped image has no such config. | File: apps/koolna-webui/handlers/api.go:580 | Task: general
[BLAKE] ⚪ A failed git ls-remote (bad token, unknown repo, timeout) returns 500, while the feature's stated outputs are "branch list or 4xx". | File: apps/koolna-webui/handlers/api.go:632 | Task: general

B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: fail
B7: fail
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
- [BOB] 🟡 Prior R3 remains partly open. The loader tests call `load` directly, so removing the token-field blur callback leaves every test green. Add a form-level test that blurs the token field and checks the second listing receives the trimmed token. | File: apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:370 | Task: 7
- [BOB] 🟡 The shared repository pattern accepts URLs containing user information that the handler now rejects. The form shows no validation error and silently clears suggestions. Reject user information before lookup and test that no request runs. | File: apps/koolna-webui/frontend/src/api/branchLoader.ts:3 | Task: 7
- [BOB] 🟡 The new token matrix repeats every existing invalid-URL case against unchanged validation. Those additional cases pass before the fix and never check whether the typed token appears in the response. Restrict the matrix to the new user-information cases and assert both credential markers are absent. | File: apps/koolna-webui/handlers/api_branches_test.go:219 | Task: 6
- [BOB] 🟡 Ordinary success tests construct manually controlled promises and wait for timers unnecessarily. Use `mockResolvedValueOnce` for immediate results and reserve `nextListing` for tests that control completion order. | File: apps/koolna-webui/frontend/src/api/branchLoader.test.ts:45 | Task: 7

VERIFY:
- [BOB] ⚪ Confirm the extracted loader and its new test compile through the full frontend build with `npm --prefix apps/koolna-webui/frontend run build`. | File: apps/koolna-webui/frontend/src/api/branchLoader.test.ts:1 | Task: 7

KNOWN:
- (none)

R1: fail
R2: fail
R3: pass
R4: fail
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

Verdict: 8 findings
Tests: 90 passed, 0 failed, 0 skipped (reused from last-verification.json at 764676c)
