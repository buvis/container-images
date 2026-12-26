## 1: Clear stale bootstrap markers in the koolna-git-clone init container

- A failure to remove a marker (for example a permission error) has no specified behavior and no test.
- Removal is only checked after a successful clone.sh run.
- The README's `clone.sh` removal note goes in each row's "Writers" column.

## 2: Validate and record the sidecar target PID

- A failing `sleep` in `wait_for_target_pid` returns 1.
- In the timeout line, "last value" is the first read of the last attempt; it is empty when the file is absent. A multi-line value would split that line (review LOW, log output only).
- `cat` stderr is discarded, as in the old loop.

## 3: Create the web-remote session without a startup race

- The tests pin the exact tmux argument vectors and allow no other tmux call inside `create_web_remote_session`.
- An empty command or config path is outside the contract and has no test.
- The implementor changed the `codepoint-widths` line by accident (`tmux set-s`). It was restored before the commit. No test pins that line, because its `|| true` hides a failure.

## 4: Add the tolerant liveness probe to the session-manager container

- Two cases go beyond the contract: a second live equal PID passes, and an empty target file fails the probe.
- The bats case needs `PidFile` declared as `KoolnaDir + "/..."`; a full-path literal fails it.
- The wording of the README reader and of the CHANGELOG bullet is the implementor's.
