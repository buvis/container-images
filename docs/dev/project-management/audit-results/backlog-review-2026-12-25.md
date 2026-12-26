# Backlog review - container-images - 2026-12-25

Verdict: GO (after the apply pass: 11 of 11 PRDs in `prds/backlog/` are READY, 0 Blocking open, 0 Questions open)

The verdict covers `prds/backlog/` on the branch `feature/backlog-batch`: 00035 to 00044 and the new 00049. It does not cover 00034 (in work, not edited), 00032 and 00033 (in `prds/hold/`). Read "Open after the apply pass" before the loop starts again.

Before the apply pass the verdict was NO-GO: 25 Blocking and 3 Questions in the 11 PRDs that the loop had not started.

## Read this first: state of the batch

Measured 2026-12-25 02:20 CET in the worktree `backlog-batch` (branch `feature/backlog-batch`, batch `202612242238`).

- The loop is stopped. This review wrote `autopilot/pause-requested` (decision D1); the loop took it at 01:34 and stopped with its state kept. No loop process runs.
- `prds/done/`: 00029, 00030, 00031, 00045.
- `prds/hold/`: 00032 (review cap, with the triage stubs 00046 to 00048) and 00033 (parked by the plan gate with `module_drift`, as the first finding below predicted).
- `prds/wip/`: 00034, build phase, task 1 of 5 done (`podInputHash` is committed). This gate does not touch `wip/`.
- `prds/backlog/`: 00035 to 00044 (edited by this review) and 00049 (new, a split of 00034, see D2).
- `master` still lists 16 PRDs in `prds/backlog/`. Those copies are stale; the batch branch is the truth until its pull request merges.

## Map

| # | PRD | template | lines | subsystems | depends on | verdict before | verdict after |
|---|-----|----------|-------|------------|------------|----------------|---------------|
| 00029 | operator-retain-pvc-data-loss | minimal | 48 | operator | - | done | done |
| 00030 | ci-fail-closed-test-gate | minimal | 60 | CI | - | done | done |
| 00031 | ci-unjam-renovate-pipeline | - | - | CI | - | done | done |
| 00032 | koolna-bootstrap-silent-failure-resilience | standard | 120 | session-manager, git-clone | - | in `hold/` | in `hold/` (review cap) |
| 00033 | koolna-sidecar-self-healing | standard | 142 | git-clone, session-manager, operator | 00032 | in work, 3 risks | in `hold/` (plan gate), 3 findings open |
| 00034 | operator-converging-reconcile | standard | 135 | operator | 00029 | FIX (D2) | in work, not edited; D2 moves to 00049 |
| 00035 | webui-exec-surface-hardening | standard | 156 | webui (deploy, Go, frontend) | - | FIX | READY |
| 00036 | exchanger-backfill-timezone-and-backups | minimal | 65 | exchanger | - | FIX | READY |
| 00037 | koolna-marker-contract-single-source | minimal | 82 | git-clone, session-manager, operator, tests/shell | 00032 | FIX | READY |
| 00038 | operator-controller-split-and-crd-validation | minimal | 71 | operator | 00034, 00037 | FIX | READY |
| 00039 | webui-operator-type-drift-elimination | minimal | 66 | webui, operator types | - | RESHAPE (D4) | READY |
| 00040 | ci-reusable-build-workflow | minimal | 62 | CI | 00030 | FIX | READY |
| 00041 | release-automation-stranded-releases-and-guards | minimal | 73 | CI, 2 CHANGELOGs | - | RESHAPE (D3) | READY |
| 00042 | supply-chain-security-hardening | minimal | 86 | CI, rompr, tqm | 00041 (`.github/scripts/`, soft) | FIX | READY |
| 00043 | repo-hygiene-and-topology-docs | minimal | 77 | docs, koolna-cache, clara | - | FIX | READY |
| 00044 | packaging-hygiene-and-reproducibility | standard | 150 | mopidy, vifm, kube-exec, debian-slim, CI, Renovate | 00040 (with fallback) | FIX | READY |
| 00049 | operator-pod-hash-spec-only-and-adoption | minimal | 60 | operator | 00034 | - | READY (new) |

