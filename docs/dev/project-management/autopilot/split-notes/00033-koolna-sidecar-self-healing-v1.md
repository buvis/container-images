# Split note: 00033-koolna-sidecar-self-healing-v1.md
planned=4 prd_tasks=7 expansion=0.57 reasons=module_drift

## apps/koolna-operator (UNLISTED)

- 4 Add the session-manager LivenessProbe tied to the latched main pid: apps/koolna-operator/CHANGELOG.md

## tests/shell (UNLISTED)

- 1 Clear all four signal markers in the koolna-git-clone init container: tests/shell/README.md
- 2 Validate the main-container pid before latching and record it in /tmp/koolna-target-pid: tests/shell/README.md
- 3 Absorb the tmux new-session race with a concurrent koolna-attach: tests/shell/README.md

## apps/koolna-git-clone (listed)

- 1 Clear all four signal markers in the koolna-git-clone init container: apps/koolna-git-clone/clone.sh, apps/koolna-git-clone/README.md, apps/koolna-git-clone/CHANGELOG.md

## apps/koolna-operator/internal/controller (listed)

- 4 Add the session-manager LivenessProbe tied to the latched main pid: apps/koolna-operator/internal/controller/koolna_controller.go

## apps/koolna-session-manager (listed)

- 2 Validate the main-container pid before latching and record it in /tmp/koolna-target-pid: apps/koolna-session-manager/lib.sh, apps/koolna-session-manager/entrypoint.sh, apps/koolna-session-manager/CHANGELOG.md
- 3 Absorb the tmux new-session race with a concurrent koolna-attach: apps/koolna-session-manager/lib.sh, apps/koolna-session-manager/entrypoint.sh, apps/koolna-session-manager/CHANGELOG.md
