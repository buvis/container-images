# Assumption ledger

## 1: Keep the koolna credential-sync loop alive and stop restore after a failed sync (PRD 00032)

- Tess: an unreadable file makes `sync_credentials` return 1 on every call, even with nothing new to upload.
- Tess: restore writes straight to the destination and lists directories with `ls`; tests depend on it.
- Tess: tests run as a non-root user (`chmod 000` cases).
- Ivan: an unreadable file does not block recording the hash when all upserts succeed.
- Follow-up (Ivan): `restore_credential_file` truncates the local file before decoding, so a corrupt Secret value can damage a credential (pre-existing, not changed).
- Note: Pat ran as a native Sonnet agent; `sonnet-run.sh` could not authenticate in the session. LOW only: duplicated read/append steps in `sync_credentials`.

## 2: Fail koolna bootstrap loudly when the mise install fails (PRD 00032)

- Tess: the installer is fetched by `curl` from `https://mise.run`; the `wget` path is not tested.
- Tess: a no-op `mise` in `$HOME/.local/bin` is enough to reach Ready.
- Ivan: the "neither curl nor wget" branch keeps its own exit, so it reports `Failed: Installing mise (exit 1)`.
- Note: codex probe unhealthy (nested sandbox denied), Claude implemented. LOW only from Pat: no comment on `|| true`; one near-miss test overlaps the empty-installer test.

## 3: Reuse the koolna dotfiles cache on warm boot, refreshed and validated (PRD 00032)

- Ivan: a home repo with no index is checked out from its own HEAD; newer remote commits arrive on the following boot.
- Ivan: the cache follows the remote default branch only while its old HEAD branch still exists; a renamed branch re-clones.
- CLOSED in review cycle 1, no change (HOME is not on a volume, so a killed boot starts with a fresh `$bare_dir`; optional hardening for custom images). Was (Pat, MEDIUM, bootstrap.sh checkout gate): a boot killed during checkout leaves `$bare_dir/index.lock` and no index, so every later boot fails. A kill during `cp -a` can leave a partial repo. Proposed fix: remove `$bare_dir` `*.lock` before checkout, copy to a sibling then `mv`, add a test.
- Follow-up: `git submodule update --init || true` fails with "cannot be used without a working tree" (pre-existing line, error swallowed).
- Pat LOW: `ls-remote ... HEAD` can return two lines for a non-bare source; nesting depth at the default-branch block; detached HEAD is fast-forwarded to the remote default; `git archive` skips export-ignored paths.
