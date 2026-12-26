# Design: empty-notes guard and CHANGELOG lint (PRD 00041)

## Architecture fit

CI/release layer only: `.github/workflows/`, a new `.github/scripts/`, the bats harness in `tests/shell/`, and two image CHANGELOGs. No image code changes.

## Module placement

| Path | Change |
|---|---|
| `.github/scripts/release-notes.sh` | new, mode 100755 |
| `.github/scripts/lint-changelog.sh` | new, mode 100755 |
| `tests/shell/release_notes.bats` | new |
| `tests/shell/lint_changelog.bats` | new |
| `.github/workflows/release.yaml` | edit, step "Create or update GitHub Releases" only |
| `.github/workflows/test.yaml` | edit, one step in job `shell-tests` |
| `tests/shell/README.md` | edit, two rows in the Layout table |
| `apps/koolna-operator/CHANGELOG.md` | merge duplicate blocks |
| `apps/koolna-git-clone/CHANGELOG.md` | add dated section |

## Interfaces & contracts

### `.github/scripts/release-notes.sh <changelog-file>`

- `#!/bin/sh`, `set -eu`.
- Extracts with the unchanged program `awk '/^## [0-9]/{if(n++)exit}n'`.
- Usable notes = at least one line after the `## <date>` heading line with a non-whitespace character.
- Usable: prints the section (heading included) to stdout, exit 0.
- Not usable (no dated section, or heading only): nothing on stdout, `no dated section in <file>` on stderr, exit 1.
- Missing or unreadable file: non-zero exit from `awk`.

### `.github/scripts/lint-changelog.sh <file>...`

- `#!/bin/sh`, `set -eu`, one `awk` over all files.
- A section starts at a line matching `^## ` and resets the seen headings; each new file (`FNR == 1`) resets them too.
- A `^### ` line whose text (trailing whitespace removed) was already seen in the section prints one stdout line: `<file>:<line>: duplicate "### <Category>" in section "<section heading>"`. `<section heading>` is the `## ` line without the `## ` prefix, for example `[Unreleased]`.
- Exit 1 when a line was printed, else 0 with no output.
- No arguments: usage on stderr, exit 2 (never read stdin and pass).
- Portable `awk` only (mawk on the runner, BSD awk locally): clear arrays with `split("", seen)`.

### Release step (`release.yaml`)

The step runs under `bash -e`. Before the loop: `SKIPPED=""`. The `NOTES=$(awk ...)` line becomes:

```bash
if ! NOTES=$(.github/scripts/release-notes.sh "${DIR}/CHANGELOG.md"); then
  echo "::error::${CONTAINER}: empty release notes, release skipped"
  SKIPPED="${SKIPPED} ${CONTAINER}"
  continue
fi
```

This sits before every `git tag`, `git push`, `gh release create` and `gh release edit`. After the loop:

```bash
if [ -n "${SKIPPED}" ]; then
  echo "Releases skipped:${SKIPPED}"
  exit 1
fi
```

Nothing else in the job changes.

### CI step (`test.yaml`, job `shell-tests`, after "Run bats")

```yaml
      - name: Lint CHANGELOGs
        run: .github/scripts/lint-changelog.sh apps/*/CHANGELOG.md base/*/CHANGELOG.md
```

No new job, so the `test-success` `needs` list is unchanged.

### CHANGELOG content

- Operator `[Unreleased]`: one `### Added` and one `### Changed`; bullets of the first block, then of the second; heading order stays Added, Changed, Fixed, Removed; no bullet text changes.
- git-clone: add `## 2026-12-13` below `[Unreleased]`. It receives exactly the bullets present in `git show koolna-git-clone/v0.3.2:apps/koolna-git-clone/CHANGELOG.md`: all of Added, all of Changed, and the two Fixed bullets about `MISE_CACHE_DIR` and `GIT_CONFIG_GLOBAL`. The three newer Fixed bullets (failed mise installation, dotfiles up to date on restart, changed default branch) stay in `[Unreleased]` under `### Fixed`.

## Data flow

