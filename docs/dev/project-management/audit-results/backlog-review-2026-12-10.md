# Backlog review - container-images - 2026-12-10

Verdict: GO (2026-12-11: 0 Blocking open. `ground_prd.py` on `prds/backlog` exits 0 with 0 blocking rows; `check_links.py` has no finding under `prds/`. Was 11 Blocking with 33 rows after the decision walk, 22 before it, see "Decisions applied")

Mode: report-only. Steps 8-9 did not run. No PRD was edited, moved or committed.
Measured 2026-12-10 on branch `fix/unjam-renovate-pipeline` at `f184e1a`, no `git fetch` (remote refs are the local copies; `origin/master` = `da1531f`).

Minimal action list to reach GO:

1. Move `prds/wip/00031-ci-unjam-renovate-pipeline-v2.md` to `prds/done/` (it shipped; autopilot picks `wip/` first).
2. Answer the 10 author-intent findings (00033 x2, 00034, 00035 x2, 00036, 00037, 00039, 00042, 00044 debian-slim).
3. Apply the in-place text fixes (all other Blocking rows, including the repo-relative citation rewrite in every PRD).
4. Re-run `ground_prd.py` until it exits 0, then re-run this gate.

Status 2026-12-11: steps 1-4 are done (see "Decision walk 2026-12-10" and the follow-up pass below it).

## Map

| # | PRD | template | lines | subsystems | depends on | verdict |
|---|-----|----------|-------|------------|------------|---------|
| 00029 | operator-retain-pvc-data-loss | minimal | 48 | operator | - | READY |
| 00030 | ci-fail-closed-test-gate | minimal | 60 | CI (test.yaml) | - | READY |
| 00032 | koolna-bootstrap-silent-failure-resilience | standard | 120 | session-manager, git-clone, tests/shell | - | READY |
| 00033 | koolna-sidecar-self-healing | standard | 142 | git-clone, session-manager, operator | 00032 (same files) | READY |
| 00034 | operator-converging-reconcile | standard | 135 | operator | 00029 (soft) | READY |
| 00035 | webui-exec-surface-hardening | standard | 154 | webui (deploy NetworkPolicy, Go, TS, vitest); ingress LAN-only, not edited | - | READY |
| 00036 | exchanger-backfill-timezone-and-backups | minimal | 65 | exchanger (k8s, app) | - | READY |
| 00037 | koolna-marker-contract-single-source | minimal | 79 | git-clone, session-manager, operator, tests/shell | 00032, 00033 | READY |
| 00038 | operator-controller-split-and-crd-validation | minimal | 68 | operator | 00034 | READY |
| 00039 | webui-operator-type-drift-elimination | minimal | 66 | webui, operator | - | READY |
| 00040 | ci-reusable-build-workflow | minimal | 58 | CI (test.yaml, release.yaml) | 00030, (00031 done) | READY |
| 00041 | release-automation-stranded-releases-and-guards | minimal | 71 | CI, 4 CHANGELOGs | 00040 (same file) | READY |
| 00042 | supply-chain-security-hardening | minimal | 65 | CI, rompr, tqm | - | READY |
| 00043 | repo-hygiene-and-topology-docs | minimal | 67 | docs, koolna-cache, cruft, clara | - | READY |
| 00044 | packaging-hygiene-and-reproducibility | standard | 138 | mopidy, vifm, kube-exec, debian-slim, CI, renovate.json | 00030, 00040, 00041 (test.yaml, release.yaml) | READY |
| (done) 00031 | ci-unjam-renovate-pipeline-v2 | none (no Implementation/Tasks) | 123 | base, mopidy, exchanger | - | moved to done |

Inventory: 15 PRD files in `backlog/`, all named `NNNNN-{slug}-v{n}.md`, no stray file. `hold/` and `done/` are empty. No `discovery/` or `intake/` directory exists. Sequence numbers 00029-00044 are unique across all directories. All cross-PRD dependencies point at lower numbers (no order break).

Budget (plan-tasks 4.5, autopilot 0.10.0): largest touched files are `koolna_controller_test.go` (1811 lines) and `koolna_controller.go` (1099 lines); the largest PRD is 135 lines. No task comes near the 150K threshold. No stall risk from size.

## Findings

### Blocking

Judged findings (lenses A-H):

