#!/bin/sh
set -eu

section=$(awk '/^## [0-9]/{if(n++)exit}n' "$1")

if ! printf '%s\n' "$section" |
  awk 'NR > 1 && /[^[:space:]]/ { found = 1 } END { exit !found }'; then
  printf 'no dated section in %s\n' "$1" >&2
  exit 1
fi

printf '%s\n' "$section"
