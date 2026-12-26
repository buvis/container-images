#!/bin/sh
set -eu

if [ "$#" -lt 1 ]; then
  printf 'Usage: %s FILE...\n' "$0" >&2
  exit 2
fi

exec awk '
  FNR == 1 { split("", seen); section = "" }
  /^## / { split("", seen); section = substr($0, 4); next }
  /^### / {
    line = $0
    sub(/[ \t]+$/, "", line)
    if (line in seen) {
      printf "%s:%d: duplicate \"%s\" in section \"%s\"\n", FILENAME, FNR, line, section
      found = 1
    } else {
      seen[line] = 1
    }
  }
  END { exit found ? 1 : 0 }
' "$@"
