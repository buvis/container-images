#!/bin/sh
set -eu

# ASCII ranges and control characters, whatever the caller's locale.
LC_ALL=C
export LC_ALL

version=${1-}

case $version in
  '' | [!A-Za-z0-9]* | *[!A-Za-z0-9._-]*) ;;
  *) [ "${#version}" -gt 64 ] || exit 0 ;;
esac

# One line only, so a newline cannot start a workflow command.
printf 'invalid version: %s\n' "$(printf '%s' "$version" | tr '[:cntrl:]' '?')" >&2
exit 1
