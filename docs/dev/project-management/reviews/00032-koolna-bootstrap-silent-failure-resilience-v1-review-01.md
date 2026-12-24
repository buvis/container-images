---
prd: docs/dev/project-management/prds/wip/00032-koolna-bootstrap-silent-failure-resilience-v1.md
review: 1
date: 2026-12-25
head_sha: 57bdceb526b9800119e398e6f79f3e8c85f8965d
codex_thread_id: 01a2aa65-f0d0-7431-acbc-00f5c961231d
reviewers: alice,blake,bob
agents:
  alice: available
  blake: available
  bob: available
  carl: unavailable
  eve: disabled
dispatch_rows:
  bob: e95def50
  carl: 7cff7ae8
---

# Review: 00032-koolna-bootstrap-silent-failure-resilience-v1

Diff range: `949824eab5937bb68a4f24d939226e7d7b9f38dc..57bdceb526b9800119e398e6f79f3e8c85f8965d`

codex_rung_guard: not fired

carl: failed (exit 1, first run and retry; backend copilot, model gemini-3.8-flash: "Model is not available"). Not latched for the batch: exit 1 is a runtime failure, not exit 4.

Reviewed: full, 3 completed tasks. Context pack: ok. Fail-first replay: not run by the tool (pytest only, this suite is bats); Alice replayed the new tests against the old code by hand. Tautological-shape check: no findings.

Consolidation: script output (27 rows), then hand-merged. Two pairs were merged: the `sync_credentials` size and duplication findings (R1) and the tests that pass on the old code (R2). Blake's restore-skip finding was split into the upload triggers (R3) and the skip policy (R8). Some rows are shortened; the full text is in each reviewer's section. The table avoids pipe characters.

Verification-check queue: none written. Bob's root-user test run (R20) is not queued: this session has no root shell.

Not verified: the 128 KiB argument limit (Linux behavior, not reproduced on this macOS host) and the 422 for an invalid Secret key (no cluster here).

## Consolidated Findings

