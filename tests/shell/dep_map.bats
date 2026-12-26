#!/usr/bin/env bats

load lib/common

@test "dep-map debian-slim children are exactly the apps built FROM it" {
  consumers="$(cd "$REPO_ROOT/apps" &&
    for f in */Dockerfile; do
      awk '$1 == "FROM" && $2 ~ /^ghcr\.io\/buvis\/debian-slim[:@]/ { found = 1 }
        END { exit !found }' "$f" && echo "${f%/Dockerfile}"
    done | sort)"
  children="$(jq -r '."debian-slim"[]' "$REPO_ROOT/.github/dep-map.json" | sort)"

  [ -n "$consumers" ]
  [ "$children" = "$consumers" ]
}

@test "debian-slim builds FROM the tracked sha256 digest" {
  base="$REPO_ROOT/base/debian-slim"

  [[ "$(cat "$base/DIGEST")" =~ ^sha256:[0-9a-f]{64}$ ]]
  grep -qxF 'FROM debian:${VERSION}@${DIGEST}' "$base/Dockerfile"
}