Mechanical checks before the apply pass, on `master`: inventory PASS (16 files, names valid, numbers unique). `check_links.py`: 10 findings, none under `prds/`. `ground_prd.py`: blocking 0, unverified 0, 56 declared-new rows. The checks after the apply pass are in "Decisions applied".

## Findings

These are the findings of the review, as found. "Decisions applied" says what was done with each.

### Blocking

The count of 25 is for 00034 to 00044. One finding (yamllint) is shared by six PRDs.

00033 (not counted; it was in work when the review ended and is in `hold/` now):

- [00033] C, plan gate: the Repository Structure tree lists no `tests/shell/` file and no `apps/koolna-operator/CHANGELOG.md`, but the tasks need bats files and three CHANGELOG bullets. `cli/policy.py` counts two uncovered modules; more than one fires `module_drift` -> fails as: stall (`plan_expansion`, PRD parked in `hold/`). Fix: add `tests/shell/` and the three `CHANGELOG.md` files to the tree. This happened before the pause at 01:34: the loop parked 00033 for two uncovered files (`apps/koolna-operator/CHANGELOG.md` and `tests/shell/README.md`).
- [00033] B/D, tasks at lines 113 and 115: the acceptance needs a bats test of code that is inline at the top of `apps/koolna-session-manager/entrypoint.sh` (hard-coded `/cache/.koolna/pid`, `/proc`, `/lib.sh` sourced later). No bats file can run that script -> fails as: wrong-TDD lock-in. Fix: the PRD moves the latch into `wait_for_target_pid` and the session creation into `create_web_remote_session` in `lib.sh`, with paths that a test can override; the bats tests source `lib.sh`. The loop's design document for 00033 already does this.
- [00033] H, Feature "Sidecar LivenessProbe" and task at line 121: the exact probe fails when `/tmp/koolna-target-pid` is absent. A sidecar image older than this change never writes that file. The operator default is pinned to such an image (`koolna-images-configmap.yaml:17`, v0.5.0), and `spec.images` lets a Koolna pin one. Each such sidecar restarts every 30 s without end -> fails as: goal reversal. Fix: the probe succeeds when the file is absent (`p=$(cat /tmp/koolna-target-pid 2>/dev/null) || exit 0; ...`); the PRD says why. The loop's design document keeps the strict probe and defers this choice to the user.

00035:

- [00035] C, plan gate: the tree does not list `apps/koolna-webui/CHANGELOG.md`, and the Phase 2 task writes a note "in the assessment" (a file in `docs/dev/project-management/audit-results/`). Two uncovered modules -> fails as: stall (`plan_expansion`).
- [00035] B, task at line 127: the tests assert that the git call got "no `GIT_CONFIG_COUNT` entry", but the handler starts from `os.Environ()`. The agent shells export `GIT_CONFIG_COUNT=3` (measured in this session) -> fails as: rework thrash.

All PRDs with a yamllint acceptance:

- [00035, 00036, 00040, 00041, 00042, 00044] D: bare `yamllint <path>` uses the host config, not the repo config. Run on the unchanged tree: `apps/koolna-webui/deploy/kustomization.yaml` and `apps/exchanger/k8s/deployment.yaml` fail. With `-c .github/yamllint.config.yaml` all three directories pass. 00035 also forbids an edit of `ingress.yaml` -> fails as: rework thrash.

00036:

- [00036] B: "a digest-pinned curl image" gives no image reference. The loop must invent a digest -> fails as: wrong-TDD lock-in.
- [00036] C: "failed symbols keep their checkpoint and are retried on the next run". The checkpoint holds `last_symbol_idx` and `length` only, not failed symbols -> fails as: wrong-TDD lock-in.

00037:

- [00037] D: bootstrap.sh sources `$(dirname "$0")/koolna-markers.env`. Three bats cases source bootstrap.sh from a generated `run.sh`, so no env file is beside `$0` -> fails as: rework thrash.
- [00037] B: the cross-image test drives bootstrap.sh "in test mode", but test mode returns before the `ready` marker is written; `entrypoint.sh` cannot run in bats at all -> fails as: wrong-TDD lock-in.
- [00037] B: "runs and passes on an ubuntu runner" cannot be checked in the loop -> fails as: rework thrash.

00038:

