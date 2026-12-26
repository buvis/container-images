---
catchup: force
---

# Split koolna_controller.go and move validation to CRD markers

## State of the branch (2026-12-26)

An earlier run built the refactor and stopped, because `make manifests` was refused. The refactor is in aaba0834, 30c068c1 and 47035a1b. The validation markers with their tests, and the generated CRD, are in the commit "feat(koolna-operator)!: validate repo, branch and dotfiles fields at admission".

Do not build a task again when its acceptance already passes: check it and close it. The user ran `make manifests generate fmt` outside the sandbox for that commit. `make test` and each make target that downloads controller-gen are refused in the loop: use the test gate of PRDs 00034, 00049 and 00057. No API type changes after that commit, so nothing needs a new generation. The review covers all the commits above, because none of them had a review.

## Problem

`apps/koolna-operator/internal/controller/koolna_controller.go` is over 1100 lines (1125 on the batch branch on 2026-12-25, before PRD 00034 was complete), well past the repo's own 800-line cap, and holds 8 distinct concerns: reconcile orchestration + finalizer, four child reconcilers (PVC/Service/ConfigMap/Pod), credential merge, input validation, phase heuristics, status writing, and the pod-spec builder with its helpers (about 430 lines), plus naming helpers. This is a churn magnet by construction (the file has 108 total changes, 37 fixes). The good news: the hot paths are already pure functions with real unit tests (`apps/koolna-operator/internal/controller/podspec_test.go`, `apps/koolna-operator/internal/controller/phase_test.go`), so the split is mechanical, not risky.

Separately, input validation lives only in the controller (`validateSpec`), so bad `repo`/`branch`/`dotfilesMethod` values are accepted by the API server and then Failed-loop in reconcile. The CRD has validation patterns only for `images.*`.

## Solution

Extract the pure, already-tested logic into focused packages: `internal/podspec` (pod-spec builder + helpers) and the phase heuristics into the existing `internal/status`, leaving `apps/koolna-operator/internal/controller/koolna_controller.go` as orchestration under 800 lines. Add `+kubebuilder:validation:Pattern`/`Enum` markers to the CRD types so malformed input is rejected at admission instead of Failed-looping. `validateSpec` stays in the controller as the second check (repo guardrail: validate at the boundary and at the helper). The move changes no behavior; the markers add admission validation. This PRD runs after 00034 (converging reconcile) and 00037 (marker constants), so the split reorganizes the final reconcile logic, not an intermediate form.

## Requirements

### Must have
- `apps/koolna-operator/internal/controller/koolna_controller.go` is under the 800-line cap; the pod-spec builder and its helpers move to `internal/podspec`; phase heuristics live in `internal/status`.
- What moves is decided by symbol, not by line range (the rules are in the module blocks). `internal/podspec` and `internal/status` never import `internal/controller`.
- No behavior change in the moved code. A moved test keeps each assertion; only its package clause, its imports and the names of moved symbols change. The allowed test changes are listed in the tasks, and no other test line changes.
- CRD validation markers reject malformed values at admission: `repo` and `dotfilesRepo` Pattern `^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`, `branch` Pattern `^[\w./-]+$`, `dotfilesMethod` Enum `none;bare-git;clone;command`; `make manifests` regenerates the CRD YAML with the new patterns. The optional fields `dotfilesRepo` and `dotfilesMethod` keep `omitempty`: an absent field passes, an explicit empty string (`dotfilesMethod: ""` in hand-written YAML) is rejected from now on. The webui never writes an empty value (`apps/koolna-webui/handlers/api.go:724-729` sets each field only when it is not empty).
- `make generate` (deepcopy) and `make manifests` run clean with no uncommitted drift.

### Nice to have
- Move `reconcileCredentials` into its own file `apps/koolna-operator/internal/controller/credentials.go` (it is namespace-level logic in the per-CR loop). Structural only, no behavior change.

## Implementation

