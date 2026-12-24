#!/usr/bin/env bats
#
# Tests for apps/koolna-session-manager/lib.sh credential-sync helpers.
#
# The lib is sourced directly into each test's shell. NSENTER_USER and
# NSENTER_ROOT are stubbed to empty so commands run locally; curl is
# stubbed via PATH for HTTP-side tests.

load lib/common

LIB="$REPO_ROOT/apps/koolna-session-manager/lib.sh"

setup() {
  setup_isolated_dirs
  use_stubs

  # Stubbed nsenter wrappers: empty means "run locally".
  export NSENTER_USER=""
  export NSENTER_ROOT=""
  export KOOLNA_UID="$(id -u)"
  export KOOLNA_GID="$(id -g)"
  export HOME="$TEST_TMPDIR/home"
  mkdir -p "$HOME"

  # shellcheck disable=SC1090
  . "$LIB"
}

teardown() {
  # Tests that make files unreadable must not block the tmpdir cleanup.
  chmod -R u+rwX "$HOME"
  teardown_isolated_dirs
}

# --- helpers -----------------------------------------------------------------

# Fake the Kubernetes API and the service-account token mount. Tune with:
#   AUTH_CODE, SHARED_CODE  HTTP code for PATCH on each Secret (default 200)
#   CURL_RC                 curl exit code; non-zero reports HTTP code 000
#   TOKEN_UNREADABLE        non-empty makes reading the token fail
# Each curl call is logged as "METHOD URL :: args" to $CURL_LOG.
stub_kube_api() {
  export CURL_LOG="$TEST_TMPDIR/curl.log"
  export SECRET_BODY="$TEST_TMPDIR/secret.json"
  export LAST_SYNC_HASH_FILE="$TEST_TMPDIR/last-sync-hash"
  export KOOLNA_AUTH_SECRET="auth-creds"
  export KOOLNA_SHARED_SECRET="shared-creds"
  export KOOLNA_NAMESPACE="team-a"
  export SECRETS_URL="https://kubernetes.default.svc/api/v1/namespaces/team-a/secrets"
  : > "$CURL_LOG"
  echo '{"kind": "Secret", "data": {}}' > "$SECRET_BODY"

  install_stub curl '
args="$*" method=GET url="" fmt="" out=""
while [ $# -gt 0 ]; do
  case "$1" in
    -X) method="$2"; shift ;;
    -w) fmt="$2"; shift ;;
    -o) out="$2"; shift ;;
    -H|-d|--cacert|--max-time) shift ;;
    https://*) url="$1" ;;
  esac
  shift
done
printf "%s\n" "$method $url :: $args " >> "$CURL_LOG"
case "$method $url" in
  "PATCH "*/shared-creds) code="${SHARED_CODE:-200}" ;;
  "PATCH "*) code="${AUTH_CODE:-200}" ;;
  "POST "*) code=201 ;;
  *) code=200 ;;
esac
if [ "${CURL_RC:-0}" -ne 0 ]; then
  code=000
elif [ -z "$out" ]; then
  /bin/cat "$SECRET_BODY"
fi
printf "$(printf "%s" "$fmt" | sed "s/%{http_code}/$code/")"
exit "${CURL_RC:-0}"'

  # Last on purpose: install_stub itself runs cat.
  install_stub cat '
if [ "${1:-}" = /var/run/secrets/kubernetes.io/serviceaccount/token ]; then
  if [ -n "${TOKEN_UNREADABLE:-}" ]; then
    echo "cat: $1: Permission denied" >&2
    exit 1
  fi
  printf "sa-token-123"
  exit 0
fi
exec /bin/cat "$@"'
}

# Run a snippet the way entrypoint.sh does: POSIX sh with errexit on. (bats
# `run` on a function would suppress errexit.)
run_lib() {
  run sh -c "set -eu; . \"$LIB\"; $1"
}

# Call a lib function from a `||` caller and print its return code.
run_guarded() {
  run_lib "rc=0; $1 || rc=\$?; echo \"returned=\$rc;\""
}

