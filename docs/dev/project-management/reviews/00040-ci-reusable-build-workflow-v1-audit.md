# Decision Audit Log: 00040-ci-reusable-build-workflow-v1

PRD: `00040-ci-reusable-build-workflow-v1.md`
Started: 2026-12-25T23:50:09Z
Completed: 2026-12-25T23:50:09Z
Autonomous: 4  |  Deferred: 0  |  Doubts: 0

### [autonomous] 2026-12-25T23:50:09Z

**Decision**: design for 00040

**Choice**: composite action build-image per PRD; 2 review dispatches

**Rationale**: no cardinal sins or blockers; test-quality non-blockers in the design Review log

### [autonomous] 2026-12-25T23:50:09Z

**Decision**: No test pins the final Build step's push-mode expressions (`push`, `platforms`, the four tags, `cache-from`/`cache-to`, the mise `secrets`) or the release callers' `docker-user`, `docker-pass`, `ghcr-token` and `cache-registry` inputs, and the release path first runs on the merge to `master`; add parity assertions for them

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T23:50:09Z

**Decision**: Cycle 1 finding R1: no test pins the push-mode expressions of the final build or the release caller secrets

**Choice**: Queued as tail sweep task 5

**Rationale**: Raised by two reviewers; the release path first runs on the merge to master, so a static check is the only one before that

### [autonomous] 2026-12-25T23:50:09Z

**Decision**: Cycle 1 findings R2 (shared job_block helper), R3 (sha256sum portability of the test), R4 (one awk program), R5 (CI runtime parity)

**Choice**: Discarded, recorded in the ledger

**Rationale**: Each was raised by one reviewer; the PRD defers the R5 check to the first CI run that builds an image
