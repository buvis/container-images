#!/usr/bin/env bats

bats_require_minimum_version 1.5.0

load lib/common

setup() {
  notes="$REPO_ROOT/.github/scripts/release-notes.sh"
  cd "$BATS_TEST_TMPDIR"
}

# One argument per line, so argument N lands on line N of file $1.
write_fixture() {
  file="$1"
  shift
  mkdir -p "$(dirname "$file")"
  printf '%s\n' "$@" > "$file"
}

# The script rejects file $1: status 1, silent stdout, the file named on stderr.
assert_rejected() {
  run --separate-stderr "$notes" "$1"

  [ "$status" -eq 1 ]
  [ -z "$output" ]
  [ "$stderr" = "no dated section in $1" ]
}

@test "prints only the newest dated section, heading included" {
  write_fixture CHANGELOG.md '# Changelog' '' '## [Unreleased]' '' \
    '- not released yet' '' '## 2026-03-04' '' '### Added' '- newest one' '' \
    '### Fixed' '- newest two' '## 2026-02-01' '' '- older' '' \
    '## 2026-01-01' '- oldest'

  run --separate-stderr "$notes" CHANGELOG.md

  [ "$status" -eq 0 ]
  [ "$output" = "$(printf '%s\n' '## 2026-03-04' '' '### Added' \
    '- newest one' '' '### Fixed' '- newest two')" ]
  [ -z "$stderr" ]
}

@test "prints a sole dated section through the end of the given file" {
  write_fixture 'apps/demo app/NOTES.md' '## 2025-11-30' '- alpha' \
    '### 2025-10-01 is not a section' '- omega'

  run --separate-stderr "$notes" 'apps/demo app/NOTES.md'

  [ "$status" -eq 0 ]
  [ "$output" = "$(printf '%s\n' '## 2025-11-30' '- alpha' \
    '### 2025-10-01 is not a section' '- omega')" ]
  [ -z "$stderr" ]
}

@test "accepts a section whose only text follows several blank lines" {
  write_fixture CHANGELOG.md '## 2026-05-06' '' '   ' '  x' '## 2026-04-01' \
    '- older'

  run "$notes" CHANGELOG.md

  [ "$status" -eq 0 ]
  [ "$output" = "$(printf '%s\n' '## 2026-05-06' '' '   ' '  x')" ]
}

@test "rejects a CHANGELOG that has only Unreleased" {
  write_fixture CHANGELOG.md '# Changelog' '' '## [Unreleased]' '' \
    '### Added' '- pending'

  assert_rejected CHANGELOG.md
}

@test "rejects lines that only resemble a dated heading" {
  write_fixture apps/demo/CHANGELOG.md '## [Unreleased]' '### 2026-03-04' \
    ' ## 2026-03-04' '##2026-03-04' '- see ## 2026-03-04' '- pending'

  assert_rejected apps/demo/CHANGELOG.md
}

@test "rejects an empty file" {
  : > empty.md

  assert_rejected empty.md
}

@test "rejects a newest section that is a bare heading, despite older notes" {
  write_fixture CHANGELOG.md '## [Unreleased]' '- pending' '## 2026-03-04' \
    '## 2026-02-01' '- older'

  assert_rejected CHANGELOG.md
}

@test "rejects a newest section that holds only whitespace lines" {
  write_fixture CHANGELOG.md '## 2026-03-04' '' '   ' "$(printf '\t \t')" '' \
    '## 2026-02-01' '- older'

  assert_rejected CHANGELOG.md
}

@test "rejects a bare heading at the end of the file" {
  write_fixture CHANGELOG.md '## [Unreleased]' '- pending' '## 2026-03-04'

  assert_rejected CHANGELOG.md
}

@test "fails with the awk error when the file is missing" {
  run --separate-stderr "$notes" absent.md

  [ "$status" -ne 0 ]
  # 126 and 127 mean the script itself did not run.
  [ "$status" -lt 126 ]
  [ -z "$output" ]
  [[ "$stderr" == *absent.md* ]]
  [[ "$stderr" != *"no dated section"* ]]
}
