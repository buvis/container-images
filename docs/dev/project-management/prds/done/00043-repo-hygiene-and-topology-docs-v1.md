---
catchup: force
design: skip
---

# Repo hygiene and topology documentation

## Problem

The repo carries stale docs and dead artifacts that create onboarding friction and waste CI:

- **README lists 6 of 20 images** and there is no user-facing doc describing the koolna topology (operator ↔ webui ↔ session-manager ↔ git-clone ↔ base chain). The only place that topology lives is the agent working document `docs/dev/project-management/meta/project-capsule.md`.
- **koolna-cache is dead but maintained.** The operator stopped wiring the squid proxy into koolna pods in 6fef8d2, and nothing outside `apps/koolna-cache/` consumes it. No workflow and no entry of `.github/dep-map.json` names it (checked with `rg` on 2026-12-25); CI builds it only because the build matrix comes from the directory listing.
  Its README still falsely claims, at `apps/koolna-cache/README.md:9`, "the koolna-operator mounts this ConfigMap into pods and sets proxy env vars."
- **Dead CI/config artifacts**: `apps/koolna-operator/.github/workflows/test.yml`, `apps/koolna-operator/.github/workflows/test-e2e.yml` and `apps/exchanger/.github/workflows/ci.yml` are nested workflows GitHub never runs (root `test.yaml` already runs operator Go tests); `.github/yamllint.config.yaml:11` ignores `apps/sw-factory/`, a directory that doesn't exist; `apps/koolna-operator/.ci-trigger` (a bare date string) is referenced by nothing.
- **clara's `backend/uploads/`** (11 dummy fixtures) is committed and **not gitignored**, so a real deployment's user uploads would be one `git add .` from history.

Not in scope (decided by nobody yet, listed in `docs/dev/project-management/audit-results/backlog-review-2026-12-25.md`): `apps/koolna-session-manager/.ci-trigger` and the `apps/sw-factory/` line of the root `.gitignore`. Do not delete them here.

## Solution

Regenerate the README as a complete image table, add one root `ARCHITECTURE.md` describing the koolna ecosystem topology (from the capsule, after a check of each statement against the code), retire koolna-cache by deleting `apps/koolna-cache/` (the maintainer confirmed that no cluster outside the repo uses it), delete the dead workflow and config artifacts, and gitignore clara's uploads directory (removing the committed fixtures from tracking).

Effect on releases: the deletions under `apps/clara`, `apps/exchanger` and `apps/koolna-operator` change files below `apps/`, so the merge to `master` builds and pushes those three images again at their current version. This is accepted.

## Requirements

### Must have
- README lists every remaining image (19 after koolna-cache is deleted) (apps + base) with a one-line purpose each; a committed root `ARCHITECTURE.md` describes the koolna topology and data flow.
- koolna-cache is retired: `apps/koolna-cache/` is deleted. Historical CHANGELOG lines that name it stay.
- The three dead nested workflows, the `sw-factory` yamllint ghost line, and `apps/koolna-operator/.ci-trigger` are deleted.
- `apps/clara/backend/uploads/` is gitignored and its 11 tracked fixtures removed from the index (`git rm -r --cached`); clara is otherwise left frozen (no feature changes).
- `ARCHITECTURE.md` records clara's frozen status and exchanger's internal-only exposure, so future sessions don't re-investigate.

### Nice to have
- None.

## Implementation

### Module: docs
- **Location**: `README.md`, `ARCHITECTURE.md` (new, repo root)
- **Responsibility**: complete image inventory + koolna topology. `README.md`: one Markdown table with the columns Image, Kind (`app` or `base`) and Purpose; one row for each directory under `apps/` and `base/`; the image name links to its directory; one line below the table links to `ARCHITECTURE.md`. `ARCHITECTURE.md` has these second-level headings in this order: `## Images` (points to the README table), `## Koolna components` (operator, webui, session-manager, git-clone, and the base chain koolna-base to koolna-node, koolna-python, koolna-rust, koolna-dev: one paragraph each on what it does and which component it talks to), `## Bootstrap data flow` (from the git-clone init container through the bootstrap script and the marker files to the session-manager, the pod annotations, the operator status and the webui), `## Status notes` (clara is feature-frozen since April 2026; exchanger is for use inside the cluster only). The source is `docs/dev/project-management/meta/project-capsule.md`. Check each statement against the code before you write it (the capsule has stale lines); read file paths and marker names from the code as it is at build time, because earlier PRDs of this batch move them.
- **Exports**: the docs.

