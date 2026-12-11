# Repo hygiene and topology documentation

## Problem

The repo carries stale docs and dead artifacts that create onboarding friction and waste CI:

- **README lists 6 of 20 images** and there is no committed doc describing the koolna topology (operator ↔ webui ↔ session-manager ↔ git-clone ↔ base chain). The only place that topology lives is the gitignored `dev/local/project-capsule.md`.
- **koolna-cache is dead but maintained.** The operator stopped wiring the squid proxy into koolna pods in 6fef8d2 (`apps/koolna-operator/internal/controller/koolna_controller_test.go:1568` asserts no `HTTP_PROXY`), and nothing outside `apps/koolna-cache/` consumes it — yet CI rebuilds it on every base bump.
  Its README still falsely claims, at `apps/koolna-cache/README.md:9`, "the koolna-operator mounts this ConfigMap into pods and sets proxy env vars."
- **Dead CI/config artifacts**: `apps/koolna-operator/.github/workflows/{test.yml,test-e2e.yml}` and `apps/exchanger/.github/workflows/ci.yml` are nested workflows GitHub never runs (root `test.yaml` already runs operator Go tests); `.github/yamllint.config.yaml:11` ignores `apps/sw-factory/`, a directory that doesn't exist; `apps/koolna-operator/.ci-trigger` (a bare date string) is referenced by nothing.
- **clara's `backend/uploads/`** (11 dummy fixtures) is committed and **not gitignored**, so a real deployment's user uploads would be one `git add .` from history.

## Solution

Regenerate the README as a complete image table, add one `ARCHITECTURE.md` describing the koolna ecosystem topology (promoting the accurate content from the capsule), retire koolna-cache by deleting the app dir + its `deploy/` and every CI/dep-map reference (the audit confirmed no in-repo consumer and the maintainer confirmed no out-of-repo cluster uses it), delete the dead workflow/config artifacts, and gitignore clara's uploads dir (removing the committed fixtures from tracking).

## Requirements

### Must have
- README lists every remaining image (19 after koolna-cache is deleted) (apps + base) with a one-line purpose each; a committed `ARCHITECTURE.md` (or `docs/`) describes the koolna topology and data flow.
- koolna-cache is retired: the app dir + `deploy/` deleted and every CI/dep-map/matrix reference removed.
- The dead nested workflows, the `sw-factory` yamllint ghost line, and `.ci-trigger` are deleted.
- `apps/clara/backend/uploads/` is gitignored and its 11 tracked fixtures removed from the index (`git rm -r --cached`); clara is otherwise left frozen (no feature changes).

### Nice to have
- A note in `ARCHITECTURE.md` recording clara's frozen status and exchanger's internal-only exposure, so future sessions don't re-investigate.

## Implementation

### Module: docs
- **Location**: `README.md`, new `ARCHITECTURE.md`
- **Responsibility**: complete image inventory + koolna topology.
- **Exports**: the docs.

### Module: koolna-cache retirement
- **Location**: `apps/koolna-cache/` and CI references
- **Responsibility**: remove the dead image.
- **Exports**: deletion.

### Module: dead-artifact cleanup
- **Location**: `apps/koolna-operator/.github/`, `apps/exchanger/.github/`, `.github/yamllint.config.yaml`, `apps/koolna-operator/.ci-trigger`, `apps/clara/.gitignore` (or root)
- **Responsibility**: delete cruft; gitignore uploads.
- **Exports**: a cleaner tree.

### Dependencies
- docs: No dependencies (foundation).
- koolna-cache retirement: No dependencies (maintainer confirmed no external consumer).
- dead-artifact cleanup: No dependencies.

## Tasks

### Phase 0: Foundation
- [ ] Regenerate README with every remaining image (19 after koolna-cache is deleted) (one line each) and add `ARCHITECTURE.md` describing operator↔webui↔session-manager↔git-clone↔base topology and the bootstrap data flow - Acceptance: `README.md` lists every dir under `apps/` and `base/`; `ARCHITECTURE.md` exists and names the components + data flow.
- [ ] Delete the dead nested workflows (`apps/koolna-operator/.github/workflows/*.yml`, `apps/exchanger/.github/workflows/ci.yml`), the `apps/sw-factory/` line in `.github/yamllint.config.yaml:11`, and `apps/koolna-operator/.ci-trigger` - Acceptance: `git status` shows the deletions; no root workflow referenced them.

### Phase 1: Core
- [ ] Gitignore `apps/clara/backend/uploads/` and `git rm -r --cached` the 11 fixtures - Acceptance: `git check-ignore apps/clara/backend/uploads` succeeds; `git ls-files apps/clara/backend/uploads` is empty.
- [ ] Delete `apps/koolna-cache/` entirely and remove every reference to it (the release/test matrices are dynamic from the dir listing, so deletion drops it automatically; confirm nothing hardcodes it) - Acceptance: `apps/koolna-cache/` is gone and `rg -n koolna-cache .github apps base README.md -g '!**/CHANGELOG.md'` returns nothing.

### Phase 2: Integration
- [ ] Verify CI is unaffected by the cleanup (no workflow referenced the deleted files; matrix still resolves) and the README/ARCHITECTURE render correctly - Acceptance: a CI run (or dry reasoning over the matrix) is green; docs links resolve.

## Success Criteria

- A newcomer can read README + ARCHITECTURE.md and understand every image and the koolna topology.
- koolna-cache no longer wastes CI or lies in its README.
- No dead workflow/config artifacts remain; clara uploads can't leak into history.
