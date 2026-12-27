```change
name: session-flow-fixes
status: complete
packages: []
issues: ["kaneo:j2kuaud8betm1xx3zx9r6pg2"]
```

## Why

About 24 qrtx sessions of 2026-12-26 were measured. Build sessions were told to hand off too early because the learned compaction point was wrong (255k instead of 367k on Sonnet), some were told to hand off a change they never worked on, and the time after a merge went into manual steps: closing up worktrees and branches, approving a `gh` account switch, and reading "still waiting" reports. This change corrects the learned point and the picked change, adds one command that cleans up after a merge, and changes the skills so the pull request account is approved once and a child reports only when it has something to report.

## User request

{: id="user-request"}
"check last sessions for opportunities to optimize qrtx phases and so on", then, on the reported list, "plan all the fixes and opportunities". The list:

1. Fix the wrong compaction limit that qrtx learns.
2. One cleanup command after a merge.
3. Name the GitHub account in the go-ahead instead of switching the global `gh` account.
4. Child sessions report only when finished.
5. Never guess the change to hand off.

## Acceptance

- After an idle session is compacted at 260k, the next rotation line still counts against 367k.
- After a real compaction at 368k, the point becomes 368k even when Claude Code prepared the summary at 313k.
- A session that holds a claim on change A is never told to hand off change B, and a leftover folder of an archived change is not picked for being the only one.
- After a merge, `qrtx change cleanup <slug>` lands the card, releases the claims and removes the worktree and the local branch, and it refuses, removing nothing, when any work could be lost.
- With `pr_account` set, the one go-ahead names that account and the PR commands run as it, with the active `gh` account unchanged.
- The skills and the brief of a child tell it to wait inside its turn, not to end the turn to say it is waiting.

## Requirements

- Q1 The learned compaction point SHALL come from the size Claude Code reports for a finished automatic compaction.
- Q2 A compaction after an idle gap of 50 minutes or more SHALL NOT change the point.
- Q3 Sizes learned by earlier versions SHALL NOT be used, and an earlier version running beside this one SHALL keep working.
- Q4 One compaction SHALL be recorded once, however many hooks see it and whichever session runs beside it.
- Q5 The rotation and compaction hooks SHALL name the change this session claims, else the one named like the branch, and use the only active change only when nothing says it is not this session's.
- Q6 `qrtx change cleanup <slug>` SHALL land the card, release the change's claims and remove its worktree and local branch once the branch is proven merged.
- Q7 `qrtx change cleanup` SHALL make every check before its first write and refuse when work could be lost or another session is using the worktree.
- Q8 `qrtx change cleanup` SHALL be safe to run again after a failure midway.
- Q9 The skills SHALL have the go-ahead name the `pr_account` and SHALL run the PR commands as that account without switching the active one.
- Q10 The skills and the child brief SHALL tell a child to end its turn only with one of its reports or a question.

## Scenarios

