# Make the CI Test summary gate fail-closed

## Problem

The `test.yaml` workflow ends with a `test-success` job named "Test" that branch protection requires as the single merge gate. Its check (`.github/workflows/test.yaml:279-289`) is:

```
needs: [hadolint, build-base, build-stack, shell-tests, koolna-operator-go]
run: if [[ "${{ needs.hadolint.result }}" == "failure" || ... == "failure" ]]; then exit 1; fi
```

This is fail-open in three ways:
1. It only treats `result == "failure"` as bad. A **skipped** job (`build-base` when the `changes` paths-filter reports no changes, or any job skipped because an upstream `needs` was skipped) reads as success. So does a **cancelled** job.
2. The `changes` paths-filter job is **not in `needs`**. Its jq/regex logic has broken twice before (commits 95756f3, 040ab1c). If it errors, every downstream build is skipped, the gate goes green, and Renovate automerges code that was never built or tested.
3. The job list is hand-maintained in two places (the `needs:` array and the `if:` condition). Adding a new job class (as happened with `koolna-operator-go`) requires editing both or the new job silently never gates merges.

Renovate is configured to automerge on this single "Test" context, so a fail-open gate means untested changes reach master.

## Solution

Replace the hand-listed per-job `== "failure"` condition with a wildcard check over the `needs` context that fails on **any** non-success result (`failure` or `cancelled`), and add the `changes` filter job to `needs`. Use GitHub's `needs.*.result` aggregate (or the `re-actors/alls-green` action) so a newly added job is covered automatically. Skipped is acceptable **only** for jobs legitimately gated by paths-filter — but a skipped `changes` job (the filter itself failing) must fail the gate, which adding it to `needs` and checking for non-success achieves.

## Requirements

### Must have
- The `test-success` gate fails if any job in `needs` has result `failure` or `cancelled`.
- The `changes` (paths-filter) job is in `needs` and a non-success `changes` result fails the gate.
- Adding a future job to the workflow does not require editing a second hand-maintained condition list to have it gate merges (use `needs.*.result` aggregate or `alls-green` with `jobs: ${{ toJSON(needs) }}`).
- Legitimately-skipped build jobs (no matching path changes) still allow the gate to pass — i.e. `skipped` is not treated as failure, but `failure`/`cancelled` are.

### Nice to have
- A short comment in `test.yaml` explaining why `skipped` is allowed but `failure`/`cancelled` are not, so the next editor doesn't "simplify" it back.

## Implementation

### Module: test workflow gate
- **Location**: `.github/workflows/test.yaml` (the `changes` job and the `test-success` job at `:277-287`)
- **Responsibility**: Aggregate all job results into one fail-closed merge gate.
- **Exports**: the required status check named "Test" (branch-protection contract — the job's `name: Test` must not change).

### Dependencies
- test workflow gate: No dependencies (foundation). Pure workflow edit; no other file depends on the internal condition.

## Tasks

### Phase 0: Foundation
- [ ] Add `changes` to the `test-success` `needs:` list - Acceptance: `needs:` includes `changes` alongside the five existing jobs.
- [ ] Replace the `if [[ ... == "failure" ]]` block with an aggregate check that fails on any `failure` or `cancelled` across `needs.*.result` (e.g. `contains(needs.*.result, 'failure') || contains(needs.*.result, 'cancelled')`), or swap in `re-actors/alls-green@<pinned-sha>` with `jobs: ${{ toJSON(needs) }}` - Acceptance: the gate no longer names individual jobs in its pass/fail logic.

### Phase 1: Core
- [ ] Keep the job `name: Test` unchanged so branch protection's required check still matches - Acceptance: `grep -n 'name: Test' .github/workflows/test.yaml` still present on `test-success`.
- [ ] Add the explanatory comment about skipped-vs-failure/cancelled - Acceptance: comment present above the check step.
- [ ] Sanity-check the gate logic against the matrix (all-skipped→pass; one build failure→fail; `changes` cancelled→fail) - Acceptance: yamllint passes and `grep` confirms the gate step contains no per-job `== "failure"` literals and that `changes` is in `needs`; behavioral confirmation is deferred to the next real CI run (noted in the PR).

## Success Criteria

- A run where the `changes` job fails causes the "Test" gate to fail (was: pass).
- A run where a build job is cancelled causes the gate to fail (was: pass).
- A no-op PR touching only docs still passes (skipped builds do not fail the gate).
- No branch-protection reconfiguration is needed (the required check name "Test" is unchanged).
