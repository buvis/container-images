#!/usr/bin/env bats

load lib/common

export BATS_TEST_TIMEOUT=60

BOOTSTRAP="$REPO_ROOT/apps/koolna-git-clone/bootstrap.sh"

setup() {
  setup_isolated_dirs
  git_clone="$REPO_ROOT/apps/koolna-git-clone"
  session_manager="$REPO_ROOT/apps/koolna-session-manager"
}

teardown() {
  teardown_isolated_dirs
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

# Lines of file $1 that are neither blank nor a whole-line comment.
code_lines() {
  grep -vE '^[[:space:]]*(#|$)' "$1"
}

# The marker directory that env file $1 defaults to.
env_marker_dir() {
  sed -nE 's/^KOOLNA_DIR="\$\{KOOLNA_DIR:-([^}"]*)\}"$/\1/p' "$1"
}

# The file names that env file $1 puts in the marker directory, one a line.
env_marker_names() {
  sed -nE 's/^[A-Z_]+="\$KOOLNA_DIR\/([^"]*)"$/\1/p' "$1"
}

# Pattern $1 matches no line of any script in either image, whole-line comments
# aside. A `#` later in a line hides nothing, because it can sit in a string.
# The first greps prove that each image has scripts to search: BSD grep exits
# 1, not 2, on a missing directory.
assert_absent_from_scripts() {
  grep -rqE --include='*.sh' -- '^' "$git_clone" || return 1
  grep -rqE --include='*.sh' -- '^' "$session_manager" || return 1
  code="$(grep -rnE --include='*.sh' -- '^' "$git_clone" "$session_manager" \
    | grep -vE '^[^:]*:[0-9]+:[[:space:]]*#')" || return 1
  run grep -E -- "$1" <<< "$code"
  echo "grep status $status for $1"
  echo "$output"
  [ "$status" -eq 1 ]
}

# Dockerfile $1 copies the env file in its last stage, the one that ships.
assert_final_stage_ships_env() {
  echo "last stage of $1 must copy koolna-markers.env"
  awk '
    toupper($1) == "FROM" { shipped = 0 }
    $0 == "COPY koolna-markers.env /koolna-markers.env" { shipped = 1 }
    END { exit !shipped }
  ' "$1"
}

# Copy file $1 to $2 with its absolute container paths moved below $root.
relocate() {
  sed -E "s#(^|[[:space:]\"'=-])/(workspace|cache|tmp|koolna-markers\.env|bootstrap\.sh)#\1$root/\2#g" \
    "$1" > "$2"
}

# Lay out clone.sh and its files with their container paths below a temp root,
# and stub what it cannot run here. Sets root and installed.
setup_clone_container() {
  root="$TEST_TMPDIR/container"
  env_dir="$(env_marker_dir "$git_clone/koolna-markers.env")"
  [ -n "$env_dir" ]
  installed="$root$env_dir"
  mkdir -p "$root/workspace" "$root/cache" "$root/tmp"
  relocate "$git_clone/clone.sh" "$root/clone.sh"
  relocate "$git_clone/koolna-markers.env" "$root/koolna-markers.env"
  cp "$git_clone/bootstrap.sh" "$root/bootstrap.sh"

  use_stubs
  install_stub chown 'exit 0'
  install_stub git 'if [ "$1" = clone ]; then mkdir -p "$3/.git"; fi'
  # bootstrap.sh must never be installed without the env file it needs.
  install_stub cp "case \"\$*\" in
  *' $installed/bootstrap.sh')
    [ -f '$installed/koolna-markers.env' ] || { echo 'bootstrap.sh copied first' >&2; exit 1; } ;;
esac
exec /bin/cp \"\$@\""
}

# Run the laid-out clone.sh. $1 says which checkout it finds, for the log.
run_clone() {
  run env REPO_URL=https://example.com/repo.git REPO_BRANCH=master sh "$root/clone.sh"
  echo "clone.sh, $1 checkout: status $status, $output"
}

# Run clone.sh with its container paths below a temp root and assert that it
# installs both files in the default marker directory. That directory does not
# exist beforehand, and the inherited KOOLNA_DIR (set by setup_isolated_dirs)
# points elsewhere. The second run finds an existing checkout.
assert_clone_installs_env_and_bootstrap() {
  setup_clone_container

  for checkout in fresh existing; do
    rm -rf "$installed"
    run_clone "$checkout"
    [ "$status" -eq 0 ]
    cmp "$root/koolna-markers.env" "$installed/koolna-markers.env"
    cmp "$root/bootstrap.sh" "$installed/bootstrap.sh"
    [ -x "$installed/bootstrap.sh" ]
    [ -d "$root/workspace/.git" ]
  done
}

