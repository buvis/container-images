#!/usr/bin/env bats

setup() {
  config="$BATS_TEST_DIRNAME/../../renovate.json"
}

@test "Dependabot owns all npm updates for the two frontends" {
  jq -e 'any(.packageRules[];
    del(.description) == {
      enabled: false,
      matchManagers: ["npm"],
      matchFileNames: [
        "apps/exchanger/frontend/package.json",
        "apps/koolna-webui/frontend/package.json"
      ]
    })' "$config"
}

@test "Renovate holds Postgres major image updates" {
  jq -e 'any(.packageRules[];
    del(.description) == {
      enabled: false,
      matchDatasources: ["docker"],
      matchPackageNames: ["postgres"],
      matchUpdateTypes: ["major"]
    })' "$config"
}
