---
prd: docs/dev/project-management/prds/wip/00035-webui-exec-surface-hardening-v1.md
review: 1
date: 2026-12-25
head_sha: 939f949cd75096db0db7f2d21fd4f2d66a464f80
codex_thread_id: 01a2aeb3-8182-7641-b1ba-bdf886a8d29b
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e5714485
  carl: a13b462c
---

# Review: 00035-webui-exec-surface-hardening-v1

Diff range: `38baa06a5778c7c26a3edf460aa1701f3261f387..939f949cd75096db0db7f2d21fd4f2d66a464f80`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: full, 5 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, these suites are Go and vitest). Tautological-shape check: Python only, no test here was checked. Bob got the diff without the generated package-lock.json.

Consolidation: script output (32 rows), then hand-corrected to 29. Paraphrases of one defect were joined: form tests (R3), stale suggestions (R4), client tests (R5), function size (R6), file size (R7). Blake's note on the token-path env (R17) was split from R1, because it is a different point. Some rows are shortened; the full text is in each reviewer's section.

Verification-check queue: R27 and R28. Bob's kustomize check (R26) was run in this session instead, because it needs a reader and not only an exit code.

Not verified: R1, R2 and R8 were read from the code, not reproduced. The frontend build was not run in this cycle.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟠 | An anonymous listing keeps the system and global git config, so a server-level credential helper could answer it. The PRD says a tokenless call runs with no credential config, but it also says that call gets no `GIT_CONFIG_*` variable. | apps/koolna-webui/handlers/api.go:602 | 3 | ALICE, BOB |
| R2 | [1/3] | 🟠 | A repository URL with user information (`https://user:pass@host/repo`) supplies a credential outside the token field, and with a token the stored `x-access-token` entry does not match that user. Reject `u.User != nil` with the existing 400 that does not echo the URL, and test it with and without a token. | apps/koolna-webui/handlers/api.go:585 | 3 | BOB |
| R3 | [2/3] | 🟡 | No test covers the new Create form behavior: the trimmed token handoff, the refetch on token blur, and the stale-response guard. Move the logic that calls listBranches and applies only the latest result into a pure helper that vitest can test without a DOM, and include responses that resolve in reverse order. | apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141 | 4 | ALICE, BOB |
| R4 | [2/3] | 🟡 | When the repo becomes invalid, `fetchBranches` returns without clearing `branches`, so the suggestions of the previous repository stay in the datalist. Clear them. | apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:145 | 4 | BLAKE, BOB |
| R5 | [2/3] | 🟡 | The response and error tests also pass against the old GET `listBranches`, because their fetch stubs ignore the request, and their token matrix cannot affect `parseResponse`. Keep one success case and one error case, and assert the POST contract in them. | apps/koolna-webui/frontend/src/api/koolna.test.ts:55 | 4 | ALICE, BOB |
| R6 | [2/3] | 🟡 | `ListBranches` is 68 lines, over the 50-line limit. Extract the env filtering and credential-file setup into one helper and keep the removal of the file with the handler; behavior stays the same. | apps/koolna-webui/handlers/api.go:573 | 3 | ALICE, BOB |
| R7 | [2/3] | ⚪ | The file `api.go` is 1151 lines, over the 800-line limit; it was 1118 before this change. | apps/koolna-webui/handlers/api.go:39 | 3 | ALICE, BOB |
| R8 | [1/3] | 🟡 | Handlers decode JSON whatever the Content-Type is, so a cross-site form that uses the cached basic-auth of the browser could POST /api/koolnas with an `initCommand`. The NetworkPolicy does not stop it. Read from the code, not tried in a browser. | apps/koolna-webui/handlers/api.go:675 | general | BLAKE |
| R9 | [1/3] | 🟡 | A single JSON decode accepts trailing garbage or a second JSON document. Require EOF after the first object. | apps/koolna-webui/handlers/api.go:575 | 3 | BOB |
| R10 | [1/3] | 🟡 | The error of the credential file removal is discarded. Check it and report the failure without the credential. | apps/koolna-webui/handlers/api.go:609 | 3 | BOB |
| R11 | [1/3] | 🟡 | The GET rejection test accepts a 500 as success. Assert HTTP 405 and zero git calls. | apps/koolna-webui/handlers/api_branches_test.go:240 | 3 | BOB |
| R12 | [1/3] | 🟡 | Failed assertions print whole recorded git calls, with the inherited process environment and the credential content. Report only the call count and the repo. | apps/koolna-webui/handlers/api_branches_test.go:274 | 3 | BOB |
| R13 | [1/3] | 🟡 | The branch fixture builds a dynamic client that the handler never uses. Pass nil. | apps/koolna-webui/handlers/api_branches_test.go:68 | 3 | BOB |
| R14 | [1/3] | 🟡 | `scanner.Err()` is not checked, so a read error can return a partial list with 200. | apps/koolna-webui/handlers/api.go:631 | 3 | BOB |
| R15 | [1/3] | ⚪ | The request body is decoded with no size limit. Wrap it in `http.MaxBytesReader`. | apps/koolna-webui/handlers/api.go:575 | 3 | ALICE |
| R16 | [1/3] | ⚪ | The deadline test gives the fake git 1 s to start its child, so it can fail on a loaded host. | apps/koolna-webui/handlers/api_branches_test.go:581 | 3 | ALICE |
| R17 | [1/3] | ⚪ | The token path adds GIT_CONFIG_NOSYSTEM and GIT_CONFIG_GLOBAL and strips GIT_DIR, which the PRD does not ask for. | apps/koolna-webui/handlers/api.go:616 | 3 | BLAKE |
| R18 | [1/3] | ⚪ | A SIGKILL of the git process group can strand the `.lock` file of git credential-store with the token in it. `os.MkdirTemp` plus `os.RemoveAll` would cover it. | apps/koolna-webui/handlers/api.go:609 | 3 | BLAKE |
| R19 | [1/3] | ⚪ | A git failure answers 500, while the PRD lists the outputs as a branch list or 4xx. | apps/koolna-webui/handlers/api.go:625 | 3 | BLAKE |
| R20 | [1/3] | ⚪ | The new Go tests live in `api_branches_test.go`, not in the `api_test.go` that the PRD names. | apps/koolna-webui/handlers/api_branches_test.go:174 | 3 | BLAKE |
| R21 | [1/3] | ⚪ | The stale-response guard (`latestBranchRequest`) is not in the PRD. | apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141 | 4 | BLAKE |
| R22 | [1/3] | ⚪ | The error frame has no CR/LF, so repeated errors run together on one line and a redraw can overwrite one. | apps/koolna-webui/frontend/src/lib/webtty.ts:75 | 5 | BLAKE |
| R23 | [1/3] | ⚪ | The NetworkPolicy manifest has no `metadata.namespace`, so a direct `kubectl apply -f` of that file could land in another namespace. | apps/koolna-webui/deploy/networkpolicy.yaml:4 | 1 | BLAKE |
| R24 | [1/3] | ⚪ | CI runs Go tests only for koolna-operator, so the webui Go and vitest tests do not run there. | .github/workflows/test.yaml:252 | general | BLAKE |
| R25 | [1/3] | ⚪ | Fetch stubs stay installed after the tests. Restore them with `afterEach(() => vi.unstubAllGlobals())`. | apps/koolna-webui/frontend/src/api/koolna.test.ts:4 | 4 | BOB |
| R26 | [1/3] | ⚪ | Confirm that the rendered NetworkPolicy belongs to `koolna` and keeps both selectors in one peer. | apps/koolna-webui/deploy/networkpolicy.yaml:1 | 1 | BOB |
| R27 | [1/3] | ⚪ | Confirm the manifest acceptance gate with yamllint. | apps/koolna-webui/deploy/networkpolicy.yaml:1 | 1 | BOB |
| R28 | [1/3] | ⚪ | Confirm that both new TypeScript test files compile in the frontend build. | apps/koolna-webui/frontend/package.json:8 | 5 | BOB |
| R29 | [1/3] | ⚪ | NetworkPolicy enforcement depends on the network plugin and the controller labels of the cluster. | apps/koolna-webui/deploy/networkpolicy.yaml:12 | 1 | BOB |

