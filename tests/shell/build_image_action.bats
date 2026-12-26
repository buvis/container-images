#!/usr/bin/env bats
# The goss setup script, taken from the build-image composite action and run
# with stubbed curl and install. Its /tmp/ paths point into the test's own dir.
# Also checks what the four workflow callers pass in and which steps need a push.
# Also checks that both builds get VERSION and DIGEST as build args, and runs the
# Prepare script in a temp tree to check its digest output, with and without a
# DIGEST file.

load lib/common

GOSS_URL="https://github.com/goss-org/goss/releases/download/v0.3.16/goss-linux-amd64"
DGOSS_URL="https://github.com/goss-org/goss/releases/download/v0.3.16/dgoss"
GOSS_SHA="827e354b48f93bce933f5efcd1f00dc82569c42a179cf2d384b040d8a80bfbfb"
DGOSS_SHA="384d5f6eb5a8f11df0da838cb059f0fdfb272469f275c5ce17d00ac2ae34ef05"

setup() {
  setup_isolated_dirs
  use_stubs
  ACTION="$REPO_ROOT/.github/actions/build-image/action.yaml"
  export DL="$TEST_TMPDIR/dl"
  export CURL_LOG="$TEST_TMPDIR/curl.log"
  export INSTALL_LOG="$TEST_TMPDIR/install.log"
  export SUM_INPUT="$TEST_TMPDIR/sha256sum.stdin"
  export CALL_LOG="$TEST_TMPDIR/calls.log"
  mkdir -p "$DL"
  : > "$CURL_LOG"

  # Logs "URL DESTINATION", writes wrong bytes, fails for the URL $CURL_FAIL_URL.
  install_stub curl 'url="" dest=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) dest="$2"; shift ;;
    https://*) url="$1" ;;
  esac
  shift
done
printf "%s %s\n" "$url" "$dest" >> "$CURL_LOG"
echo curl >> "$CALL_LOG"
[ "$url" != "${CURL_FAIL_URL:-}" ] || exit 22
echo "not the release binary" > "$dest"'
  install_stub install 'printf "%s\n" "$*" >> "$INSTALL_LOG"
echo install >> "$CALL_LOG"'

  SCRIPT="$TEST_TMPDIR/goss-setup.sh"
  extract_step_script "Set up goss/dgoss" | sed "s|/tmp/|$DL/|g" > "$SCRIPT"
  if [ ! -s "$SCRIPT" ]; then
    echo "no run script found in the goss setup step of $ACTION"
    return 1
  fi
}

teardown() {
  teardown_isolated_dirs
}

# The `run: |` block of the step named $1, with its indentation removed.
extract_step_script() {
  awk -v step="$1" '
    BEGIN { name = "name: *.?" step ".? *$" }
    in_block {
      if ($0 !~ /[^ ]/) { print ""; next }
      match($0, /^ */)
      if (RLENGTH <= key) exit
      if (!strip) strip = RLENGTH
      print substr($0, strip + 1)
      next
    }
    /^ *- / { in_step = 0 }
    $0 ~ name { in_step = 1; next }
    in_step && /^ *(- )?run: *\|-? *$/ { key = index($0, "run:") - 1; in_block = 1 }
  ' "$ACTION"
}