- [00038] C: "no assertion is edited" contradicts the new CRD patterns. Three envtests create a Koolna with an invalid repo, branch or dotfilesRepo, expect `Create` to succeed, then expect a reconcile error. With the patterns, `Create` fails -> fails as: rework thrash.
- [00038] C: the move list is wrong. The line range holds `validateSpec` and names the controller still needs; `podspec_test.go` defines fixtures that `koolna_controller_test.go` uses; `phase_test.go` tests `readyConditionFor`, which is not listed -> fails as: rework thrash.

00039:

- [00039] C: the TS phase union is "generated at build time (or a shared JSON)" and "(codegen step or a committed generated file with a check)". Two open alternatives, and build-time codegen cannot work: the frontend Docker stage copies `frontend/` only -> fails as: wrong-TDD lock-in.

00040:

- [00040] C: "reusable workflow or composite action" is open. The two differ in check names, env and secrets -> fails as: wrong-TDD lock-in.
- [00040] C: the interface "category, container, push" omits what the steps use today: the tokens, the registry logins and `GOSS_SLEEP` -> fails as: rework thrash.
- [00040] B/D: "`sha256sum -c` against a pinned hash" gives no hash, and the "cargo-binstall precedent" is false -> fails as: wrong-TDD lock-in (invented hash).

00041:

- [00041] D: the premise is false. `koolna-git-clone/v0.3.2` (2026-12-13) and `koolna-session-manager/v0.5.0` (2026-12-21) exist; no image is stranded. The Phase 2 task and success criterion 1 cannot pass -> fails as: rework thrash.
- [00041] C: one task merges the operator CHANGELOG blocks and adds the dated sections, under one Premise that is false. The task is skipped, the operator blocks stay duplicated, and the new lint stays red -> fails as: stall.
- [00041] H: the sweep sits in the release job, which only tags and publishes notes. A swept image gets a tag and a release on an unrelated HEAD with no image pushed -> fails as: goal reversal.

00042:

- [00042] B: "add a non-root `USER`" cannot work as one line. `entrypoint.sh` restarts php-fpm through its init script and removes `/run/nginx.pid`; `/app` belongs to www-data. The loop cannot build the image, and goss checks only tcp:8123 -> fails as: rework thrash.
- [00042] C: "a bats case feeds ... to the validation snippet". No snippet location exists and bats cannot run inline YAML -> fails as: wrong-TDD lock-in.
- [00042] C: "rg confirms no `${{ matrix.version }}` inside a `run:` shell line" cannot be checked with rg as written, and the workflow line also interpolates `matrix.category` and `matrix.app` -> fails as: rework thrash.

00043:

- [00043] D: the source for `ARCHITECTURE.md` is "the gitignored `dev/local/project-capsule.md`". That path does not exist; the capsule is tracked in `meta/`. The Phase 2 acceptance accepts "dry reasoning over the matrix" -> fails as: stall (dangling pointer) and rework thrash.

00044:

- [00044] E: the DIGEST task and its acceptance are written against the four inline build blocks that 00040 removes -> fails as: rework thrash.
- [00044] D: "make the patch assert both replacements occurred". Both targets are gone in Mopidy 4, and the Dockerfile comment says to remove the patch at Mopidy >= 4.0. A fail-on-no-op patch breaks the build -> fails as: goal reversal.
- [00044] B: open values: the apt `mopidy=` version and how Renovate tracks it, the yt-dlp version, "ruff or py_compile", which `USER` for kube-exec, and which goss check proves "an extension loads" -> fails as: wrong-TDD lock-in.
- [00044] D: `exec` alone does not make kube-exec stop on SIGTERM: python as PID 1 ignores it without a handler. mopidy and vifm already run below tini -> fails as: rework thrash.

### Non-blocking