- S1 (Q1) MODIFIES rotation-phase-boundary/S3 WHEN a transcript holds a request of 312591 tokens, then a `compact_boundary` with `trigger: auto` and `preTokens: 368097` less than 50 minutes after the last request before it, and the next prompt hook runs THEN the point of that request's model is 368097; WHEN `sync compact --hook` runs THEN it records no size and still writes the handoff as before.
- S2 (Q2) WHEN the boundary is 50 minutes or more after the last request before it THEN the point does not change; WHEN it is 49 minutes after THEN it is recorded; WHEN the trigger is `manual`, `preTokens` is missing or 0, the model is `<synthetic>`, or no request stands before the boundary in the part of the transcript that is read THEN nothing is recorded and the hook exits 0.
- S3 (Q3) WHEN the state folder holds `compact-points.json` with 254907 for the model and no new file THEN the point is 367000; WHEN an earlier version rewrites that file later THEN the point of this version does not change.
- S4 (Q4) WHEN five hooks run after the same boundary, or a copied transcript repeats it under another session, THEN one size is stored; WHEN two sessions record different boundaries at the same time THEN both are stored; WHEN the lock is held THEN the hook finishes without recording and the next hook records it; WHEN five newer sizes are stored THEN an older boundary seen again is not added.
- S14 (Q1) WHEN 3 MiB of transcript stand between the boundary and the end, or the next hook after the compaction is an edit in a project with no change THEN the size is still recorded; WHEN no boundary stands in the last 32 MiB THEN nothing is recorded, the hook exits 0 and later hooks do not search again until the next compaction.
- S5 (Q5) WHEN this session claims `a/1.1`, or claimed it last and released it, the only active change in the hook's checkout is `b` and `a` is active in the worktree the claim names THEN the ceiling line names `a` with a command that runs in that worktree, and the compaction hook writes the handoff of `a` there and none for `b`; WHEN its newest claim is an issue ref that the manifest of `a` links under `issues:` THEN the same as for `a/1.1`; WHEN `a` was archived since THEN no change is named.
- S6 (Q5) WHEN this session has no claim, the branch names no change and the only active change has an archive folder of the same slug in that checkout, or is claimed by another live session and not by this one, or a plugin needed to tell that gives no answer in 2 seconds (about 3 at most for the hook) THEN no line names it and no `handoff.md` is written for it, and at the ceiling the line without a change is given; WHEN neither holds THEN the only active change is named as today; WHEN `change handoff --change <slug>` names it THEN it works as today.
- S7 (Q6) WHEN a clean worktree on branch `<slug>` was squash-merged and origin's default branch has moved on since THEN `qrtx change cleanup <slug>`, run from another checkout, prints one line per step, the card is landed, the claims are released, the worktree folder and the local branch are gone, and the exit code is 0; WHEN it was merged by a merge commit, or by a rebase with a commit after the archive commit THEN the same; WHEN the checkout it runs from is behind and still holds the change as active THEN the card is landed all the same; WHEN the remote branch still exists THEN it is left and named.
- S8 (Q7) WHEN the worktree has uncommitted or untracked files, or ignored files outside `.sdd/` and `.qrtx/`, or is locked, or its folder is missing while git still lists it, or the branch is a symbolic ref, or the branch has a change that the merge does not hold (a later commit, or one that reverts the work), or the branch does not hold the change's archive, or the merge cannot be proven (fetch failed, archive not on origin, git too old), or a session other than the caller was active in that worktree in the last 15 minutes, or the command runs inside it THEN it exits 1, names the reason, and the card, claims, worktree and branch are as before.
- S9 (Q7) WHEN `--dry-run` is given THEN it prints the same checks and the steps it would take and changes nothing; WHEN no branch is named like the slug but a worktree's or another branch's tip holds the change's archive and is not on origin's default branch THEN it refuses, names it and asks for `--branch <name>`; WHEN the branch is checked out in the main checkout, or is the default branch THEN neither the checkout nor the branch is removed.
- S10 (Q8) WHEN the tracker is unreachable THEN the move stays queued under the main checkout, where a later `qrtx tracker` command sends it, a line says so, and the worktree and branch are still removed; WHEN no card was landed although the manifest links one THEN that step is reported as failed and the exit code is 1; WHEN the command runs again after the worktree went but the branch did not THEN it removes the branch and exits 0; WHEN nothing is left THEN it says so and exits 0.
- S11 (Q9) WHEN `qrtx config set pr_account millerscout` runs THEN `.sdd.yaml` holds the login and `config get pr_account` prints it; WHEN the value is empty, starts with `-`, or holds a space, quote or `$` THEN it is refused and the file is unchanged; WHEN the value is longer than 39 characters or starts with a GitHub token prefix (`gh[pousr]_` or `github_pat_`, any case) THEN it is refused, when set and when read from a hand-edited file, and no message repeats it; WHEN the key is not set THEN `config get` prints an empty line and the skills use the active account as today.
- S12 (Q9) WHEN the bundled skills are read THEN `sdd-propose` puts the account in the go-ahead question, `sdd-apply` runs each `gh` write with that account's token for that one command and never `gh auth switch`, and both say to ask when the account is not logged in or differs from the one approved.
- S13 (Q10) WHEN the bundled `sdd-apply` and the brief that `change handoff --delegate` prints are read THEN both tell a child to keep a long run in the background, work on, and once nothing else is left wait for it in the same turn, and to end the turn only with `PHASE DONE`, `CONTEXT FULL`, `BUILT`, the PR link or a question.

