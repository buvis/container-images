# Exchanger: backfill timezone, off-volume backups, exposure guard

## Problem

The exchanger rate-proxy has three operational-safety gaps confirmed in source:

1. **Backfill runs in container-local time (UTC), not the intended local time.** No `TZ` env is set anywhere in `apps/exchanger/k8s/`, and the scheduler uses the `schedule` library's `every().day.at(time_str)` (`app/scheduler.py`), which fires in the process's local time. In a stock k8s container that is **UTC**. So a configured "16:30" fires at 16:30 UTC, ~2h off from Prague; since CNB publishes rates ~14:30 CET, slot semantics matter and backfills land at the wrong time.
2. **Backups sit on the same PVC as the database.** `apps/exchanger/app/config.py:40` defaults `backup_dir` to `<db_parent>/backups`, i.e. `/data/backups`, the same PVC as `exchanger.db`. Backups are manual-endpoint-only (`POST /api/backup`, `routes.py`), never scheduled and never copied off-volume. A PVC loss destroys the DB and every backup together — there is effectively no backup.
3. **Mutating endpoints have no auth/rate-limit.** `POST /backfill`, `/restore`, `/backup` (`apps/exchanger/app/routes.py:348,591,617`) are unauthenticated. This is mitigated **today** (ClusterIP Service only, no Ingress in the repo), but any future exposure is instant data-restore-as-a-service.

Two low-severity correctness bugs live in the same area and are cheap to fix alongside. First, on a partial backfill failure `mark_done()` still runs (`apps/exchanger/app/main.py:103`) and `_backfill_source` still clears the checkpoint (`apps/exchanger/app/services/backfill.py:253`), so the run counts as complete. The only retry is the in-memory one at `apps/exchanger/app/main.py:107` (`retry_on_failure`); a restart loses it, and then nothing shows that symbols are missing. Second, `BackfillService.backfill` is annotated `-> dict[str, int]` but returns a `(results, failures)` tuple (`apps/exchanger/app/services/backfill.py:86-92`). `_backfill_source` (`apps/exchanger/app/services/backfill.py:128-135`) has the same wrong annotation, and its early `return {}` (`apps/exchanger/app/services/backfill.py:156-158`) breaks the tuple unpack of its callers.

## Solution

Set `TZ: Europe/Prague` on the deployment so slot times mean what the user configured. Back up off the DB volume with the cluster's existing convention. In cluster-home (buvis/clusters repo, `cluster-home/operations/kube-tools/kyverno/policies/create-backup-jobs.yaml`), the Kyverno ClusterPolicy `snapshot-cronjob-controller` generates a daily Kopia snapshot CronJob (`0 3 * * *`) for every PVC labelled `snapshot.home.arpa/enabled: "true"` that also carries `app.kubernetes.io/name` and `app.kubernetes.io/instance`; the snapshot goes to a Kopia repository on the NAS over NFS, off the PVC. Label the `exchanger-data` PVC for it, and give the pod the same two `app.kubernetes.io` labels, because the snapshot job's pod affinity needs a running pod with them. Add a CronJob `exchanger-backup` that calls `POST /api/backup` 30 minutes before the snapshot, so each nightly snapshot carries a fresh, consistent JSON backup in `/data/backups`. This assumes exchanger runs in cluster-home, where the policy lives; elsewhere the labels do nothing. Document, in the manifests and README, that the mutating endpoints must never be exposed via Ingress without an auth layer, and add a static bearer-token check: when `EXCHANGER_API_TOKEN` is set, the mutating routes require the header `Authorization: Bearer <token>`. The exchanger code has no auth today, and no client sends this header: the dashboard calls `/backfill`, `/backup` and `/restore` through `fetchJson` without one (`apps/exchanger/frontend/src/lib/api.ts:213`, `:229`, `:235`), so with the token set those buttons get 401; the current deployment leaves the token unset. Fix the two correctness bugs while in the file.

## Requirements

