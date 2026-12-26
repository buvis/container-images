# Agoge strategy profile: container-images

## 1. Surfaces

All results below come from a clone of HEAD in scratch, on macOS arm64.

**Run rules for every lane.** Run in a scratch clone, never in the target. Point every cache at scratch (GOPATH, GOMODCACHE, GOCACHE, UV_CACHE_DIR, npm_config_cache, npm_config_store_dir, XDG_*, TMPDIR, PLAYWRIGHT_BROWSERS_PATH). Hooks in this environment want literal paths, and refused `source`/`.`, `kill`, `ps` and `hadolint`.

### Test suites

| Suite | Command (from the clone root) | Result |
|---|---|---|
| Shell contracts | `bats tests/shell/` | 156 run, 143 pass, 13 fail (all in `validate_version.bats`) |
| CHANGELOG lint | `.github/scripts/lint-changelog.sh apps/*/CHANGELOG.md base/*/CHANGELOG.md` | pass |
| Operator (envtest) | `make -C apps/koolna-operator test` | pass; downloads controller-gen, setup-envtest, k8s 1.37.0 into `bin/` |
| Webui Go | `go -C apps/koolna-webui test ./...` | pass |
| Webui frontend | `npm ci`, then `npm test`, `npm run build` in `apps/koolna-webui/frontend` | 63 pass, build ok; `lint` not run |
| Exchanger | `uv run --directory apps/exchanger --extra dev pytest -q` | 213 pass. Without `--extra dev`, pytest resolves to a mise shim and fails on the untrusted `mise.toml` |
| Clara backend | `uv run --directory apps/clara/backend --all-extras pytest -q` | 154 pass |
| Clara frontend | `pnpm -C apps/clara/frontend install --frozen-lockfile`, then `test --run`, `build` | 160 pass, build ok; `check` not run |
| mkdocs syncer | `uv run --directory apps/mkdocs-git-sync/container-files --no-project --with pytest --with requests --with-requirements ../config/syncer/requirements.txt python -m pytest -q syncer/tests` (give the requirements path as absolute) | 85 pass |
| Exchanger e2e | `npm --prefix apps/exchanger/frontend run test:e2e` after `npm ci` and `playwright install chromium` | 3 of 3 fail: expected headings not found |

### Servers and CLI (booted)

- **Koolna control plane: works without Docker.** After `make test`, `apps/koolna-operator/bin/k8s/1.37.0-darwin-arm64/` holds `etcd`, `kube-apiserver`, `kubectl`. Booted on loopback with a static token file, RBAC mode and `--disable-admission-plugins=ServiceAccount`; CRD applied from `config/crd/bases/`.
  - Operator: `KUBECONFIG=<scratch> KOOLNA_GIT_CLONE_IMAGE=x:0@sha256:<64 hex> KOOLNA_SESSION_MANAGER_IMAGE=x:0@sha256:<64 hex> manager --health-probe-bind-address=127.0.0.1:28081` (built with `go build ./cmd`). `/healthz` 200.
  - Webui: `KUBECONFIG=<scratch> webui --port 28080`. `/health` 200, `GET /api/koolnas` 200 `[]`. Listens on all interfaces; keep it short-lived.
  - No kubelet: pods are never scheduled, so bootstrap, exec and terminal cannot run. A create through reconcile was **not** exercised live (the sample CR was rejected).
  - Stop `kube-apiserver` before `etcd`; the reverse order hung the recon script.
- **Exchanger:** `DB_PATH=<scratch>/x.db .venv/bin/python -m uvicorn app.main:get_app --factory --host 127.0.0.1 --port 28000`. `/` 200 (after the frontend build into `app/static`), `populate_symbols` and `backfill` for cnb 200 against the real CNB, rate lookup returned a value.
- **Clara backend:** no Postgres or Redis server here. Booted with `create_all` on SQLite (aiosqlite) and overrides of `clara.deps.get_session` and `clara.database.get_session`, as `tests/conftest.py` does. `/openapi.json` 200; routes are under `/api/v1`. Redis-backed paths need the conftest fake. Alembic migrations cannot run here.
- **Clara frontend:** `pnpm dev` proxies `/api` to `:8000`. Not booted.
- **kube-exec:** `python3 apps/kube-exec/scripts/kube_exec.py` is in-cluster only (no `--help`); `tests/shell/kube_exec.bats` drives it with a fake client.
- **mopidy, rompr, snapserver, vifm, tqm, debian-slim, koolna-*base images:** image-only. Their shell entrypoints and version scrapers are reachable only through bats.

### Browser

Playwright 1.65.2 is a devDependency of the exchanger frontend only. The shared cache has revisions that do not match it. `PLAYWRIGHT_BROWSERS_PATH=<scratch>/pw` plus `playwright install chromium` worked, and Chromium launched headless.

### Database

SQLite (exchanger real; clara substitute). `psql` and `pg_ctl` exist, but no `postgres` or `redis-server` binary.

### Not available

- Docker daemon: `/var/run/docker.sock` points to a missing socket. No image builds, goss, compose or kind, so no operator e2e.
- `hadolint`: refused by the warden hook ("unknown command"). `shellcheck` 0.12.0 starts.

