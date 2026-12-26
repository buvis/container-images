# Decision Audit Log: 00044-packaging-hygiene-and-reproducibility-v1

PRD: `00044-packaging-hygiene-and-reproducibility-v1.md`
Started: 2026-12-26T02:21:52Z
Completed: 2026-12-26T02:21:52Z
Autonomous: 6  |  Deferred: 0  |  Doubts: 0

### [autonomous] 2026-12-26T02:21:52Z

**Decision**: 00044 design choices, and seven version scrapers broken by PRD 00042 commit a6548389

**Choice**: digest in a separate DIGEST file passed as a build arg; scrapers fixed in 7783ffbf before work_start_sha

**Rationale**: VERSION names the image tag; broken scrapers would stop every version bump

### [autonomous] 2026-12-26T02:21:52Z

**Decision**: Bug fixes ship without a regression test: no test fails if `exec` is dropped from the mopidy or vifm entrypoint, or if the vifm `&&` is lost again (only kube-exec has one); add shell-contract bats asserts as tests/shell/kube_exec.bats:164 does

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T02:21:52Z

**Decision**: The new debian-slim edge has no test; a bats check that the dep-map children equal the apps whose FROM is ghcr.io/buvis/debian-slim would catch a missing or stale consumer. No regression test protects the actual Debian digest or Dockerfile reference either

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T02:21:52Z

**Decision**: `write_kubernetes_stubs` is 71 lines (over the 50-line limit), almost all inline Python in heredocs; move the stub `kubernetes` package to fixture files under tests/shell/ and point PYTHONPATH at it

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T02:21:52Z

**Decision**: R6, R12, R14: validate-version.sh is mode 644, 13 validate_version.bats tests fail

**Choice**: discarded for PRD 00044 (review cycle 1)

**Rationale**: commit 7ba4c0e9 of held PRD 00042 added it before work_start_sha; already in the batch deferred JSON, warrant 5a328b183c80a9fec4402f1caaac87e6 pending

### [autonomous] 2026-12-26T02:21:52Z

**Decision**: R1: SIGTERM during the pod-exec websocket connect exits 1, not 143

**Choice**: kept the sys.exit(143) handler (review cycle 1)

**Rationale**: the PRD prescribes this exact handler, the script still stops, and os._exit would drop buffered output
