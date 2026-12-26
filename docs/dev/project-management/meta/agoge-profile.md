# Agoge strategy profile: container-images

## 1. Surfaces

Host: macOS arm64. Every run used a scratch clone, never the target.

Provenance marks: **[re-run]** = run by this recon at HEAD c7dbde87. **[carried]** = result of the earlier recon today at 3b378ae2, not repeated. No file under the carried surfaces changed between the two commits.

What changed since the last stamp: `apps/koolna-git-clone/clone.sh`, `apps/koolna-operator/internal/{controller/converge.go,markers/markers.go,podspec/podspec.go}`, `apps/koolna-session-manager/{entrypoint.sh,lib.sh}`, three bats files, three CHANGELOGs. In short:

- `clone.sh` removes the `ready`, `failed`, `phase` and `pid` markers at pod start.
- `lib.sh:wait_for_target_pid` accepts only a live, numeric PID that reads the same twice, and records it in `/tmp/koolna-target-pid`.
- `lib.sh:create_web_remote_session` absorbs a lost `web-remote` creation race and reloads the tmux config. `/tmp/koolna-web-remote-cmd` is now written after the session exists.
- The session-manager container has a liveness probe that compares the recorded PID with `/cache/.koolna/pid` and `/proc`, so the sidecar restarts when the main container does.
- On a pod-shaping edit, the operator dry-runs the replacement. It deletes the old pod only when the dry run succeeds, or fails with AlreadyExists or a Forbidden that says `exceeded quota`.

### Run rules for every lane

- Work in your own scratch clone. Point every cache at your scratch root: GOPATH, GOMODCACHE, GOCACHE (with `GOFLAGS=-modcacherw`), UV_CACHE_DIR, npm_config_cache, npm_config_store_dir, XDG_DATA_HOME, XDG_CACHE_HOME, PLAYWRIGHT_BROWSERS_PATH. Do not share caches between lanes. One full set (Go, operator, webui, exchanger) took 4.1 GB.
- **Do not read `docs/dev/project-management/audit-results/`.** Find defects independently.
- Do not use, probe or stop `127.0.0.1:26443` or `127.0.0.1:8000`. Both belong to other processes. Stop only processes that you started.
- Port ranges, loopback only:

| Lane | Ports |
|---|---|
| walter | 21000-21999 |
| heidi | 22000-22999 |
| judy | 23000-23999 |
| peggy | 24000-24999 |
| trudy | 25000-25999 |
| wendy | 27000-27999 |

- envtest (`make test`) picks its own free ports.
- Guards that refused a command. Do not work around a refusal, record it:
  - aegis [re-run]: `cat` and `tail` on Bash, pipes included. It names the Read tool instead. Use `rg` for searches.
  - Echo [re-run]: source files written through `tee` or a redirect. It names the Write tool. A lane that has only Read and Bash is told by that hook to retry; the second attempt is allowed by the hook itself.
  - warden [re-run]: `dash -n "$f"` in a loop ("unknown command"). Not retried.
  - [carried]: `source` / `.`, `kill`, `ps`, `hadolint`.
- **Never start a server in the background from Bash.** `kill` is refused, so it cannot be stopped. Use the two wrappers below: the script that starts a server stops it.

### Boot recipe (wrappers that stop their own children) [re-run]

Save both scripts in your scratch root. Both stop their children on success, probe failure, probe timeout, SIGTERM, SIGINT and SIGHUP. Only SIGKILL of the wrapper leaves orphans, so give the Bash call a timeout of at least the deadline plus 150 seconds. Success, probe failure and probe timeout were exercised; the signal path was not. After each run no listener was left on the ports used.

`cp.py` boots the koolna control plane in the order etcd, kube-apiserver, operator, webui, and stops it in reverse (apiserver before etcd). It uses five consecutive ports from BASE_PORT: apiserver, etcd client, etcd peer, operator health, webui. The probe command receives `KUBECONFIG`, `KUBECTL`, `WEBUI` and `STATE`. STATE must not exist yet. Logs are in STATE.

Prepare once (`$S` = your scratch root, clone in `$S/repo`, caches exported):

