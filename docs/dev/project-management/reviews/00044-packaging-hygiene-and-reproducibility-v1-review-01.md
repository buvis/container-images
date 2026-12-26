---
prd: docs/dev/project-management/prds/wip/00044-packaging-hygiene-and-reproducibility-v1.md
review: 1
date: 2026-12-26
head_sha: 5e3bdb865428d717210466b70ad9a713a04e15f4
codex_thread_id: 01a2b01e-1783-7260-963d-9a653d9e98c1
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e23786aa
  carl: b544137c
---

# Review: 00044-packaging-hygiene-and-reproducibility-v1

Diff range: `7783ffbfbf550b0fa9b59471384958f8e6a4e052..5e3bdb865428d717210466b70ad9a713a04e15f4`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run. The retry has dispatch row a59947c8.

Reviewed: full, tasks 1 to 12. Context pack: ok. Fail-first replay: not run (no replay command for bats). Tautological-shape check: 0 Python test files.

Consolidation: the script ran, then the orchestrator merged by hand four findings that it had left apart. R3 joins one Alice row and two Bob rows (mopidy and vifm have no regression test). R4 (dep-map edge and digest), R5 (stub writer size) and R11 (stale CLAUDE.md) each join one Alice row and one Bob row. The script printed 24 rows; this table has 19.

Other checks at this revision, run by the orchestrator: yamllint on .github and apps/mopidy/goss.yaml exited 0; shellcheck on the three entrypoints exited 0; the four apps whose FROM is debian-slim are the four dep-map children. Not run: hadolint (warden refused it in the build session), image builds and goss (no Docker), Renovate.

Verification-check queue: none. Bob's three VERIFY items (R15, R16, R17) were not queued: command shape (Renovate and the Test workflow are not local project checks; R17 names four commands).

