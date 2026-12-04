```change
name: constitution-proposals
status: planning
packages: []
```

## Why

A speed investigation of four agent sessions (`speed-plan.md`) found rules worth keeping that nothing in qrtx records: Validate lines should be targeted because `finish-apply` re-runs them, edits should use the Edit tool and never be chained with a test run, commit or push, and long test runs belong in the background. Today the only way a rule reaches `sdd/constitution.md` is someone remembering to write it. The approach is to add the first rule, put the agent habits where agents read them, and give qrtx a queue so a session can propose a rule with its evidence and the user accepts or rejects each one in chat.

## User request

Update the qrtx constitution with the insights from the speed investigation, and make that automatic: when a session handles a new rule, qrtx tells the user in chat so the user can accept each rule.

## Acceptance

- `sdd/constitution.md` has a rule that a change's Validate lines are targeted, and `finish-propose` warns on a Validate line that is `go test ./...`.
- `skills/sdd-apply/SKILL.md` tells agents to edit with the Edit tool, never to chain an edit with a test run, commit or push, and to run long test runs in the background.
- A session can queue a proposed rule with its evidence, and the agent relays each pending rule to the user in chat so the user can accept or reject it. Accepting writes the next numbered rule; rejecting records why, so the same rule is not offered again.
- No rule is written without the user's accept.

## Requirements

- Q1 `sdd/constitution.md` SHALL carry Rule 3, "Validate lines are targeted".
- Q2 `finish-propose` SHALL warn, without failing, on a Validate line that runs `go test` over `./...` with none of `-run`, `-short` or `-skip`.
- Q3 `RegressionValidateCommand` SHALL return `go test -short ./...` when no directory is named.
- Q4 `skills/sdd-apply/SKILL.md` SHALL tell agents to edit with the Edit tool, never to chain an edit with a test run, commit or push, and to run long test runs in the background.
- Q5 `qrtx constitution propose` SHALL queue a proposed rule with its evidence in the shared state directory, and refuse a proposal with no evidence, a duplicate, a full queue or an unreadable queue file.
- Q6 `qrtx constitution accept` SHALL write the proposal as the next numbered rule only when given the user's answer, exactly once, and without losing a concurrent accept.
- Q7 `qrtx constitution reject` SHALL record the reason and keep the same rule from being proposed again.
- Q8 `qrtx sync inbox --hook` SHALL tell the session about pending proposals once per hour per proposal, outside the event cap, only in a qrtx project.
- Q9 `skills/sdd-apply/SKILL.md` SHALL tell agents to ask the user one question per pending proposal before running accept or reject.
- Q10 With no proposal pending, `constitution show`, `constitution init` and `sync inbox --hook --brief` SHALL behave as they do today.

## Scenarios

