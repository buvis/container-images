# Decision Audit Log: 00035-webui-exec-surface-hardening-v1

PRD: `00035-webui-exec-surface-hardening-v1.md`
Started: 2026-12-25T19:58:15Z
Completed: 2026-12-25T19:58:15Z
Autonomous: 8  |  Deferred: 3  |  Doubts: 0

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: 00035 design: dispatch-3 blocker, repository-local git config could receive the token

**Choice**: set cmd.Dir to / and drop GIT_DIR; POST body token with gitLsRemote seam

**Rationale**: verified by the author with git config from /; review ceiling reached; non-blockers are in the design Review log

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: A repository URL with user information (`https://user:pass@host/repo`) supplies a credential outside the token field, and with a token the stored `x-access-token` entry does not match that user. Reject `u.User != nil` with the existing 400 that does not echo the URL, and test it with and without a token.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: No test covers the new Create form behavior: the trimmed token handoff, the refetch on token blur, and the stale-response guard. Move the logic that calls listBranches and applies only the latest result into a pure helper that vitest can test without a DOM, and include responses that resolve in reverse order.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: When the repo becomes invalid, `fetchBranches` returns without clearing `branches`, so the suggestions of the previous repository stay in the datalist. Clear them.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: The response and error tests also pass against the old GET `listBranches`, because their fetch stubs ignore the request, and their token matrix cannot affect `parseResponse`. Keep one success case and one error case, and assert the POST contract in them.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: `ListBranches` is 68 lines, over the 50-line limit. Extract the env filtering and credential-file setup into one helper and keep the removal of the file with the handler; behavior stays the same.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: R27 and R28: manifest lint and frontend build not confirmed by the reviewer

**Choice**: routed to verification: yamllint -c .github/yamllint.config.yaml apps/koolna-webui/deploy; npm --prefix apps/koolna-webui/frontend run build

**Rationale**: both name an exact project check; the rework pass runs them (checks-1.json)

### [autonomous] 2026-12-25T19:58:15Z

**Decision**: R2: repository URL with user information supplies a credential outside the token field

**Choice**: fix: reject such a URL with 400

**Rationale**: additive validation at the request boundary; the success metric allows only the body token

### [deferred] 2026-12-25T19:58:15Z

**Decision**: An anonymous listing keeps the system and global git config, so a server-level credential helper could answer it. The PRD says a tokenless call runs with no credential config, but it also says that call gets no `GIT_CONFIG_*` variable.

**Choice**: deferred

**Rationale**: deferred by review-close

### [deferred] 2026-12-25T19:58:15Z

**Decision**: Handlers decode JSON whatever the Content-Type is, so a cross-site form that uses the cached basic-auth of the browser could POST /api/koolnas with an `initCommand`. The NetworkPolicy does not stop it. Read from the code, not tried in a browser.

**Choice**: deferred

**Rationale**: deferred by review-close

### [deferred] 2026-12-25T19:58:15Z

**Decision**: CI runs Go tests only for koolna-operator, so the webui Go and vitest tests do not run there.

**Choice**: deferred

**Rationale**: deferred by review-close