# Run credential_sync_loop for $1 ticks. $2 is optional shell code to run
# after lib.sh is sourced. The current tick number is in $tick.
run_loop() {
  export SLEEP_LOG="$TEST_TMPDIR/sleep.log"
  : > "$SLEEP_LOG"
  run_lib "tick=0
sleep() {
  echo \"sleep \$*\" >> \"\$SLEEP_LOG\"
  [ \"\$tick\" -lt $1 ] || exit 0
  tick=\$((tick + 1))
}
${2:-}
credential_sync_loop"
}

write_cred() {
  mkdir -p "$(dirname "$HOME/$1")"
  printf '%s' "$2" > "$HOME/$1"
}

b64() {
  printf '%s' "$1" | base64 | tr -d '\n'
}

# Count logged curl calls that start with "$1 " (METHOD, or METHOD and URL).
count_calls() {
  awk -v want="$1 " 'index($0, want) == 1 { n++ } END { print n + 0 }' "$CURL_LOG"
}

# $output without error lines printed by the shell or coreutils themselves, so
# a bare "Permission denied" does not count as the lib logging the problem.
lib_output() {
  printf '%s\n' "$output" | grep -vE '^([^ ]*/)?(sh|dash|bash|ls|cat|base64): ' || true
}

# --- json_escape -------------------------------------------------------------

@test "json_escape: passes plain phase string through unchanged" {
  result=$(json_escape "Installing tools")
  [ "$result" = "Installing tools" ]
}

@test "json_escape: backslashes are doubled" {
  result=$(json_escape 'C:\path\to\thing')
  [ "$result" = 'C:\\path\\to\\thing' ]
}

@test "json_escape: double-quotes are backslash-escaped" {
  result=$(json_escape 'said "hi"')
  [ "$result" = 'said \"hi\"' ]
}

@test "json_escape: newlines/tabs/CRs are stripped" {
  input=$(printf 'a\nb\tc\rd')
  result=$(json_escape "$input")
  [ "$result" = "abcd" ]
}

# --- path_to_key -------------------------------------------------------------

@test "path_to_key: hidden file in hidden dir collapses leading dots" {
  result=$(path_to_key ".claude/.credentials.json")
  [ "$result" = "claude---credentials.json" ]
}

@test "path_to_key: top-level hidden dir keeps single leading dot stripped" {
  result=$(path_to_key ".codex")
  [ "$result" = "codex" ]
}

@test "path_to_key: nested non-hidden segments separated by dashes" {
  result=$(path_to_key "config/foo/bar.json")
  [ "$result" = "config---foo---bar.json" ]
}

# --- extract_field -----------------------------------------------------------

@test "extract_field: pulls a string value from JSON-like body" {
  body='{"data":{"foo":"bar","claude---credentials.json":"BASE64DATA"}}'
  result=$(extract_field "$body" "claude---credentials.json")
  [ "$result" = "BASE64DATA" ]
}

@test "extract_field: missing key returns empty" {
  body='{"data":{"foo":"bar"}}'
  result=$(extract_field "$body" "missing")
  [ -z "$result" ]
}

# --- restore_credential_file -------------------------------------------------

@test "restore_credential_file: skips write when destination matches incoming val" {
  dest="$HOME/.claude.json"
  printf '{"hasCompletedOnboarding":true}' > "$dest"
  current_b64=$(base64 < "$dest" | tr -d '\n')

  run restore_credential_file "$current_b64" "test-key" "$dest"

  [ "$status" -eq 0 ]
  [[ "$output" != *"credential-restore: wrote"* ]]
}

@test "restore_credential_file: writes new file when destination differs" {
  dest="$HOME/sub/.claude.json"
  new_content='{"hasCompletedOnboarding":true,"theme":"dark"}'
  new_b64=$(printf '%s' "$new_content" | base64 | tr -d '\n')

  run restore_credential_file "$new_b64" "test-key" "$dest"

  [ "$status" -eq 0 ]
  [ -f "$dest" ]
  [ "$(cat "$dest")" = "$new_content" ]
  [[ "$output" == *"credential-restore: wrote $dest"* ]]
}

@test "restore_credential_file: empty val returns silently without writing" {
  dest="$HOME/.claude.json"
  run restore_credential_file "" "test-key" "$dest"
  [ "$status" -eq 0 ]
  [ ! -f "$dest" ]
  [[ "$output" != *"credential-restore"* ]]
}

# --- upsert_secret -----------------------------------------------------------

@test "upsert_secret: returns 1 on PATCH+POST both 503" {
  if [ ! -r /var/run/secrets/kubernetes.io/serviceaccount/token ]; then
    skip "SA token mount not available in this environment"
  fi
  install_stub curl 'echo "503"; exit 0'
  run upsert_secret "test-secret" "default" "\"k\":\"v\"" "\"label\":\"true\""
  [ "$status" -eq 1 ]
  [[ "$output" == *"credential-sync: failed (503)"* ]]
}

@test "upsert_secret: unreadable token returns 1 without calling the API" {
  stub_kube_api
  call='upsert_secret auth-creds team-a "\"k\": \"dg==\"" "\"l\": \"x\""'

  TOKEN_UNREADABLE=1 run_guarded "$call"
  [[ "$output" == *"returned=1;"* ]]
  [ ! -s "$CURL_LOG" ]

  run_guarded "$call"
  [[ "$output" == *"returned=0;"* ]]
  [ "$(count_calls "PATCH $SECRETS_URL/auth-creds")" -eq 1 ]
  [[ "$(cat "$CURL_LOG")" == *"Authorization: Bearer sa-token-123 "* ]]
}

@test "lib.sh: GET, PATCH and POST requests are all limited to 30 seconds" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json one

  AUTH_CODE=404 run_lib 'sync_credentials; restore_credentials'

  [ "$status" -eq 0 ]
  [ "$(count_calls PATCH)" -eq 2 ]
  [ "$(count_calls POST)" -eq 1 ]
  [ "$(count_calls GET)" -eq 1 ]
  [ "$(grep -c -- ' --max-time 30 ' "$CURL_LOG")" -eq 4 ]
}

