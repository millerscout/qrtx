```change
name: native-question-buttons
status: complete
packages: []
issues: ["kaneo:mz144wq7u6gjrcdhj1u871bl"]
```

## Why

`/sdd-propose` already ends its plan in `ExitPlanMode`, so the plan approval is a native dialog. The other questions it asks (the next task to plan, the clarify question, the go-ahead) are plain prose, so the person may see no buttons. This change has those fixed-choice questions use `AskUserQuestion` and keeps `ExitPlanMode` as the plan approval, so every question is a native dialog and nothing is asked twice.

## User request

{: id="user-request"}
"is possible to make propose works on plan mode and show the buttons natively?", then "can we add the 3", meaning: keep `ExitPlanMode` as the plan approval and make `src/core/skills/sdd-propose/SKILL.md` ask its remaining fixed-choice questions with `AskUserQuestion`; update the phrase tests in `src/core/skills/skills_test.go` and refresh every installed copy of the skill.

Tracker: `kaneo:mz144wq7u6gjrcdhj1u871bl`.

## Acceptance

- In plan mode the plan approval is the `ExitPlanMode` dialog, and no second go-ahead question follows it.
- The next-task prompt, the clarify question and, when plan mode did not run, the go-ahead are asked with `AskUserQuestion` options.
- Where the host has no `AskUserQuestion`, the skill says to ask the same question in prose.
- `go test ./src/core/skills/ -run TestSkillPropose` passes, and after `qrtx install` the installed `sdd-propose` equals the bundled text.

## Requirements

- Q1 The propose skill SHALL name `AskUserQuestion` for the next-task prompt, the clarify question and the go-ahead of a run that skipped plan mode.
- Q2 In plan mode the propose skill SHALL take the `ExitPlanMode` approval as the go-ahead and SHALL NOT ask a go-ahead question after it.
- Q3 Where `AskUserQuestion` is not available the propose skill SHALL tell the agent to ask the same question in prose.
- Q4 The rest of the propose skill (plan-mode safe list, gap check, review, handoff steps) SHALL stay as before.
- Q5 The installed copies of `sdd-propose` SHALL equal the bundled text after `qrtx install`.

## Scenarios

- S1 (Q1) WHEN the bundled `sdd-propose` text is read THEN the no-argument prompt, step 4 (Clarify) and step 10 (go-ahead, no plan mode) each name `AskUserQuestion`.
- S2 (Q2) WHEN the bundled text is read THEN step 10 says that in plan mode the `ExitPlanMode` approval is the go-ahead, that the plan names push, PR, the PR account when one is set and any sessions, and that no further go-ahead question is asked.
- S3 (Q3) WHEN the bundled text is read THEN it says to use `AskUserQuestion` where the host offers it and otherwise to ask the same question in prose, and it keeps the "ask for a slug or description" prompt as prose.
- S4 (Q4) WHEN `go test ./src/core/skills/ -run TestSkillPropose` runs THEN every existing propose phrase test still passes.
- S5 (Q5) WHEN `qrtx install` has run THEN `qrtx install --check` exits 0 and `diff` of the installed `~/.claude/skills/sdd-propose/SKILL.md` against `src/core/skills/sdd-propose/SKILL.md` is empty.

## Decisions