## Decisions

- D15 `sync begin --hook` with `source: compact` leaves a pending mark for the session, and the next prompt or edit hook searches the transcript backwards, up to 32 MiB, for the boundary and the request before it, before it looks for a change; then the mark goes. Rejected: the 512 KiB tail that `contextTokens` reads, because the boundary was already further back at the first request after it in 219 of 226 compactions; searching on every prompt, because most prompts follow no compaction.
- D16 A session's change is its newest claim, held or released, from the claim events. Rejected: held claims only, because `sdd-apply` releases a claim with each finished task and an idle hour drops the rest.
- D1 Read the size from the `compact_boundary` entry at the next prompt or edit hook. Rejected: a lower cut-off than 55 minutes in the `PreCompact` hook, because that hook also runs early for a session in use: it stored 312591 and 361585 for compactions at 368097 and 367329.
- D2 The gap runs from the last main-conversation request before the boundary to the boundary, with a limit of 50 minutes. Rejected: ignoring sizes under a fixed number, because a smaller context window is a real limit too.
- D3 Store the sizes in a new file, `compact-limits.json`, as entries with the boundary's time and tokens, which are also its key, sorted by time, five per model, and remove `compact-points.json` when the first entry is written. Rejected: cleaning the old file, because its entries do not say whether they were idle, and an earlier version would write more.
- D4 The median within 25% of the newest size and the 367000 default stay as they are. Rejected: taking the largest size, because a window made smaller by the user would never be followed.
- D5 A claim wins over the branch and carries its own project root, because sessions often run with their working directory in another checkout. Rejected: reading the change from the transcript's text, because a plan that quotes another slug would mislead it.
- D6 The archived-twin and foreign-claim checks apply only to the fallback to the only active change. Rejected: hiding such a change from `change list`, because a slug may be used again on purpose.
- D7 A merge is proven at commit C, the first-parent commit of origin's default branch that added the change's archive folder, which the branch tip must hold. Squash or merge commit: merging the branch into C's first parent (`git merge-tree --write-tree`) gives exactly the tree of C, and no branch commit is already in that parent (by patch id, or by author, date and subject), and no earlier state of the branch already gives that tree (the parent of its last non-merge commit that origin lacks, and each earlier such commit that holds the archive), since what came after such a state is not in the merge. Else rebase, all of: no merge commit in origin..tip; `git cherry origin tip` shows no `+`; and, with n the number of commits in origin..tip, merging the branch into E~n gives the tree of E for some first-parent commit E from C through the next 50. Anything else refuses, a git error included, so a rebase merge with resolved conflicts is refused. Rejected: one tree test into C's first parent for every merge kind, because after a rebase merge that parent holds the branch's earlier commits, which refuses normal rebase merges and passes a branch that reverted the work afterwards; `git cherry` alone for a rebase, because it ignores whitespace and a re-indent made after the merge would be lost; merging into C itself, because a later commit that reverts the work passes; comparing with the tip, because the release that follows a merge removes the changelog fragment and the trees differ; `git branch --merged`, because a squash merge never counts; asking GitHub, because qrtx also works with other hosts and without `gh`.
- D8 Cleanup is a command that an agent or the user runs. Rejected: letting the sync daemon do it, because removing a folder nobody asked about is not for a background process.
- D9 No `--force`. Rejected: a flag to skip the checks, because `git worktree remove --force` and `git branch -D` already exist for someone who means it.
- D10 After D7's proof the branch is deleted only at the commit that was checked (`git update-ref -d <ref> <sha>`). Rejected: `git branch -d`, because it refuses a squash-merged branch; `git branch -D`, because it would also drop a commit made after the check.
- D11 The remote branch is left alone and named. Rejected: deleting it, because GitHub does it on merge here and a push is outside what the user asked to clean.
- D12 `pr_account` is a login name in `.sdd.yaml`, and the token is read for one command: `t=$(gh auth token -u <login>) && GH_TOKEN="$t" gh …`. Rejected: the short form `GH_TOKEN=$(…) gh …`, because with an account that is not logged in the token is empty and `gh` runs as the active account; `gh auth switch`, because it changes the account of every session on the machine; saving a token, because of Rule 8.
- D13 The one go-ahead of Rule 7 covers the named account for this change's PR only. Rejected: treating the setting alone as approval, because the user asks to be asked.
- D14 A child waits inside its turn with bounded waits of at most 10 minutes each. Rejected: running the suite in the foreground, because Rule 5 has long runs in the background while the agent keeps working.

