# Design: restart an environment only on its own spec edits (PRD 00049)

## Architecture fit

All changes are in the koolna-operator controller layer (`apps/koolna-operator/internal/controller`): the drift hash (`converge.go`) and `reconcilePod` (`koolna_controller.go`). No CRD, podspec, RBAC or webui change. The `pods` RBAC marker already grants `patch` (`koolna_controller.go:66`).

## Module placement

Edits only, no new files:

- `apps/koolna-operator/internal/controller/converge.go` - `podInputHash`
- `apps/koolna-operator/internal/controller/koolna_controller.go` - `reconcilePod`
- `apps/koolna-operator/internal/controller/converge_test.go` - hash unit tests
- `apps/koolna-operator/internal/controller/koolna_converge_test.go` - envtests
- `apps/koolna-operator/CHANGELOG.md`, `apps/koolna-operator/README.md`

## Interfaces & contracts

```go
func podInputHash(koolna *koolnav1alpha1.Koolna) string
```

- The marshalled struct keeps its field names and order. `GitClone` and `SessionManager` take the override value: `strings.TrimSpace(*spec.Images.GitClone)` / `...SessionManager`, and `""` when `spec.Images` is nil or the field is nil. This equals the `resolveImage` override rule (`images.go:57`).
- The `podspec` import leaves `converge.go` only if nothing else uses it; `resolvePodImages` still does, so it stays.

`reconcilePod(ctx, koolna, pvcName, cachePVCName) (*corev1.Pod, error)` keeps its signature. Order inside, after the suspend and terminating checks (unchanged):

1. `hash := podInputHash(koolna)`.
2. `current != nil && current.Annotations[podInputHashAnnotation] == hash`: return `current`.
3. `current != nil && current.Annotations[podInputHashAnnotation] == ""` (absent or empty): adopt.
   - `patch := client.MergeFromWithOptions(current.DeepCopy(), client.MergeFromWithOptimisticLock{})`. The lock makes a stale cached read fail with Conflict (transient, retried) instead of recording a newer spec's hash on a pod already adopted with an older one.
   - after a successful patch, log one Info line naming the Koolna and the pod.
   - set `current.Annotations[podInputHashAnnotation] = hash`, making the map when nil; other annotations stay.
   - `r.Patch(ctx, current, patch)`. On NotFound return `nil, nil` (the pod went away; the delete event reconciles again, as `deleteDriftedPod` ignores NotFound). Other errors return `nil, err`.
   - return `current`.
4. Otherwise `resolvePodImages`, `BuildPodSpec`, controller reference, then the drift delete or the create, as today.

Only the pod the Koolna controls (`controlledPod`) is ever patched.

## Data flow

Koolna spec -> `podInputHash` -> compared with the pod annotation. Operator defaults flow only into `resolvePodImages` -> `BuildPodSpec`, so they reach a pod at its next create and never change the hash.

## Reuse inventory

- `resolveImage` (`internal/controller/images.go:57`) - defines the trim/empty override rule. It also validates and falls back to the default, so the hash cannot call it; a 5-line local helper for the override value in `converge.go` mirrors its first branch.
- `client.MergeFrom` (controller-runtime) - merge patch of metadata; nothing else in `internal/` or `cmd/` uses it yet (`rg MergeFrom` found nothing).
- `client.IgnoreNotFound` pattern, `controlledPod`, `podInputHashAnnotation` (`converge.go`) - reused as is.
- Envtest helpers `convergeStart`, `convergeEdit`, `convergeReconciler`, `convergeReplace`, `podCallRecorder` (`koolna_converge_test.go`) - reuse. `convergeExpectedHash` loses its image parameter.

## Alternatives considered

1. **Chosen (smallest diff):** drop the images parameter and add one adoption branch.
2. Keep the parameter and pass the overrides in a `PodImages` value: fewer test edits, but the function could still be handed resolved defaults, which is the bug the PRD removes.
3. Adopt only pods older than the operator start, or compare the live pod spec before adoption: more code to guard a one-time window the PRD accepts.

## Risks & edge cases

