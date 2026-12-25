---
prd: docs/dev/project-management/prds/wip/00036-exchanger-backfill-timezone-and-backups-v1.md
review: 2
date: 2026-12-25
head_sha: 3d70c77a0c2025de5988374b63ffaa14b21a5a06
codex_thread_id: 01a2aeeb-65ce-7150-9ea0-274a22d5b3cd
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 2854e05d
  carl: 8dc2ce5c
---

# Review: 00036-exchanger-backfill-timezone-and-backups-v1

Diff range: `a33119c3e4f46ff8b7145b9cbf093e35d9366a5b..3d70c77a0c2025de5988374b63ffaa14b21a5a06`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: incremental, the rework of cycle 1 (tasks 7 to 10). Context pack: ok. Shell tests: `bats tests/shell`, 88 ok, run in this cycle.

Prior findings: no reviewer reports a cycle-1 rework finding (R1 to R7) as open.

Consolidation: script output (14 rows), then corrected by hand. The two `Application.startup` size rows are joined in R11. R10 is added from the mechanical check, and `mech-check` is added to R9.

Fail-first replay: the tool ran it without the ignored `app/static` directory, so the tests that build the app failed for the wrong reason. It was run again by hand against `a33119c3` with that directory present, for `test_routes.py` and `test_backfill_retry.py`: the 10 interrupted-backup cases and the 4 startup cases with a failed checkpoint fail on the old code, all other tests pass.

R1 was checked against the code before the PRD: `_backfill_source` cleared the checkpoint after every completed run, also with failures.

Verification-check queue: none.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | ⚪ | The new Fixed bullet "startup after a failed backfill uses the configured number of days" describes a bug that never shipped. The released code cleared the checkpoint after a completed run with failures, so startup already used `AUTO_BACKFILL_DAYS`. Only this unreleased branch kept the failed run's length. Drop the bullet; the checkpoint bullet at line 20 already covers the change | apps/exchanger/CHANGELOG.md:23 | 7 | ALICE, BLAKE |
| R2 | [1/3] | 🟡 | The rework added a module-level `from pathlib import Path` (apps/exchanger/tests/test_routes.py:9), which makes the three function-local copies of that import redundant (lines 359, 378 and 463). Delete the three local imports; behavior stays the same | apps/exchanger/tests/test_routes.py:359 | 7 | ALICE |
| R3 | [1/3] | 🟡 | Unrequested change: startup now ignores the stored `length` after a failed run. A failed manual `length=3650` backfill is re-run after a restart with `auto_backfill_days` (31). If that succeeds, the checkpoint is cleared and the rest of the range is never fetched. Manual runs have no in-memory retry, so this checkpoint was their only record | apps/exchanger/app/main.py:237 | 4 | BLAKE |
| R4 | [1/3] | 🟡 | Unrequested retention: every `POST /api/backup` deletes all but the newest 30 backups, by count only, with no minimum age. With the token unset (the current deployment), 30 calls from any in-cluster client evict all older backups. Nightly backups of an emptied or corrupted DB also rotate out the good ones within 30 days | apps/exchanger/app/routes.py:625 | general | BLAKE |
| R5 | [1/3] | 🟡 | A killed process cannot execute `finally`. Its `.backup_*.tmp` files remain on the PVC indefinitely because retention ignores them. Remove abandoned application-owned temporary files at startup before accepting backup requests. Test that unrelated temporary files survive. | apps/exchanger/app/routes.py:617 | 7 | BOB |
| R6 | [1/3] | 🟡 | Cleanup runs even after successful publication. An unlink failure can also replace the original write or publication exception. Clean up only on failure and preserve the original exception if cleanup fails. Add a combined failure test. | apps/exchanger/app/routes.py:622 | 7 | BOB |
| R7 | [1/3] | 🟡 | The two-provider startup test treats CNB as resumable with one symbol and `last_symbol_idx=0`. The service rejects that resume index because it equals the symbol count. Give both providers at least two symbols so both parameter combinations represent valid resumptions. | apps/exchanger/tests/test_backfill_retry.py:177 | 7 | BOB |
| R8 | [1/3] | 🟡 | The curl stub overwrites its argument log on each invocation. A script that sends the backup request twice can pass every argument assertion. Append each invocation to the log so the existing exact comparison detects duplicate requests. | tests/shell/exchanger_backup_cronjob.bats:11 | 9 | BOB |
| R9 | [1/3] | 🟡 | Six startup parameter cases pass against the previous revision. These preserve existing resume and no-checkpoint behavior required by Task 7. The failed-checkpoint cases distinguish the fix. | apps/exchanger/tests/test_backfill_retry.py:160 | 7 | BOB, mech-check |
| R10 | [1/3] | 🟡 | `test_settings` has no assertion. | apps/exchanger/tests/test_routes.py:22 | general | mech-check |
| R11 | [2/3] | ⚪ | `Application.startup` now spans 55 lines. It already exceeded the limit before this rework, and restructuring startup exceeds the bounded checkpoint correction. | apps/exchanger/app/main.py:203 | 7 | ALICE, BOB |
| R12 | [1/3] | ⚪ | The checkpoint is shared per provider, so any later failure-free run over fewer symbols (manual `symbols=` run, or the favorites-only auto run) clears the checkpoint of a failed run. The "next run fetches all symbols again" rule then does not hold, and the failed symbols are forgotten | apps/exchanger/app/services/backfill.py:258 | 4 | BLAKE |
| R13 | [1/3] | ⚪ | The spec says the kept checkpoint points at the last symbol, but the code writes `last_symbol_idx: -1` once any symbol has failed. A full refetch still happens and the stored fields are unchanged | apps/exchanger/app/services/backfill.py:204 | 4 | BLAKE |
| R14 | [1/3] | ⚪ | The new successful-backup test should also pass against the previous direct-write implementation, yet the replay lists only startup cases as passing. Replay `test_successful_backup_adds_only_one_readable_backup_file` against `a33119c3e4f4` with `app/static` present and inspect the first failure before crediting it as regression coverage. | apps/exchanger/tests/test_routes.py:432 | 7 | BOB |

