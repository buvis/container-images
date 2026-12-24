#!/usr/bin/env bats
#
# Tests for apps/koolna-git-clone/bootstrap.sh trap behaviour.
#
# The script's BOOTSTRAP_TEST_MODE env var lets us source it up to and
# including the trap installation, then return cleanly without running the
# tool-install pipeline. We then trigger an exit and assert the trap's
# side effects on the state-protocol files.

load lib/common

BOOTSTRAP="$REPO_ROOT/apps/koolna-git-clone/bootstrap.sh"

setup() {
  setup_isolated_dirs
}

teardown() {
  teardown_isolated_dirs
}

@test "bootstrap.sh: clears stale ready/failed/phase before publishing PID" {
  touch "$READY_MARKER" "$FAILED_MARKER" "$PHASE_FILE"
  BOOTSTRAP_TEST_MODE=1 KOOLNA_DIR="$KOOLNA_DIR" sh "$BOOTSTRAP"
  [ ! -f "$READY_MARKER" ]
  [ ! -f "$FAILED_MARKER" ]
  [ ! -f "$PHASE_FILE" ]
}

@test "bootstrap.sh: writes its PID to the pid file" {
  BOOTSTRAP_TEST_MODE=1 KOOLNA_DIR="$KOOLNA_DIR" sh "$BOOTSTRAP"
  pid_file="$KOOLNA_DIR/pid"
  [ -f "$pid_file" ]
  recorded=$(cat "$pid_file")
  [[ "$recorded" =~ ^[0-9]+$ ]]
}

@test "bootstrap.sh: EXIT trap touches FAILED and writes Failed: <phase> on non-zero exit" {
  cat > "$TEST_TMPDIR/run.sh" <<EOF
set -eu
export BOOTSTRAP_TEST_MODE=1
export KOOLNA_DIR="$KOOLNA_DIR"
. "$BOOTSTRAP"
phase "Custom step"
exit 42
EOF
  run sh "$TEST_TMPDIR/run.sh"
  [ "$status" -eq 42 ]
  [ -f "$FAILED_MARKER" ]
  [ -f "$PHASE_FILE" ]
  contents=$(cat "$PHASE_FILE")
  [ "$contents" = "Failed: Custom step (exit 42)" ]
}

@test "bootstrap.sh: EXIT trap is silent on zero exit" {
  cat > "$TEST_TMPDIR/run.sh" <<EOF
set -eu
export BOOTSTRAP_TEST_MODE=1
export KOOLNA_DIR="$KOOLNA_DIR"
. "$BOOTSTRAP"
phase "Step before clean exit"
exit 0
EOF
  run sh "$TEST_TMPDIR/run.sh"
  [ "$status" -eq 0 ]
  [ ! -f "$FAILED_MARKER" ]
  contents=$(cat "$PHASE_FILE")
  [ "$contents" = "Step before clean exit" ]
}

@test "bootstrap.sh: phase function writes to PHASE file and to stdout" {
  cat > "$TEST_TMPDIR/run.sh" <<EOF
set -eu
export BOOTSTRAP_TEST_MODE=1
export KOOLNA_DIR="$KOOLNA_DIR"
. "$BOOTSTRAP"
phase "Installing X"
EOF
  run sh "$TEST_TMPDIR/run.sh"
  [ "$status" -eq 0 ]
  [[ "$output" == *"[bootstrap] Installing X"* ]]
  [ "$(cat "$PHASE_FILE")" = "Installing X" ]
}

# mise self-install: the whole script runs, with mise absent from PATH.

# Serve $1 as the mise.run installer; curl then exits with $2 (default 0).
stub_installer() {
  use_stubs
  printf '%s\n' "$1" > "$TEST_TMPDIR/installer.sh"
  install_stub curl "printf '%s\n' \"\$*\" >> \"\$TEST_TMPDIR/curl.log\"
case \"\$*\" in
  *https://mise.run*) cat \"\$TEST_TMPDIR/installer.sh\"; exit ${2:-0} ;;
esac
exit 0"
  install_stub wget 'exit 1'
  install_stub sleep 'exit 0'
}

run_full_bootstrap() {
  mkdir -p "$TEST_TMPDIR/home"
  env -u DOTFILES_METHOD -u INIT_COMMAND -u BOOTSTRAP_TEST_MODE \
    HOME="$TEST_TMPDIR/home" PATH="$STUB_BIN:/usr/bin:/bin" \
    sh "$BOOTSTRAP" 2> "$TEST_TMPDIR/stderr"
}

assert_mise_install_failed() {
  grep -qF 'https://mise.run' "$TEST_TMPDIR/curl.log"
  [ "$status" -eq 1 ]
  [ "$(cat "$PHASE_FILE")" = "Failed: mise install (exit 1)" ]
  [ -f "$FAILED_MARKER" ]
  [ ! -f "$READY_MARKER" ]
  grep -qxF '[bootstrap] FATAL: mise install failed' "$TEST_TMPDIR/stderr"
}

@test "bootstrap.sh: fails when the mise installer outputs nothing" {
  stub_installer ""
  run run_full_bootstrap
  assert_mise_install_failed
}

@test "bootstrap.sh: fails with exit 1 when the mise installer script exits 9" {
  stub_installer "exit 9"
  run run_full_bootstrap
  assert_mise_install_failed
}

@test "bootstrap.sh: fails when curl cannot fetch the mise installer" {
  stub_installer "" 6
  run run_full_bootstrap
  assert_mise_install_failed
}

@test "bootstrap.sh: fails when the installer leaves only a similarly named binary" {
  stub_installer 'mkdir -p "$HOME/.local/bin"
printf "#!/bin/sh\nexit 0\n" > "$HOME/.local/bin/mise-installer"
chmod +x "$HOME/.local/bin/mise-installer"'
  run run_full_bootstrap
  assert_mise_install_failed
}

@test "bootstrap.sh: reaches Ready when the installer puts a working mise on PATH" {
  stub_installer 'mkdir -p "$HOME/.local/bin"
printf "#!/bin/sh\nexit 0\n" > "$HOME/.local/bin/mise"
chmod +x "$HOME/.local/bin/mise"'
  run run_full_bootstrap
  grep -qF 'https://mise.run' "$TEST_TMPDIR/curl.log"
  [ "$status" -eq 0 ]
  [ -f "$READY_MARKER" ]
  [ ! -f "$FAILED_MARKER" ]
  [[ "$(cat "$PHASE_FILE")" != Failed:* ]]
}
