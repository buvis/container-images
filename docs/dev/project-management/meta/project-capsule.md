# Project Capsule: container-images

Generated: 2026-05-06 (refreshed 10x; last 2026-12-11)


## Key Invariants

- Operator runs in `koolna` namespace (was koolna-system, dropped in recent clusters refactor)
- Init container runs as root (alpine/git → now `koolna-git-clone`), main container as configurable user — must chown /workspace after clone
- PVC is single "home" volume mounted at workspace subPath for both main container and session-manager sidecar
- Dotfiles install + `mise install` run in the **main container** as PID 1 (executes `/cache/.koolna/bootstrap.sh` written by koolna-git-clone) so memory bills to koolna's 8Gi cgroup, not the sidecar's 512Mi
- Session-manager sidecar handles only root-privileged work (sshd, credential sync, tmux); waits on `/cache/.koolna/ready` and forwards `/cache/.koolna/phase` into the `bootstrap-step` annotation
- Session-manager locates koolna's PID via `/cache/.koolna/pid` (written by bootstrap.sh) — the old `/proc` scan for `sleep infinity` cmdline failed during install
- `bootstrap.sh` is a standalone file (extracted from Go heredoc in 5852fda), bakes into koolna-git-clone, and is parameterized via env vars (`KOOLNA_DIR`, `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`, `LAST_SYNC_HASH_FILE`, `POLL_INTERVAL`) for test isolation
- startup.sh was FULLY REMOVED in 407c071 (along with sync-auth-to-secret.sh); no live references remain (CHANGELOG-only). The old "no-op kept for backward compat" note is stale.
- Image-agnostic: username/uid/homePath removed from CRD; fixed /workspace and /cache paths used; `spec.runAsUser` (default 1000) controls UID
- Each container needs Dockerfile, VERSION, PLATFORM files; CI auto-detects category (apps/ vs base/)
- koolna-base is a slim foundation: git, curl, neovim, lazygit, vifm, mise, kubectl, zsh, fish. No language runtimes
- Stack images extend koolna-base: koolna-rust (build-essential, rust, cargo-binstall), koolna-python (python, uv, ruff, poetry), koolna-node (node 24, pnpm, deno), koolna-dev (bakes personal CLI tooling via mise)
- CI dependency graph: koolna-base change triggers rebuild of all stack images (DEP_MAP in dep-map.json, consumed by test.yaml and release.yaml)
- SSH public key is delivered via per-Koolna ConfigMap (`<name>-ssh`) mounted at `/etc/koolna/ssh/authorized_keys` — NOT the old `KOOLNA_SSH_PUBKEY` env var
- .koolna config lives at /cache/.koolna (moved from /workspace in recent refactor)
- CURL_CA_BUNDLE set in koolna containers
- koolna-token-broker was removed in 155cbc2 — replaced by koolna-env-defaults Secret injection
- **Operator-managed images are digest-pinned**: `KOOLNA_GIT_CLONE_IMAGE` and `KOOLNA_SESSION_MANAGER_IMAGE` env vars must match `repo:tag@sha256:<64hex>` (host:port prefix accepted since ee57e77); operator refuses to start otherwise. Pins live in `koolna-images` ConfigMap, watched by stakater reloader (auto-mode, because kustomize `namePrefix` rewrites configMapRef names but does NOT transform annotation values — explicit `configmap.reloader.stakater.com/reload` would silently break)
- CRD admission rejects non-digest references for `spec.images.gitClone` / `spec.images.sessionManager`; per-CR override beats ConfigMap default
- Bootstrap state surfaces via typed `Bootstrapped` condition (Reasons: `Bootstrapped`, `BootstrapFailed`, `Bootstrapping`); `Failed:` prefix in `koolna.buvis.net/bootstrap-step` annotation drives `BootstrapFailed` so failures surface in seconds, not after the 40-min probe ceiling
- POSIX `set -e` does NOT exempt `cmd; rc=$?` — the assignment never runs on cmd failure. Use `rc=0; cmd || rc=$?` instead
- Bats test harness lives at `tests/shell/` (added 90dd475); covers bootstrap.sh trap, `wait_for_bootstrap`, and credential helpers extracted into `apps/koolna-session-manager/lib.sh`
- BREAKING change in unreleased operator: `Spec.Resources.session-manager` (kebab) renamed to `sessionManager` (camelCase) for consistency with `Spec.Images.sessionManager`. Existing CRs must update the key.

## Architecture Decisions

