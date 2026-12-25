---
catchup: skip
design: skip
ledger: deferred/202612242238-deferred.json
ledger_key: 36b86b1c7968
source_prd: 00037-koolna-marker-contract-single-source-v1.md
severity: high
---

# Triage: The clone.sh delivery test still hardcodes the installed script name bootstra...

## Problem

Deferred finding with no PRD owner when this stub was minted: batch `202612242238`, ledger `deferred/202612242238-deferred.json`, type `cap-overflow`, cycle `2`, consensus `2/3`, raised against `00037-koolna-marker-contract-single-source-v1.md`.

Issue: The clone.sh delivery test still hardcodes the installed script name bootstrap.sh (the BOOTSTRAP_SH marker) in the cp-order stub and two assertions (tests/shell/markers_contract.bats:103, :114, :115). A coordinated rename of BOOTSTRAP_SH in both env files and markers.go fails the case both images ship and load the env file, against PRD success criterion 1. Fix: read the name from the BOOTSTRAP_SH= line of the env file, assert it is not empty, and use it on those three lines. A rename of the other four markers passes.

## Solution

Attended triage. A human promotes this finding into a backlog PRD through normal PRD authoring and review, or closes it. Autopilot never drains `docs/dev/project-management/prds/hold/`, and this stub is never auto-promoted.

## Requirements

### Must have
- A triage decision for ledger key `36b86b1c7968`: a backlog PRD, or closed.

### Nice to have
- None until triage.

## Implementation

### Module: triage
- **Location**: `docs/dev/project-management/prds/hold/`
- **Responsibility**: hold ledger key `36b86b1c7968` from `00037-koolna-marker-contract-single-source-v1.md` until a human triages it
- **Exports**: none

### Dependencies
- triage: No dependencies (foundation)

## Tasks

### Phase 0: Foundation
- [ ] triage: promote to backlog or close - Acceptance: this file is no longer under docs/dev/project-management/prds/hold/

### Phase 1: Core
No implementation tasks until attended triage.

## Success Criteria

- This file is no longer under `docs/dev/project-management/prds/hold/`.
