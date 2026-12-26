#!/usr/bin/env bats
# Every latest-version.sh must hand curl its URL as an argument of its own.

load lib/common

setup() {
  setup_isolated_dirs
  use_stubs
  export CURL_LOG="$TEST_TMPDIR/curl.log"
  install_stub curl 'printf "%s\n" "$@" >> "$CURL_LOG"'
  install_stub jq 'cat >/dev/null'
}

teardown() {
  teardown_isolated_dirs
}

@test "each version scraper passes its URL to curl as a separate argument" {
  for script in "$REPO_ROOT"/apps/*/latest-version.sh "$REPO_ROOT"/base/*/latest-version.sh; do
    grep -q 'curl ' "$script" || continue
    : > "$CURL_LOG"
    bash "$script" >/dev/null 2>&1 || true
    grep -q '^https://' "$CURL_LOG" || { echo "no URL argument: $script"; return 1; }
    grep -A1 -x -e '--max-time' "$CURL_LOG" | grep -q -x '30' || { echo "no --max-time 30: $script"; return 1; }
  done
}