## Risks

- The backward search slows one hook after a compaction → it happens once per compaction and stops at the boundary or at 32 MiB (D15); when nothing is found the point keeps its last value or the default, which is the documented limit.
- Longer sessions send more history per request → the shares of 55% and 85% stay, and the backlog card `kaneo:di9aktb9y2werz6wh9rn5m7x` measures them again. No token saving is claimed.
- Cleanup removes something the user wants → every check of S8 runs before the first write, the branch deletion is bound to the checked commit, and git itself refuses to remove a worktree that became dirty. Git deletes ignored files without asking, so they are checked again right before the removal.
- Skill text is advice, so an agent may still end a turn early → tests pin the words; the behaviour is read again with `scripts/buildbench`.

Deploy: one binary and its bundled skills. `qrtx update` replaces the binary and refreshes the skills; an earlier version may run beside it, because the new file has another name (S3). No hook is added or changed, so no settings change is needed.

Rollback: install the earlier version. It learns its points again from an empty `compact-points.json`, ignores `compact-limits.json` and leaves an unknown `pr_account` key alone. A removed worktree or branch is restored with `git worktree add` and the commit id that cleanup prints.

PRs: one for the change

## Observed

- `python3` over the transcripts since 2026-12-15: 35 automatic compactions came under 50 minutes after the last request, all at 340k or more (median 367696); 56 came later, median 279862, only 9 at 340k or more.
- `.git/sdd/compact-points.json` holds `claude-sonnet-5-6: 254907, 259997, 243959, 239432, 263054` and `claude-opus-5-6: 312591, 361585`. Four of the Sonnet sizes are sessions whose summary was written 54.3 minutes after the last request, under `compactRecordMaxAge` of 55 minutes (`src/core/cli/compact.go:15`). The Opus sizes are requests about one minute before a summary, while the compactions had `preTokens` 368097 and 367329.
- In the transcripts the `compact_boundary` entry carries `compactMetadata.trigger` and `preTokens` and stands behind the last request of the old context.
- `contextTokens` (`src/core/cli/rotation.go`) reads the last 512 KiB and stops at a boundary; `rotationAdvice` runs on every prompt (`src/core/cli/sync.go`) and after edits (`src/core/cli/rotate.go`). `scripts/rotationbench/main.go:364` learns from every boundary, idle ones too.
- `PickChange` (`src/core/handoff.go:78`) returns the only active change when the branch names none; its hook callers are `src/core/cli/compact.go:33`, `compact.go:71`, `src/core/cli/rotate.go:75` and `src/core/cli/rotation.go:178`; `src/core/cli/cli.go:547` is `change handoff`.
- Four sessions were told to hand off `docs-page-ux`, archived on 2026-12-07. The `sdd` checkout is on an old branch that holds both the active folder and `sdd/changes/archive/2026-12-07-docs-page-ux`.
- A claim stores its session, key, root and worktree (`syncClaim`, `src/core/sync.go`); `readSyncStateRO` (`src/core/sync_watch.go:105`) reads the state without a lock.
- `src/core/tracker_autoland.go` has `originDefaultRef`, `fetchDefaultBranch`, `refArchives` and `projectWorktreeRoots`; `QueueLand` (`src/core/tracker_review.go:124`) lands one slug from an archive folder in the given root. Nothing in `src` removes a worktree or a branch.
- `git merge-tree --write-tree 12869ac auto-land-merged` printed the tree of `12869ac`, the squash commit of PR 259, while the same against `origin/main` printed another tree. git is 2.50.1; `--write-tree` needs 2.38.
- Six of the measured sessions ran `gh auth switch`; one used `GH_TOKEN=$(gh auth token -u …)` for each command without a switch. One PR waited 22 minutes for the approval.
- 42 of 59 child reports to a root on 2026-12-26 led only to a status message, about 3% of the tokens.
- `ConfigOption` entries live in `src/core/config_options.go`; `handoffChildBrief` is in `src/core/handoff.go:169`; skill text is pinned in `src/core/skills/skills_test.go`.