- [wip/00031] D/inventory: the PRD sits in `wip/` but its work shipped. `apps/mopidy/requirements.txt` exists on `origin/master`, the mopidy Dockerfile installs from it (`apps/mopidy/Dockerfile:78-81`), commit `31a1e27 fix: unjam the Renovate dependency pipeline` is in history. Autopilot selects "wip first, then backlog" (run-autopilot SKILL.md:57) and plan-tasks auto-selects a single wip PRD. The file has no `## Implementation` or `## Tasks` section. -> fails as: selection break (Phase 0 picks a shipped PRD in place of 00029). Fix: `mv prds/wip/00031-ci-unjam-renovate-pipeline-v2.md prds/done/`.
- [00029] C: Must-have line 14 "Neither the workspace PVC nor the cache PVC carries a controller/owner reference" has no task for PVCs that already exist. `reconcilePVC` returns an existing PVC untouched (`koolna_controller.go:333-336`), so every workspace created before the fix keeps its ownerRef and is still deleted under `Retain`. -> fails as: rework thrash (all tasks done, then feature review fails the must-have; the data loss stays for existing users). Fix: add a Phase 0 task: "In `reconcilePVC` and `reconcileCachePVC`, when the existing PVC has an ownerReference to the Koolna, remove it and `Update` - Acceptance: an envtest that pre-creates a PVC with the ownerRef, reconciles, and asserts `len(pvc.OwnerReferences) == 0`."
- [00033] D/B: task line 105 "Move `rm -f ready failed phase pid` from `bootstrap.sh:31` into `clone.sh` (init container), and have bootstrap.sh write only its fresh pid". An init container does not run again when only the main container restarts (the OOM case of Problem item 2). Then the stale `ready` or `failed` marker survives, and the restarted sidecar's `wait_for_bootstrap` reads it as current. The task is exact and wrong. -> fails as: wrong-TDD lock-in (tests encode "bootstrap.sh clears nothing"). Fix: change the task to "Add `rm -f` of the four markers to `apps/koolna-git-clone/clone.sh`; keep the clear at `apps/koolna-git-clone/bootstrap.sh:31`", and change Feature "Race-free stale-signal clearing" Behavior to match. Needs author.
- [00033] B: the LivenessProbe contract is not final. Feature line 47 says the probe "checks the latched PID ... is still alive and still matches `/cache/.koolna/pid`"; task line 114 Acceptance says "a LivenessProbe with the expected exec command"; Risks says "generous `initialDelaySeconds`/`failureThreshold`". No command, period or threshold is given. Line 41 "`/proc/$pid` is the expected process" names no test. -> fails as: wrong-TDD lock-in (the test author writes the probe command from the task text alone). Fix: write the exact probe, for example `sh -c 'p=$(cat /tmp/koolna-target-pid) && [ -d "/proc/$p" ] && [ "$p" = "$(cat /cache/.koolna/pid)" ]'` with `periodSeconds: 10`, `failureThreshold: 3`, and define "expected process" (or delete that clause). Needs author.
- [00034] D/B: `ports` is not a spec field. Problem line 12 and Success Metrics line 19 say "Editing the Service (ports) converges", and task line 87 Acceptance says "an envtest editing Service-affecting spec observes the Service updated". The Service ports are constants 3000 and 2222 (`koolna_controller.go:449-462`); no spec field reaches the Service. -> fails as: wrong-TDD lock-in (the test author invents a `ports` field). Fix: Acceptance -> "an envtest removes the `ssh` port from the live Service, reconciles, and observes both ports restored"; delete "ports" from the hash input list on lines 31 and 80.
- [00034] B: two predicates are left to the implementer. (a) Line 43: "reserve `Failed` for validation errors and genuinely unrecoverable states" and "not-found-then-requeue" name no error set. (b) The hash input list (line 31: "image set, resources, ports, storage refs, sshPublicKey, dotfiles config") omits `branch`, `repo`, `env`, `initCommand`, `runAsUser`, while Problem line 12 uses a stale `Status.CurrentBranch` as the motivating defect. -> fails as: wrong-TDD lock-in. Fix: list the exact transient set (for example `apierrors.IsConflict`, `IsAlreadyExists`, `IsServerTimeout`, `IsTooManyRequests`; all other errors terminal) and the exact spec fields in the hash. Needs author.
- [00035] D: Feature "Scoped ListBranches secret" derives the Secret from "the calling instance's `${name}-git`". The only caller is the create form (`frontend/src/components/KoolnaCreate.tsx:144-147` -> `GET /api/branches?repo=&secret=`), where no instance exists yet. Acceptance "the instance's own repo still lists branches" cannot hold in the only flow that uses the endpoint. `KoolnaCreate.tsx` and `frontend/src/api/koolna.ts` are not in the Repository Structure. -> fails as: wrong-TDD lock-in (a contract that breaks its only consumer). Fix: decide the scoping rule for the create flow (for example allow only Secrets labelled as git credentials and require the repo host to equal the host stored in the Secret) and add the two frontend files to the tree. Needs author.
- [00035] B: three points need a human or a cluster. Risks line 132: "derive the selector from the real ingress-controller namespace/labels; test in a scratch namespace before merging". Task line 105: "Add `spec.tls` ..., or document upstream termination" (the decision is left to run time; Problem line 9 says "unverified"). Task line 112 Acceptance: "a frontend test (or manual harness)". Line 104 `kubectl apply --dry-run=client` contacts an API server. -> fails as: unattended hang. Fix: write the ingress-controller namespace and pod labels into the PRD; choose TLS-in-manifest or documented-upstream now; make the WS acceptance "a vitest case in `frontend/src/lib/` asserts a string frame reaches the terminal writer"; replace the kubectl check with `yamllint` plus `rg` on `podSelector` and `kustomization.yaml`. Needs author.
- [00036] B: the backup target and two names are not decided. Line 21 "copy/upload to a distinct volume or bucket", line 49 "a distinct PVC/bucket", line 20 "`TZ: Europe/Prague` (or the intended zone)", line 22 "`EXCHANGER_API_TOKEN` (or equivalent)". A bucket needs credentials the session does not have; a second PVC needs a storage class decision. -> fails as: unattended hang (storage decision and credentials at run time), and wrong-TDD lock-in on the env name. Fix: state "second PVC `exchanger-backups`, mounted at `/backups` in the CronJob" (or the bucket and its Secret name), fix the zone to `Europe/Prague`, fix the env name to `EXCHANGER_API_TOKEN`, and name the header (`Authorization: Bearer <token>`). Needs author.
- [00037] D: "one shell env block (sourced by bootstrap.sh, clone.sh, entrypoint.sh, lib.sh)" cannot be baked into two images from one file. CI builds each image with `context: ./<category>/<container>` (`.github/workflows/test.yaml:141`), so a file under `apps/koolna-git-clone/` is outside the session-manager build context. The Location is "e.g. `apps/koolna-git-clone/koolna-markers.env` ..., or a shared assets path". The names `READY`, `PHASE`, `FAILED` also differ from what `lib.sh` reads today (`READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`, `entrypoint.sh:194-196`). -> fails as: wrong-TDD lock-in (the planner picks a location that cannot build). Fix: choose one mechanism in the PRD: one committed copy per image plus a bats test that fails when the two copies differ, or a CI build-context change (then add `test.yaml` and `release.yaml` to the modules). Fix the variable names to the ones `lib.sh` reads. Needs author.
- [00038] B: no validation pattern is given. Line 22 and task line 57: "markers on `repo`, `branch`, `dotfilesMethod` (and any other constrained scalar)". The controller accepts the legacy `owner/repo` form today (`koolna_controller.go:601-603`, `:614`); an invented `^https://` pattern rejects live CRs at admission. -> fails as: wrong-TDD lock-in. Fix: write the markers: `repo` and `dotfilesRepo` Pattern `^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`, `branch` Pattern `^[\w./-]+$`, `dotfilesMethod` Enum `none;bare-git;clone;command` (empty allowed through `omitempty`); delete "(and any other constrained scalar)".
- [00038] C: line 21 "the existing `podspec_test.go` / `phase_test.go` ... pass unchanged" contradicts line 33 "Exports: `BuildPodSpec(...)`". Both test files are `package controller` and call unexported functions (`buildPodSpec`, `phaseFromPodStatus`, `containerIsPulling`, `readyConditionFor`). A move to another package must edit them. -> fails as: rework thrash (the blind reviewer reads "unchanged" literally; the implementer cannot comply). Fix: "pass with only the package clause, imports and exported-name renames changed; no assertion is edited (`git diff --stat` shows renames only)".
- [00039] D: task line 50 `replace github.com/buvis/koolna-operator => ../koolna-operator` breaks the image build. The webui Dockerfile copies only `go.mod go.sum *.go handlers/ k8s/` (`apps/koolna-webui/Dockerfile:15-20`) from a context of `apps/koolna-webui` (`test.yaml:141`). The sibling directory is not in the context. webui is `go 1.25.5`, the operator module is `go 1.26.0`. No task or module names the Dockerfile or the workflows. -> fails as: rework thrash (`go build` passes locally, the image build cannot). Fix: choose in the PRD: vendor the operator types (`go mod vendor`, committed), or generate `k8s/types.go` from the operator source with a staleness check, or change the CI build context and add `Dockerfile`, `test.yaml`, `release.yaml` to the modules. Needs author.
- [00039] B: task line 58 "temporarily reference a removed field and see the webui build fail (then revert) - Acceptance: documented in the PR; CI green after revert". The loop opens no PR and has no CI run. -> fails as: rework thrash (a criterion no reviewer can check). Fix: delete the task; add to task line 51 Acceptance "`rg -n 'Message' apps/koolna-webui/k8s/types.go` returns nothing".
- [00041] D/C: `koolna-base` is no longer stranded. Tag `koolna-base/v0.3.2` exists locally and VERSION is `0.3.2`. Task line 66 Acceptance demands "for each of koolna-git-clone, koolna-base, koolna-session-manager, `git tag -l '<img>/*'` shows the latest tag < VERSION". "dated `0.3.2`/`0.5.0`/`0.3.2` sections" also reads two ways: the repo's headings are `## YYYY-MM-DD` (`base/koolna-base/CHANGELOG.md:3`), which is what `awk '/^## [0-9]/'` cuts. -> fails as: rework thrash (unmeetable criterion). Fix: remove koolna-base from lines 13, 19, 27, 46, 63, 66; write "a `## YYYY-MM-DD` section (the date of the commit)"; add `Premise: tag < VERSION, re-check with git tag -l before editing; skip and report when false`. Remote tags were not fetched.
- [00041] B: task line 59 Acceptance "reasoning/dry-run shows the three stranded images would be picked up on the next run". -> fails as: rework thrash (not a command, test or file assertion). Fix: "`rg` confirms the release step loops over every directory under `apps/` and `base/` (not `ALL_CONTAINERS`) and skips a container when `git rev-parse "<img>/v<VERSION>"` succeeds; `yamllint` passes; publication is deferred to the next release run."
- [00042] H/E: a static checksum beside an auto-bumped version. Tasks lines 55-56: rompr "`sha256sum -c` against the published release checksum", tqm "against a pinned hash". Both VERSION files are rewritten by `get-latest-versions.yaml` (`apps/rompr/latest-version.sh`, `apps/tqm/latest-version.sh`) and auto-merged. `CLAUDE.md` forbids this pairing ("Never pair a Renovate-tracked `ARG *_VERSION` with a static `ARG *_SHA256`") and PRD 00031 removed the same trap for cargo-binstall. The Solution says "upstream's published checksum", the task says "pinned hash". -> fails as: goal reversal (every version bump PR fails the build until a hand edit). Fix: tqm - download `checksums.txt` from the same release and run `sha256sum -c` against it; rompr - state what happens when upstream publishes no checksum (TLS only, or make the scraper write the hash beside VERSION). Needs author.
- [00042] D/B: the validation pattern `^[0-9][0-9a-zA-Z._-]*$` (lines 13, 52) rejects a live version. `base/debian-slim/VERSION` is `stable-20260623-slim` and comes from the same workflow. The Acceptance "rejected by the validation (unit-reasoned in the PR)" is not headless. -> fails as: wrong-TDD lock-in (the pattern stops debian-slim updates). Fix: pattern `^[0-9a-zA-Z][0-9a-zA-Z._-]*$`; Acceptance "a bats case feeds `stable-20260623-slim`, `2.29`, and `1.0;rm -rf /` to the validation snippet and asserts accept, accept, reject".
- [00043] C/D: task line 57 Acceptance "`grep -rn koolna-cache .github/ apps/ base/ README.md` returns nothing" cannot pass. `apps/koolna-operator/CHANGELOG.md:119` holds a historical entry "**koolna-cache**: review fixes". Task line 52 also says the README "lists every dir under `apps/` and `base/`" and Must-have line 19 says "all 20 images", while Phase 1 deletes one of the 20. -> fails as: rework thrash. Fix: Acceptance -> "`rg -n koolna-cache .github apps base README.md -g '!**/CHANGELOG.md'` returns nothing"; change "all 20 images" to "every remaining image (19 after koolna-cache is deleted)".
- [00044] B: several acceptance lines need an image build or goss. Line 110 "a stubbed no-op patch fails the build", line 111 "hadolint/build green", line 118 "goss covers extension load and passes", line 103 "the effective FROM resolves to a `@sha256:` digest". `goss` is not installed here; PRD 00031 records "Docker is not available on the dev host". -> fails as: rework thrash. Fix: line 110 -> "`python3 apps/mopidy/patches/fix-gstreamer-structurewrapper.py <fixture>` exits non-zero on a fixture without the two target strings and zero on one with them (the script takes the path as an argument)"; lines 111 and 118 -> "`hadolint` passes; `goss.yaml` contains the new check (rg); build and goss confirmation deferred to CI".
- [00044] E/D: task line 103 "Digest-pin debian-slim where CI uses it (VERSION or hardcoded FROM digest)". `VERSION` is written by `get-latest-versions.yaml` and becomes the image tag `v${VERSION}` (`release.yaml:296`) and the git tag; a digest there is an invalid tag and fails the 00042 pattern. A hardcoded `FROM` digest stops the scraper from updating the base. -> fails as: wrong-TDD lock-in (both offered readings break another contract). Fix: decide the mechanism, for example a second file `base/debian-slim/DIGEST` that Renovate tracks and CI passes as a build arg, and name the files. Needs author.
- [00044] D: Feature "Pinned mopidy dependencies and honest patch" is partly done. `apps/mopidy/requirements.txt` exists and is pinned; `apps/mopidy/Dockerfile:74-86` (cited as the unpinned install) is now a comment plus `pip install -r`. The tree marks `requirements.txt NEW`. What remains: drop `youtube-dl==2021.12.17` (line 20), the apt `mopidy=` pin, the patch guard, the goss check. -> fails as: rework thrash (the planner creates a task for shipped work; the reviewer finds no diff for it). Fix: rewrite Problem item 1, the Feature Behavior and task line 110 to the remaining four items; remove `NEW`.

