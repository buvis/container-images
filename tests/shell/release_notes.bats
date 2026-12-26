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

# The `run: |` block of the `Create or update GitHub Releases` step, unindented.
extract_release_script() {
  awk '
    in_block {
      if ($0 !~ /[^ ]/) { print ""; next }
      match($0, /^ */)
      if (RLENGTH <= key) exit
      if (!strip) strip = RLENGTH
      print substr($0, strip + 1)
      next
    }
    /^ *- / { in_step = 0 }
    /name: *Create or update GitHub Releases *$/ { in_step = 1; next }
    in_step && /^ *(- )?run: *\|-? *$/ { key = index($0, "run:") - 1; in_block = 1 }
  ' "$REPO_ROOT/.github/workflows/release.yaml"
}

# Isolated tree with the release notes script, stubbed gh and git, and the step script.
prepare_release_tree() {
  setup_isolated_dirs
  use_stubs
  export CALL_LOG="$TEST_TMPDIR/calls.log"
  export NOTES_DIR="$TEST_TMPDIR/notes"
  mkdir -p "$NOTES_DIR"
  : > "$CALL_LOG"

  TREE="$TEST_TMPDIR/tree"
  mkdir -p "$TREE/.github/scripts"
  cp "$REPO_ROOT/.github/scripts/release-notes.sh" "$TREE/.github/scripts/"

  # Logs "gh VERB SUBCOMMAND TAG". `release view` succeeds only for $GH_EXISTING.
  # Edit and create save their --notes value to $NOTES_DIR/<verb>-<tag>.
  install_stub gh 'echo "gh $1 $2 $3" >> "$CALL_LOG"
if [ "$1 $2" = "release view" ]; then
  [ "$3" = "${GH_EXISTING:-}" ] && exit 0
  exit 1
fi
kind="$2"
tag="$3"
while [ "$#" -gt 0 ]; do
  if [ "$1" = "--notes" ]; then
    printf "%s\n" "$2" > "$NOTES_DIR/$kind-$(printf "%s" "$tag" | tr / _)"
  fi
  shift
done
exit 0'

  # Logs every call. `rev-parse` fails, so the step tags.
  install_stub git 'echo "git $*" >> "$CALL_LOG"
case "$1" in rev-parse) exit 1 ;; esac
exit 0'

  extract_release_script > "$TEST_TMPDIR/release-step.sh"
  if [ ! -s "$TEST_TMPDIR/release-step.sh" ]; then
    echo "no run script found in the release step of release.yaml"
    return 1
  fi
  cd "$TREE"
}

# A container: apps/NAME with VERSION, Dockerfile and CHANGELOG.md (lines $3...).
write_container() {
  name="$1"
  version="$2"
  shift 2
  mkdir -p "apps/$name"
  printf '%s\n' "$version" > "apps/$name/VERSION"
  touch "apps/$name/Dockerfile"
  write_fixture "apps/$name/CHANGELOG.md" "$@"
}

# Passes when stdout holds line $1 exactly.
has_line() {
  printf '%s\n' "$output" | grep -qxF -- "$1"
}

teardown() {
  teardown_isolated_dirs
}

@test "release step skips a container with no dated section and releases the next" {
  prepare_release_tree
  export ALL_CONTAINERS='["api","api-gateway"]'
  export GH_EXISTING=''
  write_container api 1.0.0 '# Changelog' '## [Unreleased]' '- pending'
  write_container api-gateway 1.1.0 '## 2026-03-04' '- gateway ready'

  run --separate-stderr bash -e "$TEST_TMPDIR/release-step.sh"

  [ "$status" -eq 1 ]
  has_line '::error::api: empty release notes, release skipped'
  has_line 'Releases skipped: api'
  run ! grep -qF 'api/v' "$CALL_LOG"
  grep -qxF 'gh release create api-gateway/v1.1.0' "$CALL_LOG"
}

@test "release step edits an existing release and creates a new one with exact notes" {
  prepare_release_tree
  export ALL_CONTAINERS='["fine-app","other-app"]'
  export GH_EXISTING='fine-app/v2.0.0'
  write_container fine-app 2.0.0 '# Changelog' '## [Unreleased]' '- pending' \
    '## 2026-03-04' '' '- shipped' '' '## 2026-02-01' '- older'
  write_container other-app 1.4.3 '## 2025-12-24' '- first' '  - nested'

  run --separate-stderr bash -e "$TEST_TMPDIR/release-step.sh"

  [ "$status" -eq 0 ]
  grep -qxF 'gh release edit fine-app/v2.0.0' "$CALL_LOG"
  grep -qxF 'gh release create other-app/v1.4.3' "$CALL_LOG"
  [ "$(<"$NOTES_DIR/edit-fine-app_v2.0.0")" = "$(printf '%s\n' \
    '## 2026-03-04' '' '- shipped')" ]
  [ "$(<"$NOTES_DIR/create-other-app_v1.4.3")" = "$(printf '%s\n' \
    '## 2025-12-24' '- first' '  - nested')" ]
}
