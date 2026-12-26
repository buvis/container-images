#!/usr/bin/env bash

version="$(curl --max-time 30 -Lshttps://pypi.org/pypi/kubernetes/json | jq -r .info.version)"
printf "%s" "${version}"
