---
catchup: force
---

# Split koolna_controller.go and move validation to CRD markers

## Problem

`apps/koolna-operator/internal/controller/koolna_controller.go` is **1099 lines** — well past the repo's own 800-line cap — and holds 8 distinct concerns: reconcile orchestration + finalizer, four child reconcilers (PVC/Service/ConfigMap/Pod), credential merge, input validation, phase heuristics, status writing, and the pod-spec builder (~380 lines, `:566-1026`), plus naming helpers. This is a churn magnet by construction (the file has 108 total changes, 37 fixes). The good news: the hot paths are already pure functions with real unit tests (`apps/koolna-operator/internal/controller/podspec_test.go` 547 lines, `apps/koolna-operator/internal/controller/phase_test.go` 216 lines), so the split is mechanical, not risky.

Separately, input validation lives only in the controller (`:613-640`), so bad `repo`/`branch`/`dotfilesMethod` values are accepted by the API server and then Failed-loop in reconcile. The CRD has validation patterns only for `images.*`.

## Solution

Extract the pure, already-tested logic into focused packages — `internal/podspec` (pod-spec builder + helpers) and consolidate phase heuristics into the existing `internal/status` — leaving `apps/koolna-operator/internal/controller/koolna_controller.go` as thin orchestration under 800 lines. Add `+kubebuilder:validation:Pattern`/`Enum` markers to the CRD types so malformed input is rejected at admission instead of Failed-looping. This is a pure refactor (no behavior change) plus additive validation; it should land **after** 00034 (converging reconcile) so the split reorganizes the final reconcile logic, not an intermediate form.

## Requirements

### Must have
- `apps/koolna-operator/internal/controller/koolna_controller.go` is under the 800-line cap; the pod-spec builder and its helpers move to `internal/podspec`; phase heuristics live in `internal/status`.
- No behavior change: the existing `apps/koolna-operator/internal/controller/podspec_test.go` / `apps/koolna-operator/internal/controller/phase_test.go` (and controller envtests) pass with only the package clause, imports and exported-name renames changed; no assertion is edited (moved with their code), proving the extraction is behavior-preserving.
- CRD validation markers reject malformed values at admission: `repo` and `dotfilesRepo` Pattern `^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`, `branch` Pattern `^[\w./-]+$`, `dotfilesMethod` Enum `none;bare-git;clone;command`; `make manifests` regenerates the CRD YAML with the new patterns.
- `make generate` (deepcopy) and `make manifests` run clean with no uncommitted drift.

### Nice to have
- Move `reconcileCredentials` into its own file (it is namespace-level logic squatting in the per-CR loop) — structural only, no behavior change.

## Implementation

### Module: internal/podspec
- **Location**: `apps/koolna-operator/internal/podspec/`
- **Responsibility**: build the pod spec + container/volume/probe helpers (moved from `apps/koolna-operator/internal/controller/koolna_controller.go:566-1026`).
- **Exports**: `BuildPodSpec(...)` and its helpers; `apps/koolna-operator/internal/controller/podspec_test.go` moves with it.

### Module: internal/status (phase heuristics)
- **Location**: `apps/koolna-operator/internal/status/`
- **Responsibility**: absorb `phaseFromPodStatus`/pulling/OOM heuristics alongside the existing condition helpers.
- **Exports**: phase-computation functions; `apps/koolna-operator/internal/controller/phase_test.go` moves with it.

### Module: CRD validation markers
- **Location**: `apps/koolna-operator/api/v1alpha1/koolna_types.go`
- **Responsibility**: declare admission-time validation on constrained fields.
- **Exports**: the generated CRD OpenAPI schema (via `make manifests`).

### Dependencies
- internal/podspec: No dependencies (foundation) — pure move.
- internal/status: No dependencies — pure move.
- CRD validation markers: No dependencies; independent additive change.

## Tasks

### Phase 0: Foundation
- [ ] Move the pod-spec builder + helpers (`apps/koolna-operator/internal/controller/koolna_controller.go:566-1026`) into `internal/podspec/`, moving `apps/koolna-operator/internal/controller/podspec_test.go` with them; update call sites - Acceptance: `go build ./...` and `make test` pass with only the package clause, imports and exported-name renames changed in the tests; no assertion is edited; `wc -l koolna_controller.go` drops well below 800.
- [ ] Consolidate phase heuristics into `internal/status/`, moving `apps/koolna-operator/internal/controller/phase_test.go` - Acceptance: `make test` green; controller imports the status package for phase computation.

### Phase 1: Core
- [ ] Add `+kubebuilder:validation:Pattern`/`Enum` markers to `koolna_types.go`: `repo` and `dotfilesRepo` Pattern `^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`, `branch` Pattern `^[\w./-]+$`, `dotfilesMethod` Enum `none;bare-git;clone;command`, then `make manifests` (depends on: none) - Acceptance: the regenerated CRD YAML contains the new patterns; an envtest applying a malformed CR is rejected at admission (not Failed-looped).
- [ ] Optionally move `reconcileCredentials` to its own file (depends on: Phase 0) - Acceptance: no behavior change; `make test` green.

### Phase 2: Integration
- [ ] Run `make generate manifests test lint`; ensure zero generated drift and green lint (depends on: Phase 1) - Acceptance: `git status` clean of generated files; `make lint` passes; add a CHANGELOG Changed entry (refactor + stricter admission validation).

## Success Criteria

- `apps/koolna-operator/internal/controller/koolna_controller.go` is under 800 lines and reads as orchestration.
- Pod-spec and phase logic live in their own tested packages; all pre-existing tests pass with only the package clause, imports and exported-name renames changed; no assertion is edited.
- Malformed CR fields are rejected at admission, not after a reconcile Failed-loop.
- No generated-manifest/deepcopy drift.