- Terminal decoupled from pod: browser → koolna-webui WS → kubectl exec → session-manager → nsenter → main container shell
- koolna-session-manager sidecar uses nsenter with SYS_ADMIN capability + shareProcessNamespace + `--cgroup` flag to exec into main container's namespaces and bill memory to koolna's cgroup
- Sidecar handles tmux session management, sshd, and credential sync; bootstrap (dotfiles + init command) moved to main container as of #411
- Release workflow: paths-filter detects changed containers, builds only those, generates changelogs, creates GitHub releases with tags
- Release tag format: `{container}/v{version}` (e.g. `koolna-base/v0.2.0`)
- Token broker replaced: Claude auth uses koolna-env-defaults Secret with simple setup-token (1 year validity, no refresh). Paste-credentials flow via webui for bootstrap.
- Renovate config extends tbouska/renovate-config, uses customManagers:dockerfileVersions for VERSION file bumps, has python in its own update group, koolna-dev mise tools grouped, k8s.io/* + controller-runtime pinned `<0.36.0`, Renovate's npm run cannot regenerate the exchanger and koolna-webui lockfiles (EALLOWREMOTE, issue #669), so Dependabot owns them and Renovate npm is disabled there; postgres majors are held (volume needs dump/restore); TypeScript 7 is on hold (see AGENTS.md); plus a project-scoped `customManagers` regex (matchStringsStrategy: any) for `koolna-images-configmap.yaml` digest pins
- Workspace clone split into its own image (koolna-git-clone) so the operator wires it as a dedicated init container; bootstrap.sh extraction (5852fda) decouples it further from Go
- Shell helpers extracted from `entrypoint.sh` into `lib.sh` (pure refactor for testability) — runtime contract unchanged

## Component Boundaries

- **koolna-operator**: CRD → Pod/PVC/Service reconciliation. Owns validation and pod spec construction. Surfaces `Bootstrapped` condition + printer column.
- **koolna-webui**: REST API (Go) + React frontend. Creates CRs via dynamic client. Terminal proxy via kubectl exec
- **koolna-base**: Convenience dev image with user bob, dev tools (base/)
- **koolna-session-manager**: Alpine sidecar with tmux, nsenter, git, curl (apps/). Annotates `koolna.buvis.net/bootstrap-step` on the pod; freezes annotation after `failed` marker; exits non-zero so pod surfaces as not-ready.
- **koolna-git-clone**: Init-container image (apps/). Runs workspace clone before main container starts and writes `/cache/.koolna/bootstrap.sh` for the main container to exec.
- **koolna-cache**: Squid proxy for caching downloads (apps/) — note operator no longer wires squid into koolna pods (HTTP_PROXY env vars removed; mise PVC cache used instead)
- **exchanger**: Multi-provider exchange rate proxy with SQLite, FastAPI, daily auto-backfill
- **clara**: SvelteKit frontend app
- **snapserver**: New image tracking upstream Snapcast v0.35.0
- Operator and webui share no code. They communicate through the CRD

## Active Work

### Batch 202612262017 (autopilot, started 2026-12-26)

Same branch. Third loop run: 00038, 00042, 00060. The code of 00038 and 00042 is already committed; the run closes what is left and reviews it.

- [x] 00038-operator-controller-split-and-crd-validation-v1 (1 cycle; 1 deferral: `make lint` not run, close on CI job `koolna-operator-go`)
- [x] 00042-supply-chain-security-hardening-v1 (1 cycle; 3 deferrals: hadolint/shellcheck on rompr and tqm not confirmed, image builds and goss run first in CI)
- [x] 00060-koolna-report-a-refused-edit-without-losing-the-pod-v1 (2 cycles; 1 deferral: no frontend test for the new error display, not checked in a browser; backlog drained 2026-12-26)

Observations: warden refused `make lint` in the sandbox. The operator test gate of 00038 was `python3 docs/dev/tmp/operator_gate.py`.

### Batch 202612261011 (autopilot, started 2026-12-26)

Same branch. Second loop run: 00033 (tolerant probe, user decision 2026-12-25), then 00057. 00032 and 00034 are closed in `prds/done/`; 00038 and 00042 stay in hold for the user (plan step 4a).

- [x] 00033-koolna-sidecar-self-healing-v1 (1 cycle; 1 deferral: `validate_version.bats` failures, owned by held 00042; stub 00058 minted in hold for the same item)
- [x] 00057-operator-keep-pod-when-replacement-is-refused-v1 (1 cycle; backlog drained 2026-12-26)

Observations: held stub 00058 repeats the 00042 mode-644 item; close it when 00042 lands. Carl (Gemini) failed twice in the 00033 review (model not available).

### Batch 202612242238 (autopilot, 2026-12-24 to 2026-12-26, closed)

Branch `feature/backlog-batch` (worktree; forked at c846a7ec, master has 2 newer dep commits). 00045 is done (runner validation inconclusive).

- [x] 00029-operator-retain-pvc-data-loss-v1 (2 cycles)
- [x] 00030-ci-fail-closed-test-gate-v1 (1 cycle; gate behavior is confirmed only by the next real CI run, note it in the PR)
- [x] 00032-koolna-bootstrap-silent-failure-resilience-v1 (closed 2026-12-26; stubs 00046-00048 closed)
- [x] 00033-koolna-sidecar-self-healing-v1 (second run, 1 cycle; stub 00059 in hold)
- [x] 00034-operator-converging-reconcile-v1 (closed 2026-12-26; its open finding became 00057, corrected by 00060)
- [x] 00035-webui-exec-surface-hardening-v1 (2 cycles; 3 deferrals in the batch deferred JSON, stub 00052 in hold)
- [x] 00036-exchanger-backfill-timezone-and-backups-v1 (2 cycles; 3 deferrals; stubs 00053-00054 in hold)
- [x] 00037-koolna-marker-contract-single-source-v1 (2 cycles; 2 deferrals, one HIGH test hardcodes bootstrap.sh; stub 00055 in hold)
- [ ] 00038-operator-controller-split-and-crd-validation-v1 (backlog; all code committed, the last part in 9494ca99; needs its review)
- [x] 00039-webui-operator-type-drift-elimination-v1 (1 cycle; 1 deferral: CLAUDE.md webui guardrail still describes the deleted `k8s/types.go`)
- [x] 00040-ci-reusable-build-workflow-v1 (1 cycle; the release push path first runs on the merge to `master`, note it in the PR)
- [x] 00041-release-automation-stranded-releases-and-guards-v1 (2 cycles; empty-notes guard and CHANGELOG lint only; the guard first runs in the next release, note it in the PR)
- [ ] 00042-supply-chain-security-hardening-v1 (backlog; all code committed, mode fixed in b2e3f1f2; needs its review)
- [x] 00043-repo-hygiene-and-topology-docs-v1 (1 cycle; stub 00056 minted in hold)
- [x] 00044-packaging-hygiene-and-reproducibility-v1 (1 cycle; hadolint refused by warden, not run; the 13 `validate_version.bats` failures belong to held 00042)
- [x] 00049-operator-pod-hash-spec-only-and-adoption-v1 (1 cycle; batch drained 2026-12-26, held PRDs above stay in `prds/hold/`)

Observations: warden blocks `gofmt` and `controller-gen` in agent sessions, so manifest drift checks must run outside them. CI does not run the webui Go or vitest tests. The full gate for 00037 was `python3 docs/dev/tmp/koolna_gate.py`.

## Related context

- Repo hits for 00034 are only the PRD's own backlog copy in the main checkout; nothing else related surfaced. Portfolio not queried on 2026-12-25.
- `prds/backlog/00033-koolna-sidecar-self-healing-v1.md:123` - 0.0159 (repo copy in main checkout); other hits are 00038's own PRD. Portfolio not queried.
- `reviews/00032-koolna-bootstrap-silent-failure-resilience-v1-review-01.md:52` - 0.0161 (Blake's finding R14: the sidecar resolves TARGET_PID once and never recovers; 00033 fixes it). The portfolio query gave the same hits.
- Topic (2026-12-26, third run): "backlog batch Split koolna_controller.go and move validation to CRD markers". Repo hits are only 00038 and 00037 backlog copies in the main checkout. Portfolio not queried. Staleness (portfolio): code stale=166 dead=690, prd stale=13 dead=567.
- Topic (2026-12-26): "backlog batch Koolna sidecar self-healing on main-container restart". Staleness (portfolio): code stale=196 dead=690, prd stale=13 dead=681.

## Earlier Work

### Evolution assessment 2026-07-09 → PRD batch 00029-00044 (backlog, not yet started)

Status 2026-12-11: 00031 (Renovate unjam) shipped as PR #540 and sits in `prds/done/`. The other 15 (00029-00030, 00032-00044) are in `prds/backlog/`; the 2026-12-10 backlog review gives GO with 0 Blocking (`audit-results/backlog-review-2026-12-10.md`). Working docs now live in tracked `docs/dev/project-management/` (PR #692).

Full repo self-assessment run via `assess-evolution` (7 parallel read-only auditors, every load-bearing claim re-verified against source). Report: `docs/dev/project-management/audit-results/evolution-assessment-2026-07-09.md`. Ordering authority: `docs/dev/project-management/audit-results/ROADMAP.md`. 15 session-sized PRDs numbered so autopilot's lowest-first drain = execution order.

- **P0 (00029-00031)**: Retain-policy workspace-PVC data-loss (PVC ownerRefs defeat `deletionPolicy: Retain`, envtest has no GC so the test is a false pass); CI "Test" summary gate is fail-open (skipped/cancelled/new-job reads green → untested Renovate automerge); Renovate pipeline jammed ~10 weeks (cargo-binstall version+static-SHA can't co-bump; pnpm 10.33.4 aqua tarball missing).
- **P1 (00032-00036)**: koolna `set -eu` silent-failure class (credential loop dies on curl blip; mise-install failure invisible; dotfiles `-d HEAD` cache never hits); sidecar can't self-heal main-container restart (stale pid latch, no LivenessProbe); operator create-only reconcile = **keystone root cause of 37 controller fix-commits**; webui unauthenticated cross-namespace exec surface; exchanger backfill runs UTC + backups on same PVC as DB.
- **P2 (00037-00040)**: single-source the marker contract; split 1099-line koolna_controller.go + CRD validation; kill webui↔operator type/phase drift; extract 4× duplicated CI build blocks.
- **P3 (00041-00043)**: 3 stranded unreleased VERSION bumps (git-clone 0.3.2, session-manager 0.5.0, koolna-base 0.3.2) + release guards; packaging/supply-chain hardening; repo hygiene + ARCHITECTURE.md + retire dead koolna-cache.

Root-cause insight: two flaw classes drive most koolna churn — (a) a controller that never converges (00034/00038), (b) shell that fails silently under `set -eu` (00032/00033/00037). Finishing those removes the classes, not just symptoms.

### Batch 202605101200 (autopilot)

- [x] `00026-koolna-single-tmux-session-v1` (2 cycles) — collapsed manager/worker tmux into one `web-remote` with `exit-empty off`; shipped `koolna-attach` helper that recreates the session via persisted `/tmp/koolna-web-remote-cmd`; dropped `?session` query and `/terminal/{name}/{session}` segment; single shell-icon button per koolna row. Hard URL/image cut. Live Phase 3 deferred.
- [x] `00027-koolna-base-xdg-persistence-and-path-hardening-v1` (3 cycles) — koolna-base sets `XDG_DATA_HOME=/cache/xdg-data` (mason/nvim persistence across pod recreate); ships `/etc/profile.d/koolna-paths.sh` for dotfile-resilient login PATH; goss asserts file mode/content + `XDG_DATA_HOME` value + `XDG_CACHE_HOME=""` negative invariant; clone.sh pre-creates `/cache/xdg-data` before the existing chown sweep. `XDG_CACHE_HOME` deliberately dropped (would re-introduce operator-fixed uv-hardlink regression). Doubt-review removed the now-redundant `~/.profile` PATH append (`e11c83d`). Phase 2 live cluster verification deferred to batch end.
- [x] `00028-operator-pulling-image-phase-v1` (2 cycles) — `KoolnaPhasePullingImage` constant + `isPullingImage`/`containerIsPulling` heuristic (init-first, empty `ImageID`, Running/Terminated guards) + Ready-condition case (`Reason=PullingImage`, `Message="kubelet is pulling the image"`) + webui `phaseBadgeStyles["PullingImage"]` + TS union update. Cycle 1 added stale-layer regression test and fixed orphan `readyConditionFor` comment; cycle 2 clean; doubt-review added `TestContainerIsPulling` direct guard coverage (`cf8bacc`). Phase 2 live cluster verification (force clean pull, verify phase + `kubectl describe`) deferred to batch end.

Observations:
- User actively curates autopilot output. Commit `829f762` removed cycle-1 attachCommand var + TestTerminalProxy_AttachCommand test as "slop"; the no-session contract is still tested via `TestTerminalProxy_NoSessionValidation`. Autopilot deferred re-adding rather than fighting the user's commit — correct call. Lesson: rework agents over-pin contracts; check before adding wrapping vars/tests around tiny literals.
- react-hooks v6 `react-hooks/set-state-in-effect` bars setState in the synchronous useEffect body. Pattern that works: `Promise.resolve().then(() => { if (!cancelled) load() })` plus a cancelled flag, alongside the existing setInterval.
- Bats `argc=N` invocation pin (recording argc and each `arg=` on its own line) catches `"$cmd"` → `$cmd` word-splitting regressions in shell scripts that pass commands to tmux/exec/etc.
- `XDG_*_HOME` envs interact with downstream caches: pinning `XDG_CACHE_HOME` to a shared PVC layer can break uv's hardlink optimization. When an image sets XDG_* roots, audit any cache-side tools (uv, mise, npm, pip) that rely on rename/hardlink semantics across filesystems. Cross-check operator's pod-spec env list to avoid layer-vs-pod conflicts.
- Blind-review (Sonnet) on a small Dockerfile/goss/shell PRD still surfaced 4 Important findings; doubt-review reclassified one (~/.profile redundant append) from defer-to-batch-end to immediate FIX. Lesson: when a blind reviewer flags Important and the fix is one line with zero behavioral change, default-to-FIX beats CLAUDE.md's "don't refactor beyond what's asked".
- PRD 00028: blind-review on a small Go-controller heuristic PRD found 0 critical/important and 3 minors (one of which — direct helper-isolation test — doubt-review correctly reclassified as FIX). When the spec/code is small enough for one human to hold in head, blind review still earns its keep by catching naming drift between PRD prose and impl (`phaseClassMap` vs. `phaseBadgeStyles`) and missing isolation tests for nil-guarded helpers.
- PRD 00028: review-work-completion's `gather-context.sh` produces a 0-line diff when the current branch is master (it diffs against `origin/HEAD`, which equals HEAD on a fast-forward). For master-tracked work, manually scope the diff to the PRD's commit range and rewrite the context's "Changed Files" + "(N lines)" markers so reviewers actually see the code. (Or land each PRD on a feature branch — preferred but not the current flow.)

### Batch 202605061850 (autopilot, completed)

- [x] `00024-operator-surface-oom-during-bootstrap-v1` (3 cycles; cycle-3 hard-stop). Operator now sets `Bootstrapped: False` with `Reason=OOMKilled` or `Reason=ContainerTerminated` when `containerStatuses[].lastTerminationState.terminated` shows OOMKilled or non-zero exit, message embeds the contemporaneous bootstrap-step + restart count. Cleared on Phase=Running. Blind-reviewer re-raised the cycles-1/2/3 timestamp finding, reinforcing that PRD wording (not the code) is the issue.

Observations: blind-review (Sonnet) on a per-PRD basis is paying off — independent recurrence of an already-dismissed finding raised confidence in the dismissal. The 60s `RequeueAfter` is already covered by `Owns(&corev1.Pod{})`; do not let cosmetic backoff settings be re-litigated. 4 low-severity tech-debt items deferred to batch-end review (lint debt, internal/status/ extraction, kubelet drift test, FinishedAt zero-value guard).

### Recent Completions (Batch 202604271200 + follow-ups)

- [x] 00020-koolna-dev-bake-tools-and-cache-layout-v1 (3 cycles)
- [x] 00021-bootstrap-observability-v1 (2 cycles; blind review caught 3 Critical races)
- [x] 00022-operator-image-pinning-v1 (2 cycles; cycle-2 caught kustomize-namePrefix reloader bug)
- [x] 00023-session-manager-state-persistence-v1 (3 cycles; cycle-2 caught set-e regression in cycle-1 rework)

Post-PRD landings since 2026-04-28 (not in any open batch):
- snapserver v0.35.0 (new image tracking Snapcast 0.35; goss process check instead of port-only; force stdout logging; persist /home/kah/.config/snapserver)
- koolna-session-manager v0.4.3: json-escape bootstrap-step before merge-patch; suppress `set -e` on upsert_secret; record sync hash only after upsert succeeds; surface python stderr from `ensure_claude_onboarded`; break .claude.json rewrite loop by running `ensure_claude_onboarded` once post-bootstrap
- koolna-operator v0.6.0 with image-pinning landed; further unreleased work since: BREAKING rename `Spec.Resources.session-manager → sessionManager`; digest pattern accepts `host[:port]/` registry prefix; shared `resolveImage` helper extracted
- koolna-git-clone: bootstrap.sh extracted from Go heredoc to standalone file
- New `tests/shell/` bats harness covering bootstrap.sh trap, `wait_for_bootstrap`, credential helpers
- Issue #428 credential-loop portion fixed; SSH host-key portion verified as not-a-bug on test-private 2026-04-30 (plain `kubectl delete pod` preserves the cache-PVC-stored key; original report was from CR delete/recreate which legitimately wipes the PVC by design)

### Lessons (from prior batches, retained)

- POSIX `set -e` does NOT exempt `cmd; rc=$?`. Use `rc=0; cmd || rc=$?`. Audit any `set -eu` script for set-e pre-emption before committing.
- Implementation-aware reviewers can all miss the same race; blind review is not a formality.
- Kustomize `namePrefix` rewrites configMapRef.name but NOT annotation values. Use `reloader.stakater.com/auto: "true"` when a Deployment consumes only one ConfigMap.
- For new operator binary env vars, validate at the system boundary (cmd/main.go) AND at the helper layer.
- `make manifests` regenerates CRD YAML; `make generate` regenerates deepcopy. Both must run after any koolna_types.go change.
- Always read existing CHANGELOG structure before prepending entries — duplicate `### Added` blocks have shipped twice.
- click-based CLIs without `@click.version_option` reject `--version`; goss should use `--help`.
- mise pipx backend's `extras = "all"` syntax is the inline-table form.

## GitHub State (refreshed 2026-12-26)

- Open: issue #424; PRs #782/#781 (Dependabot), #582 (ubuntu 26 runner, unmerged), #580 (TS 7, held on purpose).
- Test, Release and CodeQL on master green 2026-12-26; last Release failure 2026-12-20 (koolna-dev build); latest release koolna-session-manager/v0.5.0.

## GitHub State (2026-07-09, historical)

- **1 open issue**: #424 (bake runtime tools to cut 13 min bootstrap) — partially addressed via PRD 00020.
- **10 open Renovate PRs**, several RED: #536 lock-file, #532 xterm v6 (BLOCKED, see memory), #526/#512/#507 koolna-dev mise, #525 kubernetes v36, #520 eslint v10, #516/#502 all-non-major, #508 pnpm v11. Test job red on koolna-node/rust/dev builds — root-caused (see below), fixed by PRD 00031.
- **CI RED on two fronts** (not just PR branches): (1) scheduled `get-latest-versions` on master failed — GitHub hosted-runner **capacity** failure ("job not acquired by Runner"), NOT code, no retry so that cycle was lost; (2) Renovate PR `Test` runs fail at "Build stack (koolna-node/rust/dev)" — **cargo-binstall version+static-SHA can't co-bump** (`base/koolna-rust/Dockerfile:22-23`, `koolna-dev:34`) + **pnpm 10.33.4** aqua registry expects a `pnpm-linux-x64.tar.gz` upstream doesn't publish. → PRD 00031.
- **3 stranded unreleased VERSION bumps**: koolna-git-clone 0.3.2 (tag v0.3.1), koolna-session-manager 0.5.0 (v0.4.3), koolna-base 0.3.2 (v0.3.1). Release job only reconciles the pushed set → one failed run strands a release. → PRD 00041.

## Project Health

- **Working tree clean**, master up to date with origin. Backlog now holds PRDs 00029-00043 (evolution batch, not started).
- **Architecture is mostly sound** under adversarial audit — the assessment's "what it gets right" + "checked and safe" lists are long. The issues are localized, not systemic rot.
- **Two confirmed structural risks** outrank everything else: workspace-PVC data loss under Retain (00029) and the fail-open CI merge gate (00030). Both are silent — no error today, failure on the next delete/skip.
- **koolna-cache is dead** — operator stopped wiring it (6fef8d2); no consumers outside its own dir; its README still falsely claims operator wiring. Retirement gated on confirming no external cluster applies its `deploy/`. → PRD 00043.
- **Renovate flow is NOT healthy** — jammed ~10 weeks (was "healthy" in the prior capsule; that is now stale). Unjam = PRD 00031.
- **xterm v6 memory still valid** (PR #532 open): addons still beta-only. Do not merge.

## Project Memories

- **git fields required in koolna-webui**: frontend enforces git identity + credentials as required even though API accepts them as optional — don't relax this on reviewer feedback.
- **xterm v6 blocked**: `@xterm/xterm` v6 in webui needs all three addons (`addon-fit`, `addon-web-links`, `addon-webgl`) on stable v6-compatible releases (currently only beta). CI compiles but runtime breaks. Don't merge a Renovate xterm-v6 PR until addons catch up.
