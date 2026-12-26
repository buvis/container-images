# Changelog — koolna-session-manager

## [Unreleased]

## 2026-12-26

### Added

- **koolna-session-manager**: install `/usr/local/bin/koolna-attach` helper that ensures the `web-remote` tmux session exists (recreating it from the persisted command at `/tmp/koolna-web-remote-cmd` if the user killed it) before attaching. Used by the webui terminal proxy.
- **koolna-session-manager**: stop forwarding phase writes once `/cache/.koolna/failed` appears so a late-arriving phase string from a child process can't overwrite the recorded bootstrap-failure message; the sidecar then exits non-zero so the pod surfaces as not-ready
- **koolna-session-manager**: on non-zero exit, annotate the pod with `Failed: <step> (exit <code>)` so the Koolna CR condition surfaces the failing phase instead of freezing on the last successful one
- **koolna-session-manager**: annotate pod with `koolna.buvis.net/bootstrap-step` at each entrypoint phase so the operator can surface progress in the Koolna CR condition

### Changed

- **koolna-session-manager**: collapse the `manager` and `worker` tmux sessions into a single `web-remote` session and set `exit-empty off` on the tmux server so killing the only session leaves the server (and the pod) running. Persists the recreate command to `/tmp/koolna-web-remote-cmd` for `koolna-attach` to consume. Hard cut: pods built from older webui images that exec `tmux attach -t manager|worker` will fail; recreate the koolna resource.
- **koolna-session-manager**: extract credential-sync helpers and the post-bootstrap `wait_for_bootstrap` loop from `entrypoint.sh` into a sourceable `/lib.sh`. Pure refactor for testability (the helpers are now unit-tested via bats); runtime contract unchanged.
- **koolna-session-manager**: poll the bootstrap phase file every 1s (was 2s) so fine-grained sub-phases written in tight succession surface in the bootstrap-step annotation more promptly
- **koolna-session-manager**: locate koolna's PID by reading `/cache/.koolna/pid` (written by bootstrap.sh) instead of scanning `/proc` for a `sleep infinity` cmdline. The old scan failed during the install phase because bootstrap.sh's cmdline isn't `sleep infinity` until the install completes.
- **koolna-session-manager**: dotfiles and `mise install` no longer run here. The koolna-git-clone init container writes `/cache/.koolna/bootstrap.sh` which the main container execs as PID 1, so install memory bills to koolna's 8Gi cgroup instead of the sidecar's 512Mi. The sidecar now waits on `/cache/.koolna/ready` and forwards `/cache/.koolna/phase` into the `bootstrap-step` annotation, then handles only the root-privileged work (sshd, credential sync, tmux).
- **koolna-session-manager**: drop chown+credential-helper setup blocks now handled by koolna-git-clone and bootstrap.sh.
- **koolna-session-manager**: read authorized_keys from `/etc/koolna/ssh/authorized_keys` (mounted by the operator from a per-Koolna ConfigMap) instead of the `KOOLNA_SSH_PUBKEY` env var.
- **koolna-session-manager**: write `/tmp/koolna-ready` sentinel at the end of the entrypoint for cheap file-based readiness probing; drop the tmux bootstrap placeholder session (no longer needed now that probes use the sentinel).

### Fixed

