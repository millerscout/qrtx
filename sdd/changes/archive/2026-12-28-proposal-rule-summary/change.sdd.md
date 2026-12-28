```change
name: proposal-rule-summary
status: complete
packages: []
issues: ["kaneo:inaztq0myxdfj35z99qx443g"]
```

## Why

A constitution proposal is shown as a bare ID (`P1`, `P2`). The user cannot tell which rule it stands for and has to ask ("what is p1?") before they can accept, reject or edit it. Every place that names a proposal must carry its title and a one-line summary of the rule, and the agent must put the rule text in the question. A reworded proposal also cannot reuse its title today, so a pending or rejected proposal needs an edit path.

## User request

{: id="user-request"}
Show a summary whenever a constitution proposal is referred to by ID.

- `qrtx constitution propose` prints `queued P2: <title>`, and `qrtx constitution list --pending` prints ID, title and evidence but not the body (the rule text being accepted).
- Any place that names a proposal to the user shows the ID with its title and a one-line summary of the rule. `constitution list --pending` also prints the body.
- The agent instructions (`/sdd-apply` and the `Constitution proposals waiting:` hook) say: never cite a proposal by ID alone; include the rule text in the accept/reject/edit question. Example: "Do you accept P2, *Specialize base buildings*: new production buildings specialize a base type (factory, depot, farm, plant)?"
- Smaller: after rejecting a proposal to reword it, `propose` with the same title fails (`matches P1 (rejected)`). A way to edit or replace a pending proposal would avoid that.

Tracker: `kaneo:inaztq0myxdfj35z99qx443g`

## Acceptance

- `qrtx constitution propose "T" --body "B…" --evidence E` prints `queued P<n>: T — <one-line summary of B>` (no summary when the body was left out and defaults to the title).
- `qrtx constitution list` (and `--pending`) prints the full body of each proposal under its title; `--json` is unchanged.
- The `Constitution proposals waiting:` hook lines read `- P1 <title> — <one-line summary> (evidence: …)` and the notice ends with a line telling the agent never to cite a proposal by ID alone.
- `accept` and `reject` print the proposal title next to the ID.
- `/sdd-apply` says to put the ID, title and rule text in the accept, reject or edit question, with the example shape above.
- A pending or rejected proposal can be reworded with `qrtx constitution edit <id> [--title T] [--body B] [--evidence E]` and keeps its ID; the duplicate error for a same-title `propose` names `edit`.

## Requirements

- Q1 `constitution propose`, `list`, `accept`, `reject` and the hook notice SHALL name a proposal by ID, title and a one-line summary of the rule, never by ID alone.
- Q2 `constitution list` SHALL print the proposal body.
- Q3 The `/sdd-apply` skill and the hook notice SHALL tell the agent to put the rule text in the accept, reject or edit question.
- Q4 `constitution edit` SHALL replace the title, body or evidence of a pending or rejected proposal under the queue lock, and reopen a rejected one.
- Q5 The existing queue behaviour SHALL stay: `--json` output, the one-hour offer window, the cap of three offered lines, the duplicate checks, and a saved queue that older binaries still read.

## Scenarios

- S1 (Q1) WHEN `propose "Specialize base buildings" --body "New production buildings specialize a base type (factory, depot, farm, plant)." --evidence e` runs THEN stdout is `queued P1: Specialize base buildings — New production buildings specialize a base type (factory, depot, farm, plant).`
- S2 (Q1) WHEN the body is longer than one line or 120 characters THEN the summary is its first line cut at 120 characters with `...`, and WHEN the body was omitted (it equals the title) THEN no summary follows the title.
- S3 (Q1) WHEN the hook offers a pending proposal THEN its line starts `- P1 <title>` and carries the summary and the evidence on that one line, and the notice's last line says never to cite a proposal by ID alone.
- S4 (Q1) WHEN `accept P1 --answer …` or `reject P1 --why …` succeeds THEN the output names `P1` and its title.
- S5 (Q2) WHEN `list --pending` runs with a pending proposal THEN the output shows ID, title, evidence and the whole body, and `list --json` keeps the same fields as before.
- S6 (Q3) WHEN the shipped `sdd-apply` skill is read THEN it tells the agent never to cite a proposal by ID alone and to include the title and rule text in the question.
- S7 (Q4) WHEN `edit P1 --body "new" --title "New title"` runs on a pending proposal THEN `list` shows the new title and body under `P1` and no second proposal is created.
- S8 (Q4) WHEN `edit P1 …` runs on a rejected proposal THEN it becomes pending again, its `why` is cleared, and the hook can offer it.
- S9 (Q4) WHEN `edit` targets an accepted proposal, an unknown ID, no field, or a title that matches another proposal or an existing rule THEN it exits non-zero with a message and changes nothing.
- S10 (Q4) WHEN `propose` is run with the title of an existing pending or rejected proposal THEN the error still reads `matches P1 (rejected)` and adds that `constitution edit P1` rewords it.
- S11 (Q5) WHEN `edit` runs while another process holds the queue lock for longer than a second THEN it fails with `constitution queue is busy` and the file is unchanged.

