---
catchup: force
---

# Operator: restart an environment only on its own spec edits

## Problem

PRD 00034 makes the operator recreate a pod when the pod's input hash differs from the hash of the current inputs. As built, two cases restart environments that nobody edited:

1. **A pod with no hash annotation counts as drifted.** Each pod that an older operator made has no `koolna.buvis.net/pod-input-hash` annotation, so the first reconcile after the operator upgrade deletes and recreates every running environment. Open terminal sessions are lost.
2. **The hash covers the resolved sidecar images.** `podInputHash` (`apps/koolna-operator/internal/controller/converge.go`) hashes the resolved git-clone and session-manager images. When Renovate bumps a default in the `koolna-images` ConfigMap, the operator restarts and then restarts every environment that has no `spec.images` override.

Decided by the maintainer on 2026-12-25 (`docs/dev/project-management/audit-results/backlog-review-2026-12-25.md`, decision 2): an environment restarts only when its own Koolna spec changes. This PRD is a split of PRD 00034, which was already in work when the decision was made. It runs after PRD 00034 and amends what that PRD built. Both land in the same operator release.

## Solution

Hash the Koolna spec only: the `spec.images` overrides take the place of the resolved images in the hash. Adopt a pod that has no hash annotation: write the current hash to it and keep it running. Correct the CHANGELOG and README sentences that PRD 00034 wrote about restarts.

## Requirements

### Must have
- `podInputHash` reads only the Koolna spec. Its inputs are the inputs of PRD 00034 with one change: the two image inputs are the `spec.images.gitClone` and `spec.images.sessionManager` overrides, by the rule of `resolveImage` (the value after `strings.TrimSpace`; the empty string when `spec.images` is nil, the field is nil, or the value is empty). The operator defaults (`KoolnaReconciler.GitCloneImage`, `KoolnaReconciler.SessionManagerImage`) are not an input.
- A pod with no `koolna.buvis.net/pod-input-hash` annotation, or with an empty value, is adopted: `reconcilePod` writes the current hash to the pod's annotations and returns the pod. It does not delete it.
- A changed default image does not restart a running pod. The pod gets the new default at its next recreate (a spec edit, or `spec.suspended` on and off).
- An edit of `spec.images.gitClone` or `spec.images.sessionManager` restarts the pod, like each other pod-shaping spec field.
- The operator CHANGELOG and README say what restarts an environment and what does not.

### Nice to have
- None.

## Implementation

### Module: pod input hash and adoption
- **Location**: `apps/koolna-operator/internal/controller/converge.go`, `apps/koolna-operator/internal/controller/converge_test.go`, `apps/koolna-operator/internal/controller/koolna_controller.go`, `apps/koolna-operator/internal/controller/koolna_controller_test.go`, `apps/koolna-operator/CHANGELOG.md`, `apps/koolna-operator/README.md`
- **Responsibility**: the signature becomes `func podInputHash(koolna *koolnav1alpha1.Koolna) string` (the images parameter is removed, so the function cannot see an operator default; PRD 00038 may have renamed the type of that parameter, which does not matter here). `reconcilePod` adopts a pod without the annotation with a merge patch of the pod metadata (`client.MergeFrom`). The suspend path, the drift path for a pod whose annotation differs, and the create path stay as PRD 00034 built them. The envtests go into the test file that holds the drift envtests of PRD 00034 (find it with `rg -n 'podInputHashAnnotation' apps/koolna-operator/internal/controller -g '*_test.go'`).
- **Exports**: internal `podInputHash`, `reconcilePod`.
- New symbols: `TestPodInputHash_EmptyOverrideEqualsNoOverride`, `client.MergeFrom`

### Dependencies
- pod input hash and adoption: Depends on the code of PRD 00034 (`podInputHash`, `podInputHashAnnotation`, the drift path in `reconcilePod`).

## Tasks