- [00033] "tmpfs file" is the container file system, not tmpfs. When `koolna-attach` wins the race, the session has no `remain-on-exit` and no `pane-died` hook. Not applied: 00033 is in `hold/`.
- [00033, 00034, 00038] CHANGELOG tasks: the operator `[Unreleased]` already has duplicate `### Added` and `### Changed` blocks. Applied in 00038; 00041 merges the blocks.
- [00034] template heading level, a stale title and scenario, AlreadyExists on delete plus create in one reconcile, `spec.clusterIP` in the Service mutate, `LastError` on a transient error. Not applied (in work). The loop's design document for 00034 already covers the two-phase recreate, the Service and the transient errors.
- [00035] the server error frame is JSON, and a gone pod returns HTTP 404 before the upgrade; `fetchBranches` runs on repo blur only.
- [00036] stale Problem text, `restartPolicy`, the second wrong annotation, the pytest command, the open routes.
- [00037] the cited lines are an env value and a command, not mount paths; the Go constants need a package that `internal/podspec` can import; a bats case must bind `markers.go` to the env file; the rg missed `$KOOLNA_DIR/ready` literals.
- [00038] "~380 lines" is 461; the patterns reject an explicit empty `dotfilesMethod` or `dotfilesRepo`.
- [00039] `go test ./k8s/` can report a cached pass; use `-count=1`.
- [00040] the Test workflow builds only changed images; a pull request with this change alone runs no build.
- [00042] timeouts on both jobs; name the seven scrapers; "the only service image running as root" is false.
- [00043] no CI or dep-map reference to koolna-cache exists; the deletions rebuild three images at their current version; the delete tasks need Premise lines.
- [00044] only `chown` is swallowed in vifm (and the certificate refresh never runs); the consumers pin `debian-slim` by digest; the exact `managerFilePatterns` string.

### Questions

All four are decided; see the decision record.

- D1: where and when do the fixes land while the loop runs?
- D2 [00034]: the hash holds the resolved default images, so each Renovate digest bump restarts each running environment, and a pod without the annotation is also "drift". Intended?
- D3 [00041]: no release is stranded. Keep the sweep, keep only the guards, or hold the PRD?
- D4 [00039]: no webui code uses the hand-mirrored Go types. Delete the dead types, or keep the copy?

## Reshapes

- 00041: rewritten as "guards and lint only" (D3). No renumber.
- 00039: rewritten as "delete the dead mirror, bind the phase union" (D4). No renumber.
- 00034: split. 00034 keeps its number and is in work; the D2 part is the new tail PRD 00049.
- No merge and no renumber. Order is valid: each dependency points at a lower number.

## Collisions (lens E)

- 00040 x 00044: DIGEST build arg. Resolved: 00044 edits the composite action, with a stated fallback when 00040 did not run.
- 00037 x 00038: the Go marker constants. Resolved: 00037 makes `internal/markers`, which `internal/podspec` can import.
- 00033 x 00037: resolved for now: 00037 no longer assumes 00033. If 00033 runs later, it must use the names of 00037; the bats case "no script holds a marker path literal" catches a new shell literal.
- 00041 x 00042: both add a script; either one creates `.github/scripts/`.
- 00038, 00049 x 00041: each appends to the first `### Changed` block of the operator CHANGELOG before 00041 merges the duplicate blocks.
- 00034 x 00038 x 00049: 00038 moves `podImages` to `internal/podspec`; 00049 then removes that parameter from `podInputHash`.

## Gaps

- No CI job runs the webui Go tests, the webui vitest suite or the exchanger pytest suite. The tests that 00035, 00036 and 00039 add run in the loop only.
- `ListBranches` runs `git ls-remote`, but the webui runtime image is `distroless/static` with no `git`. The branch list cannot work in the shipped image, before and after 00035. No PRD fixes it; 00035 records it as a risk.
- exchanger backups have no retention. 00036 adds one backup file each day to the 1Gi PVC.
- `apps/koolna-session-manager/.ci-trigger` and the `apps/sw-factory/` line in the root `.gitignore` are the same cruft that 00043 removes elsewhere; 00043 leaves them.
- `meta/project-capsule.md` cites PRDs 00020 to 00028, which have no file (dangling citations, outside `prds/`).
- A failed release run still leaves the other images of that push without a tag and a release until their next change (accepted in D3, recorded in 00041).
- The dep-map edge that 00044 adds builds the four debian-slim consumers against their pinned base, not against the changed one. It is the same for the existing koolna-base edge. The edge proves nothing about the new base.
- The assessment that produced this backlog is from 2026-07-09. Recommend `/assess-evolution` after the batch lands.

