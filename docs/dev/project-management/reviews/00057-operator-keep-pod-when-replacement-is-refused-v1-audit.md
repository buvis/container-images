# Decision Audit Log: 00057-operator-keep-pod-when-replacement-is-refused-v1

PRD: `00057-operator-keep-pod-when-replacement-is-refused-v1.md`
Started: 2026-12-26T10:28:09Z
Completed: 2026-12-26T10:28:09Z
Autonomous: 4  |  Deferred: 0  |  Doubts: 0

### [autonomous] 2026-12-26T10:28:09Z

**Decision**: how to decide if a drifted pod may be deleted

**Choice**: clearsAfterDelete allow-list

**Rationale**: an unknown error keeps the pod; unresolved non-blockers are in the design Review log

### [autonomous] 2026-12-26T10:28:09Z

**Decision**: No test reaches the `err == nil` branch of `clearsAfterDelete`, which is the PRD's "no error" delete case. In the drift tests a nil `dryRunErr` falls through to envtest, where the same-named dry run should answer AlreadyExists (inferred, not run). Dropping the `err == nil` term would then leave the suite green, while a successful dry run would return nil and never delete the pod. Add a direct assertion that `clearsAfterDelete(nil)` is true

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T10:28:09Z

**Decision**: R1: no test reaches the nil branch of clearsAfterDelete

**Choice**: swept as task 3

**Rationale**: two reviewers raised it; the fix only adds a test (cycle 1)

### [autonomous] 2026-12-26T10:28:09Z

**Decision**: R2 to R7: single-voice medium and low findings

**Choice**: discarded, listed in the PRD ledger

**Rationale**: single-voice; R2, R3, R4 and R7 follow behavior that the PRD or design accepts, and the R6 changelog lint exited 0 (cycle 1)
