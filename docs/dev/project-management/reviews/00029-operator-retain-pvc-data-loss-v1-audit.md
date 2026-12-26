# Decision Audit Log: 00029-operator-retain-pvc-data-loss-v1

PRD: `00029-operator-retain-pvc-data-loss-v1.md`
Started: 2026-12-24T22:19:32Z
Completed: 2026-12-24T22:19:32Z
Autonomous: 11  |  Deferred: 1  |  Doubts: 0

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: PRD 00029 design: CLAUDE.md cache-PVC wording vs PRD, empty deletionPolicy, invalid-spec CRs, missing PVC update RBAC

**Choice**: Release legacy PVC ownerRefs before validateSpec and on Retain deletion; empty policy deletes; add update verb; Retain keeps the cache PVC too

**Rationale**: PRD Must have; webui never sets deletionPolicy. Open non-blockers are in the design Review log

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: Some new or changed tests pass against the pre-change code: PVC sizing (line 209), Pod/Service ownership (line 220), invalid spec creates no PVCs (line 234), the Delete-policy entries (lines 375 and 445) and the added nil DeletionTimestamp asserts in koolna_controller_test.go; most are deliberate invariant guards, but the sizing test covers nothing this diff changes and can be dropped

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: No test sets an unknown non-empty deletionPolicy, so the fail-safe "any other value retains" (design item 5) is unguarded: a mutant using `!= Retain` to delete passes every current test and would delete data on a typo like "retain" (the CRD has no enum); add a Retain-deletion entry with such a value that verifies both legacy PVCs survive and lose their Koolna owner references

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: `createOwnershipKoolna` cleanup reimplements the `cleanupKoolna` closure (apps/koolna-operator/internal/controller/koolna_controller_test.go:52), which the design names for teardown, and discards every deletion and reconciliation error; lift `cleanupKoolna` to package level, call it from `DeferCleanup`, and surface unexpected cleanup failures

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: The Delete branch nests Get and Delete error handling, and with the PVC ownerRefs gone GC no longer backstops a PVC the cached `Get` has not seen yet (NotFound, finalizer removed, PVC leaks); calling `r.Delete` on a name/namespace-only PVC with `client.IgnoreNotFound` closes this and drops the nested if/else

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: No test covers the tolerated NotFound from `r.Delete` (a PVC disappearing between Get and Delete). Inject a NotFound response from Delete and assert successful finalizer removal and cleanup of the other PVC

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: Guardrails are now stale: line 11 still lists the PVC ownerRef problem as an open gap (PRD 00029), and line 16 says only the workspace PVC must survive under Retain, while the code and tests now keep the cache PVC too; the design review log asked to update these with this change

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: Starting the upgraded operator does not guarantee migration has finished. Foreground deletion can still destroy legacy PVCs. Tell users to verify both PVCs have no Koolna owner reference before deletion.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: PRD 00029 review cycle 1: one HIGH (upgrade note) and six agreed Medium/Low findings

**Choice**: Fix R1-R7 in rework; R4 replaces the design's Get-then-Delete with a direct Delete that ignores NotFound; the manifest check is deferred, single-voice Medium/Low rows are discarded

**Rationale**: All fixes are mechanical or additive; a direct Delete closes the stale-cache PVC leak two reviewers raised

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: No test guards the new delete-without-Get behavior: restoring Get-then-Delete passes every current test, including the new "already gone" table, so the stale-cache PVC leak can come back unnoticed; add a Delete-policy case whose interceptor returns NotFound from Get for the existing PVCs and assert that the API still receives their deletion

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-24T22:19:32Z

**Decision**: PRD 00029 review cycle 2: no Critical or High finding, one agreed Medium test gap, four single-voice rows

**Choice**: Converged; sweep R1 (stale-cache delete test), discard R2-R5 to the ledger

**Rationale**: Alice and Bob both showed that no test guards delete-without-Get; the rest are single-voice

### [deferred] 2026-12-24T22:19:32Z

**Decision**: Confirm generated manifest consistency by running `make manifests generate && git diff --exit-code HEAD -- config/rbac config/crd api` from the operator module.

**Choice**: deferred

**Rationale**: deferred by review-close