## Assumptions

- A1 Claude Code keeps writing `compact_boundary` with `trigger` and `preTokens`. Without them nothing is recorded and the point stays at its last value or the default.
- A2 The 50 minute limit comes from one user's sessions; the shortest idle compaction seen was 54.3 minutes after the last request.
- A3 The change's archive folder reaches origin's default branch in the same merge as its code (Rule 2).
- A4 `gh auth token -u <login>` works for an account that is logged in and not active.

## Non-goals

- Changing the 55% and 85% shares, or claiming fewer tokens.
- Trimming the tokens a session starts with; `lean-build-sessions` ruled it out.
- Removing cleanup's remote branch, archiving app sessions, or cleaning up without being asked.
- A change merged without its archive, or a branch with later commits: cleanup refuses and says why.
- A lone active change that this session never worked on but that has no archive twin and no claim is still named, as today.
- Changing who starts phase sessions, or the models they run on.

## Deferred

- `state-folder-cleanup`: the piled-up `hb-*` files are already on the backlog (`kaneo:xw713yqpxa3edn62ybn4o8mw`).

## Tasks

### Phase 1: Right compaction limit — accepted
{: id="phase-01" status="accepted" file="phases/01-compaction-limit.md"}

- Outcome: the point follows real compactions only, and earlier wrong sizes no longer count.
- Tasks: `phases/01-compaction-limit.md`

### Phase 2: Right change in the hooks — accepted
{: id="phase-02" status="accepted" file="phases/02-session-change.md"}

- Outcome: a session is told to hand off only its own change.
- Tasks: `phases/02-session-change.md`

### Phase 3: Cleanup after a merge — accepted
{: id="phase-03" status="accepted" file="phases/03-change-cleanup.md"}

- Outcome: one command lands the card and removes the claims, worktree and branch, or refuses.
- Tasks: `phases/03-change-cleanup.md`

### Phase 4: PR account and quiet children — accepted
{: id="phase-04" status="accepted" file="phases/04-skills-and-account.md"}

- Outcome: the account is approved once and used without a switch, and children wait inside their turn.
- Tasks: `phases/04-skills-and-account.md`

## Validate

- [x] V1.1 `go test ./src/core ./src/core/cli -run '^(TestCompactLimit|TestRecordCompaction|TestCompactHook)' -count=1 -short` covers S1,S2,S3,S4,S14
- [x] V1.2 `go test ./src/core ./src/core/cli -run '^(TestSessionChange|TestRotationSessionChange)' -count=1 -short` covers S5,S6
- [x] V1.3 `go test ./src/core ./src/core/cli -run '^TestChangeCleanup' -count=1 -short` covers S7,S8,S9,S10
- [x] V1.4 `go test ./src/core ./src/core/skills ./src/core/cli -run '^(TestConfigOptionPRAccount|TestSkillsPRAccount|TestSkillsQuietChild|TestHandoffChildBriefWaits)' -count=1 -short` covers S11,S12,S13

## Constitution

- C1 Rule 1 → planned here and built through `/sdd-apply`.
- C2 Rule 2 → one PR carries plan, code and archive (`PRs:` line).
- C3 Rule 3 → V1.1 to V1.4 name their tests.
- C4 Rule 4 → the build edits with the Edit tool; `sdd-apply` keeps that text.
- C5 Rule 5 → long runs stay in the background; D14 only says how to wait once nothing else is left.
- C6 Rule 6 → `change cleanup` does what the rule asks after a merge; task 3.3 runs its trial in a temporary repository and removes it.
- C7 Rule 7 → D13 keeps one go-ahead and adds the account's name to it.
- C8 Rule 8 → D12 stores a login name, never a token.
- C9 Rule 9 → the base is synced before the PR.

## Review

