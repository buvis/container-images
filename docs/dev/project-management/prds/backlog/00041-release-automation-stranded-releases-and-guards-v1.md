---
catchup: force
---

# Release automation: ship stranded VERSION bumps and add release guards

## Problem

The release workflow only reconciles containers changed in the triggering push and is gated on build success (`.github/workflows/release.yaml:300-343`), so **one failed run strands a release indefinitely**. Two images already have unreleased VERSION bumps that never tagged:

- `koolna-git-clone`: VERSION **0.3.2**, latest tag `koolna-git-clone/v0.3.1`
- `koolna-session-manager`: VERSION **0.5.0**, latest tag `koolna-session-manager/v0.4.3`

Shipped fixes (bootstrap observability, credential fixes, XDG persistence) are sitting unreleased. Compounding it, `koolna-git-clone/CHANGELOG.md` contains only `## [Unreleased]` with no dated section, so the release-notes cut `awk '/^## [0-9]/'` (`.github/workflows/release.yaml:333`) yields **empty notes**. And the known duplicate-CHANGELOG-block bug is live again: the operator `[Unreleased]` heading sequence is Added, Changed, **Added**, **Changed**, Fixed, Removed (`apps/koolna-operator/CHANGELOG.md:3-45`), which corrupts cut notes.

## Solution

Make the release job **sweep** all images where the git tag lags VERSION, not just the pushed set, so a stranded release self-heals on the next run. Fail the release loudly when the extracted notes are empty (instead of publishing a blank release). Add a tiny CI lint that rejects a CHANGELOG with repeated `### <Category>` blocks in one section. Then cut the two stranded releases (add a `## YYYY-MM-DD` section to each CHANGELOG, merge the operator's duplicate blocks) so the sweep ships them.

## Requirements

### Must have
- The release job releases every image where `latest tag < VERSION`, not only images in the triggering push; a stranded release ships on the next successful run.
- The release step fails (does not publish) when the extracted release notes are empty.
- A CI check fails a PR whose CHANGELOG has duplicate `### Added`/`### Changed`/etc. blocks within one release section.
- The two stranded images (koolna-git-clone, koolna-session-manager) each get a `## YYYY-MM-DD` CHANGELOG section and are released; the operator CHANGELOG duplicate blocks are merged.
- koolna-git-clone's CHANGELOG gains a `## YYYY-MM-DD` section so its notes are non-empty.

### Nice to have
- Fail `Prepare` if a container's content changed but VERSION did not (prevents silent tag repointing) — optional, only if it fits.

## Implementation

### Module: release sweep + notes guard
- **Location**: `.github/workflows/release.yaml`
- **Responsibility**: reconcile all lagging images; fail on empty notes.
- **Exports**: the release job matrix/logic.

### Module: CHANGELOG lint
- **Location**: `.github/workflows/test.yaml` (a small step) or a `scripts/` check
- **Responsibility**: reject duplicate category blocks per section.
- **Exports**: a CI check.

### Module: stranded CHANGELOG/release content
- **Location**: `apps/koolna-git-clone/CHANGELOG.md`, `apps/koolna-session-manager/CHANGELOG.md`, `apps/koolna-operator/CHANGELOG.md`
- **Responsibility**: dated sections + merged operator blocks.
- **Exports**: corrected CHANGELOGs.

### Dependencies
- CHANGELOG lint: No dependencies (foundation) — needed before content fixes so it validates them.
- stranded CHANGELOG/release content: Depends on [CHANGELOG lint] (fix content to pass the new lint).
- release sweep + notes guard: No dependencies; independent workflow change.

## Tasks

### Phase 0: Foundation
- [ ] Add the CHANGELOG duplicate-block CI check (fail on repeated `### <Category>` in one section) - Acceptance: the check fails against the current operator CHANGELOG and passes once merged.
- [ ] Change the release job to sweep all images where tag < VERSION (compare `git tag -l '<img>/*'` to VERSION), not just the pushed set - Acceptance: `rg` confirms the release step loops over every directory under `apps/` and `base/` (not ALL_CONTAINERS) and skips a container when `git rev-parse "<img>/v<VERSION>"` succeeds; yamllint passes; publication is deferred to the next release run.

### Phase 1: Core
- [ ] Fail the release when extracted notes are empty (`.github/workflows/release.yaml:333` path) - Acceptance: a container with an empty-notes CHANGELOG fails the release step instead of publishing blank.
- [ ] Merge the operator CHANGELOG duplicate Added/Changed blocks; add a `## YYYY-MM-DD` section (the date of the commit) to koolna-git-clone and koolna-session-manager (depends on: Phase 0 lint) - Premise: tag < VERSION, re-check with `git tag -l` before editing; skip and report when false - Acceptance: the lint passes; each stranded image has a dated section with real notes.

### Phase 2: Integration
- [ ] Verify the preconditions for the two stranded releases hold (depends on: Phase 1) - Acceptance: for each of koolna-git-clone, koolna-session-manager, `git tag -l '<img>/*'` shows the latest tag < VERSION and the CHANGELOG has a dated section with non-empty notes (both greppable); actual publication is deferred to the next release-workflow run.

## Success Criteria

- The two stranded images release on the next run; future single-run failures self-heal via the sweep.
- No release publishes with empty notes.
- Duplicate CHANGELOG blocks are caught in CI, not shipped.