# Run bootstrap.sh to its end with no marker name inherited, only KOOLNA_DIR.
write_markers() {
  (
    unset READY_MARKER PHASE_FILE FAILED_MARKER PID_FILE
    run_full_bootstrap
  )
}

# Wait for the bootstrap as the session-manager does, with its own env file and
# lib.sh. The marker named $1 must exist first, so a mismatch cannot hang.
read_markers() {
  env -u READY_MARKER -u PHASE_FILE -u FAILED_MARKER -u PID_FILE sh -c '
set -eu
. "$REPO_ROOT/apps/koolna-session-manager/koolna-markers.env"
. "$REPO_ROOT/apps/koolna-session-manager/lib.sh"
set_bootstrap_step() { printf "%s\n" "$1" >> "$TEST_TMPDIR/steps"; }
eval "marker=\$$1"
[ -f "$marker" ]
wait_for_bootstrap
grep -qxE "[0-9]+" "$PID_FILE"
' sh "$1"
}

@test "writer and reader agree on a successful bootstrap" {
  stub_installer 'mkdir -p "$HOME/.local/bin"
printf "#!/bin/sh\nexit 0\n" > "$HOME/.local/bin/mise"
chmod +x "$HOME/.local/bin/mise"'
  run write_markers
  [ "$status" -eq 0 ]

  run read_markers READY_MARKER
  echo "reader status $status: $output"
  [ "$status" -eq 0 ]
}

@test "writer and reader agree on a failed bootstrap" {
  stub_installer ""
  run write_markers
  [ "$status" -eq 1 ]

  run read_markers FAILED_MARKER
  echo "reader status $status: $output"
  [ "$status" -eq 1 ]
  [[ "$output" == *"bootstrap failed: Failed: mise install (exit 1)"* ]]
}

@test "koolna-markers.env copies are identical" {
  cmp "$git_clone/koolna-markers.env" "$session_manager/koolna-markers.env"

  for image in "$git_clone" "$session_manager"; do
    first="$(sed -n '1p' "$image/koolna-markers.env")"
    echo "$image first line: $first"
    printf '%s\n' "$first" | grep -qE '^#.*apps/koolna-git-clone/README\.md'
  done
}

@test "no script holds a marker path literal" {
  env_file="$git_clone/koolna-markers.env"
  env_dir="$(env_marker_dir "$env_file")"
  names="$(env_marker_names "$env_file")"
  echo "marker dir '$env_dir', names: $names"
  [ -n "$env_dir" ]
  # Every assignment but KOOLNA_DIR must yield a name, or the scan has a hole.
  [ "$(grep -c . <<< "$names")" -eq "$(($(code_lines "$env_file" | grep -c .) - 1))" ]

  assert_absent_from_scripts "$(sed -e 's/\./\\./g' -e 's#/#/+#g' <<< "$env_dir")"
  alternation="$(sed 's/\./\\./g' <<< "$names" | paste -sd '|' -)"
  assert_absent_from_scripts "KOOLNA_DIR\\}?\"?/+\"?($alternation)"

  # Only the env file sets the contract names: no plain, exported or
  # ${NAME:=value} assignment in a script.
  assert_absent_from_scripts \
    '(^|[^A-Za-z0-9_])(KOOLNA_DIR|READY_MARKER|PHASE_FILE|FAILED_MARKER|PID_FILE|BOOTSTRAP_SH):?='
}

@test "both images ship and load the env file" {
  assert_final_stage_ships_env "$git_clone/Dockerfile"
  assert_final_stage_ships_env "$session_manager/Dockerfile"

  # entrypoint.sh cannot run here, so pin its first commands: nothing can use a
  # marker name, exit or branch before the env file is loaded.
  opening="$(code_lines "$session_manager/entrypoint.sh" | sed -n '1,3p')"
  echo "entrypoint.sh opens with: $opening"
  [ "$opening" = "$(printf '%s\n' 'set -eu' 'unset KOOLNA_DIR' '. /koolna-markers.env')" ]
  code_lines "$session_manager/entrypoint.sh" | grep -E '\$\{?PID_FILE([^A-Za-z0-9_]|$)'
  assert_absent_from_scripts 'KOOLNA_PID_FILE'

  line_of "$git_clone/bootstrap.sh" '. "$(dirname "$0")/koolna-markers.env"'

  assert_line_order "$git_clone/clone.sh" 'unset KOOLNA_DIR' '. /koolna-markers.env'
  assert_line_order "$git_clone/clone.sh" \
    'cp /koolna-markers.env "$KOOLNA_DIR/koolna-markers.env"' \
    'cp /bootstrap.sh "$BOOTSTRAP_SH"'
  assert_clone_installs_env_and_bootstrap
}