```bash
make -C "$S/repo/apps/koolna-operator" test     # also downloads etcd, kube-apiserver, kubectl 1.37.0 to bin/k8s
go -C "$S/repo/apps/koolna-operator" build -o "$S/bin/manager" ./cmd
go -C "$S/repo/apps/koolna-webui" build -o "$S/bin/webui" .
# only for the UI: npm ci && npm run build in $S/repo/apps/koolna-webui/frontend
python3 -I "$S/cp.py" "$S/repo" "$S/bin" "$S/state/run1" 21000 90 bash "$S/probe.sh"
```

```python
"""usage: cp.py CLONE BIN STATE BASE_PORT DEADLINE_S CMD...
Boots etcd, kube-apiserver, operator, webui as children, runs CMD, stops only those children."""
import json, os, pathlib, signal, socket, ssl, subprocess, sys, time, urllib.request
clone, bin_, state = (pathlib.Path(p).resolve() for p in sys.argv[1:4])
base, deadline, cmd = int(sys.argv[4]), int(sys.argv[5]), sys.argv[6:]
op = clone / "apps/koolna-operator"
k8s = next((op / "bin/k8s").glob("*"))
state.mkdir(parents=True)  # must be new
api, etcd, peer, health, web = range(base, base + 5)
for p in (api, etcd, peer, health, web):  # fail if a port is taken
    with socket.socket() as s:
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        s.bind(("127.0.0.1", p))
for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
    signal.signal(sig, lambda *_: sys.exit(143))
kc = state / "kubeconfig"
kc.write_text(json.dumps({"apiVersion": "v1", "kind": "Config", "current-context": "c",
    "clusters": [{"name": "c", "cluster": {"server": f"https://127.0.0.1:{api}", "insecure-skip-tls-verify": True}}],
    "users": [{"name": "u", "user": {"token": "scratch"}}],
    "contexts": [{"name": "c", "context": {"cluster": "c", "user": "u", "namespace": "koolna"}}]}))
(state / "tokens.csv").write_text('scratch,admin,1,"system:masters"\n')
subprocess.run(["openssl", "genrsa", "-out", state / "sa.key", "2048"], check=True, capture_output=True)
img = "x:0@sha256:" + "a" * 64
env = {**os.environ, "KUBECONFIG": str(kc), "KOOLNA_GIT_CLONE_IMAGE": img, "KOOLNA_SESSION_MANAGER_IMAGE": img,
       "KUBECTL": str(k8s / "kubectl"), "WEBUI": f"http://127.0.0.1:{web}", "STATE": str(state)}
kids = []


def start(name, args, cwd=None):
    kids.append((name, subprocess.Popen([str(a) for a in args], env=env, cwd=cwd, stdin=subprocess.DEVNULL,
        stdout=open(state / f"{name}.log", "w"), stderr=subprocess.STDOUT)))


def ready(url):
    ctx, end = ssl._create_unverified_context(), time.time() + 60
    req = urllib.request.Request(url, headers={"Authorization": "Bearer scratch"})
    while time.time() < end:
        for n, p in kids:
            if p.poll() is not None:
                sys.exit(f"{n} exited rc={p.returncode}, see its log")
        try:
            if urllib.request.urlopen(req, context=ctx, timeout=2).status == 200:
                return
        except OSError:
            time.sleep(0.3)
    sys.exit(f"not ready: {url}")


rc = 1
try:
    e, pe = f"http://127.0.0.1:{etcd}", f"http://127.0.0.1:{peer}"
    start("etcd", [k8s / "etcd", "--data-dir", state / "etcd", "--listen-client-urls", e, "--advertise-client-urls", e,
        "--listen-peer-urls", pe, "--initial-advertise-peer-urls", pe, "--initial-cluster", f"default={pe}"])
    ready(e + "/health")
    start("apiserver", [k8s / "kube-apiserver", "--etcd-servers", e, "--bind-address", "127.0.0.1",
        "--secure-port", api, "--cert-dir", state / "certs", "--token-auth-file", state / "tokens.csv",
        "--authorization-mode", "RBAC", "--disable-admission-plugins", "ServiceAccount",
        "--service-account-issuer", "https://scratch.invalid", "--service-account-key-file", state / "sa.key",
        "--service-account-signing-key-file", state / "sa.key", "--service-cluster-ip-range", "10.96.0.0/16"])
    ready(f"https://127.0.0.1:{api}/readyz")
    k = [str(k8s / "kubectl")]
    subprocess.run(k + ["apply", "-f", str(op / "config/crd/bases")], env=env, check=True)
    subprocess.run(k + ["wait", "--for=condition=Established", "crd", "--all", "--timeout=30s"], env=env, check=True)
    subprocess.run(k + ["create", "namespace", "koolna"], env=env, check=True)
    start("operator", [bin_ / "manager", f"--health-probe-bind-address=127.0.0.1:{health}"])
    ready(f"http://127.0.0.1:{health}/healthz")
    start("webui", [bin_ / "webui", "--port", web], cwd=clone / "apps/koolna-webui")
    ready(f"http://127.0.0.1:{web}/health")
    rc = subprocess.run(cmd, env=env, timeout=deadline).returncode
finally:
    for name, p in reversed(kids):  # webui, operator, apiserver, etcd
        p.terminate()
        try:
            p.wait(20)
        except subprocess.TimeoutExpired:
            p.kill()
            p.wait()
        print(f"stopped {name} pid={p.pid} rc={p.returncode}", flush=True)
sys.exit(rc)
```