Mechanical grounding (`ground_prd.py`, exit 1: 52 `missing`, 33 `unresolved`, 0 `unverified`). Each PRD below -> fails as: stall (an implementor premise check trips on a citation that does not resolve). Fix for all: write every citation repo-relative with the full path, correct the drifted ranges, list new names on a `New symbols:` line in the Module block, and append `(unverified library claim)` to lines that name an external tool or API. I read the cited code; where the claim itself is true, that is stated.

- [00029] 3 missing: `internal/controller/koolna_controller_test.go:508-515` (line 5), bare `koolna_controller.go:362,412` (lines 26, 35). Claims true; the test is at `apps/koolna-operator/internal/controller/koolna_controller_test.go:515`.
- [00030] 1 missing: `. github/workflows/test.yaml:279,285` (line 5, stray space); 1 unresolved: `yamllint`. Claim true; the gate is at `.github/workflows/test.yaml:279-289`.
- [00032] 9 missing: `entrypoint.sh:222-227` (loop is at 223-229), bare `bootstrap.sh:87`, `:70-77`, `:77`, `:87-88`, `entrypoint.sh:224-225`, `lib.sh:62`, `lib.sh:66`. Claims true.
- [00033] 10 missing (bare `entrypoint.sh`, `bootstrap.sh`, `koolna_controller.go`; `entrypoint.sh:237` is now 238); 3 unresolved: `LivenessProbe` x2, `failureThreshold`. Claims true.
- [00034] 1 missing: `koolna_controller.go:538-540`; 2 unresolved: `AlreadyExists`. Tree line 51 says `reconcilePod :513`, `reconcileService :420`, error path `:195`; actual 518, 423, 197.
- [00035] 5 missing: bare `handlers/terminal.go:113`, `handlers/api.go:565-587`, `terminal.go:145,202`, `frontend/src/lib/webtty.ts:71-75`, `api.go:565-587`. Claims true.
- [00036] 8 missing: bare `app/config.py:40`, `routes.py`, `main.py:96`, `services/backfill.py:253`, `backfill.py:92`; 1 unresolved: `EXCHANGER_API_TOKEN` (new). `mark_done` is now at `apps/exchanger/app/main.py:103`.
- [00037] 2 missing: `tests/shell/credentials.bats:124-126` (symbol on another line; the skip is there), bare `koolna_controller.go:798,876`; 1 unresolved: `BOOTSTRAP_SH` (new).
- [00038] 2 missing: bare `koolna_controller.go:566-1026`; 11 unresolved: `podspec_test.go`, `phase_test.go`, `koolna_controller.go` as bare names (tool artifact; the files exist under `apps/koolna-operator/internal/controller/`).
- [00039] 3 missing: `apps/koolna-webui/k8s/types.go:17` (symbols on other lines; claim true), bare `frontend/src/api/koolna.ts:1`, `KoolnaList.tsx:27`.
- [00040] 4 unresolved: `workflow_call` x3, `yamllint`.
- [00041] 2 missing: bare `release.yaml:331` (the awk is now at `.github/workflows/release.yaml:333`).
- [00042] 1 missing: bare `get-latest-versions.yaml:56`; 6 unresolved: `matrix.version` x4, `BOT_TOKEN`, `yamllint`. Claim true.
- [00043] 1 missing: `README.md:9-10` (line 8) means `apps/koolna-cache/README.md:9-10`; the root README has 8 lines.
- [00044] 3 missing: bare `patches/fix-gstreamer-structurewrapper.py:26-40`, `apps/mopidy/entrypoint.sh:2`, `apps/vifm/entrypoint.sh:2` (symbol `exec` is absent by design; claim true); 4 unresolved: `py_compile` x3, `yamllint`.

