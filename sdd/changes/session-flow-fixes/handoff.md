# Handoff: session-flow-fixes

Written by `qrtx change handoff` on 2026-12-27 for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.

- Session: f31c506f-dce6-4faf-a5fa-d301ecc3ab95
- Branch: session-flow-fixes
- Commit: 99a5ecd
- Worktree: /Users/aurora/projects/mimile/qrtx-session-flow-fixes

## Open tasks

(none)

## Uncommitted files

     M .sdd.yaml
     M changelog.d/session-flow-fixes.md
     M docs/config.md
     M sdd/changes/session-flow-fixes/change.sdd.md
     M sdd/changes/session-flow-fixes/phases/04-skills-and-account.md
     M src/core/cli/cli.go
     M src/core/cli/config.go
     M src/core/cli/config_test.go
     M src/core/cli/handoff_test.go
     M src/core/cli/wizard.go
… and 9 more: run git status

## Notes

- Go-ahead given by the user on 2026-12-26. It named: build, push, open the PR as `millerscout`, start a session per phase and one for validation, and archive those sessions when they finish. Merging stays with the user.
- Use the account for one command only: `t=$(gh auth token -u millerscout) && GH_TOKEN="$t" gh …`. Do not run `gh auth switch`.
- The installed qrtx still has the bug this change fixes: rotation lines may count against about 313k, 260k or 255k (seen in phase 2), or name `docs-page-ux`. Never hand off `docs-page-ux`. The real compaction limit is about 367k.
- Work only in `/Users/aurora/projects/mimile/qrtx-session-flow-fixes`. Edit with the Edit tool, and do not chain edits with tests or commits.
- All four phases are built, checked by the root, committed and pushed. Next: the validation session runs the critic, V1.1 to V1.4 and `finish-apply`, archives the change, syncs the base and opens the PR.
- Added the missing `{: id/status/file}` line under each roadmap heading; without them `change status` showed no open phase.
- `recordCompaction` still runs before the change is picked (`SessionChange` in `src/core/handoff.go`); keep it so.
- Beyond the 2.x tasks: `isIssueKey` split out of `claimKey` (`src/core/sync.go`); `rotationAdviceFor` in `cli/rotation.go` reuses the edit hook's pick. An issue claim linked by no change is skipped for an older claim, and then blocks the only-active fallback.
- The user approved the D7 change (R17) on 2026-12-27, together with committing and pushing phase 3 and going on with phase 4. The go-ahead stands.
- Phase 4 touches `src/core/config_options.go`, `repoconfig.go`, skills `sdd-propose` (step 10) and `sdd-apply`, `handoffChildBrief` in `handoff.go`, `skills_test.go`, `.sdd.yaml`, the changelog fragment.
- Reading of S9 used: a branch "holds" the archive only when it added it (`origin..tip`), else every branch cut after the merge would block cleanup.
- `origin/main` up to v0.11.77 (#264, archive-confirmed-phases) is merged in as `99a5ecd`. Its archive rules in `handoffDelegateSteps` and the **Hand-back** of `sdd-apply` stay; `change cleanup` runs last, after the children are archived.
- `TestPluginInstallConcurrentAndStale` fails now and then on plain `main` too (stale-lock race in `takePluginLock`); not of this change.
- Critic, `finish-apply` and V1.x are left to the validation session. Never run the new binary on this repo: its state folder is the shared git dir.
- Phase 4: `go test -short ./...`, vet and gofmt passed. `pr_account` adds one question to `init` and `config edit` (`ConfigOption.Typed`, wizard tests updated). For checks: the skills give the token prefix for `gh` writes only, not for `git push`; `config list` shows `(.sdd.yaml)` with no default for it.
- Root check fix (S11, R18): `pr_account` refuses over 39 characters and GitHub token prefixes without repeating the value; `--set needs key=value` no longer echoes its argument. git uses ssh here as `millerscout`, so push needs no token prefix.
