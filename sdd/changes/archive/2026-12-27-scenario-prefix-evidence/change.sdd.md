```change
name: scenario-prefix-evidence
status: complete
packages: []
issues: ["kaneo:q885ozhzq794znzrmq2jikpf"]
```

## Why

A scenario that changes an earlier promise is written `S<n> (Q<n>) MODIFIES <slug>/S<m> WHEN … THEN …`, as `/sdd-propose` asks. `finish-propose` accepts that line, but the parser behind evidence, the BDD view and `docs features` needs `WHEN` straight after `(Q<n>)`, so the scenario silently drops out of all three. Its Validate line passes and leaves no evidence file. The approach is to widen that one parser.

## User request

{: id="user-request"}
In the qrtx repository, check a reported gap: test-evidence recording skips scenario lines that have `MODIFIES <slug>/S<n>` before `WHEN`, so such a scenario gets no evidence file even though its Validate line passed. Confirm it in the code first. If real, plan it. Done means a plan whose checks show a `MODIFIES` scenario getting evidence, or a short explanation of why the report is wrong.

Tracker: `kaneo:q885ozhzq794znzrmq2jikpf`

## Acceptance

- After `run-validate`, a passed Validate line that covers a `MODIFIES` scenario has written `evidence/S<n>.json` for it, and no `is not a scenario of` warning is printed.
- `evidence record`, `evidence attach` and `evidence list` know the same scenario.
- The BDD view and `docs features` include it.
- Evidence already recorded does not turn stale.

## Requirements

- Q1 qrtx SHALL record, attach and list evidence for a scenario line that has text between `(Q<n>)` and `WHEN`, such as `MODIFIES <slug>/S<m>`.
- Q2 qrtx SHALL read a scenario line that has a comma straight after `WHEN` or `THEN`.
- Q3 A scenario line that is read today SHALL keep the same WHEN text, THEN text and evidence hash.
- Q4 The BDD view and `docs features` SHALL include every scenario line that evidence reads.
- Q5 `docs features` SHALL still name a scenario line that it cannot read.

## Scenarios

- S1 (Q1) WHEN `run-validate` passes a line that covers `S2`, written `- S2 (Q1) MODIFIES old/S1 WHEN a THEN b`, THEN `evidence/S2.json` holds result `pass`, requirement `Q1` and that line id, and nothing says `not a scenario`.
- S2 (Q1) WHEN `evidence record`, `evidence attach` and `evidence list` name such a scenario, including `MODIFIES a/S4 and a/S6` or `manual:` before `WHEN`, THEN each accepts it and `list` shows its result and screenshot.
- S3 (Q2) WHEN a scenario line reads `WHEN, …` or `… THEN, …` THEN evidence is recorded for it and neither clause starts with the comma.
- S4 (Q3) WHEN a plain line `- S1 (Q1) WHEN a THEN b` was recorded before the upgrade THEN `evidence list` after it shows the result without `stale`.
- S5 (Q3) WHEN only the text before `WHEN` of a recorded scenario changes THEN its evidence does not turn stale.
- S6 (Q4) MODIFIES gherkin-export/S5 WHEN the manifest has a `MODIFIES` scenario line THEN `docs features` exports it as a Scenario with its `@S<n> @Q<n>` tags and the BDD view draws it.
- S7 (Q5) WHEN a scenario line has no `(Q<n>)` or no `THEN` THEN `docs features` names it as not exported and writes the other scenarios.

## Decisions

- D1 Widen `scenarioRE` itself, so evidence, the BDD view and `docs features` keep one reading of a line. Rejected: a second pattern inside `evidence.go`, because `evidence list` and the export would still disagree with what was recorded.
- D2 Any text between `(Q<n>)` and the first `WHEN` is allowed and left out of the WHEN text and the hash. Rejected: a pattern for `MODIFIES <slug>/S<m>` only, because the archive also has `manual:` and two targets joined by `and`, which `finish-propose` accepts too.
- D3 `(Q<n>)` stays required. Rejected: making it optional to match `finish-propose` on plans with no Requirements section, because an empty requirement gives a bare `@` tag and `"requirements": null`, and no skipped line in the archive lacks it.
- D4 `gherkin-export` S5 and its D7 are reversed: `MODIFIES` lines are exported. Rejected: keeping them out of the export while evidence reads them, because D7 only avoided widening the parser inside that change, and that widening is now this change.
- D5 No backfill. Rejected: writing evidence for past runs, because no result was stored to copy; running the check again records it.
- D6 A line is split at ` THEN ` as today; `THEN, ` is accepted only when the line has no ` THEN ` to split at. Rejected: one pattern with an optional comma, because its lazy match stops at a `THEN,` quoted inside a WHEN clause, as in S3 below, and changes a line that is read today.

## Risks

- Text before `WHEN` could hold a condition, and it would be left out → no line in the archive does that; only `MODIFIES …` and `manual:` appear there.
- A looser pattern could split a line that is read today somewhere else → D6, and the comparison below finds no line that changes.
- A committed `features/*.feature` file of a change with such a line fails `docs features --check` until regenerated → the changelog fragment says so.
- The installed `qrtx` still skips this plan's own S6 → run this change's validation with `go run ./src/qrtx`.
- PRs: one for the change.

