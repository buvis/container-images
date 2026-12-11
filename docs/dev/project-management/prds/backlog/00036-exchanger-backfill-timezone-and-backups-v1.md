# Exchanger: backfill timezone, off-volume backups, exposure guard

## Problem

The exchanger rate-proxy has three operational-safety gaps confirmed in source:

1. **Backfill runs in container-local time (UTC), not the intended local time.** No `TZ` env is set anywhere in `apps/exchanger/k8s/`, and the scheduler uses the `schedule` library's `every().day.at(time_str)` (`app/scheduler.py`), which fires in the process's local time. In a stock k8s container that is **UTC**. So a configured "16:30" fires at 16:30 UTC, ~2h off from Prague; since CNB publishes rates ~14:30 CET, slot semantics matter and backfills land at the wrong time.
2. **Backups sit on the same PVC as the database.** `apps/exchanger/app/config.py:40` defaults `backup_dir` to `<db_parent>/backups`, i.e. `/data/backups`, the same PVC as `exchanger.db`. Backups are manual-endpoint-only (`POST /api/backup`, `routes.py`), never scheduled and never copied off-volume. A PVC loss destroys the DB and every backup together — there is effectively no backup.
3. **Mutating endpoints have no auth/rate-limit.** `POST /backfill`, `/restore`, `/backup` (`apps/exchanger/app/routes.py:348,591,617`) are unauthenticated. This is mitigated **today** (ClusterIP Service only, no Ingress in the repo), but any future exposure is instant data-restore-as-a-service.

Two low-severity correctness bugs live in the same area and are cheap to fix alongside: on partial backfill failure `mark_done()` still runs and clears the checkpoint (`apps/exchanger/app/main.py:103`, `apps/exchanger/app/services/backfill.py:253`), so failed symbols silently wait until the next slot; and `BackfillService.backfill` is annotated `-> dict[str, int]` but returns a `(results, failures)` tuple (`apps/exchanger/app/services/backfill.py:86-92`).

## Solution

Set `TZ: Europe/Prague` on the deployment so slot times mean what the user configured. Back up off the DB volume with the cluster's existing convention. In cluster-home (buvis/clusters repo, `cluster-home/operations/kube-tools/kyverno/policies/create-backup-jobs.yaml`), the Kyverno ClusterPolicy `snapshot-cronjob-controller` generates a daily Kopia snapshot CronJob (`0 3 * * *`) for every PVC labelled `snapshot.home.arpa/enabled: "true"` that also carries `app.kubernetes.io/name` and `app.kubernetes.io/instance`; the snapshot goes to a Kopia repository on the NAS over NFS, off the PVC. Label the `exchanger-data` PVC for it, and give the pod the same two `app.kubernetes.io` labels, because the snapshot job's pod affinity needs a running pod with them. Add a CronJob `exchanger-backup` that calls `POST /api/backup` 30 minutes before the snapshot, so each nightly snapshot carries a fresh, consistent JSON backup in `/data/backups`. This assumes exchanger runs in cluster-home, where the policy lives; elsewhere the labels do nothing. Document, in the manifests and README, that the mutating endpoints must never be exposed via Ingress without an auth layer, and add a static bearer-token check: when `EXCHANGER_API_TOKEN` is set, the mutating routes require the header `Authorization: Bearer <token>`. The exchanger code has no auth today, and no client sends this header: the dashboard calls `/backfill`, `/backup` and `/restore` through `fetchJson` without one (`apps/exchanger/frontend/src/lib/api.ts:213`, `:229`, `:235`), so with the token set those buttons get 401; the current deployment leaves the token unset. Fix the two correctness bugs while in the file.

## Requirements

### Must have
- The deployment sets `TZ: Europe/Prague` so backfill slots fire at local time; a unit test pins that `schedule` sees that zone.
- Backups leave the DB PVC on a schedule: the `exchanger-data` PVC carries the labels of the cluster's Kopia snapshot convention (snapshot daily at `0 3 * * *` to the NAS), and the CronJob `exchanger-backup` calls `POST /api/backup` daily at `30 2 * * *` on the same clock.
- The mutating endpoints reject a call without the header `Authorization: Bearer <token>` (exact token match) when `EXCHANGER_API_TOKEN` is set; when unset, behavior is unchanged (backwards-compatible for the current ClusterIP-only deployment) and the manifests/README state the no-ingress-without-token rule.
- Partial-failure backfill does not clear the checkpoint / mark done for failed symbols; the return-type annotation matches the actual `(results, failures)` return.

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
- **Location**: `apps/exchanger/app/` (`routes.py`, `main.py`, `services/backfill.py`, `config.py`)
- **Responsibility**: Optional bearer-token gate on mutating routes; checkpoint/mark-done correctness; annotation fix.
- **Exports**: route dependencies; `BackfillService.backfill`.
- New symbols: `EXCHANGER_API_TOKEN`

