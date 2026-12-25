---
prd: docs/dev/project-management/prds/wip/00036-exchanger-backfill-timezone-and-backups-v1.md
review: 1
date: 2026-12-25
head_sha: a33119c3e4f46ff8b7145b9cbf093e35d9366a5b
codex_thread_id: 01a2aeeb-65ce-7150-9ea0-274a22d5b3cd
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: 8ff07ec8
  carl: 09486648
---

# Review: 00036-exchanger-backfill-timezone-and-backups-v1

Diff range: `38a8dcc8804c878a3146d3afb5ae88c88a9754ed..a33119c3e4f46ff8b7145b9cbf093e35d9366a5b`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: full, 6 completed tasks. Context pack: ok.

Consolidation: script output (35 rows), then hand-corrected to 29. Paraphrases of one defect were joined: backup write (R1), README claim (R3), CronJob script test (R4), checkpoint writes (R5), fixture delay (R6), retention (R10), function size (R24). R3 is split from Blake's retention finding, because it is a separate point. R9 is Alice's README finding, restated as the data-loss path below it. Some rows are shortened; the full text is in each reviewer's section.

Fail-first replay: the tool ran it, but the ignored `app/static` directory was missing in the base worktree, so every test that builds the app failed there for the wrong reason. It was run again by hand with that directory present: in `test_auth.py` and `test_routes.py`, 41 failed and 47 passed. The 41 are 40 auth-gate cases and the retention test. The checkpoint, no-symbols and mark_done tests also fail on the old code.

Verification-check queue: none. `yamllint -c .github/yamllint.config.yaml apps/exchanger/k8s` ran in this session and exited 0.

