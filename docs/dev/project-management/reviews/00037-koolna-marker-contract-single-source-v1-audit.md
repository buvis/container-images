# Decision Audit Log: 00037-koolna-marker-contract-single-source-v1

PRD: `00037-koolna-marker-contract-single-source-v1.md`
Started: 2026-12-25T22:07:12Z
Completed: 2026-12-25T22:07:12Z
Autonomous: 6  |  Deferred: 2  |  Doubts: 0

### [autonomous] 2026-12-25T22:07:12Z

**Decision**: PRD 00037 design approach and review findings

**Choice**: one env file per image (byte-identical, test-bound) plus Go leaf package markers; clone.sh and entrypoint.sh unset KOOLNA_DIR

**Rationale**: production paths stay fixed; 3 review dispatches, 0 open blockers, non-blockers in the design Review log

### [autonomous] 2026-12-25T22:07:12Z

**Decision**: The GitConfig binding loop checks only clone.sh and entrypoint.sh, but apps/koolna-git-clone/bootstrap.sh:19 also derives `"$KOOLNA_DIR/.gitconfig"` and overrides the pod's GIT_CONFIG_GLOBAL. A suffix rename that misses bootstrap.sh passes this case while the main container reads the old file. Add `"$git_clone/bootstrap.sh"` to the loop.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T22:07:12Z

**Decision**: The "copies are identical" case also hardcodes all six assignments, including `/cache/.koolna`, so renaming a marker now needs a third edit in the test. This breaks PRD success criterion 1, and the design review log explicitly rejected asserting the v1 names independently. Delete the `expected` block and its comparison (tests/shell/markers_contract.bats:157-169) and keep the `cmp` and the README-pointer check. The same holds for the other copies of these names in this file: derive the install path in `assert_clone_installs_env_and_bootstrap` and the patterns of the literal scan from the env file, so that a coordinated rename needs no edit of the test.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T22:07:12Z

**Decision**: The PRD requires this README to state accurately what runs in CI, but the Layout table still omits `renovate.bats` and `koolna_attach.bats`, which `bats tests/shell/` runs. The omission predates this diff. Add the two rows.

**Choice**: auto-fixed

**Rationale**: fixed by review-close

### [autonomous] 2026-12-25T22:07:12Z

**Decision**: Review cycle 1: R1 GitConfig check omits bootstrap.sh, R2 contract test hardcodes the marker names, R3 test README omits two bats files

**Choice**: fix in one rework pass; R10 deferred, 10 single-voice rows discarded

**Rationale**: R1 to R3 have two or more voices and are test and docs edits only; R2 breaks PRD success criterion 1

### [autonomous] 2026-12-25T22:07:12Z

**Decision**: Cycle 2 review rows R2-R7: six single-reviewer medium and low findings (scan escaping, cleanup containment, duplicate README-pointer check, README layout row, path comments, scope of the image case)

**Choice**: discarded

**Rationale**: single-voice; each is in the ledger with its text

### [deferred] 2026-12-25T22:07:12Z

**Decision**: The marker-protocol guardrail is now stale: it says names and paths are duplicated across the images and operator tests and that single-sourcing is still pending in PRD 00037. Point it at the two env files, markers.go and the README protocol section.

**Choice**: deferred

**Rationale**: deferred by review-close

### [deferred] 2026-12-25T22:07:12Z

**Decision**: The clone.sh delivery test still hardcodes the installed script name bootstrap.sh (the BOOTSTRAP_SH marker) in the cp-order stub and two assertions (tests/shell/markers_contract.bats:103, :114, :115). A coordinated rename of BOOTSTRAP_SH in both env files and markers.go fails the case both images ship and load the env file, against PRD success criterion 1. Fix: read the name from the BOOTSTRAP_SH= line of the env file, assert it is not empty, and use it on those three lines. A rename of the other four markers passes.

**Choice**: deferred

**Rationale**: rework cap reached with this finding unresolved
