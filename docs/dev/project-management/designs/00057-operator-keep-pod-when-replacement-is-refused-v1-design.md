# Design: keep the running pod when its replacement is refused

## Architecture fit

koolna-operator, controller layer only. The change is inside the drift-delete step of the converging reconcile (`reconcilePod` -> `deleteDriftedPod`). No API type, CRD, RBAC or other image changes.

## Module placement

All edits, no new files:

- `apps/koolna-operator/internal/controller/converge.go`
- `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`
- `apps/koolna-operator/CHANGELOG.md`

## Interfaces & contracts

```go
// clearsAfterDelete reports whether a dry-run result still allows the create once the old pod is gone.
func clearsAfterDelete(err error) bool
```

Returns true for exactly: `err == nil`; `apierrors.IsAlreadyExists(err)`; `apierrors.IsForbidden(err) && strings.Contains(err.Error(), "exceeded quota")`. `strings` and `apierrors` are already imported.

```go
func (r *KoolnaReconciler) deleteDriftedPod(ctx context.Context, pod, replacement *corev1.Pod) error
```

Signature unchanged. It runs `r.Create(ctx, replacement.DeepCopy(), client.DryRunAll)`; when `!clearsAfterDelete(err)` it returns `err` unwrapped and makes no delete call; otherwise `client.IgnoreNotFound(r.Delete(ctx, pod, client.Preconditions{UID: &pod.UID}))`. Its doc comment and the inline comment say why: only a refusal that the delete itself clears (name taken, quota held by the old pod) may cost the running pod.

CHANGELOG: in the first bullet of the first `### Changed` block of `[Unreleased]`, the sentence "An edit that makes the replacement pod invalid keeps the running pod and reports the error, and only the pod the Koolna controls is ever replaced." becomes "An edit whose replacement pod the API server refuses for anything but an exceeded quota, or cannot check, keeps the running pod and reports the error, and only the pod the Koolna controls is ever replaced." No new heading or bullet.

## Data flow

Spec edit -> hash differs -> `reconcilePod` builds the replacement -> dry-run create -> `clearsAfterDelete`:

- true: delete the old pod (UID precondition); a later reconcile creates the replacement.
- false: the error goes up to `Reconcile`. `updateStatus` leaves the status alone for `isTransientError` (server timeout, timeout, too many requests, conflict) and otherwise sets `LastError` and phase Failed. controller-runtime retries with backoff.

## Reuse inventory

- `apierrors.IsAlreadyExists`, `apierrors.IsForbidden` (`k8s.io/apimachinery/pkg/api/errors`, imported in `converge.go`).
- `isTransientError` (`converge.go`) and `updateStatus` (`koolna_controller.go`): report the returned error, no change needed. `isTransientError` is not reused for the delete decision: it answers "will a retry clear it", not "will the delete clear it".
- `podCallRecorder.dryRunErr` (`koolna_converge_test.go`): injects dry-run results; `convergeStart`, `convergeEdit`, `convergeRun`, `convergePod`, `cleanupKoolna` drive the tests.
- Quota detection helper: nothing found, greps tried: `exceeded quota`, `apierrors\.Is`.

## Alternatives considered

1. Smallest diff: replace `apierrors.IsInvalid(err)` with a three-term condition inline. Same behavior, but the rule is hidden in an `if`.
2. **Chosen:** allow-list in `clearsAfterDelete`. The PRD names the symbol; the few extra lines give the rule a name and one place for its reason. An unknown error keeps the pod.
3. Deny-list (Invalid, Forbidden, InternalError, timeouts). Rejected: any error type not listed still deletes the working pod.

## Risks & edge cases

- The quota match is on message text, the only signal the API server gives: quota and other refusals are both 403 Forbidden. If the text changes, the failure is safe (pod kept, error in `LastError`).
- A replacement that exceeds the quota even without the old pod also reads `exceeded quota`; the pod is deleted and the create then fails until the edit is reverted. The PRD accepts this (it requires the delete for this result); comparing quota figures is out of scope.
- A webhook refusal that is 403 and contains `exceeded quota` is treated as quota. Same trade.
- A permanent refusal shows phase Failed with an empty `PodName` while the old pod runs. This is today's behavior for Invalid; the PRD keeps the existing handling.
- The early return skips `reconcileService` and `reconcileCredentials` for that Koolna until the edit is fixed, as for Invalid today.
- After a webhook outage, the retry can wait for the current backoff interval (controller-runtime default maximum about 16 minutes). The pod stays up meanwhile.
- Likely next changes: a distinct status condition for "edit refused, old pod running"; more results that clear after delete. Both extend this function or `updateStatus`; nothing here boxes them in.

## Test strategy outline

In `koolna_converge_drift_test.go` (envtest):

- Keep the delete table with only "quota Forbidden" and "AlreadyExists"; retitle it to "deletes the drifted pod when the dry run reports exceeded quota or AlreadyExists".
- New table, through `podCallRecorder.dryRunErr`: Forbidden `maximum memory usage per Container is 1Gi`, Forbidden `violates PodSecurity`, `apierrors.NewServerTimeout`, `apierrors.NewTooManyRequests`, `errors.New("Pod is invalid")`. Two reconciles each return the error (`MatchError(injected)`), the pod keeps its UID with no `DeletionTimestamp`, and `deletes` and `creates` are zero. It fails against the old code.
- The existing Invalid table and the equal-limit test stay unchanged.

## Review log

- non-blocker (d1): the CHANGELOG sentence does not except quota refusals, which still delete the pod, and "reports the error" is log-only for transient errors.
- non-blocker (d1): the webui disables shell and mount at phase Failed, so a kept pod is not reachable there; a webhook outage (InternalError) also shows Failed.
- non-blocker (d1): the keep table lacks `apierrors.NewInternalError` and a non-Forbidden error that says `exceeded quota`.
- non-blocker (d1): no test reaches the `nil` branch of `clearsAfterDelete`.
- question (d1): a replacement over quota on its own is still deleted; the PRD "Must have" overrides the general "Solution" sentence.
- dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 4, question 1
- non-blocker (d2): `MatchError` accepts a wrapped error; `BeIdenticalTo(injected)` proves it is returned unchanged.
- non-blocker (d2): the tests do not check the status (unchanged for transient, Failed with `LastError` for permanent).
- non-blocker (d2): assert `recorder.dryRuns` has length 2, so the second reconcile checks admission again.
- dispatch 2 (codex): cardinal-sin 0, blocker 0, non-blocker 3, question 0
