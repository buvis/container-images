#!/bin/sh
set -eu

section=$(awk '/^## [0-9]/{if(n++)exit}n' "$1")

if [ -z "$section" ] || ! printf '%s\n' "$section" |
  awk 'NR > 1 { t = $0; gsub(/[[:space:]]/, "", t); if (t != "") found = 1 }
       END { exit !found }'; then
  printf 'no dated section in %s\n' "$1" >&2
  exit 1
fi

printf '%s\n' "$section"