- R1 D3,RB `sdd/changes` is also used by scripts/telemetrybench/smoke.go, src/core/change.go, src/core/cli/evidence.go, src/core/cli/tracker.go, src/core/diffcheck.go and others → not a conflict because the change adds no writer there: the hooks write the same `handoff.md` through `WriteHandoff`, and cleanup only reads archives and removes a proven worktree.
- R2 S1,D1 the boundary is out of the 512 KiB tail in 219 of 226 cases, and `midTurnLine` returns first without a change → D15, S14, task 1.2.
- R3 S7,S8 worktrees hold ignored `.qrtx/`, and git deletes ignored files without asking → S8 allows `.sdd/` and `.qrtx/`; task 3.2 checks again before the removal.
- R4 D7,S8 the proof passed for a reverting commit and an unrelated branch → D7 merges into C's first parent and needs the archive in the branch tip.
- R5 S10 a move queued from the removed worktree is never sent → S10, task 3.2: manifest from origin's ref, queued under the main checkout.
- R6 D12,S12 an empty token falls back to the active account → D12, task 4.2.
- R7 S9,S10 a rerun with no branch both refused and passed → S9 refuses only while another branch or worktree holds the archive.
- R8 D7 merge commits and rebase merges were refused → D7 uses first-parent commits; S7, task 3.1.
- R9 S5,D5 claims are gone between tasks → D16, S5.
- R10 S5 the printed command fails in another checkout → S5, task 2.2 in `src/core/rotation.go`.
- R11 S7 a leftover active folder makes `QueueLand` skip the card without a word → S7, S10, task 3.2.
- R12 Q4,S4,D3 copied transcripts and evicted entries were counted again → D3 key and order, S4.
- R13 S7,S8 the root often sits in the worktree, and a finished child stays live for an hour → S8 looks at the last 15 minutes; task 3.4 has the skill run it from the main checkout.
- R14 S7 `handoffDelegateSteps` tells another cleanup procedure → task 3.4 changes it and its test.
- R15 V1.1,V1.2 some verify lines passed without the work → tasks name new tests, and docs checks use new words.
- R16 S5,D16 a planning session claims only the card's issue ref, which no task resolved to a change → S5, task 2.1.
- R17 D7,S7,S8 one tree test into C's first parent refused normal rebase merges and passed a rebased branch that reverted the work afterwards, and `git cherry` alone misses a later re-indent → D7 proves squash and rebase apart and replays a rebase onto E~n, task 3.1.
- R18 D12,S11 a GitHub token is only letters, digits and `_`, so it passed for a login and `config set` would have written it to the committed `.sdd.yaml`, against Rule 8 → S11 refuses over 39 characters and token prefixes without repeating the value, task 4.1.
- R19 D7,S8 after a stacked parent or a hotfix brought an edit to main first, a later commit that took it out again left the merged tree unchanged and passed → D7 also refuses when an earlier state of the branch already gives the merge's tree; a trailing commit with no effect is refused.
- R20 Q5,S5,S6 the hooks ran a tracker plugin per claim and per event on every prompt and edit, for as long as `tracker.timeout` → refs as written are compared first, one tracker per root and call, all plugin runs of a call end after 2 seconds (the call returns within about 3), a plugin that gives no answer means the card may be of the change, and a hook never finds or creates a rule's project.
- R21 S8 a listed worktree whose folder was moved or unmounted was unregistered as already gone → S8 refuses it and names `git worktree repair` and `git worktree prune`.
- R22 Q6,S7 a card that an active change in another worktree links was closed → the links are read in every worktree of the project, and an unreadable manifest lands nothing.
- R23 S10 a removal that failed partway dropped the registration and the rerun said "already done" with files left → that run names the folder left behind.
- R24 D10,S8 deleting a symbolic ref deleted its target → it is refused, at the plan and before the delete, which takes `--no-deref`.

## Gaps

- G1 Acceptance the plan needs the saved sizes reset on every machine, and no task told the user to delete a file → none: the new file name does it (D3, S3).
- G2 Tasks the bench learned from idle compactions too, so the later rerun would have measured a wrong limit → applied: task 1.4.
- G3 Non-goals a lone active change without claim or archive twin can still be named for an unrelated session → deferred: named in Non-goals; claims cover the sessions seen.
- G4 Deferred the `apply_builder` trial waits for a change near 3,800 added lines and 5 phases → none: this change is smaller, so the trial keeps waiting.
