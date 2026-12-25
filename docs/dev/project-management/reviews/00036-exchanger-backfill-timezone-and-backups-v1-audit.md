# Decision Audit Log: 00036-exchanger-backfill-timezone-and-backups-v1

PRD: `00036-exchanger-backfill-timezone-and-backups-v1.md`
Started: 2026-12-25T21:04:38Z
Completed: 2026-12-25T21:04:38Z
Autonomous: 11  |  Deferred: 3  |  Doubts: 0

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: 00036 design choices and review dispositions

**Choice**: checkpoint rewound to -1 from the first failure; keep newest 30 backups; Secret-env and retry-scope findings rejected; database.py split dropped

**Rationale**: PRD fixes the Secret wiring and two-key checkpoint; unbounded backups would fill the DB volume; reasons in the design Review log

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: 00036 task 3 style gate: create_router 632 lines, get_chain_rate, manual_backfill, restore over 50 lines

**Choice**: no style-fix dispatch; recorded style_gate failed

**Rationale**: all four were over the limit before this task; the design places the token gate inside create_router; splitting the router is outside PRD scope

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: The backup is written straight to its final name. A full disk or a killed pod leaves a truncated `backup_<ts>.json.gz` that is listed, can be snapshotted by Kopia, counts toward the 30 kept (so it later evicts a good one), and makes restore answer a bare 500. Write to a temporary file in the same directory whose name does not match `backup_*.json.gz`, publish it with an atomic rename after gzip closes, and remove it on error. Test an interrupted write: no `backup_*.json.gz` appears, nothing is pruned, no temporary file stays.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: A failed run now keeps its checkpoint, so startup reuses that run's `length`. After a failed manual backfill with length=3650, each restart refetches 3650 days until one run succeeds; with length=1, the restart fetches one day and then marks the provider done. A `-1` checkpoint has nothing to resume, so use the checkpoint `length` only when `last_symbol_idx >= 0`, else `auto_backfill_days`, and add a test of both cases.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: The README says a pruned file can be recovered from a Kopia snapshot. That is false for a file pruned before its first snapshot, and outside the cluster that runs the snapshot policy. Qualify the sentence.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: The CronJob script has no automated test. Its conditional `Authorization` header is new shell behavior, and if it breaks, every nightly backup gets 401 once the token is set. Add a bats test under `tests/shell/` that takes the script from the manifest and runs it with a recording stub `curl`, with the token unset, empty and set, and asserts the exact POST URL and header arguments.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: The same checkpoint write and commit is repeated three times, and in the exception branch the `else i - 1` arm is unreachable because `failures` was just appended to. Replace all three with one local helper that holds the expression and the commit; behavior stays the same.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: `start_app` sleeps 0.5 s on every application start although no startup task runs in that fixture. Remove the fixed delay, and use an explicit readiness condition only if one is needed.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: `MockFcsApi` duplicates the fake in `test_routes.py`. Move one copy to `conftest.py` and use it from both files.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: 00036 cycle 1: backup retention is not in the PRD (R10, high, Blake)

**Choice**: kept retention at 30; only the wrong README recovery claim is reworked (R3)

**Rationale**: the reviewed design settled it: unlimited daily files would fill the database volume; Alice asks for no code change

### [autonomous] 2026-12-25T21:04:38Z

**Decision**: The new Fixed bullet "startup after a failed backfill uses the configured number of days" describes a bug that never shipped. The released code cleared the checkpoint after a completed run with failures, so startup already used `AUTO_BACKFILL_DAYS`. Only this unreleased branch kept the failed run's length. Drop the bullet; the checkpoint bullet at line 20 already covers the change

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [deferred] 2026-12-25T21:04:38Z

**Decision**: FCS network and API errors never count as failures. The client returns a code-0 dict on a request error and `_fetch_symbol_history` just breaks, so `failures` stays empty. An FCS outage clears the checkpoint, marks the provider done and schedules no retry.

**Choice**: deferred

**Rationale**: deferred by review-close

### [deferred] 2026-12-25T21:04:38Z

**Decision**: `populate_symbols` can delete data. A non-200 FCS reply gives a short or empty symbol list, and the database then deletes every missing symbol with its rates and favorites. The scheduled symbol refresh takes the same path, and the README exposure steps leave this route open. Reported as medium; raised to high in consolidation after the code was read.

**Choice**: deferred

**Rationale**: deferred by review-close

### [deferred] 2026-12-25T21:04:38Z

**Decision**: The off-volume copy depends on the external Kyverno policy. After the deployment, confirm that the snapshot job succeeds, and check one nightly archive from Kopia with `gzip -t`.

**Choice**: deferred

**Rationale**: deferred by review-close