Not verified: R1, R2, R8 and R9 were read from the code, not reproduced. The Kopia snapshot needs the cluster.

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟠 | The backup is written straight to its final name. A full disk or a killed pod leaves a truncated `backup_<ts>.json.gz` that is listed, can be snapshotted by Kopia, counts toward the 30 kept (so it later evicts a good one), and makes restore answer a bare 500. Write to a temporary file in the same directory whose name does not match `backup_*.json.gz`, publish it with an atomic rename after gzip closes, and remove it on error. Test an interrupted write: no `backup_*.json.gz` appears, nothing is pruned, no temporary file stays. | apps/exchanger/app/routes.py:615 | 4 | BLAKE, BOB |
| R2 | [2/3] | 🟡 | A failed run now keeps its checkpoint, so startup reuses that run's `length`. After a failed manual backfill with length=3650, each restart refetches 3650 days until one run succeeds; with length=1, the restart fetches one day and then marks the provider done. A `-1` checkpoint has nothing to resume, so use the checkpoint `length` only when `last_symbol_idx >= 0`, else `auto_backfill_days`, and add a test of both cases. | apps/exchanger/app/main.py:237 | 5 | ALICE, BLAKE |
| R3 | [2/3] | 🟡 | The README says a pruned file can be recovered from a Kopia snapshot. That is false for a file pruned before its first snapshot, and outside the cluster that runs the snapshot policy. Qualify the sentence. | apps/exchanger/README.md:85 | 4 | BLAKE, BOB |
| R4 | [2/3] | 🟡 | The CronJob script has no automated test. Its conditional `Authorization` header is new shell behavior, and if it breaks, every nightly backup gets 401 once the token is set. Add a bats test under `tests/shell/` that takes the script from the manifest and runs it with a recording stub `curl`, with the token unset, empty and set, and asserts the exact POST URL and header arguments. | apps/exchanger/k8s/backup-cronjob.yaml:24 | 2 | ALICE, BOB |
| R5 | [2/3] | 🟡 | The same checkpoint write and commit is repeated three times, and in the exception branch the `else i - 1` arm is unreachable because `failures` was just appended to. Replace all three with one local helper that holds the expression and the commit; behavior stays the same. | apps/exchanger/app/services/backfill.py:233 | 5 | ALICE, BOB |
| R6 | [2/3] | 🟡 | `start_app` sleeps 0.5 s on every application start although no startup task runs in that fixture. Remove the fixed delay, and use an explicit readiness condition only if one is needed. | apps/exchanger/tests/test_auth.py:103 | 3 | ALICE, BOB |
| R7 | [2/3] | 🟡 | `MockFcsApi` duplicates the fake in `test_routes.py`. Move one copy to `conftest.py` and use it from both files. | apps/exchanger/tests/test_auth.py:62 | 3 | ALICE, BOB |
| R8 | [1/3] | 🟠 | FCS network and API errors never count as failures. The client returns a code-0 dict on a request error and `_fetch_symbol_history` just breaks, so `failures` stays empty. An FCS outage clears the checkpoint, marks the provider done and schedules no retry. | apps/exchanger/app/sources/fcs.py:129 | general | BLAKE |
| R9 | [1/3] | 🟠 | `populate_symbols` can delete data. A non-200 FCS reply gives a short or empty symbol list, and the database then deletes every missing symbol with its rates and favorites. The scheduled symbol refresh takes the same path, and the README exposure steps leave this route open. Reported as medium; raised to high in consolidation after the code was read. | apps/exchanger/app/database.py:600 | general | ALICE |
| R10 | [2/3] | 🟠 | Retention is not in the PRD: each `POST /api/backup` deletes all but the newest 30 backups. The first scheduled run can prune old files before the first snapshot, and with the token unset 30 open calls replace the whole history. | apps/exchanger/app/routes.py:618 | 4 | ALICE, BLAKE |
| R11 | [1/3] | 🟡 | The nightly backup answers 409 while a populate or backfill task runs, and three retries with back-off end after about 70 s, so `activeDeadlineSeconds: 900` is never reached and the 03:00 snapshot has no fresh backup. | apps/exchanger/k8s/backup-cronjob.yaml:11 | 2 | BLAKE |
| R12 | [1/3] | 🟡 | Timestamps with a resolution of one second let two backups overwrite each other, also in the repeated autumn hour. | apps/exchanger/app/routes.py:609 | 4 | BOB |
| R13 | [1/3] | 🟡 | Retention counts a matching directory and can then raise `IsADirectoryError`. Filter regular files. | apps/exchanger/app/routes.py:619 | 4 | BOB |
| R14 | [1/3] | 🟡 | The recovery steps assume that `/data/backups` exists on a fresh volume, but the application creates it lazily. Add a step that creates it. | apps/exchanger/README.md:94 | 4 | BOB |
| R15 | [1/3] | 🟡 | The recovery test compares two snapshots but does not assert that the original holds every seeded symbol, rate and favorite. | apps/exchanger/tests/test_routes.py:360 | 4 | BOB |
| R16 | [1/3] | 🟡 | The missing-header and wrong-header tests repeat the loop that `assert_all_gated` already holds. | apps/exchanger/tests/test_auth.py:158 | 3 | BOB |
| R17 | [1/3] | 🟡 | No automated test binds the manifest values: the container TZ, the snapshot labels and the schedule. | apps/exchanger/tests/test_scheduler_tz.py:47 | general | BOB |
| R18 | [1/3] | 🟡 | `test_no_slots_means_no_next_run` and `test_out_of_range_slot_is_rejected` pin nothing in this change. Delete both. | apps/exchanger/tests/test_scheduler_tz.py:73 | 1 | ALICE |
| R19 | [1/3] | 🟡 | All 4 scheduler tests pass against the pre-change code. | apps/exchanger/tests/test_scheduler_tz.py:47 | 1 | BOB, mech-check |
| R20 | [1/3] | 🟡 | `test_run_without_failures_is_marked_done_for_its_provider_only` passes against the pre-change code. | apps/exchanger/tests/test_backfill_retry.py:85 | 5 | BOB, mech-check |
| R21 | [2/3] | 🟡 | `test_settings` has no assertion. | apps/exchanger/tests/test_routes.py:17 | general | ALICE, BOB, mech-check |
| R22 | [1/3] | 🟡 | A successful smaller backfill can clear the pending retry of a larger symbol set. | apps/exchanger/app/services/backfill.py:256 | 5 | BOB |
| R23 | [1/3] | 🟡 | Startup skips a provider with a pending checkpoint when another provider needs symbol population. | apps/exchanger/app/main.py:220 | 5 | BOB |
| R24 | [2/3] | 🟡 | `create_router` (640 lines) and `_backfill_source` (132 lines) are over the 50-line limit. | apps/exchanger/app/routes.py:70 | general | ALICE, BOB |
| R25 | [1/3] | ⚪ | The comment `# TZ: Europe/Prague - ...` repeats the two env lines below it. | apps/exchanger/k8s/deployment.yaml:31 | 1 | ALICE |
| R26 | [1/3] | ⚪ | The fail-first replay overstates failures for the tests that build the app, because the ignored `app/static` directory is missing in the base worktree. | N/A | general | ALICE |
| R27 | [1/3] | ⚪ | The CronJob has options that the PRD did not ask for: `backoffLimit`, `activeDeadlineSeconds`, `--max-time 300` and resource limits. | apps/exchanger/k8s/backup-cronjob.yaml:11 | 2 | BLAKE |
| R28 | [1/3] | ⚪ | Manifest lint cannot be verified by reading. | apps/exchanger/k8s/backup-cronjob.yaml:1 | 2 | BOB |
| R29 | [1/3] | ⚪ | The off-volume copy depends on the external Kyverno policy. After the deployment, confirm that the snapshot job succeeds, and check one nightly archive from Kopia with `gzip -t`. | apps/exchanger/k8s/deployment.yaml:80 | 2 | BOB |

