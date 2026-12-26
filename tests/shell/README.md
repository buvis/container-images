# Shell-script tests

Bats tests for shell sources that ship inside container images. Run all tests:

```sh
bats tests/shell/
```

Local install on macOS:

```sh
brew install bats-core
```

## Layout

| File | Covers |
|---|---|
| `bootstrap.bats` | `apps/koolna-git-clone/bootstrap.sh` EXIT trap, phase function, stale-marker cleanup |
| `build_image_action.bats` | `.github/actions/build-image`: hash-checked goss setup, push-only steps, inputs from the Test and Release callers, `VERSION` and `DIGEST` build args, Prepare digest output |
| `ci_gate.bats` | fail-closed "Test" gate in `.github/workflows/test.yaml` |
| `exchanger_backup_cronjob.bats` | the script in `apps/exchanger/k8s/backup-cronjob.yaml`: URL and optional `Authorization` header |
| `credentials.bats` | `apps/koolna-session-manager/lib.sh` helpers: `json_escape`, `path_to_key`, `extract_field`, `restore_credential_file`, `upsert_secret` |
| `credentials_upload.bats` | how `lib.sh` captures credential files and uploads them |
| `lib/credentials.bash` | setup, stubs and helpers shared by the credential tests |
| `wait_for_bootstrap.bats` | `apps/koolna-session-manager/lib.sh:wait_for_bootstrap` polling and FAILED-marker handling |
| `target_pid.bats` | `apps/koolna-session-manager/lib.sh:wait_for_target_pid`: which PID values it accepts, retries, timeout, and the recorded target PID |
| `markers_contract.bats` | the bootstrap marker contract: both `koolna-markers.env` copies, `markers.go`, their loading by the scripts, and writer/reader agreement between `bootstrap.sh` and `lib.sh` |
| `kube_exec.bats` | `apps/kube-exec`: SIGTERM exit status 143, `exec` entrypoint, non-root `USER` |
| `koolna_attach.bats` | `apps/koolna-session-manager/koolna-attach.sh`: attach to or recreate the `web-remote` tmux session |
| `web_remote_session.bats` | `apps/koolna-session-manager/lib.sh:create_web_remote_session` and its use in `entrypoint.sh`: lost creation race, config reload, command file written after the session |
| `renovate.bats` | dependency bot config: Dependabot owns the frontends' npm updates, Renovate holds Postgres majors |
| `lint_changelog.bats` | `.github/scripts/lint-changelog.sh`: duplicate `###` headings within a CHANGELOG section |
| `release_notes.bats` | `.github/scripts/release-notes.sh` and the release step of `.github/workflows/release.yaml` that skips containers with empty notes |
| `validate_version.bats` | `.github/scripts/validate-version.sh`: accepted version strings and the one-line rejection message |
| `version_scrapers.bats` | each `latest-version.sh` passes its URL to `curl` as a separate argument, with `--max-time 30` |
| `latest_versions_detect.bats` | the detect step of `.github/workflows/get-latest-versions.yaml`: a failed, empty or `null` scraper is warned about, the loop goes on, resulting matrix |
| `lib/common.bash` | shared setup helpers (isolated tmpdirs, PATH stubs) |

## Test mode hooks

- `bootstrap.sh` honours `BOOTSTRAP_TEST_MODE=1` to return after trap installation, skipping the tool-install pipeline.
- `bootstrap.sh` and `lib.sh` parameterise their state-protocol paths via env vars (`KOOLNA_DIR`, `READY_MARKER`, `PHASE_FILE`, `FAILED_MARKER`, `LAST_SYNC_HASH_FILE`, `POLL_INTERVAL`) so each test runs in an isolated tmpdir.
