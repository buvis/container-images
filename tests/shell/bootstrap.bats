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
  # A generated run.sh sources bootstrap.sh, which loads the env file next to $0.
  cp "$REPO_ROOT/apps/koolna-git-clone/koolna-markers.env" "$TEST_TMPDIR/"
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

@test "bootstrap.sh: fails when the installer leaves a mise that cannot run" {
  stub_installer 'mkdir -p "$HOME/.local/bin"
printf "#!/bin/sh\nexit 126\n" > "$HOME/.local/bin/mise"
chmod +x "$HOME/.local/bin/mise"'
  run run_full_bootstrap
  assert_mise_install_failed
}

@test "bootstrap.sh: does not accept a broken mise left by an earlier boot" {
  stub_installer ""
  mkdir -p "$TEST_TMPDIR/home/.local/bin"
  printf '#!/bin/sh\nexit 126\n' > "$TEST_TMPDIR/home/.local/bin/mise"
  chmod +x "$TEST_TMPDIR/home/.local/bin/mise"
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

# bare-git dotfiles: real git against local source repos; mise and network stubbed.

# Isolate git and HOME, then build a source repo with two files on master.
setup_dotfiles() {
  GIT_BIN_DIR=$(dirname "$(command -v git)")
  use_stubs
  install_stub mise 'exit 0'
  install_stub sleep 'exit 0'
  install_stub curl 'exit 1'
  install_stub wget 'exit 1'
  unset GIT_DIR GIT_WORK_TREE GIT_CONFIG_GLOBAL XDG_CONFIG_HOME
  export HOME="$TEST_TMPDIR/home" GIT_CONFIG_NOSYSTEM=1
  export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com
  export GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
  mkdir -p "$HOME"
  SRC="$TEST_TMPDIR/dotfiles"
  CACHE="$TEST_TMPDIR/dotfiles-cache"
  LOG="$TEST_TMPDIR/boot.log"
  git init -q -b master "$SRC"
  commit_file "$SRC" .bashrc "bashrc v1"
  commit_file "$SRC" .config/app/settings "settings v1"
}

# commit_file <repo> <path> <content>
commit_file() {
  mkdir -p "$(dirname "$1/$2")"
  printf '%s\n' "$3" > "$1/$2"
  git -C "$1" add -- "$2"
  git -C "$1" commit -q -m "test: add fixture"
}

# boot_dotfiles [repo-url]: run the whole script, all output into $LOG.
boot_dotfiles() {
  env -u INIT_COMMAND -u BOOTSTRAP_TEST_MODE -u DOTFILES_BARE_DIR \
    PATH="$STUB_BIN:$GIT_BIN_DIR:/usr/bin:/bin" DOTFILES_METHOD=bare-git \
    DOTFILES_REPO="${1:-$SRC}" DOTFILES_CACHE="$CACHE" \
    sh "$BOOTSTRAP" > "$LOG" 2>&1
}

# A cache left by an earlier boot, with a sentinel that a re-clone would remove.
seed_cache() {
  git clone -q --bare --no-hardlinks "${1:-$SRC}" "$CACHE"
  touch "$CACHE/sentinel"
}

# A home repo left by an earlier boot, checked out on branch $1.
seed_home() {
  git clone -q --bare --no-hardlinks "$SRC" "$HOME/.cfg"
  git --git-dir="$HOME/.cfg" --work-tree="$HOME" checkout -q -f "${1:-master}"
  touch "$HOME/.cfg/sentinel"
}

# rev <git-dir> [ref]
rev() {
  git --git-dir="$1" rev-parse "${2:-HEAD}"
}

assert_booted() {
  printf '%s\n' "$(< "$LOG")"
  [ "$status" -eq 0 ]
  [ -f "$READY_MARKER" ]
  [ ! -f "$FAILED_MARKER" ]
}

refute_logged() {
  if grep -qF -- "$1" "$LOG"; then return 1; fi
}

# assert_home <.bashrc content> <settings content>
assert_home() {
  [ "$(< "$HOME/.bashrc")" = "$1" ]
  [ "$(< "$HOME/.config/app/settings")" = "$2" ]
}

@test "bootstrap.sh: cold boot clones into DOTFILES_CACHE and checks out into HOME" {
  setup_dotfiles
  run boot_dotfiles
  assert_booted
  [ "$(git --git-dir="$CACHE" rev-parse --is-bare-repository)" = "true" ]
  [ "$(git --git-dir="$CACHE" config remote.origin.url)" = "$SRC" ]
  [ "$(rev "$CACHE")" = "$(rev "$SRC/.git")" ]
  [ "$(rev "$HOME/.cfg")" = "$(rev "$SRC/.git")" ]
  assert_home "bashrc v1" "settings v1"
}

@test "bootstrap.sh: warm boot keeps the cache and fetches all branches" {
  setup_dotfiles
  git -C "$SRC" branch work
  seed_cache
  commit_file "$SRC" .bashrc "bashrc v2"
  git -C "$SRC" checkout -q work
  commit_file "$SRC" .workrc "work v2"
  git -C "$SRC" checkout -q master
  run boot_dotfiles
  assert_booted
  [ -f "$CACHE/sentinel" ]
  [ "$(rev "$CACHE" refs/heads/master)" = "$(rev "$SRC/.git" master)" ]
  [ "$(rev "$CACHE" refs/heads/work)" = "$(rev "$SRC/.git" work)" ]
  assert_home "bashrc v2" "settings v1"
  [ ! -e "$HOME/.workrc" ]
  refute_logged 'dotfiles cache fetch failed'
}

@test "bootstrap.sh: offline warm boot uses the cached copy and says so" {
  setup_dotfiles
  seed_cache
  mv "$SRC" "$TEST_TMPDIR/offline"
  run boot_dotfiles
  assert_booted
  grep -qxF '[bootstrap] dotfiles cache fetch failed, using cached copy' "$LOG"
  [ -f "$CACHE/sentinel" ]
  assert_home "bashrc v1" "settings v1"
}

# assert_recloned_for <cached-url> <requested-url>
assert_recloned_for() {
  seed_cache "$1"
  run boot_dotfiles "$2"
  assert_booted
  [ ! -e "$CACHE/sentinel" ]
  [ "$(git --git-dir="$CACHE" config remote.origin.url)" = "$2" ]
  [ "$(rev "$HOME/.cfg")" = "$(rev "$2/.git")" ]
}

@test "bootstrap.sh: re-clones when the requested URL extends the cached URL" {
  setup_dotfiles
  git clone -q "$SRC" "$SRC-fork"
  commit_file "$SRC-fork" .bashrc "bashrc fork"
  assert_recloned_for "$SRC" "$SRC-fork"
  assert_home "bashrc fork" "settings v1"
}

@test "bootstrap.sh: re-clones when the requested URL is a prefix of the cached URL" {
  setup_dotfiles
  git clone -q "$SRC" "$SRC-fork"
  commit_file "$SRC-fork" .bashrc "bashrc fork"
  assert_recloned_for "$SRC-fork" "$SRC"
  assert_home "bashrc v1" "settings v1"
}

@test "bootstrap.sh: re-clones when the source default branch was renamed" {
  setup_dotfiles
  seed_cache
  git -C "$SRC" branch -m master trunk
  commit_file "$SRC" .bashrc "bashrc trunk"
  run boot_dotfiles
  assert_booted
  [ ! -e "$CACHE/sentinel" ]
  [ "$(git --git-dir="$CACHE" symbolic-ref HEAD)" = "refs/heads/trunk" ]
  [ "$(rev "$HOME/.cfg")" = "$(rev "$SRC/.git" trunk)" ]
  assert_home "bashrc trunk" "settings v1"
}

@test "bootstrap.sh: warm boot follows a new source default branch when the old one remains" {
  setup_dotfiles
  seed_cache
  git -C "$SRC" checkout -q -b trunk
  commit_file "$SRC" .bashrc "bashrc trunk"
  run boot_dotfiles
  assert_booted
  [ "$(git --git-dir="$CACHE" symbolic-ref HEAD)" = "refs/heads/trunk" ]
  [ "$(rev "$HOME/.cfg")" = "$(rev "$SRC/.git" trunk)" ]
  assert_home "bashrc trunk" "settings v1"
}

@test "bootstrap.sh: populates HOME from a home repo that was never checked out" {
  setup_dotfiles
  seed_cache
  git clone -q --bare --no-hardlinks "$SRC" "$HOME/.cfg"
  [ ! -e "$HOME/.cfg/index" ]
  [ ! -e "$HOME/.bashrc" ]
  run boot_dotfiles
  assert_booted
  [ "$(rev "$HOME/.cfg")" = "$(rev "$SRC/.git" master)" ]
  assert_home "bashrc v1" "settings v1"
}

# Path of the loose object in the cache that holds $1 from the source HEAD.
cache_object() {
  oid=$(git -C "$SRC" rev-parse "HEAD:$1")
  printf '%s/objects/%s/%s' "$CACHE" "${oid%"${oid#??}"}" "${oid#??}"
}

assert_cache_rebuilt() {
  run boot_dotfiles
  assert_booted
  [ ! -e "$CACHE/sentinel" ]
  git --git-dir="$CACHE" fsck --full
  git --git-dir="$HOME/.cfg" fsck --full
  assert_home "bashrc v1" "settings v1"
}

@test "bootstrap.sh: re-clones a cache with a corrupt blob" {
  setup_dotfiles
  seed_cache
  object=$(cache_object .config/app/settings)
  [ -f "$object" ]
  chmod u+w "$object"
  printf 'garbage' > "$object"
  assert_cache_rebuilt
}

@test "bootstrap.sh: re-clones a cache with a missing blob" {
  setup_dotfiles
  seed_cache
  object=$(cache_object .bashrc)
  [ -f "$object" ]
  rm -f "$object"
  assert_cache_rebuilt
}

@test "bootstrap.sh: removes stale lock files and still refreshes the cache" {
  setup_dotfiles
  git -C "$SRC" branch feature/x
  seed_cache
  mkdir -p "$CACHE/refs/heads/feature"
  touch "$CACHE/HEAD.lock" "$CACHE/config.lock" "$CACHE/index.lock" \
    "$CACHE/packed-refs.lock" "$CACHE/refs/heads/master.lock" \
    "$CACHE/refs/heads/feature/x.lock"
  commit_file "$SRC" .bashrc "bashrc v2"
  run boot_dotfiles
  assert_booted
  [ -f "$CACHE/sentinel" ]
  [ -z "$(find "$CACHE" "$HOME/.cfg" -name '*.lock')" ]
  assert_home "bashrc v2" "settings v1"
}

@test "bootstrap.sh: fast-forwards an existing home repo" {
  setup_dotfiles
  seed_home
  commit_file "$SRC" .bashrc "bashrc v2"
  commit_file "$SRC" .config/app/settings "settings v2"
  run boot_dotfiles
  assert_booted
  [ -f "$HOME/.cfg/sentinel" ]
  [ "$(rev "$HOME/.cfg")" = "$(rev "$SRC/.git" master)" ]
  assert_home "bashrc v2" "settings v2"
  refute_logged 'dotfiles fetch failed'
}

@test "bootstrap.sh: home repo on another branch stays on its own commit" {
  setup_dotfiles
  git -C "$SRC" branch work
  seed_home work
  before=$(rev "$HOME/.cfg")
  commit_file "$SRC" .bashrc "bashrc v2"
  run boot_dotfiles
  assert_booted
  [ "$(git --git-dir="$HOME/.cfg" symbolic-ref HEAD)" = "refs/heads/work" ]
  [ "$(rev "$HOME/.cfg")" = "$before" ]
  assert_home "bashrc v1" "settings v1"
}

@test "bootstrap.sh: home repo on another branch fast-forwards that branch only" {
  setup_dotfiles
  git -C "$SRC" branch work
  seed_home work
  commit_file "$SRC" .bashrc "bashrc master"
  git -C "$SRC" checkout -q work
  commit_file "$SRC" .bashrc "bashrc work"
  git -C "$SRC" checkout -q master
  run boot_dotfiles
  assert_booted
  [ "$(git --git-dir="$HOME/.cfg" symbolic-ref HEAD)" = "refs/heads/work" ]
  [ "$(rev "$HOME/.cfg")" = "$(rev "$SRC/.git" work)" ]
  assert_home "bashrc work" "settings v1"
}

@test "bootstrap.sh: existing home repo boots on when the fetch fails" {
  setup_dotfiles
  seed_home
  before=$(rev "$HOME/.cfg")
  mv "$SRC" "$TEST_TMPDIR/offline"
  run boot_dotfiles
  assert_booted
  grep -qxF '[bootstrap] dotfiles fetch failed' "$LOG"
  [ -f "$HOME/.cfg/sentinel" ]
  [ "$(rev "$HOME/.cfg")" = "$before" ]
  assert_home "bashrc v1" "settings v1"
}
