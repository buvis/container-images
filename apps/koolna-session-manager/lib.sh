#!/bin/sh
# Helper functions for entrypoint.sh, extracted into a sourceable lib so the
# functions can be unit-tested standalone via tests/shell/.
#
# Required env when the credential functions are called (not when sourcing):
#   NSENTER_USER, NSENTER_ROOT, KOOLNA_UID, KOOLNA_GID, HOME
#   KOOLNA_AUTH_SECRET, KOOLNA_SHARED_SECRET, KOOLNA_NAMESPACE
#   KOOLNA_CREDENTIAL_PATHS
#
# Tests stub NSENTER_USER/NSENTER_ROOT to empty (so commands run locally) and
# put fake `curl` / `base64` shims on PATH where needed.

# Escape JSON-meaningful characters in a phase string so callers writing
# arbitrary content (e.g. dotfiles repos appending diagnostic detail) can't
# corrupt a merge-patch payload. Strips control chars (CR/LF/TAB) since the
# bootstrap-step annotation is single-line by contract.
json_escape() {
  printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' | tr -d '\r\n\t'
}

# Read a JSON string field from a Kubernetes Secret response body.
extract_field() {
  echo "$1" | sed -n 's/.*"'"$2"'"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p'
}

# Encode a relative path to a secret key: strip leading dots from segments,
# replace / with ---. Example: .claude/.credentials.json -> claude---credentials.json
path_to_key() {
  echo "$1" | sed 's|^\./||; s|^\.|/|; s|/\.|/|g; s|^/||; s|/|---|g'
}

restore_credential_file() {
  val="$1" key="$2" dest="$3"
  [ -z "$val" ] && return

  # Skip write if destination already matches incoming value. Compare the
  # round-tripped base64 form (same encoding pipeline as sync_credentials)
  # so the comparison is symmetric with what was last uploaded.
  if $NSENTER_USER sh -c "[ -f '$dest' ]"; then
    current=$($NSENTER_USER sh -c "base64 < '$dest' | tr -d '\\n'" 2>/dev/null || true)
    if [ "$current" = "$val" ]; then
      return
    fi
  fi

  dir=$(dirname "$dest")
  $NSENTER_ROOT mkdir -p "$dir"
  $NSENTER_ROOT chown "$KOOLNA_UID:$KOOLNA_GID" "$dir"
  if ! echo "$val" | $NSENTER_USER sh -c "base64 -d > '$dest'" 2>/dev/null; then
    echo "credential-restore: failed decoding $key"
  else
    $NSENTER_ROOT chown "$KOOLNA_UID:$KOOLNA_GID" "$dest"
    echo "credential-restore: wrote $dest"
  fi
}

restore_credentials() {
  [ -z "${KOOLNA_SHARED_SECRET:-}" ] && return
  ns="${KOOLNA_NAMESPACE:-default}"
  secret_name="$KOOLNA_SHARED_SECRET"

  TOKEN=$(cat /var/run/secrets/kubernetes.io/serviceaccount/token) || {
    echo "credential-restore: cannot read service account token"
    return 1
  }
  CA_CERT=/var/run/secrets/kubernetes.io/serviceaccount/ca.crt
  API_SERVER="https://kubernetes.default.svc"

  resp=$(curl -s --max-time 30 -w "\n%{http_code}" -H "Authorization: Bearer $TOKEN" \
    --cacert "$CA_CERT" \
    "$API_SERVER/api/v1/namespaces/$ns/secrets/$secret_name") || {
    rc=$?
    echo "credential-restore: curl failed rc=$rc reading $ns/$secret_name"
    return "$rc"
  }
  http_code=$(echo "$resp" | tail -n1)
  body=$(echo "$resp" | sed '$d')

  [ "$http_code" = "404" ] && return
  if [ "$http_code" != "200" ]; then
    echo "credential-restore: failed ($http_code) reading $ns/$secret_name"
    return
  fi

  IFS=','
  for cred_path in $KOOLNA_CREDENTIAL_PATHS; do
    unset IFS
    key=$(path_to_key "$cred_path")

    # Try exact key match (file entry)
    val=$(extract_field "$body" "$key")
    if [ -n "$val" ]; then
      restore_credential_file "$val" "$key" "$HOME/$cred_path"
      continue
    fi

    # Try prefix match (directory entry)
    dir_keys=$(echo "$body" | grep -o "\"${key}---[^\"]*\"" | tr -d '"')
    for dk in $dir_keys; do
      suffix=$(echo "$dk" | sed "s|^${key}---||")
      val=$(extract_field "$body" "$dk")
      restore_credential_file "$val" "$dk" "$HOME/$cred_path/$suffix"
    done
  done
  unset IFS
}