- S1 (Q1) WHEN `qrtx constitution show` runs in this repository THEN it lists `Rule 3: Validate lines are targeted` after Rule 2.
- S2 (Q2) WHEN a plan's Validate line is `` `go test ./... -count=1` `` THEN `finish-propose` prints a `warning:` naming that line to stderr and still exits 0 when the plan is otherwise valid.
- S3 (Q2) WHEN a Validate line is `` `go test ./... -count=1 -run 'Golden'` ``, `` `go test ./cli/ -count=1` `` or `` `go test -short ./...` `` THEN `finish-propose` prints no such warning.
- S4 (Q3) MODIFIES band-reads-prose/S5 WHEN `propose-context` runs on `Show Claude and/or Codex users a pass/fail mark.`, or on any request that names no directory (as `TestURLIsNotAPath` in `propose_score_test.go` does), THEN the regression validate command is `go test -short ./...` and everything else that scenario promises still holds.
- S5 (Q4) WHEN `skills/sdd-apply/SKILL.md` is read THEN it carries the three habits of Q4.
- S6 (Q5) WHEN a session runs `qrtx constitution propose "Validate lines are targeted" --body "<text>" --evidence "<text>"` in one worktree THEN `qrtx constitution list --pending` in another worktree of the same repository lists it as `P1` with its evidence, and `git status` shows nothing new.
- S7 (Q5) WHEN `propose` runs with no `--evidence`, or with a title that matches a pending, accepted or rejected proposal or an existing rule THEN it exits non-zero, names the reason and the match, and queues nothing.
- S8 (Q5) WHEN five proposals are pending and a sixth is proposed THEN it exits non-zero saying the queue is full and naming `constitution list --pending`.
- S9 (Q6) WHEN `qrtx constitution accept P1 --answer "yes, add it"` runs in a repository whose constitution ends at Rule 2 THEN the constitution file gains `## Rule 3: <title>` and the body, `constitution show` lists three rules, and `list` shows P1 as accepted with the answer.
- S10 (Q6) WHEN `accept` runs without `--answer`, on an id that does not exist, or on a rejected proposal THEN it exits non-zero and the constitution file is unchanged.
- S11 (Q6) WHEN `accept P1` runs a second time THEN it exits 0 saying P1 is already accepted and the file gains no second rule.
- S12 (Q6) WHEN two `accept` commands for different proposals run at the same moment THEN the file gains both rules, numbered 3 and 4, and neither write is lost.
- S13 (Q7) WHEN `reject P1 --why "too narrow"` runs THEN P1 is rejected with that reason and a later `propose` of the same title exits non-zero naming the rejection; `reject` without `--why` exits non-zero.
- S14 (Q8) WHEN a session in a qrtx project fires `qrtx sync inbox --hook --brief` and a proposal is pending and was not offered in the last hour THEN the output ends with `Constitution proposals waiting:` and one line per proposal (at most three), and the proposal is marked offered, also when reading the session events fails or the sync lock is busy.
- S15 (Q8) WHEN another session fires the hook within the hour THEN the proposal is not printed again, and after an hour with no decision it is printed again.
- S16 (Q8) WHEN the inbox runs with `--json`, without `--hook`, or outside a qrtx project THEN no proposal text is printed and no proposal is marked offered.
- S17 (Q8) WHEN ten or more session events and a pending proposal are both waiting THEN the output holds the ten event lines, the `…and N more` line and the proposal block.
- S18 (Q9) WHEN `skills/sdd-apply/SKILL.md` is read THEN it tells the agent to ask the user one accept, reject or edit question per pending proposal, to run `accept` only with the user's reply in `--answer`, and never to answer for the user.
- S19 (Q10) WHEN no proposal is pending THEN `sync inbox --hook --brief` prints exactly what it printed before this change, and the existing `constitution show` and `init` tests pass.
- S20 (Q5) WHEN the queue file is malformed THEN `propose` and `list` exit non-zero naming the file and leave it as it is, while the inbox hook prints nothing to stdout and exits 0 (it may write a warning to stderr), and a busy queue lock reports `constitution queue is busy`, not the sync message.
- S21 (Q6) WHEN the repository has no constitution file THEN `accept` exits non-zero pointing at `qrtx constitution init` and the proposal stays pending.

## Decisions

- D1 The queue is `constitution-proposals.json` in the shared state directory (`<git common dir>/sdd/`), with its own lock file. Rejected: a committed file under `sdd/`, because transient proposals would churn every branch and stay invisible to other worktrees until merged; rejected: adding it to `state.json`, because the sync daemon trims and expires that file and `docs/sync.md` tells people to delete it to turn sync off.
- D2 `accept` writes the rule into the working tree's first constitution file and never commits it. When the repository has `sdd/changes/`, `accept` prints a reminder that the edit must travel in an sdd plan, and the skill tells the agent to attach it to one; Rule 1 itself stays enforced by review. Rejected: scaffolding a change on accept, because it creates plan files nobody asked for; rejected: refusing `accept` without an active change, because repositories without sdd plans have no such change to find.
- D3 The user's accept is procedure plus a record: `accept` requires `--answer "<the user's reply>"` and stores it. Rejected: a TTY prompt, because agents run commands without one; rejected: a token the user pastes, because the user does not see hook output.
- D4 A proposal is offered once per hour across all sessions. Rejected: once per session, because every live session would ask the user the same question.
- D5 The proposal block is its own output of at most three one-line entries, outside the 10-event cap, and it is computed apart from the event read so a failing or busy sync state does not hide it. Rejected: sharing the cap, because a busy inbox would starve proposals.
- D6 The warning matches `go test` with `./...` and none of `-run`, `-short`, `-skip`. Rejected: flagging every `./...`, because archived plans use `go test ./... -count=1 -run '…'` to run only named tests; rejected: failing `finish-propose`, because a whole-suite line is sometimes right.
- D7 The regression fallback is `go test -short ./...`, without `-count=1`. Rejected: keeping `go test ./... -count=1`, which defeats the test cache and runs the slowest tests; rejected: a package path, because no directory is known in that case.
- D8 The limits are constants: five pending, three shown, one hour between offers. Rejected: `.sdd.yaml` settings, because nothing asks for them yet.
- D9 The Edit-tool, no-chaining and background-run habits live in the skill, and the constitution gets only Rule 3. Rejected: a constitution rule for them, because a plan cannot show compliance with how an agent edits files.

