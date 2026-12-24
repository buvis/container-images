# Design: Make the CI Test summary gate fail-closed

## Architecture fit

CI layer only: `.github/workflows/test.yaml` (the merge gate) and the bats harness `tests/shell/`, which the workflow's `shell-tests` job already runs.

## Module placement

- Edit `.github/workflows/test.yaml`: the `test-success` job only. The `changes` job is not modified.
- New `tests/shell/ci_gate.bats`.
- `tests/shell/README.md`: add one entry if it lists the test files.
- No CHANGELOG entry: CI-only change.

## Interfaces & contracts

The `test-success` job, complete:

```yaml
  test-success:
    name: Test
    needs: [changes, hadolint, build-base, build-stack, shell-tests, koolna-operator-go]
    if: always()
    runs-on: ubuntu-24.04
    steps:
      # "skipped" passes: path filtering skips builds that have nothing to do.
      # "failure" and "cancelled" must block the merge. Every job belongs in
      # `needs` (tests/shell/ci_gate.bats enforces it), including `changes`:
      # if the filter breaks, the builds are only "skipped".
      - name: Fail on failed or cancelled jobs
        if: contains(needs.*.result, 'failure') || contains(needs.*.result, 'cancelled')
        run: exit 1
```

- `name: Test` is the branch-protection contract and does not change.
- `needs:` stays a single-line flow list; the test parses that form.

`tests/shell/ci_gate.bats` reads `.github/workflows/test.yaml` with `awk` only (no yq, no PyYAML) and has these tests:

1. `gate needs every other job`: the job ids under `jobs:` (lines matching two-space indent, `[A-Za-z0-9_-]+:`, nothing after), minus `test-success`, sorted, equal the sorted entries of `test-success`'s `needs:` line. The extracted job list must be non-empty and contain `changes`, so a broken parser cannot pass.
2. `gate fails on failure and cancelled`: the `test-success` block contains exactly the line `if: contains(needs.*.result, 'failure') || contains(needs.*.result, 'cancelled')` followed by `run: exit 1`.
3. `gate always runs under the required check name`: the block contains `name: Test` and `if: always()`.
4. `changes job cannot be skipped`: the `changes` job block (from `  changes:` to the next two-space job header) has no line starting with exactly four spaces followed by `if:` or `needs:`, and the block is non-empty. Without either key GitHub cannot report `changes` as `skipped`, so its only non-success results are `failure` and `cancelled`, both caught by the gate.

## Data flow

Each job reports a result (`success`, `failure`, `cancelled`, `skipped`). `test-success` runs regardless (`always()`), reads all of them through `needs.*.result`, and exits 1 on any `failure` or `cancelled`.

Matrix: all skipped with `changes` success -> pass; any build `failure` -> fail; `changes` `failure` or `cancelled` -> fail; `hadolint` failure (builds skipped) -> fail.

## Reuse inventory

- `tests/shell/*.bats` and the `shell-tests` job: existing harness, picks up a new `.bats` file with no workflow edit.
- `.github/yamllint.config.yaml` via pre-commit: existing lint for the workflow.
- Another gate helper: nothing found, greps tried: `needs\.|alls-green|result ==|actionlint|yamllint` in `.github`, `tests`, `.pre-commit-config.yaml`. `release.yaml` has per-job `!= 'failure'` build conditions, not a summary gate.

## Alternatives considered

1. **Aggregate `contains()` step plus a completeness test (chosen).** No new dependency. The test is the extra size: it is what makes "a new job gates merges" true, since GitHub offers no wildcard for `needs:`.
2. Smallest diff: add `changes` and swap the condition, no test. A job left out of `needs:` would again silently never gate.
3. `re-actors/alls-green`, SHA-pinned, with `jobs: ${{ toJSON(needs) }}` and an `allowed-skips` list. Allowlist semantics, but adds a third-party action and a second job list (`allowed-skips`), and still needs `needs:` completeness.

## Risks & edge cases

- A mistyped step expression would skip the step and pass the gate; test 2 pins the exact line.
- A cancelled superseded run (concurrency group) now reports "Test" as failed for that old commit. The newer run supplies the status that counts.
- `changes` has no `if:` or `needs:`, so it cannot be `skipped`. Test 4 enforces that, which satisfies "a non-success `changes` result fails the gate" without naming a job in the gate condition (PRD acceptance).
- Likely next changes: a new job (test 1 forces it into `needs:`); PRD 00040 extracting duplicated build blocks (reusable workflows still report through `needs`); a multi-line `needs:` list (test 1 fails loudly and needs a parser update).
- The `push` trigger's `paths:` excludes `.github/**`, so a workflow-only push to master does not run this; pull requests do. Out of scope.
- Real-run behaviour is confirmed only by the next CI run.

## Test strategy outline

Write `ci_gate.bats` first and watch tests 1 and 2 fail against the current workflow, then edit the workflow. Run `bats tests/shell/` and yamllint on the workflow.

## Review log

- non-blocker (d1): a `skipped` `changes` would pass; raised as a blocker by d2, closed by test 4.
- non-blocker (d1): test 1 misses job headers with comments, quotes or trailing space; treat every two-space non-comment line as a header and fail on a non-strict one.
- non-blocker (d1): `ci_gate.bats` gates only while `shell-tests` stays in `needs`.
- non-blocker (d1): `changes` succeeding with wrong output still passes (known residual).
- non-blocker (d1): CLAUDE.md marks this gap open (`PRD 00030`); update that line when shipping.
- question (d1): test 3 should match full lines, not substrings.
- dispatch 1 (claude): cardinal-sin 0, blocker 0, non-blocker 5, question 1
- non-blocker (d2): `continue-on-error: true` on the gate job or step would defeat it while the asserted lines survive.
- non-blocker (d2): negative cases are not observable in an ordinary CI run; static tests check config text only.
- dispatch 2 (codex): cardinal-sin 0, blocker 1, non-blocker 2, question 0
- non-blocker (d3): test 4 misses quoted keys (`"if":`).
- non-blocker (d3): a superseded run can be cancelled before `test-success` starts, so it need not report a failed Test.
- question (d3): harness and lint compatibility not verified by the reviewer (files not inlined).
- note (d2): codex could not read files under the nested sandbox; d2 and d3 ran with files inlined in the prompt.
- dispatch 3 (codex): cardinal-sin 0, blocker 0, non-blocker 2, question 1