### Module: koolna-cache retirement
- **Location**: `apps/koolna-cache/`
- **Responsibility**: remove the dead image.
- **Exports**: deletion.

### Module: dead-artifact cleanup
- **Location**: `apps/koolna-operator/.github/workflows/test.yml`, `apps/koolna-operator/.github/workflows/test-e2e.yml`, `apps/exchanger/.github/workflows/ci.yml`, `.github/yamllint.config.yaml`, `apps/koolna-operator/.ci-trigger`, `.gitignore` (root), `apps/clara/backend/uploads/`
- **Responsibility**: delete cruft; gitignore uploads.
- **Exports**: a cleaner tree.

### Dependencies
- docs: No dependencies (foundation).
- koolna-cache retirement: No dependencies (maintainer confirmed no external consumer).
- dead-artifact cleanup: No dependencies.

## Tasks

### Phase 0: Foundation
- [ ] Delete with `git rm`: `apps/koolna-operator/.github/workflows/test.yml`, `apps/koolna-operator/.github/workflows/test-e2e.yml`, `apps/exchanger/.github/workflows/ci.yml` and `apps/koolna-operator/.ci-trigger`; delete line 11 (`apps/sw-factory/`) of `.github/yamllint.config.yaml`. Premise: no file outside `docs/` names these files; re-check with `rg -n --hidden 'ci-trigger|koolna-operator/.github|exchanger/.github' .github apps base README.md -g '!**/CHANGELOG.md'` (expected: no line); skip the file that has a reference and report it (no deps) - Acceptance: `git ls-files apps/koolna-operator/.github apps/exchanger/.github apps/koolna-operator/.ci-trigger` prints nothing; `rg -n 'sw-factory' .github` returns nothing; `yamllint -c .github/yamllint.config.yaml .github` passes.

### Phase 1: Core
- [ ] Add the line `apps/clara/backend/uploads/` to the root `.gitignore` (under the heading "Data & backups") and run `git rm -r --cached apps/clara/backend/uploads`. Premise: the directory holds only tracked dummy fixtures; re-check with `git ls-files apps/clara/backend/uploads` (expected: 11 `original.txt` files); skip and report when it differs (no deps) - Acceptance: `git check-ignore apps/clara/backend/uploads/x` exits 0; `git ls-files apps/clara/backend/uploads` prints nothing.
- [ ] Delete `apps/koolna-cache/` with `git rm -r apps/koolna-cache`. Premise: nothing outside the directory uses it; re-check with `rg -n koolna-cache .github apps base renovate.json -g '!apps/koolna-cache/**' -g '!**/CHANGELOG.md'` (expected: no line); skip and report when a line shows (no deps) - Acceptance: `git ls-files apps/koolna-cache` prints nothing; `rg -n koolna-cache .github apps base README.md -g '!**/CHANGELOG.md'` returns nothing.
- [ ] Rewrite `README.md` and add `ARCHITECTURE.md` per the docs module block (depends on: the koolna-cache deletion, so the table has 19 rows) - Acceptance: for each directory name under `apps/` and `base/`, `rg -n '<name>' README.md` shows a table row (19 rows); `rg -n 'koolna-cache' README.md ARCHITECTURE.md` returns nothing; `rg -n '^## ' ARCHITECTURE.md` prints the four headings of the module block in order; `rg -n 'frozen' ARCHITECTURE.md` and `rg -n 'exchanger' ARCHITECTURE.md` match; each path in backticks or in a Markdown link in `README.md` and `ARCHITECTURE.md` names a file or directory that exists (check each with `test -e`).

### Phase 2: Integration
- [ ] Verify that the cleanup broke no check (depends on: Phase 1) - Acceptance: `yamllint -c .github/yamllint.config.yaml .github` passes; `bats tests/shell/` passes; `rg -n 'koolna-cache|ci-trigger|sw-factory' .github` returns nothing; `git status --short` shows no untracked file under `apps/clara/backend/uploads`. This PRD changes docs and deletes dead files, so it adds no CHANGELOG entry.

## Success Criteria

- A newcomer can read README + ARCHITECTURE.md and understand every image and the koolna topology.
- koolna-cache no longer wastes CI or lies in its README.
- The named dead workflow and config artifacts are gone; clara uploads can't leak into history.
