---
catchup: force
---

# Eliminate operator↔webui type and phase drift

## Problem

koolna-webui hand-mirrors the operator's CRD schema and phase constants, and the copies have already diverged:

- `apps/koolna-webui/k8s/types.go:17` still declares the **flat pre-rename** `Resources` `corev1.ResourceRequirements` shape, not the current `{koolna, sessionManager}` structure, and `:24` declares a phantom `status.message` field the operator never writes. When the unreleased `session-manager`→`sessionManager` rename ships, this copy breaks the create/patch path.
- The frontend TS phase union `KoolnaPhase` (`apps/koolna-webui/frontend/src/api/koolna.ts:1`) omits `Bootstrapping`, one of the operator's six phases (`apps/koolna-operator/api/v1alpha1/koolna_types.go:125-130`). It survives only because `badgeStyle` (`apps/koolna-webui/frontend/src/components/KoolnaList.tsx:27`) falls back to `bootstrappingStyle` for any unknown phase — so a future new phase silently renders blue.

Every CRD change costs a hand-edit in webui that nobody checks, and the drift is invisible until runtime.

## Solution

The drift is structural, not cosmetic. Keep a committed copy of the operator API types inside the webui module: `apps/koolna-webui/k8s/koolna_types.go` is `apps/koolna-operator/api/v1alpha1/koolna_types.go` with only the package clause changed to `package k8s`, and the hand-mirrored `apps/koolna-webui/k8s/types.go` is deleted. The test file `apps/koolna-webui/k8s/koolna_types_sync_test.go` fails when the copy differs from the operator source and prints the refresh command, run from the repo root: `sed 's/^package v1alpha1/package k8s/' apps/koolna-operator/api/v1alpha1/koolna_types.go > apps/koolna-webui/k8s/koolna_types.go`. This needs no Dockerfile, build-context or workflow change: the webui image builds from `apps/koolna-webui` alone and its Dockerfile copies `k8s/`, so a go.mod `replace` to `../koolna-operator` could not build there, while the copy can. The copy also avoids the Go version gap: webui is `go 1.25.5` and the operator module is `go 1.26.0`, so importing the operator module would force webui to `go 1.26.0` and pull the operator's dependency graph into webui's `go.mod`; the copy compiles under webui's own `go.mod` with the `k8s.io/api` and `k8s.io/apimachinery` versions webui already requires. CI has no webui Go test job (`.github/workflows/test.yaml` runs `go test` only for the operator), so the drift test runs in the loop and locally, not in CI. For the TS side, generate the phase union from the operator's Go constants (or a single shared JSON) at build time so it cannot drift.

## Requirements

### Must have
- webui no longer hand-declares `KoolnaSpec`/`KoolnaStatus`: `apps/koolna-webui/k8s/types.go` is deleted, and the types come from `apps/koolna-webui/k8s/koolna_types.go`, a committed copy of the operator's `v1alpha1` types file with only the package clause changed.
- The phantom `status.message` and the stale flat `Resources` shape are gone (they come from the copied operator types, which are correct).
- The frontend phase union is generated from the operator's phase constants (codegen step or a committed generated file with a check), covering all six phases including `Bootstrapping`.
- An operator CRD change that is not copied makes `go test ./k8s/` in `apps/koolna-webui` fail; after the refresh, webui code that uses a field that no longer exists fails to compile. Drift becomes a test or build failure, not a runtime surprise.

### Nice to have
- A tiny CI check or Makefile target that regenerates the TS union and fails if it is stale.

## Implementation

### Module: webui Go types copy
- **Location**: `apps/koolna-webui/k8s/koolna_types.go` (new committed copy), `apps/koolna-webui/k8s/koolna_types_sync_test.go` (new drift test), `apps/koolna-webui/k8s/types.go` (deleted), call sites
- **Responsibility**: keep a committed copy of the operator `v1alpha1` types file in the webui module and fail a test when it drifts from `apps/koolna-operator/api/v1alpha1/koolna_types.go`.
- **Exports**: the shared `Koolna`/`KoolnaSpec`/`KoolnaStatus` types.
- New symbols: `TestKoolnaTypesCopyMatchesOperator`

### Module: webui TS phase union codegen
- **Location**: `apps/koolna-webui/frontend/` build + `src/api/koolna.ts`
- **Responsibility**: derive the phase union from operator constants.
- **Exports**: the generated `KoolnaPhase` TS type.

### Dependencies
- webui Go types copy: No dependencies (foundation).
- webui TS phase union codegen: No dependencies; independent of the Go change.

## Tasks

### Phase 0: Foundation
- [ ] Add `apps/koolna-webui/k8s/koolna_types.go`, a committed copy of `apps/koolna-operator/api/v1alpha1/koolna_types.go` with only the package clause changed to `package k8s`. Create it, and refresh it later, from the repo root with `sed 's/^package v1alpha1/package k8s/' apps/koolna-operator/api/v1alpha1/koolna_types.go > apps/koolna-webui/k8s/koolna_types.go` (depends on: none) - Acceptance: `diff <(sed 's/^package v1alpha1/package k8s/' apps/koolna-operator/api/v1alpha1/koolna_types.go) apps/koolna-webui/k8s/koolna_types.go` prints nothing.
- [ ] Delete `apps/koolna-webui/k8s/types.go`: its four hand-mirrored types (`KoolnaSpec`, `KoolnaStatus`, `Koolna`, `KoolnaList`), with the phantom `status.message` and the flat `Resources`, now come from the copy; fix any call sites. Premise: `apps/koolna-webui/k8s/types.go` declares only these four types; re-check with `rg -n '^(type|func|var|const)' apps/koolna-webui/k8s/types.go` before deleting, and skip and report when it holds anything else (depends on: the copy) - Acceptance: `rg -n 'type KoolnaSpec' apps/koolna-webui/k8s` shows only `apps/koolna-webui/k8s/koolna_types.go`; `rg -n Message apps/koolna-webui/k8s/koolna_types.go` returns nothing; `go build ./...` in `apps/koolna-webui` passes.
- [ ] Add `apps/koolna-webui/k8s/koolna_types_sync_test.go` with `TestKoolnaTypesCopyMatchesOperator`: it reads `../../koolna-operator/api/v1alpha1/koolna_types.go` (relative to the package directory), replaces the package clause with `package k8s`, and fails when the result differs from `koolna_types.go`; the failure message prints the refresh command (depends on: the copy) - Acceptance: `go test ./k8s/` in `apps/koolna-webui` passes; with one field renamed in the copy it fails (the rename is reverted after the check).

### Phase 1: Core
- [ ] Add a codegen step producing the TS phase union from the operator phase constants (or a shared JSON), covering all six phases (depends on: none) - Acceptance: `koolna.ts` `KoolnaPhase` includes `Bootstrapping`; regenerating is idempotent.
- [ ] Verify `KoolnaList.tsx` styling still handles all phases explicitly where intended (depends on: Phase 1 union) - Acceptance: no phase renders via the unknown-fallback unintentionally.

### Phase 2: Integration
- [ ] Optional Makefile/CI staleness check for the TS union; CHANGELOG Changed entry (depends on: Phase 1) - Acceptance: entry added.

## Success Criteria

- webui uses a tested copy of the operator's Go types; the flat-Resources and phantom-message drift is gone.
- The TS phase union is generated and complete; a new operator phase can't silently render as bootstrapping.
- The next CRD change fails `go test ./k8s/` in `apps/koolna-webui` until the copy is refreshed, instead of breaking at runtime.
