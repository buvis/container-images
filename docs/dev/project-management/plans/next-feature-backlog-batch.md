# Plan: backlog batch on `feature/backlog-batch`

Scope: close PRD 00045, run the 15 backlog PRDs with verdict GO in `audit-results/backlog-review-2026-12-10.md` (00029, 00030, 00032 to 00044) in this branch with the autopilot loop, and land the result on `master` through pull requests (the user started the loop 2026-12-24).

Notes (plain lines: a list line in this file is a step):

Steps 3 to 11 are for the person. A loop session does not do them and does not change this plan.

`master` is protected: each change lands through a pull request.

This branch has no upstream on purpose, so a plain `git push` cannot go to `master`.

The loop commits on this branch and does not push.

The loop cannot build images. CI on the pull request is the first real test of the image and workflow changes.

Not checked: whether the PRD citations still hold after the Renovate merges since 2026-12-11.

## Steps

1. [x] Make the worktree from `origin/master` and close PRD 00045
   Base `c846a7ec`. Commit `76e7c7bd` moves the PRD to `prds/done/` and adds `autopilot/reports/00045-finalization.md`.
   The raw logs of 00045 stay on the local branch `feature/validate-ubuntu-runner`.
>>> 2. [ ] Let the loop run the 15 PRDs
   Started 2026-12-24 22:38 CET with `autoclaude` in this worktree. The first PRD was 00029.
   State 2026-12-25 02:30 CET: the loop is stopped. The backlog review asked for the pause; the loop took it at 01:34.
   00029 and 00030 are in `prds/done/`. 00032 and 00033 are in `prds/hold/` (see step 4a).
   00034 is in `prds/wip/`: build phase, task 1 of 5 done. 11 PRDs are in `prds/backlog/`: 00035 to 00044 and 00049.
   The review `audit-results/backlog-review-2026-12-25.md` rewrote 00035 to 00044 and gives the verdict GO for the backlog.
   00049 is new and is not one of the 15 PRDs. It is the part of 00034 that the review split off (decision D2 in the review).
   To leave 00049 out, move it to `prds/hold/` before the loop starts. The batch then ships the restart behavior of 00034.
   To continue the batch, run `autoclaude` in a herdr terminal in this worktree.
   Do not commit in this worktree while the loop runs. Such a commit lands in the review diff of the loop.
   Progress: run `rg --files docs/dev/project-management/prds/wip docs/dev/project-management/prds/done`.
   The batch is complete when `prds/wip/` is empty and `prds/backlog/` holds no PRD of the scope.
   If the loop stops before that, run `autoclaude` again in a herdr terminal in this worktree. Never start it in an agent session.
   If the loop reports `paused`, a person must decide. Read the newest file in `docs/dev/project-management/autopilot/reports/` first.
   Each loop of the account uses the same five-hour usage window. A younger loop can yield to an older loop.
3. [ ] Optional: stop the loop after a group of dependent PRDs
   Run `touch docs/dev/project-management/autopilot/pause-requested`.
   The loop stops at the next session boundary and keeps its state. A later `autoclaude` continues it.
   Use this to open one pull request for each group. Do steps 4 to 8 for each group, then start the loop again.
   Order from the backlog review: 00033 after 00032. 00034 after 00029. 00037 after 00032 and 00033. 00038 after 00034.
   00040 after 00030. 00041 after 00040. 00044 after 00030, 00040 and 00041.
4a. [ ] Decide what to do with the PRDs in `prds/hold/` (00032, 00033)
   00032 hit the review cap (2 cycles). Its code is on this branch. The stubs 00046 to 00048 in `prds/hold/` hold the open findings.
   00033 was parked by the plan gate: its tree does not list `apps/koolna-operator/CHANGELOG.md` and `tests/shell/README.md`.
   00033 also has an open decision on its liveness probe. Read "Open after the apply pass" in `audit-results/backlog-review-2026-12-25.md`.
   A PRD that stays in `prds/hold/` is not in this pull request. The code of 00032 is in it.
4. [ ] Merge `origin/master` into the branch
   Do this only when the loop does not run. Run `git fetch origin`, then `git merge origin/master`.
   Renovate merges to `master` many times a day. A conflict is probable where a PRD and Renovate changed the same file.
   Do not rebase after the first push: a rebase then needs a force push.
5. [ ] Check the commits of the branch for personal paths
   Why: this repository is public. A push publishes each commit, also a path that a later commit removed.
   Do: run `git log --oneline -G"/Users/[A-Za-z]" origin/master..HEAD`.
   Check: no output. State 2026-12-25 01:10 CET: no output.
   If the command prints commits, do not push. Have an agent session remove the paths from those commits first.
   Such a rewrite needs no force push while the commits are not on `origin`.
   Corrected 2026-12-25: the old command searched the record files for the bare pattern. It found its own text in this plan.
6. [ ] Push the branch
   Run `git push -u origin feature/backlog-batch`.
7. [ ] Open the pull request
   Run `gh pr create --base master --web`. Expected result: the browser opens the pull request form.
8. [ ] Check CI on the pull request
   Run `gh pr checks --watch`. Fix each failure with a commit in this branch, then push again.
9. [ ] Remove this plan in the branch before the last merge
   Run `git rm docs/dev/project-management/plans/next-feature-backlog-batch.md`.
   Commit with the message `docs(plan): remove executed worktree plan`, then push. Steps 10 and 11 stay to do.
10. [ ] Merge the pull request
11. [ ] Remove the worktree and the branch
   Check `docs/dev/tmp/` in this worktree first: the removal deletes it.
   In the main checkout, run `git worktree remove` with the path of this worktree, then `git pull --ff-only`.
   After a squash merge, `git branch -d` refuses the branch. Make sure that the pull request is merged, then use `-D`.

## Later

- [ ] Decide what to do with the worktree `validate-ubuntu-runner`
  It is local only. It holds the raw logs of 00045 and 3 files that are not committed.
  Its records contain local paths. Do not push that branch as it is.
