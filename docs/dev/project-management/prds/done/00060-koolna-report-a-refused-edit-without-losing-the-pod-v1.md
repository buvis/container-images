---
catchup: force
---

# Koolna: a refused edit keeps the pod, its status and its shell

## Problem

PRD 00057 keeps the running pod when the API server refuses its replacement. Two gaps remain. Both are findings of `docs/dev/project-management/audit-results/agoge-2026-12-26-2.md` and both come from code of this branch.

- Finding 4: `clearsAfterDelete` treats each `exceeded quota` refusal as one that the delete clears. An edit that is larger than the whole quota is refused with the same text. The operator deletes the pod, and the new pod can never start. The error text does not tell the two cases apart.
- Finding 11: when the operator keeps the pod, `Reconcile` stops before the Service step, and `updateStatus` writes phase `Failed` with an empty pod name and IP. The webui then disables the shell of an environment that runs.

The webui does not show `status.lastError`. When the phase stays `Running`, the user would not see that the edit was refused.

## Solution

Never delete the pod for a quota refusal. An edit that needs the quota of the old pod then needs a suspend and a resume; the operator says so in the error. This replaces the quota rule of PRD 00057.

When the operator keeps a pod after a refused edit, it reports the phase, name and IP of that pod, sets `lastError` to the refusal, and still reconciles the Service. The webui shows `lastError` in the list.

## Requirements

### Must have
- `clearsAfterDelete` returns true only for no error and for AlreadyExists.
- For a Forbidden dry-run error with the text `exceeded quota`, the returned error wraps the original error and ends with `; suspend and resume the Koolna to replace the pod`. `apierrors.IsForbidden` stays true for it.
- After a terminal refusal with a kept pod, the status has: phase from `status.PhaseFromPodStatus`, the name and IP of the pod, `lastError` with the refusal, and a condition `Ready` that agrees with the phase. The Service exists. `Reconcile` still returns the error.
- A transient error still leaves the status as it is. Each other reconcile error, a foreign Service included, still gives phase `Failed` with an empty pod name and IP.
- `GET /api/koolnas` and `GET /api/koolnas/{name}` return `lastError` when it is not empty. The list shows it as text below the phase badge, in the table and in the mobile card.

### Nice to have
- None.

## Implementation

### Module: refused edit
- **Location**: `apps/koolna-operator/internal/controller/converge.go`, `apps/koolna-operator/internal/controller/koolna_controller.go`, `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`, `apps/koolna-operator/CHANGELOG.md`
- **Responsibility**: keep the pod on each refusal and report the state of that pod.
- **Exports**: none. `reconcilePod` returns the kept pod together with the error only for a refused replacement; each other error returns a nil pod, as today.

### Module: refusal in the webui
- **Location**: `apps/koolna-webui/handlers/api.go`, `apps/koolna-webui/handlers/api_test.go`, `apps/koolna-webui/frontend/src/api/koolna.ts`, `apps/koolna-webui/frontend/src/components/KoolnaList.tsx`, `apps/koolna-webui/CHANGELOG.md`
- **Responsibility**: pass `status.lastError` to the list and show it.
- **Exports**: the JSON field `lastError` (string, `omitempty`)

### Dependencies
- refused edit: No dependencies (foundation). The code of 00034, 00049 and 00057 is on this branch.
- refusal in the webui: No dependencies. `status.lastError` exists in the CRD.

## Tasks

### Phase 0: Foundation
- [ ] In `apps/koolna-operator/internal/controller/converge.go`, remove the quota case from `clearsAfterDelete`, correct its comments, and make `deleteDriftedPod` add the suspend hint to a quota refusal (no deps) - Acceptance: in `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`, the entry "quota Forbidden" moves from the table that deletes the pod to the table that keeps it. The test expects that the pod keeps its UID, that the recorder counts no delete and no create, that `apierrors.IsForbidden` is true and that the message contains `exceeded quota` and `suspend and resume`. The entry fails against the old code. The table that keeps the pod may compare with `MatchError(injected)` in place of `BeIdenticalTo(injected)`.
- [ ] In `apps/koolna-operator/internal/controller/koolna_controller.go`, return the kept pod from `reconcilePod` after a refused replacement, reconcile the Service in that case, return the refusal from `Reconcile`, and let `updateStatus` report the kept pod (depends on: the task above) - Acceptance: in `apps/koolna-operator/internal/controller/koolna_converge_drift_test.go`, the terminal entries of the table that keeps the pod assert a phase other than `Failed`, the pod name, and `lastError` equal to the returned error; a new test deletes the Service, runs a refused edit and finds the Service again. The test "marks the Koolna Failed when a same-named Service is foreign" and the table "marks the Koolna Failed on a terminal pod create error" pass unchanged.

### Phase 1: Core
- [ ] In `apps/koolna-webui/handlers/api.go`, add `LastError` with the tag `json:"lastError,omitempty"` to the response and fill it from `status.lastError`; add `lastError?: string` to the type in `apps/koolna-webui/frontend/src/api/koolna.ts`; show it below the phase badge in both views of `apps/koolna-webui/frontend/src/components/KoolnaList.tsx`, as React text, never as HTML (no deps) - Acceptance: a test in `apps/koolna-webui/handlers/api_test.go` finds the text in the list and in the single response, and finds no `lastError` key when the status has none; `go test ./...` passes in `apps/koolna-webui`; `npm run build` and `npm run lint` pass in `apps/koolna-webui/frontend`; `rg -c 'koolna.lastError' apps/koolna-webui/frontend/src/components/KoolnaList.tsx` prints 2 or more; `rg -n 'dangerouslySetInnerHTML' apps/koolna-webui/frontend/src` returns nothing.

### Phase 2: Integration
- [ ] Update the changelogs (depends on: Phase 1). In `apps/koolna-operator/CHANGELOG.md`, change the sentence of the first `### Changed` block in `[Unreleased]` that says "for anything but an exceeded quota": each refused or unchecked replacement keeps the pod, its phase and its Service, and an edit that needs the quota of the old pod needs a suspend and a resume. In `apps/koolna-webui/CHANGELOG.md`, add one bullet to the existing `### Fixed` block of `[Unreleased]`, prefixed `**koolna-webui**:`: the list shows why an environment failed or why an edit was refused - Acceptance: `rg -n 'anything but an exceeded quota' apps/koolna-operator/CHANGELOG.md` returns nothing; `sh .github/scripts/lint-changelog.sh apps/koolna-operator/CHANGELOG.md apps/koolna-webui/CHANGELOG.md` exits 0.

## Success Criteria

- No refused edit deletes a running pod, whatever the reason of the refusal is.
- After a refused edit, the shell button of a running environment stays active and the list shows the reason.
- The operator tests pass with the gate that 00057 used. No API type changes, so no generated file changes.
