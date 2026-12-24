# Assumption ledger

## 00030-ci-fail-closed-test-gate-v1 (task 1)

- Tess: test 2 also rejects any `needs.<job>.` reference in the `test-success` block.
- Tess: the `changes` block is non-empty when it has at least one line besides its header.
- Tess: the `jobs:` section ends at the next unindented non-comment line.
- Tess: a two-space comment line does not end a job block.
- Tess: `needs:` entries are unquoted; duplicate entries fail test 1.
- Ivan: the README row reads `fail-closed "Test" gate in .github/workflows/test.yaml`.
