#!/usr/bin/env bats
#
# Tests for apps/koolna-session-manager/lib.sh:wait_for_target_pid.
#
# Each behavior case calls the function in a `set -eu` child shell, the way
# entrypoint.sh does, with temporary PID_FILE, TARGET_PID_FILE and PROC_DIR.

load lib/common

ENTRYPOINT="$REPO_ROOT/apps/koolna-session-manager/entrypoint.sh"

setup() {
  setup_isolated_dirs
  use_stubs

  export PID_FILE="$KOOLNA_DIR/pid"
  export TARGET_PID_FILE="$TEST_TMPDIR/target-pid"
  export PROC_DIR="$TEST_TMPDIR/proc"
  export PID_WAIT_ATTEMPTS=3
  export POLL_INTERVAL=0
  export SLEEP_LOG="$TEST_TMPDIR/sleep.log"
  export CAT_COUNT="$TEST_TMPDIR/cat.count"
  mkdir -p "$PROC_DIR"
  : > "$SLEEP_LOG"
}

teardown() {
  teardown_isolated_dirs
}

call_wait() {
  run sh -c 'set -eu; . "$REPO_ROOT/apps/koolna-session-manager/lib.sh"; wait_for_target_pid || exit 1; echo "TARGET_PID=$TARGET_PID"'
}

assert_accepted() {
  [ "$status" -eq 0 ]
  [ "${lines[${#lines[@]}-1]}" = "TARGET_PID=$1" ]
  printf '%s\n' "$1" | cmp - "$TARGET_PID_FILE"
}

assert_timed_out() {
  [ "$status" -eq 1 ]
  [ "${#lines[@]}" -eq 1 ]
  [[ "${lines[0]}" == "timeout:"* ]]
  [ ! -e "$TARGET_PID_FILE" ]
}

# $1 = attempts, $2 = last value
assert_timeout_line() {
  assert_timed_out
  [ "$output" = "timeout: no live koolna PID in $PID_FILE after $1 attempts (last value: '$2')" ]
}

# Stub `sleep` to log its argument, then run the body in $1.
stub_sleep() {
  install_stub sleep "echo \"\$*\" >> \"\$SLEEP_LOG\"
${1:-}"
}

@test "wait_for_target_pid: accepts a live PID, records it and never sleeps" {
  stub_sleep
  mkdir "$PROC_DIR/4242"
  echo 4242 > "$PID_FILE"

  call_wait

  assert_accepted 4242
  [ ! -s "$SLEEP_LOG" ]
}

@test "wait_for_target_pid: picks the PID in PID_FILE among several live processes" {
  mkdir "$PROC_DIR/1" "$PROC_DIR/77" "$PROC_DIR/900"
  echo 77 > "$PID_FILE"

  call_wait

  assert_accepted 77
}

@test "wait_for_target_pid: rejects an empty PID file, sleeping only between attempts" {
  stub_sleep
  export POLL_INTERVAL=7
  : > "$PID_FILE"

  call_wait

  assert_timeout_line 3 ""
  printf '7\n7\n' | cmp - "$SLEEP_LOG"
}

@test "wait_for_target_pid: rejects 'self' although PROC_DIR has that directory" {
  mkdir "$PROC_DIR/self"
  echo self > "$PID_FILE"

  call_wait

  assert_timeout_line 3 self
}

@test "wait_for_target_pid: rejects values with any non-digit although the directory exists" {
  local value
  for value in 12a a12 -12 '1 2' $'12\n34'; do
    mkdir "$PROC_DIR/$value"
    printf '%s\n' "$value" > "$PID_FILE"

    call_wait

    [ "$status" -eq 1 ]
    [[ "$output" == "timeout: "* ]]
    [ ! -e "$TARGET_PID_FILE" ]
  done
}

@test "wait_for_target_pid: rejects a PID with no directory in PROC_DIR" {
  export PID_WAIT_ATTEMPTS=5
  mkdir "$PROC_DIR/123" "$PROC_DIR/912"
  echo 12 > "$PID_FILE"

  call_wait

  assert_timeout_line 5 12
}

@test "wait_for_target_pid: rejects a PID whose PROC_DIR entry is not a directory" {
  : > "$PROC_DIR/55"
  echo 55 > "$PID_FILE"

  call_wait

  assert_timeout_line 3 55
}

@test "wait_for_target_pid: times out on an absent PID file under set -u" {
  call_wait

  assert_timeout_line 3 ""
}

@test "wait_for_target_pid: rejects a live PID when cat exits non-zero" {
  mkdir "$PROC_DIR/123"
  echo 123 > "$PID_FILE"
  install_stub cat 'echo 123; exit 1'

  call_wait

  assert_timed_out
}

@test "wait_for_target_pid: rejects a live PID when only the second read fails" {
  export PID_WAIT_ATTEMPTS=1
  mkdir "$PROC_DIR/123"
  echo 123 > "$PID_FILE"
  install_stub cat 'echo x >> "$CAT_COUNT"
echo 123
[ "$(/usr/bin/wc -l < "$CAT_COUNT")" -eq 1 ]'

  call_wait

  assert_timed_out
}

@test "wait_for_target_pid: rejects a value that changes between the two reads" {
  export PID_WAIT_ATTEMPTS=1
  mkdir "$PROC_DIR/111" "$PROC_DIR/1112"
  echo 111 > "$PID_FILE"
  install_stub cat 'echo x >> "$CAT_COUNT"
if [ "$(/usr/bin/wc -l < "$CAT_COUNT")" -eq 1 ]; then echo 111; else echo 1112; fi'

  call_wait

  assert_timed_out
  [ "$(/usr/bin/wc -l < "$CAT_COUNT")" -eq 2 ]
}

@test "wait_for_target_pid: retries until the PID file holds a live PID" {
  mkdir "$PROC_DIR/31337"
  stub_sleep 'echo 31337 > "$PID_FILE"'

  call_wait

  assert_accepted 31337
  [ "$(/usr/bin/wc -l < "$SLEEP_LOG")" -eq 1 ]
}

@test "wait_for_target_pid: returns 1 when TARGET_PID_FILE cannot be written" {
  mkdir "$PROC_DIR/4242"
  echo 4242 > "$PID_FILE"
  # Control: the same PID succeeds with a writable target file.
  call_wait
  assert_accepted 4242

  export TARGET_PID_FILE="$TEST_TMPDIR/missing/target-pid"
  call_wait

  [ "$status" -eq 1 ]
  [[ "$output" != *"TARGET_PID="* ]]
  [ ! -e "$TARGET_PID_FILE" ]
}

# Number of the first entrypoint.sh line that is exactly $1, ignoring
# indentation. Comment lines never match.
code_line() {
  awk -v want="$1" '{ sub(/^[ \t]+/, "") } $0 == want { print NR; exit }' "$ENTRYPOINT"
}

@test "entrypoint.sh: sets the wait variables and sources lib.sh before waiting for the target PID" {
  local call line at
  call="$(code_line 'wait_for_target_pid || exit 1')"
  [ -n "$call" ]

  for line in 'TARGET_PID_FILE=/tmp/koolna-target-pid' 'PROC_DIR=/proc' \
    'PID_WAIT_ATTEMPTS=60' 'POLL_INTERVAL=1' '. /lib.sh'; do
    at="$(code_line "$line")"
    [ -n "$at" ] || { echo "missing line: $line" >&2; return 1; }
    [ "$at" -lt "$call" ] || { echo "after the call: $line" >&2; return 1; }
  done
}
