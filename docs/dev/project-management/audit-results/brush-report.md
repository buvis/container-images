# Brush report - container-images

- generated: 2026-12-11 (updated after follow-ups) | mode: full | HEAD: 3787bd57 | branch: master | unpushed: 0
- phases: catchup OK (light) | git-hygiene OK | assess SKIPPED | backlog SKIPPED (fresh) | agents-md SKIPPED (fresh)

## 1. Done automatically (all reversible)

| action | detail | undo |
|---|---|---|
| fetch | `git fetch --prune`; master fast-forwarded to `origin/master` | refetch |
| branch-delete | `feature/relocate-working-docs` was `ff3852a8` (PR #692 MERGED, head sha matches) | `git branch feature/relocate-working-docs ff3852a8` |
| maintenance | `git maintenance run --auto` | none needed |
| purge-devtmp | `docs/dev/tmp/` is empty, nothing to purge | n/a |

Earlier in this session (user-approved, not brush): local `master` reset to `origin/master` (dropped `54257a46`, superseded by #692); `fix/unjam-renovate-pipeline` deleted locally and on the remote (PR #540 merged).

No untracked junk, no dirty tracked files, no stashes, no worktrees, no `.gitignore` gaps, no tracked junk, no oversized objects (pack 8.26 MiB).

## 2. Decisions

- Done 2026-12-11: `git config fetch.prune true` (BR-2).
- Blocked: `git maintenance start` (BR-1) fails in the agent sandbox (cannot write `~/Library/LaunchAgents`). Run it outside the sandbox, or skip it.

## 3. Follow-ups worked in the same session

- Remote branches: deleted 34 whose last PR was merged and whose tip equals the PR head sha (recoverable via `refs/pull/<n>/head`). Kept open-PR branches and Renovate's reused branches (`renovate/all-non-major-dependencies`, `lock-file-maintenance`, `patch-*`).
- Dependabot: merged #687, #681, #676, #673, #672 (green, patch/minor, webui lockfiles).
- clara test tooling: #583, #599, #638 conflict on `pnpm-lock.yaml`; combined as #693 (auto-merge on). Local run: vitest 160/160, `pnpm build` ok. The three source PRs get closed by Renovate once #693 lands.
- #586 (TypeScript 7 hold note) conflicted with #692; resolved and set to auto-merge.
- #669 root cause posted: Renovate's npm run refuses the `@tailwindcss/oxide-wasm32-wasi` remote tarball (`EALLOWREMOTE`), so lockfiles for exchanger and koolna-webui stay stale. This also explains red #516 and #580.

## 3b. Still open

- #631 postgres 19: NOT merged. Major database bump on `apps/clara/docker-compose*.yml` with a `pgdata` volume; needs a dump/restore or pg_upgrade plan.
- #582 ubuntu 26: NOT merged. CI skipped the image builds, so the runner change is unverified.
- #580 TypeScript 7 and #516 all-non-major: red, blocked by #669 and the TS7 hold.
- #669: pick option 1, 2 or 3 from the issue comment.
- Project capsule is stale (see below).

## 4. Phase digests

- catchup: `meta/project-capsule.md` last generated 2026-05-06 (refreshed 2026-07-13). It is stale by five months. A refresh was not run in this pass.
- assess-evolution: SKIPPED. `evolution-assessment-2026-07-09.md` is 5 months old, but all 16 PRDs it produced (00029-00044) are still undrained, so a new run would restate the same findings and risk duplicate PRDs. Re-run after the backlog moves.
- backlog: SKIPPED. `backlog-review-2026-12-10.md` (updated 2026-12-11) gives verdict GO with 0 Blocking; no PRD changed since (all files date from #692, content unchanged). 15 PRDs in `backlog/` (00029-00030, 00032-00044), 00031 in `done/`.
- agents-md: SKIPPED. `CLAUDE.md` was edited in #692 today and points at the new paths.

## 5. Failures and skips

- Skipped phases 3-5 as above, each with a reason. No phase failed.
- This report is uncommitted on master (brush never pushes; committing would leave an unpushed commit on master). Commit it on a feature branch when convenient.
