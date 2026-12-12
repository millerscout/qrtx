```change
name: propose-gap-check
status: complete
packages: []
```

## Why

After the first green `finish-propose`, an agent is told (step 9 of `src/core/skills/sdd-propose/SKILL.md`) to check the plan for gaps, improvements, oversights and opportunities and fix it. Today that check leaves no trace: the plan does not show it ran or what it found, and `finish-propose` cannot tell a plan that got the check from one that skipped it. The approach: a `## Gaps` section in `change.sdd.md`, written after the first run, validated when present and flagged when absent, the same way `## Review` already works. The project copy of the skill (`.claude/skills`, dated Nov 27) also lacks step 9, so the change ends with a skills refresh.

## User request

{: id="user-request"}
"Do check propose to check for gaps, opportunities, improvements and oversights and add to the plan after the first run `/sdd-propose`. That is a change on the propose pipeline." The user was told step 9 already exists as prose, and answered "do use qrtx propose for that", so this change is planned with the propose flow itself.

## Acceptance

- After the first `qrtx change finish-propose`, a plan can hold a `## Gaps` section with one `G<n>` line per finding (section concerned, finding, and `→ applied`, `deferred` or `none`), or `None: <what was checked>`.
- `finish-propose` exits 0 for a valid `## Gaps` section, and exits non-zero naming the line for a line with no `→`, no kind, or an unfilled placeholder.
- `finish-propose` on a plan with no `## Gaps` still exits 0 and prints one warning on stderr, except for the `simple` band; stdout still ends with the score JSON.
- Plans already in `sdd/changes/` and `sdd/changes/archive/` still verify.
- Step 9 and step 10 of the `sdd-propose` skill tell the agent to write `## Gaps` and re-run `finish-propose`, and step 6b says a gap fix that adds a claim needs `review-packet` again.

## Requirements

- Q1 The plan format SHALL accept an optional `## Gaps` section that records each gap-check finding and what became of it.
- Q2 `finish-propose` SHALL reject a malformed `## Gaps` section and name the offending line.
- Q3 `finish-propose` SHALL leave plans without `## Gaps` passing, warning once, and SHALL stay silent for the `simple` band.
- Q4 The skill SHALL tell an agent to write `## Gaps` after the first green run and to re-run `finish-propose` until it exits 0.

## Scenarios

- S1 (Q1) WHEN a plan holds `- G1 Scenarios no case for an empty input → applied: added S9` THEN `finish-propose` exits 0 and prints no gap warning.
- S2 (Q1) WHEN a plan holds `- None: re-read every section, no finding` under `## Gaps` THEN `finish-propose` exits 0 and prints no gap warning.
- S3 (Q2) WHEN a `G` line has no `→`, or no `applied`, `deferred` or `none` after it THEN `finish-propose` exits non-zero and the error names that line.
- S4 (Q2) WHEN `## Gaps` still holds the scaffold placeholder text THEN `finish-propose` exits non-zero and says to record the findings.
- S5 (Q3) WHEN a plan has no `## Gaps` and is not in the `simple` band THEN `finish-propose` exits 0 and stderr holds one `gap check not recorded` warning, and stdout's last line is the score JSON.
- S6 (Q3) WHEN a plan in the `simple` band has no `## Gaps` THEN stderr holds no gap warning.
- S7 (Q3) WHEN an archived change without the section is verified THEN it passes unchanged.
- S8 (Q4) WHEN the `sdd-propose` skill text is read THEN step 9 names `## Gaps` and the re-run, step 6b names re-running `review-packet`, and `TestSkillProposePlanMode` still passes.

## Decisions

- D1 `## Gaps` is optional and absence only warns. Rejected: a hard gate, because every existing change, the `simple` band and the scaffold (which cannot hold a TBD for a step that runs after the first pass) have no section.
- D2 Findings are `G<n>` bullets in the plan. Rejected: one `needs user:` task per finding, because most findings are applied at once and a task would block `finish-apply`.
- D3 Only the format is checked, not the quality of a finding. Rejected: a mechanical gap detector in Go, a larger change that goes to Deferred.
- D4 The section sits after `## Review` and `deferredPromise` is not reused. Rejected: reusing it, because it reads claim ids of the Review format; a `deferred` line names its target in free text.

## Risks

- An older qrtx does not know `## Gaps` and folds it into the section before it, so it rejects a plan that carries one (seen with v0.11.42 while planning this change) → ship the release first, let `qrtx skills refresh` and self-update move the users, and keep `## Gaps` optional so no plan needs it until the agent writes it; task 1.1 adds a test that a plan without it still verifies.
- The `simple` band is detected with `proposeBand`, which needs the request and acceptance text → reuse the call already made in `proposePhasesReady` (`src/core/finish.go`), and test S6.
- A gap fix that adds a claim can leave a new Review hint unanswered → step 6b says to re-run `review-packet`, and `finish-propose` already fails on an unanswered hint.
- The score JSON golden tests may change if a `Gaps` count is added → no count is added in this change (Deferred).

PRs: one for the change

Deploy: release the qrtx that knows `## Gaps` before any skill text tells an agent to write it (the skill text ships in the same binary); a plan that carries the section is then read only by that version or newer.

Rollback: revert the commit; a plan that already carries `## Gaps` must have the section removed (or folded into `## Review` as R lines) before an older qrtx can verify it.

## Observed