- Adoption trusts the running pod: a spec edit made while the old operator ran, or before the first reconcile of the new one, is recorded as applied and takes effect only at the next recreate. Accepted by the PRD ("adopted ... keeps running").
- A user who removes the annotation gets it written back, not a restart.
- A pod hashed by the unreleased PRD 00034 build (resolved images in the hash) would be replaced once. Both PRDs ship in one release, so no released operator wrote such a hash.
- Likely next changes: a new pod-shaping spec field must be added to the hash struct, and adding any field changes every hash, which restarts every environment on that upgrade. This design does not solve that; a future field needs `omitempty`-style care. Note also that today's struct already marshals empty values, so the same applies to any addition.
- A changed operator default for resources or other non-spec pod shaping also reaches a pod only at recreate, as intended.

- Docs: in the `### Changed` bullet at `CHANGELOG.md:21` remove "upgrading the operator restarts every environment once" and "A new default image also restarts environments"; keep the statements on repo/branch edits, invalid edits and controlled pods; add that upgrades and new default images restart nothing, that older pods are adopted, and that edits made before the upgrade apply at the next recreate (`spec.suspended` on and off). At `README.md:129` replace the default-image restart sentence with one saying running pods "keep their image" until recreated, and how to force it. PRD Phase 2 `rg` checks apply.
- A `podInputHash` comment states: a new hashed field needs `omitempty` so unset keeps the old hash, and a CRD default on a hashed field restarts environments.

## Test strategy outline

Unit (`converge_test.go`): the two image cases of `TestPodInputHash_ChangesWithEachInput` edit `spec.images.*`; new `TestPodInputHash_EmptyOverrideEqualsNoOverride` (nil `Images`, nil field, `""`, `"  "` give one hash; a pinned reference another); other tests drop the images argument.

Required changes to existing unit tests (without them the new rule leaves them red):

- Delete the `"spec.images"` case of `TestPodInputHash_IgnoresExcludedFields` (it asserts the raw override is not an input).
- `hashFixture` sets two distinct `Spec.Images` overrides, freshly allocated per call.
- The `"swapped sidecar images"` case swaps `Spec.Images.GitClone` and `Spec.Images.SessionManager`.
- `hashInputChange.change` drops its `*podspec.PodImages` parameter.

Envtest (`koolna_converge_test.go`):

- A stale pod read during adoption (the pod changes between List and Patch) returns a Conflict and writes no hash.

- In the tampered-annotation table three entries describe a pod without the annotation and now expect adoption (same UID, annotation equals `podInputHash`): "annotation removed", "annotation empty", "hash stored under a look-alike key". The prefix and extension entries still expect replacement. The adoption test must fail against the old code.
- Adoption keeps unrelated annotations on the pod.
- "replaces the pod when the operator-managed sidecar image changes" becomes "a new default image does not restart a running pod": second reconciler with other `SessionManagerImage` and `GitCloneImage`; same UID, same sidecar image. It must fail when resolved images are fed back into the hash.
- New: an edit of `spec.images.sessionManager` replaces the pod and the sidecar runs the override (`convergeReplace`).

## Review log

dispatch 1 (claude): cardinal-sin 0, blocker 1, non-blocker 4, question 0
- non-blocker (fixed anyway): adoption patch had no concurrency guard.
- non-blocker: pre-upgrade edits are recorded as applied silently (log line and CHANGELOG sentence added).
- non-blocker: "upgrade restarts nothing" holds only while no hashed field is added or defaulted.
- non-blocker: docs content was unspecified (added).
dispatch 2 (codex): cardinal-sin 0, blocker 0, non-blocker 4, question 0
- codex could not read files from its sandbox on the first try; this dispatch had the design, PRD and code inlined.
- non-blocker (do it): the new-default envtest also edits the spec afterwards with the upgraded reconciler and asserts both containers get the new defaults.
- non-blocker (not fixed): after adoption, status `CurrentBranch` shows `spec.branch` even if the checkout differs; already true of any branch edit (CHANGELOG says the checkout is not switched).
- non-blocker (do it): docs say to set `spec.suspended` true, wait for the pod to be gone, then false.
- non-blocker: `resolveImage` does not validate digests; default fallback alone is why the hash cannot call it.
