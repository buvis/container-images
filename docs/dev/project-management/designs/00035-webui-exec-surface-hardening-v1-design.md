# Design: harden the koolna-webui unauthenticated exec surface (PRD 00035)

## Architecture fit

All work lands in `apps/koolna-webui`: deploy manifests (kustomize), the Go REST layer (`handlers/api.go`) and the React frontend. The operator, session-manager and CRD are untouched. The terminal proxy (`handlers/terminal.go`) is untouched.

## Module placement

| Path | Change |
|------|--------|
| `deploy/networkpolicy.yaml` | new |
| `deploy/kustomization.yaml` | add `networkpolicy.yaml` to `resources` |
| `handlers/api.go` | route and `ListBranches` rewrite, `gitLsRemote` field |
| `handlers/api_test.go` | two updated tests, two new tests |
| `frontend/package.json`, `package-lock.json` | `vitest` 5.1.2, `test` script |
| `frontend/src/api/koolna.ts`, `koolna.test.ts` (new) | POST `listBranches` |
| `frontend/src/components/KoolnaCreate.tsx` | pass the typed token |
| `frontend/src/lib/webtty.ts`, `webtty.test.ts` (new) | string frames |
| `CHANGELOG.md` | `### Security` and `### Fixed` under `[Unreleased]` |

All paths are under `apps/koolna-webui/`.

## Interfaces & contracts

NetworkPolicy `koolna-webui` (`networking.k8s.io/v1`, no `metadata.namespace`; kustomize sets `koolna`):

- `spec.podSelector.matchLabels`: `app: koolna-webui`
- `spec.policyTypes: [Ingress]`
- one `ingress` rule: one `from` element holding both `namespaceSelector.matchLabels` `kubernetes.io/metadata.name: kube-tools` and `podSelector.matchLabels` `app.kubernetes.io/name: ingress-nginx`; `ports`: `protocol: TCP`, `port: 8080`

Go (`handlers/api.go`):

- Route: `r.HandleFunc("/api/branches", h.ListBranches).Methods("POST")`
- Field on `APIHandler`: `gitLsRemote func(ctx context.Context, repoURL string, env []string) ([]byte, error)`
- `NewAPIHandler` sets it to a function that builds `exec.CommandContext(ctx, "git", "ls-remote", "--heads", repoURL)`, sets `cmd.Env = env`, `cmd.Dir = "/"` (not a repository, so no repository-local git config and no parent discovery applies), `cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}`, `cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }` and `cmd.WaitDelay = 2 * time.Second`, then returns `cmd.Output()`. The group kill takes `git-remote-https` down with `git`, so the 15 s context timeout really ends the call and the deferred credential-file removal runs. `NewAPIHandler`'s signature does not change.
- Request body: `type listBranchesRequest struct { Repo string `json:"repo"`; Token string `json:"token,omitempty"` }`. Unknown fields (such as `secret`) are ignored. The query string is never read.
- Status codes: body not JSON, `repo` empty, `repo` not `https://`, or `url.Parse` fails or yields an empty host: 400. The 400 message never echoes the URL or the parse error. Temp-file or git failure: 500.
- Env: every entry of `os.Environ()` whose name starts with `GIT_CONFIG_`, and `GIT_DIR`, is dropped, then `GIT_TERMINAL_PROMPT=0` is appended.
- Token non-empty: `cred := (&url.URL{Scheme: "https", User: url.UserPassword("x-access-token", token), Host: u.Host}).String()`; write `cred + "\n"` to `os.CreateTemp("", "gitcred")`; `defer os.Remove` immediately after creation; a write or close error returns 500; append `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=credential.helper`, `GIT_CONFIG_VALUE_0=store --file=<path>`. Also append `GIT_CONFIG_NOSYSTEM=1` and `GIT_CONFIG_GLOBAL=/dev/null`, so no system, global or XDG credential helper receives the token; the temporary `store` helper is then the only one. `GIT_CONFIG_COUNT` stays `1` (PRD acceptance). `TestListBranches_TokenUsedOnlyForThatRequest` also asserts these two entries.
- Token empty: no `GIT_CONFIG_*` entry, no temp file.
- The git error response stays `git ls-remote failed: <err>` where `err` is the exit status only (no stderr, no env). The token appears in no log line, error or response.
- Success response unchanged: sorted JSON array of branch names.

TypeScript:

- `export async function listBranches(repo: string, token?: string): Promise<string[]>`: `fetch('/api/branches', { method: 'POST', headers: jsonHeaders(), body: JSON.stringify(token ? { repo, token } : { repo }) })`, then `parseResponse<string[]>`.
- `fetchBranches` in `KoolnaCreate.tsx`: `listBranches(repo, formState.gitToken.trim() || undefined)`; `useCallback` deps `[formState.repo, formState.gitToken]`. Git token input: `onBlur={() => { handleBlur('gitToken'); fetchBranches() }}`.
- `webtty.ts` `onmessage`: keep the `ArrayBuffer` branch; add `else if (typeof event.data === 'string') this.callbacks.onData(new TextEncoder().encode(event.data));`
- `package.json`: devDependency `"vitest": "5.1.2"` (exact), script `"test": "vitest run"`. No vitest config file.

## Data flow

Branch list: Create form (repo blur or token blur) -> `listBranches` -> POST body -> `ListBranches` -> temp credential file (token only) -> `gitLsRemote` -> sorted names; file removed on return.

