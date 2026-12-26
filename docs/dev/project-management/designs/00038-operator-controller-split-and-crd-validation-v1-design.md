# Design: split koolna_controller.go and add CRD validation markers

PRD: `00038-operator-controller-split-and-crd-validation-v1.md`. Paths are relative to `apps/koolna-operator/`.

## Architecture fit

- `internal/controller`: orchestration only (reconcile, finalizer, child reconcilers, `validateSpec`, converge).
- `internal/podspec` (new): pure pod-spec builder. Imports `api/v1alpha1` and `internal/markers`, never `internal/controller`.
- `internal/status` (existing): gains the phase heuristics next to the condition helpers. Never imports `internal/controller`.
- `api/v1alpha1`: admission validation through kubebuilder markers. `validateSpec` stays as the second check.

## Module placement

| Path | Change |
|---|---|
| `internal/podspec/podspec.go` | new, moved code |
| `internal/podspec/podspec_test.go` | moved from `internal/controller/podspec_test.go` |
| `internal/status/phase.go` | new, moved code |
| `internal/status/phase_test.go` | moved from `internal/controller/phase_test.go` |
| `internal/controller/credentials.go` | new, `reconcileCredentials` moved (the PRD's optional item, do it) |
| `internal/controller/fixtures_test.go`, `names_test.go` | new |
| `internal/controller/koolna_controller.go`, `converge.go`, controller tests | edit |
| `api/v1alpha1/koolna_types.go`, `config/crd/bases/koolna.buvis.net_koolnas.yaml`, `CHANGELOG.md` | edit / regenerate |

`images.go` needs no edit: it names no moved symbol. The Dockerfile does `COPY . .`, so new packages need no change there.

## Interfaces & contracts

`package podspec` exports exactly:

```go
const WorkspaceVolumeName = "workspace"
const CacheVolumeName = "cache"
const SSHPubkeyVolumeName = "ssh-pubkey"
const SharedSecretName = "koolna-credentials"
const (
	DotfilesMethodNone    = "none"
	DotfilesMethodBareGit = "bare-git"
	DotfilesMethodClone   = "clone"
	DotfilesMethodCommand = "command"
)
type PodImages struct{ GitClone, SessionManager string }
type DotfilesConfig struct{ Repo, Method, BareDir, Command string }
func DotfilesConfigFromSpec(spec koolnav1alpha1.KoolnaSpec) DotfilesConfig
func ResolveRepoURL(raw string) string
func BuildPodSpec(koolna *koolnav1alpha1.Koolna, pvcName, cachePVCName string, dotfiles DotfilesConfig, images PodImages) *corev1.Pod
func BuildGitCloneInitContainer(koolna *koolnav1alpha1.Koolna, image string) corev1.Container
func BuildDotfilesEnvVars(cfg DotfilesConfig) []corev1.EnvVar
func AuthSecretName(koolna *koolnav1alpha1.Koolna) string
func SSHConfigMapName(koolna *koolnav1alpha1.Koolna) string
```

Unexported in `podspec`: `buildGitCredentialEnvVars`, `buildWorkspaceVolume`, `buildCacheVolume`, `resolveContainerResources`, `resolveRunAsUser`, `boolPtr`, `koolnaDefaultResources`, `sessionManagerDefaultResources`, `envDefaultsSecretName = "koolna-env-defaults"`.

Two consts are missing from the PRD's list: `sharedSecretName` and `envDefaultsSecretName`. `BuildPodSpec` uses both, and `podspec` cannot import the controller, so both move. `SharedSecretName` is exported because `reconcileCredentials` uses it. `finalizerName` stays in the controller. `AuthSecretName` is exported because the PRD's symbol list names it.

`package status` gains:

```go
func PhaseFromPodStatus(pod *corev1.Pod) koolnav1alpha1.KoolnaPhase
func ReadyConditionFor(phase koolnav1alpha1.KoolnaPhase) (metav1.ConditionStatus, string, string)
// unexported: isPullingImage, containerIsPulling
```

Stays in `internal/controller`: `validateSpec`, `validURLPattern`, `validLegacyPattern`, `validBranchPattern`, `workspacePVCName`, `cachePVCName`, all reconcilers. `podInputHash(koolna, images podspec.PodImages)`; `resolvePodImages` returns `(podspec.PodImages, error)`.

CRD markers in `koolna_types.go`, directly above the field:

```go
// +kubebuilder:validation:Pattern=`^(https://[^/]+/.+|[\w.-]+/[\w.-]+)$`   // Repo, and DotfilesRepo (with +optional)
// +kubebuilder:validation:Pattern=`^[\w./-]+$`                              // Branch
// +kubebuilder:validation:Enum=none;bare-git;clone;command                  // DotfilesMethod (with +optional)
```

(The trailing `//` notes above are not part of the markers.) JSON tags do not change.

Controller test fixtures (`fixtures_test.go`): `testGitCloneImage`, `testSessionManagerImage`, `sessionManagerContainerName`, `testEnvSecretRef`, `minimalKoolna`. `names_test.go` holds `TestCachePVCName`, unchanged.

Envtests that must change in `koolna_controller_test.go`: the contexts "invalid repo format", "invalid branch format", "invalid dotfilesRepo format" assert `apierrors.IsInvalid(k8sClient.Create(...))` (the file imports `k8s.io/apimachinery/pkg/api/errors` as `errors`) and make no reconcile call. A new context for `DotfilesMethod: "bogus"` does the same. New direct `validateSpec` cases: invalid branch, invalid dotfilesRepo.

Envtests the PRD missed, in `koolna_pvc_ownership_test.go`: "should not create PVCs when the spec fails validation" (branch `main; rm -rf /`) and the two `invalidRepo` entries of the legacy-owner-reference table. Their `Create` would now fail. They model a CR stored before the markers. Keep every assertion. Change only the setup: create a valid Koolna (the table keeps each entry's own `hasFinalizer`) and reconcile through a client that behaves like an API server with validation ratcheting over a stored invalid value:

```go
// storedBeforeMarkers returns a client that reads the Koolna with a spec that admission now rejects.
func storedBeforeMarkers(mutate func(*koolnav1alpha1.KoolnaSpec)) client.Client
```

built with `client.NewWithWatch` plus `interceptor.NewClient`, as `clientFailingOn` does; for a `*koolnav1alpha1.Koolna` it applies `mutate` after a successful `Get`; on `Update` it sends a deep copy that carries the stored spec (read with the base client), then copies the result back into the object and applies `mutate` again. So the no-finalizer path (finalizer added, PVCs released, validation fails) stays covered.

`podspec_test.go` keeps its own fixtures and constants unchanged; `fixtures_test.go` holds copies of the subset the controller tests still use. Signature: `func podInputHash(koolna *koolnav1alpha1.Koolna, images podspec.PodImages) string`.

Admission tests also assert that the error names the field (`spec.repo`, `spec.branch`, `spec.dotfilesRepo`, `spec.dotfilesMethod`).

## Data flow

Unchanged. `Reconcile` calls `validateSpec`, the child reconcilers, then `reconcilePod` calls `podspec.DotfilesConfigFromSpec` and `podspec.BuildPodSpec`. `updateStatus` calls `status.PhaseFromPodStatus` and `status.ReadyConditionFor`. New: the API server rejects malformed values before any reconcile. `podInputHash` hashes the same values in the same order, so no pod is recreated by this change.

## Reuse inventory

- `internal/status` (existing package): home for the phase heuristics; `BootstrappedCondition` stays as is.
- `internal/markers`: `markers.GitConfig`, `markers.BootstrapScript`, imported by `podspec` as the controller does today.
- `clientFailingOn` in `koolna_pvc_ownership_test.go`: interceptor pattern for `storedBeforeMarkers`.
- `+kubebuilder:validation:Pattern` markers on `KoolnaImages`: style to copy.
- Existing pod-spec package: nothing found, checked `rg --files` over `internal/`.

## Alternatives considered

1. Smallest diff: move only the pod builder into a second file of `internal/controller`. Gets under 800 lines, but the PRD requires packages, and a file boundary does not stop new coupling.
2. **Chosen:** `internal/podspec` plus phase code in `internal/status`, as the PRD states. The extra size buys a compiler-enforced boundary.
3. Also extract validation into `internal/validation` and child reconcilers into packages. Rejected: not in scope.

For the three missed envtests: (a) swap in values that admission accepts but `validateSpec` rejects, which edits assertions the PRD forbids editing; (b) delete the tests, which loses the migration coverage for stored invalid CRs; (c) **chosen:** the reading client, which keeps every assertion.

## Risks & edge cases

- Stored CRs with a now-invalid value: Kubernetes CRD validation ratcheting (on by default from 1.30) accepts updates that leave the bad field unchanged, so finalizer removal still works. On an older API server an update of such a CR is rejected. **Migration prerequisite:** the API server has CRD validation ratcheting enabled (Kubernetes 1.30 or later, not switched off). Before applying the new CRD, confirm it, or confirm that no stored Koolna violates the new patterns. State this prerequisite in the CHANGELOG bullet. The cluster version is not recorded in the repo and was not checked. Exposure without the prerequisite: the finalizer arrived on 2026-01-21 (82d7d37d) and every later reconcile adds it before validation and before `releasePVCs`, so only a Koolna that no operator since then has reconciled could be rejected before its PVCs are released. Rollback: apply the previous CRD YAML.

The ratcheting test client asserts that the outgoing spec on `Update` equals the simulated invalid spec before it substitutes the stored one.
- `dotfilesMethod: ""` or `dotfilesRepo: ""` written explicitly is now rejected (stated in the PRD). The webui omits empty values.
- Two copies of each regex (marker and `validateSpec`) can drift. Accepted: the repo rule is boundary plus helper.
- `make manifests` and `make generate` need `controller-gen`; if the session guard blocks it, the drift check is not run and must be reported, never claimed.
- Likely next changes: PRD 00049 (pod hash) touches `converge.go` only; PRD 00039 (webui type drift) imports `api/v1alpha1`, unaffected. `podspec` receives only the Koolna, so a builder that needs cluster data later needs a new parameter.

## Test strategy outline

- Move: existing tests are the net. `go build ./...`, `go vet ./...`, `make test`. Diff of moved tests shows only package, imports and renamed symbols.
- Markers: the four admission envtests fail against the old CRD and pass after `make manifests`.
- Migration: the rewritten ownership setups still assert release-before-validation and no PVC on invalid spec.
- `wc -l internal/controller/koolna_controller.go` under 800; `make lint` reports nothing new in changed files.

## Review log
- non-blocker: the forced finalizer means both invalid legacy entries now take the finalizer path; `test-legacy-invalid-sole` no longer covers "finalizer added before release".
- non-blocker: the setup edits in `koolna_pvc_ownership_test.go` are an exception to the PRD's "no other test line changes"; planning must state the exception in the task text.
- non-blocker: without `controller-gen` the CRD YAML cannot be regenerated, so the marker task is blocked, not merely unverified.
- question: ratcheting assumes API server 1.30 or later; the target cluster version is not recorded.
dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 3, question 1
- first codex run could not read files (nested sandbox); rerun with the material inlined.
- resolved blocker: PVC exposure on a server without ratcheting (argued in Risks); no-finalizer coverage kept through the ratcheting client. The dispatch 1 finalizer non-blocker is closed by the same change.
- non-blocker: also test accepted legacy `owner/repo` values and all four methods, and explicit empty strings through unstructured objects.
- non-blocker: rerun `make generate manifests` after staging and require no diff; an unavailable generator is an open acceptance check.
- question (fixture placement) and question (hash signature): clarified in Interfaces.
dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 3, question 2
- dispatch 3 blocker (ratcheting assumed, not required): closed after the dispatch by the reviewer's own first fix, an explicit migration prerequisite; the unsupported safety claim is narrowed. No further dispatch verified this edit.
- dispatch 3 non-blocker (test client could hide a spec change): adopted.
dispatch 3 (codex): cardinal-sin 0, blocker 1, non-blocker 1, question 0