Deploy: n/a (one binary reads the same files; an older binary reads the new evidence files unchanged)
Rollback: n/a (revert the pull request; evidence files written meanwhile stay valid)

## Observed

- `src/core/docs_bdd.go:21` `scenarioRE` needs ` WHEN ` straight after `(Q<n>)`. `ParseScenarios` (same file) is what `activeChangeScenarios` and `ListEvidence` in `src/core/evidence.go`, `buildFeatureNotes` in `src/core/docs_features.go` and `BuildBDDView` read.
- `src/core/spec_sections.go:73` the gate accepts any bullet that starts `S<n>` and holds `WHEN` and `THEN`, so the two readings disagree.
- Reproduced with `origin/main` (a678630) in a scratch repository: lines `S1 (Q1) WHEN a THEN b` and `S2 (Q1) MODIFIES old/S1 WHEN a THEN b`, Validate `true` covering `S1,S2`. `QRTX_RUN_VALIDATE=1 qrtx change run-validate --change demo` exits 0, prints `evidence: S2 is not a scenario of demo; not recorded`, and writes only `S1.json`.
- `qrtx evidence record --change demo --scenario S2 -- true` exits 1 with `change "demo" has no scenario S2`.
- Over the `change.sdd.md` files under `sdd/changes` at bd52b46, this one included: 1905 scenario lines, 1882 read today. Two patterns tried in order, both starting `^- (S\d+) \((Q\d+(?:, ?Q\d+)*)\) (.*?)\bWHEN\b,? (.+?) ` and ending `THEN (.+)$` or, failing that, `THEN, (.+)$`, read all 1905 and change the WHEN or THEN of none of the 1882. The 23 skipped include `handoff-refresh` S6 and this plan's S6.
- Of the skipped lines at a678630, before this plan: `MODIFIES` 18, `manual:` 1, comma after `WHEN` or `THEN` 2.
- The reported case is on `main`: `sdd/changes/archive/2026-12-27-handoff-refresh/evidence/` holds `S1.json` to `S10.json` without `S6.json`.
- `changelog.d/README.md` says each change adds `changelog.d/<slug>.md` and leaves `CHANGELOG.md` alone.
- `src/core/docs_features_test.go:25` asserts today that a `MODIFIES` line is not exported, and compares the export with `src/core/testdata/docs/features/sample.feature`.
- `UnparsedScenarioLines` in `src/core/docs_bdd.go` calls `scenarioRE` itself, so it must use the same two-step match as `ParseScenarios`.
- The command is built from `src/qrtx` in this tree, so `go run ./src/qrtx` runs the edited parser.
- `sdd/changes/archive/2026-12-04-gherkin-export/change.sdd.md:45` and its D7 record that promise.
- `docs/generated` is not tracked here and there is no committed `features/` folder.

## Assumptions

- `handoff-refresh` is merged and archived, so its missing S6 file stays missing (D5).

## Non-goals

- Backfilling evidence for archived changes.
- Changing what `finish-propose` accepts.
- Showing the `MODIFIES` target in the BDD view or the `.feature` file.

## Deferred

- `modifies-all-targets`: `dropSuperseded` hides only the first target of `MODIFIES a/S4 and a/S6`, and never a `D<n>` target (`src/core/living.go:198`).

## Tasks

### Phase parser
{: id="phase-01" status="accepted" file="phases/01-parser.md"}

## Validate

- [x] V1.1 `go test ./src/core -run TestRunValidateEvidence -count=1` covers S1
- [x] V1.2 `go test ./src/core -run "Evidence|ScenarioLines|Feature" -count=1` covers S2,S3,S4,S5,S6,S7
- [x] V1.3 `go vet ./src/core`

## Constitution

- C1 Rule 1 → this plan precedes the code.
- C2 Rule 2 → the plan stays uncommitted until the code is ready; one pull request holds plan, code and archive.
- C3 Rule 3 → V1.1 and V1.2 name one package and a `-run` filter; V1.3 vets that one package.
- C4 Rule 4 → edits use the Edit tool; tests and commits are their own calls.
- C5 Rule 7 → one go-ahead between this plan and the pull request.
- C6 Rule 9 → task 1.5 syncs the base before the pull request.

## Review

- R1 Q3,K2,D2,S3 one pattern with an optional comma splits S3 at its quoted `THEN,` and changes a line read today → D6, two patterns tried in order, tested in task 1.1.
- R2 K3 `changelog.d/README.md` forbids editing `CHANGELOG.md` → task 1.4 and K3 use a fragment.
- R3 C3 `go vet` has no `-run` filter → C3 reworded.

## Gaps

- G1 Validate V1.1 claimed S3, which `TestRunValidateEvidence` does not exercise → applied: S3 is covered by V1.2 only.
- G2 Assumptions `handoff-refresh` merged while this was planned → applied: the assumption now says its S6 file stays missing.
- G3 Non-goals `finish-propose` still accepts a line without `(Q<n>)` that evidence cannot read → none: kept as D3, no archived line that is skipped lacks it.
- G4 Docs `docs/tracker-protocol.md` describes the export and says nothing of `MODIFIES` lines → none: no text there becomes wrong.