## Alice

[ALICE] 🟡 The new Create form behavior has no test: trimmed-token handoff, refetch on token blur, and the stale-response guard (`latestBranchRequest`). Move the "call listBranches, apply only the latest result" logic into a pure helper that vitest can test without a DOM. | File: apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141 | Task: 4
[ALICE] 🟡 The response and error tests (success lists, non-2xx, non-JSON, malformed JSON, network failure) also pass against the old GET `listBranches`, so they guard none of the change. Their token/no-token matrix cannot affect `parseResponse`. Keep one success case and one error case. | File: apps/koolna-webui/frontend/src/api/koolna.test.ts:56 | Task: 4
[ALICE] 🟡 `ListBranches` is 68 lines, over the 50-line limit. Move the env filtering and credential-file setup into one helper such as `buildGitEnv(token, host) (env, cleanup, err)`, with the handler deferring `cleanup`. | File: apps/koolna-webui/handlers/api.go:573 | Task: 3
[ALICE] ⚪ `api.go` is 1151 lines, over the 800-line limit; it was already 1118 before this change. Moving `ListBranches` and `runGitLsRemote` to `handlers/branches.go` would match `api_branches_test.go` and stop the growth. | File: apps/koolna-webui/handlers/api.go:566 | Task: 3
[ALICE] ⚪ The request body is decoded with no size limit, so wrap it in `http.MaxBytesReader`. | File: apps/koolna-webui/handlers/api.go:575 | Task: 3
[ALICE] ⚪ The tokenless path keeps system and global git config, so a server-level credential helper would answer an "anonymous" listing, while the PRD says "with no credential config". The design chose this and the shipped image has no git, so it is not reachable today. | File: apps/koolna-webui/handlers/api.go:616 | Task: 3
[ALICE] ⚪ The deadline-kill test gives the fake git only 1 s to start its child. On a loaded host the context can expire before `started` exists, and the test then fails with "fake git did not start". Use a longer deadline. | File: apps/koolna-webui/handlers/api_branches_test.go:581 | Task: 3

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

