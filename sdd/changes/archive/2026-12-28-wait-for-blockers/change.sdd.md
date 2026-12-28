```change
name: wait-for-blockers
status: complete
packages: []
issues: ["kaneo:mlb7doq0c9c3gcjfxu1hqf0b"]
```

## Why

A tracker `blocks` link stops only `qrtx tracker start` and hides the card from `tracker next`. Once a change exists, `/sdd-apply` and `qrtx change chain` start building whether or not the change that blocks it has landed. Found while planning `native-question-buttons`, which edits text that `slim-skills-and-hook-output` moves: it had to wait, and the wait was kept by hand. The fix is one command that answers "is every blocker landed?", used by apply and chain, plus a warning at propose time when a plan overlaps an active change but no `blocks` link says so.

## User request

{: id="user-request"}
Wait for blockers: sdd-apply and chain wait until a blocking change has landed

Today a tracker 'blocks' link only stops 'tracker start' and hides the task from 'tracker next' (src/core/tracker_lifecycle.go BlockedError, tracker_next.go). Nothing makes /sdd-apply or 'change chain' wait once a change exists, and nothing says 'landed' (merged to origin/main, archived). Idea to plan in a new session via /sdd-propose: (1) 'qrtx change wait --change <slug> [--timeout <min>]' reads the change's issue blocks relations, treats a blocker as done when its change is archived on origin/main (or its card is Done), prints the open blockers, exits 0 when none remain, non-zero on timeout; (2) sdd-apply step 1 and 'change chain' run it first when a blocker is open; (3) 'finish-propose' warns when an overlap warning names an active change and no blocks link exists. Found while planning native-question-buttons, which waits on slim-skills-and-hook-output (linked by hand).

Tracker: `kaneo:mlb7doq0c9c3gcjfxu1hqf0b` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/mlb7doq0c9c3gcjfxu1hqf0b)

## Acceptance

- `qrtx change wait --change <slug>` prints each blocker that has not landed and exits non-zero while one remains; it exits 0 and says so when none remain, or when the change links no issue.
- A blocker counts as landed when its card is no longer open, or when the change its card names is archived on `origin`'s default branch. A change archived only on its own unmerged branch does not count.
- `qrtx change wait --timeout <minutes>` keeps checking until the blockers land or the time is up; it exits non-zero on timeout and names the blockers still open. Without `--timeout` it checks once.
- When the tracker cannot be read, or the fetch of the default branch fails, `wait` exits non-zero and says it cannot tell. It never reports "landed" on a guess.
- `/sdd-apply` step 1 runs `qrtx change wait` and stops, naming the blockers, when one is open. `qrtx change chain` waits for the blockers before it starts the build session.
- `qrtx change finish-propose` prints a warning on stderr when a package overlap names an active change and neither change's card has a `blocks` link to the other. The score JSON on stdout is unchanged.

## Requirements

- Q1 `qrtx change wait` SHALL report a blocker as open until its card is closed or its change is archived on origin's default branch, and as landed afterwards.
- Q2 `qrtx change wait` SHALL NOT call a blocker landed when it cannot read the tracker or the default branch, or when the archive it finds belongs to another change that reused the slug.
- Q3 `qrtx change wait` SHALL poll until its timeout when given one, keep the poll cheap enough to run every few minutes, and check once otherwise.
- Q4 `/sdd-apply` and `qrtx change chain` SHALL NOT start work on a change while a blocker of it is open, and SHALL start as before when none is.
- Q5 `qrtx change chain` SHALL leave a second chain, `--resume` and its record untouched by the wait.
- Q6 `qrtx change finish-propose` SHALL warn about an overlapping active change that has no `blocks` link, and SHALL keep its exit code and stdout the same.
- Q7 `qrtx change wait` SHALL accept only the plan's flags and the change SHALL leave `tracker start` and `tracker next` as they are.

## Scenarios

