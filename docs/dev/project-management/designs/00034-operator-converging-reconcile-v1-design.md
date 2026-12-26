# Design: operator converges Pod and Service on spec drift

## Architecture fit

All work lands in the koolna-operator controller package, `apps/koolna-operator/internal/controller`. No CRD type, webui, image or manifest change. The CRD stays the only contract with the webui; the new pod annotation is operator-private.

Despite the PRD title, no Secret reconcile changes: the PRD's features cover Pod, Service and error classification only, and `reconcileCredentials` already updates the shared Secret.

## Module placement

- New: `apps/koolna-operator/internal/controller/converge.go` - `podInputHash`, `isTransientError`, the annotation key. (`koolna_controller.go` is already 1125 lines.)
- Edit: `apps/koolna-operator/internal/controller/koolna_controller.go` - `reconcilePod`, `reconcileService`, `updateStatus`.
- New: `apps/koolna-operator/internal/controller/converge_test.go` - unit tests.
- New: `apps/koolna-operator/internal/controller/koolna_converge_test.go` - envtest specs.
- Edit: `apps/koolna-operator/CHANGELOG.md`.

## Interfaces & contracts

```go
// converge.go
const podInputHashAnnotation = "koolna.buvis.net/pod-input-hash"

func podInputHash(koolna *koolnav1alpha1.Koolna, images podImages) string
func isTransientError(err error) bool
```

`podInputHash` returns the lowercase hex SHA-256 of `json.Marshal` of an anonymous struct holding exactly, as raw spec values: `Spec.Image`, `images.GitClone`, `images.SessionManager`, `Spec.Repo`, `Spec.Branch`, `Spec.GitSecretRef`, `Spec.EnvSecretRef`, `Spec.DotfilesRepo`, `Spec.DotfilesMethod`, `Spec.DotfilesBareDir`, `Spec.DotfilesCommand`, `Spec.InitCommand`, `Spec.Shell`, `Spec.SSHPublicKey`, `Spec.RunAsUser`, `Spec.Resources.Koolna`, `Spec.Resources.SessionManager`. The marshal error is impossible for these types and is discarded. `json.Marshal` sorts map keys, so resource lists are stable.

Excluded: `Storage`, `CacheSize`, `CacheStorageClass`, `Suspended`, `DeletionPolicy`, Secret contents, status, metadata.

`isTransientError` is true when any of `apierrors.IsConflict`, `IsAlreadyExists`, `IsServerTimeout`, `IsTooManyRequests`, `IsTimeout` is true. `nil` gives false.

`reconcilePod` (signature unchanged):

1. List pods by label. Suspended: delete all, return `nil, nil` (unchanged, evaluated first).
2. If a pod exists and `DeletionTimestamp` is non-zero: return `nil, nil` (wait; no second delete).
3. Resolve both images, compute `hash := podInputHash(koolna, images)`.
4. If a pod exists and `pod.Annotations[podInputHashAnnotation] == hash`: return it.
5. If a pod exists and differs (including no annotation): `Delete` it, ignore NotFound, return `nil, nil`.
6. Otherwise `buildPodSpec`, set `pod.Annotations = map[string]string{podInputHashAnnotation: hash}` in `reconcilePod`, set controller reference, `Create`.

`buildPodSpec` keeps its signature. Recreate is two-phase: delete now, create on a later reconcile triggered by the existing `Owns(&corev1.Pod{})` watch once the pod is gone. No blocking wait, no same-name AlreadyExists.

`reconcileService` (signature unchanged): `controllerutil.CreateOrUpdate` on `&corev1.Service{ObjectMeta: {Name: koolna.Name, Namespace: koolna.Namespace}}`. The mutate func first refuses a foreign Service: `if svc.ResourceVersion != "" && !metav1.IsControlledBy(svc, koolna)` it returns `fmt.Errorf("service %q exists and is not controlled by this Koolna", svc.Name)` (terminal; the Service is left unchanged). Every Service the operator created already carries that controller reference. It then sets label `koolna.buvis.net/name` (keeping other labels), `Spec.Type`, `Spec.Selector`, `Spec.Ports` (the same two ports with `Protocol: corev1.ProtocolTCP` and `TargetPort`, so server defaults cause no update loop), then `SetControllerReference`. It does not touch `ClusterIP` or other server-populated fields.

`updateStatus`: first statement is `if isTransientError(reconcileErr) { return nil }`. Nothing in status is written, so `Phase`, `PodName`, `IP`, conditions and `LastError` keep their last observed values. `Reconcile` still returns the error (the existing named `err`), so controller-runtime requeues with backoff. No change to `Reconcile` itself.

## Data flow

CR edit -> watch -> `Reconcile` -> `reconcileSSHConfigMap` (new key lands first) -> `reconcilePod` sees hash mismatch, deletes -> status `Pending` -> pod removal event -> `Reconcile` creates the new pod with the new annotation. PVCs are never touched by this path. The Service converges on the CR event or the 60s `RequeueAfter`.

## Reuse inventory

- `controllerutil.CreateOrUpdate` - used by `reconcileSSHConfigMap` (`koolna_controller.go:531`); same shape for the Service.
- `resolveGitCloneImage`, `resolveSessionManagerImage`, `podImages` - call before the existing-pod check.
- `interceptor.NewClient` pattern in `koolna_pvc_ownership_test.go:161` - inject a conflict on pod Create.
- `cleanupKoolna` in `koolna_controller_test.go:35` - envtest cleanup.
- Hashing / error classification: nothing found, greps tried: `sha256|Sum256|[Hh]ash`, `IsConflict|IsAlreadyExists|[Tt]ransient`, `DeepDerivative|equality\.`.