Citation resolution (`check_links.py`): 8 findings, all in `meta/project-capsule.md` (PRDs 00020-00028 cited, `done/` is empty). None is under `prds/backlog/` or `prds/wip/`, so none counts here.

### Non-blocking

- [all] A (Path rule): task lines name files by bare name (`bootstrap.sh:77`, `api.go:565-587`, `koolna_controller.go:362`). In the full lane the classifier falls back to `full`; no PRD sets `lane:`. Covered by the mechanical fix above.
- [all] A (frontmatter): no PRD carries `default_model` or `model_tier_rationale`. create-prd step 5.6 decides it for every PRD. See the tuning table.
- [00029] B: task line 36 is verify-only: "Acceptance: reading the reconcile entry + `handleDeletion` shows ...". The code already does this (`koolna_controller.go:99-119`, `:311-327`). Fix: delete the task; task line 40 covers both policies with tests.
- [00029] D: an existing test asserts the opposite of the fix: `koolna_controller_test.go:717` `Expect(pvc.OwnerReferences).To(HaveLen(1))`. Fix: name it in task line 39 as the assertion to invert.
- [00029] A: Acceptance line 35 uses `grep -n SetControllerReference internal/controller/koolna_controller.go`, relative to `apps/koolna-operator`. Fix: full path.
- [00029, 00036, 00042] H: the CHANGELOG entry is under "Nice to have" but the standing rule makes it mandatory for a `fix`. Fix: move it to "Must have".
- [00030] B: line 21 and task line 48 offer two mechanisms ("`needs.*.result` aggregate (or the `re-actors/alls-green` action)"). The design phase can choose; naming one saves a design cycle on a five-line change. A new third-party action must be SHA-pinned (task says so).
- [00032, 00033, 00035] A/C: `tests/` is in the Repository Structure tree with no `### Module:` block (accepted in the 2026-07-09 review).
- [00032] C: Phase 1 says "(depends on: Phase 0)" while the Dependency Graph says "Depends on [nothing structural]".
- [00034] A: line 60 is `### Dependency Graph`; the template heading is `## Dependency Graph`. Fix: one `#` less.
- [00034] C: the title says "Pod/Service/Secret" and no feature or task covers a Secret. `storage` is in the hash, but recreating the pod does not resize a PVC and `reconcilePVC` stays create-only, so a `storage` edit stays a no-op. Fix: drop "Secret" from the title; drop `storage` from the hash or add the PVC resize to scope.
- [00036] D: Problem line 11 is partly stale. Commit `591e41d` added retry with backoff (`apps/exchanger/app/main.py:107-108`); `mark_done` still runs on partial failure (`:103`) and the annotation is still `-> dict[str, int]` (`services/backfill.py:92`). Fix: re-state the remaining defect.
- [00036] B: line 49 `--dry-run=client` needs an API server. Fix: `yamllint` plus `rg`.
- [00039] C: the TS union is `... | (string & {})` because the operator emits free-text bootstrap steps as the phase (`koolna_controller.go:263-264`). Task line 55 "no phase renders via the unknown-fallback unintentionally" has no checkable form. Fix: "each of the six constants has its own key in `phaseBadgeStyles`".
- [00039] B: lines 23, 25, 50, 54 leave alternatives open ("or a documented equivalent", "or the correct module path", "or a shared JSON"). The module path is known: `github.com/buvis/koolna-operator`.
- [00040] D: the pinned interface "inputs: category, container, push" misses what `build-stack` passes today: `secrets: github_token=${{ secrets.MISE_GITHUB_TOKEN }}` (`test.yaml:217, 235`, added by `8abe075`). "`workflow_call` or composite" changes the file path and the job names. `catchup: force` and the design phase should catch both; add the secret to the interface now.
- [00041] B: "(a small step) or a `scripts/` check" leaves the lint location open. `apps/koolna-operator/VERSION` is 0.7.1; its tag state was not checked.
- [00042] C: Module "rompr image" lists `apps/rompr/entrypoint.sh` and no task edits it. "`curl --max-time` to the scrapers" edits the `latest-version.sh` files, which no Module names. `${{ matrix.version }}` also appears on lines 62, 64, 69 (`with:` values, not shell).
- [00042] B: line 59 "rompr build + any goss checks pass" needs a build. Fix: defer to CI in the text.
- [00043] A (Premise rule): the delete tasks state no `Premise:` and no run-time re-check (create-prd step 3). Fix: add "Premise: `rg -n koolna-cache` finds no reference outside `apps/koolna-cache/` and CHANGELOG files; skip and report when false" and the same for the nested workflows.
- [00043] A (Path rule): task line 53 uses a glob `apps/koolna-operator/.github/workflows/*.yml`. Fix: list `test.yml` and `test-e2e.yml`.
- [00043] B: line 60 "a CI run (or dry reasoning over the matrix) is green; docs links resolve". Fix: "`yamllint .github` passes; every relative link in README.md and ARCHITECTURE.md resolves (a small `rg` + `test -e` loop)".
- [00043] D: Problem line 7 says the capsule is "the gitignored `dev/local/project-capsule.md`"; it is now `docs/dev/project-management/meta/project-capsule.md`.
- [00044] D: the vifm break is at `apps/vifm/Dockerfile:25-26`, cited as `:24-25`.
- [00044] B: "`py_compile`/ruff" leaves the tool open. The script path is `apps/kube-exec/scripts/kube_exec.py`.
- [00044] F: 5 features over 6 subsystems in 134 lines. It plans under budget, but review noise will be high. Splitting mopidy from the rest is an option, not a need.

