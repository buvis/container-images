#!/usr/bin/env bats

setup() {
  workflow="$BATS_TEST_DIRNAME/../../.github/workflows/test.yaml"
}

# Lines under `jobs:`, up to the next top-level key.
jobs_section() {
  awk '
    /^[^ #]/ { in_jobs = ($0 == "jobs:"); next }
    in_jobs
  ' "$workflow"
}

# Body of one job, without its header line.
job_block() {
  jobs_section | awk -v header="  $1:" '
    /^  [A-Za-z0-9_-]+:$/ { inside = ($0 == header); next }
    inside
  '
}

@test "gate needs every other job" {
  stray="$(jobs_section | awk '/^  [^ ]/ && !/^  #/ && !/^  [A-Za-z0-9_-]+:$/')"
  echo "not a job header: $stray"
  [ -z "$stray" ]

  jobs="$(jobs_section | awk '
    /^  [A-Za-z0-9_-]+:$/ && $0 != "  test-success:" { gsub(/[ :]/, ""); print }
  ' | LC_ALL=C sort)"
  echo "jobs: $jobs"
  [ -n "$jobs" ]
  printf '%s\n' "$jobs" | awk '$0 == "changes" { found = 1 } END { exit !found }'

  needs="$(job_block test-success | awk '
    /^    needs: \[[^][]*\]$/ {
      sub(/^    needs: \[/, "")
      sub(/\]$/, "")
      count = split($0, entry, ",")
      for (i = 1; i <= count; i++) {
        gsub(/^ +| +$/, "", entry[i])
        print entry[i]
      }
    }
  ' | LC_ALL=C sort)"
  echo "needs: $needs"
  [ "$needs" = "$jobs" ]
}

@test "gate fails on failure and cancelled" {
  job_block test-success | awk '
    { sub(/^ +/, "") }
    guarded && $0 == "run: exit 1" { found = 1 }
    { guarded = ($0 == "if: contains(needs.*.result, \047failure\047) || contains(needs.*.result, \047cancelled\047)") }
    END { exit !found }
  '

  named="$(job_block test-success | awk '/needs\.[A-Za-z0-9_-]+\./')"
  echo "gate names individual jobs: $named"
  [ -z "$named" ]
}

@test "no job or step may continue on error" {
  tolerated="$(awk '/^[ -]*continue-on-error:/' "$workflow")"
  echo "failures tolerated by: $tolerated"
  [ -z "$tolerated" ]
}

@test "gate always runs under the required check name" {
  job_block test-success | awk '
    $0 == "    name: Test" { named = 1 }
    $0 == "    if: always()" { always = 1 }
    END { exit !(named && always) }
  '
}

@test "changes job cannot be skipped" {
  block="$(job_block changes)"
  [ -n "$block" ]

  skippable="$(printf '%s\n' "$block" | awk '/^    (if|needs):/')"
  echo "changes job can be skipped by: $skippable"
  [ -z "$skippable" ]
}