# Body of one job in a workflow, without its header line (awk from ci_gate.bats).
job_block() {
  awk '
    /^[^ #]/ { in_jobs = ($0 == "jobs:"); next }
    in_jobs
  ' "$REPO_ROOT/.github/workflows/$1" | awk -v header="  $2:" '
    /^  [A-Za-z0-9_-]+:$/ { inside = ($0 == header); next }
    inside
  '
}

# "WORKFLOW JOB INPUT: VALUE" for each build job that passes input $1 to the action.
caller_input() {
  for workflow in test release; do
    for job in build-base build-stack; do
      job_block "$workflow.yaml" "$job" | awk -v who="$workflow $job" -v input="$1:" '
        /^      - / { call = 0 }
        index($0, "uses: ./.github/actions/build-image") { call = 1 }
        call && $1 == input { sub(/^ +/, ""); print who " " $0 }
      '
    done
  done
}

stub_passing_sha256sum() {
  install_stub sha256sum 'cat > "$SUM_INPUT"
echo sha256sum >> "$CALL_LOG"'
}

run_goss_setup() {
  run bash -eo pipefail "$SCRIPT"
}

@test "goss setup rejects downloads that do not match the pinned hashes and installs nothing" {
  run_goss_setup

  [ "$status" -ne 0 ]
  diff <(printf '%s\n' "$GOSS_URL $DL/goss" "$DGOSS_URL $DL/dgoss") "$CURL_LOG"
  printf '%s\n' "$output" | grep -F "$DL/goss: FAILED"
  printf '%s\n' "$output" | grep -F "$DL/dgoss: FAILED"
  [ ! -e "$INSTALL_LOG" ]
}

@test "goss setup downloads each v0.3.16 release asset to its own file" {
  stub_passing_sha256sum
  run_goss_setup

  [ "$status" -eq 0 ]
  diff <(printf '%s\n' "$GOSS_URL $DL/goss" "$DGOSS_URL $DL/dgoss") "$CURL_LOG"
}

@test "goss setup checks both downloads against their pinned hashes before installing" {
  stub_passing_sha256sum
  run_goss_setup

  [ "$status" -eq 0 ]
  diff <(printf '%s\n' "$GOSS_SHA  $DL/goss" "$DGOSS_SHA  $DL/dgoss") "$SUM_INPUT"
  diff <(printf '%s\n' curl curl sha256sum install) "$CALL_LOG"
}

@test "goss setup installs goss and dgoss into /usr/local/bin with mode 0755" {
  stub_passing_sha256sum
  run_goss_setup

  [ "$status" -eq 0 ]
  diff <(printf '%s\n' "-m 0755 $DL/goss $DL/dgoss /usr/local/bin/") "$INSTALL_LOG"
}

@test "goss setup fails and installs nothing when either download fails" {
  stub_passing_sha256sum

  for url in "$GOSS_URL" "$DGOSS_URL"; do
    CURL_FAIL_URL="$url" run_goss_setup

    [ "$status" -ne 0 ]
    [ ! -e "$INSTALL_LOG" ]
  done
}

@test "only the release callers of build-image push" {
  diff <(printf '%s\n' \
    "test build-base push: 'false'" \
    "test build-stack push: 'false'" \
    "release build-base push: 'true'" \
    "release build-stack push: 'true'") <(caller_input push)
}

@test "only the build-stack callers pass mise-github-token to build-image" {
  token='mise-github-token: ${{ secrets.MISE_GITHUB_TOKEN }}'

  diff <(printf '%s\n' "test build-stack $token" "release build-stack $token") \
    <(caller_input mise-github-token)
}

@test "only the release callers pass registry credentials and the cache prefix to build-image" {
  for pair in docker-user:DOCKER_USER docker-pass:DOCKER_PASS ghcr-token:GITHUB_TOKEN cache-registry:DOCKER_REGISTRY; do
    line="${pair%:*}: \${{ secrets.${pair#*:} }}"
    diff <(printf '%s\n' "release build-base $line" "release build-stack $line") <(caller_input "${pair%:*}")
  done
}

@test "build-image final build publishes, tags and caches only when pushing" {
  diff - <(awk '/^    - name: Build$/ { on = 1 }
    on && /^        (build-args|secrets|push|platforms|tags|cache-from|cache-to):|^          / { sub(/^ +/, ""); print }' "$ACTION") <<'EOF'
build-args: |
VERSION=${{ steps.prep.outputs.version }}
DIGEST=${{ steps.prep.outputs.digest }}
secrets: ${{ inputs.mise-github-token != '' && format('github_token={0}', inputs.mise-github-token) || '' }}
push: ${{ inputs.push }}
platforms: ${{ inputs.push == 'true' && steps.prep.outputs.platform || '' }}
tags: |
${{ inputs.push == 'true' && format('buvis/{0}:latest', inputs.container) || '' }}
${{ inputs.push == 'true' && format('buvis/{0}:v{1}', inputs.container, steps.prep.outputs.version) || '' }}
${{ inputs.push == 'true' && format('ghcr.io/{0}/{1}:latest', github.repository_owner, inputs.container) || '' }}
${{ inputs.push == 'true' && format('ghcr.io/{0}/{1}:v{2}', github.repository_owner, inputs.container, steps.prep.outputs.version) || '' }}
cache-from: ${{ inputs.push == 'true' && 'type=local,src=/tmp/.buildx-cache' || '' }}
cache-to: ${{ inputs.push == 'true' && 'type=local,dest=/tmp/.buildx-cache,mode=max' || '' }}
EOF
}

@test "build-image sets up QEMU, registry logins and the layer cache only when pushing" {
  # Names of the steps whose condition is the push input, with or without ${{ }}.
  push_only="$(awk -v want="inputs.push == 'true'" '
    /^    - / { step = $0; sub(/^ *- name: /, "", step) }
    /^      if: / {
      sub(/^ *if: (\$\{\{ *)?/, "")
      sub(/ *\}\}$/, "")
      if ($0 == want) print step
    }
  ' "$ACTION")"

  diff <(printf '%s\n' "Set up QEMU" "Login to Docker Hub" "Login to GHCR" "Cache Docker layers") \
    <(printf '%s\n' "$push_only")
}

@test "build-image action never lets a failed step continue" {
  run grep -nE '^[^#]*continue-on-error' "$ACTION"

  # 1 is "no match"; 2 would mean the file could not be read.
  [ "$status" -eq 1 ]
}

# The `build-args` entry of the step named $1, with its indentation removed.
step_build_args() {
  awk -v header="    - name: $1" '
    /^    - / { on = ($0 == header); args = 0 }
    on && /^        [^ ]/ { args = /^        build-args:/ }
    args && /[^ ]/ { sub(/^ +/, ""); print }
  ' "$ACTION"
}

@test "both build steps pass the version and the digest" {
  version='VERSION=${{ steps.prep.outputs.version }}'
  digest='DIGEST=${{ steps.prep.outputs.digest }}'

  for line in "$version" "$digest"; do
    count="$(awk -v want="$line" '{ sub(/^ +/, "") } $0 == want { n++ } END { print n + 0 }' "$ACTION")"
    echo "$line occurs $count times"
    [ "$count" -eq 2 ]
  done

  for step in "Build test image" "Build"; do
    diff <(printf '%s\n' 'build-args: |' "$version" "$digest") <(step_build_args "$step")
  done
}

# A container directory $1 (like apps/web) in the temp tree, with version $2.
make_container() {
  mkdir -p "$TREE/$1"
  echo "FROM scratch" > "$TREE/$1/Dockerfile"
  echo "$2" > "$TREE/$1/VERSION"
  echo "linux/amd64" > "$TREE/$1/PLATFORM"
}

# Runs the Prepare script for container $1 from the root of the temp tree.
run_prepare() {
  extract_step_script Prepare | sed "s|\${{ inputs.container }}|$1|g" > "$TEST_TMPDIR/prepare.sh"
  [ -s "$TEST_TMPDIR/prepare.sh" ]
  : > "$TEST_TMPDIR/github_output"
  run prepare_in_tree
}

prepare_in_tree() (
  cd "$TREE" && GITHUB_OUTPUT="$TEST_TMPDIR/github_output" bash -eo pipefail "$TEST_TMPDIR/prepare.sh"
)

# The `digest=` lines of the last Prepare run are exactly the one line $1.
assert_digest_output() {
  [ "$status" -eq 0 ]
  diff <(printf '%s\n' "$1") <(grep '^digest=' "$TEST_TMPDIR/github_output")
}

@test "Prepare outputs the content of the container's DIGEST file, for apps and base" {
  TREE="$TEST_TMPDIR/tree"
  make_container apps/web 1.2.3
  make_container apps/web-debug 1.2.4
  make_container base/os 4.5.6
  echo "sha256:1111aaaa" > "$TREE/apps/web/DIGEST"
  echo "sha256:9999ffff" > "$TREE/apps/web-debug/DIGEST"
  printf '%s' "sha256:2222bbbb" > "$TREE/base/os/DIGEST"
  echo "sha256:dec0y000" > "$TREE/DIGEST"

  run_prepare web
  assert_digest_output "digest=sha256:1111aaaa"

  run_prepare os
  assert_digest_output "digest=sha256:2222bbbb"
}

@test "Prepare outputs an empty digest and succeeds without a DIGEST file, for apps and base" {
  TREE="$TEST_TMPDIR/tree"
  make_container apps/web 1.2.3
  make_container apps/web-debug 1.2.4
  make_container base/os 4.5.6
  make_container base/os-slim 4.5.7
  echo "sha256:9999ffff" > "$TREE/apps/web-debug/DIGEST"
  echo "sha256:8888eeee" > "$TREE/base/os-slim/DIGEST"
  echo "sha256:dec0y000" > "$TREE/DIGEST"

  for container in web os; do
    run_prepare "$container"
    assert_digest_output "digest="
  done

  # A missing required file still fails the step.
  rm "$TREE/apps/web/VERSION"
  run_prepare web
  [ "$status" -ne 0 ]
}