## End state after this batch

With 00034 to 00044 and 00049 done, the operator converges pods and Services, restarts an environment only on its own spec edits, keeps PVCs under Retain, validates at admission and has a controller below 800 lines. The marker protocol has one source for each language. CI builds through one composite action with verified goss downloads; the release job refuses empty notes and CI rejects duplicate CHANGELOG blocks. rompr and kube-exec run non-root. Still open after the batch: the sidecar self-healing of 00033, the open review findings of 00032, no CI for the webui and exchanger tests, the webui branch list in the distroless image, exchanger backup retention, and in-app auth for the webui (accepted, recorded in 00035).

## Frontmatter tuning

| PRD | applied | why |
|-----|---------|-----|
| 00040, 00041, 00042, 00044 | `catchup: force` | earlier PRDs of the batch change the workflows and files they edit |
| 00043 | `catchup: force`, `design: skip` | docs and deletions; the README and ARCHITECTURE text must come from the code at build time |
| 00049 | `catchup: force` | it amends code that 00034 and 00038 write in this batch |
| 00035 to 00044 | `default_model`: not applied | see `backlog-review-2026-12-10.md`, same table; not applied then either |

## Decision record

D1. Where the fixes land. Decided by the user: pause the loop, fix in the batch worktree. Options that were open: (1) pause and fix in the worktree, (2) fix on `master` through a pull request, (3) let the loop run. Result: the pause marker was written; the loop stopped at 01:34 at a session boundary, in the build phase of 00034.

D2. 00034 restarts. Decided by the user: an environment restarts only on its own spec edits. The hash covers the Koolna spec only, `spec.images` included, not the operator defaults; a pod with no hash is adopted without a restart.

D3. 00041 scope. Decided by the user: guards and lint only. The sweep and the stranded-release tasks are dropped.

D4. 00039 scope. Decided by the user: delete the dead types. No copy and no drift test for them; the TypeScript half stays.

Decisions made by the review session (reversible; change any of them with an edit or a `mv`):

- D2 lands as the new PRD 00049, not as an edit of 00034. Reason: 00034 was in work when D2 was decided, and this gate does not touch `wip/`. 00049 runs last and amends `podInputHash` and `reconcilePod`. It adds one PRD to the 15 of the batch plan. To drop it: `mv` it to `prds/hold/`; the batch then ships the restart behavior of 00034.
- 00033 stays in `hold/`. Reason: it carries an open decision (strict probe with a two-step rollout, or a probe that passes when the file is absent), and the loop deferred that decision to the user.
- 00040: composite action, not a reusable workflow. Reason: job ids, check names, matrix and the Test gate stay unchanged.
- 00037: the three bats cases copy the env file beside `run.sh`; no production seam. The credential-stub task and the `KOOLNA_SA_DIR` seam are dropped: after 00032 no bats case is skipped. No `PidFile` constant: 00033 is not built.
- 00039: the union keeps its open `string` member, because the operator reports bootstrap-step strings as the phase. The new `KnownKoolnaPhase` type gives the compile-time check.
- 00042: rompr runs as `kah` with a php-fpm socket path that has no PHP version in it; the contract is in the PRD.
- 00044: the dead mopidy patch is deleted, not hardened; kube-exec runs as uid 65534 with a SIGTERM handler; the compile gate is a `py_compile` step in the `shell-tests` job.

## Decisions applied

Apply pass 2026-12-25, in the worktree `backlog-batch`. All edits are in `prds/backlog/`; `wip/`, `done/` and `hold/` are untouched.

