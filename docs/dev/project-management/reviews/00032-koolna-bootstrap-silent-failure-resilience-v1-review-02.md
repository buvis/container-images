---
prd: docs/dev/project-management/prds/wip/00032-koolna-bootstrap-silent-failure-resilience-v1.md
review: 2
date: 2026-12-25
head_sha: 5c25aea19e990701aa4c8b56675fb0e0af631cf3
codex_thread_id: 01a2aa65-f0d0-7431-acbc-00f5c961231d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e7b5e126
  carl: 3570d8c2
---

# Review: 00032-koolna-bootstrap-silent-failure-resilience-v1

Diff range: `57bdceb526b9800119e398e6f79f3e8c85f8965d..5c25aea19e990701aa4c8b56675fb0e0af631cf3`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: incremental, tasks 4 and 5. Context pack: ok. Fail-first replay: not run by the tool (pytest only, this suite is bats). Tautological-shape check: no findings.

Consolidation: script output (13 rows plus 4 auto-dismissed), then hand-merged to 12 rows. The two file-name rows became R1, the two stub-size rows became R5, and the wrong changelog claims were split out of the file-name and quoted-path findings as R4. The table avoids pipe characters.

R3 probe (`docs/dev/tmp/probe_c2_00032.py`, dash and bash, a stubbed `upsert_secret`, two syncs with changed content). `awk` always fails: before the rework both syncs return 1 and upload nothing. At HEAD the first sync uploads and saves an empty hash, and the second returns 0 without uploading. This is a regression from commit 35373e3f, at the call on lib.sh:240, not the cited line 179. `sha256sum` always fails: HEAD and 57bdceb5 both skip the second upload, so that half predates the rework. The trigger needs a base tool of the sidecar image to fail in two syncs.

R6 probe (same file): with a broken mise later in PATH, the second `mise --version` ran the broken binary in dash and bash.

Verification-check queue: none written. Bob's VERIFY item names no exact command; the R6 probe answers it.

Not verified: the 1 MiB Secret limit (no cluster here).

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [3/3] | 🟠 | `for fname in $files` splits file names that contain spaces. A file such as `.codex/my notes.json` is skipped with no log line. Read the listing line by line and test that the complete name is logged while valid siblings upload. | apps/koolna-session-manager/lib.sh:231 | 4 | ALICE, BLAKE, BOB |
| R2 | [3/3] | 🟡 | `restore_credential_file` still puts the destination path inside `sh -c` strings, so a HOME or credential path that contains a single quote breaks restore. Pass the path as a positional argument and add a restore test. | apps/koolna-session-manager/lib.sh:39 | 4 | ALICE, BLAKE, BOB |
| R3 | [1/3] | 🟠 | Calling `upload_credentials` through an OR list disables errexit in the whole function. A failed hash calculation can produce an empty saved hash, so later content changes skip the upload and proceed to restore. Check the hash calculation explicitly, reject empty results and test consecutive failures with changed content. | apps/koolna-session-manager/lib.sh:179 | 4 | BOB |
| R4 | [2/3] | 🟡 | The new changelog line overstates the fix. It says credential sync handles home paths containing quotes (only upload does) and that it skips and names files that cannot be stored (a name with a space is skipped with no log line). Limit the claims to what the code does. | apps/koolna-session-manager/CHANGELOG.md:25 | 4 | ALICE, BLAKE |
| R5 | [2/3] | 🟡 | `stub_kube_api` is 60 lines (limit 50) and combines the curl stub with the token-mount setup. Extract one helper, and keep the `cat` stub last. | tests/shell/lib/credentials.bash:42 | 4 | ALICE, BOB |
| R6 | [1/3] | 🟡 | The first version probe can cache the path of a broken system mise, so the second probe still runs the broken one after the installer creates a working `$HOME/.local/bin/mise`. Clear the shell command cache after installation and test this case. | apps/koolna-git-clone/bootstrap.sh:79 | 5 | BOB |
| R7 | [1/3] | 🟡 | The refactor passes the `path_to_key` output directly as a function argument, losing its exit status. A failed conversion can reach `capture_credential` with an empty key. Check the conversion before capture and test it. | apps/koolna-session-manager/lib.sh:224 | 4 | BOB |
| R8 | [1/3] | 🟡 | A shell can run an empty mise executable as an empty script and report success. Require a version command with nonempty output and add an empty-executable case. | apps/koolna-git-clone/bootstrap.sh:79 | 5 | BOB |
| R9 | [1/3] | ⚪ | Nothing tests the recovery path where a broken mise from an earlier boot is replaced by a working one and boot reaches Ready. | tests/shell/bootstrap.bats:150 | 5 | ALICE |
| R10 | [1/3] | ⚪ | Kubernetes caps Secret data at 1 MiB (not checked against a cluster). Past the cap every upload fails and restore stays off, while the changelog says large files are handled. State the limit, or skip and name oversized files. | apps/koolna-session-manager/lib.sh:240 | 4 | ALICE |
| R11 | [1/3] | ⚪ | Restore is not atomic: it truncates the local credential before writing. A failed write is logged but returns 0, and the next tick can upload the partial file to both Secrets. | apps/koolna-session-manager/lib.sh:49 | general | BLAKE |
| R12 | [1/3] | ⚪ | The `DOTFILES_CACHE` override is not in the spec, and its value is passed to `rm -rf`. | apps/koolna-git-clone/bootstrap.sh:92 | general | BLAKE |