- `src/core/skills/sdd-propose/SKILL.md` step 9 is the gap check as prose; `git log -S "Gap check"` shows it landed in `3641e24` (v0.11.34). The copy `/Users/aurora/projects/mimile/.claude/skills/sdd-propose/SKILL.md` has 0 matches for "Gap check"; `~/.claude/skills/sdd-propose/SKILL.md` has 1.
- `qrtx change list` prints `note: the sdd skills here are from an older qrtx ... run: qrtx skills refresh`.
- `src/core/review.go:590` `validateReviewSection` is the model: TBD check, bullet check, `→` check; wired from `src/core/spec_sections.go:212`; `specSectionHeadings` at `src/core/spec_sections.go:244`; section id switch at `src/core/roadmap.go:745`.
- `src/core/finish.go` `FinishPropose` prints warnings to stderr and ends with the score JSON on stdout; `proposePhasesReady` already derives the band with `proposeBand`.
- `qrtx change propose-context --change propose-gap-check` printed `score: context`, `pr_mode: change`, no overlap (the other active change, `docs-page-ux`, touches `docs_html.go`, not these files).
- `src/core/skills/skills_test.go:391` holds `TestSkillProposePlanMode`.
- Names this change adds (none exist yet): `validateGapsSection` in `src/core/review.go`, the tests `TestGapsValidate`, `TestGapsFinish`, `TestGapsWarning`, `TestGapsRemovePlaceholder` in `src/core/finish_test.go`, `TestSkillProposeGaps` in `src/core/skills/skills_test.go`, and the file `changelog.d/propose-gap-check.md`.

## Assumptions

- The user wants the findings written into the plan, as the request says ("add to the plan"), and a warning rather than a hard gate; the question about a hard gate got the answer "do use qrtx propose for that".
- The installed `qrtx` v0.11.42 does not run the new check; the new code is tried with `go run ./src/qrtx`.

## Non-goals

- No mechanical gap detector and no `gap-packet` command.
- No change to `sdd-apply`, `sdd-archive`, the score bands or the score JSON.

## Deferred

- `qrtx change gap-packet`: mechanical hints for the gap check (an Acceptance bullet no task cites, a requirement category with no scenario). Slug `propose-gap-packet`.
- A `Gaps` count in the plan diagnostics next to `ReviewFindings`.

## Tasks

### Phase 1 Record the gap check in the plan

- [x] 1.1 In `src/core/review.go` add `validateGapsSection` (placeholder, bullet, `G<n>` or `None`, `→`, kind `applied`, `deferred` or `none`), call it from `src/core/spec_sections.go:212` beside `validateReviewSection`, and add `Gaps` to `specSectionHeadings` and the section list of `src/core/roadmap.go`; verify: `go test -run TestGaps ./src/core`; covers S1,S2,S3,S4,S7
- [x] 1.2 In `src/core/finish.go` print the `gap check not recorded: run the gap check, then add ## Gaps and re-run finish-propose` warning to stderr when `## Gaps` is absent and the band is not `simple` (it reads as a next step, since the first run always precedes the check); verify: `go test -run TestGapsWarning ./src/core`; covers S5,S6
- [x] 1.3 In `src/core/skills/sdd-propose/SKILL.md` change steps 6b, 9 and 10 to name `## Gaps`, the re-run and `review-packet`, and in `src/core/skills/skills_test.go` add `TestSkillProposeGaps`; verify: `go test -run TestSkillPropose ./src/core/skills`; covers S8
- [x] 1.4 Add `changelog.d/propose-gap-check.md`, run `qrtx skills refresh` in `/Users/aurora/projects/mimile` (outside this repo, so not part of the PR), and write this change's own `## Gaps`; verify: `scripts/changelog-collect.sh --check`; covers S8

## Validate

- [x] V1.1 `go test -run TestGaps ./src/core`; covers S1,S2,S3,S4,S5,S6,S7
- [x] V1.2 `go test -run TestSkillPropose ./src/core/skills`; covers S8

## Constitution

- C1 Rule 1: sdd plans with sdd → planned here with `qrtx change new` and `propose-context`, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use `-run` filters.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task is edited with the Edit tool and tested alone.
- C5 Rule 5: Long test runs go in the background → V1.2 runs in the background.
- C6 Rule 6: Leave no empty or useless folders → no folder is added; tests go in existing files.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's acceptance of this plan is the go-ahead; the phase is `review` until then.
- C8 Rule 9: Sync the base before the PR → synced before the PR is opened.

## Review

- R1 A4,D3,D4 the hint lists other readers of `sdd/changes` (`src/core/change.go`, `src/core/cli/cli.go`, `scripts/telemetrybench/smoke.go` and others) → not a conflict because the new section is optional, they read `change.sdd.md` by heading name and none lists every heading; task 1.1 adds a test that a plan with and one without `## Gaps` both verify, and `docs-page-ux` plus an archived change are the live samples for S7.
- R2 K1,Q1 `specSectionHeadings` is used by `RemovePlaceholderSpecSections`, which drops a section that holds only its TBD placeholder → adding `Gaps` there means an automated propose that left a TBD gap section loses it instead of failing; this matches how Review is treated, so task 1.1 covers it with `TestGapsRemovePlaceholder`.

## Gaps

- G1 Tasks 1.2 the warning fires on every first run, before the check can have run → applied: the warning text says what to do next instead of reading as a fault.
- G2 Tasks 1.4 `qrtx skills refresh` in `/Users/aurora/projects/mimile` changes files outside this repository → applied: the task says it is not part of the PR; when run, it updated only `~/.claude/skills` (unchanged) and left the project copy `.claude/skills` (no gap check) alone.
- G3 Observed no page under `docs/` lists the plan sections (a search for `## Review` in `docs` and the README found none) → none: no docs task needed.
- G4 Deferred mechanical gap hints (`gap-packet`) would make the check less dependent on the agent → deferred: Deferred section, slug `propose-gap-packet`.
- G5 Risks the installed v0.11.42 folds an unknown `##` heading into the section before it, so a plan with `## Gaps` fails its verify → applied: K1 and Deploy name the release order.
