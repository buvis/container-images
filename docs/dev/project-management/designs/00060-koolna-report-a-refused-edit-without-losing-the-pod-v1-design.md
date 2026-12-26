# Design: report a refused edit without losing the pod (00060)

## Architecture fit

koolna-operator controller layer (`internal/controller`): the drift delete (`converge.go`) and the reconcile loop with its deferred status writer (`koolna_controller.go`). koolna-webui: the unstructured-to-JSON mapping (`handlers/api.go`) and the list view. The two share only the CRD field `status.lastError`, which exists.

## Module placement

Edits only, no new files, no API type change, no generated files.

- `apps/koolna-operator/internal/controller/converge.go`
- `apps/koolna-operator/internal/controller/koolna_controller.go`
- `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`
- `apps/koolna-operator/CHANGELOG.md`
- `apps/koolna-webui/handlers/api.go`, `apps/koolna-webui/handlers/api_test.go`
- `apps/koolna-webui/frontend/src/api/koolna.ts`, `apps/koolna-webui/frontend/src/components/KoolnaList.tsx`
- `apps/koolna-webui/CHANGELOG.md`

## Interfaces & contracts

`converge.go`:

- `func clearsAfterDelete(err error) bool` returns `err == nil || apierrors.IsAlreadyExists(err)`. Its comment no longer mentions quota.
- `func (r *KoolnaReconciler) deleteDriftedPod(ctx context.Context, pod, replacement *corev1.Pod) (refused bool, err error)`.
  - Dry run does not clear: `refused` is true. If `apierrors.IsForbidden(err) && strings.Contains(err.Error(), "exceeded quota")`, `err` is `fmt.Errorf("%w; suspend and resume the Koolna to replace the pod", err)`; else the dry-run error unchanged.
  - Otherwise: `return false, client.IgnoreNotFound(r.Delete(ctx, pod, client.Preconditions{UID: &pod.UID}))`.

`koolna_controller.go`:

- `reconcilePod` keeps its signature. A non-nil pod together with a non-nil error means only "replacement refused, this pod is kept":
  ```go
  if current != nil {
      refused, err := r.deleteDriftedPod(ctx, current, pod)
      if refused {
          return current, err
      }
      return nil, err
  }
  ```
  Every other error path returns a nil pod, as today.
- `Reconcile`, after `reconcilePod`:
  - `err != nil && pod == nil`: log and return, as today.
  - Otherwise run `reconcileService`. If it fails, set `pod = nil`, set `err` to the Service error and return it (the refusal, if any, is logged first).
  - If `err` still holds the refusal, log it and return `ctrl.Result{}, err`. The Service step must not overwrite it (use a separate `svcErr` variable).
  - Else continue with `reconcileCredentials` and the 60s requeue, as today.
- `updateStatus` keeps its signature:
  - transient error: return nil without a write, as today.
  - `LastError` is `reconcileErr.Error()` when there is an error, else `""`.
  - `reconcileErr != nil && pod == nil`: phase `Failed`, empty `PodName` and `IP`, `Ready` False with reason `ReconcileFailed`, as today.
  - Else (kept pod included): the existing suspended / pod / pending branches, then `status.ReadyConditionFor(phase)` and `status.BootstrappedCondition(pod, phase, generation)`.

webui:

- Response struct in `handlers/api.go`: `LastError string` with tag `json:"lastError,omitempty"`, filled by `resp.LastError, _, _ = unstructured.NestedString(obj.Object, "status", "lastError")` next to phase and ip.
- `interface Koolna` in `frontend/src/api/koolna.ts`: `lastError?: string`.
- `KoolnaList.tsx`, both views, directly below the phase badge: `{koolna.lastError && (<p className="mt-1 max-w-xs break-words text-xs text-danger">{koolna.lastError}</p>)}`. React text only. In the mobile card, wrap badge and text in a `div` with `flex min-w-0 flex-col items-end` and `max-w-[50%]` so a long message does not squeeze the name column.

Changelogs:

- operator: in the first `### Changed` block of `[Unreleased]`, replace the "for anything but an exceeded quota" sentence: each refused or unchecked replacement keeps the pod, its phase and its Service; an edit that needs the quota of the old pod needs a suspend and a resume.
- webui: one bullet in the existing `### Fixed` block of `[Unreleased]`, prefixed `**koolna-webui**:`: the list shows why an environment failed or why an edit was refused.

## Data flow