| Ref | Consensus | Severity | Issue | File | Task | Found By |
|-----|-----------|----------|-------|------|------|----------|
| R1 | [2/3] | 🟡 | `sync_credentials` is 94 lines (limit 50) and its file and directory branches duplicate the empty-file skip, encoding, unreadable check and `data_fields` join. Extract one credential-capture helper that takes a path and key, appends to `data_fields` and sets `sync_rc`, and call it from both branches. Pass paths as positional arguments to the inner shell. | apps/koolna-session-manager/lib.sh:146 | 1 | ALICE, BOB |
| R2 | [2/3] | 🟡 | 17 new or rewritten tests (10 in bootstrap.bats, including the working-installer case, and 7 in credentials.bats) pass against the pre-change code, so the PRD criterion "each new test fails when reverted" is not met literally. | tests/shell/bootstrap.bats:142 | general | ALICE, BOB |
| R3 | [1/3] | 🟠 | Permanent upload failures stop restore for the life of the pod. The payload is passed as one argument to `curl -d`, so it fails above 128 KiB (Linux per-argument limit), and `.claude.json` and `.codex` are synced paths. A file name such as `.codex/x~` gives an invalid Secret key, so the API rejects the whole patch with 422. Send the payload on stdin, skip and log files whose key is not valid, and say in the loop log that restore is skipped. | apps/koolna-session-manager/lib.sh:123 | 1 | BLAKE |
| R4 | [1/3] | 🟠 | A failed `base64` can emit partial output before exiting. `tr` masks its failure, so both capture paths can upload truncated credentials. Check the encoder status before stripping newlines and test partial output followed by failure. | apps/koolna-session-manager/lib.sh:165 | 1 | BOB |
| R5 | [1/3] | 🟠 | A failed upsert leaves the previous successful hash valid. If local content reverts to that hash after only the shared upsert succeeded, the next poll skips uploading and restores the intervening shared value. Invalidate the saved hash on partial upload failure and test this sequence. | apps/koolna-session-manager/lib.sh:213 | 1 | BOB |
| R6 | [1/3] | 🟠 | An installer can leave an executable that fails to run. `command -v` accepts the broken executable, and the later mise calls hide their errors, allowing Ready with no tools. Verify `mise --version` and test an installer that leaves a failing executable. | apps/koolna-git-clone/bootstrap.sh:78 | 2 | BOB |
| R7 | [1/3] | 🟠 | HTTP 403 and 500 during restore return success because bare `return` inherits the preceding echo's status. Pre-bootstrap therefore continues without credentials. Return 1 for unexpected HTTP responses and correct the new test that requires success. | apps/koolna-session-manager/lib.sh:82 | 1 | BOB |
| R8 | [1/3] | 🟠 | `credential_sync_loop` skips restore after any failed sync, although the PRD wraps both calls independently. One unreadable file keeps the pod from receiving refreshed tokens. | apps/koolna-session-manager/lib.sh:254 | 1 | BLAKE |
| R9 | [1/3] | 🟠 | A successful upload of readable keys records a hash even when another credential was unreadable. Require `sync_rc=0` before recording the hash and assert that mixed read failures leave no hash. | apps/koolna-session-manager/lib.sh:233 | 1 | BOB |
| R10 | [1/3] | 🟠 | The new cache override feeds recursive deletion directly. A misconfigured existing directory can lose unrelated contents during cache replacement. Restrict the override to a dedicated cache directory and test preservation of unrelated files. | apps/koolna-git-clone/bootstrap.sh:116 | 3 | BOB |
| R11 | [1/3] | 🟡 | The bare-git cache logic is nested six levels deep (limit 4), and the `-c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30` pair is repeated three times. Move the cache refresh, validate and re-clone steps into a `refresh_dotfiles_cache` function with early returns, plus a small wrapper for the time-limited git call. | apps/koolna-git-clone/bootstrap.sh:101 | 3 | ALICE |
| R12 | [1/3] | 🟡 | The startup `restore_credentials` call is unguarded under `set -e` and the function now returns non-zero on token or curl failure. One transient blip therefore exits the sidecar, while the later initial sync is explicitly guarded. No test covers this call. | apps/koolna-session-manager/entrypoint.sh:121 | 1 | BLAKE |
| R13 | [1/3] | 🟡 | A path to "Ready" with zero tools remains: a failed `mise install` is logged as non-fatal, and a failing `mise config ls` (stderr discarded) silently skips installation. | apps/koolna-git-clone/bootstrap.sh:164 | general | BLAKE |
| R14 | [1/3] | 🟡 | The sidecar resolves TARGET_PID once. After a main-container restart the surviving loop logs "cannot enter main container" every 30s and never recovers, while /tmp/koolna-ready keeps the pod looking healthy. | apps/koolna-session-manager/entrypoint.sh:22 | general | BLAKE |
| R15 | [1/3] | 🟡 | An interrupted copy can leave `$bare_dir` present without HEAD. Retrying `cp -a` then nests the cache inside that directory, leaving checkout unable to find the repository. Copy into a temporary directory and install it after the copy completes. Test an interrupted copy. | apps/koolna-git-clone/bootstrap.sh:119 | 3 | BOB |
| R16 | [1/3] | 🟡 | A detached home checkout falls back to fetching remote HEAD and can advance an intentionally pinned commit. Preserve detached HEAD and test that an upstream advance leaves the pinned checkout unchanged. | apps/koolna-git-clone/bootstrap.sh:135 | 3 | BOB |
| R17 | [1/3] | 🟡 | The home branch attempts to merge `FETCH_HEAD` even after fetch fails. A failure that leaves an earlier `FETCH_HEAD` intact can apply an unrelated commit. Run the merge only after successful fetch and test with a pre-existing fetch result. | apps/koolna-git-clone/bootstrap.sh:140 | 3 | BOB |
| R18 | [1/3] | 🟡 | `git archive HEAD` skips files marked `export-ignore`, so it cannot validate every blob required by checkout. Validate the complete checkout tree and add a missing-blob case for an export-ignored file. | apps/koolna-git-clone/bootstrap.sh:111 | 3 | BOB |
| R19 | [1/3] | 🟡 | The API fixture applies `CURL_RC` to every request, so a transport failure always stops at PATCH. Add a method-specific failure setting and exercise PATCH 404 followed by POST transport failure, checking the logged return code and absent hash. | tests/shell/credentials.bats:40 | 1 | BOB |
| R20 | [1/3] | 🟡 | The unreadable-file and directory tests depend on `chmod 000`. Run them as UID 0 with normal root capabilities. If permissions are bypassed, simulate read failures through the existing wrappers. | tests/shell/credentials.bats:454 | 1 | BOB |
| R21 | [1/3] | ⚪ | Some new paths have no test: the fast-forward failure on a diverged home repo (line 141), the default-branch update failure after a successful fetch (line 105), and the `wget` installer path (line 73). | apps/koolna-git-clone/bootstrap.sh:140 | 3 | ALICE |
| R22 | [1/3] | ⚪ | Open ledger question (stale `index.lock` or partial `cp -a`): it does not block and no change is required, because the pod mounts only /workspace and /cache. It could persist only with a custom image whose HOME is on a volume. Record it as optional hardening. | apps/koolna-git-clone/bootstrap.sh:122 | 3 | ALICE |
| R23 | [1/3] | ⚪ | Check-then-act race: restore overwrites a local credential with any differing Secret value, so a token rotated locally after sync read it is replaced by the older one. The write also truncates in place, so it is not atomic. | apps/koolna-session-manager/lib.sh:49 | general | BLAKE |
| R24 | [1/3] | ⚪ | The cold-path `git clone --bare` has no stall timeout, and the `http.lowSpeed*` options on fetch do not cover ssh remotes. A stalled remote can hang bootstrap at "Cloning dotfiles" with no Failed phase. | apps/koolna-git-clone/bootstrap.sh:117 | general | BLAKE |
| R25 | [1/3] | ⚪ | Scope beyond the PRD: remote-URL check, lock-file deletion, default-branch following, archive integrity check, checkout on a missing index, DOTFILES_CACHE override, and 30s curl and low-speed limits. | apps/koolna-git-clone/bootstrap.sh:91 | general | BLAKE |
| R26 | [1/3] | ⚪ | A hung `nsenter` can still stall polling indefinitely. The design explicitly assigns command timeouts to PRD 00033. | apps/koolna-session-manager/lib.sh:148 | 1 | BOB |

