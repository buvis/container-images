#!/usr/bin/env bats

load lib/common

export BATS_TEST_TIMEOUT=60

setup() {
  git_clone="$REPO_ROOT/apps/koolna-git-clone"
  session_manager="$REPO_ROOT/apps/koolna-session-manager"
}

# Number of the first line of file $1 that equals $2, ignoring indentation.
# Fails when no line does.
line_of() {
  number="$(sed 's/^[[:space:]]*//' "$1" | grep -nxF -- "$2" | sed -n '1s/:.*//p')"
  if [ -z "$number" ]; then
    echo "$1 lacks the line: $2" >&2
    return 1
  fi
  echo "$number"
}

# File $1 holds line $2 before line $3.
assert_line_order() {
  earlier="$(line_of "$1" "$2")" || return 1
  later="$(line_of "$1" "$3")" || return 1
  echo "$1: '$2' at $earlier, '$3' at $later"
  [ "$earlier" -lt "$later" ]
}

# Pattern $1 matches no line of any script in either image. The first greps
# prove that each image has scripts to search: BSD grep exits 1, not 2, on a
# missing directory.
assert_absent_from_scripts() {
  grep -rqE --include='*.sh' -- '^' "$git_clone" || return 1
  grep -rqE --include='*.sh' -- '^' "$session_manager" || return 1
  run grep -rnE --include='*.sh' -- "$1" "$git_clone" "$session_manager"
  echo "grep status $status for $1"
  echo "$output"
  [ "$status" -eq 1 ]
}

@test "koolna-markers.env copies are identical" {
  cmp "$git_clone/koolna-markers.env" "$session_manager/koolna-markers.env"

  expected="$(cat <<'ENV'
KOOLNA_DIR="${KOOLNA_DIR:-/cache/.koolna}"
READY_MARKER="$KOOLNA_DIR/ready"
PHASE_FILE="$KOOLNA_DIR/phase"
FAILED_MARKER="$KOOLNA_DIR/failed"
PID_FILE="$KOOLNA_DIR/pid"
BOOTSTRAP_SH="$KOOLNA_DIR/bootstrap.sh"
ENV
)"
  for image in "$git_clone" "$session_manager"; do
    actual="$(grep -vE '^[[:space:]]*(#|$)' "$image/koolna-markers.env")"
    echo "$image assigns: $actual"
    [ "$actual" = "$expected" ]

    first="$(sed -n '1p' "$image/koolna-markers.env")"
    echo "$image first line: $first"
    printf '%s\n' "$first" | grep -qE '^#.*apps/koolna-git-clone/README\.md'
  done
}

@test "no script holds a marker path literal" {
  assert_absent_from_scripts '^[^#]*/cache/\.koolna'
  assert_absent_from_scripts '^[^#]*KOOLNA_DIR\}?/(ready|failed|phase|pid|bootstrap\.sh)'
}

@test "both images ship and load the env file" {
  for image in "$git_clone" "$session_manager"; do
    grep -nxF 'COPY koolna-markers.env /koolna-markers.env' "$image/Dockerfile"
  done

  assert_line_order "$git_clone/clone.sh" 'unset KOOLNA_DIR' '. /koolna-markers.env'
  assert_line_order "$session_manager/entrypoint.sh" 'unset KOOLNA_DIR' '. /koolna-markers.env'

  line_of "$git_clone/bootstrap.sh" '. "$(dirname "$0")/koolna-markers.env"'

  assert_line_order "$git_clone/clone.sh" \
    'cp /koolna-markers.env "$KOOLNA_DIR/koolna-markers.env"' \
    'cp /bootstrap.sh "$BOOTSTRAP_SH"'
}
