# Evolution Assessment — buvis/container-images

Date: 2026-07-09 · Method: `assess-evolution` (7 parallel read-only auditors, all load-bearing claims re-verified against source by the orchestrator).

## Scope

20 container images in one monorepo. Two clusters:

- **koolna ecosystem** (the complex, high-churn core): `koolna-operator`, `koolna-webui`, `koolna-session-manager`, `koolna-git-clone`, `koolna-cache`, base chain (`debian-slim`, `koolna-base`, `koolna-{node,python,rust,dev}`).
- **standalone apps**: `exchanger` (FastAPI rate proxy), `clara` (SvelteKit personal app), plus packaging-only images `mopidy`, `rompr`, `snapserver`, `tqm`, `vifm`, `kube-exec`, `mkdocs-git-sync`.

Delivery: 3 GitHub Actions workflows (`release.yaml`, `test.yaml`, `get-latest-versions.yaml`), dynamic paths-filter matrix, Renovate. Autopilot drains `dev/local/prds/backlog/` lowest-number-first.

## Verdict

Architecturally the core is **modern and mostly sound** (typed conditions, digest-pin enforcement, pure-function pod-spec with real unit tests, WAL-correct SQLite in exchanger). But there is **one confirmed silent data-loss bug**, a **fail-open CI merge gate**, a **jammed dependency pipeline**, and a cluster of **koolna-runtime robustness gaps** that explain the fix-magnet history. None of this is doom; all of it is localized and evidence-backed. The single highest-leverage root cause is the operator's **create-only reconciliation** — it never converges on spec drift, which is the plausible engine behind 37 controller fix-commits.

---

## Findings (ranked)

Severity · lens · defect — evidence — why it blocks growth/stability — fix direction — NEW/TRACKED. All `file:line` verified against source.

### Critical

1. **Retain deletionPolicy silently deletes the workspace PVC.** Both PVCs get `SetControllerReference` (`apps/koolna-operator/internal/controller/koolna_controller.go:362,412`) but `handleDeletion` (`:311-327`) only implements the *Delete* policy; on a real cluster Kubernetes GC deletes the workspace PVC via the ownerRef **regardless of `deletionPolicy: Retain`**. The Retain test (`koolna_controller_test.go:508-515`) passes only because envtest runs no garbage collector. → **User data loss on CR delete.** Fix: stop setting ownerRefs on PVCs; let the finalizer implement both Delete and Retain. **NEW · PRD 00029.**

2. **CI "Test" summary gate is fail-open.** `test.yaml:285` checks only `== "failure"` for 5 hand-listed jobs; the `changes` filter job is absent from `needs`, `cancelled` is never checked, and a *skipped* build reads as success. A broken/errored filter (its jq regex broke twice: 95756f3, 040ab1c) → all builds skipped → gate green → Renovate automerges untested. Adding a new job class requires editing two places or it silently never gates. → **Untested merges to master.** Fix: `needs.*.result` wildcard incl. `cancelled`, add `changes` to `needs`. **NEW · PRD 00030.**

### High

3. **Renovate pipeline is jammed (~10 consecutive red Test runs since 2026-07-07).** Two structural traps: (a) `base/koolna-rust/Dockerfile:22-23` and `koolna-dev/Dockerfile:34` pair a Renovate-tracked `CARGO_BINSTALL_VERSION` with a *static* `CARGO_BINSTALL_SHA256` — every version bump is guaranteed red because Renovate can't co-bump the hash; (b) `base/koolna-node` `mise install` dies on `pnpm 10.33.4` (`no asset found: pnpm-linux-x64.tar.gz`) — the aqua registry baked into the pinned-old base maps the version to a tarball upstream doesn't publish. → **No dependency updates can land.** Fix: vendor/commit-pin the cargo-binstall installer; make pnpm install robust to asset-shape changes. **NEW · PRD 00031.**