`serve.py` does the same for one server. Example, exchanger from the clone root:

```bash
DB_PATH=$S/x.db python3 -I "$S/serve.py" apps/exchanger "$S/server.log" http://127.0.0.1:21010/openapi.json 60 \
  .venv/bin/python -m uvicorn app.main:get_app --factory --host 127.0.0.1 --port 21010 -- bash "$S/probe.sh"
```

```python
"""usage: serve.py CWD LOG READY_URL DEADLINE_S SERVER... -- PROBE...
Runs SERVER as a child, waits for READY_URL, runs PROBE, stops only that child."""
import signal, subprocess, sys, time, urllib.request
cwd, log, url, deadline = sys.argv[1:5]
rest = sys.argv[5:]
i = rest.index("--")
for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
    signal.signal(sig, lambda *_: sys.exit(143))
p = subprocess.Popen(rest[:i], cwd=cwd, stdin=subprocess.DEVNULL, stdout=open(log, "w"), stderr=subprocess.STDOUT)
try:
    end = time.time() + 60
    while True:
        if p.poll() is not None or time.time() > end:
            sys.exit(f"server not ready (rc={p.returncode}), see {log}")
        try:
            urllib.request.urlopen(url, timeout=2)
            break
        except OSError:
            time.sleep(0.3)
    rc = subprocess.run(rest[i + 1:], timeout=int(deadline)).returncode
finally:
    p.terminate()
    try:
        p.wait(20)
    except subprocess.TimeoutExpired:
        p.kill()
        p.wait()
    print(f"stopped server pid={p.pid} rc={p.returncode}", flush=True)
sys.exit(rc)
```

### Test suites

| Suite | Command (from the clone root) | Result |
|---|---|---|
| Shell contracts | `bats tests/shell/` | [re-run] 177 run, 164 pass, 13 fail, all in `validate_version.bats` (see Alarming 1) |
| New shell contracts | `bats tests/shell/target_pid.bats tests/shell/web_remote_session.bats tests/shell/markers_contract.bats` | [re-run] 27 of 27 pass |
| CHANGELOG lint | `.github/scripts/lint-changelog.sh apps/*/CHANGELOG.md base/*/CHANGELOG.md` | [re-run] pass |
| Operator (envtest) | `make -C apps/koolna-operator test` | [re-run] pass; no drift in generated files. Coverage: controller 86.3%, podspec 71.4%, status 81.1% |
| Webui Go | `go -C apps/koolna-webui test ./...` | [re-run] pass |
| Webui frontend | `npm ci`, then `npm test`, `npm run build`, `npm run lint` in `apps/koolna-webui/frontend` | [re-run] 63 pass, build ok, lint exit 0 |
| Exchanger | `npm ci` and `npm run build` in `apps/exchanger/frontend` **first**, then `uv run --directory apps/exchanger --extra dev pytest -q` | [re-run] 213 pass. In a clean clone without the frontend build: 42 failed, 52 errors, because `app/static` does not exist |
| Clara backend | `uv run --directory apps/clara/backend --all-extras pytest -q` | [carried] 154 pass |
| Clara frontend | `pnpm -C apps/clara/frontend install --frozen-lockfile`, then `test --run`, `build` | [carried] 160 pass, build ok; `check` not run |
| mkdocs syncer | `uv run --directory apps/mkdocs-git-sync/container-files --no-project --with pytest --with requests --with-requirements <absolute path of apps/mkdocs-git-sync/config/syncer/requirements.txt> python -m pytest -q syncer/tests` | [carried] 85 pass |
| Exchanger e2e | `npm --prefix apps/exchanger/frontend run test:e2e` after `npm ci` and `playwright install chromium` | [carried] 3 of 3 fail: expected headings not found |

