#!/usr/bin/env bash

version="$(curl --max-time 30 -Ls https://pypi.org/pypi/kubernetes/json | jq -r .info.version)"
printf "%s" "${version}"