- [00035] FIX applied: error frame text corrected; `GIT_CONFIG_*` removed from the inherited env, with tests that set `GIT_CONFIG_COUNT=3` first; `gitLsRemote` signature fixed; `fetchBranches()` also on token blur; vitest pinned to 5.1.2, no config file; CHANGELOG in the tree and exact block rules; `yamllint -c`; the assessment task removed; new risk "branch list in the shipped image".
- [00036] FIX applied: Problem text; gated and open routes named; checkpoint contract (no clear, no `mark_done` on failures); CronJob with `restartPolicy: OnFailure` and `curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c`; both annotations; `uv run --extra dev pytest -q`; `yamllint -c`.
- [00037] FIX applied (full rewrite): six-name env file, `internal/markers`, `markers_contract.bats` with five cases, helpers moved to `tests/shell/lib/common.bash`, README tasks.
- [00038] FIX applied (full rewrite): move list by symbol, export rule, allowed test changes, the three envtests as the named exception, one more envtest for `dotfilesMethod`, empty values rejected, CHANGELOG bullet in the first `### Changed` block.
- [00039] RESHAPE applied (D4): delete `apps/koolna-webui/k8s/types.go`; committed `phases.gen.ts` with a Go sync test that has an `-update` flag; `Record<KnownKoolnaPhase, string>` badge map. File name unchanged.
- [00040] FIX applied (full rewrite): composite action `.github/actions/build-image/action.yaml` with a fixed input list; the two goss sha256 values; the precedent claim deleted; `ci_gate.bats` as the contract for unchanged jobs.
- [00041] RESHAPE applied (D3): `release-notes.sh` and `lint-changelog.sh` with bats cases; the release step skips and reports a container with empty notes; operator blocks merged without a Premise; a dated section for koolna-git-clone (its v0.3.2 release has an empty body today); the accepted risk recorded.
- [00042] FIX applied: `validate-version.sh` with bats cases; the exact step text with `env:`; timeouts; `--max-time 30` in seven named scrapers; a warning for a scraper with no result; the rompr non-root contract with a goss check of a PHP page; tqm `sha256sum -c` in `/tmp`; CHANGELOG entries moved to Must have.
- [00043] FIX applied: capsule path; delete tasks with Premise lines and file names; root `.gitignore`; README and ARCHITECTURE contracts; Phase 2 acceptance as commands; scope line for the two cruft items that stay.
- [00044] FIX applied (full rewrite on the standard template): `MOPIDY_VERSION=4.0.5-1` with a Renovate `deb` comment; `yt-dlp==2026.12.12` replaces `youtube-dl`; the patch deleted; goss check of `/iris/`; kube-exec uid 65534, SIGTERM handler, `py_compile` step; DIGEST through the composite action with a fallback; exact Renovate manager strings; `catchup: force`.
- [00049] new (D2): `podInputHash(koolna)` reads the spec only; adoption of a pod without the annotation; two new envtests and one changed; CHANGELOG and README corrections.
- [00034] not edited (in work). Its Non-blocking text fixes are moot: the design document of the loop covers them.
- [00033] not edited (in `hold/`). Its three findings stay open.

Checks after the apply pass (run in the worktree, 2026-12-25 02:15 CET):

- `ground_prd.py` on `prds/backlog/`: blocking 0, unverified 0, 86 declared-new rows. A first run found 8 missing and 19 unresolved rows (bare file names, line citations that no longer held a cited name, undeclared names); all 27 are fixed.
- `check_links.py`: two findings under `prds/backlog/` (00043 and 00049 cite this report); both resolve when this report is in the worktree. The other findings are outside `prds/backlog/` and `prds/wip/`.
- Lens A on the 11 files: template headings in order; each task line has an `Acceptance:` clause (60 of 60); frontmatter holds `catchup: force` and `design: skip` only; no stub marker; no file over 200 lines; numbers unique across `backlog/`, `wip/`, `done/` and `hold/` (no `discovery/` directory exists).

## Open after the apply pass

- 00034 is in work with a design that restarts each environment at the operator upgrade and at each default image change. 00049 corrects it. Merge 00034 and 00049 in the same pull request, so no operator image ships the 00034 behavior alone.
- The apply commit lands in the review diff of 00034 (the diff starts at the work start of 00034). A reviewer can flag the PRD files as unrelated changes.
- 00033 is in `hold/`. To run it: decide the probe (finding H above), add `tests/shell/`, `tests/shell/README.md` and the three CHANGELOG files to its tree (or set `plan_expansion: allow` and `rework_cap: 3`), then `mv` it to `prds/backlog/`. Its design document is ready.
- 00032 is in `hold/` at the review cap; the stubs 00046 to 00048 wait for a person.
- rompr: a volume at `/app` that an older image wrote is owned by uid 33; the owner must change to 568 before the upgrade (00042 writes this in the CHANGELOG).

