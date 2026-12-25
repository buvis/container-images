---
catchup: skip
design: skip
ledger: deferred/202612242238-deferred.json
ledger_key: 7543c8569141
source_prd: 00036-exchanger-backfill-timezone-and-backups-v1.md
severity: high
---

# Triage: `populate_symbols` can delete data. A non-200 FCS reply gives a short or empt...

## Problem

Deferred finding with no PRD owner when this stub was minted: batch `202612242238`, ledger `deferred/202612242238-deferred.json`, type `deferred_decision`, cycle `1`, raised against `00036-exchanger-backfill-timezone-and-backups-v1.md`.

Issue: `populate_symbols` can delete data. A non-200 FCS reply gives a short or empty symbol list, and the database then deletes every missing symbol with its rates and favorites. The scheduled symbol refresh takes the same path, and the README exposure steps leave this route open. Reported as medium; raised to high in consolidation after the code was read.

## Solution

Attended triage. A human promotes this finding into a backlog PRD through normal PRD authoring and review, or closes it. Autopilot never drains `docs/dev/project-management/prds/hold/`, and this stub is never auto-promoted.

## Requirements

### Must have
- A triage decision for ledger key `7543c8569141`: a backlog PRD, or closed.

### Nice to have
- None until triage.

## Implementation

### Module: triage
- **Location**: `docs/dev/project-management/prds/hold/`
- **Responsibility**: hold ledger key `7543c8569141` from `00036-exchanger-backfill-timezone-and-backups-v1.md` until a human triages it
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