## Alice

[ALICE] 🟡 The documented path "set the token, then add the Ingress" leaves `POST /api/populate_symbols` open, and that route can delete data: a non-200 FCS reply gives a short or empty list (apps/exchanger/app/sources/fcs.py:238), and `populate_symbols` then deletes the missing symbols with their rates and favorites (apps/exchanger/app/database.py:600). The PRD's reason for leaving it open ("cannot restore or overwrite rate data") misses deletion. Keep the gate as specified, but state in the README that the token alone does not make public exposure safe and that an auth layer is needed for this route | File: apps/exchanger/README.md:60 | Task: 3
[ALICE] 🟡 A failed run now keeps its checkpoint, so startup reuses that run's `length`. After a failed manual backfill with length=3650, each restart refetches 3650 days until one run succeeds. With length=1, the restart fetches one day, then marks the provider done. A `-1` checkpoint has nothing to resume, so use `checkpoint["length"]` only when `last_symbol_idx >= 0`, else `auto_backfill_days`, and add a test | File: apps/exchanger/app/main.py:237 | Task: 5
[ALICE] 🟡 The new CronJob script has no automated test. Its conditional `Authorization` header is new shell behavior, and if it breaks, every nightly backup gets 401 once the token is set. Add a test that runs the script with a stub `curl`, with the token set and unset (the `tests/shell/` bats harness runs in CI) | File: apps/exchanger/k8s/backup-cronjob.yaml:24 | Task: 2
[ALICE] 🟡 `test_no_slots_means_no_next_run` schedules nothing and asserts an empty job list, so it pins nothing in this change. `test_out_of_range_slot_is_rejected` checks only the `schedule` library's input validation, which the PRD does not ask for. Delete both | File: apps/exchanger/tests/test_scheduler_tz.py:73 | Task: 1
[ALICE] 🟡 The same checkpoint write and commit is repeated three times (lines 233, 240, 247), and at line 233 the `else i - 1` branch is unreachable because `failures` was just appended to. Replace all three with one local `save_checkpoint(i)` that holds the expression and the commit | File: apps/exchanger/app/services/backfill.py:233 | Task: 5
[ALICE] ⚪ Functions this diff edits are over the 50-line limit: `_backfill_source` (132 lines) and `create_router` (640 lines, apps/exchanger/app/routes.py:70). Both were over it before this change | File: apps/exchanger/app/services/backfill.py:128 | Task: general
[ALICE] ⚪ Retention is not in the PRD (it comes from the design). On a volume that already holds 30 or more backups, the first backup after deploy deletes the oldest ones before any Kopia snapshot exists. The design records this as accepted; report it to the owner, no code change needed | File: apps/exchanger/app/routes.py:618 | Task: 4
[ALICE] ⚪ The comment `# TZ: Europe/Prague - ...` repeats the two env lines below it, apparently to satisfy a grep for that literal string. Keep only the reason ("backfill slots fire at local time") | File: apps/exchanger/k8s/deployment.yaml:31 | Task: 1
[ALICE] ⚪ `start_app` sleeps 0.5 s on every start, but with `SYMBOLS=""` and a fresh database no startup task runs. Remove the sleep to save about 0.5 s on each of the many parametrized cases | File: apps/exchanger/tests/test_auth.py:103 | Task: 3
[ALICE] ⚪ `MockFcsApi` duplicates the mock in apps/exchanger/tests/test_routes.py:39. Move one copy to `conftest.py` | File: apps/exchanger/tests/test_auth.py:62 | Task: 3
[ALICE] ⚪ Mechanical line "test_settings has no assertion" is a false positive: it is a `@pytest.fixture`, not a test. No change needed | File: apps/exchanger/tests/test_routes.py:17 | Task: general
[ALICE] ⚪ The fail-first replay block overstates failures for tests that build the app. `test_backup_prunes_nothing_when_total_is_30` must pass on the old code but is not listed as passing. The likely cause is that the gitignored `app/static` directory is missing in the base worktree, so `create_app` fails there. Do not use the replay as proof of the PRD clause "auth-gate tests fail against the old code"; reading the old code shows they should fail, but I did not run them | File: N/A | Task: general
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

