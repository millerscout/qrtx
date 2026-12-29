```change
name: finish-before-close
status: complete
packages: []
issues: ["kaneo:xmak5zum5xqh13om7o0g62mg"]
```

## Why

Some built changes never get a PR or a merge. A chat that finished can close itself in Orca on prose alone ("nothing is left for you to do"), so pending work drops out of sight. The CLI now refuses that close until the change is archived and merged.

## User request

{: id="user-request"}
"i did noticed that after the build completes, but some haven`t merged or made an pr, so before close no other task should be pending like archive"

## Acceptance

- A chat that finished a change stays open while the change is not archived, has no PR or has an unmerged PR, and says what is pending.
- Once the change is merged, the same command closes the chat.
- A chat that handed its change to another session still closes as it does today, except the chat that ran the chain, which now waits for the merge.

## Requirements

- Q1 A finishing close SHALL happen only when origin's default branch holds the archive of the change.
- Q2 The check SHALL keep the chat open when it cannot prove the merge.
- Q3 A close after a handoff SHALL keep working, and a close that names neither case SHALL close nothing.
- Q4 The printed handoff steps and session prompt SHALL name the right form of the close.
- Q5 The chain SHALL release the chat that finished a change only once it is merged.
- Q6 The installed skills and docs SHALL state the rule.

## Scenarios

