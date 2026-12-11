# Backlog review - container-images - 2026-07-09

Verdict: **GO** — all 16 PRDs READY after the apply pass. (Opened NO-GO with 1 Blocking: 00043 unattended-hang; resolved below.)

Reviewer note: these 15 PRDs were authored earlier in this same session by the assessment. Lens D (grounding) was re-verified **inline** against the repo (not via 15 subagents) because every citation was freshly established hours ago; the re-grounding greps all passed (operator PVC ownerRefs `:362/:412`, `reconcilePod` create-only `:538`, `test.yaml:285` gate, cargo-binstall SHA `rust:23/dev:34`, exchanger `backup_dir:40`, clara uploads un-ignored, webui no NetworkPolicy, and the previously-unverified 00039 module-path claim — all hold). Fail-loud: no lens was skipped; the only automated-scan caveat is the stub scan's false positives (below).

## Map

| # | PRD | template | lines | subsystems | depends on | verdict |
|---|-----|----------|-------|------------|------------|---------|
| 00029 | operator-retain-pvc-data-loss | minimal | 47 | operator | — | READY |
| 00030 | ci-fail-closed-test-gate | minimal | 60 | CI | — | FIX (tighten acceptance) |
| 00031 | ci-unjam-renovate-pipeline | minimal | 61 | base/CI | — | FIX (tighten acceptance) |
| 00032 | koolna-bootstrap-silent-failure | standard | 120 | session-mgr, git-clone | — | READY |
| 00033 | koolna-sidecar-self-healing | standard | 131 | git-clone, session-mgr, operator | 00032 (same files) | FIX (catchup: force) |
| 00034 | operator-converging-reconcile | standard | 105 | operator | 00029 (soft order) | FIX (catchup: force) |
| 00035 | webui-exec-surface-hardening | standard | 134 | webui | — | READY |
| 00036 | exchanger-backfill-tz-and-backups | minimal | 63 | exchanger | — | FIX (headless acceptance) |
| 00037 | koolna-marker-contract-single-source | minimal | 71 | git-clone, session-mgr, operator | 00032, 00033 | FIX (catchup: force) |
| 00038 | operator-controller-split | minimal | 64 | operator | 00034 | FIX (catchup: force — stale citations) |
| 00039 | webui-operator-type-drift | minimal | 61 | webui, operator | — | READY (design note) |
| 00040 | ci-reusable-build-workflow | minimal | 54 | CI | 00030, 00031 | FIX (tighten acceptance) |
| 00041 | release-automation-stranded | minimal | 68 | CI | — | FIX (tighten acceptance) |
| 00042 | packaging-and-supply-chain | standard | 130 | 6 images + CI | — | READY (sizing question) |
| 00043 | repo-hygiene-and-topology-docs | minimal | 66 | docs, koolna-cache, cruft | — | **FIX (Blocking)** |

All cross-PRD dependencies point to LOWER numbers — no order breaks (lens E clean).

## Findings

### Blocking

- **[00043] Lens B — koolna-cache retirement needs human confirmation of external cluster state → unattended hang.** Task (Phase 1): "confirm (and record in the PR) whether any out-of-repo cluster applies `apps/koolna-cache/deploy/`; if none, delete...". The unattended loop cannot observe out-of-repo cluster state; it will either hang waiting for a human or guess. **Fix:** make the autonomous default the safe non-destructive path — correct the README to a deprecation banner and keep the image — and move actual deletion of the app dir to an explicit attended follow-up (or gate it behind a stated signal). This keeps 00043 fully headless.

### Non-blocking

- **[00033, 00034, 00037, 00038] Lens E — cross-invalidation: later PRDs edit files their predecessors change in the same batch, so their `file:line` citations are stale at execution time.** 00038 splits `koolna_controller.go` after 00034 restructures it (its `:566-1026`/`:420-430`/`:195-207` shift); 00037 re-touches `bootstrap.sh`/`entrypoint.sh` after 00032/00033; 00033 edits `bootstrap.sh` after 00032; 00034 edits after 00029. Mechanism: planner follows stale Locations → invented edits. **Fix:** add `catchup: force` frontmatter to 00033, 00034, 00037, 00038 so each session re-grounds. One line each.
- **[00036] Lens B — acceptance "or a documented manual check" is not headlessly verifiable.** The TZ task offers a manual check as an out. **Fix:** bind it to a headless assertion — the deployment manifest contains `TZ: Europe/Prague` (greppable) plus a unit test that sets TZ and asserts `schedule`'s computed next-run.
- **[00030, 00031, 00040, 00041] Lens B — CI-workflow PRDs lean on "reasoning/dry-run" acceptance.** Inherent to GitHub Actions YAML: autopilot commits locally and does not push/trigger CI, so behavioral verification can't run in-loop. Not wrong-TDD (no TDD for YAML). **Fix:** tighten each to assert what IS headlessly checkable (yamllint passes; the specific `needs`/condition/sweep strings present via grep; manifest shape) and explicitly mark behavioral confirmation as deferred to the next CI run — so the reviewer doesn't thrash expecting a green pipeline in-loop.
- **[00032, 00033, 00035] Lens A/C — `tests/` appears in the Repository Structure tree with no matching `### Module:` block.** Test intent is covered by Test Strategy + tasks; cosmetic. **Fix (optional):** drop `tests/` from the tree or add a one-line Module note.
- **[00039] Lens D — the go.mod `replace => ../koolna-operator` will pull the operator's heavy deps (controller-runtime, k8s.io/* pinned <0.36) into webui.** The module paths differ (verified), so a replace is one valid route, but it may bloat/constrain webui's dep graph. The requirement already allows "a documented equivalent." **Fix:** flag for the design phase (Phase 1.5) to weigh replace-import vs a small shared-types module vs codegen.

