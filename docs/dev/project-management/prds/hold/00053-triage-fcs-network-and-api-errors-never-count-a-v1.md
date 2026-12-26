---
catchup: skip
design: skip
ledger: deferred/202612242238-deferred.json
ledger_key: d63d1e094185
source_prd: 00036-exchanger-backfill-timezone-and-backups-v1.md
severity: high
---

# Triage: FCS network and API errors never count as failures. The client returns a code...

## Problem

Deferred finding with no PRD owner when this stub was minted: batch `202612242238`, ledger `deferred/202612242238-deferred.json`, type `deferred_decision`, cycle `1`, raised against `00036-exchanger-backfill-timezone-and-backups-v1.md`.

Issue: FCS network and API errors never count as failures. The client returns a code-0 dict on a request error and `_fetch_symbol_history` just breaks, so `failures` stays empty. An FCS outage clears the checkpoint, marks the provider done and schedules no retry.

## Solution

Attended triage. A human promotes this finding into a backlog PRD through normal PRD authoring and review, or closes it. Autopilot never drains `docs/dev/project-management/prds/hold/`, and this stub is never auto-promoted.

## Requirements

### Must have
- A triage decision for ledger key `d63d1e094185`: a backlog PRD, or closed.

### Nice to have
- None until triage.

## Implementation

### Module: triage
- **Location**: `docs/dev/project-management/prds/hold/`
- **Responsibility**: hold ledger key `d63d1e094185` from `00036-exchanger-backfill-timezone-and-backups-v1.md` until a human triages it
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