- S1 (Q1) WHEN `qrtx orca close-self --change demo` runs and `origin/<default>` holds the archive of `demo` THEN it closes the chat, whatever other files in the checkout are uncommitted.
- S2 (Q1) WHEN `sdd/changes/demo/change.sdd.md` is still active THEN the chat stays open and one line says `demo` is not archived and names `/sdd-archive demo`.
- S3 (Q1) WHEN `demo` is archived locally or on a pushed branch but not on `origin/<default>` (no PR, or an open PR) THEN the chat stays open, the exit code is 0 and one line names the next step git can show: commit the archive when `HEAD` lacks it; push and open the PR when the pushed branch lacks it; otherwise open the PR if there is none or merge it, run this command again, then `qrtx change cleanup demo` from the main checkout.
- S4 (Q1) WHEN the slug was used before and `origin/<default>` holds only an older archive, or one with the same folder name and a different manifest, THEN the chat stays open.
- S5 (Q1) WHEN the checkout holds neither an active nor an archived `demo` folder THEN the chat stays open and one line says to switch to the change's branch or update this one, even if `origin/<default>` holds an archive of that name.
- S6 (Q2) WHEN the fetch fails, or there is no origin or no default branch THEN the chat stays open, one line says the merge could not be checked and why, and the exit code is 0.
- S7 (Q3) WHEN `close-self --handed-off` runs while the change is unfinished THEN it closes the chat without looking at any change.
- S8 (Q3) WHEN `close-self` runs with no flag THEN the chat stays open, one line names `--change <slug>` and `--handed-off`, and the exit code is 0; WHEN it gets both flags, an unknown flag or an invalid slug THEN it prints the usage, exits non-zero and closes nothing.
- S9 (Q4) MODIFIES handoff-closes-old-chat/S2,S5,S7,S8 WHEN `qrtx change handoff` prints Orca steps THEN the step after a launch (and the validate handoff's last step) runs `close-self --handed-off`, while the chain's step 3 and the closing sentence of the started session's prompt run `close-self --change <slug>`; `ask` and `never` behave as before. The `--change` step and sentence also say to do the pending archive, commit, push or PR that the go-ahead covers and run the command again, stopping only when the merge is all that is left; the sentence says printed handoff steps take precedence.
- S10 (Q5) MODIFIES orca-close-chat/S2 WHEN the validate worker reports, or the build worker finished and archived the change itself, and the change is not merged THEN no `worker-release` runs for it and one line says the chat stays open and why; WHEN it is merged THEN it is released as before.
- S11 (Q6) WHEN the installed sdd-apply and sdd-propose references, the sdd-archive skill, `docs/orca.md`, `docs/sync.md` and `docs/config.md` are read THEN each close they describe names its flag or the merge, and they say a finishing chat stays open until the merge.

## Decisions

- D1 The caller states the case: `--change <slug>` is checked, `--handed-off` is not, and a bare call closes nothing. Rejected: guessing the change from claims or the branch, because claims are released before the close and a wrong guess closes a chat with work pending.
- D2 Merged means `origin/<default>` holds the change's newest local archive folder with the same manifest blob; a checkout with no local archive proves nothing. Rule 2 puts the archive in the PR, so this survives squash merges and deleted branches and needs no forge login. Rejected: `gh pr view`, because it is GitHub-only and fails when logged out; branch ancestry, because a squash merge breaks it.
- D3 A finishing chat waits for the merged PR, as the user chose on 2026-12-29. Rejected: closing once the PR is open, because the user wants nothing left pending.
- D4 Nothing merges or polls for the merge. A chat left open runs the command again when the user returns to it after the merge. Rejected: a background wait, because a PR can stay open for days.

## Risks

- Finished chats now stay open until merge, so more chats are open at once → intended (D3); each says what is pending.
- The chain removes its record once the validate worker reports, so nothing releases that chat later → its line names the manual step.
- A session started before the upgrade still runs a bare `close-self` → it stays open (S8), which loses nothing.
- With `pr_mode: phase` an earlier phase may merge first → the archive lands only with the last phase, so the check stays closed until then.
- PRs: one for the change

Deploy: the binary carries the skills, so `qrtx update` then `qrtx install` moves both; an older binary given a new flag prints usage and closes nothing.

Rollback: n/a (nothing persists; revert the commit).

## Observed

- `src/core/orca_close.go` (`closeSelf`) checks the Orca session id, the runtime file and that the id is a chat. It checks nothing about the change.
- `src/core/handoff.go` (`handoffCloseSentence`, `handoffOrcaSteps`) guards the close with prose, and the chain step with "the change is archived".
- `src/core/handoff_chain.go` (`chainWaitValidate`) releases the validate chat once `chainArchived` is true, which is before the PR exists (Rule 2, `sdd-archive` step 8).
- `src/core/tracker_autoland.go` (`refArchives`, `originDefaultRef`, `fetchDefaultBranch`) already reads archives on origin's default branch; `src/core/change_cleanup.go` (`PlanCleanup`) proves a merge that way.
- `src/core/cli/cli.go` accepts only `orca close-self` with no flag.
- No active folder for `telemetry-host-split` or `reports-reach-root` was found in the Orca workspaces or `.claude/worktrees` either.
- The close is described in `src/core/skills/sdd-archive/SKILL.md` (step 5), `src/core/skills/sdd-apply/references/handoff.md`, `src/core/skills/sdd-propose/references/handoff.md`, `docs/orca.md`, `docs/config.md` and `docs/sync.md`; `src/core/skills/skills_test.go` checks that text.
- Existing tests: `src/core/orca_close_test.go`, `src/core/handoff_orca_close_test.go`, `src/core/handoff_chain_test.go`, `src/core/cli/handoff_test.go`, `src/core/cli/handoff_chain_test.go`. By `changelog.d/README.md` this change adds `changelog.d/finish-before-close.md`.
- The cards of `telemetry-host-split` and `reports-reach-root` show as started, but neither `git log --all` nor `origin/main` holds a folder for them; they are not evidence either way.

## Assumptions

- "close" means a chat that qrtx closes (`orca close-self`, the chain's release), not a chat the user closes by hand.

## Non-goals

- Merging PRs, or blocking a manual close.
- The Claude desktop steps: a parent archives children there, and after a PR it already waits for the merge.
- Removing the worktree or landing the card before the close; `change cleanup` and auto-land do that after the merge.

## Deferred

- A session-start list of changes that are built but not archived, or archived but not merged, which would also catch sessions that end without closing.

## Tasks

### Phase Gate the finishing close
{: id="phase-01" status="accepted" file="phases/01-gate.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'ChangeMerged|CloseSelf|Orca|Handoff|Chain'` covers S1,S2,S3,S4,S5,S6,S7,S9,S10
- [x] V1.2 `go test ./src/core/cli -run 'CloseSelf|Handoff|Chain'` covers S8,S9
- [x] V1.3 `go test ./src/core/skills -run Skill` covers S11

## Constitution

- C1 Rule 1 → planned here before any code edit.
- C2 Rule 2 → plan, code and archive go in one PR, on a new branch from `origin/main`.
- C3 Rule 3 → every Validate line names one package and a `-run` filter.
- C4 Rule 4 → edits use the Edit tool.
- C7 Rule 7 → one go-ahead covers the build, the push and the PR.
- C9 Rule 9 → `pr_sync: rebase` is set; `change sync-base` runs before the PR.

## Review

- R1 A1,M1,Q5,S10 the chain released a build worker that archived, on the local archive alone → Q5 and S10 cover that path; task 1.4.
- R2 D2,S5,S3,Q1,Q2 an older archive of a reused slug passed in a checkout without the new folder → D2 and S5 require a local archive.
- R3 D2,S4,Q2 folder names alone do not identify an archive → D2 and S4 compare the manifest blob.
- R4 A3,S9 the chain caller handed off but now waits for the merge → A3 names that exception.
- R5 Q6,S11 `docs/sync.md` and `docs/config.md` still described the old close → S11 covers them.
- R6 S3 `change cleanup` cannot run before the close from the chat's worktree → S3 orders the close first, cleanup from the main checkout after.

## Gaps

- G1 Tasks nothing tested the CLI parsing of S8, so V1.2 could pass without it → applied: task 1.2 adds a parsing test.
- G2 Scope a session that simply ends, outside Orca or without closing, is still not caught → deferred: the session-start list under Deferred.
