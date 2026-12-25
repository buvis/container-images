---
catchup: force
---

# Release automation: empty-notes guard and CHANGELOG lint

## Problem

Scope decided 2026-12-25: guards and lint only. The first version of this PRD also wanted a sweep that releases every image whose tag lags its VERSION. Its premise was false when checked: `koolna-git-clone/v0.3.2` (2026-12-13) and `koolna-session-manager/v0.5.0` (2026-12-21) exist, and no image is stranded. The sweep is dropped. Two defects remain:

1. **Releases publish with empty notes.** The release job cuts the notes with `awk '/^## [0-9]/{if(n++)exit}n'` (`.github/workflows/release.yaml:333`): the newest dated section of the image's CHANGELOG. `apps/koolna-git-clone/CHANGELOG.md` holds only `## [Unreleased]` and no dated section, so the cut is empty, and the release `koolna-git-clone/v0.3.2` was published with an empty body. It is the only image CHANGELOG without a dated section.
2. **Duplicate CHANGELOG blocks ship.** The operator `[Unreleased]` section has the headings Added, Changed, **Added**, **Changed**, Fixed, Removed (`apps/koolna-operator/CHANGELOG.md`), which corrupts cut notes. This defect has shipped twice. No other image CHANGELOG has a repeated block today.

Accepted risk (not fixed here): the release job runs only when no build job of the run failed, and it handles only the containers of the triggering push. A run with one failed build therefore creates no tag and no release for the other containers of that push until one of them changes again. The images themselves are pushed by the build jobs.

## Solution

Move the notes cut into a small script that fails on empty notes, and make the release step report such a container, skip it, finish the other containers and then fail. Add a lint script that rejects a CHANGELOG with a repeated `### <Category>` block inside one `## ` section, with bats cases and a step in the `shell-tests` CI job. Merge the operator's duplicate blocks so the lint passes, and give the koolna-git-clone CHANGELOG a dated section for its v0.3.2 release so its next release run has notes.

## Requirements

### Must have
- The release step never publishes or edits a release with empty notes: it prints an error for that container, makes no tag, no release and no edit for it, handles the other containers, and exits non-zero at the end.
- A CI step fails when an image CHANGELOG has a repeated `### <Category>` heading inside one `## ` section.
- The operator CHANGELOG has each category heading once in each section, with every bullet kept.
- `apps/koolna-git-clone/CHANGELOG.md` has a dated section, so its notes are not empty.

### Nice to have
- None.

## Implementation

### Module: release notes guard
- **Location**: `.github/scripts/release-notes.sh` (new; this PRD creates `.github/scripts/`), `tests/shell/release_notes.bats` (new), `.github/workflows/release.yaml`
- **Responsibility**: `release-notes.sh <changelog-file>` prints the newest dated section with the same `awk` program as today; when the output has no non-blank line it prints `no dated section in <file>` to stderr and exits 1. The release step calls it in place of the inline `awk`.
- **Exports**: the script; the release step logic.
- New symbols: `release-notes.sh`, `release_notes.bats`

### Module: CHANGELOG lint
- **Location**: `.github/scripts/lint-changelog.sh` (new), `tests/shell/lint_changelog.bats` (new), `.github/workflows/test.yaml` (one step in the `shell-tests` job), `tests/shell/README.md`
- **Responsibility**: `lint-changelog.sh <file>...` prints `<file>:<line>: duplicate "### <Category>" in section "<section heading>"` for each repeated `### ` heading inside one `## ` section and exits 1 when it printed a line, else 0. The same heading in two different sections is not a finding.
- **Exports**: the script; the CI step.
- New symbols: `lint-changelog.sh`, `lint_changelog.bats`

### Module: CHANGELOG content
- **Location**: `apps/koolna-operator/CHANGELOG.md`, `apps/koolna-git-clone/CHANGELOG.md`
- **Responsibility**: merged operator blocks; a dated section for the koolna-git-clone v0.3.2 release.
- **Exports**: corrected CHANGELOGs.

### Dependencies
- CHANGELOG lint: No dependencies (foundation). Needed before the content fixes so it validates them.
- CHANGELOG content: Depends on [CHANGELOG lint] (fix content to pass the new lint).
- release notes guard: No dependencies; independent of the lint.

## Tasks

