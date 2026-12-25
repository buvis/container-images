#!/usr/bin/env bats
# The goss setup script, taken from the build-image composite action and run
# with stubbed curl and install. Its /tmp/ paths point into the test's own dir.
# Also checks what the four workflow callers pass in and which steps need a push.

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
  extract_goss_script | sed "s|/tmp/|$DL/|g" > "$SCRIPT"
  if [ ! -s "$SCRIPT" ]; then
    echo "no run script found in the goss setup step of $ACTION"
    return 1
  fi
}

teardown() {
  teardown_isolated_dirs
}

# The `run: |` block of the `Set up goss/dgoss` step, with its indentation removed.
extract_goss_script() {
  awk '
    in_block {
      if ($0 !~ /[^ ]/) { print ""; next }
      match($0, /^ */)
      if (RLENGTH <= key) exit
      if (!strip) strip = RLENGTH
      print substr($0, strip + 1)
      next
    }
    /^ *- / { in_step = 0 }
    /name: *.?Set up goss\/dgoss.? *$/ { in_step = 1; next }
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
    on && /^        (secrets|push|platforms|tags|cache-from|cache-to):|^          / { sub(/^ +/, ""); print }' "$ACTION") <<'EOF'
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
