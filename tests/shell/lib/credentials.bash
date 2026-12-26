# Shared setup, stubs and helpers for the credential-sync tests of
# apps/koolna-session-manager/lib.sh. Load after lib/common.
#
# The lib is sourced directly into each test's shell. NSENTER_USER and
# NSENTER_ROOT are stubbed to empty so commands run locally; curl is
# stubbed via PATH for HTTP-side tests.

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
#   POST_CODE, GET_CODE     HTTP code for POST (default 201) and GET (200)
#   CURL_RC                curl exit code; non-zero reports HTTP code 000
#   TOKEN_UNREADABLE        non-empty makes reading the token fail
# Each curl call is logged as "METHOD URL :: args" to $ARGV_LOG. A payload read
# from stdin ("@-") is logged as "METHOD URL :: body" to $BODY_LOG. $CURL_LOG
# holds one "METHOD URL :: args body" line per call.
stub_kube_api() {
  export CURL_LOG="$TEST_TMPDIR/curl.log"
  export ARGV_LOG="$TEST_TMPDIR/curl-argv.log"
  export BODY_LOG="$TEST_TMPDIR/curl-body.log"
  export SECRET_BODY="$TEST_TMPDIR/secret.json"
  export LAST_SYNC_HASH_FILE="$TEST_TMPDIR/last-sync-hash"
  export KOOLNA_AUTH_SECRET="auth-creds"
  export KOOLNA_SHARED_SECRET="shared-creds"
  export KOOLNA_NAMESPACE="team-a"
  export SECRETS_URL="https://kubernetes.default.svc/api/v1/namespaces/team-a/secrets"
  : > "$CURL_LOG"
  : > "$ARGV_LOG"
  : > "$BODY_LOG"
  echo '{"kind": "Secret", "data": {}}' > "$SECRET_BODY"

  install_stub curl '
args="$*" method=GET url="" fmt="" out="" data="" body=""
while [ $# -gt 0 ]; do
  case "$1" in
    -X) method="$2"; shift ;;
    -w) fmt="$2"; shift ;;
    -o) out="$2"; shift ;;
    -d|--data-binary) data="$2"; shift ;;
    -H|--cacert|--max-time) shift ;;
    https://*) url="$1" ;;
  esac
  shift
done
printf "%s\n" "$method $url :: $args " >> "$ARGV_LOG"
if [ "$data" = "@-" ]; then
  body=$(/bin/cat | tr "\n" " ")
  printf "%s\n" "$method $url :: $body" >> "$BODY_LOG"
fi
printf "%s\n" "$method $url :: $args ${body:+$body }" >> "$CURL_LOG"
case "$method $url" in
  "PATCH "*/shared-creds) code="${SHARED_CODE:-200}" ;;
  "PATCH "*) code="${AUTH_CODE:-200}" ;;
  "POST "*) code="${POST_CODE:-201}" ;;
  *) code="${GET_CODE:-200}" ;;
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

# Fake the main container: $HOME can only be reached through the NSENTER_USER
# and NSENTER_ROOT wrappers, which log each command to $NS_LOG as
# "USER <command>" or "ROOT <command>". Call it after creating the files, and
# `chmod 700 "$HOME"` before looking at them.
stub_main_container() {
  export NS_LOG="$TEST_TMPDIR/nsenter.log"
  : > "$NS_LOG"
  for who in USER ROOT; do
    install_stub "nsenter-$who" "
printf '$who %s\n' \"\$(printf '%s' \"\$*\" | tr '\n' ' ')\" >> \"\$NS_LOG\"
chmod 700 \"\$HOME\"
rc=0
\"\$@\" || rc=\$?
chmod 000 \"\$HOME\"
exit \$rc"
  done
  export NSENTER_USER="nsenter-USER" NSENTER_ROOT="nsenter-ROOT"
  chmod 000 "$HOME"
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

# Count the lines of file $2 that match the extended regex $1.
count_lines() {
  grep -cE -- "$1" "$2" || true
}

# $output without error lines printed by the shell or coreutils themselves, so
# a bare "Permission denied" does not count as the lib logging the problem.
lib_output() {
  printf '%s\n' "$output" | grep -vE '^([^ ]*/)?(sh|dash|bash|ls|cat|base64): ' || true
}