# --- restore_credentials -----------------------------------------------------

@test "restore_credentials: curl failure returns non-zero and the caller continues" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json local-value

  for code in 7 28; do
    CURL_RC=$code run_guarded restore_credentials
    [ "$status" -eq 0 ]
    [[ "$output" == *"credential-restore: curl failed rc=$code "* ]]
    [[ "$output" == *"returned="[1-9]* ]]
    [ "$(cat "$HOME/.codex/auth.json")" = "local-value" ]
  done
}

@test "restore_credentials: unreadable token returns non-zero and restores nothing" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".claude/.credentials.json,.codex"
  {
    echo '{"data": {'
    echo "\"claude---credentials.json\": \"$(b64 claude-value)\","
    echo "\"codex---auth.json\": \"$(b64 codex-value)\","
    echo "\"codex-old---auth.json\": \"$(b64 near-miss)\""
    echo '}}'
  } > "$SECRET_BODY"

  TOKEN_UNREADABLE=1 run_guarded restore_credentials
  [ "$status" -eq 0 ]
  [[ "$output" == *"returned="[1-9]* ]]
  [ ! -s "$CURL_LOG" ]
  [ ! -e "$HOME/.claude/.credentials.json" ]

  run_guarded restore_credentials
  [[ "$output" == *"returned=0;"* ]]
  [ "$(count_calls "GET $SECRETS_URL/shared-creds")" -eq 1 ]
  [ "$(cat "$HOME/.claude/.credentials.json")" = "claude-value" ]
  [ "$(cat "$HOME/.codex/auth.json")" = "codex-value" ]
  [ "$(ls "$HOME/.codex")" = "auth.json" ]
}

# --- sync_credentials --------------------------------------------------------

