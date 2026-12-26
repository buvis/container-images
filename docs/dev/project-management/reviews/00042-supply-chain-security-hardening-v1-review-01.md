---
prd: docs/dev/project-management/prds/wip/00042-supply-chain-security-hardening-v1.md
review: 1
date: 2026-12-26
head_sha: e0595a545320e486261c66e82599521322888183
codex_thread_id: 01a2b3e3-a201-7351-b310-ce1b7c8c343b
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: a918f42e
  carl: 5f210af1
---

# Review: 00042-supply-chain-security-hardening-v1

Diff range: `a6a4ef4a72b53ca26148e26e98d2c5b6fe9773e1..e0595a545320e486261c66e82599521322888183`, limited to the files of this PRD

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run; the diff has no frontend file. The retry has dispatch row 0f268396.

Reviewed: full, tasks 1 to 6. Context pack: ok. The range also holds commits of other PRDs, each with its own review. The staged diff and context were cut to the 19 files of this PRD by hand after review-stage ran. Alice and Bob were told that the target is cecf883e, a6548389, 148a8d05, 6fade5f5, 292cd0d6, 7ba4c0e9, 69df2f56 and 7783ffbf. Blake got the same list, because the PRD text names those commits.

Not run: hadolint (warden refuses it), the image builds and the goss run (no Docker). CI runs them on the pull request. The fail-first replay did not run (pytest only), and the tautological-shape check covered no file.

Run in this cycle: `shellcheck` on validate-version.sh and the rompr entrypoint, and `yamllint` on the workflow. All exit 0.

Consolidation: the script printed 16 rows, all with one voice. Two pairs were the same defect in the same file and were merged by hand: the detect-loop test gap (Alice and Bob) is R1, and the missing `--max-time` assertion (Alice and Bob) is R2. That leaves 14 rows. R1 names the fallback guard without its pipe characters, because they break the table.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | No test covers the new detect-loop behavior (a failed, empty or `null` scraper logs `::warning::` and the loop goes on). The `latest=""` fallback under `bash -e` could be removed and the bats suite would not notice. Extract the step script, as `tests/shell/release_notes.bats` does, run it against stub scrapers, and assert the resulting matrix and warnings. | .github/workflows/get-latest-versions.yaml:30 | 2 | ALICE, BOB |
| R2 | [2/3] | 🟡 | The URL argument test passes against the original seven scrapers without the timeout change; no test asserts that each scraper passes `--max-time 30` to `curl`. Assert that each recorded invocation also contains separate `--max-time` and `30` arguments. | tests/shell/version_scrapers.bats:23 | 3 | ALICE, BOB |
| R3 | [1/3] | 🟡 | The detect loop prints raw `${latest}` before validation. An embedded newline breaks the one-line diagnostic guarantee. Log only the image name until validation succeeds. | .github/workflows/get-latest-versions.yaml:36 | 2 | BOB |
| R4 | [1/3] | 🟡 | The scraper test silently excludes scripts without the literal text `curl ` and discards every script failure. Check the seven expected scripts explicitly and require successful execution with valid stub responses. | tests/shell/version_scrapers.bats:20 | 3 | BOB |
| R5 | [1/3] | 🟡 | The HTTP status check cannot distinguish executed PHP from a static response. Assert that the response body contains `PHP Version` and check that the runtime UID is 568. | apps/rompr/goss.yaml:7 | 4 | BOB |
| R6 | [1/3] | 🟡 | No regression test proves that a missing checksum entry or mismatched checksum stops extraction. Exercise both failure cases with local fixtures and assert that extraction never runs. | apps/tqm/Dockerfile:13 | 5 | BOB |
| R7 | [1/3] | 🟡 | Scraper pipelines can return partial output after a curl timeout because the final `printf` masks the failure. The design records this limitation and task 3 explicitly restricts scraper changes to the timeout option. | apps/rompr/latest-version.sh:3 | 3 | BOB |
| R8 | [1/3] | ⚪ | For arguments with control characters, the error line prints `?` in place of each one, not the literal `invalid version: <argument>` of the spec. This is a safe deviation that keeps a newline from starting a workflow command; no change needed | .github/scripts/validate-version.sh:16 | 1 | BLAKE |
| R9 | [1/3] | ⚪ | Confirm validator lint with `shellcheck .github/scripts/validate-version.sh`. | .github/scripts/validate-version.sh:1 | 1 | BOB |
| R10 | [1/3] | ⚪ | Confirm workflow lint with `yamllint -c .github/yamllint.config.yaml .github/workflows/get-latest-versions.yaml`. | .github/workflows/get-latest-versions.yaml:1 | 2 | BOB |
| R11 | [1/3] | ⚪ | Confirm rompr lint with `hadolint apps/rompr/Dockerfile` and `shellcheck apps/rompr/entrypoint.sh`. | apps/rompr/Dockerfile:58 | 4 | BOB |
| R12 | [1/3] | ⚪ | Confirm that non-root PHP-FPM can reopen stderr and create its socket through the rompr CI image build and goss HTTP check. | apps/rompr/Dockerfile:59 | 4 | BOB |
| R13 | [1/3] | ⚪ | Confirm tqm lint with `hadolint apps/tqm/Dockerfile` and confirm checksum compatibility through the tqm CI image build. | apps/tqm/Dockerfile:8 | 5 | BOB |
| R14 | [1/3] | ⚪ | The checksum selector interprets filename dots as regular-expression wildcards. The design already records this limitation and specifies the current selector. | apps/tqm/Dockerfile:13 | 5 | BOB |

## Alice

Two findings: R1, R2.

R1: fail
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

One finding: R8.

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
B16: pass
B17: pass
B18: pass
B19: pass

## Bob

FIX: R3, R1, R2, R4, R5, R6. VERIFY: R9, R10, R11, R12, R13. KNOWN: R7, R14.

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: fail
R8: fail
R9: pass
R10: fail
R11: pass
R12: pass
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 14 findings
Tests: 177 passed, 0 failed, 0 skipped (suite run this cycle)