[BLAKE] 🟠 Unrequested retention: every POST /api/backup unlinks all but the newest 30 backups. The first 02:30 run can delete existing backups before the first 03:00 snapshot captures them, and outside the Kyverno cluster nothing keeps a copy, so the README claim "A pruned file can be recovered from a Kopia snapshot" is false there. With the token unset, 30 unauthenticated calls now wipe the whole backup history. See also apps/exchanger/README.md:85 | File: apps/exchanger/app/routes.py:618 | Task: 2
[BLAKE] 🟠 FCS network and API errors never count as failures. The client returns a code-0 dict on request errors and the source just breaks, so `failures` stays empty. An FCS outage therefore clears the checkpoint (even one kept from an earlier failed run), calls mark_done and schedules no retry, contrary to "a run with failures leaves the checkpoint and no done timestamp" | File: apps/exchanger/app/sources/fcs.py:129 | Task: 4
[BLAKE] 🟡 The nightly backup is easily lost. POST /api/backup answers 409 while any populate or backfill task runs, and `backoffLimit: 3` with OnFailure gives up after roughly 70 s of back-off (10/20/40 s), so `activeDeadlineSeconds: 900` is never used. A long or hourly-retried backfill at 02:30 means the 03:00 snapshot carries no fresh backup, and nothing reports it beyond a failed Job | File: apps/exchanger/k8s/backup-cronjob.yaml:11 | Task: 2
[BLAKE] 🟡 The backup is written straight to its final name with no temp file and rename and no cleanup on error. A full disk or killed pod leaves a truncated `backup_<ts>.json.gz` that is listed, can be snapshotted, counts toward the 30 kept (evicting a good one later), and makes restore answer a bare 500 | File: apps/exchanger/app/routes.py:615 | Task: 2
[BLAKE] 🟡 A checkpoint now survives a failed run, and startup reuses its `length` for the automatic backfill. One failed manual backfill with length=3650 makes each restart fetch 10 years for all configured symbols until a run has no failures, which also blocks backups with 409 | File: apps/exchanger/app/main.py:237 | Task: 4
[BLAKE] ⚪ Options the PRD did not ask for in the CronJob and its curl call: `backoffLimit`, `activeDeadlineSeconds`, `--max-time 300` and resource requests and limits | File: apps/exchanger/k8s/backup-cronjob.yaml:11 | Task: 2

B1: fail
B2: pass
B3: pass
B4: pass
B5: fail
B6: fail
B7: fail
B8: pass
B9: pass
B10: pass
B11: pass
B12: fail
B13: pass
B14: fail
B15: pass
B16: pass
B17: pass
B18: pass
B19: pass

## Bob

