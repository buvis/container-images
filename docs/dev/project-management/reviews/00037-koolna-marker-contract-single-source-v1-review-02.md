---
prd: docs/dev/project-management/prds/wip/00037-koolna-marker-contract-single-source-v1.md
review: 2
date: 2026-12-25
head_sha: 76ca8e7f8b68f2bfaf67b49b2d669bc9c2e7763a
codex_thread_id: 01a2af30-6293-7281-88bc-03bb8943121d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 68c356c2
  carl: 414608ba
---

# Review: 00037-koolna-marker-contract-single-source-v1

Diff range: `c2afbf80ecfe2a79ae2da9fb2cb7ae11d9fe13fe..76ca8e7f8b68f2bfaf67b49b2d669bc9c2e7763a`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: incremental, the rework of cycle 1 (tasks 6 and 7). Context pack: ok. Fail-first replay: not run by the tool (pytest only, these suites are bats and Go). Tautological-shape check: Python only, no test here was checked.

Cycle 1 findings: R1 and R3 resolved. R2 resolved except for the `bootstrap.sh` name (R1 below).

Consolidation: script output. Verification-check queue: none (Bob's VERIFY bucket is empty).

Test gate: the bats suite plus the operator unit and envtest suites, the Ginkgo specs included.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟠 | Prior finding R2 is only partly resolved. The install directory now comes from the env file, but the installed script name `bootstrap.sh` (the `BOOTSTRAP_SH` marker) is still hardcoded in the cp-order stub and the two assertions (tests/shell/markers_contract.bats:103, :114, :115). Renaming `BOOTSTRAP_SH` in both env files and markers.go fails "both images ship and load the env file" at the `cmp` on line 114, which breaks PRD success criterion 1, and the stub's order guard stops matching. Read the name from the `BOOTSTRAP_SH=` line of the env file, assert it is non-empty, and use `$installed/$name` on those three lines. Reproduced in a scratch copy at /tmp/alice-00037.IMOx2L, left in place because a hook blocked its `rm -rf`; a rename of the other four markers passes. | tests/shell/markers_contract.bats:114 | 6 | ALICE, BOB |
| R2 | [1/3] | 🟡 | The new literal scan escapes only periods. A marker named `ready+v2` becomes a regular expression that misses its own literal. Escape all extended regex metacharacters in directory and filename values before constructing the patterns. | tests/shell/markers_contract.bats:185 | 6 | BOB |
| R3 | [1/3] | 🟡 | The cleanup target now comes from the env file without a containment check. Restrict cleanup to the fixed temporary cache directory and recreate it before each checkout. | tests/shell/markers_contract.bats:109 | 6 | BOB |
| R4 | [1/3] | 🟡 | After `cmp` proves both files identical, the loop checks the same README pointer twice. Check the first line of one copy once. | tests/shell/markers_contract.bats:169 | 6 | BOB |
| R5 | [1/3] | ⚪ | The bootstrap.bats layout row names only the EXIT trap, phase function and stale-marker cleanup. It omits the mise self-install and bare-git dotfiles cases that the file runs in CI, although the PRD requires this README to state accurately what CI runs. | tests/shell/README.md:19 | 5 | BLAKE |
| R6 | [1/3] | ⚪ | Comments still spell out marker paths without pointing to the README protocol section, so a rename leaves them stale (also apps/koolna-session-manager/lib.sh:268, apps/koolna-git-clone/clone.sh:51 and apps/koolna-operator/internal/controller/koolna_controller.go:814). | apps/koolna-session-manager/lib.sh:294 | 5 | BLAKE |
| R7 | [1/3] | ⚪ | The case "both images ship and load the env file" goes beyond the cases the PRD lists. It requires the first three code lines of entrypoint.sh to match literally and runs clone.sh through sed-rewritten paths, so harmless edits to either script can fail CI. | tests/shell/markers_contract.bats:195 | 4 | BLAKE |

### Auto-dismissed (ledger)

- [BLAKE] 🟡 "Test mode hooks" is now false for bootstrap.sh. It says bootstrap.sh takes its paths from the env vars READY_MARKER, PHASE_FILE and FAILED_MARKER, but the sourced env file assigns all three unconditionally, so only KOOLNA_DIR overrides them. A test or operator that sets them is silently ignored. The PRD requires this README to be accurate. | File: tests/shell/README.md:34 — single-voice
- [BLAKE] ⚪ The protocol section does not say that clone.sh also installs koolna-markers.env in /cache/.koolna/ next to bootstrap.sh. bootstrap.sh sources that copy before it installs its EXIT trap, so if the copy is missing it dies with no failed marker. | File: apps/koolna-git-clone/README.md:38 — single-voice
- [BLAKE] ⚪ The project guardrail still says the marker names and paths are duplicated across the three codebases, with single-sourcing pending in PRD 00037. That is now stale and does not tell agents to edit both env copies and markers.go. | File: CLAUDE.md:23 — Real: CLAUDE.md line 23 still describes the duplicated names as an open gap. The design review raised it too. CLAUDE.md is outside the file list of this PRD; update the line when the batch closes.

## Alice

[ALICE] 🟡 Prior finding R2 is only partly resolved. The install directory now comes from the env file, but the installed script name `bootstrap.sh` (the `BOOTSTRAP_SH` marker) is still hardcoded in the cp-order stub and the two assertions (tests/shell/markers_contract.bats:103, :114, :115). Renaming `BOOTSTRAP_SH` in both env files and markers.go fails "both images ship and load the env file" at the `cmp` on line 114, which breaks PRD success criterion 1, and the stub's order guard stops matching. Read the name from the `BOOTSTRAP_SH=` line of the env file, assert it is non-empty, and use `$installed/$name` on those three lines. Reproduced in a scratch copy at /tmp/alice-00037.IMOx2L, left in place because a hook blocked its `rm -rf`; a rename of the other four markers passes. | File: tests/shell/markers_contract.bats:114 | Task: 6
R1: pass
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: fail
R10: pass
R11: pass
R12: pass
R13: pass

## Blake

[BLAKE] 🟡 "Test mode hooks" is now false for bootstrap.sh. It says bootstrap.sh takes its paths from the env vars READY_MARKER, PHASE_FILE and FAILED_MARKER, but the sourced env file assigns all three unconditionally, so only KOOLNA_DIR overrides them. A test or operator that sets them is silently ignored. The PRD requires this README to be accurate. | File: tests/shell/README.md:34 | Task: 5
[BLAKE] ⚪ The bootstrap.bats layout row names only the EXIT trap, phase function and stale-marker cleanup. It omits the mise self-install and bare-git dotfiles cases that the file runs in CI, although the PRD requires this README to state accurately what CI runs. | File: tests/shell/README.md:19 | Task: 5
[BLAKE] ⚪ The protocol section does not say that clone.sh also installs koolna-markers.env in /cache/.koolna/ next to bootstrap.sh. bootstrap.sh sources that copy before it installs its EXIT trap, so if the copy is missing it dies with no failed marker. | File: apps/koolna-git-clone/README.md:38 | Task: 5
[BLAKE] ⚪ Comments still spell out marker paths without pointing to the README protocol section, so a rename leaves them stale (also apps/koolna-session-manager/lib.sh:268, apps/koolna-git-clone/clone.sh:51 and apps/koolna-operator/internal/controller/koolna_controller.go:814). | File: apps/koolna-session-manager/lib.sh:294 | Task: 5
[BLAKE] ⚪ The case "both images ship and load the env file" goes beyond the cases the PRD lists. It requires the first three code lines of entrypoint.sh to match literally and runs clone.sh through sed-rewritten paths, so harmless edits to either script can fail CI. | File: tests/shell/markers_contract.bats:195 | Task: 4
[BLAKE] ⚪ The project guardrail still says the marker names and paths are duplicated across the three codebases, with single-sourcing pending in PRD 00037. That is now stale and does not tell agents to edit both env copies and markers.go. | File: CLAUDE.md:23 | Task: general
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
- [BOB] 🟠 Cycle 1 R2 remains open. The copy stub, `cmp` and executable check still use `$installed/bootstrap.sh`. A coordinated `BOOTSTRAP_SH` and Go constant rename fails. Derive the destination filename from `${BOOTSTRAP_SH##*/}` in all three checks. | File: tests/shell/markers_contract.bats:103 | Task: 6
- [BOB] 🟡 The new literal scan escapes only periods. A marker named `ready+v2` becomes a regular expression that misses its own literal. Escape all extended regex metacharacters in directory and filename values before constructing the patterns. | File: tests/shell/markers_contract.bats:185 | Task: 6
- [BOB] 🟡 The cleanup target now comes from the env file without a containment check. Restrict cleanup to the fixed temporary cache directory and recreate it before each checkout. | File: tests/shell/markers_contract.bats:109 | Task: 6
- [BOB] 🟡 After `cmp` proves both files identical, the loop checks the same README pointer twice. Check the first line of one copy once. | File: tests/shell/markers_contract.bats:169 | Task: 6

VERIFY:
- (none)

KNOWN:
- (none)

R1: fail
R2: fail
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

Verdict: 7 findings
Tests: 313 passed, 0 failed, 0 skipped (reused from last-verification.json at 47625b3)
