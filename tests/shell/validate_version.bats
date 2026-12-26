#!/usr/bin/env bats

bats_require_minimum_version 1.5.0

load lib/common

setup() {
  validate="$REPO_ROOT/.github/scripts/validate-version.sh"
  cd "$BATS_TEST_TMPDIR"
}

assert_accepted() {
  run --separate-stderr "$validate" "$1"

  [ "$status" -eq 0 ]
  [[ "$stderr" != *'invalid version'* ]]
}

# $1 is the argument, $2 how it must be printed (default: unchanged).
# Compares the bytes of stderr, so exactly one line is allowed.
assert_rejected() {
  rc=0
  "$validate" "$1" > stdout 2> stderr || rc=$?
  printf 'invalid version: %s\n' "${2-$1}" > expected

  [ "$rc" -eq 1 ]
  [ ! -s stdout ]
  cmp expected stderr
}

@test "accepts release versions" {
  assert_accepted 'stable-20260623-slim'
  assert_accepted '2.29'
  assert_accepted 'v1.20.0'
}

@test "accepts every allowed character class and a single character" {
  assert_accepted 'V2.0-RC_1'
  assert_accepted '7'
  assert_accepted 'Z'
}

@test "rejects shell syntax and prints it without evaluating it" {
  assert_rejected '1.0;rm -rf /'
  assert_rejected '$(id)'
  assert_rejected 'v#1'
}

@test "rejects a forbidden character at the end or middle of a valid version" {
  assert_rejected '1.0 2.0'
  assert_rejected 'v1.20.0;'
  assert_rejected '2.29/slim'
  assert_rejected 'v1.20.0+build'
}

@test "rejects a version that starts with punctuation" {
  assert_rejected '-x'
  assert_rejected '.2.29'
  assert_rejected '_v1'
}

@test "rejects non-ASCII letters even under a UTF-8 locale" {
  export LC_ALL=en_US.UTF-8

  assert_rejected 'v1.é'
  assert_rejected 'é1.0'
}

@test "prints glob, format and backslash characters of the argument unchanged" {
  : > matched-by-glob

  assert_rejected '*'
  assert_rejected '%s%d'
  assert_rejected 'a\nb\c'
}

@test "rejects the empty string" {
  assert_rejected ''
}

@test "rejects a call without an argument" {
  # Not `run`: some bats versions drop the trailing space from $stderr.
  rc=0
  "$validate" > stdout 2> stderr || rc=$?
  printf 'invalid version: \n' > expected

  [ "$rc" -eq 1 ]
  [ ! -s stdout ]
  cmp expected stderr
}

@test "accepts 64 characters and rejects 65" {
  longest="v$(printf '%063d' 1)"

  assert_accepted "$longest"
  assert_rejected "${longest}2"
}

@test "rejects an embedded newline although both lines are valid versions" {
  assert_rejected $'1.0\nx' '1.0?x'
  assert_rejected $'1.0\n' '1.0?'
}

@test "keeps a workflow command after a newline on the single error line" {
  assert_rejected $'1.0\n::error::x' '1.0?::error::x'
}

@test "replaces every control character with a question mark" {
  assert_rejected $'1.0\r::warning::y' '1.0?::warning::y'
  assert_rejected $'a\tb\033c\177\r\n' 'a?b?c???'
}