- S1 (Q1) WHEN the change links an issue that an open card blocks and that card's change is still active THEN `qrtx change wait --change <slug>` prints the blocker's ref and slug and exits non-zero.
- S2 (Q1) WHEN the blocker's card is Done, or its change is archived on `origin/main` THEN the blocker is not printed and the command exits 0 with `no blockers open`.
- S3 (Q2) WHEN the blocker's change is archived only in the blocker's own unmerged branch THEN it is printed as open.
- S4 (Q2) WHEN origin has an archive folder for the slug whose manifest does not list the blocker's ref (a reused slug) THEN the blocker is printed as open.
- S5 (Q2) WHEN the tracker listing fails or stops at the page cap, or `git fetch` of the default branch fails THEN the command exits non-zero with `cannot tell` and its reason, a different message from `blockers open`.
- S6 (Q3) WHEN `--timeout 30` is given and the blocker lands after two polls THEN the command exits 0 at the next poll without sleeping the full timeout.
- S7 (Q3) WHEN `--timeout 1` is given and the blocker never lands THEN the command exits non-zero and prints the blockers still open and `timed out`.
- S8 (Q3) WHEN no `--timeout` is given THEN the tracker is listed and origin fetched once and the command returns.
- S9 (Q1) WHEN the change links no issue, or its issues have no blocker THEN the command exits 0 and says why.
- S10 (Q4) WHEN `/sdd-apply` starts on a change whose blocker is open THEN the skill reports the blockers and edits nothing.
- S11 (Q4) WHEN `qrtx change chain --change <slug>` runs and a blocker is open THEN it waits (polling) before any chain record exists, launches no session while it waits, and starts the build session once the blockers land.
- S12 (Q5) WHEN `--resume` is given, or a chain record for the slug exists THEN the chain does not run the wait and behaves as it does today.
- S13 (Q5) WHEN the wait ends in a timeout or `cannot tell` THEN `chain` exits non-zero before creating a chain record.
- S14 (Q6) WHEN `finish-propose` finds a package overlap with an active change and no `blocks` link joins their cards THEN stderr has a `warning:` naming that change and the `qrtx tracker link` command, stdout is still the score JSON and the exit code is unchanged.
- S15 (Q6) WHEN a `blocks` link exists, either change links no issue, or the tracker is down (the existing `order between overlapping changes not checked` warning is printed instead) THEN no such warning is printed.
- S16 (Q7) WHEN `qrtx change wait` gets an unknown flag, no `--change` with several active changes, or `--timeout 0` THEN it exits non-zero with usage, and `qrtx tracker start` of a blocked issue still prints its `BlockedError`.

## Decisions

- D1 "Landed" means: the blocker card's category is not open (`ListOpenIssues` misses it), or the card's `SDDRef` for this repo names a change whose archive folder is on `origin/<default>` and whose archived manifest lists the blocker's ref under `issues:`. The merge proof reuses `originDefaultRef`, `fetchDefaultBranch` and `refArchives` that `change cleanup` uses. Rejected: `chainArchived` (handoff_chain.go:587) because it looks at the local tree only, so a change archived on an unmerged branch would pass.
- D2 `wait` takes the blockers from `checkBlockers`'s listing (`ListOpenIssues`, `BlockerIndex`), resolved per linked issue on that issue's own backend, and unions them. It reads a blocker's change slug with one `GetIssue` per still-open blocker only when the list result carries no `SDDRef`. Rejected: a second tracker query path, because `tracker start` and `wait` would then disagree on what blocks.
- D3 A blocker with no `SDDRef` for this repo, or in another repo, is landed only through its card. Rejected: guessing a slug from its title.
- D4 No `--timeout` means one check, exit 1 if a blocker is open. Polling is every 3 minutes (a variable, so tests do not sleep), each poll being a listing plus a fetch. Rejected: waiting forever by default, because a foreground shell command is killed after 10 minutes and a hung wait hides the blocker.
- D5 Exit codes: 0 none open; 1 blockers open or timed out; 2 cannot tell. Rejected: one non-zero code, because a script must tell "wait longer" from "tracker down".
- D6 `/sdd-apply` runs the one-shot check and stops; only `change chain` polls. Rejected: telling the skill to loop `wait --timeout`, because it cannot outlive the shell's 10-minute limit.
- D7 `chain` runs the wait after validating the slug and before it reads or creates a chain record, and only without `--resume`. The record then does not exist while waiting, so it cannot go stale against `chainLive`, and two chains that wait together are still stopped by the exclusive create. The wait time does not count against the chain's `--timeout`, which starts at the build launch. Rejected: waiting after the record is created, because the record would need touching every poll.
- D8 The `finish-propose` warning is package overlap only (the `Overlaps` of `ProposeContext`), checked on the cards that `tracker` resolves for the two changes, and is skipped without a message when the tracker or the other change's card is unavailable. It goes to stderr beside the other warnings. Rejected: request overlap (propose_failure.go:151), because that signal is a text guess and would nag.
- D9 `chain` is the only caller that waits; `tracker start` keeps its `BlockedError` and `--force`. `wait` has no `--force`. Rejected: making `apply` bypass with a flag, because the user can unlink the card or archive the blocker.

