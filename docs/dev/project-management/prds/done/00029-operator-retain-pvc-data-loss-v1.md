# Fix Retain deletionPolicy silently deleting the workspace PVC

## Problem

The koolna-operator sets a controller owner reference on **both** PVCs it creates — the workspace PVC (`apps/koolna-operator/internal/controller/koolna_controller.go:362`) and the cache PVC (`:412`) — via `controllerutil.SetControllerReference`. On a real cluster, Kubernetes garbage collection deletes any object with an owner reference when its owner is deleted. So when a Koolna CR is deleted, the workspace PVC is GC-deleted **regardless of `spec.deletionPolicy`**. `handleDeletion` (`:311-327`) only implements the `Delete` branch (it explicitly `r.Delete`s the PVCs when policy is Delete) and does nothing for `Retain` — but the ownerRef already guarantees deletion, so `Retain` is a silent lie. The regression test "should retain PVC when Koolna is deleted" (`apps/koolna-operator/internal/controller/koolna_controller_test.go:508-515`) passes only because envtest runs no garbage collector. This is confirmed user-data loss: a user who sets `deletionPolicy: Retain` to protect their workspace loses it on the next CR delete/recreate. (The cache PVC being wiped is by design and is out of scope; only the workspace PVC under `Retain` is the bug.)

## Solution

Stop relying on ownerRef GC for the PVCs. Remove `SetControllerReference` from both PVC builders and make the existing finalizer the single owner of PVC lifecycle: on CR deletion, delete both PVCs when policy is `Delete`, and delete neither when policy is `Retain`. Pods and the Service keep their ownerRefs (their GC-on-delete is correct and desired). Add a regression test that asserts the workspace PVC carries no controller ownerRef, so the guarantee holds even without a live GC.

## Requirements

### Must have
- Neither the workspace PVC nor the cache PVC carries a controller/owner reference to the Koolna CR.
- A finalizer on the Koolna CR runs `handleDeletion` before the CR is removed; with `deletionPolicy: Retain`, both PVCs survive; with `Delete` (the default), both are deleted.
- A regression test asserts the workspace PVC has an empty `OwnerReferences` after creation, and that a Retain-policy delete leaves the PVC present (the existing envtest is acceptable for the present-check; the ownerRef-absence assertion is the load-bearing new guard).
- Pods and Service ownerRefs are unchanged.

### Nice to have
- A CHANGELOG note under koolna-operator `[Unreleased]` → Fixed, describing the data-loss fix in user terms.

## Implementation

### Module: koolna-operator controller
- **Location**: `apps/koolna-operator/internal/controller/`
- **Responsibility**: Remove the PVC ownerRefs, the two `SetControllerReference` calls at `apps/koolna-operator/internal/controller/koolna_controller.go:362,412`; confirm the finalizer is registered and `handleDeletion` covers both policies (`apps/koolna-operator/internal/controller/koolna_controller.go:311-327`); the finalizer add/remove already exists — verify it is added on create and removed after cleanup.
- **Exports**: unchanged public surface; internal `reconcilePVC`, cache-PVC builder, `handleDeletion`.

### Dependencies
- koolna-operator controller: No dependencies (foundation). Self-contained within the operator module.

## Tasks

### Phase 0: Foundation
- [ ] Remove `controllerutil.SetControllerReference` from the workspace-PVC builder (`apps/koolna-operator/internal/controller/koolna_controller.go:362`) and the cache-PVC builder (`:412`) - Acceptance: `grep -n SetControllerReference internal/controller/koolna_controller.go` shows it only on Pod, Service, and ConfigMap, never on a PVC.
- [ ] Verify the finalizer is added on reconcile and removed only after `handleDeletion` succeeds; confirm `handleDeletion` deletes both PVCs iff `deletionPolicy == Delete` and does nothing for `Retain` - Acceptance: reading the reconcile entry + `handleDeletion` shows finalizer-gated cleanup with both policy branches.
- [ ] In `reconcilePVC` and `reconcileCachePVC`, when the existing PVC has an ownerReference to the Koolna, remove it and `Update` - Acceptance: an envtest that pre-creates a PVC with the ownerRef, reconciles, and asserts `len(pvc.OwnerReferences) == 0`.

### Phase 1: Core
- [ ] Add a unit/envtest assertion that a freshly reconciled workspace PVC has `len(pvc.OwnerReferences) == 0` (depends on: Phase 0) - Acceptance: the new test fails against the old ownerRef-setting code and passes after removal.
- [ ] Keep/adjust the existing Retain test so it still asserts the PVC is present after a Retain delete; add a Delete-policy test asserting the finalizer deletes it (depends on: Phase 0) - Acceptance: `make test` in `apps/koolna-operator` is green with both policy paths covered.
- [ ] Run `make manifests generate` if any type/marker changed (none expected) and add the CHANGELOG Fixed entry (depends on: Phase 1) - Acceptance: `git status` shows no uncommitted generated drift; CHANGELOG `[Unreleased]` has one Fixed bullet.

## Success Criteria

- With `deletionPolicy: Retain`, deleting a Koolna CR leaves its workspace PVC bound and its data intact (guaranteed by ownerRef absence, not by envtest's missing GC).
- With `deletionPolicy: Delete`, deleting a Koolna CR removes both PVCs via the finalizer.
- `make test` passes; no generated-manifest drift.