Checks: `go test ./handlers/` passed (cached), vitest passed 25/25, `tsc -p tsconfig.app.json --noEmit` was clean and yamllint on `deploy/` was clean. The `vite build` bundle step was not run: the warden hook blocked the `vite` command and I did not work around it. I changed no files.

[BLAKE] 🟡 Outside this PRD: handlers decode JSON whatever the Content-Type is, so a cross-site form using the browser's cached basic-auth could POST /api/koolnas with an `initCommand`; the NetworkPolicy does not stop it because it arrives through the ingress (from reading the code, not tried in a browser) | File: apps/koolna-webui/handlers/api.go:675 | Task: general
[BLAKE] ⚪ The git env goes beyond the PRD: the token path adds GIT_CONFIG_NOSYSTEM=1 and GIT_CONFIG_GLOBAL=/dev/null, and GIT_DIR is also stripped, so system/global proxy or CA config applies to anonymous listing but not token listing; it is defensible hardening (keeps the token from other credential helpers), so record it in the PRD rather than remove it | File: apps/koolna-webui/handlers/api.go:616 | Task: 3
[BLAKE] ⚪ A narrow leftover-token window: a deadline or cancel SIGKILLs the git process group, which can strand git credential-store's `<credfile>.lock` holding the token, and the handler removes only the credential file itself; `os.MkdirTemp` plus `os.RemoveAll` would cover it | File: apps/koolna-webui/handlers/api.go:609 | Task: 3
[BLAKE] ⚪ A git failure (bad token, unknown repo, unreachable host) answers 500, while the PRD states the outputs are "branch list or 4xx" | File: apps/koolna-webui/handlers/api.go:625 | Task: 3
[BLAKE] ⚪ The new Go tests live in `api_branches_test.go`, not in the `api_test.go` that the PRD's repository structure names | File: apps/koolna-webui/handlers/api_branches_test.go:174 | Task: 3
[BLAKE] ⚪ The stale-response guard (`latestBranchRequest`) is not in the PRD; also, blurring with an invalid repo returns without clearing `branches`, so another repository's suggestions stay in the datalist | File: apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141 | Task: 4
[BLAKE] ⚪ The error frame is written with no CR/LF, so repeats from each 3s reconnect run together on one line, and a mid-session error is drawn at the cursor and can be overwritten by the reconnect redraw; the PRD asks for the text as received, so this limit comes from the spec | File: apps/koolna-webui/frontend/src/lib/webtty.ts:75 | Task: 5
[BLAKE] ⚪ `networkpolicy.yaml` has no `metadata.namespace: koolna`, unlike the deployment, service and ingress; kustomize sets it, but `kubectl apply -f` on this file alone would protect nothing in `koolna` if the current namespace differs | File: apps/koolna-webui/deploy/networkpolicy.yaml:4 | Task: 1
[BLAKE] ⚪ Outside this PRD: CI runs Go tests only for koolna-operator, so neither the new webui Go tests nor the vitest files run in CI and nothing locks this behaviour there | File: .github/workflows/test.yaml:252 | Task: 6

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
- [BOB] 🟠 Anonymous requests can still use system or global Git credential helpers because configuration isolation applies only when a token is present. Extend isolation to anonymous calls and update the conflicting environment contract and tests. | File: apps/koolna-webui/handlers/api.go:602 | Task: 3
- [BOB] 🟠 Repository URLs containing user information can supply credentials independently of the token field. Reject `u.User != nil` and test both request modes. | File: apps/koolna-webui/handlers/api.go:585 | Task: 3
- [BOB] 🟡 A single JSON decode accepts trailing garbage or additional JSON documents. Require EOF after the first object and test rejection before Git runs. | File: apps/koolna-webui/handlers/api.go:575 | Task: 3
- [BOB] 🟡 Credential removal errors are silently discarded. Check removal errors and report cleanup failures without exposing credentials. | File: apps/koolna-webui/handlers/api.go:609 | Task: 3
- [BOB] 🟡 The request counter prevents older responses from replacing newer responses but leaves previous branch suggestions visible when the repository becomes invalid. Clear suggestions and invalidate pending requests when the repository changes. | File: apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141 | Task: 4
- [BOB] 🟡 No component test covers token trimming, token blur, or overlapping branch requests. Add a form test with controlled promises that resolve in reverse order. | File: apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141 | Task: 4
- [BOB] 🟡 Response-only client tests also pass against the previous GET implementation because their fetch stubs ignore request arguments. Consolidate redundant cases and assert the POST contract in retained cases. | File: apps/koolna-webui/frontend/src/api/koolna.test.ts:55 | Task: 4
- [BOB] 🟡 The GET rejection test accepts an internal server error as success. Assert HTTP 405 and zero Git calls. | File: apps/koolna-webui/handlers/api_branches_test.go:230 | Task: 3
- [BOB] 🟡 Failed assertions print complete recorded Git calls, including the inherited process environment and credential contents. Report only the call count and repository identifiers. | File: apps/koolna-webui/handlers/api_branches_test.go:269 | Task: 3
- [BOB] 🟡 The branch fixture constructs a dynamic Kubernetes client that the handler never uses. Pass nil as the existing default-runner tests do and remove the unused fixture dependencies. | File: apps/koolna-webui/handlers/api_branches_test.go:68 | Task: 3
- [BOB] 🟡 ListBranches combines request validation, credential preparation, Git execution and response parsing beyond the function-size limit. Extract credential preparation while preserving cleanup ownership. | File: apps/koolna-webui/handlers/api.go:573 | Task: 3
- [BOB] 🟡 The branch scanner ignores read errors and can return an incomplete successful response. Check `scanner.Err()` before sorting and add a regression test. | File: apps/koolna-webui/handlers/api.go:631 | Task: 3
- [BOB] ⚪ Fetch stubs remain installed after tests. Restore globals with `afterEach(() => vi.unstubAllGlobals())`, matching the terminal tests. | File: apps/koolna-webui/frontend/src/api/koolna.test.ts:4 | Task: 4