## Decisions

- D1 The summary is the first non-empty line of the body, cut at 120 characters, computed when shown and never stored. Rejected: a stored `summary` field because it adds a migration for no gain, and an LLM-written summary because the output must be deterministic.
- D2 `edit` reopens a rejected proposal and keeps its ID. Rejected: allowing `propose` to reuse a rejected title because it would hide the earlier reject reason and let the same rule cycle without a trace.
- D3 `edit` refuses an accepted proposal, because accept already wrote the rule into the constitution file. Rejected: editing the written rule from the queue because the rule file is edited in an sdd plan (Rule 1).
- D4 The never-cite-by-ID line goes in the hook notice as its last line. Rejected: changing the header line, because tests and consumers match `Constitution proposals waiting:` exactly.
- D5 The offer window is not reset by `edit` on a pending proposal, and `edit` of a rejected one clears `OfferedAt`. Rejected: always resetting, because a typo fix would re-offer a proposal within the hour.

## Risks

- A hook consumer that counts the notice lines sees one more line → the existing line-count test is updated in this change, and the extra line is only the instruction.
- `edit` writes a queue that older binaries read → no field is added or renamed, so old binaries read it as before.

PRs: one for the change

Deploy: n/a (the queue file keeps its format; the binary and the skill files ship together, and `qrtx` refreshes installed skills).

Rollback: n/a (revert the PR; queue files stay valid for the old binary because no field changes).

## Observed

- `src/core/cli/cli.go:1040` prints `queued %s: %s` (ID and title only), and `cli.go:1055` prints `evidence:` but never `p.Body` for `list`.
- `src/core/constitution_queue.go:136` returns `propose: %q matches %s (%s)` for any same-title proposal, including a rejected one; the body defaults to the title at `constitution_queue.go:122`.
- `src/core/constitution_queue.go:293` builds the hook line `- %s %s (evidence: %s)` with no body; the header `Constitution proposals waiting:` is printed at line 306.
- `src/core/cli/sync_test.go:249` expects `P1 Alpha rule` in the hook output and `:277` expects exactly 14 lines ending in the `- P1 ` line (`TestSyncInboxProposalsAfterCappedEvents`).
- `src/core/skills/sdd-apply/SKILL.md:30` says to ask one accept, reject or edit question per proposal without saying what the question holds; `skills_test.go:930` (`TestSkillApplyProposalProcedure`) pins the current text.
- `src/core/cli/cli.go:26` holds `constitutionUsage`, checked by the help tests in `cli/help_test.go`.
- `TestConstitutionQueueCLI` (`src/core/cli/cli_test.go:192`) drives `propose`, `list`, `accept` and `reject`; `docs/format.md` and `docs/sync.md` document the constitution section and the hook table, and `CHANGELOG.md` has one entry per change.

## Assumptions

- A body is a short rule text; the first line is a fair one-line summary.
- `edit` takes the same `--body` and `--evidence` flags as `propose`, plus `--title`.

## Non-goals

- Editing or deleting an accepted rule in `sdd/constitution.md`.
- Changing the queue file format, the cap of five pending, or the one-hour offer window.
- A `delete` command for proposals.

## Deferred

None.

## Tasks

### Phase proposal summary, body in list, edit command and agent text
{: id="phase-01" status="accepted" file="phases/01-proposal-summary.md"}

## Validate

- [x] V1.1 `go test ./ -run 'TestProposalSummary|TestConstitutionQueue' -count=1` from `src/core` covers S1,S2,S7,S8,S9,S10,S11
- [x] V1.2 `go test ./cli/ -run 'TestConstitutionQueueCLI|TestSyncInboxProposals|TestConstitutionHelp' -count=1` covers S3,S4,S5
- [x] V1.3 `go test ./skills/ -run TestSkillApplyProposalProcedure -count=1` covers S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/proposal-rule-summary/` and implemented with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`; the archive travels in the same PR.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 each name one test pattern in one package.
- C4 Rule 4: Agents edit with the Edit tool → every task is an Edit, with no edit chained to a test or commit.
- C5 Rule 5: Long test runs go in the background → the Validate lines are targeted and short; the full suite is not run (CI runs it).

## Review

- R1 D1 the hint lists `sdd/changes` users (scripts, `change.go`, `compact.go`, `evidence.go`) → not a conflict because the plan touches the proposal queue file `constitution-proposals.json` in the tracker state dir, not `sdd/changes`; none of them read it.
- R2 D1 the summary is computed when shown → not a conflict because no stored field changes, so other readers of the queue file are unaffected.

## Gaps

- None: checked each Acceptance bullet against a task and a scenario.
