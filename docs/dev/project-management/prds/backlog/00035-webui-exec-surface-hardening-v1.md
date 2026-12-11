# Harden the koolna-webui unauthenticated exec surface

## Overview

### Problem Statement
koolna-webui proxies browser terminals into cluster pods (browser → WS → kubectl exec → session-manager → nsenter → dev shell) and creates/mutates Secrets and CRs. Its only access control is nginx-ingress basic-auth, which several gaps bypass:

1. **No in-app auth + no NetworkPolicy.** `apps/koolna-webui/main.go:34-46` registers routes with no auth middleware. The Service is ClusterIP with **no NetworkPolicy** in `deploy/`. So any pod in any namespace can reach `koolna-webui:80` directly, bypassing the ingress entirely, and get an unauthenticated in-cluster shell into any koolna pod (`apps/koolna-webui/handlers/terminal.go:113`) plus read/write namespace Secrets.
2. **Ingress basic-auth over plain HTTP.** `deploy/ingress.yaml` has basic-auth annotations on host `koolna.local` but **no `spec.tls`**, so credentials, the shell byte-stream, pasted git tokens and Claude OAuth creds all cross the LAN in clear text. Decided 2026-12-10: LAN-only ingress, no TLS in the manifest; never expose this host publicly. This PRD does not change `deploy/ingress.yaml`; the clear-text risk is accepted (see Risks).
3. **ListBranches credential-injection / SSRF.** `apps/koolna-webui/handlers/api.go:565-587` git-fetches an **attacker-chosen** `repo` URL using any named `secret`'s `username`/`token` via `credential.helper store`; git ships the token to that host. Marginal within a trusted-admin model, unauthenticated if chained with (1).
4. **Silent WS errors.** Server-sent WebSocket error frames are `TextMessage` (`apps/koolna-webui/handlers/terminal.go:145,202`) but the client `onmessage` only handles `ArrayBuffer` and drops text frames (`apps/koolna-webui/frontend/src/lib/webtty.ts:71-75`), so exec failures (pod gone, RBAC denied) never surface to the user.

### Target Users
The koolna operator/admin (the only intended user) — and, adversarially, anything else already running in the cluster that should not be one hop from a shell in every dev pod.

### Success Metrics
- A pod in an unrelated namespace cannot reach koolna-webui (NetworkPolicy denies it).
- `POST /api/branches` never takes a Secret name and never reads a Secret: it uses only a token sent in the request body, for that one request; without a token the listing is anonymous.
- A failed exec surfaces a visible error in the terminal UI instead of a silent disconnect.

## Functional Decomposition

### Capability: Network-level access control
Restrict who can reach the webui at the network layer.

#### Feature: Ingress-only NetworkPolicy
- **Description**: Only the ingress-nginx controller may reach the webui pod.
- **Inputs**: the cluster-home ingress-nginx controller, read from the buvis/clusters repo (`cluster-home/operations/kube-tools/ingress-nginx/`): namespace `kube-tools`; its pods carry the label `app.kubernetes.io/name: ingress-nginx` (the anti-affinity term of its HelmRelease selects them by that label).
- **Outputs**: a NetworkPolicy in `deploy/`.
- **Behavior**: The `podSelector` matches `app: koolna-webui`; `policyTypes: [Ingress]`; one ingress rule with one `from` peer that sets both a `namespaceSelector` on `kubernetes.io/metadata.name: kube-tools` and a `podSelector` on `app.kubernetes.io/name: ingress-nginx` (both must match), on TCP port 8080 (the webui `containerPort`); everything else denied. The webui Deployment has no probes, so no health-check rule is needed.

#### Decided: LAN-only ingress
- Decided 2026-12-10 (user): LAN-only ingress, no TLS in the manifest; never expose this host publicly.
- `deploy/ingress.yaml` keeps the host `koolna.local` and its basic-auth annotations. It gets no `spec.tls` and no cert-manager annotation. This PRD does not edit it.

### Capability: Request-scope hardening
Prevent the git and terminal paths from being abused.