4. **Credential-sync loop dies silently on any transient failure.** The `( while true; …; sync_credentials; restore_credentials; done ) &` subshell (`apps/koolna-session-manager/entrypoint.sh:222-227`) inherits `set -eu`; unguarded `TOKEN=$(cat …)` and `curl` (`lib.sh:62,66`) exit the subshell on a single network blip, with no log. Recent fixes guarded only `upsert_secret` (4a22b63) and hash recording (07ab1a9). Same class: `curl https://mise.run | sh` failure is invisible in POSIX sh (`bootstrap.sh:70-77`) → phase "Ready" with zero tools installed; and the dotfiles bare-git arm tests `-d "$bare_dir/HEAD"` (`bootstrap.sh:87`) which is always false (HEAD is a file) → cache re-clones every boot, ff-only fast path is dead code. → **Silent credential/bootstrap failure for a pod's lifetime.** Fix: guard loop bodies + `command -v mise` check + `-f` test. **NEW · PRD 00032.**

5. **Sidecar cannot self-heal a main-container restart.** `bootstrap.sh:31` clears ready/failed/phase but **not** `/cache/.koolna/pid`; the pid persists on the cache PVC across pod recreation, and with `ShareProcessNamespace: true` (`koolna_controller.go:868`) small PIDs recur, so the sidecar's `[ -d /proc/$pid ]` poll can latch onto the wrong process. After an OOM/crash the sidecar's latched `TARGET_PID` is stale, `pane-died → respawn-pane` (`entrypoint.sh:237`) loops a dead-PID nsenter, yet readiness stays green — StartupProbe+ReadinessProbe both `test -f /tmp/koolna-ready`, and there is **no LivenessProbe** (`koolna_controller.go:902-920`). Recovery is a manual pod delete. → **Wrong-container exec / wedged sidecar surfaced as Ready.** Fix: clear+numeric-validate pid in the init container (race-free), add a sidecar LivenessProbe. **NEW · PRD 00033.**

6. **Operator reconciles create-only — never converges on spec drift.** `reconcilePod` returns the existing pod untouched (`koolna_controller.go:538-540`); `reconcilePVC` (`:334-336`) and `reconcileService` (`:427-430`) likewise. Editing image/resources/ports/storage/sshPublicKey on a live CR does nothing until a manual pod delete, and `Status.CurrentBranch` reports the spec branch the pod isn't on. This is the plausible engine behind the controller's 37 fix-commits (every pod-spec fix needed a manual delete to observe). → **Every spec change is a silent no-op; churn magnet.** Fix: input-hash annotation + recreate-on-drift for the Pod, `CreateOrUpdate` for Service. **NEW · PRD 00034.**

7. **koolna-webui exposes an unauthenticated in-cluster shell.** `main.go:34-46` registers no auth middleware; the Service is ClusterIP with **no NetworkPolicy** (`deploy/`), so any pod in any namespace can reach `koolna-webui:80`, bypass the nginx-ingress basic-auth (which is also **HTTP-only**, no `spec.tls`, `deploy/ingress.yaml`), and open a shell into any koolna pod (`terminal.go:113`) plus read/write namespace secrets. Secondary: `ListBranches` (`api.go:565-587`) will git-fetch an attacker-chosen host with any named Secret's token (credential-injection/SSRF); server-sent WS error frames are dropped by the client (`webtty.ts:71`) so exec failures are invisible. → **Full cluster-shell blast radius if any pod is compromised.** Fix: NetworkPolicy limiting ingress to the nginx controller; scope `ListBranches` `secret` to the instance's own; handle WS text frames. **NEW · PRD 00035.**

8. **Three koolna images have stranded, unreleased VERSION bumps.** `koolna-git-clone` VERSION 0.3.2 (latest tag v0.3.1), `koolna-session-manager` 0.5.0 (v0.4.3), `koolna-base` 0.3.2 (v0.3.1). The release job only reconciles containers in the triggering push and is gated on build success (`release.yaml:300-343`), so one failed run strands a release indefinitely. `koolna-git-clone/CHANGELOG.md` has only `## [Unreleased]` (no dated section) → its releases would get empty notes from the `awk '/^## [0-9]/'` cut (`release.yaml:331`). → **Shipped fixes never reach clusters; release notes silently blank.** Fix: sweep-release all images where tag < VERSION; fail-closed on empty notes. **NEW · PRD 00041.**