## Risks

- An agent runs `accept` without asking the user → `--answer` is required and stored, the skill forbids it, and the rule lands uncommitted in the working tree where the PR diff and Rule 1 review it; the CLI cannot prove the user answered, so a wrong accept is caught in review, not blocked.
- Two sessions write the queue or the constitution at once → every write takes the queue lock, and the constitution file is replaced by write-to-temp and rename.
- The hook waits on the lock and delays a prompt → it waits at most a second, then prints nothing and exits 0.
- Proposal spam → evidence is required, near-duplicates are refused, five are pending at most and one is offered per hour.
- The warning fires on a legitimate whole-suite line → it is a warning only.

Deploy: ship the CLI (propose, list, accept, reject and the hook notice) first, then the skill text that tells agents to use it. An older binary ignores the queue file, and a new binary with no queue file prints nothing. The hook command does not change. Skill copies installed in other projects update when `qrtx skills install` runs again.

Rollback: revert the commit. The queue file is ignored by older binaries and can be deleted; an accepted rule stays in the constitution as ordinary text and is removed by editing the file.

## Observed

- `cli/cli.go:584` `runConstitution` has only `show [--json]` and `init [--force]`; `constitution.go` `LoadConstitution` reads rules as the `##` headings of the listed files, and `InitConstitution` writes a three-rule template. No code appends a rule.
- `cli/sync.go:138-171` the `inbox` case prints `Other qrtx sessions since your last prompt:` and one line per event, capped at 10 lines with `--brief` (`limit = 10`); the rest stay unread. `docs/sync.md` says the `UserPromptSubmit` hook runs `qrtx sync inbox --hook --brief` and acts only in qrtx projects.
- `roadmap.go:226` writes `RegressionValidateCommand(...)` into a regression change's Validate line; `propose_failure.go:39` returns `go test ./... -count=1` when no directory is named. `propose_score_test.go:371,411` and `prose_band_test.go:68` assert that string.
- `manifest_quality.go:25` `validateHarnessRE` only checks that a Validate line names a harness; nothing warns about `go test ./...`.
- `skills/sdd-apply/SKILL.md` step 4 already tells agents to write targeted Validate lines (PR #90); the Edit-tool, no-chaining and background-run text is not there yet.
- `sdd/constitution.md` has Rule 1 (every change starts as an sdd plan) and Rule 2 (archive in the implementing PR).
- Existing names the tasks rely on: tests `TestRegressionValidateCommand`, `TestURLIsNotAPath` and `TestProseRequestPlan` assert the regression command; `ConstitutionFiles` returns the constitution files; `ensureTrackerStateDir` returns the shared state directory and `lockWithin` takes a lock with a wait (both in `sync.go` and `tracker_state.go`); `runConstitution` and `constitutionUsage` are in `cli/cli.go`; the `inbox` case of `cli/sync.go` returns through `soft(err)` when the event read fails.
- Existing files this plan edits: `finish.go` (`FinishPropose` prints warnings and then verifies), `propose_failure_test.go`, `propose_score_test.go`, `prose_band_test.go`, `skills/skills_test.go`, `cli/cli_test.go`, `cli/help_test.go`, `cli/sync_test.go`, `manifest_quality_test.go`, `README.md`, `docs/format.md`, `docs/sync.md` and `CHANGELOG.md`.

## Assumptions

- Each qrtx project runs several live sessions at once, all firing the `UserPromptSubmit` hook, so a pending proposal must not be offered by every session.
- The agent, not the user, runs `qrtx constitution accept` after the user answers in chat, so the CLI cannot itself prove the user answered.

## Non-goals

- Copies of the skills already installed in other projects (for example `.claude/skills/` elsewhere) update only on reinstall, not through this change.
- Proposing rules automatically from transcripts: a person or a session names the rule and its evidence.

## Deferred

- A warning from `finish-apply` on a whole-suite Validate line: the plan-time warning in `finish-propose` catches it first.
- `.sdd.yaml` settings for the cap, the offer window and the number shown (D8).

## Tasks

### Phase the targeted-Validate rule and its warning
{: id="phase-01" status="review" file="phases/01-targeted-validate-rule.md"}

### Phase agent habits in the sdd-apply skill
{: id="phase-02" status="review" file="phases/02-agent-habits-skill.md"}

### Phase the constitution proposal queue
{: id="phase-03" status="review" file="phases/03-proposal-queue.md"}

## Validate

- [ ] V1.1 `go test . -run 'TestWholeSuiteValidateWarning|TestRegressionValidateCommand|TestURLIsNotAPath|TestProseRequestPlan' -count=1` covers S2,S3,S4
- [ ] V1.2 `go test . -run TestConstitutionQueue -count=1` covers S6,S7,S8,S9,S10,S11,S12,S13,S20,S21
- [ ] V1.3 `go test ./cli/ -run 'TestConstitutionQueueCLI|TestSyncInboxProposals' -count=1` covers S14,S15,S16,S17,S19
- [ ] V1.4 `go test ./skills/ -run 'TestSkillApplyAgentHabits|TestSkillApplyProposalProcedure' -count=1` covers S5,S18
- [ ] V1.5 manual: `qrtx constitution show` in this repository lists Rule 1, Rule 2 and Rule 3 covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here before any code; D2 keeps an accepted rule from bypassing it only by a reminder, the skill procedure and review, because `accept` cannot tell which plan an edit belongs to.
- C2 Rule 2: archive in the implementing PR → the last step of apply archives `constitution-proposals` on the same branch with the code.

## Review

- R1 S14,D5,K3 the hook returns through `soft(err)` at `cli/sync.go:151` before a proposal block is reached, so a busy sync lock would hide it → changed S14 and D5: the proposal block is computed apart from the event read and printed even when that read fails.
- R2 S20,K3 `soft` writes a warning to stderr and `lockWithin` says "sync state is busy", so "prints nothing" was too strong and the queue lock needs its own message → changed S20: nothing on stdout, a stderr warning allowed, and the queue lock reports `constitution queue is busy`.
- R3 A3,D3 A3 said the user is told in chat, but hook output reaches the session, not the user → changed A3: the agent relays each proposal and asks, as Q9 and S18 say.
- R4 C1,D2 C1 said the accepted edit travels in an sdd plan, but D2 rejects scaffolding one, so nothing forces it → changed D2 and C1: `accept` prints a reminder when `sdd/changes/` exists, the skill tells the agent to attach the edit to a plan, and enforcement is review; refusing without an active change is rejected because repositories without sdd plans have none.
- R5 S4,Q3 `propose_score_test.go` also asserts `go test ./... -count=1` for requests with no path → changed S4 to cover any request naming no directory, including `TestURLIsNotAPath`.
- R6 rollback-vs-no-loss RB,Q6 a revert restores tracked files only, and the queue lives in the git common directory outside them → not a conflict because the queue file is untracked and a revert leaves every concurrent write in place.
- R8 S19 the packet flags that `sync.go:51` tags a `change` field `omitempty`, so a zero value is dropped when that struct is marshalled → not a conflict because S19 compares the text the hook prints with no proposal pending and never marshals a sync event, and this change adds no field to that struct.
- R7 uncited-writer DP,D1 `cli/setup.go:617` `InstallKeep` writes the `.claude/skills` copies, not the queue or the constitution → not a conflict because the two writers touch different data, and DP already says installed copies update on reinstall.
