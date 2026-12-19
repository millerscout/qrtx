```change
name: propose-faster
status: complete
packages: []
issues: ["kaneo:vewzl3e71qiuha3dwqhos70t"]
```

## Why

`/sdd-propose` takes eight minutes or more, and most of that is avoidable. Transcripts of 59 plans written since 2026-12-13 show three machine costs and one habit cost. `finish-propose` stops at the first fault, so a plan is repaired one token per run, about seven runs per plan. `qrtx change new` lists the whole board twice to make one card, 20 to 100 seconds on a hosted tracker. Every `finish-propose` fetches a backlog it never prints. And the skill has the agent read, write and wait in many small turns. The change fixes each where it is: `finish-propose` lists every fault at once, a fresh card is made without listing, `finish-propose` skips the backlog, and the skill batches its reads and writes and keeps working while the reviewer reads.

## User request

{: id="user-request"}
"we need to speed up the sdd-propose from qrtx, its taking 8+ minutes now". Asked whether to include the unshipped `propose-goldfish-fanout` work, the user answered "i rembemer that we didn`t had a measurement that would change in speed, may you check ?"; the measurement bounded that fan-out at 15 to 50 seconds per plan, so it stays out. The user accepted the four-phase plan with "agreed but apply using sonnet in a new session".

Tracker: `kaneo:vewzl3e71qiuha3dwqhos70t`

## Acceptance