### Questions

- [00033] Is the `^[0-9]+$` check enough, or must the sidecar also confirm the process identity? If the second, what is the test (for example `/proc/$pid/cmdline` contains `bootstrap.sh` or `sleep infinity`)?
- [00034] Must a `branch` or `repo` edit recreate the pod? The workspace PVC keeps the old checkout, so a recreate alone does not switch branch.
- [00035] `KoolnaCreate.tsx:144` passes `formState.gitToken` as the `secret` parameter. Is that field a Secret name or a token? The answer changes the scoping rule.
- [00041] The sweep tags the current `HEAD`, not the commit that bumped VERSION, and the build jobs still build only changed images. Is a release without a fresh image push acceptable for a stranded image?
- [00043] `apps/koolna-session-manager/.ci-trigger` and the root `.gitignore:7` `apps/sw-factory/` line are the same kind of cruft. In scope?
- [batch] From which branch does the batch run? The work-tree is on `fix/unjam-renovate-pipeline`; the local `master` is 123 commits behind `origin/master`.

## Reshapes

- Move the 00031 PRD from `prds/wip/` to `prds/done/` (shipped; blocks selection). Done in the decision walk, 2026-12-10.
- No merge, split or renumber is required. Optional: split 00044 into mopidy and the rest.

## Gaps

- The whole `docs/` tree is untracked (`git status`: `?? docs/`; nothing under `docs/` on `origin/master`). create-prd step 6 requires PRDs committed on the default branch; the PRD number registry is invisible to other branches and a lost work-tree loses the backlog.
- No PRD migrates PVCs that already carry an ownerRef (see 00029 Blocking).
- No PRD updates `CLAUDE.md`: its "Gap -> PRD NNNNN" markers stay stale after each PRD lands.
- The sidecar seccomp/capability hardening is named in 00035 Risks as a follow-up; no PRD holds it.
- The 1036-line `apps/exchanger/app/database.py` split is only a nice-to-have in 00036.
- The source assessment is five months old (2026-07-09) and `origin/master` moved by more than 100 commits. Recommend `/assess-evolution` before the next batch after this one.
- `meta/project-capsule.md` cites PRDs 00020-00028 and `done/` is empty (8 dangling citations).
- 2026-12-10: no PRD here holds the mkdocs-git-sync build stall fix (from mkdocs-zettelkasten PRD 00091 Phase 1, now split into its PRDs 00035 and 00093). `apps/mkdocs-git-sync/container-files/syncer/mkdocs/builder.py:22-27` pipes both streams and reads all of stdout before stderr, so a build that writes much to stderr fills the pipe and stalls. Fix: let the child inherit stdout and stderr, keep exit-code propagation, and add a bounded regression test in `apps/mkdocs-git-sync/container-files/syncer/tests/test_builder.py` (3 tests today) whose child writes 1 MiB to stderr; its warnings must stay visible at `LOG_LEVEL=warning`. The mkdocs-zettelkasten attended PRD 00093 needs the built image.