### Phase 0: Foundation
- [ ] Change `podInputHash` to the signature and the inputs of the module block and update its callers. In `apps/koolna-operator/internal/controller/converge_test.go`: the two image cases of `TestPodInputHash_ChangesWithEachInput` change `spec.images.gitClone` and `spec.images.sessionManager`; add `TestPodInputHash_EmptyOverrideEqualsNoOverride` (nil `spec.images`, a nil field, `""` and `"  "` give one hash; a pinned reference gives another); the other tests drop the images argument. Premise: PRD 00034 is done, so `reconcilePod` calls `podInputHash`; re-check with `rg -n 'podInputHash\(' apps/koolna-operator/internal/controller/koolna_controller.go`; when no line shows, change nothing in this PRD and report it (no deps) - Acceptance: `rg -n 'func podInputHash\(koolna \*koolnav1alpha1.Koolna\) string' apps/koolna-operator/internal/controller/converge.go` matches; in `apps/koolna-operator`, `go test ./internal/controller -run 'TestPodInputHash' -count=1` passes; `go vet ./...` passes.

### Phase 1: Core
- [ ] In `reconcilePod`, adopt a pod whose `koolna.buvis.net/pod-input-hash` annotation is absent or empty: patch the annotation to the current hash and return the pod. Change the envtest of PRD 00034 that expects such a pod to be replaced: it now expects the same pod UID and an annotation equal to `podInputHash(koolna)`. Watch the changed test fail against the code before this task (depends on: Phase 0) - Acceptance: an envtest makes a pod through a reconcile, removes the annotation, reconciles, and sees the same UID with the annotation back; `rg -n -i 'without annotation|no annotation' apps/koolna-operator/internal/controller -g '*_test.go'` shows no test that expects a replaced pod.
- [ ] Add two envtests beside it. (1) "a new default image does not restart a running pod": reconcile to make the pod; reconcile again with a second `KoolnaReconciler` whose `SessionManagerImage` and `GitCloneImage` are other pinned references; the pod UID and its sidecar image are unchanged. (2) "an edit of `spec.images.sessionManager` restarts the pod": set the override on the Koolna to another pinned reference; reconcile until a pod exists again; the pod UID is new and the sidecar image is the override (depends on: Phase 0) - Acceptance: both envtests pass; test (1) fails when `podInputHash` is given the resolved images again (state this check in the task report).

### Phase 2: Integration
- [ ] Correct the docs. In `[Unreleased]` of `apps/koolna-operator/CHANGELOG.md`, edit the bullets that PRD 00034 added so that they say: an edit of a pod-shaping spec field (the list of PRD 00034, with `spec.images` in it) restarts the environment; an operator upgrade and a new default image in the `koolna-images` ConfigMap do not restart a running environment; a pod that an older operator made is adopted without a restart. Remove the statements that an upgrade restarts each environment once and that a new default image restarts environments. Add no heading. In `apps/koolna-operator/README.md`, the paragraph on the `koolna-images` ConfigMap says again that running pods keep their image until they are recreated, and how to force that (`spec.suspended` on and off). Premise: the bullets of PRD 00034 are in `[Unreleased]`; re-check with `rg -n -i 'restart' apps/koolna-operator/CHANGELOG.md`; when they are in a dated section, leave them and add one `### Changed` bullet to the first `### Changed` block of `[Unreleased]` (depends on: Phase 1) - Acceptance: `rg -n -i 'restarts (every|each) environment|default image restarts' apps/koolna-operator/CHANGELOG.md apps/koolna-operator/README.md` returns nothing; `rg -n -i 'adopted' apps/koolna-operator/CHANGELOG.md` matches; `rg -n 'keep their image' apps/koolna-operator/README.md` matches; no `### ` heading is added to the CHANGELOG (`rg -c '^### ' apps/koolna-operator/CHANGELOG.md` prints the count from before this task); in `apps/koolna-operator`, `make test` passes.

## Success Criteria

- An operator upgrade restarts no running environment: a pod without the hash annotation keeps its UID and gets the annotation.
- A new default image in the `koolna-images` ConfigMap restarts no running environment.
- An edit of a pod-shaping spec field, `spec.images` included, still recreates the pod.
- `make test` passes in `apps/koolna-operator`, and the CHANGELOG and README state the three rules above.
