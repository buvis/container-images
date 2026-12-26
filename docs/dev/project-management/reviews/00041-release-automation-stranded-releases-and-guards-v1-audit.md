# Decision Audit Log: 00041-release-automation-stranded-releases-and-guards-v1

PRD: `00041-release-automation-stranded-releases-and-guards-v1.md`
Started: 2026-12-26T00:37:57Z
Completed: 2026-12-26T00:37:57Z
Autonomous: 6  |  Deferred: 0  |  Doubts: 0

### [autonomous] 2026-12-26T00:37:57Z

**Decision**: design approach for PRD 00041

**Choice**: two POSIX sh scripts (release-notes guard, CHANGELOG lint) with bats cases

**Rationale**: testable; no blockers in 2 reviews, 7 non-blockers and 3 questions recorded in the design review log

### [autonomous] 2026-12-26T00:37:57Z

**Decision**: Unit tests call `teardown_isolated_dirs` without first creating an isolated directory. An inherited `TEST_TMPDIR` can therefore be recursively deleted. Use `BATS_TEST_TMPDIR` for the release fixtures and remove the unconditional teardown.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T00:37:57Z

**Decision**: The notes check copies and rewrites every body line and separately checks for empty output. Replace both checks with one awk predicate `NR > 1 && /[^[:space:]]/ { found = 1 } END { exit !found }`.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T00:37:57Z

**Decision**: R1: release_notes.bats teardown can delete an inherited TEST_TMPDIR (cycle 1)

**Choice**: fix in task 7/8 rework

**Rationale**: confirmed in the code; mechanical test-only fix

### [autonomous] 2026-12-26T00:37:57Z

**Decision**: R2: simplify the notes check in release-notes.sh (cycle 1)

**Choice**: fix in task 7/8 rework

**Rationale**: raised by Alice and Bob; same behavior, mechanical

### [autonomous] 2026-12-26T00:37:57Z

**Decision**: R3-R8: single-voice medium and low findings (cycle 1)

**Choice**: discarded, recorded in the PRD ledger

**Rationale**: single-voice rule; the R8 check was run and passes