## End state after this batch

With all 15 done and the fixes above applied: the operator keeps `Retain` workspaces (new and existing), converges on spec edits, and is split into tested packages with admission validation. The koolna shell fails loud, the sidecar recovers from a main-container restart, and the marker contract has one source per image with a test that binds them. The webui is fenced by a NetworkPolicy and builds against operator types. CI fails closed, builds from one definition, and releases stranded images. Exchanger runs in local time with backups off the DB volume. Packaging is pinned and verified without a version/hash trap.

What still lacks: the PRD tree is not in git; `CLAUDE.md` gap markers are stale; in-app auth for the webui and sidecar seccomp are accepted limits; behavior of every CI and image change is confirmed only by the next CI run, not in the loop.

## Frontmatter tuning

| PRD | suggestion | why |
|-----|------------|-----|
| 00029 | `default_model: opus` | destructive blast radius (PVC deletion path) |
| 00033 | `default_model: opus` | timing and restart ordering decide correctness |
| 00034 | `default_model: opus` | invented predicate (hash inputs, error classes) |
| 00037 | `default_model: opus` | cross-cutting contract over three images |
| 00038, 00040 | `default_model: opus` | equivalence obligation (behavior-preserving refactor) |
| 00039 | `default_model: opus` | one shape changed across two modules |
| 00030, 00032, 00035, 00036, 00041, 00042, 00044 | `default_model: sonnet` + `model_tier_rationale` | once the exact text is in the task lines |
| 00043 | `default_model: sonnet`, `design: skip` | docs and deletions; no design needed; premise-skip discipline in the rationale |
| 00030 | `design: skip` | one job in one file |
| 00044 | `catchup: force` | edits `test.yaml` after 00030, 00040, 00041 change it |
| 00033, 00034, 00037-00041 | keep `catchup: force` | still needed |

## Skipped or unverified (fail loud)