### Module: internal/podspec
- **Location**: `apps/koolna-operator/internal/podspec/podspec.go`, `apps/koolna-operator/internal/podspec/podspec_test.go`; the callers `apps/koolna-operator/internal/controller/koolna_controller.go`, `apps/koolna-operator/internal/controller/converge.go`, `apps/koolna-operator/internal/controller/images.go` and the test files of that directory.
- **Responsibility**: build the pod spec. These symbols move out of `apps/koolna-operator/internal/controller/koolna_controller.go`: `buildPodSpec`, `buildGitCloneInitContainer`, `buildDotfilesEnvVars`, `buildGitCredentialEnvVars`, `buildWorkspaceVolume`, `buildCacheVolume`, `resolveContainerResources`, `resolveRunAsUser`, `resolveRepoURL`, `boolPtr`, the types `podImages` and `dotfilesConfig`, `dotfilesConfigFromSpec`, the consts `workspaceVolumeName`, `cacheVolumeName`, `sshPubkeyVolumeName` and the four `dotfilesMethod` consts, the vars `koolnaDefaultResources` and `sessionManagerDefaultResources`, and the two naming helpers that `buildPodSpec` calls, `authSecretName` and `sshConfigMapName`. These stay in `internal/controller`: `validateSpec` with `validURLPattern`, `validLegacyPattern` and `validBranchPattern`, the naming helpers `workspacePVCName` and `cachePVCName`, every reconciler, and `converge.go` of PRD 00034 (`podInputHash` takes the moved image type by its new name).
- **Exports**: a moved symbol that `internal/controller` (code or tests) still names is exported under its old name with an upper-case first letter: `BuildPodSpec`, `PodImages`, `DotfilesConfig`, `DotfilesConfigFromSpec`, `ResolveRepoURL`, `AuthSecretName`, `SSHConfigMapName`, `DotfilesMethodNone` and so on. A moved symbol that only `podspec` uses stays unexported.
- New symbols: `podspec`, `BuildPodSpec`, `PodImages`, `DotfilesConfig`, `DotfilesConfigFromSpec`, `ResolveRepoURL`, `AuthSecretName`, `SSHConfigMapName`, `DotfilesMethodNone`

### Module: internal/status (phase heuristics)
- **Location**: `apps/koolna-operator/internal/status/phase.go`, `apps/koolna-operator/internal/status/phase_test.go`
- **Responsibility**: hold `phaseFromPodStatus`, `isPullingImage`, `containerIsPulling` and `readyConditionFor` beside the existing condition helpers. `internal/controller` already imports this package.
- **Exports**: `PhaseFromPodStatus` and `ReadyConditionFor` (called by `updateStatus`); `isPullingImage` and `containerIsPulling` stay unexported. `apps/koolna-operator/internal/controller/phase_test.go` moves with them.
- New symbols: `PhaseFromPodStatus`, `ReadyConditionFor`

### Module: CRD validation markers
- **Location**: `apps/koolna-operator/api/v1alpha1/koolna_types.go`, `apps/koolna-operator/internal/controller/koolna_controller_test.go`, `apps/koolna-operator/CHANGELOG.md`
- **Responsibility**: declare admission-time validation on constrained fields.
- **Exports**: the generated CRD OpenAPI schema (via `make manifests`).

### Dependencies
- internal/podspec: No dependencies (foundation). Pure move.
- internal/status: No dependencies. Pure move.
- CRD validation markers: No dependencies; independent additive change.

## Tasks