## Alternatives considered

1. **Input hash annotation (chosen; the PRD mandates it).** Small, stable, ignores server defaults.
2. **Smallest diff: compare `spec.image` of the live pod only.** Misses env, resources, SSH key and runAsUser.
3. **Hash or semantic-diff the whole built `PodSpec`.** Also catches operator code changes, but the live spec is server-mutated (diff is noisy), and hashing the built spec restarts every pod on any operator refactor. The PRD requires hashing inputs.

## Risks & edge cases

- **Upgrade restarts every environment once.** Pre-upgrade pods have no annotation, so they count as drifted. This is intended: they may already be stale. CHANGELOG must say so.
- **A new default image restarts environments.** Resolved images are hashed, and the images ConfigMap change restarts the operator. CHANGELOG must say so.
- Setting a field to its implicit default (e.g. `runAsUser: 1000`, `shell: /bin/bash`) restarts the pod. Accepted: raw values keep the hash simple.
- A future operator change to `buildPodSpec` that uses the same inputs does not recreate pods; a future new pod input must be added to `podInputHash`, and adding a hash field restarts all pods once. This is the main constraint on later changes (PRDs 00037, 00038).
- A persistently transient error no longer shows in status; it stays visible in operator logs with backoff.
- A pre-existing Service with the CR's name that this Koolna does not control is never adopted or modified; the CR goes `Failed` with a message naming the Service (today it is silently left in place).
- Image resolution now runs for existing pods too, so an unconfigured image becomes `Failed` even with a running pod. The operator already refuses to start without pinned defaults.
- `spec.branch`/`spec.repo` edits restart the pod but do not switch the checkout (PRD: out of scope).
- A pod stuck terminating (lost node) shows `Pending` until Kubernetes removes it.

## Test strategy outline

- `TestPodInputHash_ChangesWithEachInput`: table with one mutation per hashed input, plus stability across calls.
- `TestPodInputHash_IgnoresExcludedFields`: storage, cacheSize, cacheStorageClass, suspended, deletionPolicy.
- `TestIsTransientError`: the five `apierrors.New*` constructors true (also wrapped with `%w`); `validateSpec` error, plain `fmt.Errorf`, `nil` false.
- envtest: image edit -> two reconciles -> new pod with new image and annotation (assert new UID; envtest removes an unscheduled pod on delete).
- envtest: unchanged spec -> same UID. Pod without annotation -> replaced. Suspended plus drift -> pod deleted, not recreated.
- envtest: remove the `ssh` port from the Service -> reconcile -> both ports back, ClusterIP unchanged.
- envtest: a pre-created unowned Service with the CR's name -> reconcile returns an error; its selector, ports and owner references are unchanged.
- envtest: interceptor conflict on pod Create with a seeded `Phase=Running` -> `Reconcile` returns an error, phase still `Running`.

## Review log

- non-blocker (d1): drift delete removes a working pod before the replacement is known admissible (e.g. memory limit below default request gives Invalid); consider a dry-run create or accept the risk.
- non-blocker (d1): early return on transient errors also freezes LastError; an unlabelled foreign pod with the CR's name gives AlreadyExists forever with nothing in status.
- non-blocker (d1): `apps/koolna-operator/README.md:129` says running pods keep their image; update it.
- non-blocker (d1): CHANGELOG must also say that a pod-affecting edit restarts the environment; reuse an existing `[Unreleased]` section, add no new header.
- non-blocker (d1): pass `client.Preconditions{UID}` on the drift delete; consider drifting only pods controlled by the Koolna.
- non-blocker (d1): add an envtest for the terminating-pod branch (finalizer on the pod).
- non-blocker (d1): the `runAsUser: 1000` example in Risks is wrong, the CRD defaults it.
- question (d1): the webui env PUT restarts the pod on first save only (name-only hashing).
- question (d1): `status.currentBranch` still follows spec, not the checkout (out of scope).
- dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 7, question 2
- blocker (d2, fixed): an unowned Service would be adopted and later garbage-collected; now refused.
- question (d2): "terminal" means `Phase=Failed`; controller-runtime retries stay as today.
- question (d2): Service `update` RBAC - already granted in `config/rbac/role.yaml` (checked by d1).
- non-blocker (d2): suspend is only reached after validation and PVC/SSH reconcile, so an invalid edit plus suspend leaves the pod running (as today).
- non-blocker (d2): fleet-wide pod replacement has no readiness gate.
- non-blocker (d2): the transient-error envtest should seed and assert `Phase`, `PodName` and `IP`.
- non-blocker (d2): the Service envtest should assert a second reconcile leaves `resourceVersion` unchanged and keeps unrelated labels.
- dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 4, question 2
- non-blocker (d3): with several matching pods only the first is checked for drift (names make this unlikely).
- non-blocker (d3): `reconcileSSHConfigMap` can delete or adopt a foreign ConfigMap (pre-existing).
- non-blocker (d3): add envtests for adding, rotating and clearing the SSH key.
- non-blocker (d3): the Service repair envtest should also corrupt the selector and label.
- question (d3): `reconcileCredentials` errors stay logged only, as the PRD states; they are not classified.
- dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 4, question 1