#### Feature: Request-scoped ListBranches token
- **Description**: `POST /api/branches` lists branches with a token sent in the request body, or anonymously; it never takes a Secret name and never reads a Secret.
- **Inputs**: JSON body `{repo, token?}`; `token` is what the user typed into the Create form's git token field, if anything.
- **Outputs**: branch list or 4xx.
- **Behavior**: The handler keeps the HTTPS check on `repo`. With a token, it writes `https://x-access-token:<token>@<host>` to a temp credential file, points `credential.helper` at it with `store --file=` for this one `git ls-remote`, and removes the file when the handler returns. GitHub accepts any user name with a personal access token; other hosts are not verified. Without a token, `git ls-remote` runs with no credential config. The handler reads neither the query string nor a `secret` body field. The Create form sends the token typed into its git token field.

#### Feature: Visible WS error frames
- **Description**: Server text-frame errors render in the terminal.
- **Inputs**: WS text frames.
- **Outputs**: a user-visible error line in the terminal.
- **Behavior**: `webtty.ts` `onmessage` handles `typeof event.data === 'string'`: it passes the UTF-8 bytes of the string to `onData`, the terminal writer. `binaryType` is `'arraybuffer'`, so no Blob frame arrives; binary frames keep today's path.

## Structural Decomposition

### Repository Structure

```
apps/koolna-webui/
├── deploy/
│   ├── networkpolicy.yaml        # NEW  Maps to: Ingress-only NetworkPolicy
│   └── kustomization.yaml        # add the NetworkPolicy resource
├── handlers/
│   ├── api.go                    # Maps to: Request-scoped ListBranches token (route :114, handler :548-607)
│   └── api_test.go               # Maps to: Request-scoped ListBranches token (Go tests)
└── frontend/
    ├── package.json              # Maps to: vitest devDependency and `test` script
    ├── package-lock.json         # Maps to: vitest lock entries
    └── src/
        ├── api/
        │   ├── koolna.ts         # Maps to: Request-scoped ListBranches token (listBranches)
        │   └── koolna.test.ts    # NEW  Maps to: Request-scoped ListBranches token (vitest)
        ├── components/
        │   └── KoolnaCreate.tsx  # Maps to: Request-scoped ListBranches token (fetchBranches)
        └── lib/
            ├── webtty.ts         # Maps to: Visible WS error frames (:71-75)
            └── webtty.test.ts    # NEW  Maps to: Visible WS error frames (vitest)
```

### Module: webui deploy manifests
- **Maps to capability**: Network-level access control
- **Responsibility**: NetworkPolicy. The ingress stays LAN-only with no TLS (decided; `ingress.yaml` is not edited).
- **Exports**: `deploy/networkpolicy.yaml`, `kustomization.yaml`.

### Module: webui git handler
- **Maps to capability**: Request-scope hardening
- **Responsibility**: List branches with a request-scoped token or anonymously; never read a Secret.
- **Exports**: `ListBranches` handler on `POST /api/branches`; a `gitLsRemote` function field on `APIHandler` (the test seam for the git call).
- New symbols: `gitLsRemote`, `TestListBranches_IgnoresSecretParameter`, `TestListBranches_TokenUsedOnlyForThatRequest`

### Module: webui create form branch client
- **Maps to capability**: Request-scope hardening
- **Responsibility**: Send the typed token to `POST /api/branches`; run the frontend tests.
- **Exports**: `listBranches(repo, token?)` in `apps/koolna-webui/frontend/src/api/koolna.ts`; `fetchBranches` in `apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx`; the `test` script in `apps/koolna-webui/frontend/package.json`.

### Module: webui terminal client
- **Maps to capability**: Request-scope hardening
- **Responsibility**: Render server error frames.
- **Exports**: `webtty.ts` message handler.

## Dependency Graph

### Foundation Layer (Phase 0)
No dependencies - built first.

- **webui deploy manifests**: the NetworkPolicy is independent YAML.
- **vitest setup** (part of webui create form branch client): the test runner both frontend tasks need.

### Core Layer (Phase 1)
- **webui git handler**: independent Go change.
- **webui create form branch client**: Depends on [vitest setup]; its request shape matches the git handler's body.
- **webui terminal client**: Depends on [vitest setup].

