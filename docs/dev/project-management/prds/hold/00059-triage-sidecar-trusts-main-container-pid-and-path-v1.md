---
catchup: skip
design: skip
source_prd: 00033-koolna-sidecar-self-healing-v1.md
severity: 🟡
---

# Triage: the sidecar trusts the PID file and PATH of the main container

## Problem

Finding R2 of `reviews/00033-koolna-sidecar-self-healing-v1-review-01.md` (one reviewer, from reading the code, not reproduced).

uid 1000 in the main container can write `/cache/.koolna/pid`. The session-manager sidecar accepts any live numeric PID from it and exports that process's PATH (`apps/koolna-session-manager/entrypoint.sh:31-33`), which can point into `/workspace`. It then runs `nsenter` as root with SYS_ADMIN. Code in the main container can so reach root in the sidecar. The PID and PATH trust looks older than PRD 00033; its liveness probe adds a way to restart the sidecar on demand.

## Solution

Attended triage. A human promotes this finding into a backlog PRD, or closes it. Autopilot never drains `docs/dev/project-management/prds/hold/`.

## Tasks

- [ ] triage: promote to backlog or close - Acceptance: this file is no longer under `docs/dev/project-management/prds/hold/`