## Risks

- A tracker listing is a full read each poll → 3-minute interval, and one-shot by default.
- Two active changes touch `src/core/skills/sdd-apply/SKILL.md` (`slim-skills-and-hook-output` moves text) → this change edits step 1 only, adds one sentence, and pins the new test phrase to text that stays in `SKILL.md`; if `slim` lands first, rebase and re-apply.
- Overlap with `orca-parallel-fanout` on `src/core/handoff_chain.go` and `cli.go` → the edit here is one call and one usage string; rebase if it lands first.
- A fetch needs network → failure gives exit 2, never "landed" (S5).
- Warning from `finish-propose` slows propose → one tracker read, skipped when no overlap exists.

PRs: one for the change

Deploy: ship the binary and the refreshed skill (`qrtx install`) together; an older skill without the step simply does not wait, and an older binary lacks `change wait`, so the skill step says to skip it when the command is unknown.

Rollback: n/a (nothing persists; revert the commit).

## Observed

- `src/core/tracker_lifecycle.go:135` `checkBlockers` lists open issues via `ListOpenIssues` and maps blockers with `BlockerIndex` (`src/core/tracker_precedence.go:111,134`); both see only open issues, so a Done card already stops blocking. Returns `incomplete` when the listing fails or hits the page cap; `BlockedError` (line 112) carries that.
- `src/core/tracker_lifecycle.go:324` writes `SDDRef{Repo, Project, Change, Branch}` on the card at start, so the blocker's change slug is on its card.
- `src/core/change_cleanup.go:104-125` proves a merge with `originDefaultRef`, `fetchDefaultBranch(root, os.DevNull, ref)` and `refArchives(root, ref)`, and `refArchives` (`tracker_autoland.go:367`) returns blobs of archived manifests.
- `src/core/handoff_chain.go:587` `chainArchived` checks the local tree only. `RunChain` (line 391) checks the slug, reads the record (line 415), and creates it at line 457 only without `--resume`; `chainLive` is 90 s (line 22), `chainPoll` 15 s, `chainSleep` and `chainNow` are test seams.
- `src/core/cli/cli.go:24` `changeUsage` lists the `change` subcommands and `:619` parses `chain`; `PickChange` picks the slug.
- `src/core/finish.go:30` passes `len(rep.Overlaps) > 0` and prints `rep.Warnings` to stderr; stdout ends with `ScoreJSON`. `propose_context.go:258-275` builds `Overlaps` from shared packages.
- `src/core/skills/sdd-apply/SKILL.md` step 1 holds the claim and handoff lines; it is the installed source of `/sdd-apply`.
- `qrtx change propose-context --change wait-for-blockers` before `packages:` was set: `overlap: (none)`, `score: simple`.
- `qrtx tracker get kaneo:mlb7doq0c9c3gcjfxu1hqf0b` shows the card and its text; `qrtx change list` shows `native-question-buttons`, `orca-orchestrator` and `orca-parallel-fanout` active.

## Assumptions

- Kaneo list results may omit `Refs`; one `GetIssue` per open blocker covers that (D2). Not checked against the live plugin.
- The `Issues` of an archived manifest hold the refs as written by `tracker start` (`kaneo:<id>`), compared with `t.canonicalRef`.
- `originDefaultRef` returns the empty string when origin is missing; that is `cannot tell`.

## Non-goals

