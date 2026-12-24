# Design: koolna bootstrap and credential-sync silent-failure resilience

## Architecture fit

Two shell images. `apps/koolna-session-manager` (sidecar: `entrypoint.sh` sources `lib.sh`) owns credential sync. `apps/koolna-git-clone` (`bootstrap.sh`, run as PID 1 of the main container) owns mise install and dotfiles. Regression tests live in `tests/shell/` (bats, CI `shell-tests` job). No operator, webui or marker-protocol change.

## Module placement

Edits only:
- `apps/koolna-session-manager/lib.sh`: new `credential_sync_loop`; guards in `restore_credentials` and `sync_credentials`.
- `apps/koolna-session-manager/entrypoint.sh`: replace the inline `( while true; ... ) &` with `credential_sync_loop &`.
- `apps/koolna-git-clone/bootstrap.sh`: mise post-check; dotfiles cache and warm path.
- `tests/shell/credentials.bats`, `tests/shell/bootstrap.bats`: new cases.
- `apps/koolna-git-clone/README.md`: document `Failed: mise install` beside the phase list.
- Both `CHANGELOG.md`: a `### Fixed` block under `[Unreleased]` (reuse it if present).

## Interfaces & contracts

### lib.sh

```sh
# Poll forever. A failed step is logged and never ends the loop.
# restore is skipped after a failed sync: the Secret may be older than the local file.
credential_sync_loop() {
  while true; do
    sleep 30
    for step in sync_credentials restore_credentials; do
      set +e
      ( set -e; "$step" )
      rc=$?
      set -e
      if [ "$rc" -ne 0 ]; then
        echo "[cred] $step failed rc=$rc"
        break
      fi
    done
  done
}
```

Do NOT write `"$step" || echo ...`: POSIX disables errexit inside a function called on the left of `||`, so a failed read would continue with empty data and could PATCH an empty credential into both Secrets. The `set +e; ( set -e; f ); rc=$?` form keeps errexit inside each step.

In `restore_credentials`:
```sh
  TOKEN=$(cat /var/run/secrets/kubernetes.io/serviceaccount/token) || {
    echo "credential-restore: cannot read service account token"; return 1; }
  ...
  resp=$(curl -s -w "\n%{http_code}" ... ) || {
    rc=$?; echo "credential-restore: curl failed rc=$rc reading $ns/$secret_name"; return "$rc"; }
```

In `sync_credentials`:
- First line: `$NSENTER_USER true || { echo "credential-sync: cannot enter main container"; return 1; }`. Without it a gone target PID makes both `[ -f ]`/`[ -d ]` tests false and the step returns 0 with no log.
- Before each capture, skip a readable empty file quietly (it is normal and must not log every 30s): `$NSENTER_USER sh -c "[ -r '$f' ] && [ ! -s '$f' ]" && continue`.
- Both captures test the value, not only the rc, because the status of `base64 < f | tr` is `tr`'s. No `""` value ever reaches `upsert_secret`:
```sh
      encoded=$($NSENTER_USER sh -c "base64 < '$full_path' | tr -d '\\n'") || encoded=""
      if [ -z "$encoded" ]; then
        echo "credential-sync: cannot read $full_path"
        sync_rc=1
        continue
      fi
```
(same for `$full_path/$fname`). Other keys still sync.
- Directory listing: `files=$($NSENTER_USER sh -c "ls '$full_path'") || { echo "credential-sync: cannot list $full_path"; sync_rc=1; continue; }`.
- `sync_rc` starts at 0 and is the function's return value on every exit path, including "nothing to upload" and "hash unchanged", so restore never overwrites a file that could not be read.
- Upsert results: the shared upsert runs only when `KOOLNA_SHARED_SECRET` is non-empty. A failed upsert sets `sync_rc=1`, and the hash is recorded only when every attempted upsert succeeded (today the function returns 0 even when both fail, and the following restore overwrites a newer local credential with the old Secret value).

In `upsert_secret`, the token read gets the same guard as in `restore_credentials` (`|| { echo "credential-sync: cannot read service account token"; return 1; }`), and both `curl` captures get `|| resp="curl rc=$?"` so the failure line names the cause.

All three `curl` calls in `lib.sh` (GET, PATCH, POST) get `--max-time 30`, so a hung connection becomes a logged failure.