- Steps 8-9 (interactive resolution, apply pass): not run, report-only.
- Traceability to a discovery doc (lens H): no `discovery/` or `intake/` exists; the source is `audit-results/evolution-assessment-2026-07-09.md`, which was not read end to end.
- No `git fetch`: remote tags and `origin/master` are the local copies. The 00041 tag claims rest on local tags.
- Docker daemon state not tested (`/usr/local/bin/docker` exists; PRD 00031 says Docker is not available). `goss`, `actionlint`, `kustomize` are not on PATH.
- Not grounded by reading: `KoolnaList.tsx:27`, `handlers/terminal.go:68,113`, `frontend/src/lib/webtty.ts:71-75` beyond line 72, the `release.yaml` ranges in 00040, the commit hashes cited in PRDs (95756f3, 040ab1c, 4a22b63, 07ab1a9, a0e77a6, 6fef8d2), `koolna_controller_test.go:1568` beyond the one matching line.
- Not checked: whether rompr and tqm upstream publish checksum files; whether warden prompts on `git rm` or `rm -r` in the unattended profile (00043 deletes a directory).
- `rg -n CARGO_BINSTALL_SHA256 base` returned nothing with no known-hit control, so "00031 criterion met" is unverified.
- Lens D ran inline, not through per-PRD subagents (15 PRDs, above the skill's ~8 scale note).

## Decisions applied

Apply pass, 2026-12-10, branch `fix/unjam-renovate-pipeline`. Scope: the 26 Blocking findings that do not need the author. The edits are not committed (the branch is not `master`; `docs/` is untracked). `ground_prd.py` went from 85 blocking rows to 37.

Judged findings (11 applied, 11 still open):

- [00029] C existing-PVC ownerRef: applied (new Phase 0 task).
- [00034] D/B `ports`: applied (lines 12, 19, 31, 80, task Acceptance). Test Strategy line 101 "edit ports -> Service updated" was not named by the fix and is unchanged.
- [00038] B validation patterns: applied (line 22 and the task). The patterns match `validURLPattern`, `validLegacyPattern`, `validBranchPattern` and the four `dotfilesMethod*` constants in `koolna_controller.go:574-603`.
- [00038] C "pass unchanged": applied (3 places).
- [00039] B PR/CI task: applied (task deleted; `rg -n Message` added to the delete-task Acceptance).
- [00041] D/C koolna-base: applied. Verified `koolna-base/v0.3.2` tag and VERSION `0.3.2` (local tags, no fetch). "Three" became "two" in the Problem and Success Criteria too. The Premise is on the CHANGELOG task.
- [00041] B sweep Acceptance: applied.
- [00042] D/B pattern: applied (pattern and bats Acceptance).
- [00043] C/D: applied (rg Acceptance; "all 20 images" in the Must-have and the task; Problem line 7 "6 of 20" is a statement of today and is unchanged).
- [00044] B build/goss Acceptance: applied (the three task lines; the vifm line got only the hadolint and deferred-build part, it has no goss check).
- [00044] D shipped requirements.txt: applied (Problem item 1, Feature Behavior, mopidy task, `NEW` removed). The task keeps the PRD's "add yt-dlp".
- Not in scope, still open: [wip/00031] move to done, and the 10 needs-author findings ([00033] x2, [00034] predicates, [00035] x2, [00036], [00037], [00039] replace, [00042] checksum, [00044] debian-slim).

Mechanical grounding (4 closed, 11 still open):

- Deferred in every PRD: the `(unverified library claim)` marker. `ground_prd.py` reads that marker only for `library` rows (`check_library_claims`); an `unresolved` symbol row ignores it. No marker was added. 22 rows stay: `yamllint` (00030, 00040, 00042, 00044), `LivenessProbe` x2 and `failureThreshold` (00033), `AlreadyExists` x2 (00034), `workflow_call` x3 (00040), `matrix.version` x4 and `BOT_TOKEN` (00042), `py_compile` x3 (00044). `BOT_TOKEN` and `matrix.version` are in the repo, but only under `.github/`, and the script's `rg` call skips hidden directories.
- [00029] citations: applied (full paths; the test range stays 508-515, which is correct and resolves). 1 row stays: line 26 cites `:362,412` beside `handleDeletion`.
- [00030] citation: applied (`.github/workflows/test.yaml:279-289`). `yamllint` stays. Open.
- [00032] citations: applied (full paths, 223-229, 226-227). 3 rows stay: line 8 (`upsert_secret` beside the loop range), line 10 (`pipefail`, absent by design), line 99 (`lib.sh:62` beside `curl`).
- [00033] citations: applied (full paths, 238). 5 rows stay on lines 12 and 14 (lower-case marker names and `TARGET_PID` beside citations that do not hold them), plus the 3 symbols.
- [00034] line numbers: applied (518, 423, 197, 423-430, 197-207). 1 row stays: line 10 cites `:538-540` beside the function names; the fix gave no new range for it. Plus the 2 symbols.
- [00035] citations: applied. Closed.
- [00036] citations and `New symbols`: applied (`main.py:103`). 4 rows stay: line 11 (`backfill.py:92` beside `BackfillService.backfill`) and line 54 (three citations beside `failures`).
- [00037] citations and `New symbols`: applied (`credentials.bats:123-128`). Closed.
- [00038] bare file names: applied. Closed.
- [00039] citations: applied (`Resources` is now its own code span, so `types.go:17` resolves). 2 rows stay: line 12 cites `koolna.ts:1` and `KoolnaList.tsx:27` beside `Bootstrapping`, which is absent there by design.
- [00040] marker only: deferred (see the first bullet). The file is unchanged. Open.
- [00041] citations: applied (`.github/workflows/release.yaml:333`). Closed.
- [00042] citation: applied. 6 symbol rows stay. Open.
- [00043] citation: applied (`apps/koolna-cache/README.md:9-10`). 1 row stays: `HTTP_PROXY` on the same line is not in the README lines.
- [00044] citation and `exec`: applied. 4 symbol rows stay. Open.

The rows that stay with "no match for <symbol>" are true claims; the script wants one back-ticked name of the line inside each cited range. Each needs one of: a wider range, the name out of back-ticks, or a `link-ok:` waiver on the line. That is the author's choice. `check_links.py`: no finding under `prds/backlog/` or `prds/wip/` (8 in `meta/project-capsule.md`, 2 in this report, as before).

### Decision walk 2026-12-10

The user decided the 11 open judged findings; this block applies them. Edits are not committed or staged (`git status --short` shows only ` M CLAUDE.md` and `?? docs/`). Steps 1 and 2 of the minimal action list are done; steps 3 and 4 stay open for the grounding rows.

1. [00031] Moved from `prds/wip/` to `prds/done/` with `mv`. Shipped: the squash merge `ef804fc4` "fix: unjam the Renovate dependency pipeline (#540)" is on `origin/master`, and `apps/mopidy/requirements.txt` is there. `31a1e27` is the branch copy of that work.
2. [00033] Applied. clone.sh gets one `rm -f` of ready, failed, phase, pid after `mkdir -p "$KOOLNA_DIR"`; the clear at `apps/koolna-git-clone/bootstrap.sh:31` stays. The LivenessProbe is exact: exec `sh -c` that compares `/tmp/koolna-target-pid` with `/cache/.koolna/pid` and checks `/proc/<pid>`, `initialDelaySeconds: 60`, `periodSeconds: 10`, `failureThreshold: 3`. "Expected process" is now defined as the probe's test (no cmdline check; this answers the 00033 Question). Probe test: `TestBuildPodSpec_SidecarLivenessProbeTracksTargetPID` in `podspec_test.go`.
3. [00034] Applied. Transient: `IsConflict`, `IsAlreadyExists`, `IsServerTimeout`, `IsTooManyRequests`, `IsTimeout` (requeue, Phase kept); all other errors are terminal. The error kinds the controller handles today are listed. The hash fields are listed, and so are the fields left out with the reason (storage, cacheSize, cacheStorageClass, suspended, deletionPolicy, Secret contents, status and metadata). New Risk, which answers the branch Question: a repo or branch edit recreates the pod, but clone.sh skips the clone when `/workspace/.git` exists, so the checkout does not switch.
4. [00035] Applied. `POST /api/branches` takes `{repo, token?}` and never reads a Secret; the server must not log the token. `koolna.ts` and `KoolnaCreate.tsx` are in the tree, a Module and a task (this answers the gitToken Question: it is a token). Tests: Go plus vitest; vitest is not installed today, so a Phase 0 task adds it. From the clusters repo: ingress-nginx runs in namespace `kube-tools` with pod label `app.kubernetes.io/name: ingress-nginx`. TLS as the cluster does it: cert-manager ClusterIssuer `letsencrypt-production` (HTTP01), Secret `koolna-webui-crt`. HTTP01 cannot issue for `.local`, so the host changes from `koolna.local` to `koolna.buvis.net`. New Risk: that host needs DNS and is reachable like other buvis.net apps with basic auth only (other apps add the authentik annotation; this PRD does not). kubectl dry-run is replaced by yamllint plus rg; "scratch namespace" and "(or manual harness)" are deleted; the WS acceptance is a vitest case.
5. [00036] Applied. The clusters backup convention is the Kyverno ClusterPolicy `snapshot-cronjob-controller` (Kopia snapshot to the NAS at 03:00) for PVCs labelled `snapshot.home.arpa/enabled: "true"`, so no second PVC: the PVC and pod get the labels, and a CronJob `exchanger-backup` POSTs `/api/backup` at 02:30. `Europe/Prague`, `EXCHANGER_API_TOKEN` and `Authorization: Bearer <token>` are fixed. Checked against code: the exchanger has no auth today, so the header is new; the dashboard calls the three routes with no header and gets 401 once the token is set (noted in the PRD). Every "(or ...)" is deleted. The PRD assumes the deploy goes to cluster-home; no exchanger or koolna manifests are in the clusters repo.
6. [00037] Applied. Two byte-identical copies, `apps/koolna-git-clone/koolna-markers.env` and `apps/koolna-session-manager/koolna-markers.env`, plus the bats case "koolna-markers.env copies are identical" in `tests/shell/markers_contract.bats`. No CI build-context change. Names: `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`.
7. [00039] Applied. Committed copy `apps/koolna-webui/k8s/koolna_types.go`; drift test `apps/koolna-webui/k8s/koolna_types_sync_test.go` (`TestKoolnaTypesCopyMatchesOperator`) prints the refresh command (a `sed` of the package clause). The replace task is deleted. Go gap noted: webui `go 1.25.5` and k8s.io v0.35.5, operator `go 1.26.0` and v0.36.0. CI has no webui Go test job, so the drift test runs in the loop and locally only.
8. [00042] Applied. tqm downloads `tqm_${VERSION}_checksums.txt` from the same release (the real asset name, checked on v1.20.0; the decision said `checksums.txt`) and runs `sha256sum -c` on the tarball's line. rompr: upstream publishes no checksum (releases 2.16 to 2.29 hold only the zip, and their notes hold no hash), so the PRD says "TLS only, no checksum": a hash that the scraper writes comes from the same source as the zip and adds nothing; the GitHub API asset digest has the same origin. "pinned hash" is deleted. Solution, Must-have, Modules, tasks and Success Criteria agree. This closes the rompr/tqm item in "Skipped or unverified".
9. [00044] Applied with the DIGEST file. Renovate is configured (root `renovate.json`; its regex `customManagers` entry already tracks a `currentDigest` in the koolna images ConfigMap). New file `base/debian-slim/DIGEST`, a new regex custom manager (datasource docker, depName debian, value stable-slim), build arg `DIGEST` from the prep steps of `.github/workflows/test.yaml` and `.github/workflows/release.yaml` (4 build args in each), and `FROM debian:${VERSION}@${DIGEST}` in `base/debian-slim/Dockerfile`. VERSION keeps the tag and never holds a digest. Not verified: a digest-only update through a regex manager; the first Renovate run shows it (in the PRD Risks).

Checkers after the walk: `ground_prd.py` exit 1, 33 blocking rows (was 37). Closed: `LivenessProbe` x2 and `failureThreshold` (00033), one `AlreadyExists` (00034). The 7 new rows in text written here (`timeZone`, `DIGEST`, three Renovate template keys) are closed with `New symbols:` lines. The 33 rows left are all from before the walk: the 11 PRDs listed under "Mechanical grounding" above, the same rows. `check_links.py` exit 1, 10 findings, unchanged (8 in `meta/project-capsule.md`, 2 in this report). Small consistency edit: 00035's Integration layer now also depends on the create form module.

Follow-up pass 2026-12-11 (edits not committed or staged; `git status --short` shows only ` M CLAUDE.md` and `?? docs/`):

- [00035] TLS decision (user): LAN-only ingress, no TLS in the manifest; never expose this host publicly. Chosen over a public `koolna.buvis.net` host with authentik forward auth, and over split DNS with a DNS01 issuer. This reverts item 4's TLS part: the host stays `koolna.local`; the cert-manager annotation, the `letsencrypt-production` issuer, the `koolna-webui-crt` Secret and the DNS need are gone from the Feature, the tasks, the tree and the acceptance. The TLS Feature is now "Decided: LAN-only ingress" and `ingress.yaml` is not edited; the NetworkPolicy task Acceptance checks that the ingress keeps `host: koolna.local` and has no `tls:` or cert-manager. Risks: basic-auth credentials and terminal traffic cross the LAN in clear text (accepted); the NetworkPolicy selector assumes the cluster-home ingress-nginx values (`kube-tools`, `app.kubernetes.io/name: ingress-nginx`), and the deploy target is not verified because the clusters repo holds no koolna manifests. NetworkPolicy, `POST /api/branches`, vitest and WS work unchanged.
- [00029] 1 row: line 26 now names the two `SetControllerReference` calls at `:362,412`; the `handleDeletion` range is a full path.
- [00030] 1 row: `yamllint` in the Acceptance is plain text (a tool, not a repo symbol).
- [00032] 3 rows: line 8 names the `sync_credentials` loop at `entrypoint.sh:223-229`; line 10 names `mise` at `bootstrap.sh:70-77`; line 99 cites `lib.sh:62,66` (the `curl` is at 66).
- [00033] 5 rows: line 12 split; it names `READY`/`FAILED`/`PHASE` (what `bootstrap.sh:31` clears), `ShareProcessNamespace` at `:868`, and `TARGET_PID` at `entrypoint.sh:13-27`. Line 14 split; the `:238` hook line carries no code name, and `:902-920` names `StartupProbe` and `ReadinessProbe`.
- [00034] 2 rows: line 10 cites `koolna_controller.go:518,538-540` (518 is `reconcilePod`); `AlreadyExists` is plain text (a Kubernetes API reason, not a repo symbol).
- [00036] 4 rows: `backfill.py:92` became `:86-92` (the `def backfill` signature) on lines 11 and 55; line 55 names `BackfillService.backfill`, which the three citations hold.
- [00039] 2 rows: line 12 names `KoolnaPhase` at `koolna.ts:1` and `badgeStyle`/`bootstrappingStyle` at `KoolnaList.tsx:27`.
- [00040] 4 rows: `workflow_call` (a GitHub Actions trigger) and `yamllint` are plain text.
- [00042] 6 rows: `matrix.version` is written as the real expression `${{ matrix.version }}` and `BOT_TOKEN` as `${{ secrets.BOT_TOKEN }}` (both live only in `.github/workflows/get-latest-versions.yaml`, which the script's `rg` skips); `yamllint` plain. Line 52's `grep` became "a search with rg", which closed a 7th row that the rewording exposed.
- [00043] 1 row: the README citation is its own line, `apps/koolna-cache/README.md:9` (the claim is on line 9 only).
- [00044] 4 rows: `py_compile` (a Python stdlib tool) and `yamllint` are plain text.

Checkers after this pass: `ground_prd.py` on `prds/backlog` exit 0, "0 blocking, 0 unverified, 56 declared new". `check_links.py` exit 1, 10 findings, none under `prds/` (8 in `meta/project-capsule.md`, 2 in this report). No `New symbols:` line was added; every name fixed here is either a real symbol in the cited lines or an external tool or keyword now in plain text.
