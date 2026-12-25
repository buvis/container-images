# Design: exchanger backfill timezone, off-volume backups, exposure guard

## Architecture fit

All work lands in `apps/exchanger`: the k8s manifests (`k8s/`), the config, route and service layers (`app/`), tests and docs. No schema change, no new dependency, no frontend change. The off-volume copy is owned by the cluster (buvis/clusters, Kyverno policy `snapshot-cronjob-controller`); this repo only opts in by labels and produces a consistent file to be copied. Owner of production operation: the repo owner (solo).

## Module placement

| Path | Change |
|---|---|
| `apps/exchanger/k8s/deployment.yaml` | edit: header comment, `TZ` env, pod labels, PVC labels |
| `apps/exchanger/k8s/backup-cronjob.yaml` | new |
| `apps/exchanger/app/config.py` | edit: `Settings.api_token` |
| `apps/exchanger/app/routes.py` | edit: token dependency on three routes, backup retention |
| `apps/exchanger/app/services/backfill.py` | edit: checkpoint handling, annotations |
| `apps/exchanger/app/main.py` | edit: conditional `mark_done` |
| `apps/exchanger/tests/test_auth.py` | new: token gate, retention, `main.py` mark_done path |
| `apps/exchanger/tests/test_scheduler_tz.py` | new |
| `apps/exchanger/tests/test_backfill_service.py` | edit: new tests only |
| `apps/exchanger/README.md`, `CHANGELOG.md`, `CLAUDE.md` | edit |

The "Nice to have" split of `database.py` into `migrations.py` is dropped.

## Interfaces & contracts

### Config

`Settings` gets `api_token: str = ""`. `load_settings()` sets `api_token=os.getenv("EXCHANGER_API_TOKEN", "")`. An empty string means unset. The value is not stripped or logged.

### Token gate (`routes.py`, inside `create_router`)

```python
def require_api_token(authorization: str | None = Header(None)) -> None:
    if not settings.api_token:
        return
    expected = f"Bearer {settings.api_token}".encode("utf-8")
    if authorization is None or not secrets.compare_digest(authorization.encode("latin-1"), expected):
        raise HTTPException(status_code=401, detail="Missing or invalid API token")
```

Bytes are compared because `compare_digest` raises `TypeError` on non-ASCII `str`. Applied as `dependencies=[Depends(require_api_token)]` on exactly `@router.post("/backfill")`, `@router.post("/restore")`, `@router.post("/backup")`. No `WWW-Authenticate` header: the app's exception handler (`main.py` `spa_fallback`) drops exception headers.

### Backup retention (`routes.py`)

Module constant `BACKUP_KEEP = 30`. In `backup()`, after the new file is written:

```python
ours = sorted(
    (f for f in backup_dir.glob("backup_*.json.gz") if _TIMESTAMP_PATTERN.match(_parse_backup_filename(f.name) or "")),
    reverse=True,
)
for old in ours[BACKUP_KEEP:]:
    old.unlink(missing_ok=True)
```

The names sort by timestamp. Only names the app itself writes are pruned; a renamed or hand-copied file stays. Manual and scheduled backups count alike. Rollback: revert the lines; a pruned file is recovered from a Kopia snapshot.

### Backfill (`services/backfill.py`)

`backfill` and `_backfill_source` are annotated `-> tuple[dict[str, int], list[str]]`; the docstring `Returns:` says `(symbol -> count, failed symbols)`. The no-symbols early return is `return {}, []`. The three in-loop `set_backfill_checkpoint` calls (after an exception, after an empty history, after success) all write:

```python
{"last_symbol_idx": -1 if failures else i - 1, "length": length}
```

So from the first failure on, the stored index stays `-1`, also when the process stops before the run ends. The end of `_backfill_source` becomes:

```python
if failures:
    logger.warning("backfill %s: %d failures: %s", provider, len(failures), failures)
else:
    self._db.clear_backfill_checkpoint(provider)
    self._db.commit()
```

The rewind is needed: without it the kept index is `len(list)-1`, and a later run with a longer list (a new favorite, or a full run after a failed subset run) resumes at the old length, skips the earlier symbols, succeeds, and marks the provider done. With `-1` the existing `0 < resume_idx` test gives `start_idx = 0`. The checkpoint keeps the two keys `last_symbol_idx` and `length`.

### `main.py` `start_backfill_if_idle.run`

```python
if not failures:
    self.backfill_service.mark_done(provider)
```

Status message and retry scheduling stay as they are.

### `k8s/deployment.yaml`

- Comment at the top: `# Never expose exchanger via Ingress unless EXCHANGER_API_TOKEN is set (in the exchanger-secrets Secret) or an auth layer sits in front.` followed by `# The token covers only POST /api/backfill, /api/restore and /api/backup.`
- Env: `- name: TZ` / `value: Europe/Prague`.
- Pod template labels add `app.kubernetes.io/name: exchanger`, `app.kubernetes.io/instance: exchanger`. `spec.selector` and the Service selector stay `app: exchanger`.
- PVC `metadata.labels`: `snapshot.home.arpa/enabled: "true"`, `app.kubernetes.io/name: exchanger`, `app.kubernetes.io/instance: exchanger`.

