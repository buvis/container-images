# Shared bats helpers for shell-script tests.
#
# Each test file should `load lib/common` (relative to tests/shell/).

# Repo root for resolving paths to scripts under test.
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
export REPO_ROOT

# Set up an isolated tmpdir for the test, with PATH-front stubs available.
setup_isolated_dirs() {
  TEST_TMPDIR="$(mktemp -d)"
  export TEST_TMPDIR
  export KOOLNA_DIR="$TEST_TMPDIR/cache/.koolna"
  mkdir -p "$KOOLNA_DIR"
  . "$REPO_ROOT/apps/koolna-git-clone/koolna-markers.env"
  export READY_MARKER PHASE_FILE FAILED_MARKER
}

teardown_isolated_dirs() {
  if [ -n "${TEST_TMPDIR:-}" ] && [ -d "$TEST_TMPDIR" ]; then
    rm -rf "$TEST_TMPDIR"
  fi
}

# Prepend the project's stub directory to PATH so `curl`, `base64`, etc. can
# be intercepted in tests without root.
use_stubs() {
  export STUB_BIN="$TEST_TMPDIR/stubs"
  mkdir -p "$STUB_BIN"
  export PATH="$STUB_BIN:$PATH"
}

# Install a stub script under STUB_BIN. The body is the shell content that
# runs when the stub is invoked (it has access to STUB_LOG and stub-specific
# env vars set by the caller).
install_stub() {
  name="$1"
  body="$2"
  cat > "$STUB_BIN/$name" <<STUB
#!/bin/sh
$body
STUB
  chmod +x "$STUB_BIN/$name"
}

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
