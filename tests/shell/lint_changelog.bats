#!/usr/bin/env bats

bats_require_minimum_version 1.5.0

load lib/common

setup() {
  lint="$REPO_ROOT/.github/scripts/lint-changelog.sh"
  cd "$BATS_TEST_TMPDIR"
}

# One argument per line, so argument N lands on line N of file $1.
write_fixture() {
  file="$1"
  shift
  mkdir -p "$(dirname "$file")"
  printf '%s\n' "$@" > "$file"
}

@test "reports the second heading of a duplicate in Unreleased" {
  write_fixture CHANGELOG.md '# Changelog' '' '## [Unreleased]' '' \
    '### Added' '- one' '' '### Added' '- two'

  run --separate-stderr "$lint" CHANGELOG.md

  [ "$status" -eq 1 ]
  [ "$output" = 'CHANGELOG.md:8: duplicate "### Added" in section "[Unreleased]"' ]
}

@test "reports the given path, category and released section of a duplicate" {
  write_fixture apps/demo/NOTES.md '## [Unreleased]' '### Fixed' \
    '## [1.2.0] - 2026-01-02' '### Fixed' '- one' '### Fixed' '- two'

  run --separate-stderr "$lint" apps/demo/NOTES.md

  [ "$status" -eq 1 ]
  [ "$output" = 'apps/demo/NOTES.md:6: duplicate "### Fixed" in section "[1.2.0] - 2026-01-02"' ]
}

@test "accepts the same heading once in each of two sections" {
  write_fixture CHANGELOG.md '## [Unreleased]' '### Added' '- one' \
    '## [1.0.0]' '### Added' '- two'

  run "$lint" CHANGELOG.md

  [ "$status" -eq 0 ]
  [ -z "$output" ]
}

@test "accepts headings that only resemble each other" {
  write_fixture CHANGELOG.md '## [Unreleased]' '### Added' '### Add' \
    '### Added (breaking)' '#### Added' '#### Added' '- ### Added' \
    '### Changed'

  run "$lint" CHANGELOG.md

  [ "$status" -eq 0 ]
  [ -z "$output" ]
}

@test "ignores trailing whitespace when comparing headings" {
  write_fixture CHANGELOG.md '## [Unreleased]' '### Removed ' '- one' \
    "$(printf '### Removed\t ')"

  run "$lint" CHANGELOG.md

  [ "$status" -eq 1 ]
  [ "$output" = 'CHANGELOG.md:4: duplicate "### Removed" in section "[Unreleased]"' ]
}

@test "reports every repeat in every section, one line each" {
  write_fixture CHANGELOG.md '## [Unreleased]' '### Added' '### Fixed' \
    '### Added' '### Added' '## [0.1.0]' '### Fixed' '### Fixed'

  run "$lint" CHANGELOG.md

  [ "$status" -eq 1 ]
  [ "${#lines[@]}" -eq 3 ]
  [ "${lines[0]}" = 'CHANGELOG.md:4: duplicate "### Added" in section "[Unreleased]"' ]
  [ "${lines[1]}" = 'CHANGELOG.md:5: duplicate "### Added" in section "[Unreleased]"' ]
  [ "${lines[2]}" = 'CHANGELOG.md:8: duplicate "### Fixed" in section "[0.1.0]"' ]
}

@test "names only the second file when only it has a duplicate" {
  write_fixture a/CHANGELOG.md '## [Unreleased]' '### Added' '- one'
  write_fixture b/CHANGELOG.md '## [Unreleased]' '### Added' '### Added'

  run "$lint" a/CHANGELOG.md b/CHANGELOG.md

  [ "$status" -eq 1 ]
  [ "$output" = 'b/CHANGELOG.md:3: duplicate "### Added" in section "[Unreleased]"' ]
}

@test "still fails when a clean file follows the file with a duplicate" {
  write_fixture bad.md '## [Unreleased]' '### Security' '### Security'
  write_fixture good.md '## [Unreleased]' '### Security'

  run "$lint" bad.md good.md

  [ "$status" -eq 1 ]
  [ "$output" = 'bad.md:3: duplicate "### Security" in section "[Unreleased]"' ]
}

@test "forgets seen headings at the start of each file" {
  write_fixture first.md '## [Unreleased]' '### Added'
  write_fixture second.md '### Added' '- no section heading above'

  run "$lint" first.md second.md

  [ "$status" -eq 0 ]
  [ -z "$output" ]
}

@test "accepts an empty file" {
  : > empty.md

  run "$lint" empty.md

  [ "$status" -eq 0 ]
  [ -z "$output" ]
}

@test "without arguments prints usage and exits 2 instead of reading stdin" {
  write_fixture stdin.md '## [Unreleased]' '### Added' '### Added'

  run --separate-stderr sh -c '"$1" < stdin.md' sh "$lint"

  [ "$status" -eq 2 ]
  [ -z "$output" ]
  [[ "$stderr" == *[Uu]sage* ]]
}