### Questions

- **[00042] Lens F — sizing.** Bundles 6 images + 2 CI files (130 lines, 8 tasks) under one cohesive theme (packaging/supply-chain robustness). It is broad but every task is a small, independent per-file edit, so it should plan under budget. Keep as one session, or split the security-leaning half (get-latest-versions injection, rompr `curl -k`, download checksums) from the hygiene half (vifm `&&`, entrypoint `exec`, kube-exec USER, dep-map)?

### Scan caveat (fail-loud)

- The automated stub scan matched `${name}-git` in 00035 (lines 42, 111). These are **false positives** — `<name>-git` is the literal Kubernetes Secret-naming convention, not an unfilled `{placeholder}`. No real template stubs exist in any PRD.

## Reshapes

- None structural (no merge/split/renumber forced). 00042 split is offered as a Question, not required.

## Gaps

- None. Producer/consumer closed (every dependency points at a lower-numbered PRD or existing code). Every fix-type PRD (00029/00032/00033/00034) already requires its regression test. Cleanup debt closed (00038 updates all call sites; 00043 removes the koolna-cache deprecation it creates, per the reshape).

## End state after this batch

With all 15 done: the operator converges to spec and is split into tested packages with admission-time validation; koolna shell fails loud and the marker protocol is single-sourced; webui is network-isolated and drift-free against the operator; CI is fail-closed, unjammed, de-duplicated, and sweeps stranded releases; exchanger backfills at local time with off-volume backups; packaging is pinned and supply-chain-verified; docs describe every image and the koolna topology; the dead koolna-cache is deprecated (deletion deferred to an attended step). One pattern per problem, no orphaned deprecations, docs current — the repo is in shape to keep building.

## Frontmatter tuning

| PRD | suggestion | why |
|-----|-----------|-----|
| 00033, 00034, 00037, 00038 | `catchup: force` | re-ground stale citations after predecessors edit the same files |
| 00043 | `design: skip` | docs/cleanup only, no implementation design needed |
| 00029, 00030 | `default_model: opus` (already the batch default) | Critical correctness — no change needed if batch runs Opus |

## Decisions applied

1. **00043 Blocking (unattended-hang) → FIXED.** User chose *delete now*. Rewrote the retirement task to unconditionally `Delete apps/koolna-cache/ entirely`, acceptance `grep -rn koolna-cache … returns nothing`; removed the "confirm external cluster / if unconfirmable" language from Solution, Requirements, Dependencies, and the Module block. 00043 is now fully headless.
2. **00042 sizing → SPLIT** (user chose split). `00042` rewritten as **supply-chain security** (get-latest-versions injection + timeouts, rompr `curl -k`+checksum+non-root, tqm checksum; minimal template). New **`00044`** = **packaging hygiene & reproducibility** (mopidy pin+patch-guard+goss, vifm `&&`, entrypoint `exec`, kube-exec USER+py_compile, debian-slim digest, dep-map; standard template). Files split by image so no two PRDs touch the same file. Old `00042-packaging-and-supply-chain-hardening-v1.md` deleted.
3. **Cross-invalidation → FIXED.** Added `catchup: force` frontmatter to 00033, 00034, 00037, 00038, 00039, 00040, 00041 (each edits a file a lower-numbered same-batch PRD changes; force re-grounds line citations at execution).
4. **00036 headless acceptance → FIXED.** TZ task now asserts the manifest contains `TZ: Europe/Prague` + a unit test on the scheduler's computed next-run (dropped "documented manual check").
5. **00030/00031/00040/00041 CI acceptance → TIGHTENED.** Each reasoning-based criterion now asserts the headlessly-checkable part (yamllint + grep on the specific condition/needs/sweep strings, tag<VERSION via `git tag -l`) and explicitly defers behavioral confirmation to the next CI/release run.
6. **Non-blocking left as-is (documented):** `tests/` in the Repository Structure tree of 00032/00033/00035 without a `### Module:` block — cosmetic, Test Strategy + tasks cover intent. 00039's go.mod-`replace` dependency-bloat trade-off is left for design Phase 1.5 to weigh (requirement already permits "a documented equivalent").

**Post-apply re-verification:** 16 PRDs (00029-00044), no duplicate sequences, old 00042 removed; all 7 frontmatter blocks valid YAML; every task line carries `Acceptance:`; no duplicate `#### Feature:` headings; all under 205 lines; both rewritten PRDs pass full template-heading checks; every cross-PRD dependency still points at a lower number.

Backlog map verdicts, updated: **all 16 READY.** GO.