### Auto-dismissed (ledger)

- [BLAKE] 🟡 The nightly backup is skipped if any backfill or populate task runs at 02:30: `POST /api/backup` answers 409, and `OnFailure` with `backoffLimit: 3` gives up after about a minute of kubelet back-off. The 03:00 snapshot then carries a stale backup and nothing reports it. Hourly retries of a failing provider and long FCS runs make the overlap plausible (apps/exchanger/app/routes.py:709, apps/exchanger/app/main.py:29), file apps/exchanger/k8s/backup-cronjob.yaml:11 - single-voice; the reviewed design accepts a visibly failed Job and the previous day's file.
- [BLAKE] ⚪ Options and behaviour beyond the spec: `--max-time 300`, `backoffLimit`, `activeDeadlineSeconds` and resource limits on the CronJob; temp-file-and-rename backup writes (apps/exchanger/app/routes.py:616); a restore runbook in the README (apps/exchanger/README.md:91), file apps/exchanger/k8s/backup-cronjob.yaml:11 - single-voice; the reviewed design sets them.

## Alice

[ALICE] 🟡 The rework added a module-level `from pathlib import Path` (apps/exchanger/tests/test_routes.py:9), which makes the three function-local copies of that import redundant (lines 359, 378 and 463). Delete the three local imports; behavior stays the same | File: apps/exchanger/tests/test_routes.py:359 | Task: 7
[ALICE] ⚪ The new Fixed bullet "startup after a failed backfill uses the configured number of days" describes a bug that never shipped. The released code cleared the checkpoint after a completed run with failures, so startup already used `AUTO_BACKFILL_DAYS`. Only this unreleased branch kept the failed run's length. Drop the bullet; the checkpoint bullet at line 20 already covers the change | File: apps/exchanger/CHANGELOG.md:23 | Task: 7
[ALICE] ⚪ R12 fails only on overages that predate this PRD. `Application.startup` is 55 lines (54 before the PRD, and the rework added one). The other two are `create_router` and `_backfill_source`, which are already settled. No change requested | File: apps/exchanger/app/main.py:203 | Task: general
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
R12: fail
R13: pass

## Blake