Spec edit, then hash drift, then `deleteDriftedPod` dry run. On refusal the kept pod and the error travel to `Reconcile`, which reconciles the Service and returns the error; the deferred `updateStatus` writes the pod's phase, name, IP and `lastError`. The webui copies `status.lastError` into the list response and the list renders it. The next successful reconcile clears `lastError`.

## Reuse inventory

- `status.PhaseFromPodStatus`, `status.ReadyConditionFor`, `status.BootstrappedCondition` (`internal/status`): unchanged, used for the kept pod.
- `unstructured.NestedString` mapping in `handlers/api.go`: same pattern as phase and ip.
- `lastError` in webui: nothing found, greps tried: `rg -n 'lastError|LastError' apps/koolna-webui/handlers apps/koolna-webui/frontend/src`.
- Test helpers in `koolna_converge_drift_test.go` (`convergeRun`, the injected dry-run tables): extend them.

## Alternatives considered

1. (chosen, smallest diff) "Non-nil pod plus error" means a kept pod, with one `refused` bool from `deleteDriftedPod`. No new types.
2. A sentinel or typed `refusedReplacementError` carrying the pod. More code, and every consumer must unwrap; buys nothing with one consumer.
3. A separate `RefusedEdit` status condition and leave `updateStatus` as is. Needs more status logic and contradicts the PRD, which wants `lastError` plus the pod's phase.

## Risks & edge cases

- A dry-run refusal that is transient: `updateStatus` still leaves the status as it is; the Service is reconciled anyway, which is harmless.
- A failed pod delete or a failed image resolve returns a nil pod, so it still reports `Failed`.
- A kept pod that is itself broken reports its own phase, which may be `Failed`, with its name.
- A foreign Service during a refusal reports `Failed` with the Service error; the refusal shows only in the log until the Service is fixed.
- A refusal returns an error, so the retry backs off and credential reconcile is skipped for that pass, as before this change.
- `lastError` now reaches the webui. It holds API server messages (names, limits, quota numbers), no secret values.
- Suspend deletes every pod that carries `koolna.buvis.net/name: <name>`, owned or not. `master` has the same loop (`git grep` of `if koolna.Spec.Suspended` in `koolna_controller.go`), and the webui Pause button already runs it. This design does not change it: the PRD scope is the refused edit, and an ownership filter would leave pre-ownerRef pods running on suspend.
- Likely next changes: a phase or condition of its own for a refused edit; an automatic retry once quota frees. Neither is boxed in.

## Test strategy outline

- Operator (envtest): move "quota Forbidden" to the keep table (assert same UID, no delete or create, `apierrors.IsForbidden`, message contains `exceeded quota` and `suspend and resume`); use `MatchError(injected)` there. Terminal entries assert phase not `Failed`, pod name, `lastError` equal to the returned error, and `Ready` agreeing with the phase. New test: delete the Service, run a refused edit, find the Service. Existing foreign-Service and terminal-create-error tests pass unchanged.
- webui: `api_test.go` asserts the key in list and single responses, and its absence when status has none. `npm run build`, `npm run lint`.

## Review log

- non-blocker (d1): mobile card `max-w-xs` in a half-width `items-end` wrapper can overflow on long unbroken quota strings; `max-w-full` or `wrap-anywhere` avoids it.
- non-blocker (d1): envtest pods stay Pending with no IP; set one kept pod Running with an IP in a test, and cover refusal plus foreign Service.
- non-blocker (d1): the suspend hint helps only if the edit fits the quota without the old pod; else the resume create fails. The PRD fixes the text.
- question (d1): "refused" means refused by the API server dry run; `validateSpec` errors still report Failed.
- question (d1): a pod that fails by itself has empty `lastError`, so the webui changelog should not promise a reason for every failure.
dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 3, question 2
- blocker (d2), rejected: "suspend can delete foreign pods". The behavior is on `master`, this design neither adds nor changes it, and the hint names an action the webui already offers. See Risks.
- non-blocker (d2): `updateStatus` copies `Spec.Branch` to `currentBranch`, so a refused branch edit reports the new branch while the kept pod runs the old one.
- non-blocker (d2): `LastReconciled` changes on each refusal write and can requeue ahead of the backoff; the Failed path does the same today.
- non-blocker (d2): `validateSpec` errors quote the rejected repo URL, which may hold credentials; the webui response already returns `repo` verbatim.
dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 3, question 0
- non-blocker (d3): assert the exact suspend suffix for the quota refusal and unchanged error text for every other refusal. The suspend blocker rejection is upheld.
dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 1, question 0