In `entrypoint.sh` the pre-bootstrap `restore_credentials` call stays unguarded: a failure exits the sidecar loudly through the EXIT trap, as today. The post-bootstrap one-shot must not exit the sidecar now that `sync_credentials` can return 1, and must keep errexit inside:

```sh
  set +e; ( set -e; sync_credentials ); rc=$?; set -e
  [ "$rc" -eq 0 ] || echo "[cred] initial sync failed rc=$rc, the loop retries"
```

### bootstrap.sh, mise post-check

Inside the `if ! command -v mise` block, after the installer `if/elif/else`:

```sh
  if ! command -v mise >/dev/null 2>&1; then
    LAST_PHASE="mise install"
    echo "[bootstrap] FATAL: mise install failed" >&2
    exit 1
  fi
```

Both installer pipelines get `|| true`, so this check is the single exit for every installer failure shape. The existing EXIT trap then writes exactly `Failed: mise install (exit 1)` and touches `failed`. Calling `phase "Failed: mise install"` (the PRD sketch) would yield `Failed: Failed: mise install (exit 1)`.

### bootstrap.sh, bare-git branch

```sh
      cache="${DOTFILES_CACHE:-/cache/dotfiles}"   # override is the test seam
      if [ ! -f "$bare_dir/HEAD" ]; then
        usable=""
        if [ -f "$cache/HEAD" ] \
          && [ "$(git --git-dir="$cache" config remote.origin.url)" = "$DOTFILES_REPO" ]; then
          find "$cache" -name '*.lock' -type f -delete   # left by a killed boot; we are the only writer
          git -c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30 \
            --git-dir="$cache" fetch --prune origin '+refs/heads/*:refs/heads/*' \
            || echo "[bootstrap] dotfiles cache fetch failed, using cached copy"
          # Reads every blob checkout needs: fails on unborn HEAD, missing or corrupt objects.
          if git --git-dir="$cache" archive HEAD >/dev/null 2>&1; then
            usable=1
          fi
        fi
        if [ -z "$usable" ]; then
          rm -rf "$cache"
          git clone --bare "$DOTFILES_REPO" "$cache"
        fi
        ... existing cp + checkout unchanged ...
      else
        branch=$(git --git-dir="$bare_dir" symbolic-ref --short -q HEAD) || branch=HEAD
        git -c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30 \
          --git-dir="$bare_dir" --work-tree="$HOME" fetch origin "$branch" \
          || echo "[bootstrap] dotfiles fetch failed"
        phase "Running dotfiles install"
        git --git-dir="$bare_dir" --work-tree="$HOME" merge --ff-only FETCH_HEAD \
          || echo "[bootstrap] dotfiles fast-forward failed"
      fi
```

The cache branch is the production warm path: the pod mounts only `/workspace` and `/cache`, so `$HOME/<bare>` is normally lost on restart. The `else` branch applies only when HOME is persisted or the image ships the repo.

Why beyond `-d` to `-f`: the current re-clone on every boot is what keeps dotfiles fresh. Reusing the cache without a fetch would freeze dotfiles forever; reusing it without the URL and HEAD checks would keep an old repo after `DOTFILES_REPO` changes, or a broken half-clone. A bare clone has no upstream, so the existing bare `merge --ff-only` always fails; it needs `FETCH_HEAD`.

## Data flow

Sidecar: entrypoint -> `credential_sync_loop &` -> every 30s each step in its own errexit subshell -> rc logged to container stdout.

Bootstrap, cold: clone to `/cache/dotfiles` -> copy to `$HOME/<bare>` -> checkout. Warm cache: fetch into cache -> copy -> checkout. Existing home repo: fetch -> ff FETCH_HEAD.

## Reuse inventory

- `apps/koolna-git-clone/bootstrap.sh` `phase` / `on_exit` trap: already produces `Failed:` output; set `LAST_PHASE` and exit.
- `apps/koolna-session-manager/lib.sh`: the testable home for the loop; `upsert_secret` already logs and returns 1.
- `tests/shell/lib/common`: `setup_isolated_dirs`, `use_stubs`, `install_stub`.
- A loop-with-logging helper: nothing found, greps tried: `rg -n "while true|retry|loop" apps/koolna-session-manager apps/koolna-git-clone`.

## Alternatives considered