- Changing `tracker start`, `tracker next` or the `BlockedError` text.
- Adding `blocks` links automatically.
- A daemon or hook that wakes a waiting session.
- Waiting inside `/sdd-apply`.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/core/change_wait.go` (new): `WaitForBlockers(repoRoot, slug, WaitOptions)` reading the change's `issues:`, the open blockers (`checkBlockers`), their change slugs, and the landed test of D1 with `refArchives`; exit-code mapping of D5; poll with `chainSleep`/`chainNow`. Tests in `src/core/change_wait_test.go`. covers S1,S2,S3,S4,S5,S6,S7,S8,S9. verify: `go test ./src/core/ -run '^TestChangeWait' -count=1 -short`
- [x] 1.2 `src/core/cli/cli.go`: `change wait --change <slug> [--timeout <minutes>]` case and the `changeUsage` string; `src/qrtx/main.go`: exit with the code of a wait error (`WaitExitCode`); tests in `src/core/cli/change_wait_test.go`. covers S16. verify: `go test ./src/core/cli/ -run '^TestChangeWaitCLI|^TestHelp' -count=1 -short`
- [x] 1.3 `src/core/handoff_chain.go`: in `RunChain`, call the wait after the Orca checks and before the chain record is created, when `!opt.Resume`; return before creating a record on a timeout or `cannot tell`. `src/core/handoff_chain_test.go`: the fixture's wait check returns clear by default; tests in `src/core/chain_wait_test.go`. covers S11,S12,S13. verify: `go test ./src/core/ -run '^TestChainWaits' -count=1 -short`
- [x] 1.4 `src/core/skills/sdd-apply/SKILL.md` step 1: one sentence to run `qrtx change wait --change <slug>` and stop naming the open blockers; skip it when the command is unknown. `src/core/skills/skills_test.go`: `TestSkillApplyWait`. covers S10. verify: `go test ./src/core/skills/ -run '^TestSkillApplyWait' -count=1`
- [x] 1.5 `src/core/propose_context.go` and `src/core/tracker_open.go`: `PackageOverlap.Unordered`, set by `orderOverlaps` when both changes link issues and no `blocks` link joins them; `src/core/finish.go`: the warning of D8 for each such overlap, to stderr; tests in `src/core/finish_blocks_warning_test.go`. covers S14,S15. verify: `go test ./src/core/ -run '^TestFinishProposeBlocksWarning' -count=1 -short`
- [x] 1.6 Docs: `docs/sync.md` for `change wait` and its exit codes, and `changelog.d/wait-for-blockers.md`. verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `go test ./src/core/ -run '^TestChangeWait' -count=1 -short` covers S1,S2,S3,S4,S5,S6,S7,S8,S9
- [x] V1.2 `go test ./src/core/cli/ -run '^TestChangeWaitCLI' -count=1 -short` covers S16
- [x] V1.3 `go test ./src/core/ -run '^TestChainWaits' -count=1 -short` covers S11,S12,S13
- [x] V1.4 `go test ./src/core/skills/ -run '^TestSkillApplyWait' -count=1` covers S10
- [x] V1.5 `go test ./src/core/ -run '^TestFinishProposeBlocksWarning' -count=1 -short` covers S14,S15

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/wait-for-blockers`, passed through `finish-propose` before code.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`; archive on the same branch after `finish-apply`.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.5 each use a `-run` filter and one package.
- C4 Rule 4: Edit tool, no chained edit and test → apply edits with the Edit tool and runs tests in their own call.
- C5 Rule 5: long test runs in the background → the tests are `-short` and targeted; the whole-tree run goes in the background once.
- C6 Rule 6: no empty folders → only `change_wait.go`, its test and `changelog.d/wait-for-blockers.md` are new files.
- C7 Rule 7: one go-ahead per change → the single go-ahead at the end of this plan covers push and PR.
- C8 Rule 9: sync the base before the PR → run `qrtx change sync-base` before the PR.

## Review

- R1 D1,S4 a slug reused by another change would let a stale archive clear the blocker → covered: the archived manifest must list the blocker's ref (S4).
- R2 D7,S12 waiting after the record exists would age it past `chainLive` → covered: the wait runs before the record is read or created, and not on `--resume`.
- R3 D6,S10 a looping skill outlives the shell's 10-minute limit → covered: apply checks once, only chain polls.
- R5 Q2,S2,S9,D2 the hint reads "block" in Q2, S2 and S9 against D2's "blockers" → not a conflict because Q2, S2 and S9 forbid blocking a landed blocker or a missing issue, while D2 names the `blocks` relation it reads; they say the same thing. No separate reader was started: this session is non-interactive, so the packet was read here.
- R4 D8,S14 stdout is parsed by callers → covered: the warning is on stderr only.

## Gaps

- G1 Acceptance the file backend → none: S9 and S15 cover a change with no issue or tracker.
- G2 Tasks the `changeUsage` and help test → applied: task 1.2 names both.
- G3 Opportunities a hook that wakes a waiting session → deferred: Non-goals.
