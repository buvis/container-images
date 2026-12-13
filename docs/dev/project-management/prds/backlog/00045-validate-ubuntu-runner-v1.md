---
design: skip
default_model: sonnet
model_tier_rationale: Verify the tested revisions and hosted job evidence before reporting compatibility.
---

# Validate the Ubuntu 26.04 runner for image builds

## Problem

Renovate PR #582 changes GitHub Actions runners from Ubuntu 24.04 to 26.04 in three workflows. At revision 3284fb4d the Test check passed, but CI skipped the image builds. A rerun with the same changed paths would skip them again.

## Solution

Use a separate draft PR to run the existing image jobs on the candidate runner. A temporary README change under koolna-base selects that image and its four dependent images. Keep the validation PR as the record of the result. Scope covers the image build and GOSS test jobs. Release publication, scheduled version updates, runner adoption and the TypeScript hold are outside scope.

## Requirements

### Must have

#### Feature: Exercise the candidate runner

- **Description**: Test the actual runner-label change against current build inputs.
- **Inputs**: The candidate diff, master revision and image dependency map.
- **Outputs**: A Test run linked to the validation PR and identified by commit.
- **Behavior**: Use the existing pull-request workflow. Keep its build inputs, tests and image publication settings intact.

#### Feature: Record the compatibility verdict

- **Description**: Report the evidence for each selected image.
- **Inputs**: Runner labels, matrix job results, step results and the run URL.
- **Outputs**: A dated verdict in the validation PR body with source revisions and job links.
- **Behavior**: A missing, skipped or cancelled job is inconclusive. Record the first failing step and error for a failed job. Attribute failure to the runner only with a passing 24.04 control using the same build inputs.

### Nice to have

None.

## Implementation

### Repository Structure

```text
.github/workflows/test.yaml                 Candidate runner and existing image jobs
.github/workflows/release.yaml              Candidate runner diff only
.github/workflows/get-latest-versions.yaml  Candidate runner diff only
.github/dep-map.json                        Existing stack membership
base/koolna-base/README.md                  Temporary path-filter trigger
```

### Module: Candidate validation

- **Maps to capability**: Verify the hosted image builds.
- **Responsibility**: Run the existing tests and retain the evidence in the draft PR.
- **Exports**: GitHub Actions job results and an image-build compatibility verdict.

### Dependencies

- Foundation: inspect #582 and master.
- Core: use the verified candidate and dependency map to run the image jobs.
- Integration: use the hosted job results to record the verdict.

## Tasks

### Phase 0: Foundation

- [ ] Inspect #582 with `gh pr view 582` and `gh pr diff 582`. Record the current head and base SHAs. Verify the PR is open, still changes only runner labels in the three workflows listed above, and still lacks equivalent hosted build evidence. If the premise changed, skip the obsolete test and record why.
- [ ] Check the path filter, dependency map and GOSS files on that base. Verify a change under koolna-base selects koolna-base, koolna-dev, koolna-node, koolna-python and koolna-rust. Report a changed premise before opening a validation PR.

### Phase 1: Core

- [ ] After Phase 0, apply the candidate runner-label changes to a feature branch from the recorded master revision. Add a temporary comment to the base README. Verify the runner changes match #582 and the README is the only other changed file. Open a separate draft PR targeting master.
- [ ] Inspect the hosted Test run for that PR head with the Actions jobs API. Require the ubuntu-26.04 label, successful Build and Run GOSS tests steps for every selected image, and a passing Test summary. Inspect the base and stack job instances individually.
- [ ] Record the outcome and run links in the validation PR. If build inputs or the candidate labels changed during the run, mark the evidence stale. Close the validation PR without merging and remove its branch. Leave #580 and #582 untouched.

## Success Criteria

- A reader can identify the runner, tested revisions, results for each image, and verdict from the validation PR.
- Only a successful run of all named image jobs qualifies the runner for these builds.
- Validation publishes no images and changes no files on master.