@test "sync_credentials: unreadable file is logged and returns 1 while other keys sync" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".claude/.credentials.json,.codex/auth.json,.gemini"
  write_cred .claude/.credentials.json first
  write_cred .codex/auth.json locked
  write_cred .gemini/a.json third
  write_cred .gemini/b.json locked-too
  chmod 000 "$HOME/.codex/auth.json" "$HOME/.gemini/b.json"

  # The second run must still report the problem, even with nothing new to send.
  for _ in 1 2; do
    run_guarded sync_credentials
    [ "$status" -eq 0 ]
    [[ "$output" == *"returned=1;"* ]]
    [[ "$(lib_output)" == *codex*auth.json* ]]
    [[ "$(lib_output)" == *gemini*b.json* ]]
    [[ "$(lib_output)" != *gemini*a.json* ]]
  done

  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"claude---credentials.json\": \"$(b64 first)\""* ]]
  [[ "$sent" == *"\"gemini---a.json\": \"$(b64 third)\""* ]]
  [[ "$sent" != *codex---auth.json* ]]
  [[ "$sent" != *gemini---b.json* ]]
}

@test "sync_credentials: unlistable directory is logged and returns 1 while other keys sync" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex,.codex-cli,.gemini/auth.json"
  write_cred .codex/auth.json locked
  write_cred .codex-cli/a.json second
  write_cred .codex-cli/b.json third
  write_cred .gemini/auth.json fourth
  chmod 000 "$HOME/.codex"

  run_guarded sync_credentials
  [[ "$output" == *"returned=1;"* ]]
  [[ "$(lib_output)" =~ codex([^-]|$) ]]

  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"codex-cli---a.json\": \"$(b64 second)\""* ]]
  [[ "$sent" == *"\"codex-cli---b.json\": \"$(b64 third)\""* ]]
  [[ "$sent" == *"\"gemini---auth.json\": \"$(b64 fourth)\""* ]]

  chmod 700 "$HOME/.codex"
  run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]
  [[ "$(cat "$CURL_LOG")" == *"\"codex---auth.json\": \"$(b64 locked)\""* ]]
}

@test "sync_credentials: readable empty file is skipped quietly" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json ""

  run_guarded sync_credentials
  [ "$output" = "returned=0;" ]
  [ ! -s "$CURL_LOG" ]

  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json,.claude,.gemini/auth.json"
  write_cred .claude/empty.json ""
  write_cred .claude/full.json full
  # A lone newline is content, not an empty file.
  write_cred .gemini/auth.json $'\n'

  run_guarded sync_credentials
  [ "$output" = "returned=0;" ]
  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"claude---full.json\": \"$(b64 full)\""* ]]
  [[ "$sent" == *'"gemini---auth.json": "Cg=="'* ]]
  [[ "$sent" != *codex---auth.json* ]]
  [[ "$sent" != *claude---empty.json* ]]
}

@test "sync_credentials: returns 1 when the main container cannot be entered" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json one

  NSENTER_USER=false run_guarded sync_credentials
  [[ "$output" == *"returned=1;"* ]]
  [ ! -s "$CURL_LOG" ]
  [ ! -e "$LAST_SYNC_HASH_FILE" ]

  run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]
  [ "$(count_calls PATCH)" -eq 2 ]
}

@test "sync_credentials: any failed upsert returns 1, writes no hash and is retried" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json one

  # Each pair is "<workspace Secret code> <shared Secret code>".
  for codes in "200 503" "503 200" "500 500"; do
    : > "$CURL_LOG"
    for attempt in 1 2; do
      AUTH_CODE=${codes% *} SHARED_CODE=${codes#* } run_guarded sync_credentials
      [ "$status" -eq 0 ]
      [[ "$output" == *"returned=1;"* ]]
      [ ! -e "$LAST_SYNC_HASH_FILE" ]
      [ "$(count_calls "PATCH $SECRETS_URL/auth-creds")" -eq "$attempt" ]
      [ "$(count_calls "PATCH $SECRETS_URL/shared-creds")" -eq "$attempt" ]
    done
  done

  : > "$CURL_LOG"
  for _ in 1 2; do
    run_guarded sync_credentials
    [[ "$output" == *"returned=0;"* ]]
    [ -s "$LAST_SYNC_HASH_FILE" ]
    [ "$(count_calls PATCH)" -eq 2 ]
  done
}

