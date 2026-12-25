---
catchup: force
---

# Operator: converge Pod/Service/Secret on spec drift

## Overview

### Problem Statement
The koolna-operator reconciles **create-only**: it creates children if absent and returns them untouched if present. `reconcilePod` returns `&pods.Items[0]` with no update (`apps/koolna-operator/internal/controller/koolna_controller.go:518,538-540`); `reconcilePVC` returns the existing PVC (`:334-336`); `reconcileService` returns the existing Service (`:427-430`). The only "update" path is suspend (delete the pod) / resume (recreate it).

Consequence: editing a live Koolna CR's `image`, `resources`, `storage`, or `sshPublicKey` does **nothing** until the user manually deletes the pod, yet `Status.CurrentBranch` reports the new spec branch the running pod is not on. This is the single most surprising behavior in the product and the plausible engine behind the controller's 37 fix-commits — every pod-spec fix historically needed a manual pod delete to even observe. A secondary defect compounds it: every reconcile error sets `Phase=Failed` and clears `PodName`/`IP` (`:197-207`), so a transient 409/AlreadyExists API error during suspend/resume flashes Failed in the webui while the pod is actually fine.

### Target Users
The koolna user editing an existing environment (change image, bump memory, rotate SSH key) and expecting Kubernetes-standard converge-to-spec behavior.

### Success Metrics
- Editing a pod-affecting spec field on a live CR causes the pod to be recreated to match, without a manual delete.
- Editing the Service converges via update.
- Transient reconcile errors no longer flash `Phase=Failed`; only terminal errors do.

## Functional Decomposition

### Capability: Converging reconciliation
Bring child resources into line with the CR spec on every reconcile.

#### Feature: Pod drift detection and recreate
- **Description**: When the desired pod spec differs from the running pod, recreate it.
- **Inputs**: the Koolna spec; the existing pod's recorded input hash.
- **Outputs**: a pod matching the current spec.
- **Behavior**: Compute `podInputHash(koolna, images)`, a SHA-256 hex digest of the `json.Marshal` encoding of a struct that holds exactly the inputs below, and store it as an annotation on the pod. On reconcile, if the hash differs, delete-and-recreate the pod (respecting suspend). Unchanged hash → no-op. Each input reaches `buildPodSpec` or `buildGitCloneInitContainer`:
  - `spec.image`: the main container image.
  - the resolved `podImages.GitClone` and `podImages.SessionManager`: from `spec.images` or the operator ConfigMap default.
  - `spec.repo` and `spec.branch`: init env `REPO_URL` and `REPO_BRANCH`, sidecar env `REPO_URL`.
  - `spec.gitSecretRef`: the git credential env references in the init container and the sidecar.
  - `spec.envSecretRef`: the `envFrom` entry on both containers.
  - `spec.dotfilesRepo`, `spec.dotfilesMethod`, `spec.dotfilesBareDir`, `spec.dotfilesCommand`: the dotfiles env of the main container.
  - `spec.initCommand`: env `INIT_COMMAND`.
  - `spec.shell`: env `KOOLNA_SHELL`.
  - `spec.sshPublicKey`: the sidecar copies `authorized_keys` only at start (`apps/koolna-session-manager/entrypoint.sh:143`), so a new key needs a new sidecar.
  - `spec.runAsUser`: init env `KOOLNA_UID` and `KOOLNA_GID`, main container `RunAsUser` and `RunAsGroup`.
  - `spec.resources.koolna` and `spec.resources.sessionManager`: container resources.
  - Left out of the hash, deliberately:
    - `spec.storage`, `spec.cacheSize`, `spec.cacheStorageClass`: they shape only the PVCs. A new pod does not resize or move a PVC, and `reconcilePVC` and `reconcileCachePVC` stay create-only, so hashing them would restart the pod for no effect.
    - `spec.suspended`: the suspend path deletes the pod; it is not drift.
    - `spec.deletionPolicy`: only `handleDeletion` reads it.
    - The contents of the Secrets that `spec.gitSecretRef` and `spec.envSecretRef` name: the hash covers the Secret names only, so a changed Secret value does not recreate the pod.
    - Status, metadata and server-populated fields: they change on their own and would cause pod churn.

