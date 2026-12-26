# Decision Audit Log: 00033-koolna-sidecar-self-healing-v1

PRD: `00033-koolna-sidecar-self-healing-v1.md`
Started: 2026-12-26T10:00:41Z
Completed: 2026-12-26T10:00:41Z
Autonomous: 2  |  Deferred: 1  |  Doubts: 0

### [autonomous] 2026-12-26T10:00:41Z

**Decision**: The existing 00033 design doc predates the PRD rewrite of 2026-12-26 (strict probe, old file paths).

**Choice**: Regenerated and re-reviewed the design. entrypoint.sh now writes koolna-web-remote-cmd after the session exists. The codex cardinal-sin on stored git credentials is rejected.

**Rationale**: A plan from the old doc would contradict the PRD. The write order stops koolna-attach from starting tmux with the wrong HOME and PATH. The credential storage is pre-existing and out of scope.

### [autonomous] 2026-12-26T10:00:41Z

**Decision**: Review cycle 1 has 14 medium or low findings (R2 to R15), each raised by one reviewer.

**Choice**: Discarded all 14 and recorded each in the ledger. No tail sweep ran.

**Rationale**: The decision gate discards single-voice medium and low findings. R11 and R14 are also answered: lint-changelog.sh exited 0 on the three files.

### [deferred] 2026-12-26T10:00:41Z

**Decision**: The suite is still red, from a cause outside this diff: the 13 failures I reproduced in the shell tests are all in tests/shell/validate_version.bats, and the script is tracked with mode 100644. The worktree plan already records this under PRD 00042

**Choice**: deferred

**Rationale**: deferred by review-close