upsert_secret() {
  secret_name="$1" ns="$2" data_fields="$3" labels="$4"

  TOKEN=$(cat /var/run/secrets/kubernetes.io/serviceaccount/token) || {
    echo "credential-sync: cannot read service account token"
    return 1
  }
  CA_CERT=/var/run/secrets/kubernetes.io/serviceaccount/ca.crt
  API_SERVER="https://kubernetes.default.svc"

  # Use PATCH to merge keys instead of PUT which replaces the entire secret.
  # This prevents wiping credentials that exist in the secret but not yet in
  # this pod (e.g. .claude/.credentials.json before the user authenticates).
  payload="{\"apiVersion\": \"v1\", \"kind\": \"Secret\", \"metadata\": {\"name\": \"$secret_name\", \"namespace\": \"$ns\", \"labels\": {$labels}}, \"type\": \"Opaque\", \"data\": {$data_fields}}"

  # The payload goes on stdin: a single argument is limited to 128 KiB.
  resp=$(printf '%s' "$payload" | curl -s --max-time 30 -o /dev/null -w "%{http_code}" -X PATCH \
    -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/strategic-merge-patch+json" \
    --cacert "$CA_CERT" \
    "$API_SERVER/api/v1/namespaces/$ns/secrets/$secret_name" \
    -d @-) || resp="curl rc=$?"
  if [ "$resp" = "404" ]; then
    resp=$(printf '%s' "$payload" | curl -s --max-time 30 -o /dev/null -w "%{http_code}" -X POST \
      -H "Authorization: Bearer $TOKEN" \
      -H "Content-Type: application/json" \
      --cacert "$CA_CERT" \
      "$API_SERVER/api/v1/namespaces/$ns/secrets" \
      -d @-) || resp="curl rc=$?"
  fi
  if [ "$resp" != "200" ] && [ "$resp" != "201" ]; then
    echo "credential-sync: failed ($resp) syncing to $ns/$secret_name"
    return 1
  fi
  return 0
}

# Append one credential file to data_fields. Sets sync_rc=1 if it cannot be read.
capture_credential() {
  # An empty file is normal: skip it without logging on every poll.
  $NSENTER_USER sh -c '[ -r "$1" ] && [ ! -s "$1" ]' sh "$1" && return 0

  # One invalid key would make the API reject the whole Secret.
  case "$2" in
    *[!-._a-zA-Z0-9]*)
      echo "credential-sync: skipping $1: not a valid Secret key"
      return 0
      ;;
  esac
  if [ "${#2}" -gt 253 ]; then
    echo "credential-sync: skipping $1: Secret key longer than 253 characters"
    return 0
  fi

  # base64 runs on its own first: in a pipeline, tr would hide its failure.
  encoded=$($NSENTER_USER sh -c 'out=$(base64 < "$1") || exit; printf %s "$out" | tr -d "\n"' sh "$1") || encoded=""
  if [ -z "$encoded" ]; then
    echo "credential-sync: cannot read $1"
    sync_rc=1
    return 0
  fi
  data_fields="${data_fields:+$data_fields, }\"$2\": \"$encoded\""
}

