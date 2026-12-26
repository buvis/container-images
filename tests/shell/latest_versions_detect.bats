#!/usr/bin/env bats

bats_require_minimum_version 1.5.0

load lib/common

# The `run: |` block of the step with `id: check`, unindented.
extract_check_script() {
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
    /^ *(- )?id: *check *$/ { in_step = 1; next }
    in_step && /^ *(- )?run: *\|-? *$/ { key = index($0, "run:") - 1; in_block = 1 }
  ' "$REPO_ROOT/.github/workflows/get-latest-versions.yaml"
}

# A container $1 (category/app) at VERSION 1.0.0 whose scraper body is $2.
write_scraper() {
  mkdir -p "$1"
  echo '1.0.0' > "$1/VERSION"
  printf '%s\n' "$2" > "$1/latest-version.sh"
}

@test "a scraper that gives no version is warned about and the loop goes on" {
  extract_check_script > "$BATS_TEST_TMPDIR/check-step.sh"
  [ -s "$BATS_TEST_TMPDIR/check-step.sh" ]

  mkdir "$BATS_TEST_TMPDIR/tree"
  cd "$BATS_TEST_TMPDIR/tree"
  write_scraper base/a-fails 'exit 1'
  write_scraper base/b-empty 'exit 0'
  write_scraper apps/c-null 'echo null'
  write_scraper apps/d-same 'echo 1.0.0'
  write_scraper apps/e-new 'echo 2.0.0'
  export GITHUB_OUTPUT="$BATS_TEST_TMPDIR/github-output"
  : > "$GITHUB_OUTPUT"

  run bash -e "$BATS_TEST_TMPDIR/check-step.sh"

  [ "$status" -eq 0 ]
  [ "$(printf '%s\n' "$output" | grep '^::warning::')" = "$(printf '%s\n' \
    '::warning::base/a-fails: latest-version.sh gave no version' \
    '::warning::base/b-empty: latest-version.sh gave no version' \
    '::warning::apps/c-null: latest-version.sh gave no version')" ]
  [ "$(<"$GITHUB_OUTPUT")" = "$(printf '%s\n' \
    'matrix={"include":[{"category":"apps","app":"e-new","version":"2.0.0"}]}' \
    'has-updates=true')" ]
}
