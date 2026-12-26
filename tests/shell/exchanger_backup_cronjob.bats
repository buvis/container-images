#!/usr/bin/env bats
# The exchanger backup CronJob script, taken from the manifest and run against
# a curl stub that records each argument on its own line.

load lib/common

setup() {
  setup_isolated_dirs
  use_stubs
  export CURL_LOG="$TEST_TMPDIR/curl.args"
  install_stub curl 'printf "%s\n" "$@" > "$CURL_LOG"
exit "${CURL_RC:-0}"'
  unset EXCHANGER_API_TOKEN

  SCRIPT="$TEST_TMPDIR/backup.sh"
  extract_script > "$SCRIPT"
  if [ ! -s "$SCRIPT" ]; then
    echo "no script found under args in the CronJob manifest"
    return 1
  fi
}

teardown() {
  teardown_isolated_dirs
}

# The `- |` block under `args:`, with its indentation removed.
extract_script() {
  awk '
    /^ *args:$/ { in_args = 1; next }
    in_args && /^ *- \|$/ { dash = index($0, "-"); in_block = 1; in_args = 0; next }
    in_block && /[^ ]/ {
      match($0, /^ */)
      if (RLENGTH < dash) exit
      if (!strip) strip = RLENGTH
      print substr($0, strip + 1)
    }
  ' "$REPO_ROOT/apps/exchanger/k8s/backup-cronjob.yaml"
}

assert_curl_args() {
  diff <(printf '%s\n' "$@") "$CURL_LOG"
}

@test "backup POSTs without Authorization when the token is unset" {
  sh "$SCRIPT"

  assert_curl_args -fsS --max-time 300 -X POST http://exchanger:8000/api/backup
}

@test "backup POSTs without Authorization when the token is empty" {
  EXCHANGER_API_TOKEN="" sh "$SCRIPT"

  assert_curl_args -fsS --max-time 300 -X POST http://exchanger:8000/api/backup
}

@test "backup sends the token as one Bearer header when it is set" {
  EXCHANGER_API_TOKEN="s3cret token" sh "$SCRIPT"

  assert_curl_args -fsS --max-time 300 -X POST \
    -H "Authorization: Bearer s3cret token" \
    http://exchanger:8000/api/backup
}

@test "backup exits non-zero when curl fails, so the CronJob retries" {
  CURL_RC=22 run sh "$SCRIPT"

  [ -s "$CURL_LOG" ]
  [ "$status" -ne 0 ]
}
