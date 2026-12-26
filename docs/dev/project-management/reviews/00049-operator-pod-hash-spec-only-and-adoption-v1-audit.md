# Decision Audit Log: 00049-operator-pod-hash-spec-only-and-adoption-v1

PRD: `00049-operator-pod-hash-spec-only-and-adoption-v1.md`
Started: 2026-12-26T02:51:20Z
Completed: 2026-12-26T02:51:20Z
Autonomous: 3  |  Deferred: 0  |  Doubts: 0

### [autonomous] 2026-12-26T02:51:20Z

**Decision**: 00049 design approach

**Choice**: drop images param from podInputHash; adopt unannotated pod with an optimistic-lock merge patch

**Rationale**: smallest diff; lock stops a stale read hiding a spec edit. Open non-blocker: CurrentBranch status may not match checkout after adoption

### [autonomous] 2026-12-26T02:51:20Z

**Decision**: The README states only one of the three restart rules (a new default image restarts nothing). It does not say that a pod-shaping spec edit, `spec.images` included, recreates the pod, or that an operator upgrade adopts older pods without a restart. The diff also removed "A spec edit that affects the pod recreates it", which is still true. The PRD must-have and success criterion require README and CHANGELOG to state what restarts and what does not. Add one sentence for each of the two missing rules

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T02:51:20Z

**Decision**: The adoption patch handles NotFound explicitly, but the error tests cover only Conflict and Forbidden. Delete the pod through `adoptRunPatch` before the patch reaches the API server. Assert successful reconciliation, no immediate replacement and successful creation on the next reconcile.

**Choice**: auto-fixed

**Rationale**: fixed by review-close