### Shell tools for the sidecar parts [re-run]

- `bats` 1.14.0: present (mise). `shellcheck` 0.12.0: runs; 11 findings on the git-clone and session-manager scripts, mostly SC1091 and SC2034 caused by sourcing.
- **`tmux`: absent.** Not on PATH, not a mise tool, not in the Homebrew paths. All bats tests that touch tmux use a stub. Results about real tmux behaviour (the creation race, `source-file` reload) are `mocked`.
- **No `/proc`** on macOS. `wait_for_target_pid` takes `PROC_DIR`, `PID_FILE`, `TARGET_PID_FILE`, `PID_WAIT_ATTEMPTS` and `POLL_INTERVAL` from the environment. The liveness command has literal `/proc`, `/tmp` and `/cache` paths: run a copy with those paths replaced by scratch paths, and report `mocked`.
- `nsenter` paths and the whole `entrypoint.sh` cannot run here.

### Servers and CLI

- **Koolna control plane** [re-run] with `cp.py`. `/health` 200, `GET /api/koolnas` 200 `[]`, `/` 200 after the frontend build (404 without it).
  - The webui works in namespace `koolna`. Without that namespace a create gives 404; `cp.py` creates it.
  - `POST /api/koolnas` gave 201, and the operator made the pod, two PVCs and the Service. This body worked: `{"name":"p1","repo":"https://example.invalid/r.git","branch":"master","image":"x:1","storage":"1Gi","gitUsername":"u","gitToken":"t","gitName":"n","gitEmail":"e@example.invalid"}`.
  - The refusal path runs live against real admission. With a LimitRange of max 64Gi memory, an edit to a 100Gi limit kept the pod UID, set phase `Failed` and put the API error in `lastError`. After the LimitRange was removed, an edit to 2Gi replaced the pod and cleared the error.
  - Limits: no kubelet and no controller-manager. Pods stay Pending, so probes, bootstrap, exec, branch reads and the terminal do not run. There is no owner-reference GC, and deleted PVCs stay `Terminating` because nothing clears their protection finalizer. These are artefacts, not defects.
  - The webui listens on all interfaces. Keep its runs short.
- **Exchanger** [re-run] with `serve.py`: `/` 200 after the frontend build. It does not start without `app/static`. `populate_symbols` and `backfill` for cnb against the real CNB, and a rate lookup [carried].
- **Clara backend** [carried]: no Postgres or Redis server here. Booted with `create_all` on SQLite (aiosqlite) and overrides of `clara.deps.get_session` and `clara.database.get_session`, as `tests/conftest.py` does. `/openapi.json` 200; routes are under `/api/v1`. Redis-backed paths need the conftest fake. Alembic migrations cannot run here.
- **Clara frontend** [carried]: `pnpm dev` proxies `/api` to `:8000`. Never booted. Port 8000 is taken by another process, so change the proxy target in the scratch clone.
- **kube-exec** [carried]: `python3 apps/kube-exec/scripts/kube_exec.py` is in-cluster only (no `--help`); `tests/shell/kube_exec.bats` drives it with a fake client.
- **mopidy, rompr, snapserver, vifm, tqm, debian-slim, koolna-\*base images:** image-only. Their shell entrypoints and version scrapers are reachable only through bats.