[BLAKE] 🟡 The nightly backup is skipped if any backfill or populate task runs at 02:30: `POST /api/backup` answers 409, and `OnFailure` with `backoffLimit: 3` gives up after about a minute of kubelet back-off. The 03:00 snapshot then carries a stale backup and nothing reports it. Hourly retries of a failing provider and long FCS runs make the overlap plausible (apps/exchanger/app/routes.py:709, apps/exchanger/app/main.py:29) | File: apps/exchanger/k8s/backup-cronjob.yaml:11 | Task: 2
[BLAKE] 🟡 Unrequested change: startup now ignores the stored `length` after a failed run. A failed manual `length=3650` backfill is re-run after a restart with `auto_backfill_days` (31). If that succeeds, the checkpoint is cleared and the rest of the range is never fetched. Manual runs have no in-memory retry, so this checkpoint was their only record | File: apps/exchanger/app/main.py:237 | Task: 4
[BLAKE] 🟡 Unrequested retention: every `POST /api/backup` deletes all but the newest 30 backups, by count only, with no minimum age. With the token unset (the current deployment), 30 calls from any in-cluster client evict all older backups. Nightly backups of an emptied or corrupted DB also rotate out the good ones within 30 days | File: apps/exchanger/app/routes.py:625 | Task: general
[BLAKE] ⚪ The checkpoint is shared per provider, so any later failure-free run over fewer symbols (manual `symbols=` run, or the favorites-only auto run) clears the checkpoint of a failed run. The "next run fetches all symbols again" rule then does not hold, and the failed symbols are forgotten | File: apps/exchanger/app/services/backfill.py:258 | Task: 4
[BLAKE] ⚪ The spec says the kept checkpoint points at the last symbol, but the code writes `last_symbol_idx: -1` once any symbol has failed. A full refetch still happens and the stored fields are unchanged | File: apps/exchanger/app/services/backfill.py:204 | Task: 4
[BLAKE] ⚪ The CHANGELOG "Fixed" bullet on startup using the failed run's length describes a fault that the earlier code did not have after a completed failed run: per the spec, it cleared the checkpoint. The fault only arises once this change keeps the checkpoint | File: apps/exchanger/CHANGELOG.md:23 | Task: 5
[BLAKE] ⚪ Options and behaviour beyond the spec: `--max-time 300`, `backoffLimit`, `activeDeadlineSeconds` and resource limits on the CronJob; temp-file-and-rename backup writes (apps/exchanger/app/routes.py:616); a restore runbook in the README (apps/exchanger/README.md:91) | File: apps/exchanger/k8s/backup-cronjob.yaml:11 | Task: general

B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: fail
B7: fail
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
- [BOB] 🟡 A killed process cannot execute `finally`. Its `.backup_*.tmp` files remain on the PVC indefinitely because retention ignores them. Remove abandoned application-owned temporary files at startup before accepting backup requests. Test that unrelated temporary files survive. | File: apps/exchanger/app/routes.py:617 | Task: 7
- [BOB] 🟡 Cleanup runs even after successful publication. An unlink failure can also replace the original write or publication exception. Clean up only on failure and preserve the original exception if cleanup fails. Add a combined failure test. | File: apps/exchanger/app/routes.py:622 | Task: 7
- [BOB] 🟡 The two-provider startup test treats CNB as resumable with one symbol and `last_symbol_idx=0`. The service rejects that resume index because it equals the symbol count. Give both providers at least two symbols so both parameter combinations represent valid resumptions. | File: apps/exchanger/tests/test_backfill_retry.py:177 | Task: 7
- [BOB] 🟡 The curl stub overwrites its argument log on each invocation. A script that sends the backup request twice can pass every argument assertion. Append each invocation to the log so the existing exact comparison detects duplicate requests. | File: tests/shell/exchanger_backup_cronjob.bats:11 | Task: 9

VERIFY:
- [BOB] ⚪ The new successful-backup test should also pass against the previous direct-write implementation, yet the replay lists only startup cases as passing. Replay `test_successful_backup_adds_only_one_readable_backup_file` against `a33119c3e4f4` with `app/static` present and inspect the first failure before crediting it as regression coverage. | File: apps/exchanger/tests/test_routes.py:432 | Task: 7

KNOWN:
- [BOB] 🟡 Six startup parameter cases pass against the previous revision. These preserve existing resume and no-checkpoint behavior required by Task 7. The failed-checkpoint cases distinguish the fix. | File: apps/exchanger/tests/test_backfill_retry.py:160 | Task: 7
- [BOB] ⚪ `Application.startup` now spans 55 lines. It already exceeded the limit before this rework, and restructuring startup exceeds the bounded checkpoint correction. | File: apps/exchanger/app/main.py:203 | Task: 7

R1: pass
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: fail
R11: pass
R12: fail
R13: pass
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 14 findings
Tests: 213 passed, 0 failed, 0 skipped (reused from last-verification.json at b496a5b)