## Alice

[ALICE] 🟡 `sync_credentials` is 94 lines (limit 50), and this diff grew the near-identical read/validate/append code in its file and directory branches (empty-file skip, base64, unreadable check, `data_fields` join). Extract one helper that takes a path and key, appends to `data_fields` and sets `sync_rc`, and call it from both branches. | File: apps/koolna-session-manager/lib.sh:146 | Task: 1
[ALICE] 🟡 The bare-git cache logic is nested six levels deep (limit 4), and the `-c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30` pair is repeated three times. Move the cache refresh, validate and re-clone steps into a `refresh_dotfiles_cache` function with early returns, plus a small wrapper for the time-limited git call. | File: apps/koolna-git-clone/bootstrap.sh:101 | Task: 3
[ALICE] ⚪ Some new paths have no test: the fast-forward failure on a diverged home repo (bootstrap.sh:141), the default-branch update failure after a successful fetch (bootstrap.sh:105), and the `wget ...` installer path (bootstrap.sh:73). Add one case for each, asserting boot continues in the first two and ends `Failed: mise install (exit 1)` in the third. | File: apps/koolna-git-clone/bootstrap.sh:140 | Task: 3
[ALICE] ⚪ 17 new or rewritten tests pass against the pre-change code, so the PRD criterion "each new test fails when reverted" is not met literally. I ran the new tests on 949824ea plus the `DOTFILES_CACHE` seam and the old loop body as `credential_sync_loop`. The 17 are 10 in bootstrap.bats (Ready, cold boot, the re-clone, default-branch, never-checked-out and other-branch cases) and 7 in credentials.bats (upsert 503, request shape, secret leak, wrappers, HTTP error, second credential, successful loop). They read as regression guards, so keep them and record that exception. | File: tests/shell/bootstrap.bats:228 | Task: general
[ALICE] ⚪ Open ledger question (stale `index.lock` or partial `cp -a`): my judgment is that it does not block, and no change is required. The pod mounts only `/workspace` and `/cache` (apps/koolna-operator/internal/controller/koolna_controller.go:911) and base images set `HOME=/home/$USERNAME`, so a killed boot restarts with a fresh `$bare_dir`. It could persist only with a custom image whose HOME is on a volume, and there the old code also failed on a stale `index.lock` (from reading the code, not run), so record it as optional hardening. | File: apps/koolna-git-clone/bootstrap.sh:122 | Task: 3

