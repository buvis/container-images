# Assumption ledger

## 1: Set TZ Europe/Prague on the exchanger deployment (PRD 00036)

- Tess: the next-run time is read from the scheduler's private `_scheduler.get_jobs()`; `next_run` is naive process-local time.
- Ivan: the exchanger image has timezone data for Europe/Prague (not checked in a built image).