#### Feature: Service convergence
- **Description**: The Service is updated in place when it drifts.
- **Inputs**: desired Service spec.
- **Outputs**: a Service matching desired.
- **Behavior**: Replace the create-only path with `controllerutil.CreateOrUpdate` (the pattern already used for the SSH ConfigMap at `:505`).

#### Feature: Transient-vs-terminal error classification
- **Description**: Only terminal errors set `Phase=Failed`.
- **Inputs**: reconcile error type.
- **Outputs**: preserved last-observed phase on transient errors; `Failed` only on terminal.
- **Behavior**: A new `isTransientError(err) bool` returns true when `apierrors.IsConflict`, `apierrors.IsAlreadyExists`, `apierrors.IsServerTimeout`, `apierrors.IsTooManyRequests` or `apierrors.IsTimeout` is true for the error. A transient error requeues: `Reconcile` returns it so controller-runtime retries with backoff, and `updateStatus` leaves `Phase`, `PodName` and `IP` as they are. Every other error is terminal and sets `Phase=Failed`, as today. Error kinds the controller handles today, unchanged by this PRD:
  - `apierrors.IsNotFound` on the Koolna `Get` (`apps/koolna-operator/internal/controller/koolna_controller.go:84`): the CR is gone, return with no requeue.
  - `apierrors.IsNotFound` on a child `Get` in `reconcilePVC`, `reconcileCachePVC`, `reconcileService` and `reconcileSSHConfigMap`: create the child; for the SSH ConfigMap with no key, do nothing.
  - `apierrors.IsNotFound` on a `Delete` in `reconcileSSHConfigMap` and the suspend path of `reconcilePod`, and on the PVC `Get` in `handleDeletion`: ignored.
  - `validateSpec` errors (bad repo, branch, dotfilesRepo, dotfilesMethod or sshPublicKey): terminal.
  - `resolveImage` errors (no git-clone or session-manager image configured): terminal.
  - `reconcileCredentials` errors: logged only, never returned (`apps/koolna-operator/internal/controller/koolna_controller.go:177-179`).
  - A failed status update in the deferred `updateStatus` call: returned to controller-runtime, which retries; it never feeds the classification.

## Structural Decomposition

### Repository Structure

```
apps/koolna-operator/internal/controller/
├── koolna_controller.go          # Maps to: all three features (reconcilePod :518, reconcileService :423, Reconcile error path :197)
└── koolna_controller_test.go     # Maps to: drift/converge regression tests
```

### Module: koolna-operator controller
- **Maps to capability**: Converging reconciliation
- **Responsibility**: Detect pod-input drift via an annotation hash and recreate; CreateOrUpdate the Service; classify errors.
- **Exports**: internal `reconcilePod`, `reconcileService`, `Reconcile` error handling; a new `podInputHash(koolna, images) string` helper; a new `isTransientError(err) bool` helper.
- New symbols: `podInputHash`, `isTransientError`, `apierrors.IsConflict`, `apierrors.IsServerTimeout`, `apierrors.IsTooManyRequests`, `apierrors.IsTimeout`, `TestPodInputHash_ChangesWithEachInput`, `TestPodInputHash_IgnoresExcludedFields`, `TestIsTransientError`

### Dependency Graph

### Foundation Layer (Phase 0)
No dependencies - built first.

- **podInputHash helper**: pure function over the spec + resolved images.

### Core Layer (Phase 1)
- **reconcilePod drift path**: Depends on [podInputHash]
- **reconcileService CreateOrUpdate**: Depends on [nothing]

### Integration Layer (Phase 2)
- **error classification + tests**: Depends on [reconcilePod drift path, reconcileService CreateOrUpdate]

## Implementation Phases

### Phase 0: Foundation
**Goal**: A stable hash of pod-spec inputs.

