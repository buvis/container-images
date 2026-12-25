# Assumption ledger

## 1: Set TZ Europe/Prague on the exchanger deployment (PRD 00036)

- Tess: the next-run time is read from the scheduler's private `_scheduler.get_jobs()`; `next_run` is naive process-local time.
- Ivan: the exchanger image has timezone data for Europe/Prague (not checked in a built image).

## 2: Label the PVC and pod for Kopia snapshots, add the backup CronJob (PRD 00036)

- Ivan: the cluster's apply tooling picks up the new `backup-cronjob.yaml` from `apps/exchanger/k8s` without a separate registration.

## 3: Gate backfill, restore and backup with EXCHANGER_API_TOKEN (PRD 00036)

- Tess: the Bearer scheme match is case-sensitive; a non-ASCII token sent as UTF-8 bytes is accepted; an empty token behaves as unset.
- Ivan: the dashboard does not send the token (taken from the contract, frontend code not checked).

## 4: Keep the newest 30 backups, test recovery, document restore (PRD 00036)

- Tess: pruning is decided by file name; files with a valid name and dummy content count toward the 30.
- Ivan: 02:30 and 03:00 in the README mean the backup and the snapshot.

## 5: Keep the backfill checkpoint when a run has failures (PRD 00036)

- Tess: symbols are fetched one per `fetch_history` call, in the order of the requested list.

## 7: Atomic backup write, resume length, checkpoint helper (PRD 00036, rework)

- Tess: a failed backup returns 500; serialization stays `json.dump`; the rename goes through `os.replace` or `os.rename`.
- Ivan: the temporary file gets a random suffix (not `mkstemp`, which would make backups mode 0600).

## 8 and 9: Shared FCS fake; CronJob bats test (PRD 00036, rework)

- Ivan: the shared `mock_fcs_api` fixture is opt-in, not autouse.
- Ivan: the bats extractor assumes one `args:` entry written as a `- |` block.