# Upsert data_fields into the Secrets unless unchanged. Returns 1 on failure.
upload_credentials() {
  ns="${KOOLNA_NAMESPACE:-default}"

  # Skip the API round-trip entirely if nothing changed since the last sync.
  # The hash covers the full data_fields payload, so any key add/remove or
  # content change forces a resync.
  current_hash=$(printf '%s' "$data_fields" | sha256sum | awk '{print $1}')
  last_hash_file="${LAST_SYNC_HASH_FILE:-/tmp/.koolna-last-sync-hash}"
  if [ -f "$last_hash_file" ] && [ "$(cat "$last_hash_file")" = "$current_hash" ]; then
    return 0
  fi

  # Sync to per-workspace secret. The `|| rc=$?` form is required because
  # `set -e` (script header) would otherwise exit the script on any non-zero
  # upsert_secret return BEFORE the assignment runs, killing the sidecar
  # instead of letting us record the failure.
  auth_rc=0
  upsert_secret "$KOOLNA_AUTH_SECRET" "$ns" "$data_fields" "\"koolna.buvis.net/type\": \"credentials\"" || auth_rc=$?

  # Also sync to shared secret so new workspaces restore these credentials
  shared_rc=0
  if [ -n "${KOOLNA_SHARED_SECRET:-}" ]; then
    upsert_secret "$KOOLNA_SHARED_SECRET" "$ns" "$data_fields" "\"koolna.buvis.net/type\": \"credentials\"" || shared_rc=$?
  fi

  # Only record the hash when every attempted upsert succeeded. Otherwise drop
  # it: one Secret may already hold the new content, so reverting the file must
  # not match the old hash and skip the upload.
  if [ "$auth_rc" -eq 0 ] && [ "$shared_rc" -eq 0 ]; then
    printf '%s' "$current_hash" > "$last_hash_file"
  else
    rm -f "$last_hash_file"
    return 1
  fi
}

# Upload local credentials. Returns 1 if anything could not be read or uploaded,
# so the caller skips the restore that would overwrite the local file.
sync_credentials() {
  # With the target process gone, every file test below would just be false.
  $NSENTER_USER true || { echo "credential-sync: cannot enter main container"; return 1; }

  sync_rc=0
  data_fields=""

  IFS=','
  for cred_path in $KOOLNA_CREDENTIAL_PATHS; do
    unset IFS
    full_path="$HOME/$cred_path"

    if $NSENTER_USER sh -c '[ -f "$1" ]' sh "$full_path"; then
      capture_credential "$full_path" "$(path_to_key "$cred_path")"
    elif $NSENTER_USER sh -c '[ -d "$1" ]' sh "$full_path"; then
      files=$($NSENTER_USER sh -c 'ls "$1"' sh "$full_path") || {
        echo "credential-sync: cannot list $full_path"
        sync_rc=1
        continue
      }
      for fname in $files; do
        $NSENTER_USER sh -c '[ -f "$1" ]' sh "$full_path/$fname" || continue
        capture_credential "$full_path/$fname" "$(path_to_key "$cred_path/$fname")"
      done
    fi
  done
  unset IFS

  if [ -n "$data_fields" ]; then
    upload_credentials || sync_rc=1
  fi
  return "$sync_rc"
}

# Poll forever. A failed step is logged and never ends the loop.
# restore is skipped after a failed sync: the Secret may be older than the local file.
# Not `"$step" || echo ...`: that would disable errexit inside the step.
credential_sync_loop() {
  while true; do
    sleep 30
    for step in sync_credentials restore_credentials; do
      set +e
      ( set -e; "$step" )
      rc=$?
      set -e
      if [ "$rc" -ne 0 ]; then
        note=""
        if [ "$step" = sync_credentials ]; then note=", restore skipped"; fi
        echo "[cred] $step failed rc=$rc$note"
        break
      fi
    done
  done
}

# Ensure ~/.claude.json carries hasCompletedOnboarding=true so the interactive
# `claude` CLI skips the theme picker / login banner. Runs once after the
# main container's bootstrap finishes (post-`/cache/.koolna/ready`), then is
# pushed straight to the shared Secret via sync_credentials so subsequent
# restore_credentials polls see matching content and no-op.
ensure_claude_onboarded() {
  err_file=$(mktemp)
  if ! $NSENTER_USER python3 -c "
import json
path = '$HOME/.claude.json'
try:
    with open(path) as f:
        cfg = json.load(f)
except (FileNotFoundError, ValueError):
    cfg = {}
if cfg.get('hasCompletedOnboarding') is not True:
    cfg['hasCompletedOnboarding'] = True
    with open(path, 'w') as f:
        json.dump(cfg, f, indent=2)
" 2>"$err_file"; then
    echo "warning: failed to set claude onboarding flag"
    while IFS= read -r err_line; do
      echo "  $err_line"
    done <"$err_file"
  fi
  rm -f "$err_file"
}

