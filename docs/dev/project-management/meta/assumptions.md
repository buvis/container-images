## 2: Digest-pin debian-slim through base/debian-slim/DIGEST

- DIGEST is a single line; multi-line content is not tested.
- A missing VERSION file keeps failing the Prepare step.
- The local-build README line sits under "Purpose".

## 3: Add kube-exec compile gate to shell-tests

- The new step goes at the end of the shell-tests job.

## 5: Pin apt mopidy in the Dockerfile

- The Renovate comment and ARG sit between the step comment and the hadolint pragma.

## 10: kube-exec: exec, SIGTERM handler, non-root user

- SIGTERM during a pod exec stops the script before the next pod's exec.
- No later USER instruction overrides 65534:65534.

## 11: Add Iris HTTP check to mopidy goss

- Goss accepts a top-level http key with URL-keyed status entries; not verified with a goss run.

## 12: CHANGELOG entries

- Bullet wording and block order (Changed, Removed, Fixed) are the implementor's.

## 15: Tail sweep: tests/shell/kube_exec.bats

- The shortened BLOCK_AT comment belongs inside `run_kube_exec`, above the line that sets `PYTHONPATH`.
