# Assumption ledger

## 1: Add koolna-markers.env to both images (PRD 00037)

- Tess: the six assignments appear in the listed order; extra comment lines are allowed. A trailing comment that names a marker path now fails the literal case.
- Ivan: one env-file copy in `setup()` of bootstrap.bats replaces a copy in each of the three `run.sh` cases. No CHANGELOG entry: no behavior change.