R1: fail
R2: fail
R3: pass
R4: pass
R6: pass
R7: pass
R8: pass
R9: pass
R10: pass
R11: pass
R12: fail
R13: pass

## Blake

[BLAKE] 🟠 credential_sync_loop breaks on any sync failure, so restore of all credentials is skipped, although the PRD wraps both calls independently. Permanent triggers: one unreadable file; an invalid Secret key such as `.codex/x~` (API 422); or a payload over 128 KiB, because it is passed as one argv to `curl -d` (Linux per-argument limit, not run here) and `.claude.json` and `.codex` are synced paths. The pod then never receives refreshed tokens, and the log does not say restore is skipped | File: apps/koolna-session-manager/lib.sh:254 | Task: 1
[BLAKE] 🟡 The startup `restore_credentials` call is unguarded under `set -e` and the function now returns non-zero on token or curl failure. One transient blip therefore exits the sidecar ("Failed: Syncing credentials"), while the later initial sync is explicitly guarded. No test covers this call | File: apps/koolna-session-manager/entrypoint.sh:121 | Task: 1
[BLAKE] 🟡 A path to "Ready" with zero tools remains: a failed `mise install` is logged as non-fatal, and a failing `mise config ls` (stderr discarded) silently skips installation. This conflicts with the success metric "A failed mise install fails the bootstrap loudly"; the Feature text covers only self-install | File: apps/koolna-git-clone/bootstrap.sh:164 | Task: general
[BLAKE] 🟡 The sidecar resolves TARGET_PID once. After a main-container restart (for example OOM), the surviving loop logs "cannot enter main container" every 30s and never recovers, while /tmp/koolna-ready keeps the pod looking healthy | File: apps/koolna-session-manager/entrypoint.sh:22 | Task: general
[BLAKE] ⚪ Check-then-act race: restore overwrites a local credential with any differing Secret value. A token rotated locally after sync read it (the two PATCHes may take up to 30s each) is replaced by the older one. The write also truncates in place, so it is not atomic | File: apps/koolna-session-manager/lib.sh:49 | Task: general
[BLAKE] ⚪ The cold-path `git clone --bare` has no stall timeout, and the `http.lowSpeed*` options on fetch do not cover ssh remotes. A stalled remote can hang bootstrap at "Cloning dotfiles" with no Failed phase | File: apps/koolna-git-clone/bootstrap.sh:117 | Task: general
[BLAKE] ⚪ Scope beyond the PRD: remote-URL check, lock-file deletion, default-branch following, archive integrity check, checkout on a missing index, DOTFILES_CACHE override, and 30s curl and low-speed limits | File: apps/koolna-git-clone/bootstrap.sh:91 | Task: general

B1: fail
B2: pass
B3: pass
B4: pass
B5: fail
B6: fail
B7: fail
B8: pass
B9: pass
B10: pass
B11: pass
B12: pass
B13: pass
B14: pass
B15: pass
B16: pass
B17: pass
B18: pass
B19: pass

## Bob