### Browser [carried]

Playwright 1.65.2 is a devDependency of the exchanger frontend only. The shared cache has revisions that do not match it. `PLAYWRIGHT_BROWSERS_PATH=<scratch>/pw` plus `playwright install chromium` worked, and Chromium launched headless.

### Database [carried]

SQLite (exchanger real; clara substitute). `psql` and `pg_ctl` exist, but no `postgres` or `redis-server` binary.

### Not available

- Docker daemon [re-run]: `docker info` cannot connect (`/var/run/docker.sock`: no such file). No image builds, goss, compose or kind, so no operator e2e and no real sidecar run.
- `hadolint` [carried]: installed, but refused by warden.

### External services

Kubernetes cluster (replaceable by the local control plane), ghcr.io, GitHub API, CNB API (reachable, HTTP 200 [carried]), FCS API (needs a key; not tried), SMTP, CalDAV/CardDAV, git remotes, webhook senders and link-check notifiers.

### Alarming, seen during recon

1. `.github/scripts/validate-version.sh` is still mode 100644 at this HEAD [re-run], yet `.github/workflows/get-latest-versions.yaml:67` executes it directly (exit 126 [carried]). This causes the 13 bats failures. Through `bash` the script accepts `1.2.3`.
2. `apps/koolna-operator/config/samples/koolna_v1alpha1_koolna.yaml` is rejected by the live CRD [re-run]: `unknown field "spec.resources.limits"` and `"spec.resources.requests"`.
3. Exchanger Playwright specs expect headings the UI no longer renders; `test.yaml` does not run them [carried].
4. The exchanger test suite depends on an ignored build output (`app/static`) and fails in a clean clone [re-run].

## 2. Per-specialist strategy