### Dependencies
- exchanger deployment + backup CronJob: No dependencies (foundation).
- exchanger API auth + backfill correctness: No dependencies; independent of the manifests.

## Tasks

### Phase 0: Foundation
- [ ] Add `TZ: Europe/Prague` to `apps/exchanger/k8s/deployment.yaml` env - Acceptance: the deployment manifest contains `TZ: Europe/Prague` (greppable), and a unit test that sets `TZ` asserts the scheduler's computed next-run for a sample slot matches the intended local time.
- [ ] In `apps/exchanger/k8s/deployment.yaml`, add to the `exchanger-data` PVC the labels `snapshot.home.arpa/enabled: "true"`, `app.kubernetes.io/name: exchanger` and `app.kubernetes.io/instance: exchanger`, and add `app.kubernetes.io/name: exchanger` and `app.kubernetes.io/instance: exchanger` to the pod template labels (leave `spec.selector` unchanged; it is immutable). Add `apps/exchanger/k8s/backup-cronjob.yaml`: a CronJob `exchanger-backup` with `schedule: "30 2 * * *"` and no `timeZone` (the same clock as the generated snapshot CronJob), `concurrencyPolicy: Forbid`, and one container from a digest-pinned curl image that runs `curl -fsS -X POST http://exchanger:8000/api/backup` and adds `-H "Authorization: Bearer $EXCHANGER_API_TOKEN"` when that env is not empty; the container takes `envFrom` the `exchanger-secrets` Secret with `optional: true`, like the Deployment - Acceptance: `yamllint apps/exchanger/k8s` passes; `rg -n 'snapshot.home.arpa/enabled: "true"' apps/exchanger/k8s/deployment.yaml` matches; `rg -c 'app.kubernetes.io/instance: exchanger' apps/exchanger/k8s/deployment.yaml` prints 2; `rg -n -F '30 2 * * *' apps/exchanger/k8s/backup-cronjob.yaml` and `rg -n -F '/api/backup' apps/exchanger/k8s/backup-cronjob.yaml` both match; `rg -n persistentVolumeClaim apps/exchanger/k8s/backup-cronjob.yaml` returns nothing (the CronJob does not mount the DB PVC).

### Phase 1: Core
- [ ] Add an optional bearer-token dependency on `POST /backfill`, `/restore`, `/backup`, read from `EXCHANGER_API_TOKEN`: when it is set, a request whose `Authorization` header is not exactly `Bearer <token>` gets 401 (compare in constant time); when it is unset, the routes behave as today. Document the no-ingress-without-token rule in `apps/exchanger/k8s/` + README (depends on: none) - Acceptance: a test shows mutating routes 401 when the token env is set and the header is missing or wrong, pass the gate when the header matches, and behave as today when the env is unset.
- [ ] Fix partial-failure handling: do not `mark_done()`/clear checkpoint when `failures` is non-empty (`apps/exchanger/app/main.py:103`, `apps/exchanger/app/services/backfill.py:253`); fix the `-> dict[str,int]` annotation of `BackfillService.backfill` to the real return (`apps/exchanger/app/services/backfill.py:86-92`) (depends on: none) - Acceptance: a test asserts failed symbols keep their checkpoint and are retried on the next run.

### Phase 2: Integration
- [ ] Run exchanger's pytest suite; add regression tests for the auth gate and partial-failure checkpoint; CHANGELOG entry (depends on: Phase 1) - Acceptance: suite green; new tests fail against old code.

## Success Criteria

- Backfill fires at the intended local time after the TZ change.
- A backup exists off the DB PVC on a schedule; PVC loss no longer loses both DB and backups.
- Mutating endpoints are safe-by-config if ever exposed; unchanged for the current internal-only deployment.
- Partial failures are retried, not silently dropped; type annotation is honest.