### Must have
- The deployment sets `TZ: Europe/Prague` so backfill slots fire at local time; a unit test pins that `schedule` sees that zone.
- Backups leave the DB PVC on a schedule: the `exchanger-data` PVC carries the labels of the cluster's Kopia snapshot convention (snapshot daily at `0 3 * * *` to the NAS), and the CronJob `exchanger-backup` calls `POST /api/backup` daily at `30 2 * * *` on the same clock.
- The mutating endpoints reject a call without the header `Authorization: Bearer <token>` (exact token match) when `EXCHANGER_API_TOKEN` is set; when unset, behavior is unchanged (backwards-compatible for the current ClusterIP-only deployment) and the manifests/README state the no-ingress-without-token rule. The gate covers exactly `POST /backfill`, `POST /restore` and `POST /backup`. `POST /populate_symbols`, `POST /favorites` and `DELETE /favorites/{provider}/{provider_symbol}` stay open: the dashboard calls them and they cannot restore or overwrite rate data.
- When a backfill run has failures, `_backfill_source` does not clear the checkpoint and the caller in `apps/exchanger/app/main.py` does not call `mark_done`. `needs_backfill` then stays true (a checkpoint exists), and the next run fetches all symbols again, because the kept checkpoint points at the last symbol. The checkpoint holds `last_symbol_idx` and `length` only; this PRD adds no list of failed symbols. The return-type annotations of `backfill` and `_backfill_source` match the actual `(results, failures)` return.

### Nice to have
- Split the 1036-line `app/database.py` migrations into a `migrations.py` (the file breaches the 800-line rule) — optional, only if it fits the session.
- CHANGELOG entry.

## Implementation

### Module: exchanger deployment + backup CronJob
- **Location**: `apps/exchanger/k8s/`
- **Responsibility**: `TZ` env; snapshot-convention labels on the `exchanger-data` PVC and the pod template; the `exchanger-backup` CronJob that calls `POST /api/backup` before the snapshot.
- **Exports**: `deployment.yaml` (TZ, labels), new `backup-cronjob.yaml`.
- New symbols: `timeZone`

### Module: exchanger API auth + backfill correctness
- **Location**: `apps/exchanger/app/` (`routes.py`, `main.py`, `services/backfill.py`, `config.py`), `apps/exchanger/tests/`, `apps/exchanger/README.md`, `apps/exchanger/CHANGELOG.md`
- **Responsibility**: Optional bearer-token gate on mutating routes; checkpoint/mark-done correctness; annotation fix.
- **Exports**: route dependencies; `BackfillService.backfill`.
- New symbols: `EXCHANGER_API_TOKEN`

### Dependencies
- exchanger deployment + backup CronJob: No dependencies (foundation).
- exchanger API auth + backfill correctness: No dependencies; independent of the manifests.

## Tasks

### Phase 0: Foundation
- [ ] Add `TZ: Europe/Prague` to `apps/exchanger/k8s/deployment.yaml` env - Acceptance: the deployment manifest contains `TZ: Europe/Prague` (greppable), and a unit test that sets `TZ` asserts the scheduler's computed next-run for a sample slot matches the intended local time. This test pins the behavior of the `schedule` library; it passes on the old code too, and that is expected.
- [ ] In `apps/exchanger/k8s/deployment.yaml`, add to the `exchanger-data` PVC the labels `snapshot.home.arpa/enabled: "true"`, `app.kubernetes.io/name: exchanger` and `app.kubernetes.io/instance: exchanger`, and add `app.kubernetes.io/name: exchanger` and `app.kubernetes.io/instance: exchanger` to the pod template labels (leave `spec.selector` unchanged; it is immutable). Add `apps/exchanger/k8s/backup-cronjob.yaml`: a CronJob `exchanger-backup` with `schedule: "30 2 * * *"` and no `timeZone` (the same clock as the generated snapshot CronJob), `concurrencyPolicy: Forbid`, `restartPolicy: OnFailure` in the pod template (a Job pod must set it), and one container with the image `curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c` (tag and digest read from Docker Hub on 2026-12-25; use this exact reference) that runs `curl -fsS -X POST http://exchanger:8000/api/backup` and adds `-H "Authorization: Bearer $EXCHANGER_API_TOKEN"` when that env is not empty; the container takes `envFrom` the `exchanger-secrets` Secret with `optional: true`, like the Deployment - Acceptance: `yamllint -c .github/yamllint.config.yaml apps/exchanger/k8s` passes (the repo config; a bare `yamllint` uses the host config and fails on the unchanged `deployment.yaml`); `rg -n -F 'curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c' apps/exchanger/k8s/backup-cronjob.yaml` and `rg -n 'restartPolicy: OnFailure' apps/exchanger/k8s/backup-cronjob.yaml` both match; `rg -n 'snapshot.home.arpa/enabled: "true"' apps/exchanger/k8s/deployment.yaml` matches; `rg -c 'app.kubernetes.io/instance: exchanger' apps/exchanger/k8s/deployment.yaml` prints 2; `rg -n -F '30 2 * * *' apps/exchanger/k8s/backup-cronjob.yaml` and `rg -n -F '/api/backup' apps/exchanger/k8s/backup-cronjob.yaml` both match; `rg -n persistentVolumeClaim apps/exchanger/k8s/backup-cronjob.yaml` returns nothing (the CronJob does not mount the DB PVC).