### Medium

9. **Exchanger backfill runs in container-local time and backs up onto the same PVC as the DB.** No `TZ` env anywhere in `apps/exchanger/k8s/` → `schedule` fires "16:30" at 16:30 **UTC**, not Prague (`app/scheduler.py`, `services/backfill.py:66`); CNB publishes ~14:30 CET so slot semantics matter. Backups default to `/data/backups` (`config.py:40`), the same PVC as `exchanger.db`, manual-endpoint-only → PVC loss destroys DB and backups together. → **Wrong-time backfills; no real backup.** Fix: `TZ: Europe/Prague`; CronJob copying backups off-volume. **NEW · PRD 00036.**

10. **koolna_controller.go is a 1099-line god-file** holding 8 concerns (orchestration, 4 child reconcilers, credential merge, validation, phase heuristics, status, pod-spec builder) — own repo cap is 800. The hot paths are already pure functions with unit tests (`podspec_test.go`, `phase_test.go`), so the split is mechanical. Validation lives only in the controller (`:613-640`); the CRD has patterns only for `images.*`. → **Structural churn magnet; bad input Failed-loops instead of admission-rejecting.** Fix: extract `internal/podspec`, `internal/status`; add CRD validation markers. **NEW · PRD 00038.**

11. **operator↔webui type drift, already diverged.** webui hand-mirrors the CRD in `k8s/types.go`: still the flat pre-rename `Resources` shape (`:17`) and a phantom `status.message` the operator never writes (`:24`). The TS phase union omits `Bootstrapping` (`frontend koolna.ts:1` vs `koolna_types.go:125-130`). Every CRD change costs a hand-edit nobody checks; the unreleased `session-manager`→`sessionManager` rename will actively break the copy. → **Silent breakage on the next CRD change.** Fix: go.mod `replace` to the sibling operator module + delete the copy; generate the TS union from operator constants. **NEW · PRD 00039.**

12. **The bootstrap marker-file contract is pinned only by prose, hardcoded in 4 codebases.** `/cache/.koolna/{phase,ready,failed,pid,bootstrap.sh}` literals live independently in `bootstrap.sh`, `clone.sh`, session-manager `entrypoint.sh`+`lib.sh`, and `koolna_controller.go` (+tests). No test binds the sidecar's reader literals to bootstrap's writer literals; `credentials.bats:124` skips `upsert_secret` when the SA token is absent — true on CI runners, so the PATCH→404→POST path has **zero executed coverage** and `tests/shell/README.md`'s "runs in CI" is false for it. → **Silent cross-image drift breaks bootstrap.** Fix: one Go const block + one shell env block + a cross-image end-to-end bats test. **NEW · PRD 00037.**

13. **CI build pipeline is 4 near-identical ~100-line copies.** `build-base`/`build-stack` duplicated across `test.yaml` and `release.yaml`; goss v0.3.16 curl-install repeated 4× with **no integrity check** (contrast: cargo-binstall *is* verified). Every pipeline fix lands 4×; this is the churn behind `release.yaml`'s 114 changes. `dep-map.json` lists only koolna-base→4 stacks — `debian-slim`'s four consumers (mopidy/rompr/snapserver/vifm) are absent, so base changes trigger no dependent test. → **CI churn magnet; unverified binary downloads.** Fix: one reusable `workflow_call` job; sha256-verify goss; complete dep-map. **NEW · PRD 00040.**