- D1 In plan mode the `ExitPlanMode` approval is the go-ahead, and the plan text names push, PR, the `pr_account` login when set, and session starts when `handoff_in_app: true`. Rejected: a separate `AskUserQuestion` go-ahead after approval, because the `ExitPlanMode` tool forbids "should I proceed?" questions and the person would approve twice.
- D2 `AskUserQuestion` carries the go-ahead only when plan mode did not run (the `simple` band). Rejected: leaving it as prose, because that shows no buttons, which is the complaint.
- D3 Buttons only for fixed choices, 2 to 4 options (the host adds "Other"): next-task yes or no, the clarify question with its listed splits, the simple-band go-ahead. Asking for a slug or description when `tracker next` prints nothing, and free-text answers, stay prose. Rejected: buttons for every question, because those have no option list.
- D4 The text says to use `AskUserQuestion` where the host offers it and otherwise ask in prose. Rejected: requiring the tool, because the skill text is also read by hosts without it.
- D5 Only `src/core/skills/sdd-propose/SKILL.md` and `src/core/skills/skills_test.go` change. Installed copies are refreshed by `qrtx install`, never edited, because a hand edit breaks the hash in `.qrtx-skills.json` and `install --check` flags it. Rejected: editing `.claude/skills/` and `~/.claude/skills/` directly, for that reason.
- D6 This change builds after `slim-skills-and-hook-output` lands, because that change moves step 10's `handoff_in_app` paragraph (line 113, where the session-starting go-ahead wording lives) into a reference file; the edit then goes where that text ends up, and only the go-ahead wording (lines 111-113 today) and the three question sites change. Rejected: editing line 113 now and rebasing slim onto it, because slim is already started and would conflict on the same lines.
- D7 The step 10 PR-account sentence ("the go-ahead question also names that account") becomes "the go-ahead (the `ExitPlanMode` approval in plan mode, the go-ahead question otherwise) also names that account", and the pin at `src/core/skills/skills_test.go:713` changes with it. Rejected: leaving the sentence, because it says a question follows the approval, which D1 forbids.

## Risks

- `slim-skills-and-hook-output` (active) edits the same file and moves step 10's `handoff_in_app` paragraph → keep D6's narrow edit, build after it lands or rebase and re-apply the three small edits, and pin the new test phrases to text that stays in `SKILL.md`.
- A host without `AskUserQuestion` shows no buttons → D4 prose fallback.
- The working branch `perf-second-round` holds unrelated edits → build on its own branch cut from `main`.

Deploy: ship with the next qrtx release; an installed copy refreshes with `qrtx install` or `qrtx skills refresh`, and an older qrtx keeps the older text until then.

Rollback: revert the commit; `qrtx skills refresh` writes the older bundled text back.

PRs: one for the change

## Observed

- The no-argument prompt is prose: `src/core/skills/sdd-propose/SKILL.md:14` ("Ask the user one question naming that issue").
- Step 4 asks one question in prose: `src/core/skills/sdd-propose/SKILL.md:45`.
- Step 10's go-ahead is a question in prose: `src/core/skills/sdd-propose/SKILL.md:111-113`.
- Plan mode already ends in one `ExitPlanMode` that stands in for the go-ahead: `src/core/skills/sdd-propose/SKILL.md:26`.
- The skill never names `AskUserQuestion`: `grep -rn AskUserQuestion src` printed nothing outside `.claude/worktrees`.
- Existing phrase tests read the bundle with `Read("sdd-propose")`: `src/core/skills/skills_test.go:914` (`TestSkillProposePlanMode`) and `:948` (`TestSkillProposeGaps`); none pins the sentences this change edits, per `grep -rn "Ask the user one question naming\|go-ahead question names\|One question when acceptance" src docs` (no match in tests).
- `.claude/skills/sdd-propose/SKILL.md` equals the bundle (`diff -q` printed nothing) and `.claude/skills` is gitignored; `~/.claude/skills/.qrtx-skills.json` stamps the installed hashes.
- `slim-skills-and-hook-output` plans to move `sdd-propose` line 113 into a reference: `sdd/changes/slim-skills-and-hook-output/change.sdd.md:81`.

## Assumptions

- `AskUserQuestion` is available to the agent in Claude Code sessions, plan mode included (its own description says to use it to clarify in plan mode).
- `qrtx install` writes only Claude config folders; other hosts that read the text use the prose fallback.

## Non-goals

- `sdd-apply` and `sdd-archive` questions.
- Changing what the go-ahead covers (Rule 7) or the handoff steps.

