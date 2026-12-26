---
prd: docs/dev/project-management/prds/wip/00041-release-automation-stranded-releases-and-guards-v1.md
review: 1
date: 2026-12-26
head_sha: e6e59136aee4957255f380cf7566f60b99c68c53
codex_thread_id: 01a2afb7-7350-7261-9e8e-a02a3071c0c1
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e073cc53
  carl: b20b30a2
---

# Review: 00041-release-automation-stranded-releases-and-guards-v1

Diff range: `60ee98f55e68d7a7a882dec301e8025a943aa0cd..e6e59136aee4957255f380cf7566f60b99c68c53`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4. The frontend lens did not run.

Reviewed: full, 6 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, this suite is bats). Tautological-shape check: Python only, no test here was checked.

Consolidation: script output, with one manual merge. The script kept Alice's and Bob's findings on the notes check at `.github/scripts/release-notes.sh:6` as two rows; they name the same defect and the same fix, so they are one row (R2) here.

Verification-check queue: none. Bob's one VERIFY item (R8) is not queued: command shape (a shell loop). The orchestrator ran the same check: `release-notes.sh` exits 0 for every image CHANGELOG.

Other checks at this revision: yamllint on .github/workflows and .github/actions exited 0; `lint-changelog.sh` on all image CHANGELOGs exited 0.

The orchestrator confirmed R1 in the code: `teardown` runs for every test in the file, only the two release step tests call `setup_isolated_dirs`, and `teardown_isolated_dirs` runs `rm -rf "$TEST_TMPDIR"` on any existing directory. It deletes data only when the caller's environment exports `TEST_TMPDIR`.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [1/3] | 🟠 | Unit tests call `teardown_isolated_dirs` without first creating an isolated directory. An inherited `TEST_TMPDIR` can therefore be recursively deleted. Use `BATS_TEST_TMPDIR` for the release fixtures and remove the unconditional teardown. | tests/shell/release_notes.bats:192 | 3 | BOB |
| R2 | [2/3] | 🟡 | The notes check copies and rewrites every body line and separately checks for empty output. Replace both checks with one awk predicate `NR > 1 && /[^[:space:]]/ { found = 1 } END { exit !found }`. | .github/scripts/release-notes.sh:6 | 2 | ALICE, BOB |
| R3 | [1/3] | 🟡 | The lint strips only spaces and tabs. A trailing carriage return prevents duplicate detection with mixed line endings. Use `[[:space:]]+$` and add a mixed-line-ending regression test. | .github/scripts/lint-changelog.sh:14 | 1 | BOB |
| R4 | [1/3] | 🟡 | The release test skips only one container. Replacing the accumulated list with the last skipped name would pass. Add two invalid containers and assert both names in the final summary. | tests/shell/release_notes.bats:196 | 3 | BOB |
| R5 | [1/3] | 🟡 | Both new suites define identical `write_fixture` helpers. Move the helper into the shared `lib/common.bash` already loaded by both suites. | tests/shell/release_notes.bats:13 | general | BOB |
| R6 | [1/3] | ⚪ | `teardown` deletes the temp tree while the shell is still inside it (`cd "$TREE"` at line 173), so the two release step tests print `shell-init: error retrieving current directory: getcwd` in the bats run; add `cd "$BATS_TEST_TMPDIR"` before `teardown_isolated_dirs` | tests/shell/release_notes.bats:192 | 3 | ALICE |
| R7 | [1/3] | ⚪ | The guardrail for a stranded release still says "Gap → PRD 00041", but this PRD dropped the sweep and accepts the risk, so once the PRD is done the document names a tracker that does not cover the gap | CLAUDE.md:37 | general | ALICE |
| R8 | [1/3] | ⚪ | The supplied checks omit the required extraction check of `release-notes.sh` across every image CHANGELOG. | .github/scripts/release-notes.sh:4 | 6 | BOB |

## Alice

- [ALICE] 🟡 The usability check at `.github/scripts/release-notes.sh:6` is longer than it needs to be: the `-z` test is redundant and the `t`/`gsub` steps only test for a non-space character. Use one awk predicate. Merged into R2. Task: 2
- [ALICE] ⚪ `teardown` deletes the temp tree while the shell is still inside it, so the two release step tests print a `getcwd` error. File: tests/shell/release_notes.bats:192. Task: 3
- [ALICE] ⚪ The stranded-release guardrail still says "Gap → PRD 00041", which dropped the sweep. File: CLAUDE.md:37. Task: general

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

[BLAKE] ✅ No issues found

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

FIX:
- [BOB] 🟠 Unit tests call `teardown_isolated_dirs` without an isolated directory; an inherited `TEST_TMPDIR` can be recursively deleted. File: tests/shell/release_notes.bats:192. Task: 3
- [BOB] 🟡 The lint strips only spaces and tabs; a trailing carriage return prevents duplicate detection with mixed line endings. File: .github/scripts/lint-changelog.sh:14. Task: 1
- [BOB] 🟡 The release test skips only one container, so a list that keeps only the last name would pass. File: tests/shell/release_notes.bats:196. Task: 3
- [BOB] 🟡 The notes check copies and rewrites every body line and separately checks for empty output; use one awk predicate. File: .github/scripts/release-notes.sh:6. Task: 2
- [BOB] 🟡 Both new suites define identical `write_fixture` helpers; move the helper into `lib/common.bash`. File: tests/shell/release_notes.bats:13. Task: general

VERIFY:
- [BOB] ⚪ The supplied checks omit the required extraction check across every image. File: .github/scripts/release-notes.sh:4. Task: 6

KNOWN:
- (none)

R1: fail
R2: pass
R3: pass
R4: pass
R6: pass
R7: fail
R8: pass
R9: fail
R10: pass
R11: pass
R12: pass
R13: pass

D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 8 findings
Tests: 128 passed, 0 failed, 0 skipped (suite run this cycle)