| Specialist | Verdict | Tactics |
|---|---|---|
| walter (journeys) | **armed** | Ports 21000-21999. (a) `cp.py` + webui API: create, read, pause, resume, env edit, delete under `Retain` and `Delete`. (b) New: edit a running Koolna so that the replacement is refused (LimitRange), then follow the user's recovery: does the UI/API show the error, does fixing or reverting the spec clear `Failed`, do pause, resume and delete still work while refused? (c) Exchanger with `serve.py`: populate, backfill, task status, rates, converter, backup, restore, with and without `EXCHANGER_API_TOKEN`. (d) Clara API on SQLite (`mocked`): register, vault, contact, sub-resources, export. |
| heidi (integration, db) | **armed** | Ports 22000-22999. (a) New, `cp.py`: the dry-run decision in `converge.go` against real admission: LimitRange, a namespace with PodSecurity `enforce=baseline` or `restricted`, ResourceQuota (no quota controller here: set the quota's `status` by hand, and check the exact error text), an invalid spec. Compare pod UID, `lastError` and phase; confirm repeated reconciles do not delete the pod. (b) New: marker contract across `koolna-markers.env` (both copies), `markers.go`, the liveness command in `podspec.go` and `/tmp/koolna-target-pid` in `entrypoint.sh`; bats `markers_contract`, `target_pid`, `web_remote_session`, `koolna_attach`, `bootstrap`. Drive `wait_for_target_pid` and the liveness command through a restart sequence: old PID, marker removed, new PID, same PID reused. (c) PVC ownership, Service drift, webui types against the CRD. (d) Exchanger SQLite: backup/restore, concurrent backfill, timezone. (e) mkdocs syncer webhook with signed local requests. Clara db results are `mocked`; Postgres and Alembic are `unverified`. |
| judy (UX, browser) | **armed** | Ports 23000-23999. Chromium from scratch (above). (a) Koolna webui through `cp.py` with the frontend built: list, create form, detail, pause and delete. New: how a refused edit (`Failed` with a still-running pod) looks, and whether the session buttons match it; set `status` by `kubectl patch --subresource=status` when a Running phase is needed (`mocked`). Terminal page only with a mocked websocket, including a dropped connection as a sidecar restart causes. (b) Exchanger UI on the real backend: all routes, error and empty states. (c) Clara UI: `pnpm dev` with the proxy moved off :8000 to a SQLite backend (`mocked`). |
| wendy (release truth) | **armed** | Ports 27000-27999 (needed only for `cp.py`). (a) New: check each new CHANGELOG line of koolna-git-clone, koolna-operator and koolna-session-manager against the code (`git diff 3b378ae2..HEAD`), including the marker table in `apps/koolna-git-clone/README.md`, `tests/shell/README.md` and the bootstrap steps in `ARCHITECTURE.md`; check the image release order that the liveness probe needs. (b) `VERSION`, `git tag --list` (75 tags, `<image>/v<version>`), `release-notes.sh`, `release.yaml`, `get-latest-versions.yaml`, `.github/dep-map.json`, sample CR against CRD. (c) `bats tests/shell/release_notes.bats tests/shell/lint_changelog.bats tests/shell/validate_version.bats`. Published registry contents are `unverified` unless read-only queried. |
| peggy (performance) | **armed** | Ports 24000-24999. (a) `cp.py` with a few hundred CRs: reconcile and list latency. New: with a refused replacement on many CRs, count dry-run creates and retries over time (operator log, apiserver metrics) and look for a hot loop. (b) New: cost of the shell polling loop, by counting `sleep` calls with a stub. (c) Exchanger: rates, history and dashboard endpoints on a seeded SQLite of realistic size; query plans. (d) Clara: SQL statements per list endpoint (N+1) on SQLite (`mocked`). No absolute production numbers. |
| trudy (runtime security) | **armed** | Ports 25000-25999, loopback only. (a) Webui through `cp.py`: unauthenticated API and terminal route, input validation on `POST /api/koolnas`, `/api/branches` (SSRF, local stub only), credential and env endpoints, SPA path traversal. (b) New: `/cache/.koolna/pid` is writable by the workspace user and selects the `nsenter` target of a privileged sidecar: test what `wait_for_target_pid` and the liveness command accept (other live PIDs, symlinks, large numbers, leading zeros); check that `clone.sh` marker removal cannot be steered by symlinks; check whether text the user controls can put `exceeded quota` in a Forbidden message and so cost a running pod. (c) Exchanger: token gate, restore `timestamp` traversal. (d) Clara: authz across vaults, uploads, JWT and cookies (`mocked` db). (e) mkdocs webhook signature checks. (f) `shellcheck`, `validate-version.sh`. NetworkPolicy enforcement is `unverified` (no cluster). |

Verdicts rest on surface alone. The `Authorization:` line is resolved at dispatch.

## 3. Mocking strategy

Anything probed against a mock is reported `mocked`, never `verified`.

| External | Mock |
|---|---|
| Kubernetes cluster | Local etcd + kube-apiserver (`cp.py`). API and admission semantics are real; kubelet, controller-manager (GC, quota status, PVC finalizer), exec, NetworkPolicy and scheduling are absent. Report anything that depends on them as `unverified`. |
| Kubelet probe and restart behaviour | Run the probe command in a shell with scratch paths; script the restart as file changes. The restart itself is `unverified`. |
| tmux | PATH stub, as in `tests/shell/web_remote_session.bats` |
| `/proc` | Scratch directory through `PROC_DIR` |
| Pod phase Running | `kubectl patch --subresource=status` on the pod |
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

The master authors these after the lanes report. A lane puts its proposed test in the finding's `fix` field.

- `tests/shell/` under bats: release, version, marker, PID and tmux session findings.
- `apps/koolna-operator/internal/controller` under Go test with envtest: operator findings, including replacement refusal by real admission (current cases inject the errors) and sample CR validation.
- `apps/koolna-operator/internal/podspec` under Go test: liveness command findings.
- `apps/exchanger/tests` under pytest: API and backup findings.
- `apps/exchanger/frontend/tests` under Playwright: only if UI findings land there; the current specs fail and CI does not run them.

## 5. Pins and vetoes

Human-owned.

Authorization: not asserted

## 6. Freshness stamp

- Last recon: 2026-12-26
- Target HEAD: c7dbde875ab294180b8447bb216f6e183a991875