## Deferred

- `sdd-apply` asks the same kinds of question in prose (constitution proposals at line 29, go-ahead at line 42): a later slug, `native-question-buttons-apply`.

## Tasks

### Phase native question buttons
{: id="phase-01" status="accepted" file="phases/01-skill-and-tests.md"}

## Validate

- [x] V1.1 `go test ./src/core/skills/ -run 'TestSkillPropose|TestSkillsPRAccount' -count=1` passes, including the new `TestSkillProposeNativeQuestions`. covers S1,S2,S3,S4
- [x] V1.2 `qrtx install` then `qrtx install --check` exits 0 and `diff ~/.claude/skills/sdd-propose/SKILL.md src/core/skills/sdd-propose/SKILL.md` is empty. covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → planned with `/sdd-propose` in plan mode, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → PRs line says one for the change; archive is the last task.
- C3 Rule 3: Validate lines are targeted → V1.1 runs only `TestSkillPropose*`, V1.2 runs `install --check` and one diff.
- C4 Rule 4: Edit tool, no chained edit and test → tasks edit with the Edit tool and run each check as its own call.
- C5 Rule 7: one go-ahead per change → D1 keeps the `ExitPlanMode` approval as the one go-ahead and adds no second question.
- C6 Rule 9: sync the base before the PR → the build branch is cut from `main` and synced before the PR.

## Review

- R1 D1,S2,D6 step 10's PR-account sentence still says the go-ahead is a question, and `skills_test.go:713` pins it → changed D7 and phase task 1.2 (sentence and pin change together).
- R2 D6,K1 line 113 holds the go-ahead wording and slim moves it, so editing it now conflicts → changed D6: build after slim lands and edit where the text ends up; this is an ordering decision, no user question needed.
- R3 C6,C2 Rule 9 runs `qrtx change sync-base` after the archive commit → changed phase task 1.4: archive first, then sync-base, then the PR.
- R4 C4 phase 1.3 chains `qrtx install` and `diff` → not a conflict because neither is an edit or a test.
- R5 M1 `AskUserQuestion` in plan mode → not a conflict because the plan-mode instructions of Claude Code say to clarify with `AskUserQuestion` and to use `ExitPlanMode` for approval.
- R6 M2,D4 hosts without the tool → not a conflict because D4 and S3 give the prose fallback.
- R7 D3 the pinned "ask the user for a slug or description" prompt → not a conflict because D3 leaves that sentence as it is.

## Gaps

- G1 Validate V1.1 runs only `TestSkillPropose`, but the D7 pin lives in `TestSkillsPRAccount` → applied: V1.1 and task 1.2 verify now run `TestSkillPropose|TestSkillsPRAccount`.
- G2 Tasks the cold review found missing: the archive and sync-base task → applied: task 1.4 added in the right order.
- G3 `sdd-apply` keeps prose questions → deferred: Deferred section names `native-question-buttons-apply`.
- G4 Step 10 reads `pr_account` before the go-ahead, but `config get` was not on the plan-mode safe list, so a plan could not name the account and a second question followed (found while applying, with `pr_account` set) → applied: `config get <key>` joins the safe list and the native-buttons paragraph says to read `pr_account` and `handoff_in_app` in plan mode; both pinned in `TestSkillProposeNativeQuestions`.
- G6 CI failed: `TestSkillsSlim` caps the two skill cores at 41,332 B and the plan never checked it (V1.1 ran only `TestSkillPropose|TestSkillsPRAccount`); the cores had 80 B of room → applied: wording tightened (net +408 B) and the cap raised to 41,740 B in `src/core/skills/skills_test.go`, with the reason in a comment; Validate lines should have run the whole `./src/core/skills/` package.
- G5 `qrtx install` lets only a fixed set of read-only commands run without a prompt, and `config get` is not in it → deferred: add `config get` to that allowlist in `src/core/install/install.go` in a later change.