### Phase 0: Foundation
- [ ] Add `.github/scripts/lint-changelog.sh` (POSIX `sh`, executable) and `tests/shell/lint_changelog.bats`. The bats cases write their own fixture files: a file with `### Added` twice in `## [Unreleased]` makes the script exit 1 and print one line that names the file, the line number of the second heading and `[Unreleased]`; a file with `### Added` once in each of two sections exits 0 with no output; two files where only the second has a duplicate exits 1 and names only the second (no deps) - Acceptance: `bats tests/shell/lint_changelog.bats` passes; `.github/scripts/lint-changelog.sh apps/koolna-operator/CHANGELOG.md` exits 1 before the merge of Phase 1 and prints the two duplicate headings.
- [ ] Add `.github/scripts/release-notes.sh` (POSIX `sh`, executable) and `tests/shell/release_notes.bats` with fixture files: a CHANGELOG with `## [Unreleased]` and two dated sections prints only the newest dated section; a CHANGELOG with only `## [Unreleased]` exits 1 and prints `no dated section` to stderr; a CHANGELOG whose newest dated section has a heading and no other non-blank line exits 1 (no deps) - Acceptance: `bats tests/shell/release_notes.bats` passes; `.github/scripts/release-notes.sh apps/koolna-git-clone/CHANGELOG.md` exits 1 before the section of Phase 1 exists.

### Phase 1: Core
- [ ] In the step "Create or update GitHub Releases" of `.github/workflows/release.yaml`, replace the inline `awk` with `.github/scripts/release-notes.sh "${DIR}/CHANGELOG.md"`. When the script fails for a container, print `::error::<container>: empty release notes, release skipped`, add the container to a list, and `continue` before any `git tag`, `gh release create` or `gh release edit` for it. After the loop, exit 1 when the list is not empty. Change nothing else in the job (depends on: Phase 0 script) - Acceptance: `rg -n 'release-notes.sh' .github/workflows/release.yaml` matches; `rg -n 'awk' .github/workflows/release.yaml` returns nothing; `rg -n 'empty release notes' .github/workflows/release.yaml` matches; `yamllint -c .github/yamllint.config.yaml .github/workflows` passes; publication is deferred to the next release run.
- [ ] Merge the duplicate blocks of `[Unreleased]` in `apps/koolna-operator/CHANGELOG.md`: one `### Added` and one `### Changed`, each with all bullets of its two blocks in their present order (first block first). Then run the lint on every image CHANGELOG and merge any other duplicate it reports in the same way (none today) (depends on: Phase 0 lint) - Acceptance: `.github/scripts/lint-changelog.sh apps/*/CHANGELOG.md base/*/CHANGELOG.md` exits 0; `rg -c '^- ' apps/koolna-operator/CHANGELOG.md` prints the same count as before the merge.
- [ ] In `apps/koolna-git-clone/CHANGELOG.md`, add the section `## 2026-12-13` (the date of the v0.3.2 release) below `## [Unreleased]`. Move into it, under the same `### ` headings, each bullet that the file holds at the tag `koolna-git-clone/v0.3.2` (read it with `git show koolna-git-clone/v0.3.2:apps/koolna-git-clone/CHANGELOG.md`). A bullet that is not in the tagged file stays in `[Unreleased]`. Premise: the tag exists and the file has no dated section; re-check with `git tag -l 'koolna-git-clone/v0.3.2'` and `rg -n '^## [0-9]' apps/koolna-git-clone/CHANGELOG.md`; skip and report when false (depends on: Phase 0) - Acceptance: `.github/scripts/release-notes.sh apps/koolna-git-clone/CHANGELOG.md` exits 0 and prints the `## 2026-12-13` section; `rg -c '^- ' apps/koolna-git-clone/CHANGELOG.md` prints the same count as before; `.github/scripts/lint-changelog.sh apps/koolna-git-clone/CHANGELOG.md` exits 0.

### Phase 2: Integration
- [ ] Add the step "Lint CHANGELOGs" to the `shell-tests` job of `.github/workflows/test.yaml`, after "Run bats": `run: .github/scripts/lint-changelog.sh apps/*/CHANGELOG.md base/*/CHANGELOG.md`. Add rows for `lint_changelog.bats` and `release_notes.bats` to the Layout table of `tests/shell/README.md`. This PRD changes CI and CHANGELOG files only, so it adds no CHANGELOG entry (depends on: Phase 1) - Acceptance: `rg -n 'lint-changelog.sh' .github/workflows/test.yaml` matches; `yamllint -c .github/yamllint.config.yaml .github/workflows` passes; `bats tests/shell/` passes (it holds `ci_gate.bats`, which checks the job list); for each image, `.github/scripts/release-notes.sh <category>/<image>/CHANGELOG.md` exits 0.

## Success Criteria

- `.github/scripts/release-notes.sh` exits 0 for each image CHANGELOG, and the release step skips and reports a container whose notes are empty.
- `.github/scripts/lint-changelog.sh apps/*/CHANGELOG.md base/*/CHANGELOG.md` exits 0 and runs in the `shell-tests` CI job.
- No bullet was lost: the bullet counts of the two edited CHANGELOGs are unchanged.