### Phase 0: Foundation
- [ ] Move the symbols that the `internal/podspec` module block lists into `apps/koolna-operator/internal/podspec/podspec.go`, export the ones `internal/controller` still names, and update the callers. Move `apps/koolna-operator/internal/controller/podspec_test.go` to `apps/koolna-operator/internal/podspec/podspec_test.go` (package `podspec`). Allowed test changes: the package clause, the imports and the new names of moved symbols; `TestCachePVCName` stays in `internal/controller` (new file `apps/koolna-operator/internal/controller/names_test.go`) because `cachePVCName` stays; the fixtures of that test file that other controller test files use (`testGitCloneImage`, `testSessionManagerImage`, `sessionManagerContainerName`, `testEnvSecretRef`, `minimalKoolna`, `containerByName`, only those that are used) get a copy in the new file `apps/koolna-operator/internal/controller/fixtures_test.go`; the controller test files add the `podspec.` qualifier where they call a moved symbol - Acceptance: `go build ./...` and `go vet ./...` pass in `apps/koolna-operator`; `rg -n '^func (buildPodSpec|buildGitCloneInitContainer|resolveRepoURL|authSecretName)' apps/koolna-operator/internal/controller` returns nothing; `rg -n 'internal/controller' apps/koolna-operator/internal/podspec` returns nothing; `rg -n '^func validateSpec' apps/koolna-operator/internal/controller/koolna_controller.go` matches; `wc -l apps/koolna-operator/internal/controller/koolna_controller.go` prints less than 800; `git diff` of the moved test shows no changed `if`, `Expect` or `t.Error` condition.
- [ ] Move `phaseFromPodStatus`, `isPullingImage`, `containerIsPulling` and `readyConditionFor` into `apps/koolna-operator/internal/status/phase.go` and move `apps/koolna-operator/internal/controller/phase_test.go` to `apps/koolna-operator/internal/status/phase_test.go` (package `status`), with the same allowed test changes - Acceptance: `rg -n 'func (phaseFromPodStatus|readyConditionFor|isPullingImage|containerIsPulling)' apps/koolna-operator/internal/controller` returns nothing; `updateStatus` calls `PhaseFromPodStatus` and `ReadyConditionFor` of the `status` package; `go build ./...` passes.

### Phase 1: Core
- [ ] Add `+kubebuilder:validation:Pattern`/`Enum` markers to `apps/koolna-operator/api/v1alpha1/koolna_types.go`: `repo` and `dotfilesRepo` Pattern `^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`, `branch` Pattern `^[\w./-]+$`, `dotfilesMethod` Enum `none;bare-git;clone;command` (write each Pattern in backquotes, like the `images` markers), then run `make manifests`. Three envtests in `apps/koolna-operator/internal/controller/koolna_controller_test.go` create a Koolna with an invalid value, expect `Create` to succeed and then expect a reconcile error: the contexts "When Koolna has invalid repo format", "When Koolna has invalid branch format" and "When Koolna has invalid dotfilesRepo format". With the markers `Create` fails, so these three tests are the one exception to "no assertion is edited": each now asserts that `k8sClient.Create` returns an error for which `apierrors.IsInvalid` is true, and makes no reconcile call. Add one envtest for `dotfilesMethod: "bogus"` with the same assertion. `validateSpec` keeps its direct unit coverage (the contexts "When validating spec with URLs" and "When validating spec fields"); add direct `validateSpec` cases for an invalid branch and an invalid dotfilesRepo there, because the envtests no longer reach it (depends on: none) - Acceptance: `rg -n 'Pattern|Enum' apps/koolna-operator/api/v1alpha1/koolna_types.go` shows the four new markers; `rg -n 'bare-git' apps/koolna-operator/config/crd/bases` matches; the four admission envtests pass and fail against the old CRD (they are the regression tests of this change).
- [ ] Optionally move `reconcileCredentials` to `apps/koolna-operator/internal/controller/credentials.go` (depends on: Phase 0) - Acceptance: no behavior change; `go build ./...` passes.

### Phase 2: Integration
- [ ] Run `make generate manifests test lint` in `apps/koolna-operator` and add one bullet to `apps/koolna-operator/CHANGELOG.md` under the existing `### Changed` block of `[Unreleased]`, prefixed `**koolna-operator**:`: admission now rejects a malformed `repo`, `branch`, `dotfilesRepo` or `dotfilesMethod`, also an explicit empty `dotfilesMethod` or `dotfilesRepo`. `[Unreleased]` already has duplicate `### Added` and `### Changed` blocks (PRD 00041 merges them): append to the first `### Changed` block and add no heading (depends on: Phase 1) - Acceptance: `make test` passes; `make lint` reports no new finding in the files this PRD changes; `git status --short` shows no change after `make generate manifests`; `rg -c '^### ' apps/koolna-operator/CHANGELOG.md` prints the same count as before the change.

## Success Criteria

- `wc -l apps/koolna-operator/internal/controller/koolna_controller.go` prints less than 800.
- Pod-spec and phase logic live in their own tested packages; no assertion of a moved test changed, and the only edited assertions are in the three named envtests.
- A Koolna with a malformed `repo`, `branch`, `dotfilesRepo` or `dotfilesMethod` is rejected at admission, not after a reconcile Failed-loop.
- No generated-manifest/deepcopy drift.
