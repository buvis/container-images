---
catchup: force
---

# Delete the dead webui type mirror and bind the phase union to the operator

## Problem

koolna-webui hand-mirrors the operator's CRD schema and phase constants, and both copies have drifted:

- `apps/koolna-webui/k8s/types.go` declares `KoolnaSpec`, `KoolnaStatus`, `Koolna` and `KoolnaList` with a flat `Resources` field and a phantom `status.message` that the operator never writes. No webui code uses these four types: the handlers read and write the CR through unstructured maps (`apps/koolna-webui/handlers/api.go:85-88`, and the `spec` map at `apps/koolna-webui/handlers/api.go:712-733`), and the only name they take from the package is `k8s.KoolnaGVR` (`apps/koolna-webui/k8s/client.go:15`). The file is dead code that looks like a contract, so it cannot break a create or patch path; it only misleads.
- The frontend TS phase union `KoolnaPhase` (`apps/koolna-webui/frontend/src/api/koolna.ts:1`) omits `Bootstrapping`, one of the operator's six named phases (`apps/koolna-operator/api/v1alpha1/koolna_types.go:125-130`). `phaseBadgeStyles` (`apps/koolna-webui/frontend/src/components/KoolnaList.tsx:16`) is a `Record<string, string>`, so a missing named phase compiles, and `badgeStyle` (`apps/koolna-webui/frontend/src/components/KoolnaList.tsx:26-28`) gives every unknown phase the bootstrapping style. That fallback is needed: while a pod boots, the operator reports the current bootstrap step as the phase (`phaseFromPodStatus` returns the pod annotation `koolna.buvis.net/bootstrap-step`, for example "Installing dotfiles"), so the type must keep its open string member. But a new named operator phase then also renders as bootstrapping, with no build error.

## Solution

Decided 2026-12-25: delete the dead types, keep no copy and add no Go drift test. Delete `apps/koolna-webui/k8s/types.go`. The handlers keep their string paths into the CR; a typed client would need the operator module (a different Go version and dependency graph) or a copy that nothing uses.

For the phases, commit a generated file `apps/koolna-webui/frontend/src/api/phases.gen.ts` that holds the six named operator phases, and a Go test in `apps/koolna-webui/k8s/` that reads the operator's phase constants and fails when the file differs; with the flag `-update` the same test writes the file. `KoolnaPhase` becomes the generated union plus the open string member (for the dynamic bootstrap steps). `phaseBadgeStyles` becomes a `Record` over the generated union, so a named phase with no style fails `npm run build`, which the image build runs. A build-time generator cannot work: the frontend Docker stage copies only `frontend/` (`apps/koolna-webui/Dockerfile:5-9`), so the operator source is not there.

CI has no webui Go test job (`.github/workflows/test.yaml` runs `go test` only for the operator), so the phase test runs in the loop and locally, not in CI. The missing-style check runs in CI through the image build.

## Requirements

### Must have
- `apps/koolna-webui/k8s/types.go` is deleted; no copy of the operator types exists in the webui module.
- `apps/koolna-webui/frontend/src/api/phases.gen.ts` holds exactly the operator's named phases, in the order of the constants: `Pending`, `PullingImage`, `Bootstrapping`, `Running`, `Suspended`, `Failed`.
- `go test -count=1 ./k8s/` in `apps/koolna-webui` fails when the operator's phase constants and the generated file differ, and prints the expected file content.
- A named phase with no entry in `phaseBadgeStyles` fails `npm run build`. A dynamic bootstrap step (any other string) still gets the bootstrapping style.

### Nice to have
- None.

## Implementation

### Module: webui dead type removal
- **Location**: `apps/koolna-webui/k8s/types.go` (deleted)
- **Responsibility**: remove the unused hand-mirrored types.
- **Exports**: none; `apps/koolna-webui/k8s/client.go` keeps `KoolnaGVR` and `NewClient`.