### Phase 1: Core
- [ ] Add an optional bearer-token dependency on `POST /backfill`, `/restore`, `/backup`, read from `EXCHANGER_API_TOKEN`: when it is set, a request whose `Authorization` header is not exactly `Bearer <token>` gets 401 (compare in constant time); when it is unset, the routes behave as today. `POST /populate_symbols`, `POST /favorites` and `DELETE /favorites/{provider}/{provider_symbol}` get no gate. Document the no-ingress-without-token rule as a comment at the top of `apps/exchanger/k8s/deployment.yaml` and in `apps/exchanger/README.md`: replace the sentence of its Security section ("No authentication. Deploy behind a reverse proxy ...") and add `EXCHANGER_API_TOKEN` to the environment table (depends on: none) - Acceptance: a test shows each of the three gated routes answers 401 when the token env is set and the header is missing or wrong, passes the gate when the header matches, and behaves as today when the env is unset; the same test shows `POST /favorites` is not gated when the env is set; `rg -n EXCHANGER_API_TOKEN apps/exchanger/README.md apps/exchanger/k8s/deployment.yaml` matches in both files.
- [ ] Fix partial-failure handling. In `_backfill_source`, call `clear_backfill_checkpoint` (`apps/exchanger/app/services/backfill.py:253`) only when `failures` is empty. In `apps/exchanger/app/main.py:103`, call `mark_done` only when `failures` is empty; the status message and the in-memory retry stay as they are. Change the annotation of `BackfillService.backfill` (`apps/exchanger/app/services/backfill.py:86-92`) and of `_backfill_source` (`apps/exchanger/app/services/backfill.py:128-135`) to `tuple[dict[str, int], list[str]]`, and change the early `return {}` (`apps/exchanger/app/services/backfill.py:156-158`) to `return {}, []` (depends on: none) - Acceptance: a new test in `apps/exchanger/tests/test_backfill_service.py` runs a backfill of two symbols where the second fails, then asserts `get_backfill_checkpoint` is not `None`, `needs_backfill` is true, and a second `backfill` call with a healthy source fetches both symbols and leaves `get_backfill_checkpoint` at `None`; a new test of the `main.py` path asserts `get_backfill_done_at` stays `None` after a run with failures and is set after a run without; a new test asserts `backfill` of a provider with no symbols in the DB returns `({}, [])`; the existing `test_checkpoint_saved_and_cleared` passes unchanged.

### Phase 2: Integration
- [ ] Run exchanger's pytest suite and add `[Unreleased]` bullets to `apps/exchanger/CHANGELOG.md`, each prefixed `**exchanger**:`, under the existing `### Added`, `### Changed` and `### Fixed` blocks (add no heading) (depends on: Phase 1) - Acceptance: `uv run --extra dev pytest -q` passes in `apps/exchanger`; the new auth-gate and checkpoint tests fail against the old code (the TZ test passes on both, see Phase 0); `rg -c '^### ' apps/exchanger/CHANGELOG.md` prints the same count as before the change.

## Success Criteria

- Backfill fires at the intended local time after the TZ change.
- A backup exists off the DB PVC on a schedule; PVC loss no longer loses both DB and backups.
- Mutating endpoints are safe-by-config if ever exposed; unchanged for the current internal-only deployment.
- A run with failures leaves the checkpoint and no done timestamp, so `needs_backfill` stays true and the next run fetches all symbols again; the type annotations match the real return.