14. **Packaging fix-magnets share one root cause: unpinned resolution + weak smoke tests.** `mopidy/Dockerfile:74-86` installs 12 unpinned pip extensions (incl. dead `youtube-dl`) and apt `mopidy` unpinned (`:52`) — the root of its 39 fix-commits; its GStreamer patch (`patches/fix-gstreamer-structurewrapper.py:26`) no-ops silently if the source drifts. `rompr/Dockerfile:38` fetches executable PHP with `curl -k` (TLS off) and never drops root (`:6` `USER root`, no later USER). `vifm/Dockerfile:24-25` has a broken `&&` chain (chown/chmod become no-op args to `update-ca-certificates`). `kube-exec` runs as root with no `USER`, no `py_compile` gate. mopidy/vifm/kube-exec leave a non-PID1 process (no `exec`) so SIGTERM isn't forwarded. → **Silent drift lands as master fix-storms; supply-chain and container-hardening gaps.** Fix: renovate-managed pinned requirements, drop `-k`, non-root, `&&`, `exec`, py_compile CI. **NEW · PRD 00042.**

15. **Repo hygiene and topology docs are stale.** README lists 6 of 20 images and there is no committed doc describing koolna topology (only the gitignored capsule has it). koolna-cache is dead (operator wiring removed in 6fef8d2; `koolna_controller_test.go:1568` asserts no `HTTP_PROXY`; no consumers outside its own dir) yet CI rebuilds it and its README still claims the operator mounts it (`README.md:9-10`). Dead nested workflows (`apps/koolna-operator/.github/workflows/`, `apps/exchanger/.github/workflows/ci.yml`), a `yamllint.config.yaml:11` ghost (`apps/sw-factory/`), and an orphan `apps/koolna-operator/.ci-trigger` exist. clara's `backend/uploads/` (11 fixtures) is committed and **not gitignored**. Operator CHANGELOG has duplicate `### Added`/`### Changed` blocks (the known bug, live again). → **Onboarding friction; wasted CI; a real upload one `git add` from history.** Fix: README table + ARCHITECTURE.md; retire koolna-cache; delete cruft; gitignore uploads. **NEW · PRD 00043.**

### Low (folded into the PRDs above, not separately tracked)

- Operator: every reconcile error → `Phase=Failed` + cleared PodName/IP (`:197-207`) flashes Failed on transient 409s → folded into 00034.
- Operator: sidecar has no `seccompProfile`/drop-ALL with SYS_ADMIN+SYS_PTRACE (`:921`) → folded into 00035-adjacent hardening note (documented, not blocking; nsenter design itself is sound).
- `get-latest-versions.yaml:56` interpolates scraped `matrix.version` straight into a `run:` line under `BOT_TOKEN` (injection) + no timeouts → folded into 00042.
- exchanger: partial-failure `mark_done()` still clears checkpoint (`main.py:96`); wrong return-type annotation (`backfill.py:92`); 1036-line `database.py` → folded into 00036.
- clara `settings/+page.svelte` 1365 lines; open registration → noted, clara is **frozen** (see below).

---

## What the architecture gets right (do not "fix")

- **Operator**: typed conditions with ObservedGeneration; fail-loud layered digest-pin enforcement (startup crash + CRD admission); pod-spec/validation/phase are pure functions with real unit tests (the envtest-free seam already exists); restart-safe stateless reconcile (pod re-adopted by label).
- **exchanger**: clean `routes → services → Protocol-typed DB` layering; SQLite done right (single shared connection under `threading.Lock`, WAL, `BEGIN IMMEDIATE` export, v0→v7 stepwise migrations); commit 8005ad4 (multi-slot backfill) is **correct** — validated missed-run catch-up, duplicate-run guard, graceful shutdown.
- **clara**: 15 modular feature packages, argon2+JWT-in-httponly-cookies, NetworkPolicies/PDB/TLS ingress, alembic migrations. Architecturally sound; **feature-frozen since April 2026** — recommend keep renovate/CI green, ship only the uploads-gitignore fix, invest only if the 2026-02 plan reactivates.
- **Fleet**: every FROM digest-pinned + Renovate-managed; consistent apt idiom; distroless-nonroot for tqm/operator/webui; third-party GitHub Actions all SHA-pinned; bats suite genuinely wired into CI; PLATFORM files present and consumed by buildx across all 20 images.

