#!/usr/bin/env bash

version="$(curl --max-time 30 -Lshttps://api.github.com/repos/badaix/snapcast/releases/latest | jq -r .tag_name | sed 's/^v//')"
printf "%s" "${version}"