### Module: generated phase union
- **Location**: `apps/koolna-webui/frontend/src/api/phases.gen.ts` (new, committed), `apps/koolna-webui/k8s/phases_sync_test.go` (new), `apps/koolna-webui/frontend/src/api/koolna.ts`, `apps/koolna-webui/frontend/src/components/KoolnaList.tsx`
- **Responsibility**: bind the frontend's named phases to the operator constants. `phases.gen.ts` has exactly four lines: `// Code generated from apps/koolna-operator/api/v1alpha1/koolna_types.go. DO NOT EDIT.`, then `// Refresh in apps/koolna-webui: go test -count=1 ./k8s/ -run TestKoolnaPhaseUnionMatchesOperator -update`, then `export const KNOWN_KOOLNA_PHASES = ['Pending', 'PullingImage', 'Bootstrapping', 'Running', 'Suspended', 'Failed'] as const`, then `export type KnownKoolnaPhase = (typeof KNOWN_KOOLNA_PHASES)[number]`. The test `TestKoolnaPhaseUnionMatchesOperator` reads `../../koolna-operator/api/v1alpha1/koolna_types.go` (relative to the package directory), collects the string value of each constant declared as `KoolnaPhase<Name> KoolnaPhase = "<value>"` in file order, renders the four lines and compares them with `../frontend/src/api/phases.gen.ts`. On a difference it fails and prints the expected content; with the test flag `-update` it writes the file and passes.
- **Exports**: `KNOWN_KOOLNA_PHASES`, `KnownKoolnaPhase`; `KoolnaPhase` in `koolna.ts` as `KnownKoolnaPhase | (string & {})`.
- New symbols: `KNOWN_KOOLNA_PHASES`, `KnownKoolnaPhase`, `TestKoolnaPhaseUnionMatchesOperator`

### Dependencies
- webui dead type removal: No dependencies (foundation).
- generated phase union: No dependencies; independent of the Go deletion.

## Tasks

### Phase 0: Foundation
- [ ] Delete `apps/koolna-webui/k8s/types.go`. Premise: the file declares only `KoolnaSpec`, `KoolnaStatus`, `Koolna` and `KoolnaList`, and no code outside it names them; re-check with `rg -n '^(type|func|var|const)' apps/koolna-webui/k8s/types.go` (only the four types) and `rg -n 'k8s\.(KoolnaSpec|KoolnaStatus|KoolnaList|Koolna)\b' apps/koolna-webui -g '*.go'` (no line); skip and report when false (depends on: none) - Acceptance: `rg --files apps/koolna-webui/k8s` lists no `types.go`; `go build ./...` and `go vet ./...` pass in `apps/koolna-webui`; `go test ./handlers/` passes.
- [ ] Add `apps/koolna-webui/k8s/phases_sync_test.go` with `TestKoolnaPhaseUnionMatchesOperator` and commit `apps/koolna-webui/frontend/src/api/phases.gen.ts` as the module block defines them (depends on: none) - Acceptance: `go test -count=1 ./k8s/` passes in `apps/koolna-webui` (`-count=1` because the test reads files outside the module, which the Go test cache does not track); with `'Bootstrapping', ` removed from `phases.gen.ts` the test fails and prints the expected content; `go test -count=1 ./k8s/ -run TestKoolnaPhaseUnionMatchesOperator -update` then restores the file, and `git diff --stat` shows no change.

### Phase 1: Core
- [ ] In `apps/koolna-webui/frontend/src/api/koolna.ts:1`, import `KnownKoolnaPhase` from `./phases.gen` (a type import) and declare `export type KoolnaPhase = KnownKoolnaPhase | (string & {})`. In `apps/koolna-webui/frontend/src/components/KoolnaList.tsx`, type `phaseBadgeStyles` as `Record<KnownKoolnaPhase, string>`, add the entry `Bootstrapping: bootstrappingStyle` (declare `bootstrappingStyle` above the map), and keep the fallback in `badgeStyle` for a dynamic bootstrap step: `(phaseBadgeStyles as Record<string, string>)[phase] ?? bootstrappingStyle` (depends on: Phase 0 generated file) - Acceptance: `npm --prefix apps/koolna-webui/frontend run build` passes; with the `PullingImage` entry removed from `phaseBadgeStyles` the same command fails with a TypeScript error that names `PullingImage` (change reverted after the check); `npm --prefix apps/koolna-webui/frontend run lint` passes.

### Phase 2: Integration
- [ ] Run the checks of the whole change. This PRD changes nothing that a user sees (each phase keeps its badge style), so it adds no CHANGELOG entry (depends on: Phase 1) - Acceptance: `go build ./...`, `go vet ./...` and `go test -count=1 ./...` pass in `apps/koolna-webui`; `npm --prefix apps/koolna-webui/frontend run build` and `npm --prefix apps/koolna-webui/frontend run lint` pass; `rg -n "'Running' \| 'Pending'" apps/koolna-webui/frontend/src` returns nothing (the hand-written union is gone).

## Success Criteria

- `apps/koolna-webui/k8s/types.go` does not exist, and `go build ./...` passes in `apps/koolna-webui`.
- A new named phase constant in the operator makes `go test -count=1 ./k8s/` fail in `apps/koolna-webui` until `phases.gen.ts` is refreshed; after the refresh `npm run build` fails until `phaseBadgeStyles` has a style for it.
- Accepted limit: the handlers address CR fields by string path, so a renamed CRD field shows only in the handler tests or at run time. No type check covers it.