@test "sync_credentials: only the workspace Secret is written without a shared Secret" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json one

  KOOLNA_SHARED_SECRET="" run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]
  [ "$(count_calls PATCH)" -eq 1 ]
  [ "$(count_calls "PATCH $SECRETS_URL/auth-creds")" -eq 1 ]
  [ -s "$LAST_SYNC_HASH_FILE" ]

  write_cred .codex/auth.json two
  run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]
  [ "$(count_calls "PATCH $SECRETS_URL/auth-creds")" -eq 2 ]
  [ "$(count_calls "PATCH $SECRETS_URL/shared-creds")" -eq 1 ]
}

# --- credential_sync_loop ----------------------------------------------------

@test "entrypoint.sh: polls through credential_sync_loop and survives a failed first sync" {
  entrypoint="$REPO_ROOT/apps/koolna-session-manager/entrypoint.sh"
  grep -Eq '^[[:space:]]*credential_sync_loop &$' "$entrypoint"
  grep -Fq 'set +e; ( set -e; sync_credentials ); rc=$?; set -e' "$entrypoint"
  grep -Fq '[cred] initial sync failed' "$entrypoint"
}

@test "credential_sync_loop: failed sync is retried and never overwrites local credentials" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  write_cred .codex/auth.json newer-local
  echo "{\"data\": {\"codex---auth.json\": \"$(b64 older-remote)\"}}" > "$SECRET_BODY"

  # Both upserts fail, then only the shared one.
  for auth_code in 503 200; do
    : > "$CURL_LOG"
    AUTH_CODE=$auth_code SHARED_CODE=503 run_loop 2

    [ "$status" -eq 0 ]
    [ "$(grep -cE '^\[cred\] [a-z_]*sync[a-z_]* failed rc=1$' <<<"$output")" -eq 2 ]
    [ "$(count_calls "PATCH $SECRETS_URL/shared-creds")" -eq 2 ]
    [ "$(count_calls GET)" -eq 0 ]
    [ "$(cat "$HOME/.codex/auth.json")" = "newer-local" ]
    [ ! -e "$LAST_SYNC_HASH_FILE" ]
    [ "$(cat "$SLEEP_LOG")" = "$(printf 'sleep 30\nsleep 30\nsleep 30')" ]
  done
}

@test "credential_sync_loop: successful sync is followed by a restore on every tick" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json,.gemini/auth.json"
  write_cred .codex/auth.json mine
  {
    echo '{"data": {'
    echo "\"codex---auth.json\": \"$(b64 mine)\","
    echo "\"gemini---auth.json\": \"$(b64 from-other-pod)\""
    echo '}}'
  } > "$SECRET_BODY"

  run_loop 3

  [ "$status" -eq 0 ]
  [[ "$output" != *"[cred]"* ]]
  [ "$(count_calls "GET $SECRETS_URL/shared-creds")" -eq 3 ]
  [ "$(cat "$HOME/.gemini/auth.json")" = "from-other-pod" ]
  [ "$(cat "$HOME/.codex/auth.json")" = "mine" ]
}

@test "credential_sync_loop: a command failing mid-step stops that step, not the loop" {
  # Tick 1 fails in sync, tick 2 in restore, tick 3 is clean.
  run_loop 3 '
sync_credentials() {
  echo "sync $tick begin"
  [ "$tick" -ne 1 ] || sh -c "exit 9"
  echo "sync $tick end"
}
restore_credentials() {
  echo "restore $tick begin"
  [ "$tick" -ne 2 ] || sh -c "exit 4"
  echo "restore $tick end"
}'

  [ "$status" -eq 0 ]
  expected='sync 1 begin
[cred] SYNC failed rc=9
sync 2 begin
sync 2 end
restore 2 begin
[cred] RESTORE failed rc=4
sync 3 begin
sync 3 end
restore 3 begin
restore 3 end'
  actual=$(sed -E \
    -e 's/^\[cred\] [a-z_]*sync[a-z_]* failed/[cred] SYNC failed/' \
    -e 's/^\[cred\] [a-z_]*restore[a-z_]* failed/[cred] RESTORE failed/' <<<"$output")
  [ "$actual" = "$expected" ]
}