## Checked and safe (hazards ruled out)

- Operator restart mid-bootstrap: no in-memory state; phase recomputed from pod annotations. Status-update races: one worker per key; webui uses MergePatch not Update, so stale partial structs can't clobber. Cache-PVC wipe on CR delete is **by design** (only the *workspace* PVC under Retain is the bug).
- webui: RBAC is namespace-scoped Role, `pods/exec` limited to `create`; credentials never logged (git token in 0600 temp file, `ExitError` only); `CheckOrigin` same-origin enforced; CR-name injection backstopped by apiserver validation.
- exchanger: zero SQL injection (all parameterized); restore path-traversal blocked by strict timestamp regex; API keys env-only, never logged; ClusterIP only, no Ingress in repo.
- Shell: `rc=0; cmd || rc=$?` idiom now consistent; one-way `failed` marker + annotation freeze correct; a0e77a6 koolna-attach fix itself correct.
- `startup.sh` is **fully removed** (407c071) — the capsule's "no-op kept for backward compat" invariant is stale and has been corrected.

## UNVERIFIED (read-only audit; stated as such, not as findings)

- The Retain/GC data-loss path is reasoned from Kubernetes ownerRef GC semantics + the envtest gap; not reproduced on a live cluster (confidence high — the ownerRef and the missing Retain branch are both confirmed in source).
- Whether clusters deploy operator/CRD from master or release tags (determines real-world exposure of the unreleased rename and the stranded releases).
- Whether TLS terminates upstream of the webui ingress (manifest is HTTP-only as written).
- Whether any out-of-repo cluster still applies `apps/koolna-cache/deploy/` (retirement precondition — PRD 00043 gates retirement on confirming this).
- pnpm 10.33.4 upstream-regression vs stale-aqua-registry (either way the repo-side pinned-old-base mechanism is the cause).

---

## Commit-history pain synthesis (lens 7)

| Module | Fix-of-fix count | Underlying flaw | Ends with |
|--------|-----------------|-----------------|-----------|
| `koolna_controller.go` | 32 | create-only reconcile: spec fixes unobservable without manual pod delete | PRD 00034 (converge) then 00038 (split) |
| webui frontend (xterm/Terminal) | 24 | renderer/glyph-fidelity coupling — each fix swapped a renderer backend; **settled** at bf9854b (DOM renderer) | already abated — no PRD |
| `session-manager/entrypoint.sh` | 10 | `set -eu` + silent-failure loop bodies | PRD 00032 |
| `mopidy/Dockerfile` | 32 | unpinned apt+pip resolution at build time; goss checks port only | PRD 00042 |
| `release.yaml` | 8 | 4× duplicated build blocks; every fix lands 4× | PRD 00040 |

Root-cause insight: the koolna core keeps re-fixing the same two classes — **(a) a controller that never converges** and **(b) shell that fails silently under `set -eu`**. Finishing 00034 and 00032/00033 removes both classes, not individual symptoms.

## Top-3 user-facing wins

1. **Live spec edits actually take effect** (PRD 00034). Today changing a koolna's image/resources/branch is a silent no-op until a manual pod delete — the single most surprising behavior for the operator's user. Converging reconcile makes the CRD behave like every other Kubernetes resource. *What it takes:* input-hash annotation + recreate-on-drift.
2. **Backfills land at the intended local time and survive PVC loss** (PRD 00036). The exchanger user sets "16:30" and means Prague; today it fires at UTC and the only backup dies with the DB. *What it takes:* one env var + one CronJob.
3. **Dependency updates flow again** (PRD 00031). Ten weeks of red Renovate PRs means the whole fleet is drifting off current bases. Unjamming restores the automated-freshness the repo is built around. *What it takes:* fix the cargo-binstall checksum pattern + pnpm install.