# Wait until PID_FILE holds the numeric PID of a live process, then set
# TARGET_PID and record it in TARGET_PID_FILE. Call it directly, never in
# $(...). Returns 1 on timeout or if the record cannot be written.
#
# Required env: PID_FILE. Optional: TARGET_PID_FILE, PROC_DIR,
# PID_WAIT_ATTEMPTS, POLL_INTERVAL.
wait_for_target_pid() {
  attempts="${PID_WAIT_ATTEMPTS:-60}"
  attempt=1
  while true; do
    value=""
    if [ -f "$PID_FILE" ] && value=$(cat "$PID_FILE" 2>/dev/null); then
      case "$value" in
        '' | *[!0-9]*) ;;
        *)
          # The second read rejects a value that changed during the check.
          if [ -d "${PROC_DIR:-/proc}/$value" ] &&
            again=$(cat "$PID_FILE" 2>/dev/null) &&
            [ "$again" = "$value" ]; then
            TARGET_PID="$value"
            printf '%s\n' "$TARGET_PID" > "${TARGET_PID_FILE:-/tmp/koolna-target-pid}" || return 1
            return 0
          fi
          ;;
      esac
    fi
    [ "$attempt" -ge "$attempts" ] && break
    attempt=$((attempt + 1))
    sleep "${POLL_INTERVAL:-1}" || return 1
  done
  echo "timeout: no live koolna PID in $PID_FILE after $attempts attempts (last value: '$value')"
  return 1
}

# Wait for bootstrap.sh to write /cache/.koolna/ready, forwarding any phase
# changes to the bootstrap-step annotation as we go. Stops polling once the
# failed marker appears so a late phase write from a child process cannot
# overwrite the recorded failure. Returns 0 on success, 1 if the failed
# marker appeared (caller surfaces the failure and exits the entrypoint).
#
# Required env: READY_MARKER, PHASE_FILE, FAILED_MARKER, plus a callable
# set_bootstrap_step. POLL_INTERVAL defaults to 1s; tests override to 0.
wait_for_bootstrap() {
  poll_interval="${POLL_INTERVAL:-1}"
  last_phase=""
  while [ ! -f "$READY_MARKER" ]; do
    if [ -f "$PHASE_FILE" ]; then
      cur_phase=$(cat "$PHASE_FILE" 2>/dev/null || true)
      if [ -n "$cur_phase" ] && [ "$cur_phase" != "$last_phase" ]; then
        set_bootstrap_step "$cur_phase"
        last_phase="$cur_phase"
      fi
    fi
    if [ -f "$FAILED_MARKER" ]; then
      break
    fi
    sleep "$poll_interval"
  done

  if [ -f "$FAILED_MARKER" ]; then
    # Final forward of the failure phase. Closes a race where the trap's
    # phase write lands AFTER this iteration's read but BEFORE the marker
    # check, leaving last_phase pointing at the pre-trap value.
    final_phase=$(cat "$PHASE_FILE" 2>/dev/null || echo unknown)
    if [ -n "$final_phase" ] && [ "$final_phase" != "$last_phase" ]; then
      set_bootstrap_step "$final_phase"
    fi
    echo "bootstrap failed: $final_phase"
    return 1
  fi
  return 0
}

# create_web_remote_session <command> <tmux config path>
create_web_remote_session() {
  if tmux -f "$2" new-session -d -s web-remote "$1"; then
    return 0
  fi
  # A concurrent koolna-attach can create the session first, from a server
  # that started without our config.
  tmux has-session -t web-remote || return 1
  tmux source-file "$2" || echo "tmux config reload failed rc=$?"
  return 0
}
