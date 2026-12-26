---
prd: docs/dev/project-management/prds/wip/00043-repo-hygiene-and-topology-docs-v1.md
review: 1
date: 2026-12-26
head_sha: 4da63b741ea9339986faf1c5a0d96c92aeea987d
codex_thread_id: 01a2afe3-a28d-7d60-ba14-155b6701818c
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e072a095
  carl: 432feffa
---

# Review: 00043-repo-hygiene-and-topology-docs-v1

Diff range: `a9223265fafecdf85dc588807fd3dca3faf9dba9..4da63b741ea9339986faf1c5a0d96c92aeea987d`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run. The retry has dispatch row 35a332ed.

Reviewed: full, tasks 1 to 4. Context pack: ok. Fail-first replay: not run (no replay command, the diff has no tests). Tautological-shape check: 0 test files.

Other checks at this revision, run by the orchestrator: yamllint on .github exited 0; no `koolna-cache`, `ci-trigger` or `sw-factory` in .github, README.md or ARCHITECTURE.md; git tracks no file under the deleted or untracked paths; all 11 clara fixtures are still on disk.

Verification-check queue: none. Bob's one VERIFY item (R10) was not queued: command shape (it has a pipe). The orchestrator listed the directory and found all 11 files.

R1, R3 and R7 name one root cause in three files, so the script did not merge them: `validate-version.sh` has mode 644. All three reviewers saw it. Commit 7ba4c0e9 (PRD 00042) added it, before this PRD's range, and no commit of this range touches `.github/scripts`, `.github/workflows` or `tests/shell`.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [1/3] | 🔴 | `.github/scripts/validate-version.sh` is committed as 100644 (not executable), but the workflow runs it directly. The "Update VERSION file" step will exit 126, so no version-update PR gets created for any image. `bats tests/shell/` also fails (tests 125-137 in validate_version.bats), so the Phase 2 acceptance "bats tests/shell/ passes" is not met. The file came from commit 7ba4c0e9 ("not yet executable"), not from this PRD's commits, but it is broken at HEAD. Fix with `git update-index --chmod=+x` plus chmod. | .github/workflows/get-latest-versions.yaml:67 | 5 | BLAKE |
| R2 | [1/3] | 🟡 | The five base image paragraphs repeat each image name in bold and as a link. Use a single bold link for each name, such as `**[koolna-base](./base/koolna-base)**`. | ARCHITECTURE.md:19 | 4 | BOB |
| R3 | [1/3] | 🟡 | The integration gate remains red with 128 passed, 13 failed and 0 skipped. All failures belong to held PRD 00042 because the unchanged validator has mode 644. | .github/scripts/validate-version.sh:1 | 4 | BOB |
| R4 | [1/3] | ⚪ | Bootstrap data flow is incomplete: the bootstrap-step annotation carries more than the bootstrap.sh phases. The session-manager also publishes "Syncing credentials", "Configuring SSH", "Creating session", "Ready" and its own "Failed: <step>" (apps/koolna-session-manager/entrypoint.sh:102,121,174,229,249), and these can reach the Koolna status. Add one sentence so a reader does not look for them in bootstrap.sh | ARCHITECTURE.md:37 | 4 | ALICE |
| R5 | [1/3] | ⚪ | "exchanger is for use inside the cluster only" is stricter than the rule in the code, which allows an Ingress when EXCHANGER_API_TOKEN is set or an auth layer is in front (apps/exchanger/README.md:58, apps/exchanger/k8s/deployment.yaml:1). The sentence follows the PRD wording | ARCHITECTURE.md:45 | 4 | ALICE |
| R6 | [1/3] | ⚪ | The project capsule still lists koolna-cache as an existing image (and at line 166 as awaiting retirement), although this diff deletes it and edits the same file | docs/dev/project-management/meta/project-capsule.md:51 | 3 | ALICE |
| R7 | [1/3] | ⚪ | The acceptance criterion "bats tests/shell/ passes" is unmet: 13 failures, all in validate_version.bats. This is pre-existing, owned by PRD 00042 (on hold), not touched by this diff, and already in the deferred JSON | tests/shell/validate_version.bats | 4 | ALICE |
| R8 | [1/3] | ⚪ | "The source of the marker names is koolna-markers.env" (git-clone copy) is inaccurate. The paths are defined in three places: both koolna-markers.env copies and the operator's markers.go (apps/koolna-git-clone/README.md:58). A reader who edits only the named file breaks the contract until the bats check catches it. | ARCHITECTURE.md:31 | 4 | BLAKE |
| R9 | [1/3] | ⚪ | Outside this PRD and not tested against a live cluster: `execInPod` sets no `Container` on a pod that has two containers. The Kubernetes API normally rejects such an exec, so `POST /api/koolnas/{name}/checkout` would always fail. I found no frontend caller for this route. | apps/koolna-webui/handlers/api.go:1105 | general | BLAKE |
| R10 | [1/3] | ⚪ | Confirm all 11 fixtures remain on disk after untracking. | .gitignore:68 | 2 | BOB |

## Alice

Four Low findings: R4, R5, R6, R7.

R1: pass
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: pass
R13: pass

## Blake

One Critical finding (R1) and two Low findings (R8, R9).

B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: pass
B7: pass
B8: pass
B9: pass
B10: pass
B11: pass
B12: pass
B13: pass
B14: pass
B15: pass
B16: fail
B17: pass
B18: pass
B19: pass

## Bob

FIX: R2. VERIFY: R10. KNOWN: R3.

R1: pass
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: pass
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 10 findings
Tests: 128 passed, 13 failed, 0 skipped (suite run this cycle)