Terminal error: `terminal.go` sends a text frame `{"error":"..."}` -> `RawTerminal.onmessage` -> UTF-8 bytes -> `onData` -> xterm writes the text.

Network: ingress-nginx pod in `kube-tools` -> webui:8080; every other source is denied by the policy.

## Reuse inventory

- `jsonHeaders()` and `parseResponse` (`frontend/src/api/koolna.ts`): use for the POST.
- `respondError`, `respondJSON`, `statusFromError` (`handlers/`): use as today.
- The `GIT_CONFIG_*` credential-helper mechanism (`handlers/api.go` `ListBranches`): keep, change only the credential source.
- `apps/clara/k8s/networkpolicy.yml` `backend-ingress-allow`: shape to follow for the ingress-nginx pod label; this policy is stricter (names the namespace).
- `setupTest` (`handlers/api_test.go`): for the 400 tests. The new tests build `NewAPIHandler` with a `kubefake` client directly, to set `gitLsRemote` and read `Actions()`.
- Frontend test runner: nothing found (no test script, no `*.test.ts`); vitest is added.

## Alternatives considered

1. Smallest diff: keep GET and pass the token as a query parameter. Rejected: query strings land in ingress access logs.
2. POST with the token in the body, function-field test seam. **Chosen**: keeps the token out of URLs; one field gives tests the env without an interface type.
3. A Go git client with in-memory basic auth (no temp file, and it would work in the distroless image). Rejected: new dependency and a separate PRD by the PRD's own Risks section.

For access control, in-app auth was rejected by the PRD (NetworkPolicy plus ingress basic-auth).

## Risks & edge cases

- Selector mismatch outside cluster-home locks out the ingress; accepted and recorded in the PRD. Rollback: remove the resource from `kustomization.yaml` and delete the policy.
- A CNI without NetworkPolicy support enforces nothing; the deploy target is not verified by this repo.
- The token is on disk for the life of one request (15 s timeout). A killed process can leave the file in the container's `/tmp`.
- The runtime image has no `git`, so branch listing fails there before and after (PRD Risks, out of scope).
- The token blur and repo blur can overlap requests; the later response wins, as today with repo blur.
- Likely next changes: a git binary or Go git client (the `gitLsRemote` seam fits both), TLS plus auth for a public host, non-GitHub hosts (the fixed `x-access-token` user name is the one thing that boxes this in).

## Test strategy outline

- Go: `TestListBranches_MissingRepo` and `_NonHTTPS` as POST; `TestListBranches_IgnoresSecretParameter` (no `secrets` action, no inherited `GIT_CONFIG_COUNT`); `TestListBranches_TokenUsedOnlyForThatRequest` (read the credential file inside the fake, check it is gone afterwards, second call has no `GIT_CONFIG_COUNT`). Both new tests set `GIT_CONFIG_COUNT=3` with `t.Setenv`.
- vitest (node environment, no DOM): `koolna.test.ts` stubs `fetch`; `webtty.test.ts` stubs global `WebSocket` with a fake class (no TS parameter properties: `erasableSyntaxOnly`). Test files import `describe`, `it`, `expect`, `vi` from `vitest`, because `tsc -b` compiles them with `src`.
- Manifest: `yamllint -c .github/yamllint.config.yaml apps/koolna-webui/deploy` and the PRD's `rg` checks.
- `go test ./...`, `npm test`, `npm run build`.

## Review log

- non-blocker: ambient git credential helpers could also store the token (reset the helper list or disable system/global config); dropping all `GIT_CONFIG_*` also drops operator-set `GIT_CONFIG_NOSYSTEM`/`GLOBAL`.
- non-blocker: no test covers the `fetchBranches` call site (check `-git` is gone), the git-error 500, or a malformed-URL 400 not echoing the URL.
- non-blocker: CI runs no webui Go or vitest tests; they are local-only.
- non-blocker: the policy manifest has no `metadata.namespace`, unlike the other `deploy/` files.
- non-blocker: a late failed tokenless fetch can clear the branch list from the newer token fetch.
- question: a repo URL with a user name will not match the stored `x-access-token` credential.
- question: if the ingress controller uses `hostNetwork`, the selectors will not match.
dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 5, question 2
- note: codex first could not read files (nested sandbox, exit 71); it was re-run with the design and sources inlined.
- non-blocker: the credential file lives until the handler returns, a little past the git call; removal errors are ignored.
- non-blocker: an older or failed request can show or clear branches for the wrong repo.
- non-blocker: `bufio.Scanner` error is unchecked, so a partial list can return 200.
- non-blocker: manifest checks are text searches; the rendered kustomize output is not asserted.
- non-blocker: no test covers the form's token handoff.
- question: is `app.kubernetes.io/name: ingress-nginx` unique to controller pods in `kube-tools`?
- question: are repo URLs with user information supported?
dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 5, question 2
- non-blocker: no test exercises the real process-group cancellation in the default `gitLsRemote`.
- non-blocker: a killed `git credential-store` can leave a lock file beside the credential file.
dispatch 3 (codex): cardinal-sin 0, blocker 1, non-blocker 2, question 0
- resolved after dispatch 3: the blocker (repository-local config) is closed by `cmd.Dir = "/"` and dropping `GIT_DIR`. Verified by the author, not by a reviewer: `git config --list` from `/` with `GIT_CONFIG_NOSYSTEM=1` and `GIT_CONFIG_GLOBAL=/dev/null` prints nothing.
