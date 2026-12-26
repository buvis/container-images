# Decision Audit Log: 00060-koolna-report-a-refused-edit-without-losing-the-pod-v1

PRD: `00060-koolna-report-a-refused-edit-without-losing-the-pod-v1.md`
Started: 2026-12-26T20:51:01Z
Completed: 2026-12-26T20:51:01Z
Autonomous: 9  |  Deferred: 1  |  Doubts: 0

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: 00060 design: codex blocker, suspend deletes all labelled pods

**Choice**: rejected; design keeps the pod by returning it with the refusal

**Rationale**: same suspend loop on master, outside PRD scope; upheld by the verification pass

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: `Reconcile` now has three copies of the "unable to reconcile pod" log call, with nested checks. Log once right after `reconcilePod` (`if err != nil { log.Error(...); if pod == nil { return ctrl.Result{}, err } }`). On `svcErr`, log it and set `pod, err = nil, svcErr`, then use one `if err != nil { return ctrl.Result{}, err }`. Log order and behaviour stay the same

**Choice**: fix in rework (review cycle 1)

**Rationale**: two reviewers; behavior-preserving, in the code of this PRD

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: The new Go test is hard to read: parallel `want` and `phase` maps, an inline map lookup for the IP, lines over 200 characters and a clock-derived message suffix. One table of `{name, phase, ip, lastError}` structs with fixed strings would test the same thing

**Choice**: fix in rework (review cycle 1)

**Rationale**: two reviewers; the test keeps its cases, only the layout changes

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: `lastError` can expose rejected `dotfilesRepo` values, including embedded credentials, through both API responses. Remove the raw URL from validation errors and test that rejected credentials remain absent.

**Choice**: fix in rework (review cycle 1)

**Rationale**: verified: this PRD sends lastError to the webui, and validateSpec quotes the rejected dotfilesRepo

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: `Reconcile` now has three copies of the "unable to reconcile pod" log call, with nested checks. Log once right after `reconcilePod` (`if err != nil { log.Error(...); if pod == nil { return ctrl.Result{}, err } }`). On `svcErr`, log it and set `pod, err = nil, svcErr`, then use one `if err != nil { return ctrl.Result{}, err }`. Log order and behaviour stay the same

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: The new Go test is hard to read: parallel `want` and `phase` maps, an inline map lookup for the IP, lines over 200 characters and a clock-derived message suffix. One table of `{name, phase, ip, lastError}` structs with fixed strings would test the same thing

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: `lastError` can expose rejected `dotfilesRepo` values, including embedded credentials, through both API responses. Remove the raw URL from validation errors and test that rejected credentials remain absent.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: The credential regression test claims that appending ` $(id)` makes the URL unparsable. Go accepts these characters in a URL path. Use an invalid percent escape such as `%zz` to exercise the intended malformed URL case.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-26T20:51:01Z

**Decision**: The credential regression test case for a value that does not parse as a URL uses a suffix that does parse (koolna_controller_test.go:1366)

**Choice**: fix in the tail sweep (review cycle 2)

**Rationale**: two reviewers; test-only, the shipped fix is not affected

### [deferred] 2026-12-26T20:51:01Z

**Decision**: No frontend regression test covers the new error display or shell availability. Render a Running fixture with `lastError` and assert both views show literal error text and enable Open shell.

**Choice**: deferred

**Rationale**: needs a new component-test dependency (jsdom and a render library); the PRD accepts build, lint and rg for the list. The new text was also not checked in a browser
