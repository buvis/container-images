---
catchup: force
---

# Extract the duplicated CI build jobs into one reusable workflow

## Problem

The image build+goss pipeline exists as **four near-identical ~100-line copies**: `build-base` and `build-stack` in both `.github/workflows/test.yaml` (`:91-160`, `:162-236`) and `.github/workflows/release.yaml` (`:83-182`, `:198-296`). The goss v0.3.16 curl-install is repeated 4× (and fetched with **no integrity check** — contrast the cargo-binstall install, which is sha256-verified). This duplication is the churn engine behind `release.yaml`'s 114 changes: every pipeline fix (changelog-push race, tag-exists guard, jq/quoting) had to land in multiple blocks, and 19 pinned `uses:` lines mean every Renovate action bump rewrites the file.

## Solution

Extract one reusable workflow (GitHub Actions trigger workflow_call) or composite action that takes `category`/`container` (and a `push` boolean) inputs and encapsulates the build + goss steps once. `test.yaml` calls it with `push: false`, `release.yaml` with `push: true`. Single-source the goss version and add a `sha256sum -c` on the goss/dgoss download. This is a behavior-preserving refactor whose payoff is that the next pipeline fix lands once.

## Requirements

### Must have
- One reusable workflow or composite action encapsulates build-base/build-stack (parameterized by category/container and push-or-not); `test.yaml` and `release.yaml` call it instead of duplicating ~100-line blocks.
- The goss/dgoss binary download is integrity-checked (`sha256sum -c` against a pinned hash), matching the cargo-binstall precedent.
- No behavior change: PR builds still `push: false`, release still pushes and tags; the required "Test" gate contract is unchanged.
- Third-party actions remain SHA-pinned; the reusable workflow centralizes them so a Renovate bump touches one place.

### Nice to have
- Fold the goss version into a single input/default so a bump is one edit.

## Implementation

### Module: reusable build workflow
- **Location**: `.github/workflows/build-image.yaml` (trigger workflow_call) or `.github/actions/build-image/action.yaml` (composite)
- **Responsibility**: build one image (+goss) with push-or-not, integrity-checked goss.
- **Exports**: the callable workflow/action interface (inputs: category, container, push).

### Module: test.yaml / release.yaml callers
- **Location**: `.github/workflows/test.yaml`, `.github/workflows/release.yaml`
- **Responsibility**: call the reusable unit in the dynamic matrix instead of inlining build steps.
- **Exports**: unchanged job names (esp. the "Test" gate contract).

### Dependencies
- reusable build workflow: No dependencies (foundation).
- callers: Depend on [reusable build workflow].

## Tasks

### Phase 0: Foundation
- [ ] Create the reusable workflow_call workflow (or composite action) with category/container/push inputs, encapsulating the current build+goss steps; add `sha256sum -c` on the goss download - Acceptance: the reusable unit builds a single image and runs goss when a goss.yaml exists; goss download is hash-verified.

### Phase 1: Core
- [ ] Replace the `build-base`/`build-stack` bodies in `test.yaml` with calls to the reusable unit (`push: false`), preserving the matrix and job names (depends on: Phase 0) - Acceptance: `test.yaml` no longer inlines the ~100-line build; the "Test" gate + matrix behavior unchanged.
- [ ] Replace the `build-base`/`build-stack` bodies in `release.yaml` with calls (`push: true`), preserving tagging/changelog jobs (depends on: Phase 0) - Acceptance: `release.yaml` build blocks are single calls; release/tag logic untouched.

### Phase 2: Integration
- [ ] Confirm parity between the reusable unit and the old inline steps (depends on: Phase 1) - Acceptance: yamllint passes and the reusable workflow's inputs/steps match the prior build+goss behavior (matrix membership, push flag, goss invocation present via grep); behavioral confirmation (docs-only PR skips builds, base→stack cascade, goss runs) is deferred to the next CI run.

## Success Criteria

- The build pipeline is defined once; a future fix lands in one place, not four.
- goss/dgoss downloads are integrity-checked.
- `release.yaml` and `test.yaml` shrink substantially with no behavior change; the required "Test" gate still works.