VERIFY:
- [BOB] ⚪ Confirm the rendered NetworkPolicy belongs to `koolna` and retains both selectors in one peer. Run `kubectl kustomize apps/koolna-webui/deploy` and inspect the resulting NetworkPolicy. | File: apps/koolna-webui/deploy/networkpolicy.yaml:1 | Task: 1
- [BOB] ⚪ Confirm the manifest acceptance gate with `yamllint -c .github/yamllint.config.yaml apps/koolna-webui/deploy`. | File: apps/koolna-webui/deploy/networkpolicy.yaml:1 | Task: 1
- [BOB] ⚪ Confirm both new TypeScript test files compile in the image build with `npm --prefix apps/koolna-webui/frontend run build`. | File: apps/koolna-webui/frontend/package.json:8 | Task: 5

KNOWN:
- [BOB] ⚪ The existing API handler file exceeds the 800-line limit. Splitting unrelated Kubernetes endpoints would exceed this incremental hardening review. | File: apps/koolna-webui/handlers/api.go:39 | Task: general
- [BOB] ⚪ NetworkPolicy enforcement depends on the deployment's network plugin and controller labels. Cluster configuration belongs to the deployment repository and is outside this manifest-only change. | File: apps/koolna-webui/deploy/networkpolicy.yaml:12 | Task: 1

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: pass
R9: fail
R10: fail
R11: pass
R12: fail
R13: fail
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 29 findings
Tests: 68 passed, 0 failed, 0 skipped (reused from last-verification.json at 3ed5fbd)