Release: container list -> `release-notes.sh` -> notes -> `gh release create|edit`; on failure the container name goes to `SKIPPED` and the step fails after the loop.
Test: image CHANGELOGs -> `lint-changelog.sh` -> findings on stdout, exit code gates `shell-tests` -> `test-success`.

## Reuse inventory

- `awk` section cut: `.github/workflows/release.yaml:157`, moved verbatim into the new script.
- Extracting and running a workflow block in bats: `tests/shell/build_image_action.bats` (`awk` block extraction, `REPO_ROOT`); follow that pattern for the release step case.
- Changelog linter: nothing found, searches tried: `rg -n 'awk|release-notes|CHANGELOG' .github tests/shell`; `.github/scripts` does not exist.

## Alternatives considered

1. Smallest diff: an inline `[ -z "$NOTES" ]` check in the workflow. Rejected: a heading-only section passes it and it cannot be unit tested.
2. **Chosen:** two small POSIX `sh` scripts with bats cases. The extra size buys testability.
3. A third-party changelog linter action. Rejected: a new SHA-pinned dependency for a few lines of `awk`.

## Risks & edge cases

- Merging edits `apps/koolna-operator` and `apps/koolna-git-clone`, so the release run on `master` handles both; for `koolna-git-clone/v0.3.2` it edits the empty body with the new section. That is wanted.
- The exec bit must be committed, or CI and the release step fail with "Permission denied".
- A later git-clone release without a new dated section republishes the 2026-12-13 notes. The guard checks empty, not stale. Out of scope.
- The lint does not parse fenced code blocks; no image CHANGELOG has a `###` line in one.
- Accepted by the PRD: a run with a failed build releases nothing for the other containers.
- Likely next changes: a release sweep over all images (the script takes one file, so it can be reused); more CHANGELOG rules in the same lint script. Nothing here blocks them.

## Test strategy outline

- `lint_changelog.bats` (own fixtures): duplicate in `[Unreleased]` -> exit 1, one line with file, line number of the second heading, `[Unreleased]`; same heading in two sections -> exit 0, silent; two files, only the second duplicated -> names only the second; no arguments -> exit 2.
- `release_notes.bats`: two dated sections -> only the newest; only `[Unreleased]` -> exit 1 and `no dated section` on stderr; heading-only newest section -> exit 1.
- One release step case in `release_notes.bats`: extract the step's `run` block, run it with `bash -e` in a temp tree with two containers (the first without a dated section) and stubbed `gh` and `git` that log calls; assert no call names the first, the second is released, the status is non-zero and the `::error::` line appears.
- Gates: `bats tests/shell/`, the lint over all image CHANGELOGs, `yamllint -c .github/yamllint.config.yaml .github/workflows`, unchanged bullet counts (`rg -c '^- '`).

## Review log

- non-blocker (d1): the release step test needs `.github/scripts` in the temp tree; stub `gh release view` to succeed for the first container and fail for the second, so both the edit and create paths are covered.
- non-blocker (d1): any script failure (exec bit lost, missing file) is annotated as "empty release notes"; the real cause is on stderr.
- non-blocker (d1): the lint gates pull requests through `test-success`, not the release workflow on a direct push.
- non-blocker (d1): the merge also rebuilds and re-pushes both images under their current VERSION tags (existing behaviour).
- question (d1): a section with only `###` headings counts as usable (matches the PRD's non-blank rule).
- question (d1): the `2026-12-13` section holds bullets that already shipped before v0.3.2 (the PRD mandates this).
- dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 4, question 2
- note (d2): the first codex call read nothing (nested sandbox) and returned no findings; dispatch 2 is the re-run with the files inlined.
- non-blocker (d2): the `::error::` text blames empty notes for any extractor failure (same as d1; the PRD fixes the text).
- non-blocker (d2): the release step case expects failure only; add an all-valid case that exits 0 and asserts the exact notes for both `gh release edit` and `gh release create`.
- non-blocker (d2): equal bullet counts do not prove equal content; compare sorted bullet lines before and after each CHANGELOG edit.
- question (d2): the release edit targets `apps/koolna-git-clone/VERSION` (0.3.2); if it is bumped before the merge, the v0.3.2 body stays empty.
- dispatch 2 (codex): cardinal-sin 0, blocker 0, non-blocker 3, question 1
