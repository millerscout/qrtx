# Handoff: session-flow-fixes

Written by `qrtx change handoff` on 2026-12-27 for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.

- Session: d20b1f73-b1f7-4a47-a53f-ec7c19cf6a1b
- Branch: session-flow-fixes
- Commit: 64b3070
- Worktree: /Users/aurora/projects/mimile/qrtx-session-flow-fixes

## Open tasks

- 4.1 In `src/core/config_options.go` and `src/core/repoconfig.go` add `pr_account`, a GitHub login (letters, digits and …
- 4.2 In `src/core/skills/sdd-propose/SKILL.md` (step 10) and `src/core/skills/sdd-apply/SKILL.md` (go-ahead rule, PR ste…
- 4.3 In `src/core/skills/sdd-apply/SKILL.md` (test-run rule, critic step, **Hand-back** Child) and `handoffChildBrief` i…
- 4.4 Set `pr_account: millerscout` in this repository's `.sdd.yaml` and add both items to `changelog.d/session-flow-fixe…

## Uncommitted files

     M changelog.d/session-flow-fixes.md
     M docs/sync.md
     M sdd/changes/session-flow-fixes/change.sdd.md
     M sdd/changes/session-flow-fixes/phases/03-change-cleanup.md
     M src/core/cli/cli.go
     M src/core/cli/handoff_test.go
     M src/core/cli/telemetry.go
     M src/core/handoff.go
     M src/core/skills/sdd-apply/SKILL.md
     M src/core/skills/sdd-archive/SKILL.md
… and 6 more: run git status

## Notes

- Go-ahead given by the user on 2026-12-26. It named: build, push, open the PR as `millerscout`, start a session per phase and one for validation, and archive those sessions when they finish. Merging stays with the user.
- Use the account for one command only: `t=$(gh auth token -u millerscout) && GH_TOKEN="$t" gh …`. Do not run `gh auth switch`.
- The installed qrtx still has the bug this change fixes: rotation lines may count against about 313k, 260k or 255k (seen in phase 2), or name `docs-page-ux`. Never hand off `docs-page-ux`. The real compaction limit is about 367k.
- Work only in `/Users/aurora/projects/mimile/qrtx-session-flow-fixes`. Edit with the Edit tool, and do not chain edits with tests or commits.
- Phases 1 to 3 are built, checked by the root, committed and pushed; their sessions are archived. Next: phase 4, task 4.1. Phases run one at a time; stop after each and report to the root.
- Added the missing `{: id/status/file}` line under each roadmap heading; without them `change status` showed no open phase.
- `recordCompaction` still runs before the change is picked (`SessionChange` in `src/core/handoff.go`); keep it so.
- Beyond the 2.x tasks: `isIssueKey` split out of `claimKey` (`src/core/sync.go`); `rotationAdviceFor` in `cli/rotation.go` reuses the edit hook's pick. An issue claim linked by no change is skipped for an older claim, and then blocks the only-active fallback.
- The user approved the D7 change (R17) on 2026-12-27, together with committing and pushing phase 3 and going on with phase 4. The go-ahead stands.
- Phase 4 touches `src/core/config_options.go`, `repoconfig.go`, skills `sdd-propose` (step 10) and `sdd-apply`, `handoffChildBrief` in `handoff.go`, `skills_test.go`, `.sdd.yaml`, the changelog fragment.
- Reading of S9 used: a branch "holds" the archive only when it added it (`origin..tip`), else every branch cut after the merge would block cleanup.
- Critic, `finish-apply` and V1.x are left to the validation session. Never run the new binary on this repo: its state folder is the shared git dir.