### Integration Layer (Phase 2)
- **tests + docs**: Depends on [git handler, create form branch client, terminal client]

## Implementation Phases

### Phase 0: Foundation
**Goal**: Close the network bypass.

**Tasks**:
- [ ] Add `apps/koolna-webui/deploy/networkpolicy.yaml`: one NetworkPolicy `koolna-webui` whose `podSelector` matches `app: koolna-webui`, with `policyTypes: [Ingress]` and one ingress rule: a single `from` peer with a `namespaceSelector` on `kubernetes.io/metadata.name: kube-tools` and a `podSelector` on `app.kubernetes.io/name: ingress-nginx`, and `ports` TCP 8080. Add `networkpolicy.yaml` to `resources` in `apps/koolna-webui/deploy/kustomization.yaml` (no deps) - Acceptance: `yamllint apps/koolna-webui/deploy` passes; `rg -c podSelector apps/koolna-webui/deploy/networkpolicy.yaml` prints 2; `rg -n 'kube-tools|app.kubernetes.io/name: ingress-nginx|app: koolna-webui|port: 8080' apps/koolna-webui/deploy/networkpolicy.yaml` shows all four; `rg -n networkpolicy.yaml apps/koolna-webui/deploy/kustomization.yaml` matches; the ingress stays LAN-only: `rg -n 'host: koolna.local' apps/koolna-webui/deploy/ingress.yaml` matches and `rg -n 'tls:|cert-manager' apps/koolna-webui/deploy/ingress.yaml` returns nothing.
- [ ] Add vitest to `apps/koolna-webui/frontend/package.json` as a devDependency at an exact version (like the other devDependencies), add the script `"test": "vitest run"`, and update `apps/koolna-webui/frontend/package-lock.json` with `npm install` (no deps) - Acceptance: `jq -r '.devDependencies.vitest, .scripts.test' apps/koolna-webui/frontend/package.json` prints an exact version and `vitest run`; `rg -c '"node_modules/vitest"' apps/koolna-webui/frontend/package-lock.json` prints 1.

### Phase 1: Core
**Goal**: Scope the git credential to the request and surface WS errors.

**Tasks**:
- [ ] Change the route at `apps/koolna-webui/handlers/api.go:114` to `POST /api/branches`. `ListBranches` (`apps/koolna-webui/handlers/api.go:548-607`) decodes the JSON body `{repo, token?}`, keeps the HTTPS check, never reads the query string, and never calls the Secrets API. With a token, it writes `https://x-access-token:<token>@<host>` to a temp credential file, sets `credential.helper` to `store --file=<that file>` for this one call, and removes the file when the handler returns; without a token it runs `git ls-remote` with no credential config. The git call goes through a new `gitLsRemote` function field on `APIHandler` (default: the current `exec.CommandContext` call), so a test can record its env. The token never appears in a log line, an error message, or a response. Change `TestListBranches_MissingRepo` and `TestListBranches_NonHTTPS` to send POST with a JSON body (depends on: none) - Acceptance: `TestListBranches_IgnoresSecretParameter` sends `?secret=x` and a body with a `secret` field, then asserts the fake clientset recorded no action on `secrets` and `gitLsRemote` got no `GIT_CONFIG_COUNT` entry; `TestListBranches_TokenUsedOnlyForThatRequest` sends one request with a token and then one without, and asserts the first `gitLsRemote` env names a credential file that holds the token, the second env has no `GIT_CONFIG_COUNT` entry, and the file no longer exists after the first request returns; `go test ./handlers/` in `apps/koolna-webui` passes.
- [ ] Change `listBranches` (`apps/koolna-webui/frontend/src/api/koolna.ts:119-124`) to `listBranches(repo: string, token?: string)`: it sends POST to `/api/branches` with `jsonHeaders()` and the body `JSON.stringify(token ? { repo, token } : { repo })`. Change `fetchBranches` (`apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx:141-150`) to pass the typed token (the trimmed `formState.gitToken`, or undefined when it is empty) and to stop building a `<name>-git` Secret name (depends on: vitest setup) - Acceptance: the vitest file `apps/koolna-webui/frontend/src/api/koolna.test.ts` stubs `fetch` and asserts that `listBranches('https://github.com/o/r', 'tok')` sends method POST to `/api/branches` with the body `{"repo":"https://github.com/o/r","token":"tok"}`, and that `listBranches('https://github.com/o/r')` sends the body `{"repo":"https://github.com/o/r"}`; `rg -n -F 'formState.name}-git' apps/koolna-webui/frontend/src/components/KoolnaCreate.tsx` returns nothing; `npm --prefix apps/koolna-webui/frontend test` passes.
- [ ] In `webtty.ts` `onmessage` (`apps/koolna-webui/frontend/src/lib/webtty.ts:71-75`), when `typeof event.data === 'string'`, pass `new TextEncoder().encode(event.data)` to `this.callbacks.onData`, the terminal writer; binary frames keep today's path (depends on: vitest setup) - Acceptance: the vitest file `apps/koolna-webui/frontend/src/lib/webtty.test.ts` stubs the global `WebSocket`, opens a `RawTerminal`, delivers the string frame `exec failed: pod not found` to `onmessage`, and asserts that `onData` received its UTF-8 bytes; `npm --prefix apps/koolna-webui/frontend test` passes.