### External services

Kubernetes cluster (replaceable by the local control plane), ghcr.io, GitHub API, CNB API (reachable, HTTP 200), FCS API (needs a key; not tried), SMTP, CalDAV/CardDAV, git remotes, webhook senders and link-check notifiers.

### Alarming, seen during recon

1. `.github/scripts/validate-version.sh` is mode 100644, yet `.github/workflows/get-latest-versions.yaml:67` executes it directly (exit 126 here). This also causes the 13 bats failures. The commit that added it (`7ba4c0e9`) says "not yet executable".
2. `apps/koolna-operator/config/samples/koolna_v1alpha1_koolna.yaml` is rejected by the CRD: `unknown field "spec.resources.limits"` / `requests` (the schema wants `resources.koolna` / `resources.sessionManager`).
3. Exchanger Playwright specs expect headings the UI no longer renders; `test.yaml` does not run them.

## 2. Per-specialist strategy

| Specialist | Verdict | Tactics |
|---|---|---|
| walter (journeys) | **armed** | (a) Exchanger on :28000: populate, backfill, task status, rates, converter, backup, restore, with and without `EXCHANGER_API_TOKEN`. (b) Koolna on the local control plane: create via `POST /api/koolnas`, watch the operator make PVCs, pod and Service, then pause, resume, env edit, delete under `Retain` and `Delete`. Pod runtime is out of reach. (c) Clara API on SQLite (mocked): register, vault, contact, sub-resources, export. |
| heidi (integration, db) | **armed** | Operator to apiserver (ownership of PVCs, drift, CR validation, apply the samples), webui to CRD drift, exchanger SQLite (backup/restore, concurrent backfill, timezone), marker contract via `bats tests/shell/markers_contract.bats tests/shell/bootstrap.bats`, mkdocs syncer webhook server with signed local requests. Clara db results are `mocked`; Postgres behaviour and Alembic are `unverified`. |
| judy (UX, browser) | **armed** | Chromium from scratch (above). Exchanger UI on real backend (all routes, error and empty states). Koolna webui: `npm run build`, run the `webui` binary from the directory containing `frontend/dist`, against the local control plane; terminal page only with a mocked websocket. Clara UI: `pnpm dev` with the SQLite backend on :8000 (mocked). |
| wendy (release truth) | **armed** | `CHANGELOG.md`, `VERSION`, `git tag --list` (75 tags, `<image>/v<version>`), `.github/scripts/release-notes.sh`, `release.yaml`, `get-latest-versions.yaml`, `.github/dep-map.json`, READMEs and `ARCHITECTURE.md` against code, sample CR against CRD. `bats tests/shell/release_notes.bats tests/shell/lint_changelog.bats tests/shell/validate_version.bats`. Published registry contents are `unverified` unless read-only queried. |
| peggy (performance) | **armed** | Exchanger: time the rates, history and dashboard endpoints on a seeded SQLite of realistic size; inspect query plans. Clara: count SQL statements per list endpoint (N+1) on SQLite, reported `mocked`. Operator and webui: reconcile and list latency with a few hundred CRs on the local control plane. No absolute production numbers. |
| trudy (runtime security) | **armed** | Loopback only. Webui: unauthenticated API and terminal route, input validation on `POST /api/koolnas`, `/api/branches` (SSRF), credential and env endpoints, SPA path traversal. Exchanger: token gate, restore `timestamp` traversal. Clara: authz across vaults, upload paths, JWT and cookies (mocked db). mkdocs webhook: signature checks. Shell scripts: `shellcheck`, `validate-version.sh`. NetworkPolicy enforcement is `unverified` (no cluster). |

## 3. Mocking strategy

Anything probed against a mock is reported `mocked`, never `verified`.

| External | Mock |
|---|---|
| Kubernetes cluster | Local etcd + kube-apiserver. API semantics are real; kubelet, GC controller, exec, NetworkPolicy and scheduling are absent. Report anything depending on them as `unverified`. |
| kube-exec API | `tests/shell/fixtures/kube_exec/kubernetes/` fake client |
| Postgres | SQLite + aiosqlite with session overrides |
| Redis | Fake as in clara `tests/conftest.py` |
| CNB | Reachable; prefer recorded JSON for error cases and keep real calls few |
| FCS | Stub the `fcsapi` client; never use a real key |
| SMTP, CalDAV, notifiers | Loopback stub servers |
| GitHub / git remotes | Local bare repos in scratch; stub HTTP for API calls |
| Container registry | Fake digest-pinned refs; no writes |
| Terminal websocket | Scripted loopback websocket |

## 4. Authoring assignments

- `tests/shell/` under bats: release, version and shell-contract findings.
- `apps/koolna-operator/internal/controller` under Go test with envtest: operator findings, including sample CR validation.
- `apps/exchanger/tests` under pytest: API and backup findings.
- `apps/exchanger/frontend/tests` under Playwright: only if UI findings land there; the current specs fail and CI does not run them.

## 5. Pins and vetoes

Human-owned.

Authorization: not asserted

## 6. Freshness stamp

- Last recon: 2026-12-26
- Target HEAD: 3b378ae24604573fdb0c3b60b43a75b43385a87a
