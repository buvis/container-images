# Evolution Roadmap — buvis/container-images

Source assessment: `dev/local/evolution-assessment-2026-07-09.md`. This file is the **ordering authority**. Autopilot drains `backlog/` lowest-number-first, so **numeric order = execution order**. Every PRD is self-contained (embeds its own file:line evidence) and sized for one Opus implementation session. No PRD depends on a higher-numbered one (verified below).

## Phases

### P0 — stop the bleeding (data-loss / fail-open gate / jammed pipeline)

| PRD | Title | Severity | Why first |
|-----|-------|----------|-----------|
| 00029 | Operator: fix Retain deletionPolicy PVC data-loss | Critical | Silent user-workspace loss on CR delete |
| 00030 | CI: make the Test summary gate fail-closed | Critical | Fail-open gate lets untested Renovate merges to master |
| 00031 | CI: unjam the Renovate dependency pipeline | High | ~10 weeks of red PRs; whole fleet drifting off current bases |

### P1 — correctness / convergence (koolna runtime + drift + exchanger safety)

| PRD | Title | Severity | Notes |
|-----|-------|----------|-------|
| 00032 | Koolna: bootstrap + credential-sync silent-failure resilience | High | `set -eu` silent-death class |
| 00033 | Koolna: sidecar self-healing on main-container restart | High | Stale-PID latch, no liveness probe |
| 00034 | Operator: converge Pod/Service/Secret on spec drift | High | **Keystone** — root cause of 37 controller fix-commits |
| 00035 | Webui: harden the unauthenticated exec surface | High | Cross-namespace shell reach; NetworkPolicy + ListBranches scoping |
| 00036 | Exchanger: backfill timezone + off-volume backups + exposure guard | Med | Wrong-time backfills; backups die with the DB |

### P2 — leverage (refactors that make everything after cheaper)

| PRD | Title | Severity | Notes |
|-----|-------|----------|-------|
| 00037 | Koolna: single-source the bootstrap marker-file contract | Med | Absorbs 00032/00033 literals; adds cross-image test |
| 00038 | Operator: split koolna_controller.go + CRD validation markers | Med | After 00034; 1099→<800 lines, admission-time validation |
| 00039 | Webui↔Operator: eliminate hand-mirrored type/phase drift | Med | go.mod replace + generated TS phase union |
| 00040 | CI: extract duplicated build jobs into one reusable workflow | Med | Kills release.yaml churn; verifies goss download |

### P3 — enablement / hygiene

| PRD | Title | Severity | Notes |
|-----|-------|----------|-------|
| 00041 | Release automation: ship stranded releases + add guards | High | 3 images unreleased for months; empty-notes + dup-CHANGELOG guards |
| 00042 | Supply-chain security hardening | Med | get-latest-versions injection, rompr curl -k + root, tqm/rompr checksums |
| 00043 | Repo hygiene & topology docs | Low | README+ARCHITECTURE, retire koolna-cache (delete now), delete cruft, clara uploads |
| 00044 | Packaging hygiene & reproducibility | Med | mopidy pin + patch guard, vifm &&, entrypoint exec, kube-exec USER+py_compile, debian-slim digest, dep-map |

**Backlog-review outcome (2026-07-09):** split the original 00042 into 00042 (security) + 00044 (hygiene) per review; `catchup: force` added to 00033/00034/00037/00038/00039/00040/00041 (they edit files a lower-numbered same-batch PRD changes); 00043 koolna-cache retirement changed to unconditional delete (maintainer confirmed no external consumer). See `backlog-review-2026-07-09.md`.

## Dependency edges (verified: no forward dependencies)

- **00038 → after 00034**: the controller split reorganizes the *converged* reconcile logic, not an intermediate form. 00034 < 00038 ✓
- **00037 → after 00032, 00033**: the marker-contract single-source absorbs the shell literals those two PRDs touch. 00037 > both ✓
- **00040 → after 00030, 00031**: reusable-build refactor lands on a correct, unjammed CI. ✓
- **00041 content-fix → after its own Phase 0 lint** (internal to the PRD). ✓
- All others are independent Dockerfile / manifest / workflow / doc edits with no cross-PRD ordering constraint.

The one soft coupling: 00029 (remove PVC ownerRefs) precedes 00034 (converging reconcile) so the drift path never recreates a PVC — 00034 recreates only the Pod. 00029 < 00034 ✓.

## Root-cause insight (the highest-leverage lens)

Two flaw classes generate most of the koolna fix history:

1. **A controller that never converges** — create-only reconcile (fixed by 00034, then made maintainable by 00038).
2. **Shell that fails silently under `set -eu`** — silent-death loops and pipes (fixed by 00032/00033, then made drift-proof by 00037).

Finishing those four PRDs removes the *classes*, not the individual symptoms the git log has been chasing.

## Downstream deletion ledger

This repo's "downstream" is internal (the koolna images consume each other; webui consumes the operator CRD). Upstream work that deletes downstream code/complexity:

| Upstream PRD | Deletes / removes |
|--------------|-------------------|
| 00037 (marker single-source) | ~4 sets of duplicated `/cache/.koolna/*` string literals across git-clone, session-manager, operator |
| 00039 (type-drift) | webui's entire hand-mirrored `KoolnaSpec`/`KoolnaStatus` in `k8s/types.go` + hand-maintained TS phase union |
| 00040 (reusable build) | ~3 of the 4 duplicated ~100-line build blocks in test.yaml/release.yaml |
| 00043 (retire koolna-cache) | one whole app image + its `deploy/` + its CI matrix slot; dead nested workflows; yamllint ghost; `.ci-trigger` |
| 00038 (controller split) | ~380 lines of pod-spec logic out of the god-file into a tested package |

## Top-3 user-facing wins (compete with the safety fixes for the same hands)

1. **Live spec edits actually take effect** (00034) — today editing a koolna's image/resources/branch is a silent no-op until manual pod delete.
2. **Backfills fire at the intended local time and survive PVC loss** (00036) — today "16:30" means UTC and the only backup dies with the DB.
3. **Dependency updates flow again** (00031) — unjam ten weeks of red Renovate PRs.

## Status

All 15 PRDs are in `backlog/`, create-prd-template-compliant (minimal or standard), each with per-task `Acceptance:` clauses. Ready for `/review-prd-backlog` then `/run-autopilot`.