@test "clone.sh removes an earlier pod's state markers and nothing else" {
  setup_clone_container
  markers="$(env -u KOOLNA_DIR sh -c '. "$1" &&
    printf "%s\n" "$READY_MARKER" "$FAILED_MARKER" "$PHASE_FILE" "$PID_FILE"' \
    sh "$root/koolna-markers.env")"
  echo "markers: $markers"
  [ "$(sort -u <<< "$markers" | grep -c "^$installed/.")" -eq 4 ]

  # Neighbors that must survive, some with names close to a marker's.
  kept=("$installed/git-credentials" "$installed/dotfiles/config"
    "$installed/ready.bak" "$installed/stale-pid" "$root/cache/ready")

  # A recreated pod normally finds the checkout already there.
  for checkout in fresh existing; do
    mkdir -p "$installed/dotfiles"
    for file in "${kept[@]}"; do echo "keep $file" > "$file"; done
    while read -r marker; do echo "stale from before $checkout" > "$marker"; done <<< "$markers"

    run_clone "$checkout"
    [ "$status" -eq 0 ]
    for file in "${kept[@]}"; do
      echo "must keep $file"
      [ "$(cat "$file")" = "keep $file" ]
    done
    cmp "$root/bootstrap.sh" "$installed/bootstrap.sh"
    while read -r marker; do
      echo "must remove $marker"
      [ ! -e "$marker" ]
    done <<< "$markers"
  done
}

@test "markers.go agrees with koolna-markers.env" {
  go="$REPO_ROOT/apps/koolna-operator/internal/markers/markers.go"
  env_file="$git_clone/koolna-markers.env"

  go_dir="$(sed -nE 's/^[[:space:]]*KoolnaDir[[:space:]]*=[[:space:]]*"([^"]*)"$/\1/p' "$go")"
  go_bootstrap="$(sed -nE 's/^[[:space:]]*BootstrapScript[[:space:]]*=[[:space:]]*KoolnaDir \+ "([^"]*)"$/\1/p' "$go")"
  go_gitconfig="$(sed -nE 's/^[[:space:]]*GitConfig[[:space:]]*=[[:space:]]*KoolnaDir \+ "([^"]*)"$/\1/p' "$go")"
  go_pid="$(sed -nE 's/^[[:space:]]*PidFile[[:space:]]*=[[:space:]]*KoolnaDir \+ "([^"]*)"$/\1/p' "$go")"
  env_dir="$(env_marker_dir "$env_file")"
  env_bootstrap="$(sed -nE 's/^BOOTSTRAP_SH="\$KOOLNA_DIR([^"]*)"$/\1/p' "$env_file")"
  env_pid="$(sed -nE 's/^PID_FILE="\$KOOLNA_DIR([^"]*)"$/\1/p' "$env_file")"

  echo "KoolnaDir: go '$go_dir', env '$env_dir'"
  echo "BootstrapScript suffix: go '$go_bootstrap', env '$env_bootstrap'"
  echo "PidFile suffix: go '$go_pid', env '$env_pid'"
  echo "GitConfig suffix: go '$go_gitconfig'"
  [ -n "$go_dir" ]
  [ -n "$env_dir" ]
  [ -n "$go_bootstrap" ]
  [ -n "$env_bootstrap" ]
  [ -n "$go_gitconfig" ]
  [ "$go_dir" = "$env_dir" ]
  [ "$go_bootstrap" = "$env_bootstrap" ]
  [ -n "$go_pid" ]
  [ -n "$env_pid" ]
  [ "$go_pid" = "$env_pid" ]

  for script in "$git_clone/clone.sh" "$git_clone/bootstrap.sh" "$session_manager/entrypoint.sh"; do
    echo "$script must hold \"\$KOOLNA_DIR$go_gitconfig\""
    code_lines "$script" | grep -F -- "\"\$KOOLNA_DIR$go_gitconfig\""
  done
}
