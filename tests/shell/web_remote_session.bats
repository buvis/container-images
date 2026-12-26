#!/usr/bin/env bats
#
# Tests for create_web_remote_session in apps/koolna-session-manager/lib.sh and
# for its use in entrypoint.sh.
#
# A stubbed `tmux` at the front of PATH logs each call as "---", argc=<n> and one
# arg=<value> line per argument. The test sets the exit status per subcommand.

load lib/common

ENTRYPOINT="$REPO_ROOT/apps/koolna-session-manager/entrypoint.sh"

setup() {
  setup_isolated_dirs
  use_stubs
  export TMUX_LOG="$TEST_TMPDIR/tmux.log"
  : > "$TMUX_LOG"
  install_tmux_stub
}

teardown() {
  teardown_isolated_dirs
}

install_tmux_stub() {
  install_stub tmux '
{
  printf -- "---\n"
  printf "argc=%d\n" "$#"
  for a in "$@"; do
    printf "arg=%s\n" "$a"
  done
} >> "$TMUX_LOG"
for a in "$@"; do
  case "$a" in
    new-session)
      [ "${NEW_SESSION_RC:-0}" -eq 0 ] || echo "stub new-session error ${NEW_SESSION_RC}" >&2
      exit "${NEW_SESSION_RC:-0}"
      ;;
    has-session) exit "${HAS_SESSION_RC:-0}" ;;
    source-file) exit "${SOURCE_FILE_RC:-0}" ;;
  esac
done
exit 0
'
}

# Bare call under `set -eu`, as in production.
create_session() {
  run sh -c 'set -eu; . "$REPO_ROOT/apps/koolna-session-manager/lib.sh"; create_web_remote_session "$1" "$2"; echo "still running"' sh "$1" "$2"
}

# expected_call <arg>... : the log block of one tmux call with these arguments.
expected_call() {
  printf -- '---\nargc=%d\n' "$#"
  printf 'arg=%s\n' "$@"
}

reload_failures() {
  printf '%s\n' "$output" | grep -c '^tmux config reload failed' || true
}

@test "create_web_remote_session: a new session needs no has-session or source-file" {
  cmd='nsenter --target 42 -- /bin/bash -l'
  conf="$TEST_TMPDIR/first.conf"
  create_session "$cmd" "$conf"

  [ "$status" -eq 0 ]
  [[ "$output" == *"still running"* ]]
  [ "$(reload_failures)" -eq 0 ]
  [ "$(cat "$TMUX_LOG")" = "$(expected_call -f "$conf" new-session -d -s web-remote "$cmd")" ]
}

@test "create_web_remote_session: an existing session gets the config reloaded and counts as success" {
  cmd='nsenter --target 7 -- /bin/sh -c "cd /work; ls *"'
  conf="$TEST_TMPDIR/second.conf"
  NEW_SESSION_RC=1 HAS_SESSION_RC=0 create_session "$cmd" "$conf"

  [ "$status" -eq 0 ]
  [[ "$output" == *"still running"* ]]
  [[ "$output" == *"stub new-session error 1"* ]]
  [ "$(reload_failures)" -eq 0 ]
  expected="$(
    expected_call -f "$conf" new-session -d -s web-remote "$cmd"
    expected_call has-session -t web-remote
    expected_call source-file "$conf"
  )"
  [ "$(cat "$TMUX_LOG")" = "$expected" ]
}

@test "create_web_remote_session: a failed config reload is logged once and still succeeds" {
  cmd='nsenter --target 99 -- /bin/zsh -l'
  conf="$TEST_TMPDIR/third.conf"
  NEW_SESSION_RC=1 HAS_SESSION_RC=0 SOURCE_FILE_RC=1 create_session "$cmd" "$conf"

  [ "$status" -eq 0 ]
  [[ "$output" == *"still running"* ]]
  [ "$(reload_failures)" -eq 1 ]
  expected="$(
    expected_call -f "$conf" new-session -d -s web-remote "$cmd"
    expected_call has-session -t web-remote
    expected_call source-file "$conf"
  )"
  [ "$(cat "$TMUX_LOG")" = "$expected" ]
}

@test "create_web_remote_session: returns 1 when the session cannot be created and does not exist" {
  cmd='nsenter --target 13 -- /bin/ash -l'
  conf="$TEST_TMPDIR/fourth.conf"
  NEW_SESSION_RC=3 HAS_SESSION_RC=2 create_session "$cmd" "$conf"

  [ "$status" -eq 1 ]
  [[ "$output" != *"still running"* ]]
  [[ "$output" == *"stub new-session error 3"* ]]
  expected="$(
    expected_call -f "$conf" new-session -d -s web-remote "$cmd"
    expected_call has-session -t web-remote
  )"
  [ "$(cat "$TMUX_LOG")" = "$expected" ]
}

# entrypoint.sh without indentation and whole-line comments, with backslash
# continuations joined.
code_lines() {
  awk '
    { sub(/^[ \t]+/, ""); sub(/[ \t]+$/, "") }
    /^#/ { next }
    { if (sub(/\\$/, "")) { buf = buf $0; next } print buf $0; buf = "" }
  ' "$ENTRYPOINT"
}

# Line numbers (within code_lines) of the lines equal to $1.
code_line_numbers() {
  code_lines | grep -nFx -- "$1" | cut -d: -f1
}

@test "entrypoint: creates the web-remote session only through create_web_remote_session" {
  call='create_web_remote_session "$NSENTER_CMD" /tmp/tmux.conf'
  [ "$(code_lines | grep -cFx -- "$call")" -eq 1 ]

  direct="$(code_lines | grep -E '(^|[^[:alnum:]_.-])tmux([[:space:]]|$)' | grep -F 'new-session' || true)"
  [ -z "$direct" ]
}

@test "entrypoint: persists the web-remote command once, after creating the session" {
  call='create_web_remote_session "$NSENTER_CMD" /tmp/tmux.conf'
  write="printf '%s\n' \"\$NSENTER_CMD\" > /tmp/koolna-web-remote-cmd"
  writers='(>|(^|[[:space:]])tee([[:space:]]+-a)?[[:space:]])[[:space:]]*"?/tmp/koolna-web-remote-cmd("|[[:space:];]|$)'
  [ "$(code_lines | grep -cE -- "$writers")" -eq 1 ]

  call_line="$(code_line_numbers "$call")"
  write_line="$(code_line_numbers "$write")"
  [ -n "$call_line" ]
  [ -n "$write_line" ]
  [ "$call_line" -lt "$write_line" ]
}