R6, R12 and R14 name one root cause: `validate-version.sh` has mode 644. Commit 7ba4c0e9 (PRD 00042) added it before this PRD's range, and no commit of this range touches `.github/scripts`, `tests/shell/validate_version.bats` or `get-latest-versions.yaml`.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | SIGTERM during a pod-exec websocket connect does not exit 143: kubernetes 37.0.3 `websocket_call` catches `SystemExit` and re-raises it as `ApiException`, so the script exits 1 with a traceback (the pod still stops); the stubbed exec test blocks only after the connect and cannot see this | apps/kube-exec/scripts/kube_exec.py:8 | 10 | ALICE, BLAKE |
| R2 | [2/3] | 🟡 | The "without SIGTERM runs the command in every pod and exits 0" test also passes against the pre-change script; it is only a happy-path guard for the handler change | tests/shell/kube_exec.bats:153 | 10 | ALICE, BOB |
| R3 | [2/3] | 🟡 | Bug fixes ship without a regression test: no test fails if `exec` is dropped from the mopidy or vifm entrypoint, or if the vifm `&&` is lost again (only kube-exec has one); add shell-contract bats asserts as tests/shell/kube_exec.bats:164 does | apps/vifm/Dockerfile:26 | 7 | ALICE, BOB |
| R4 | [2/3] | 🟡 | The new debian-slim edge has no test; a bats check that the dep-map children equal the apps whose FROM is ghcr.io/buvis/debian-slim would catch a missing or stale consumer. No regression test protects the actual Debian digest or Dockerfile reference either | .github/dep-map.json:3 | 1 | ALICE, BOB |
| R5 | [2/3] | 🟡 | `write_kubernetes_stubs` is 71 lines (over the 50-line limit), almost all inline Python in heredocs; move the stub `kubernetes` package to fixture files under tests/shell/ and point PYTHONPATH at it | tests/shell/kube_exec.bats:16 | 10 | ALICE, BOB |
| R6 | [1/3] | 🔴 | `validate-version.sh` is in git as 100644 but is run directly, so `bats tests/shell/` fails 13 tests (all of `validate_version.bats`, re-run). This misses the Phase 2 acceptance and fails the `shell-tests` job. The version-update step at `.github/workflows/get-latest-versions.yaml:67` would also stop with "permission denied" | .github/scripts/validate-version.sh:1 | 12 | BLAKE |
| R7 | [1/3] | 🟡 | SIGTERM during Kubernetes imports is lost while Python is PID 1. Register the handler immediately after the standard-library imports and add a blocking-import regression test. | apps/kube-exec/scripts/kube_exec.py:5 | 10 | BOB |
| R8 | [1/3] | 🟡 | Prepare suppresses every DIGEST read error. Check file existence separately and let a failed read of an existing file terminate the step. | .github/actions/build-image/action.yaml:59 | 2 | BOB |
| R9 | [1/3] | 🟡 | Prepare accepts multiline DIGEST content and writes it directly to the GitHub output file. Validate present digests against `^sha256:[a-f0-9]{64}$` and test malformed input. | .github/actions/build-image/action.yaml:59 | 2 | BOB |
| R10 | [1/3] | 🟡 | The new digest command interpolates the container input directly into shell source. Pass the input through a step environment variable and quote its expansion throughout Prepare. | .github/actions/build-image/action.yaml:59 | 2 | BOB |
| R11 | [2/3] | ⚪ | The design's CLAUDE.md edit is not done, so the guardrail still says dep-map is incomplete for debian-slim and still lists the closed mopidy, USER and exec gaps (already recorded in the deferred JSON) | CLAUDE.md:39 | 12 | ALICE, BOB |
| R12 | [1/3] | 🟡 | The shell suite reports 138 passed, 13 failed and zero skipped. All failures belong to held PRD 00042. They also prevent the subsequent compile step from running on this revision. The current task explicitly excludes the script-mode repair. | .github/workflows/test.yaml:141 | general | BOB |
| R13 | [1/3] | ⚪ | The design says the SIGTERM handler has no test despite the new blocking-call tests. Update the test strategy to describe their coverage. | docs/dev/project-management/designs/00044-packaging-hygiene-and-reproducibility-v1-design.md:167 | 10 | BOB |
| R14 | [1/3] | ⚪ | Task 12 acceptance `bats tests/shell/` passes is not met: 13 failures at HEAD, all in validate_version.bats (baseline from held PRD 00042, not caused by this diff), so the shell-tests CI job stays red until that is fixed | tests/shell/validate_version.bats | 12 | ALICE |
| R15 | [1/3] | ⚪ | Cannot statically verify Renovate extraction and lookup. Run `LOG_LEVEL=debug renovate --platform=local --dry-run=lookup` and confirm the Debian digest, Mopidy deb version and yt-dlp pin appear with their intended datasources. | renovate.json:16 | general | BOB |
| R16 | [1/3] | ⚪ | Cannot statically verify image builds or Iris availability. Run the Test workflow for a Debian digest change and confirm the base build, all four consumer builds and the Iris HTTP 200 assertion succeed. | apps/mopidy/goss.yaml:5 | general | BOB |
| R17 | [1/3] | ⚪ | Cannot statically verify the remaining lint and compilation criteria (yamllint, hadolint, shellcheck, py_compile). | N/A | general | BOB |
| R18 | [1/3] | ⚪ | The required changelog entry names `youtube-dl`, so the repository-wide Mopidy grep acceptance check fails. The installation files satisfy the removal requirement. Resolving the contradictory acceptance criteria requires a specification correction. | apps/mopidy/CHANGELOG.md:8 | 12 | BOB |
| R19 | [1/3] | ⚪ | `py_compile` checks syntax but cannot detect missing imported packages. Runtime import validation exceeds the compile-only gate specified by the PRD. | .github/workflows/test.yaml:145 | 3 | BOB |

## Alice

Seven findings: R1, R2, R3, R4, R5, R11, R14.

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: fail
R13: pass

## Blake

One Critical finding (R6) and one Medium finding (R1).

B1: fail
B2: pass
B3: pass
B4: pass
B5: fail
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

FIX: R2, R3, R4, R5, R7, R8, R9, R10, R13. VERIFY: R15, R16, R17. KNOWN: R11, R12, R18, R19.

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: fail
R9: fail
R10: fail
R11: pass
R12: fail
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 19 findings
Tests: 138 passed, 13 failed, 0 skipped (suite run this cycle)
