---
catchup: force
---

# Operator: keep the running pod when its replacement is refused

## Problem

PRD 00034 makes the operator replace a pod after a spec edit. Before it deletes the pod, `deleteDriftedPod` (`apps/koolna-operator/internal/controller/converge.go:73-80`) creates the replacement as a dry run. It keeps the pod only when the API server answers Invalid. Each other error is ignored and the pod is deleted:

- A permanent refusal is Forbidden: a LimitRange maximum, Pod Security, or an admission webhook. The operator deletes the working pod, and the real create then fails each time. The environment stays down until the user reverts the edit.
- A timeout, throttling or a webhook outage means that nothing checked the replacement. The pod is deleted all the same.

All three reviewers of 00034 reported this in the last review cycle. The review cap stopped the fix.

## Solution

Delete the pod only when the dry run says that the replacement can be created after the delete. Return each other error and keep the pod. The next reconcile tries again.

## Requirements

### Must have
- `deleteDriftedPod` deletes the pod only for one of these dry-run results: no error; AlreadyExists (the old pod still holds the name); Forbidden with the text `exceeded quota` (the old pod still uses the quota).
- For each other error, `deleteDriftedPod` returns the error unchanged and does not call delete. The existing error handling in `Reconcile` then reports it: a transient error leaves the status as it is, and each other error sets `LastError`.
- The tests assert that the pod keeps its UID.

### Nice to have
- None.

## Implementation

### Module: drift delete
- **Location**: `apps/koolna-operator/internal/controller/converge.go`, `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`, `apps/koolna-operator/CHANGELOG.md`
- **Responsibility**: decide from the dry-run result if the old pod can be deleted.
- **Exports**: none
- New symbols: `clearsAfterDelete`

### Dependencies
- drift delete: No dependencies (foundation). The code of 00034 and 00049 is on this branch.

## Tasks

### Phase 0: Foundation
- [ ] In `apps/koolna-operator/internal/controller/converge.go`, add `func clearsAfterDelete(err error) bool`, which returns true for `nil`, for `apierrors.IsAlreadyExists(err)`, and for `apierrors.IsForbidden(err)` when `err.Error()` contains `exceeded quota`; `deleteDriftedPod` returns the dry-run error when `clearsAfterDelete` returns false, and its comments say why (no deps) - Acceptance: in `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`, the table that deletes the pod keeps only the entries "quota Forbidden" and "AlreadyExists" and gets a title that names them. A new table injects through `podCallRecorder.dryRunErr` a Forbidden with the text `maximum memory usage per Container is 1Gi`, a Forbidden with the text `violates PodSecurity`, a server timeout, a too-many-requests error, and the plain error `Pod is invalid`; for each, two reconciles return the error, the pod keeps its UID and has no `DeletionTimestamp`, and the recorder counts no delete and no create. The new table fails against the old code.

### Phase 1: Core
- [ ] In `apps/koolna-operator/CHANGELOG.md`, change the sentence "An edit that makes the replacement pod invalid keeps the running pod and reports the error" of the first `### Changed` block in `[Unreleased]`, so that it names each refused or unchecked replacement; add no heading and no bullet (depends on: Phase 0) - Acceptance: the sentence names "refuses" and "cannot check"; `sh .github/scripts/lint-changelog.sh apps/koolna-operator/CHANGELOG.md` exits 0.

## Success Criteria

- An edit that a LimitRange, Pod Security or a webhook refuses leaves the environment running.
- An API timeout during the dry run deletes nothing.
- An edit at a full quota still replaces the pod.
- The operator tests pass with the gate that 00034 and 00049 used. `make test` cannot run in the loop, because the download of controller-gen is refused. No API type changes, so no generated file changes.
