## 1: Create build-image composite action with hash-checked goss

- Downloads happen in contract order (goss, then dgoss); `sha256sum` runs once, before `install`.
- `if:` conditions use the `${{ }}` form; the wording of action and input descriptions is the implementor's.
- A comment that mentions `continue-on-error` is allowed; only a non-comment occurrence fails the test.

## 3: Call build-image from release.yaml build jobs

- The single step in each job is named `Build image`; `goss-sleep` stays at the default `'30'`.

## 4: Pin caller and push-mode parity in bats

- The push-only test requires exactly QEMU, both logins and the cache step.
- The `ci_gate.bats` job-block awk is copied into `build_image_action.bats`.
