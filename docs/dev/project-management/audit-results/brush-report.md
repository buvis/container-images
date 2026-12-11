# Brush report - container-images

- generated: 2026-07-14 09:40 | mode: full | HEAD: 54257a46aaaa | branch: master | unpushed: 1
- phases: catchup OK | git-hygiene OK | assess SKIPPED (fresh) | backlog SKIPPED (fresh) | agents-md SKIPPED (fresh) | atlas OK

## 1. Done automatically (all reversible)

| action | detail | undo |
|---|---|---|
| fetch | `git fetch --prune` | refetch |
| branch-delete | `fix/koolna-dev-drop-prebaked-claude` was `7e74be6` (upstream gone, PR #517 MERGED 2026-05-10) | `git branch fix/koolna-dev-drop-prebaked-claude 7e74be6` |
| maintenance | `git maintenance run --auto` | none needed |
| purge-devlocal | dry-run + apply: 0 trash, 0 flags, 0 unclassified | n/a |
| atlas | `/survey` built the Cartographer atlas (12083 bytes) | re-run `/survey --refresh` |

No untracked junk, no dirty tracked files, no stashes, no worktrees, no
`.gitignore` gaps, no tracked junk, no oversized objects (pack 6.31 MiB).

## 2. Decisions - mark [x] to approve, then run /brush apply

- [ ] BR-1 (config) - `git maintenance` is not registered; a background schedule keeps the repo packed without manual runs - cmd: `git maintenance start`
- [ ] BR-2 (config) - `fetch.prune` is unset; stale remote-tracking refs accumulate between brushes - cmd: `git config fetch.prune true`

Unchecked = skipped. Apply re-verifies sha/path first; stale items are skipped and noted.

## 3. Manual only - never executed by apply

- MANUAL BR-3 (dep-prs) 10 open Renovate PRs, oldest #502 (2026-06). CI is **red** on at least `renovate/all-non-major-dependencies` (#516) and `renovate/lock-file-maintenance` (#536), so automerge cannot drain the queue. This is exactly the jam PRD `00031-ci-unjam-renovate-pipeline-v1.md` describes. You run: the `git-ferry:review-deps-prs` skill, or drain via PRD 00031.
- MANUAL BR-4 (dep-prs) PR #532 (`renovate/major-xterm-monorepo`) must **not** be merged: xterm v6 addons are beta-only, CI compiles but the terminal breaks at runtime (project memory + CLAUDE.md). Close it or leave it parked deliberately.
- MANUAL BR-5 (push) 1 unpushed commit on master (`54257a4 docs: point assessment and roadmap at dev/local/audit-results`). Brush never pushes. You run: `git push origin master`.

## 4. Phase digests

- catchup: capsule at `dev/local/project-capsule.md` (refreshed 2026-07-13, still accurate; not rewritten). 10 open Renovate PRs and 1 open issue (#424, koolna-dev bootstrap time). CI red on the Renovate branches, green on master's latest run.
- assess-evolution: SKIPPED. `dev/local/audit-results/evolution-assessment-2026-07-09.md` is 5 days old and its entire PRD batch (00029-00044) is still undrained in `backlog/`. Re-running would regenerate the same findings and risk minting duplicate PRDs. Re-run once the backlog moves.
- backlog: SKIPPED. `dev/local/audit-results/backlog-review-2026-07-09.md` covers all 16 backlog PRDs; none have changed since (all mtimes 2026-07-09).
- agents-md: SKIPPED. Root `CLAUDE.md` was authored 2026-07-13 (commit `1b0df9a`) from that same assessment. Nothing has drifted in one day.
- atlas: surveyed clean, 12083 bytes, no degraded/truncated warning.

## 5. Failures and skips

- Phases 3, 4, and 5 were skipped deliberately (reasons above), not by failure. Everything else in sections 1-4 ran and is reported.

## 6. How to continue

1. Review section 2 and mark `[x]` on lines you approve (edit this file directly).
2. Resume in this repo with: `/brush apply` (headless: `claude -p "/brush apply"`).
3. Section 3 items are yours to run by hand if wanted.
4. Nothing checked and section 3 empty: done, no action needed.