## Skipped or unverified

- Lens D ran in 15 subagents (model sonnet), one for each PRD 00029 to 00044, against the code on `master`. No subagent failed. 00045 was grounded inline. In the apply pass, each rewritten PRD was grounded again by hand against the batch branch.
- Verified with a command or a fetch in this session: release tags and the empty v0.3.2 release body (00041); both yamllint results; `GIT_CONFIG_COUNT`; the three envtests (00038); no use of the mirrored types (00039); the checkpoint code (00036); the scheduled workflow and the seven scrapers (00042); the rompr entrypoint and nginx config (00042); Mopidy 4.0.5 `scan.py` holds the fix and neither patch target (00044); the Mopidy-YouTube 4.0.4 wheel requires `yt-dlp` and defaults to `youtube_dl_package = yt_dlp` (00044); the mopidy apt repository holds `mopidy 4.0.5-1` under `dists/trixie/main` (00044); `renovate.json` extends `customManagers:dockerfileVersions` (00044); the goss and dgoss hashes, the curl image digest, `yt-dlp 2026.12.12` and vitest 5.1.2 with its vite peer range (fetched 2026-12-25); warden's default rule allows `git rm` (warden 0.14.2 `src/defaults.ts`; a user override was not checked).
- Not verified, no Docker in the session: each image build and goss run. This matters most for rompr (the non-root contract of 00042 comes from the php-fpm and nginx documentation and is marked in the PRD) and for the mopidy goss check of `/iris/`. CI on the pull request is the first test.
- Not verified: that the rompr PHP socket path is stale today (it follows from the Debian release of the base image, not from a run); that Renovate reads the mopidy apt repository and the new `DIGEST` regex manager (marked in 00044); that `npm install` of vitest works in an unattended session; whether `make lint` passes today in the operator (00038 asks for no new finding only); the Go test cache rule for files outside the module (00039 uses `-count=1` regardless); the line and commit counts in the Problem text of 00040 (from a subagent report).
- 00037 and 00038 build on code of 00032, which is in `hold/` with open review findings. The code of 00032 is committed on the batch branch, so they can run. A later rework of 00032 must keep the single source that 00037 makes.
- The batch keeps both PVCs under Retain (00029); check that against the cache-PVC guardrail in `CLAUDE.md` at the pull request review.
- No discovery document exists, so the traceability check of lens H did not apply.

## Update 2026-12-26: held PRDs after the first loop run

The loop ended at 04:35 CET. This section replaces the statements about 00032, 00033 and 00034 in "Open after the apply pass".

- 00033: the user chose the tolerant probe on 2026-12-25. The probe passes when `/tmp/koolna-target-pid` is absent. The PRD is rewritten against the code after 00037 and 00038: full file tree, two testable functions in `lib.sh`, probe in `internal/podspec`, no `make manifests` in an acceptance. It is in `prds/backlog/`.
- 00034: moved to `prds/done/`; its code is on the branch. The finding of all three reviewers (the dry run lets a refused replacement delete the working pod; stubs 00050 and 00051) is confirmed in `converge.go` and is now PRD 00057. Dropped: a same-named pod that the Koolna does not control blocks the create without a status, and the race test ignores the error. Nobody saw the first; the second is a weaker test, not a defect.
- 00032: moved to `prds/done/`; its code is on the branch. Stubs 00046 to 00048 are closed:
  - Empty hash after a failed `sha256sum` (00046, 00048): dropped. `sha256sum` reads a pipe and has no known way to fail here.
  - HTTP 403 or 500 during restore returns success (00047): rejected. `entrypoint.sh` calls `restore_credentials` bare under `set -e`, so the proposed `return 1` stops the sidecar at each start until the API answers 200. The error is logged today and the environment starts.
- Stub 00052 (an anonymous branch listing keeps the system git config): dropped. The webui image is `distroless/static` and has no git and no git config.
- Stub 00055 (a contract test holds the name `bootstrap.sh`): dropped. It fails loud at a rename, and nobody plans one.
- Still in `prds/hold/`: 00038 and 00042 (plan step 4a), and the stubs 00053, 00054 and 00056. These three are real defects that are older than this batch and outside the scope of its plan.