1. Smallest diff: `cmd || echo` in the inline loop, `-d` to `-f`. Rejected: `||` disables errexit inside the steps (empty-credential upload risk), the loop stays untestable, and `-f` alone freezes dotfiles.
2. Errexit subshell per step, loop moved to lib.sh, cache refreshed and validated. **Chosen**: the extra lines buy no silent corruption, a test for the loop, and dotfiles that still update.
3. `set +e` for the whole loop. Rejected: same continue-on-error hazard as 1.

## Risks & edge cases

- A persistently failing step logs every 30s. Intended: visible.
- A hung `nsenter` command has no timeout and can still stall the loop; PRD 00033 (sidecar self-healing) is the place for that.
- Regression accepted: a default branch switched upstream while the old branch is kept leaves the cache on the old branch (today's re-clone follows it).
- A persistently failing upsert or unreadable file also pauses restore; both are logged every 30s.
- Follow-up, pre-existing and out of scope: `submodule update` in the bare-git branch always fails (no working tree) and `|| true` hides it.
- Offline warm boot uses the cached dotfiles and logs it. This now succeeds where today's re-clone fails bootstrap.
- A user's local commits in the home dotfiles repo make ff-only fail; logged, not fatal.
- Likely next changes: PRD 00033 (sidecar self-healing) and 00037 (marker single-sourcing); neither is boxed in. A third loop step is one word in the `for` list.

## Test strategy outline

Each test fails against the old code.
- Loop: in `sh -c 'set -eu; . lib.sh; ...'`, override `sync_credentials` to return 1 and `sleep` to count and `exit 0` on the third call; assert two iterations and the `[cred]` log line.
- Loop keeps errexit: a step whose second command follows a `false` must not run it.
- Unreadable and empty credential files: no `""` value reaches a stubbed `upsert_secret`; other keys still sync.
- Sync failure: PATCH 503 (both Secrets, and shared only) or an unreadable file, with GET 200, leaves the local file unchanged and records no hash.
- Cache: offline warm boot, renamed default branch, corrupt blob, stale lock. Home repo on another branch stays on its own commit.
- Fail-first for the loop: run the new tests against the old inline body moved into `credential_sync_loop`.
- Wiring: `entrypoint.sh` contains `credential_sync_loop &`.
- Harness: run errexit cases through `sh -c` (bats `run` suppresses errexit); install a `cat` stub last (`install_stub` uses `cat`); mise and dotfiles tests set their own `HOME` and stub `sleep` so the old code cannot hang or find a developer's mise.
- `restore_credentials` with a failing `curl` stub returns non-zero without aborting a caller that uses `||`. The token file is absent outside a pod, so the test makes the token path overridable or skips like the `upsert_secret` test; prefer a `cat` stub on PATH so it always runs.
- Mise: PATH limited to stubs and system dirs, `curl` stub outputs nothing (and a second case where the installer exits 9); assert rc 1, phase `Failed: mise install (exit 1)`, `failed` exists.
- Dotfiles (`DOTFILES_CACHE` under the test tmpdir; fail-first run is old logic plus the seam): real git with a local source repo, stubbed `mise` and `sleep`. Warm cache keeps a sentinel file (no re-clone) and picks up a new source commit; changed URL re-clones; existing home repo fast-forwards.

## Review log

- dispatch 1 non-blockers adopted into the design: renamed default branch (--prune), damaged cache (fsck), curl --max-time, silent nsenter loss (probe), two mise phase strings (|| true), test-harness traps, README.
- dispatch 1 question (when the home-repo branch is reached): answered in Interfaces.
dispatch 1 (claude): cardinal-sin 0, blocker 2, non-blocker 7, question 1
- dispatch 2: codex unavailable, Claude fallback
- dispatch 2 adopted: failed-sync-then-restore overwrite (cardinal), corrupt blob (blocker), stale locks, current-branch fetch, unreadable directory, quiet empty files, upsert token guard, fetch time limit, extra tests.
- dispatch 2 not adopted: default-branch switch keeping the old branch (accepted risk); submodule failure (follow-up in Risks); question on the CLAUDE.md gap marker (left to the maintainer).
dispatch 2 (claude-fallback): cardinal-sin 1, blocker 1, non-blocker 9, question 1
- dispatch 3: codex unavailable, Claude fallback
- dispatch 3 found the dispatch 2 edits unsaved (command blocked by a hook). Re-applied, plus its additions: no hash after a partial upsert, unreadable file returns 1, one-shot keeps errexit, curl rc logged.
dispatch 3 (claude-fallback): cardinal-sin 1, blocker 3, non-blocker 3, question 0