**Tasks**:
- [ ] Add `podInputHash(koolna, podImages) string` over exactly the inputs listed in Feature "Pod drift detection and recreate": `spec.image`, the resolved `podImages.GitClone` and `podImages.SessionManager`, `spec.repo`, `spec.branch`, `spec.gitSecretRef`, `spec.envSecretRef`, `spec.dotfilesRepo`, `spec.dotfilesMethod`, `spec.dotfilesBareDir`, `spec.dotfilesCommand`, `spec.initCommand`, `spec.shell`, `spec.sshPublicKey`, `spec.runAsUser`, `spec.resources.koolna`, `spec.resources.sessionManager` (no deps) - Acceptance: table test `TestPodInputHash_ChangesWithEachInput` shows the hash is stable across calls and changes when any one listed input changes; `TestPodInputHash_IgnoresExcludedFields` shows it does not change when `spec.storage`, `spec.cacheSize`, `spec.cacheStorageClass`, `spec.suspended` or `spec.deletionPolicy` changes.

### Phase 1: Core
**Goal**: Converge Pod and Service.

**Tasks**:
- [ ] Write the hash as a pod annotation in `buildPodSpec`/`reconcilePod`; on reconcile, if an existing pod's annotation differs from the current hash, delete it and recreate (respect `Suspended`) (depends on: Phase 0) - Acceptance: an envtest edits a CR's image, reconciles, and observes the pod recreated with the new image and hash annotation.
- [ ] Replace `reconcileService` create-only (`:423-430`) with `controllerutil.CreateOrUpdate` (depends on: none) - Acceptance: an envtest removes the `ssh` port from the live Service, reconciles, and observes both ports restored.

### Phase 2: Integration
**Goal**: Stop false Failed flashes; lock behavior with tests.

**Tasks**:
- [ ] Add `isTransientError(err) bool`, true for `apierrors.IsConflict`, `apierrors.IsAlreadyExists`, `apierrors.IsServerTimeout`, `apierrors.IsTooManyRequests` and `apierrors.IsTimeout`. In the error path of `updateStatus` (`:197-207`), a transient error leaves `Phase`, `PodName` and `IP` as they are and `Reconcile` returns it so controller-runtime requeues; every other error is terminal and sets `Phase=Failed` as today (depends on: Phase 1) - Acceptance: unit test `TestIsTransientError` returns true for an error built by each of the five predicates' `apierrors.New*` constructors and false for a `validateSpec` error and a plain `fmt.Errorf` error; an envtest injecting a conflict on pod create observes phase unchanged (not Failed) and a requeue.
- [ ] `make manifests generate`; add CHANGELOG Fixed/Changed entry describing "live spec edits now take effect" (depends on: Phase 1) - Acceptance: no generated drift; CHANGELOG updated in user terms.

**Exit Criteria**: live spec edits converge; Service converges; transient errors don't flash Failed; `make test` green.

## Test Strategy

### Critical Scenarios
- **Happy path**: create CR → edit `image` → reconcile → pod recreated to the new image; edit ports → Service updated.
- **Edge case**: no spec change → reconcile is a no-op (hash matches), pod not recreated.
- **Error case**: pod create returns conflict → phase preserved, requeue; suspend during drift → pod deleted, not recreated until resume.

## Risks

- **Unwanted pod churn** if the hash includes volatile fields. Mitigation: hash only user-controlled spec inputs, never status or server-populated fields; unit-test hash stability.
- **Recreate disrupts a live session** on every edit — this is inherent to pod-level immutability and is the correct, expected behavior; document it in the CHANGELOG so users know an edit restarts the environment.
- **Interaction with 00029**: this PRD lands after the PVC-ownerRef fix; recreating the pod must never touch the PVC. Mitigation: drift path deletes/recreates only the Pod.
- **A `spec.branch` or `spec.repo` edit recreates the pod but does not switch the checkout**: clone.sh skips the clone when `/workspace/.git` exists (`apps/koolna-git-clone/clone.sh:41-46`), so the workspace PVC keeps the old checkout. Switching the checkout is out of scope; this PRD only makes the pod env match the spec.