FIX:
- [BOB] 🟠 Backup writes directly to the final filename. An interrupted write leaves a corrupt archive that retention counts and Kopia snapshots. Write to a temporary file in the same directory and publish it atomically after gzip closes. Test interrupted writes. | File: apps/exchanger/app/routes.py:615 | Task: 4
- [BOB] 🟡 Second-resolution local timestamps allow two backups to overwrite each other, including during Prague’s repeated autumn hour. Prevent replacement of an existing archive and test two requests with the same timestamp. | File: apps/exchanger/app/routes.py:609 | Task: 4
- [BOB] 🟡 Retention counts matching directories and can delete a valid backup or raise `IsADirectoryError`. Filter regular files before sorting and test a matching directory. | File: apps/exchanger/app/routes.py:619 | Task: 4
- [BOB] 🟡 Recovery instructions assume `/data/backups` exists on a fresh volume. The application creates it lazily, and the recovery test creates it explicitly. Add a directory creation step before copying the archive. | File: apps/exchanger/README.md:94 | Task: 4
- [BOB] 🟡 The README promises recovery of pruned files from Kopia, although manual backups can be pruned before their first snapshot. Qualify recovery by snapshot availability. | File: apps/exchanger/README.md:85 | Task: 4
- [BOB] 🟡 The recovery test compares two snapshots without asserting that the original contains every intended rate. Assert the seeded symbols, rates and favorites before backup so missing seed data cannot weaken the test. | File: apps/exchanger/tests/test_routes.py:360 | Task: 4
- [BOB] 🟡 Three branches duplicate checkpoint persistence. The exception branch also tests `failures` immediately after appending to it. Consolidate checkpoint persistence into one common operation after processing each symbol. | File: apps/exchanger/app/services/backfill.py:233 | Task: 5
- [BOB] 🟡 The auth fixture sleeps for half a second on every application start despite disabling startup backfill. Remove the fixed delay and use an explicit readiness condition if needed. | File: apps/exchanger/tests/test_auth.py:103 | Task: 3
- [BOB] 🟡 The auth suite duplicates `MockFcsApi` from the route tests. Move the shared fake into `conftest.py` and reuse it. | File: apps/exchanger/tests/test_auth.py:62 | Task: 3
- [BOB] 🟡 Missing-header and wrong-header tests repeat the gated-request loop already implemented by `assert_all_gated`. Reuse that helper and assert the status directly with request context as the assertion message. | File: apps/exchanger/tests/test_auth.py:158 | Task: 3
- [BOB] 🟡 No automated test binds the deployment timezone or CronJob configuration to the intended behavior. Add manifest assertions for the container TZ, snapshot labels, schedule and optional token wiring. | File: apps/exchanger/tests/test_scheduler_tz.py:47 | Task: general

VERIFY:
- [BOB] ⚪ Cannot statically verify manifest lint. Run `yamllint -c .github/yamllint.config.yaml apps/exchanger/k8s`. | File: apps/exchanger/k8s/backup-cronjob.yaml:1 | Task: 2
- [BOB] ⚪ The CronJob has no execution test. Run its shell block against a recording curl substitute with the token unset, empty and populated. Assert the exact POST URL and conditional header arguments. | File: apps/exchanger/k8s/backup-cronjob.yaml:22 | Task: 2
- [BOB] ⚪ Off-volume recovery depends on the external Kyverno policy. After deployment, confirm the generated snapshot job succeeds and extract the corresponding nightly JSON archive from Kopia. Validate it with `gzip -t`. | File: apps/exchanger/k8s/deployment.yaml:80 | Task: 2

KNOWN:
- [BOB] 🟡 Mechanical analysis flags `test_settings` as assertion-free. It is an existing pytest fixture that supplies settings, so adding a test assertion there falls outside this change. | File: apps/exchanger/tests/test_routes.py:17 | Task: general
- [BOB] 🟡 All four scheduler tests pass against the base revision. The PRD explicitly requires a library behavior test that passes before the deployment change. | File: apps/exchanger/tests/test_scheduler_tz.py:47 | Task: 1
- [BOB] 🟡 `test_run_without_failures_is_marked_done_for_its_provider_only` passes against the base revision. It protects existing success behavior while the separate failure tests cover the regression. | File: apps/exchanger/tests/test_backfill_retry.py:85 | Task: 5
- [BOB] 🟡 A successful smaller backfill can clear a pending retry for a larger symbol set. The design accepts this limitation because the PRD restricts checkpoint storage to two fields. | File: apps/exchanger/app/services/backfill.py:256 | Task: 5
- [BOB] 🟡 Startup skips providers with pending checkpoints when another provider needs population. This predates the change, and the PRD preserves startup and retry orchestration. | File: apps/exchanger/app/main.py:220 | Task: 5
- [BOB] 🟡 Existing functions exceed the size limit, including `create_router` at 640 lines and `_backfill_source` at 132 lines. Splitting these existing functions broadly exceeds this PRD’s scope. | File: apps/exchanger/app/routes.py:70 | Task: general

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: fail
R10: pass
R11: pass
R12: fail
R13: pass
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 29 findings
Tests: 192 passed, 0 failed, 0 skipped (suite run this cycle)
