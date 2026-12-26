#!/usr/bin/env bats

load lib/common

@test "mopidy entrypoint ends by replacing the shell with mopidy" {
  [ "$(tail -n 1 "$REPO_ROOT/apps/mopidy/entrypoint.sh")" = 'exec /usr/bin/mopidy --config /config/mopidy.conf' ]
}

@test "vifm entrypoint ends by replacing the shell with vifm" {
  [ "$(tail -n 1 "$REPO_ROOT/apps/vifm/entrypoint.sh")" = 'exec /usr/bin/vifm' ]
}

@test "vifm install RUN is one unbroken && chain" {
  # Only the first command and bare package names may lack a leading &&.
  run awk '
    /^RUN *\\$/ { run = 1; next }
    run && !/^ *(&&|#)/ && !/^ *[a-z0-9.+-]+ *\\$/ { print }
    run && !/\\$/ { exit }
  ' "$REPO_ROOT/apps/vifm/Dockerfile"

  [ "$status" -eq 0 ]
  [ "$output" = '  apt-get update \' ]
}