FIX:
- [BOB] 🟠 A failed `base64` can emit partial output before exiting. `tr` masks its failure, so both capture paths can upload truncated credentials. Check the encoder status before stripping newlines and test partial output followed by failure. | File: apps/koolna-session-manager/lib.sh:165 | Task: 1
- [BOB] 🟠 A successful upload of readable keys records a hash even when another credential was unreadable. Require `sync_rc=0` before recording the hash and assert that mixed read failures leave no hash. | File: apps/koolna-session-manager/lib.sh:233 | Task: 1
- [BOB] 🟠 A failed upsert leaves the previous successful hash valid. If local content reverts to that hash after only the shared upsert succeeded, the next poll skips uploading and restores the intervening shared value. Invalidate the saved hash on partial upload failure and test this sequence. | File: apps/koolna-session-manager/lib.sh:213 | Task: 1
- [BOB] 🟠 HTTP 403 and 500 during restore return success because bare `return` inherits the preceding echo's status. Pre-bootstrap therefore continues without credentials. Return 1 for unexpected HTTP responses and correct the new test that requires success. | File: apps/koolna-session-manager/lib.sh:82 | Task: 1
- [BOB] 🟠 An installer can leave an executable that fails to run. The new `|| true` discards its failure and `command -v` accepts the broken executable, allowing Ready. Verify `mise --version` and test an installer that leaves a failing executable. | File: apps/koolna-git-clone/bootstrap.sh:78 | Task: 2
- [BOB] 🟠 The new cache override feeds recursive deletion directly. A misconfigured existing directory can lose unrelated contents during cache replacement. Restrict the override to a dedicated cache directory and test preservation of unrelated files. | File: apps/koolna-git-clone/bootstrap.sh:116 | Task: 3
- [BOB] 🟡 An interrupted copy can leave `$bare_dir` present without HEAD. Retrying `cp -a` then nests the cache inside that directory, leaving checkout unable to find the repository. Copy into a temporary directory and install it after the copy completes. Test an interrupted copy. | File: apps/koolna-git-clone/bootstrap.sh:119 | Task: 3
- [BOB] 🟡 A detached home checkout falls back to fetching remote HEAD and can advance an intentionally pinned commit. Preserve detached HEAD and test that an upstream advance leaves the pinned checkout unchanged. | File: apps/koolna-git-clone/bootstrap.sh:135 | Task: 3
- [BOB] 🟡 The home branch attempts to merge `FETCH_HEAD` even after fetch fails. A failure that leaves an earlier `FETCH_HEAD` intact can apply an unrelated commit. Run the merge only after successful fetch and test with a pre-existing fetch result. | File: apps/koolna-git-clone/bootstrap.sh:140 | Task: 3
- [BOB] 🟡 `git archive HEAD` skips files marked `export-ignore`, so it cannot validate every blob required by checkout. Validate the complete checkout tree and add a missing-blob case for an export-ignored file. | File: apps/koolna-git-clone/bootstrap.sh:111 | Task: 3
- [BOB] 🟡 `sync_credentials` exceeds the function-size limit and duplicates empty-file checks, encoding, failure handling and payload assembly. Extract one credential-capture helper shared by direct files and directory entries. Pass paths as positional arguments to the inner shell. | File: apps/koolna-session-manager/lib.sh:146 | Task: 1
- [BOB] 🟡 The working-installer test already passes against the original implementation. Pair its success case with a failing installer case in the same regression test to satisfy the explicit fail-first requirement. | File: tests/shell/bootstrap.bats:142 | Task: 2
- [BOB] 🟡 The API fixture applies `CURL_RC` to every request, so a transport failure always stops at PATCH. Add a method-specific failure setting and exercise PATCH 404 followed by POST transport failure, checking the logged return code and absent hash. | File: tests/shell/credentials.bats:40 | Task: 1

VERIFY:
- [BOB] 🟡 The unreadable-file and directory tests depend on `chmod 000`. Run `bats --filter 'unreadable file|unlistable directory' tests/shell/credentials.bats` as UID 0 with normal root capabilities. If permissions are bypassed, simulate read failures through the existing wrappers. | File: tests/shell/credentials.bats:454 | Task: 1

KNOWN:
- [BOB] ⚪ A hung `nsenter` can still stall polling indefinitely. The design explicitly assigns command timeouts to PRD 00033. | File: apps/koolna-session-manager/lib.sh:148 | Task: 1

R1: fail
R2: fail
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

Verdict: 26 findings
Tests: 73 passed, 0 failed, 0 skipped (suite run this cycle)