- **koolna-session-manager**: credential sync now handles large files and home paths containing quotes, skips and names files whose names cannot be stored in a Secret, never uploads a partially read file, retries after a failed upload even if you revert the file, and logs when restore is skipped.
- **koolna-session-manager**: credential sync keeps running after a temporary failure (API error, hung connection, unreadable file) and logs the cause, and a failed sync no longer lets an older shared copy overwrite newer local credentials.
- **koolna-session-manager**: koolna-attach absorbs the has-session-vs-new-session TOCTOU by falling back to `has-session` if `new-session` races against a concurrent invocation, so two near-simultaneous webui shell-button clicks land on the same `web-remote` session instead of one of them failing.
- **koolna-session-manager**: bootstrap-step label is "Creating session" (singular) instead of "Creating sessions" after the manager/worker collapse left only one tmux session.
- **koolna-session-manager**: json-escape phase strings before posting them as the `koolna.buvis.net/bootstrap-step` annotation, so callers writing arbitrary content (quote/backslash/control char) cannot corrupt the merge-patch payload.
- **koolna-session-manager**: stop rewriting `~/.claude.json` on every credential poll. `ensure_claude_onboarded` now runs once after bootstrap completes and pushes the flagged file to the shared Secret, so subsequent `restore_credentials` polls no-op. Addresses the credential-loop portion of #428. The SSH host key portion of #428 was verified on test-private (2026-04-30): plain `kubectl delete pod` preserves the cache-PVC-stored host key (fingerprint unchanged, file mtime unchanged). The original report was from a CR delete/recreate path, which legitimately wipes the cache PVC by design.
- **koolna-session-manager**: start the 30s credential polling loop only after the post-bootstrap sync, closing a race where a loop iteration could rewrite local back to the pre-flag content.
- **koolna-session-manager**: only record the credential-sync hash after every attempted upsert succeeds, so a transient k8s API failure cannot pin the hash and silently suppress every retry for the rest of the pod's life.
- **koolna-session-manager**: surface python stderr when `ensure_claude_onboarded` fails so the failure mode is observable in the sidecar log instead of swallowed behind a generic warning.
- **koolna-session-manager**: enter the koolna container's cgroup (add `--cgroup` to `nsenter`) so any follow-up installs dispatched by the sidecar bill memory to koolna's limit (8Gi) instead of the sidecar's 512Mi
- **koolna-session-manager**: credential restore/sync skips writes when content is unchanged
- **koolna-session-manager**: merge `hasCompletedOnboarding=true` into `.claude.json` after every credential restore so claude never drops to the theme picker, even when the shared Secret carries a flagless version
- **koolna-session-manager**: start a placeholder tmux session at entrypoint start so the startup probe passes within seconds, eliminating 60+ Unhealthy events per bootstrap while dotfiles install runs
- **koolna-session-manager**: the sidecar accepts only a live numeric PID from the koolna PID file and records it for the operator's liveness probe, and a concurrent terminal attach no longer stops the sidecar

### Removed

- **koolna-session-manager**: remove squid proxy CA handling, DNS-to-IP resolution, and cargo proxy tuning from entrypoint

## 2026-04-09

### Fixed

- **koolna-session-manager**: use PATCH for credential sync to preserve unsynced keys

## 2026-04-08

### Fixed

- **koolna**: add 256-color terminal feature for tmux clients

## 2026-04-07

### Added

- **koolna-tmux**: sync credentials to shared secret for cross-workspace reuse

### Fixed

- **koolna-tmux**: set TERM for 256-color tmux client attach
- **koolna-tmux**: enable 256-color support in tmux sessions

## 2026-04-06

### Fixed

- **koolna-tmux**: always run claude bootstrap when token is set (dotfiles may precreate ~/.claude)
- **koolna-tmux**: bootstrap claude config on first run when CLAUDE_CODE_OAUTH_TOKEN is set

## 2026-04-05

### Added

- **koolna-tmux**: add koolna-auth-init for opt-in Claude token injection

## 2026-04-02

### Fixed

- **koolna-tmux**: replace proxy hostname with IP, export cargo timeout for nsenter
- **koolna-tmux**: pin proxy hostname in /etc/hosts to avoid DNS contention
- **koolna-tmux**: restore WS variable removed during .koolna refactor

## 2026-04-01

### Fixed

- **koolna**: create sidecar user for sshd, fix mount script port detection
- **koolna**: run dotfiles/init as user, use FQDN for proxy DNS
- **koolna**: export SSL_CERT_FILE and REQUESTS_CA_BUNDLE for uv/pip proxy trust
- **koolna-tmux**: export NODE_EXTRA_CA_CERTS so nsenter'd npm trusts proxy CA

## 2026-03-31

### Added

- **koolna-tmux**: auto-detect UID/HOME/PATH/username from /proc

### Fixed

- **koolna-tmux**: fix dotfiles command syntax error and gitconfig path
- **koolna-tmux**: fix chown paths, add GID detection, HOME fallback, cache path
- **koolna-tmux**: run dotfiles and init command in main container via nsenter
- **koolna-tmux**: silence credential-sync no-op log in polling loop
- **koolna-tmux**: trust proxy CA in sidecar before dotfiles install
- **koolna**: create .koolna dir before writing credentials, trust CA before dotfiles
