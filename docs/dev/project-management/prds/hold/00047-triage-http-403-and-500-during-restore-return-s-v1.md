---
catchup: skip
design: skip
ledger: deferred/202612242238-deferred.json
ledger_key: 5e2698aa5111
source_prd: 00032-koolna-bootstrap-silent-failure-resilience-v1.md
severity: 🟠
---

# Triage: HTTP 403 and 500 during restore return success because bare `return` inherits...

## Problem

Deferred finding with no PRD owner when this stub was minted: batch `202612242238`, ledger `deferred/202612242238-deferred.json`, type `deferred_decision`, cycle `1`, op_id `b36d2c437a2e-dd0`, raised against `00032-koolna-bootstrap-silent-failure-resilience-v1.md`.

Issue: HTTP 403 and 500 during restore return success because bare `return` inherits the preceding echo's status. Pre-bootstrap therefore continues without credentials. Return 1 for unexpected HTTP responses and correct the new test that requires success.

## Solution

Attended triage. A human promotes this finding into a backlog PRD through normal PRD authoring and review, or closes it. Autopilot never drains `docs/dev/project-management/prds/hold/`, and this stub is never auto-promoted.

## Requirements

### Must have
- A triage decision for ledger key `5e2698aa5111`: a backlog PRD, or closed.

### Nice to have
- None until triage.

## Implementation

### Module: triage
- **Location**: `docs/dev/project-management/prds/hold/`
- **Responsibility**: hold ledger key `5e2698aa5111` from `00032-koolna-bootstrap-silent-failure-resilience-v1.md` until a human triages it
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
