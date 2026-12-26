#!/usr/bin/env bats
#
# Tests for how apps/koolna-session-manager/lib.sh captures credential files
# and uploads them.

load lib/common
load lib/credentials

# Make base64 print partial output and fail for any input containing BROKEN.
stub_failing_base64() {
  export REAL_BASE64="$(command -v base64)"
  install_stub base64 '
input="$TEST_TMPDIR/base64-input.$$"
last=""
for arg in "$@"; do last=$arg; done
if [ -f "$last" ]; then /bin/cat "$last"; else /bin/cat; fi > "$input"
if grep -q BROKEN "$input"; then
  printf "cGFydGlhbA"
  exit 1
fi
exec "$REAL_BASE64" < "$input"'
}

@test "sync_credentials: PATCH and the POST after a 404 get the payload on stdin, not in argv" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json,.gemini/auth.json"
  write_cred .codex/auth.json first-secret
  write_cred .gemini/auth.json second-secret

  AUTH_CODE=404 run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]

  # PATCH and POST for the workspace Secret, PATCH for the shared one.
  [ "$(count_lines '' "$ARGV_LOG")" -eq 3 ]
  [ "$(count_lines ' (-d|--data-binary) @- ' "$ARGV_LOG")" -eq 3 ]
  for secret in first-secret second-secret "$(b64 first-secret)" \
    "$(b64 second-secret)" '"data"'; do
    [[ "$(cat "$ARGV_LOG")" != *"$secret"* ]]
  done

  for call in "PATCH $SECRETS_URL/auth-creds" "POST $SECRETS_URL" \
    "PATCH $SECRETS_URL/shared-creds"; do
    body=$(grep -F -- "$call :: " "$BODY_LOG")
    [[ "$body" == *"\"codex---auth.json\": \"$(b64 first-secret)\""* ]]
    [[ "$body" == *"\"gemini---auth.json\": \"$(b64 second-secret)\""* ]]
  done
}

@test "sync_credentials: a payload above 128 KiB is uploaded whole" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json"
  mkdir -p "$HOME/.codex"
  awk 'BEGIN { for (i = 0; i < 20000; i++) printf "line-%05d\n", i }' \
    > "$HOME/.codex/auth.json"
  expected=$(base64 < "$HOME/.codex/auth.json" | tr -d '\n')

  run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]

  [ "$(wc -c < "$ARGV_LOG")" -lt 4096 ]
  [ "$(count_lines '^PATCH ' "$BODY_LOG")" -eq 2 ]
  while IFS= read -r body; do
    [[ "$body" == *"\"codex---auth.json\": \"$expected\""* ]]
  done < "$BODY_LOG"
}

@test "sync_credentials: files with invalid Secret keys are skipped and named, others sync" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex,.gemini/bad@name,.claude.json"
  write_cred .codex/Ok_x-1.JSON valid-in-dir
  write_cred '.codex/x~' tilde-value
  write_cred .codex/y+z plus-value
  write_cred .gemini/bad@name at-value
  write_cred .claude.json valid-single

  run_guarded sync_credentials
  [[ "$output" == *"returned=0;"* ]]
  [[ "$(lib_output)" == *"x~"* ]]
  [[ "$(lib_output)" == *"y+z"* ]]
  [[ "$(lib_output)" == *"bad@name"* ]]
  [[ "$(lib_output)" != *Ok_x* ]]
  [[ "$(lib_output)" != *claude.json* ]]

  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"codex---Ok_x-1.JSON\": \"$(b64 valid-in-dir)\""* ]]
  [[ "$sent" == *"\"claude.json\": \"$(b64 valid-single)\""* ]]
  for skipped in 'x~' 'y+z' 'bad@name' "$(b64 tilde-value)" \
    "$(b64 plus-value)" "$(b64 at-value)"; do
    [[ "$sent" != *"$skipped"* ]]
  done
  [ -s "$LAST_SYNC_HASH_FILE" ]
}

@test "sync_credentials: only invalid keys means nothing is uploaded and no failure" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex,.gemini/bad@name"
  write_cred '.codex/x~' tilde-value
  write_cred .gemini/bad@name at-value

  run_guarded sync_credentials

  [[ "$output" == *"returned=0;"* ]]
  [[ "$(lib_output)" == *"x~"* ]]
  [[ "$(lib_output)" == *"bad@name"* ]]
  [ ! -s "$CURL_LOG" ]
}

@test "sync_credentials: a key of 253 characters syncs, one of 254 is skipped and named" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex"
  longest=$(printf '%0245d' 0 | tr 0 a)
  too_long=$(printf '%0246d' 0 | tr 0 b)
  write_cred ".codex/$longest" fits-value
  write_cred ".codex/$too_long" too-long-value

  run_guarded sync_credentials

  [[ "$output" == *"returned=0;"* ]]
  [[ "$(lib_output)" == *"$too_long"* ]]
  [[ "$(lib_output)" != *"$longest"* ]]
  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"codex---$longest\": \"$(b64 fits-value)\""* ]]
  [[ "$sent" != *"$too_long"* ]]
  [[ "$sent" != *"$(b64 too-long-value)"* ]]
}

@test "sync_credentials: partial base64 output from a failed encoder is never uploaded" {
  stub_kube_api
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json,.gemini,.claude.json"
  write_cred .codex/auth.json BROKEN-single
  write_cred .gemini/a.json good-in-dir
  write_cred .gemini/b.json BROKEN-in-dir
  write_cred .claude.json good-single
  stub_failing_base64

  run_guarded sync_credentials

  [[ "$output" == *"returned=1;"* ]]
  [[ "$(lib_output)" == *codex*auth.json* ]]
  [[ "$(lib_output)" == *gemini*b.json* ]]
  [[ "$(lib_output)" != *gemini*a.json* ]]
  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"gemini---a.json\": \"$(b64 good-in-dir)\""* ]]
  [[ "$sent" == *"\"claude.json\": \"$(b64 good-single)\""* ]]
  [[ "$sent" != *cGFydGlhbA* ]]
  [[ "$sent" != *codex---auth.json* ]]
  [[ "$sent" != *gemini---b.json* ]]
}

@test "sync_credentials: a HOME containing a single quote still syncs files and directories" {
  stub_kube_api
  export HOME="$TEST_TMPDIR/o'brien"
  export KOOLNA_CREDENTIAL_PATHS=".codex/auth.json,.gemini"
  write_cred .codex/auth.json quoted-single
  write_cred .gemini/a.json quoted-in-dir
  write_cred .gemini/empty.json ""

  run_guarded sync_credentials

  [ "$output" = "returned=0;" ]
  sent=$(cat "$CURL_LOG")
  [[ "$sent" == *"\"codex---auth.json\": \"$(b64 quoted-single)\""* ]]
  [[ "$sent" == *"\"gemini---a.json\": \"$(b64 quoted-in-dir)\""* ]]
  [[ "$sent" != *gemini---empty.json* ]]
}
