## 00038: split koolna_controller.go and add CRD validation markers

- Tasks 1 to 4 were built by an earlier run (aaba0834, 30c068c1, 47035a1b, bcfb83d3). This run checked their acceptance and did not build them again. They had no per-task review.
- The API server of the target cluster has CRD validation ratcheting. The cluster version is not recorded in the repo. The CHANGELOG states the prerequisite.
- Not run: `make manifests`, `make generate` and `make lint` (refused in the loop). The user ran `make manifests generate fmt` for bcfb83d3.

## 00042: supply-chain security hardening

- Tasks 1 to 6 were built by an earlier run. This run checked their acceptance and did not build them again.
- `latest_versions_detect.bats` needs `jq` wherever the suite runs.
- Not run: hadolint, image builds and goss (deferred to CI).
