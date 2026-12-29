```change
name: apply-native-question-buttons
status: complete
packages: []
issues: ["kaneo:ihburpc32d8sxoxaeb57m4ng"]
```

## Why

`native-question-buttons` (PR 297) made `/sdd-propose` ask its fixed-choice questions with `AskUserQuestion`. `/sdd-apply` still asks the go-ahead, each constitution proposal and the Orca launch-line question in prose, so the person may see no buttons for them. This change gives those three questions options and keeps the open questions in prose.

## User request

{: id="user-request"}
"plan the sdd-apply buttons follow-up", the backlog card `kaneo:ihburpc32d8sxoxaeb57m4ng`: make `src/core/skills/sdd-apply/SKILL.md` (and its `references/handoff.md`) ask fixed-choice questions with `AskUserQuestion`, with a prose fallback, keeping `src/core/skills/skills_test.go` pins in step and the installed copy refreshed.

Tracker: `kaneo:ihburpc32d8sxoxaeb57m4ng`

## Acceptance

- The go-ahead (when apply must ask it), each constitution-proposal question and the launch-line question are asked with `AskUserQuestion` options.
- Where the host has no `AskUserQuestion`, the skill says to ask in prose.
- The existing pinned wording is kept, so no existing pin changes.
- `go test ./src/core/skills/ -count=1 -short` passes and, after `qrtx install`, the installed `sdd-apply` equals the bundled text.

## Requirements

- Q1 The `sdd-apply` skill SHALL name `AskUserQuestion` for the go-ahead, each constitution proposal and the launch-line question.
- Q2 The constitution-proposal question SHALL offer Accept, Reject and Edit and SHALL record only what the user chose or typed.
- Q3 Where `AskUserQuestion` is not available the skill SHALL say to ask in prose, and a question with no fixed options SHALL stay prose.
- Q4 The existing pinned wording of the skill SHALL stay as it is.
- Q5 The installed copy of `sdd-apply` SHALL equal the bundled text after `qrtx install`.

## Scenarios

- S1 (Q1) WHEN the bundled `sdd-apply` text and `references/handoff.md` are read THEN the go-ahead (line 29), the constitution proposals (line 30) and the launch-line question each name `AskUserQuestion`.
- S2 (Q2) WHEN the constitution-proposal sentence is read THEN it lists the options Accept, Reject and Edit, keeps `--answer "<the user's reply>"`, `reject <id> --why` and "Never answer for the user", and asks a second question for the reason on a Reject.
- S3 (Q3) WHEN the bundled text is read THEN it says to ask in prose where the host has no `AskUserQuestion`, and the Decision-proved-wrong and rule-breaking questions are not given options.
- S4 (Q4) WHEN `go test ./src/core/skills/ -count=1 -short` runs THEN every existing test passes with its pins unchanged.
- S5 (Q5) WHEN `qrtx install` has run THEN `qrtx install --check` exits 0 and `diff` of `~/.claude/skills/sdd-apply/SKILL.md` against `src/core/skills/sdd-apply/SKILL.md` is empty.

## Decisions

- D1 Each of the three questions gets an `AskUserQuestion` clause added to its existing sentence. Rejected: rewording the questions, because that breaks the pins (`one accept, reject or edit question per proposal`, `the go-ahead question names that account`) and spends size for nothing.
- D2 Constitution proposals: one `AskUserQuestion` question per proposal (a call takes up to four, so batch four at a time), options Accept, Reject, Edit; a Reject asks one more question for the reason. The run uses `qrtx constitution accept <id> --answer "<the user's reply>"`, `reject <id> --why "<reason>"` or, for Edit, `qrtx constitution edit <id> --body "<the user's text>"`, with what the user picked or typed. Rejected: one combined question for all proposals, because each needs its own ID, title and rule text.
- D3 The go-ahead is one Yes or No question naming push and PR, the PR account when one is set, and sessions when `handoff_in_app` is on. Rejected: skipping the question, because Rule 7 requires the go-ahead to be named when it was not given.
- D4 Prose stays for open questions: a Decision that proves wrong, a task that would break a constitution rule, an account that is not logged in. The skill says once to ask in prose where the host has no `AskUserQuestion`. Rejected: buttons for every question, because those have no option list.
- D5 Only `src/core/skills/sdd-apply/SKILL.md`, `src/core/skills/sdd-apply/references/handoff.md` and `src/core/skills/skills_test.go` change, plus a changelog fragment. Installed copies are refreshed by `qrtx install`, never by hand. Rejected: editing `~/.claude/skills/`, because a hand edit breaks the hash in `.qrtx-skills.json`.
- D6 This change builds after `per-file-skill-size-limits` lands and touches no size cap. Rejected: raising the combined cap again, because that change replaces it with 19,000 B for `sdd-apply`, which leaves room for the 600 B added here.

## Risks