### Phase 2: Integration
**Goal**: Lock behavior and record assumptions.

**Tasks**:
- [ ] Run the webui Go tests for the request-scoped token path; note the residual trusted-admin assumptions in the assessment (depends on: Phase 1) - Acceptance: `go test ./...` green in koolna-webui.
- [ ] CHANGELOG entries (Security/Fixed) for the NetworkPolicy, the request-scoped ListBranches token, WS errors (depends on: Phase 1) - Acceptance: `[Unreleased]` updated.

**Exit Criteria**: cross-namespace reach denied; ListBranches uses only a request-scoped token and reads no Secret; WS errors visible.

## Test Strategy

### Critical Scenarios
- **Happy path**: browser via ingress → terminal works; the Create form lists branches with the typed token, or anonymously without one.
- **Edge case**: the ingress-nginx controller pod in `kube-tools` → reaches the webui on TCP 8080 through the NetworkPolicy; the ingress still serves `koolna.local` over plain HTTP on the LAN (decided).
- **Error case**: pod-in-other-namespace → connection denied by NetworkPolicy; `POST /api/branches` with a `secret` parameter → the parameter is ignored and no Secret is read; exec into a gone pod → visible error in terminal.

## Risks

- **NetworkPolicy label mismatch** with the actual ingress-controller install could lock out legitimate traffic. Mitigation: the namespace `kube-tools` and the label `app.kubernetes.io/name: ingress-nginx` come from the cluster-home ingress-nginx HelmRelease in buvis/clusters (its anti-affinity term selects the controller pods by that label), and `apps/clara/k8s/networkpolicy.yml` already admits ingress-nginx by the same pod label.
- **Assumption: the deploy target is cluster-home.** The NetworkPolicy selector uses the cluster-home ingress-nginx values (namespace `kube-tools`, label `app.kubernetes.io/name: ingress-nginx`). The clusters repo holds no koolna manifests, so the deploy target is not verified. If koolna-webui runs elsewhere, the selector must change before deploy.
- **Token leak through logs**: the server must not log the token. It must not appear in a log line, an error message, or a response; it lives only in the temp credential file, which the handler removes when it returns.
- **Clear text on the LAN (accepted)**: decided 2026-12-10, LAN-only ingress, no TLS in the manifest; never expose this host publicly. Basic-auth credentials and terminal traffic (the shell byte-stream, pasted git tokens) cross the LAN in clear text, so anyone who can sniff the LAN can read them. A public host would need TLS and an auth layer first; that is a separate PRD.
- **Not adding in-app auth**: this PRD deliberately relies on NetworkPolicy + ingress basic-auth rather than building an auth system (YAGNI for a solo trusted-admin deployment). If multi-user access is ever needed, that is a separate PRD. Recorded as an accepted limitation.
- **Sidecar seccomp/cap hardening** (SYS_ADMIN+SYS_PTRACE with no seccompProfile on the operator-built pod) is a related but separate concern; out of scope here, noted in the assessment as a low-severity follow-up.
