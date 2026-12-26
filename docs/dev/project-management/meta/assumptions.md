## 1: Clear stale bootstrap markers in the koolna-git-clone init container

- A failure to remove a marker (for example a permission error) has no specified behavior and no test.
- Removal is only checked after a successful clone.sh run.
- The README's `clone.sh` removal note goes in each row's "Writers" column.

## 2: Validate and record the sidecar target PID

- A failing `sleep` in `wait_for_target_pid` returns 1.
- In the timeout line, "last value" is the first read of the last attempt; it is empty when the file is absent. A multi-line value would split that line (review LOW, log output only).
- `cat` stderr is discarded, as in the old loop.
