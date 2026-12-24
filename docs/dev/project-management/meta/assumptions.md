# Assumption ledger

## 1: Keep the koolna credential-sync loop alive and stop restore after a failed sync (PRD 00032)

- Tess: an unreadable file makes `sync_credentials` return 1 on every call, even with nothing new to upload.
- Tess: restore writes straight to the destination and lists directories with `ls`; tests depend on it.
- Tess: tests run as a non-root user (`chmod 000` cases).
- Ivan: an unreadable file does not block recording the hash when all upserts succeed.
- Follow-up (Ivan): `restore_credential_file` truncates the local file before decoding, so a corrupt Secret value can damage a credential (pre-existing, not changed).
- Note: Pat ran as a native Sonnet agent; `sonnet-run.sh` could not authenticate in the session. LOW only: duplicated read/append steps in `sync_credentials`.