### `k8s/backup-cronjob.yaml`

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: exchanger-backup
spec:
  # 30 minutes before the cluster's 03:00 Kopia snapshot; same clock, so no timeZone
  schedule: "30 2 * * *"
  concurrencyPolicy: Forbid
  jobTemplate:
    spec:
      backoffLimit: 3
      activeDeadlineSeconds: 900
      template:
        spec:
          restartPolicy: OnFailure
          containers:
            - name: backup
              image: curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c
              command: ["/bin/sh", "-c"]
              args:
                - |
                  set -eu
                  set -- -fsS --max-time 300 -X POST
                  if [ -n "${EXCHANGER_API_TOKEN:-}" ]; then
                    set -- "$@" -H "Authorization: Bearer $EXCHANGER_API_TOKEN"
                  fi
                  exec curl "$@" http://exchanger:8000/api/backup
              envFrom:
                - secretRef:
                    name: exchanger-secrets
                    optional: true
              resources:
                requests:
                  memory: "16Mi"
                  cpu: "10m"
                limits:
                  memory: "64Mi"
                  cpu: "100m"
```

The Job pod template has no labels: an `app: exchanger` label would put it behind the Service, and the `app.kubernetes.io` pair would match the snapshot job's pod affinity. No volumes.

## Data flow

02:30 CronJob -> Service -> `POST /api/backup` (token when set) -> `db.export_all()` (locked snapshot) -> `/data/backups/backup_<ts>.json.gz` -> prune to 30. 03:00 cluster Kopia snapshot of the PVC -> NAS. Timestamps in file names are now Prague time.

Restore (README), after loss of the PVC: start exchanger on an empty volume (it creates a fresh database), copy only `backups/backup_<ts>.json.gz` from the Kopia snapshot into `/data/backups`, wait until `GET /api/task_status` shows no running task (startup population and backfill make restore answer 409), then `POST /api/restore?timestamp=<ts>` (with the header when the token is set). Do not copy the SQLite file: it may be mid-write. After the first deployment, the owner confirms once that a Kopia snapshot contains a backup file.

Backfill: failures -> checkpoint rewound and kept, no done timestamp -> `needs_backfill` true -> next run fetches all symbols.

## Reuse inventory

- `db.export_all()` and the `/api/backup`, `/api/restore` routes (`app/routes.py`): the whole backup/restore mechanism; only scheduled and pruned here.
- `_parse_backup_filename` / `_get_backup_dir` (`app/routes.py`): backup file conventions.
- `get/set/clear_backfill_checkpoint` (`app/database.py`): no database change needed.
- `tests/conftest.py` fixtures `temp_db`, `settings`; `RecordingScheduler` and `run_backfill_and_wait` pattern in `tests/test_backfill_retry.py`; mock source in `tests/test_backfill_service.py`.
- Auth helper: nothing found, greps tried: `compare_digest|HTTPBearer|Depends|authent` in `app/`. Use stdlib `secrets.compare_digest` and FastAPI `Header`.

## Alternatives considered

1. Smallest diff: `TZ`, labels, CronJob; keep the checkpoint by only guarding the `clear` call; no retention. Rejected: skips symbols after a list change, and daily files fill the database PVC.
2. Chosen: (1) plus a two-line checkpoint rewind and a three-line retention. The size buys a correct retry and a bounded volume.
3. CronJob that mounts the PVC and copies to NFS itself. Rejected: the cluster already has the snapshot convention, and RWO would pin the job to the node.

For auth, `HTTPBearer` was rejected: its status codes and case-insensitive scheme do not give the exact-match rule.

## Risks & edge cases

- Outside cluster-home the labels do nothing and backups stay on the PVC; the README says so.
- A backfill or symbol task running at 02:30 makes `/api/backup` refuse; the Job retries 3 times, then fails visibly as a failed Job. A failed night leaves the previous day's file in the snapshot.
- With the token set, the dashboard backfill, backup and restore buttons get 401 (stated in README).
- A symbol that always fails keeps the provider "not done", so each startup and slot refetches it. Intended by the PRD.
- A source that swallows its own errors and returns no data is not counted as a failure. Unchanged.
- Retention deletes the 31st-newest file. In steady state 30 nightly snapshots precede the first deletion; only a volume that already holds 30 or more manual backups is pruned before its first snapshot. Accepted.
- Accepted limitation: the checkpoint is per provider and holds no symbol list (PRD), so a later successful run over a smaller set clears the pending retry of a failed larger run. This applies to manual runs, and to a pending in-memory retry that holds an older, shorter list than a newer failed run (favorites changed in between); the next slot refetches the current list over `AUTO_BACKFILL_DAYS`. The PRD keeps the retry unchanged.
- The token reaches both containers as a Secret-backed env var and is visible in the curl process arguments inside the single-container Job pod. The PRD fixes this wiring; nothing is stored in a manifest.
- A token added to the Secret takes effect only after a pod restart. README: add the token, restart, confirm a 401, only then expose.
- `TZ` needs tzdata in the image; the official `python:*-slim` images install it.
- Likely next changes: a token field in the dashboard (the header contract allows it); Ingress with an auth proxy (nothing blocks it); more backup retention control (turn the constant into a setting).

## Test strategy outline

- `tests/test_auth.py`: each of the three routes: 401 with token set and header missing or wrong (including a non-ASCII header value); not 401 with the right header; not 401 with token unset. `POST /favorites` not 401 with token set. Backup with 30 older files leaves 30, the newest included, and a non-matching `backup_x.json.gz` stays. Recovery round trip: back up one database, restore the file through the route into an empty database, compare symbols, rates and favorites. `main.py` path: `get_backfill_done_at` stays `None` after failures, set after success.
- `tests/test_backfill_service.py`: two symbols, second fails: checkpoint not `None`, `needs_backfill` true, healthy second run fetches both and clears. Failed one-symbol subset then full run fetches all symbols. First symbol fails and `on_progress` raises before a later symbol: a healthy second run fetches all symbols. Provider with no symbols returns `({}, [])`. `test_checkpoint_saved_and_cleared` unchanged.
- `tests/test_scheduler_tz.py`: set `TZ=Europe/Prague` with `time.tzset()` (restored after), assert the next run of a 16:30 slot is 16:30 local and 14:30 or 15:30 UTC. Pins library behavior; passes on old code.
- Manifests: the `yamllint` and `rg` checks in the PRD.
- `uv run --extra dev pytest -q`.

## Review log

dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 6, question 2

- non-blocker: `startup` passes a kept checkpoint's `length` (possibly a manual run's 1 or 3650) to the auto-backfill.
- non-blocker: a provider with no symbols now ends "done" with 0 rows instead of error plus retry; `needs_population` still repopulates at the next slot.
- non-blocker: the backup file is not written atomically; a kill mid-write leaves a truncated file that is listed, snapshotted and counted.
- non-blocker: exchanger is not deployed from the local buvis/clusters checkout; the off-volume copy starts only once the labelled PVC is applied to cluster-home.
- non-blocker: a non-ASCII header test must send bytes (`"Bearer \u00e9".encode()`); httpx rejects the `str`.
- non-blocker: `mark_done` tests fit `tests/test_backfill_retry.py` (local fixtures), the retention test fits `TestBackupRestoreEndpoints` in `tests/test_routes.py`.
- question: 02:30 and 03:00 are the cluster clock, not the pod's `TZ`.
- question: a token with a trailing newline fails closed; README should say no surrounding whitespace.

dispatch 2 (codex): cardinal-sin 3, blocker 1, non-blocker 3, question 0

- Disposition, cardinal "plaintext env": rejected; the value comes from a Kubernetes Secret (`envFrom`), the PRD mandates this wiring; stated in Risks.
- Disposition, cardinal "untested recovery": fixed by the round-trip test and the JSON-only restore steps.
- Disposition, cardinal "no rollback for pruning": rollback stated, pruning limited to app-written names, first-prune case accepted in Risks.
- Disposition, blocker "subset run clears pending retry": PRD limits the checkpoint to two keys with no symbol list; recorded as an accepted limitation in Risks.
- non-blocker: a done timestamp from an earlier success survives a later failed run; `needs_backfill` is still true through the checkpoint.
- non-blocker: token activation needs a pod restart (now in Risks, README).
- non-blocker: 401 without `WWW-Authenticate`.
- codex could not read the repo (sandbox); it reviewed PRD and design only.

dispatch 3 (codex): cardinal-sin 3, blocker 1, non-blocker 0, question 0

- Disposition, "Secret env is plaintext": rejected. The rule targets secrets written into config or manifests; this is a Kubernetes Secret injected at run time, as `PROVIDER_FCS_API_KEY` already is in `k8s/deployment.yaml`, and the PRD acceptance mandates this exact wiring.
- Disposition, "pruning can delete unsnapshotted files": rejected. Loss needs 30 newer backups to exist, each a full export that supersedes the pruned one; no prune is possible before that. Removing retention would fill the database volume.
- Disposition, "recovery untested": the 409 part is fixed in the restore steps; the code path is covered by the round-trip test. A live Kopia drill needs the cluster and is a post-deploy owner step, not a design defect.
- Disposition, "retry can clear a newer failure": rejected as a blocker. PRD fixes the checkpoint to two keys and keeps the in-memory retry unchanged; the loss is bounded by the next slot's refetch. Recorded in Risks.