- The older `qrtx` on `PATH` rewrites the installed skills at session start, so the newer text can disappear from the installed copy until a release holding it is installed (this session loaded `sdd-propose` without the PR 297 wording) → say it in the PR; the person runs `qrtx update` once v0.11.102 or a later release holds the change.
- `per-file-skill-size-limits` edits the size test in `skills_test.go` and the unmerged `wait-for-blockers` may edit `sdd-apply` step 1 → build after them and rebase; this change touches different lines.
- A host without `AskUserQuestion` shows no buttons → D4 fallback.
- The whole `./src/core/skills/` package, not a filter, is the check, because `native-question-buttons` failed CI on a size test a filter skipped → V1.1 runs the package.

Deploy: ship with the next qrtx release; installed copies refresh on `qrtx install` or `qrtx skills refresh`.

Rollback: revert the commit; `qrtx skills refresh` writes the older bundled text back.

PRs: one for the change

## Observed

- The go-ahead is asked in prose: `src/core/skills/sdd-apply/SKILL.md:29` ("or ask once naming both") and the PR-account paragraph at `:43` ("the go-ahead question names that account").
- The constitution question is prose: `src/core/skills/sdd-apply/SKILL.md:30` ("ask the user one accept, reject or edit question per proposal").
- The launch-line question is prose: `src/core/skills/sdd-apply/references/handoff.md:17` ("ask the user once whether to start the session with that line").
- `sdd-apply` never names `AskUserQuestion`: `grep -n AskUserQuestion src/core/skills/sdd-apply/SKILL.md` printed nothing on `origin/main` at 7b0e953.
- Pins that must hold: `src/core/skills/skills_test.go:813` (`the go-ahead question names that account`), `:1001-1004` (`Constitution proposals waiting:`, `one accept, reject or edit question per proposal`, `Never answer for the user`).
- Size: `sdd-apply/SKILL.md` is 16,226 B; `sdd/changes/per-file-skill-size-limits/change.sdd.md` plans 19,000 B for it.

## Assumptions

- `AskUserQuestion` takes two to four options per question and up to four questions per call, and adds an "Other" answer itself.
- The plan's go-ahead already covers push and PR here, so apply asks the go-ahead question only when a session starts without one.

## Non-goals

- `sdd-archive` and the `qrtx` Go code.
- Changing what the go-ahead covers (Rule 7).

## Deferred

- `qrtx install` letting `config get` run without a prompt: `kaneo:g5fag3ntsaiekla96etqpj4m`.

## Tasks

### Phase apply native question buttons
{: id="phase-01" status="accepted" file="phases/01-skill-and-tests.md"}

## Validate

- [x] V1.1 `go test ./src/core/skills/ -count=1 -short` passes, including the new `TestSkillApplyNativeQuestions`. covers S1,S2,S3,S4
- [x] V1.2 `qrtx install --check` exits 0 and `diff ~/.claude/skills/sdd-apply/SKILL.md src/core/skills/sdd-apply/SKILL.md` is empty. covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → planned with `/sdd-propose` in plan mode, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → task 1.5 archives in the same branch; PRs line says one for the change.
- C3 Rule 3: Validate lines are targeted → V1.1 runs the one package, V1.2 one install check and one diff.
- C4 Rule 4: Edit tool, no chained edit and test → tasks edit with the Edit tool and run each check as its own call.
- C5 Rule 7: one go-ahead per change → D3 keeps one go-ahead question, and this plan's approval is that go-ahead.
- C6 Rule 9: sync the base before the PR → task 1.5 runs `qrtx change sync-base` after the archive.
- C7 Rule 5: long test runs go in the background → V1.1 runs one package that finishes in well under a minute (`go test ./src/core/skills/` took 0.1 s on the last change); if it ever takes over a minute it runs in the background.

## Review

- R1 D2,Q2,S2 the Edit option had no command → changed D2: Edit runs `qrtx constitution edit <id> --body "<the user's text>"`, and task 1.1 and S2 keep the edit command in the sentence.
- R2 K1,S5 an older `qrtx` on PATH could make the install check fail → not a conflict because V1.2 and task 1.4 run `qrtx install` and `--check` with the binary built from this change; the PR says so.
- R3 K2,D6,D5 ordering and the shared `skills_test.go` → not a conflict because D6 and K2 agree and the rebase point is expected.
- R4 K3,D4,S3 a host without the tool → not a conflict because D4 and S3 give the prose fallback.
- R5 K4,A4,C3 the whole package as one check → not a conflict because it is one target under Rule 3.
- R6 Rule 5 no C line covered it → changed: C7 added.
- R7 D1,Q4,S1 the launch-line sentence in `references/handoff.md` line 17 is hash-pinned → applied: the clause is a new `**Launch-line question:**` line after it; D1's reasoning (keep pins) holds and no rejected option was used.

## Gaps

- G1 Tasks: the edit command for the Edit option is only in D2 → applied: task 1.1 now says to keep the edit command in line 30.
- G2 Scenarios: a host without `AskUserQuestion` is covered by S3 only through the text → none: the skill has no code path to test, so reading the text is the check.
- G3 Opportunities: `config get` for plan mode → deferred: `kaneo:g5fag3ntsaiekla96etqpj4m` under Deferred.