- One `qrtx change finish-propose` run on a plan with several faults prints every one of them, so the agent repairs the plan in one pass.
- `qrtx change new <slug>` for a slug with no archived change in this checkout makes, links and starts the card with no `ListIssues` or `ListOpenIssues` call from qrtx (the plugin's own lookup by client ref inside the create stays).
- `qrtx change finish-propose` on a change that already links a card makes no tracker call when `tracker.mirror` is off and no other change overlaps.
- The `sdd-propose` skill tells the agent to read the scaffold, the context and the constitution in one message, to write the plan whole, to repair every listed fault before the next run, and to run `finish-propose` and the gap check while the cold reviewer reads.
- `qrtx change verify`, `finish-apply`, `archive` and `propose-context` print what they print today.

## Requirements

- Q1 `finish-propose` SHALL report every fault it can find in one run.
- Q2 `finish-propose` SHALL keep each fault's text, its exit code and its output for a valid plan.
- Q3 `change new` SHALL make, link and start the card of a fresh slug without listing the tracker's issues.
- Q4 Card creation SHALL keep its guards: a reused slug is still caught, a retry reuses the open card, a tracker failure never blocks the change, and a blocked issue is still refused by `tracker start`.
- Q5 `finish-propose` SHALL make no tracker read that it does not use.
- Q6 The `sdd-propose` skill SHALL tell the agent to batch its reads, write the plan whole, repair all listed faults at once and work while the reviewer reads.
- Q7 Commands other than `finish-propose` and `change new` SHALL keep their output.

## Scenarios

- S1 (Q1) WHEN a plan has three tasks that each name an ungrounded token, a Constitution line that names no rule and a review hint with no R line THEN one `finish-propose` run exits non-zero and its error names all five.
- S2 (Q1) WHEN a plan has more than 25 faults THEN the error lists the first 25 and ends with a line `… and <n> more`.
- S3 (Q2) WHEN a plan has exactly one fault THEN the error is the same single line as before this change, and stdout still carries `qrtx change verify: OK` when the manifest gate passed.
- S4 (Q2) WHEN a plan is valid THEN `finish-propose` exits 0 and stdout ends with the score JSON, as before.
- S5 (Q7) WHEN `qrtx change verify` runs on a plan with two faults THEN it prints the first one only, as before.
- S6 (Q3) WHEN `change new` runs for a slug with no archived change in this checkout, on a tracker that makes cards THEN the card exists, the manifest lists it under `issues:`, it is started, and qrtx made no `ListIssues` or `ListOpenIssues` call.
- S7 (Q4) WHEN `change new` runs for a slug that has an archived change in this checkout and a finished card THEN the tracker is listed, no card is made and the notice names the finished card, as before.
- S15 (Q4) WHEN `change new` runs for a slug with no archived change here and the create returns a card that already existed (same client ref) THEN a finished card is named and not started, and an open one is started with its blockers checked.
- S8 (Q4) WHEN the tracker refuses the create THEN the change folder exists, a warning names `qrtx tracker card <slug>` and the command exits 0.
- S9 (Q4) WHEN `finish-propose` runs for a change with no linked card whose slug already has an open card THEN it links that card and makes no second one.
- S10 (Q4) WHEN `qrtx tracker start <ref> <slug>` names an issue that an open issue blocks THEN it is refused, as before.
- S11 (Q5) WHEN `finish-propose` runs on a change that links a card, with `tracker.mirror` off and no overlap THEN the tracker is not opened and receives no call.
- S12 (Q7) WHEN `qrtx change propose-context --change <slug>` runs THEN the backlog is still in its report.
- S13 (Q6) WHEN the skill text is read THEN step 5 names one message for the scaffold, `propose-context` and `constitution show`; step 6 says to write `change.sdd.md` and the phase files whole; step 8 says every fault is listed and all are repaired before the next run; step 6b says to run `finish-propose` and write the gap check while the reviewer reads.
- S14 (Q6) WHEN the existing skill tests run THEN they pass with the changed text.

## Decisions

- D1 The faults are collected by new functions that only `finish-propose` calls; the existing single-error functions keep their signatures and return the first collected fault. Rejected: making `ValidateChangeManifest` return every fault to every caller, because `change verify`, `finish-apply`, `archive` and their golden files pin one line.
- D2 Faults print one per line with their present texts, in the present gate order, capped at 25. Rejected: a JSON fault list, because the agent reads stderr text and the tests pin those texts.
- D3 The card is still made inside `change new`, with fewer calls. Rejected: a detached background process, because it would rewrite `issues:` in `change.sdd.md` while the agent edits that file.
- D4 The dedupe listing is skipped only when `change new` created the folder in this call, and no folder under `sdd/changes/archive` ends with the slug. The create then goes first: every plugin's create returns the existing issue for the same client ref (`NewClientRef(repo, slug, "card", "")`), so the returned card's status decides: unstarted is started at once, started is started with its blockers checked, finished is named and left alone. Rejected: skipping the listing always, because a slug archived here usually has a finished card worth naming before anything is created; and matching the recent-creates file, because its entries carry no slug and expire after 60 seconds.
- D5 The blocker listing is skipped only for a card that the create returned unstarted. Rejected: skipping it for every start, because `tracker start` on an existing issue must still be refused while another issue blocks it.
- D6 `finish-propose` asks `ProposeContext` for only what it uses, the warnings and the overlaps: no backlog, issue summary or known fixes. `EnsureCardAfter` reads the manifest before it opens the tracker, so a linked change opens none. Rejected: caching the backlog on disk, because a cache adds state that goes stale and `finish-propose` does not print the backlog at all.
- D7 The main session works while the one reviewer reads. Rejected: a second, parallel gap-check agent (`propose-goldfish-fanout`), because the measured gap check takes 15 to 49 seconds, so a second agent buys at most that.
- D8 The speed is checked with the transcript script after the release. Rejected: a `propose-timing` telemetry command in this change, because telemetry is off by default and the script already answers the question.

## Risks

- A fault that is only the consequence of an earlier one adds noise → each gate reads its own section, and a missing section reports only that it is missing.
- The first line of the error changes for some plan → the collectors keep today's gate order, and S3 pins the one-fault text.
- A slug whose earlier card came from `qrtx tracker start` on a hand-made issue (another client ref) and whose archive is not in this checkout gets a second card → rare; named in Non-goals, and `qrtx tracker list --change <slug>` shows both.
- A plugin whose create does not return the existing issue for a repeated client ref would duplicate cards → task 2.1 checks the github, jira, planka and kaneo plugins, and a plugin that does not keeps the listing.
- The skill grows and costs tokens on every plan → the new sentences replace or join existing ones; `TestSkillProposeFast` pins them, and the file grows by fewer than ten lines.
- Projects keep the old skill text until they refresh → the changelog fragment names `qrtx skills refresh`.

PRs: one for the change

Deploy: n/a (one binary with the skill text inside it; no stored format changes, and an old binary reads the same files).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- Measured from Claude Code transcripts, 59 plans since 2026-12-13: active time median 7.8 min and p75 16.7 min; model time about 345 s over about 73 turns; `qrtx change finish-propose` about 7 calls per plan; `qrtx change new` took 20 to 100 s in 58 plans; the cold review agent took a median 144 s (61 reviews); the gap check after a first `finish-propose` took 15, 12 and 49 s (3 plans).
- On leadhype (hosted Kaneo) `qrtx tracker list` took 5.91 s, `qrtx tracker get <id>` 1.42 s and `qrtx tracker list --change <unused>` 10.98 s.
- `src/core/finish.go`: `FinishPropose` returns at the first failing gate: `DomainWarning`, `ValidateChangeManifest`, `proposePhasesReady`, `proposeDiagnosticReady`, `validateConstitutionSection`. It calls `ProposeContext` and uses only its `Warnings` and `Overlaps`, then `EnsureCardAfter` and `MirrorAfterChange`.
- `src/core/propose_phases.go`: `findPhaseFault` returns the first ungrounded token; `proposePhasesReady` prints `phases: <band> plan is not ready: …`.
- `src/core/spec_sections.go`: `validateSpecSections` returns the first error of Requirements, Scenarios, Decisions, Risks, then `validateReviewSection` and `validateGapsSection` in `src/core/review.go`. `src/core/constitution.go`: `validateConstitutionSection` returns its first bad line.
- `src/core/change_validation.go`: `ValidateChangeManifest` is also called by `change verify`, `finish-apply` and `archive`.
- `src/core/tracker_review.go`: `EnsureCard` calls `ListIssues` with `IssueFilter{Change: slug}`, then `CreateIssue`, `RecordCreated` and `StartFromIssueWith`; `EnsureCardAfter` is called by `change new` in `src/core/cli/cli.go` and by `FinishPropose`. A change whose manifest already lists an issue returns before any tracker call.
- `src/core/tracker_lifecycle.go`: `StartFromIssueWith` calls `GetIssue`, then `checkBlockers`, which calls `ListOpenIssues`; `StartOptions` has `Force` and `Take`.
- `src/core/tracker_open.go`: `proposeBacklog` lists up to 20 open issues for `ProposeContext` in `src/core/propose_context.go`; `ProposeContextOpts` has `RefreshGraph` and `Project`.
- `src/core/tracker_recent.go`: a `recentCreate` holds `Backend`, `Scope`, `At` and `Issue`, with no slug, for 60 seconds.
- Creates replay by client ref: `src/core/tracker_file.go` returns the existing issue on a match, `src/qrtx-tracker-kaneo/provider/write.go` and `src/qrtx-tracker-jira/provider/jira.go` call `findByClientRef` before creating; `src/qrtx-tracker-github/provider/github.go` and `src/qrtx-tracker-planka/provider/planka.go` name the client ref and were not read further.
- Read in task 2.1: `CreateIssue` in `src/qrtx-tracker-github/provider/github.go` (line 342) and `src/qrtx-tracker-planka/provider/planka.go` (line 601) both call `findByClientRef` first and return the existing issue for a repeated client ref unless `in.Fresh`; all four plugins replay.
- Applied in task 2.3: `EnsureCardFresh` treats a returned card in the `backlog` category like an unstarted one, because a board column that holds a card made as unstarted may map to either category (the Kaneo create picks the column by category); a started card keeps its blocker listing.
- `TestAutoCardReusesOpenCard` and `TestAutoCardFinishedSlug` seed a card by its change tag with no client ref and no archive folder; `TestTrackerStartBlocked` is in `src/core/cli/tracker_precedence_test.go`.
- `ProposeContext` also fills the issue summary and known fixes through `contextProvider` (`SetContextProvider` in `src/core/providers.go` has no caller outside tests), and `EnsureCardAfter` calls `OpenTracker` before `EnsureCard` reads the manifest.
- `FinishPropose` prints `qrtx change verify: OK` on stdout after the manifest gate and before the phases, diagnostic and constitution gates.
- Tests that exist: `TestFinishProposeOK`, `TestFinishProposePhases`, `TestGapsFinish` in `src/core/finish_test.go`; `TestAutoCardOnChangeNew`, `TestAutoCardReusesOpenCard`, `TestAutoCardFinishedSlug`, `TestAutoCardTrackerDownThenRetry`, `TestAutoCardBackstopOnce` in `src/core/tracker_autocard_test.go`; `TestTrackerStartBlocked` in `src/core/cli`; `TestProposeContextHumanBacklog` in `src/core/propose_context_text_test.go`; `TestSkillProposePlanMode`, `TestSkillProposeGaps`, `TestProposeNoArg` in `src/core/skills/skills_test.go`.
- `src/core/skills/sdd-propose/SKILL.md` has steps 5 (two commands, then read), 6, 6b, 8 and 9; nothing says to batch reads, to write the plan whole or to work during the review.
- Archived changes live under `sdd/changes/archive` as `<date>-<slug>`; the card's client ref is built by `NewClientRef` in `src/core/tracker.go`.
- Process commands the tasks name: `go vet ./...`, `qrtx change finish-apply --change propose-faster`, `/sdd-archive propose-faster`, `qrtx change sync-base`, `gh auth switch -u millerscout` (the account `millerscout` owns the repository; the branch is `propose-speed`), and a changelog fragment starts with a heading such as `### Changed`.
- `changelog.d/README.md`: one fragment per change, checked by `scripts/changelog-collect.sh --check`.
- Names this change adds (none exist yet): `findPhaseFaults`, `specSectionFaults`, `reviewSectionFaults`, `gapsSectionFaults`, `constitutionSectionFaults`, `proposeFaults`, `ProposeContextOpts.WarningsOnly`, `StartOptions.Fresh`, `EnsureCardFresh`, the tests `TestFinishProposeAllFaults`, `TestFinishProposeNoTrackerCall`, `TestAutoCardFreshNoList`, `TestSkillProposeFast`, and the file `changelog.d/propose-faster.md`.

## Assumptions

- A card that the create returns unstarted has no blocking links worth a listing: `EnsureCard` sets no parent and no links on it. A blocker added by hand to a card that was made but never started is not checked.
- The agent follows the skill's batching sentences; the saving in model turns is expected, not measured, until the script runs after the release.
- The apply runs in another session on Sonnet, in the worktree `/Users/aurora/projects/mimile/qrtx-propose-speed` on branch `propose-speed`.

## Non-goals

- The unshipped `propose-goldfish-fanout` work, and any parallel agent.
- Making the cold review itself shorter (median 144 s).
- A slug whose earlier card has another client ref and whose archive is not in this checkout: it gets a second card.
- A blocker added by hand to an auto-made card that was never started.
- Faster listing in the Kaneo plugin.
- Collecting every fault in `change verify`, `finish-apply` or `archive`.

## Deferred

- `propose-faster-check`: after the release, run `/Users/aurora/projects/mimile/speed-measure/propose_time.py` on the next 10 leadhype plans. Expected: `change new` under 10 seconds, three `finish-propose` runs or fewer per plan, median active time of 5 minutes or less. It cannot be checked before the release, so it is not an Acceptance bullet.
- `review-faster`: find what the cold reviewer spends its 144 s median on (model, brief, files read) and cut it.
- `propose-timing`: per-step propose timing from telemetry instead of transcripts.

## Tasks

### Phase all-faults
{: id="phase-01" status="accepted" file="phases/01-all-faults.md"}

### Phase fresh-card
{: id="phase-02" status="accepted" file="phases/02-fresh-card.md"}

### Phase no-backlog
{: id="phase-03" status="accepted" file="phases/03-no-backlog.md"}

### Phase skill-turns
{: id="phase-04" status="accepted" file="phases/04-skill-turns.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestFinishProposeAllFaults|TestFinishProposeOK|TestFinishProposePhases|TestGapsFinish' -count=1` covers S1,S2,S3,S4,S5
- [x] V1.2 `go test ./src/core -run 'TestAutoCard' -count=1` covers S6,S7,S8,S9,S15
- [x] V1.3 `go test ./src/core/cli -run 'TestTrackerStartBlocked' -count=1` covers S10
- [x] V1.4 `go test ./src/core -run 'TestFinishProposeNoTrackerCall|TestProposeContextHumanBacklog' -count=1` covers S11,S12
- [x] V1.5 `go test ./src/core/skills -run 'TestSkillPropose|TestProposeNoArg' -count=1` covers S13,S14

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, written with `/sdd-propose` and passed through `finish-propose` before any code changes; task 4.5 applies and archives it.
- C2 Rule 2: plan, code and archive in one PR → the plan stays uncommitted until the code is ready; task 4.6 pushes the plan, the code and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.5 each name tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → task 4.4 runs the whole suite in the background.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-propose-speed` is removed after the merge; no other folder is created.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's acceptance of the plan covers the four phases, the push and the PR; every roadmap line reads `accepted`.
- C8 Rule 9: Sync the base before the PR → task 4.6 runs `qrtx change sync-base` before the push.

## Review

- R1 D4,S6,S7 `TestAutoCardReusesOpenCard` and `TestAutoCardFinishedSlug` seed a card by change tag with no archive folder, so skipping the listing for them makes a second card → applied: D4 puts the create first and lets the returned card's status decide (S15); task 2.1 gives those two seeds the card's client ref, and task 2.3 keeps both tests passing.
- R2 D4,D5,Q4 the card's client ref has no nonce, so a create for a slug whose folder was deleted or whose card came from another clone returns the old card, and starting it unchecked would reopen finished work → applied: S15 and task 2.3 name a finished card without starting it and check the blockers of an open one.
- R3 Q4,D5 the assumption "a card created a moment ago has no blocking links" does not hold for a replayed create → applied: the assumption and D5 now speak of a card the create returned unstarted, and Non-goals names the hand-added blocker.
- R4 D4 the recent-creates file has no slug and a 60 second life, so "no entry for this slug" says nothing → applied: D4 drops that clause, and Observed says what the file holds.
- R5 Q5,D6,S11 `ProposeContext` also asks `contextProvider` for the issue summary and known fixes, which `finish-propose` does not print → applied: D6 and task 3.2 skip all three with `ProposeContextOpts.WarningsOnly`; no code outside tests sets a context provider.
- R6 S11 `EnsureCardAfter` opens the tracker before the manifest is read, so a linked change may still start a plugin → applied: D6 and task 3.2 read the manifest first, and S11 says the tracker is not opened.
- R7 Q2,S3 `FinishPropose` prints `qrtx change verify: OK` before the later gates, and the plan pinned only the error text → applied: S3 keeps that stdout line.
- R8 Q3,S6 the Kaneo create looks up the client ref inside the plugin, so "without listing" was true only of qrtx's own calls → applied: the Acceptance bullet and S6 name `ListIssues` and `ListOpenIssues` calls from qrtx.
- R9 Q4,D5 hint ruled-out-vs-accepted: Q4 rules out a blocked start while D5 allows a start without the blocker listing → applied: the skip is limited to a card returned unstarted (R2, R3); `tracker start` keeps `checkBlockers`, covers S10.
- R10 Q4,D5 hint ruled-out-vs-accepted on the first Assumption (M1) → applied: the Assumption is reworded as in R3.
- R11 D1 hint all-callers of `ValidateChangeManifest` → not a conflict because its five call sites (`src/core/finish.go` twice, `src/core/change.go`, `src/core/manifest_quality.go`, `src/core/cli/cli.go`) keep the signature and receive the first collected fault, which is today's first error.

## Gaps

- G1 Acceptance the bullet about the next 10 leadhype plans could not be checked before the release, so no task delivered it → applied: moved to Deferred as `propose-faster-check`.
- G2 Validate V1.1 claimed S5 while no test in it ran `ValidateChangeManifest` on a plan with two faults → applied: task 1.1 adds that assertion and covers S5.
- G3 Tasks tests that pin the exact text of a `FinishPropose` error (`src/core/domain_test.go`, `src/core/roadmap_test.go`, `src/core/constitution_test.go`, `src/core/workspace_lock_test.go`) were not read → applied: task 1.4 runs them.
- G4 Tasks the repository tracks no copy of the skill under `.claude`, so only `src/core/skills/sdd-propose/SKILL.md` changes → none: `git ls-files .claude` prints nothing.
- G5 Non-goals the cold review (median 144 s) is now the largest single wait and this change does not shorten it → deferred: `review-faster` in Deferred.