### Auto-dismissed (ledger)

- [BLAKE] 🟡 A persistent sync failure skips restore for the life of the pod, File: apps/koolna-session-manager/lib.sh:251. Reason: deliberate design decision (cycle 1).
- [BLAKE] 🟡 The pre-bootstrap `restore_credentials` call is unguarded, File: apps/koolna-session-manager/entrypoint.sh:121. Reason: single-voice; the design keeps it unguarded on purpose.
- [BLAKE] ⚪ Bootstrap can still reach Ready with no tools, File: apps/koolna-git-clone/bootstrap.sh:165. Reason: single-voice; the PRD feature covers the mise self-install only.
- [BLAKE] ⚪ Scope goes beyond the `-d` to `-f` fix, File: apps/koolna-git-clone/bootstrap.sh:93. Reason: single-voice; the design doc explains why.

## Alice

[ALICE] 🟡 A file in a synced directory with a space in its name (`.codex/my notes.json`) is still skipped silently. `for fname in $files` splits the name, both pieces fail `[ -f ]`, and `capture_credential` never names it. This contradicts the new changelog claim "skips and names files whose names cannot be stored in a Secret" (read from code, not run). Read the listing line by line with `while IFS= read -r fname` fed by a heredoc, keep the default IFS for `$NSENTER_USER`, and add a spaced-name test. | File: apps/koolna-session-manager/lib.sh:231 | Task: 4
[ALICE] 🟡 The new changelog line says credential sync handles home paths containing quotes, but only upload was fixed. `restore_credential_file` still puts `'$dest'` inside `sh -c` strings (lib.sh:39, 40, 49), so with a HOME such as `o'brien` restore fails on a shell syntax error (read from code, not run). Pass `$dest` as `$1` there too and add a restore test, or limit the changelog claim to upload. | File: apps/koolna-session-manager/lib.sh:39 | Task: 4
[ALICE] ⚪ Nothing tests the new recovery path, where a broken mise left by an earlier boot is replaced by a working one and boot reaches Ready. The "earlier boot" test uses an empty installer and only asserts failure. Add a case with a broken `$HOME/.local/bin/mise` and a working installer, asserting Ready. | File: tests/shell/bootstrap.bats:150 | Task: 5
[ALICE] ⚪ `stub_kube_api` is now 60 lines (limit 50), grown by the stdin-body logging. Move the curl stub into its own `install_curl_stub` helper. | File: tests/shell/lib/credentials.bash:42 | Task: 4
[ALICE] ⚪ A permanent upload trigger remains: Kubernetes caps Secret data at 1 MiB (not checked against a cluster here). The default paths include every top-level file in `.codex`, some of which can grow, such as `history.jsonl`. Past the cap every upload fails and restore stays off, while the changelog says large files are handled. State the limit, or skip and name oversized files. | File: apps/koolna-session-manager/lib.sh:240 | Task: 4

R1: fail
R2: pass
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: fail
R11: pass
R12: fail
R13: pass

## Blake

