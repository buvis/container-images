#!/usr/bin/env bash

version="$(curl --max-time 30 --silent -qI https://github.com/autobrr/tqm/releases/latest | awk -F '/' '/^location/ {print substr($NF, 1, length($NF)-1)}')"
printf "%s" "${version:1}"