[BLAKE] 🟡 A persistent sync failure disables restore for the life of the pod: `break` skips `restore_credentials`, although the spec says to wrap and log each call. One unreadable file, or a `.codex` directory that pushes the Secret past 1 MiB, would fail every tick and leave shared-credential updates unapplied (the operator syncs all of `.codex`, apps/koolna-operator/internal/controller/koolna_controller.go:815) | File: apps/koolna-session-manager/lib.sh:251 | Task: general
[BLAKE] 🟡 The pre-bootstrap `restore_credentials` call is unguarded under `set -eu`. One curl failure, a 30s timeout or a token read error returns non-zero and exits the sidecar with `Failed: Syncing credentials`. The post-bootstrap sync is guarded against this, the first restore is not | File: apps/koolna-session-manager/entrypoint.sh:121 | Task: general
[BLAKE] ⚪ `for fname in $files` word-splits filenames. A file with a space in its name in a credential directory fails the `-f` test and is skipped with no log and rc 0, contrary to the CHANGELOG claim that unstorable names are skipped and named (found by reading the code, not run) | File: apps/koolna-session-manager/lib.sh:231 | Task: general
[BLAKE] ⚪ Restore still interpolates `$dest` into `sh -c` inside single quotes. A home or credential path containing a quote breaks the restore (or runs as shell), while the CHANGELOG says home paths with quotes are now handled | File: apps/koolna-session-manager/lib.sh:49 | Task: general
[BLAKE] ⚪ Restore is not atomic: `base64 -d > dest` truncates the local credential before writing. A failed write (for example, a full disk) is logged but returns 0, and the next tick can upload the partial file to both Secrets | File: apps/koolna-session-manager/lib.sh:49 | Task: general
[BLAKE] ⚪ Bootstrap can still reach Ready with no tools: a failing `mise config ls` (stderr discarded) silently skips the install, and `mise install` errors are non-fatal | File: apps/koolna-git-clone/bootstrap.sh:165 | Task: general
[BLAKE] ⚪ Scope goes well beyond the `-d` to `-f` fix: origin URL comparison, lock file deletion, default-branch following, archive integrity check with `rm -rf` and re-clone, index-based re-checkout and branch-aware fetch | File: apps/koolna-git-clone/bootstrap.sh:93 | Task: general
[BLAKE] ⚪ New `DOTFILES_CACHE` environment override is not in the spec (the comment calls it a test seam), and its value is passed to `rm -rf` | File: apps/koolna-git-clone/bootstrap.sh:92 | Task: general

B1: pass
B2: pass
B3: pass
B4: pass
B5: pass
B6: fail
B7: fail
B8: pass
B9: pass
B10: pass
B11: pass
B12: pass
B13: pass
B14: fail
B15: pass
B16: pass
B17: pass
B18: pass
B19: pass

## Bob

FIX:
- [BOB] 🟠 Prior R3 remains incomplete. `for fname in $files` splits filenames containing spaces before validation. A file named `bad name` disappears silently when neither fragment exists. Preserve filename boundaries during enumeration and test that the complete invalid name is logged while valid siblings upload. | File: apps/koolna-session-manager/lib.sh:231 | Task: 4
- [BOB] 🟠 Calling `upload_credentials` through `||` disables errexit throughout the extracted function. A failed hash calculation can now produce an empty saved hash, allowing later content changes to skip upload and proceed to restore. Check hash calculation explicitly, reject empty results and test consecutive failures with changed content. | File: apps/koolna-session-manager/lib.sh:179 | Task: 4
- [BOB] 🟡 The refactor passes `$(path_to_key ...)` directly as a function argument, losing its exit status. A failed conversion can reach `capture_credential` with an empty key. Check conversion before capture and test a failed conversion alongside a readable sibling. | File: apps/koolna-session-manager/lib.sh:224 | Task: 4
- [BOB] 🟡 The new quoted-HOME test covers upload only. Restore still embeds the destination in shell source, so an apostrophe in HOME prevents the subsequent restore. Pass the destination as a positional argument throughout restore and extend the test through a complete polling cycle. | File: apps/koolna-session-manager/lib.sh:39 | Task: 4
- [BOB] 🟡 Prior R6 remains incomplete for an empty executable. A shell can run an empty executable as an empty script and report success. Require a successful version command with nonempty output, update the working mise stub and add an empty-executable regression case. | File: apps/koolna-git-clone/bootstrap.sh:79 | Task: 5
- [BOB] 🟡 The extracted `stub_kube_api` exceeds the function-size limit and combines API simulation with token-mount setup. Extract `install_token_stub` and invoke it last to preserve the existing setup order. | File: tests/shell/lib/credentials.bash:42 | Task: 4

VERIFY:
- [BOB] 🟡 The first version probe can cache the path of a broken system mise. Test a failing mise in `$STUB_BIN` followed by an installer that creates a working `$HOME/.local/bin/mise` under the runtime shell. Assert Ready and clear the shell command cache after installation if the second probe selects the old binary. | File: apps/koolna-git-clone/bootstrap.sh:79 | Task: 5

KNOWN:
- (none)

R1: fail
R2: pass
R3: pass
R4: fail
R6: pass
R7: fail
R8: fail
R9: fail
R10: fail
R11: pass
R12: fail
R13: pass
D1: pass
D2: pass
D3: pass
D4: pass
D5: pass

Verdict: 12 findings
Tests: 84 passed, 0 failed, 0 skipped (suite run this cycle)
