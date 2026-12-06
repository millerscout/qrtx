```change
name: docs-qrtx-process-flow
status: planning
packages: []
```

## Why

The user wants a flowchart of a target process, and has not got the steps. qrtx has a process of its own that is documented in prose across the skills: propose, review, apply, finish, archive. Drawing that process as a hand-written spec gives a worked example of every hand-written feature (groups, sequences, `opens` drill-down) and a diagram the project needs anyway, and it shows what the user's own flowchart would look like when the steps arrive.

## User request

"your target-process flowchart" from the list of next steps; the user answered "i dot have but we may use qrtx as an example", so the process drawn here is qrtx's own change lifecycle.

## Acceptance

- `qrtx docs gen` writes a page "qrtx change lifecycle" with a flow diagram of propose, review, apply, finish and archive, each step naming the command it runs.
- The propose and apply boxes open a second diagram that shows their inner steps, so the example uses the drill-down.
- `docs/diagrams.md` links to the example as the worked sample of a process flowchart.
- The user's own process can be drawn by replacing the steps in the spec; the plan says which fields to change.

## Requirements

- Q1 The change SHALL carry a hand-written spec `sdd/changes/docs-qrtx-process-flow/diagrams/lifecycle.json` that `docs lint` and `docs gen` accept.
- Q2 The spec SHALL name only commands and states that exist in `qrtx change` and the skills: `change new`, `review-packet`, `finish-propose`, `critic-packet`, `finish-apply`, `run-validate`, `archive`, `sync claim`.
- Q3 The spec's boxes for propose and apply SHALL open diagrams of the same change.
- Q4 The documentation SHALL show the spec as the example and SHALL list the fields to replace for another process.
- Q5 The archived change SHALL keep its `diagrams/` folder, so its page stays generated.

## Scenarios

- S1 (Q1) WHEN `qrtx docs lint` runs on the spec THEN it exits 0.
- S2 (Q1) WHEN `qrtx docs gen --change docs-qrtx-process-flow` runs THEN the page and the SVGs of the lifecycle exist.
- S3 (Q2) WHEN every step label of the spec is checked against the usage lines of `qrtx change` and `qrtx sync` THEN each command it names exists.
- S4 (Q3) WHEN the local page of the lifecycle is open and the propose box is clicked THEN the inner diagram of propose is shown.
- S5 (Q4) WHEN `docs/diagrams.md` is read THEN it links the example and lists the spec fields to replace.
- S6 (Q5) WHEN the change is archived THEN `docs gen --change docs-qrtx-process-flow` still writes the lifecycle page from the archive folder, while a plain `docs gen` does not regenerate it.

## Decisions

- D1 The example is qrtx's own lifecycle. Rejected: inventing a business process because the user has none and invented steps would be a guess that looks real.
- D2 The spec sits in this change's `diagrams/` folder, where every hand-written spec lives. Rejected: a `docs/examples/` folder because it would be a folder only for one file (Rule 6).
- D3 The step labels are checked by a test that reads the usage lines of `qrtx change` and `qrtx sync` (where `sync claim` lives). Rejected: trusting the author because the lifecycle changes with the CLI.

## Risks

- The lifecycle drifts from the skills → S3 and D3 check the command names; the page says it was drawn from the skills and the CLI.
- The user's process differs in kind from a software lifecycle → the doc lists the fields to change and says nothing about the process itself.

Deploy: n/a (a spec and docs).

Rollback: n/a (delete the spec).

## Observed

- `docs/diagrams.md` has no worked example of a process, only the field list and the `testdata/docs/ticket-*.json` examples.
- `src/core/testdata/docs/` holds the sequence, use case and C4 examples, and no flow example of a process.
- The skills under `.claude/skills/sdd-propose`, `sdd-apply` and `sdd-archive` describe the steps this spec draws.
- `changeUsage` in `src/core/cli/cli.go` and `syncUsage` in `src/core/cli/sync.go` are unexported usage strings of package `cli`.
- Existing tests and docs the tasks use: `TestDocsGen` in `src/core/docs_gen_test.go` and `docs/diagrams.md`.
- Names this change adds, not yet in the repository: `sdd/changes/docs-qrtx-process-flow/diagrams/lifecycle.json`, `src/core/cli/lifecycle_test.go`, `TestLifecycleCommands`.

## Assumptions

- The groups of the spec are `plan`, `build` and `ship`.
- The user's flowchart is a separate request once the steps are known.

## Non-goals

- Drawing the user's real process.
- Changing the lifecycle itself.

## Deferred

- The user's target-process flowchart, as its own change once the steps exist.

## Tasks

### Phase 1 The lifecycle spec review

- [ ] 1.1 Write `sdd/changes/docs-qrtx-process-flow/diagrams/lifecycle.json` with the lifecycle flow, the inner propose and apply diagrams and `opens` on their boxes; verify: `qrtx docs lint sdd/changes/docs-qrtx-process-flow/diagrams/lifecycle.json`; covers S1
- [ ] 1.2 In `src/core/cli/lifecycle_test.go` check that each command the spec names exists in the usage lines of `changeUsage` and `syncUsage`, which only package `cli` can read; verify: `go test -run TestLifecycleCommands ./src/core/cli`; covers S3
- [ ] 1.3 Run `qrtx docs gen --change docs-qrtx-process-flow` and click through the page; verify: manual: the propose box opens its diagram; covers S2,S4
{: nodiff}
- [ ] 1.4 Add the example and the fields to replace to `docs/diagrams.md`; verify: `go test -run TestDocsGen ./src/core`; covers S5

## Validate

- [ ] V1.1 `qrtx docs lint sdd/changes/docs-qrtx-process-flow/diagrams/lifecycle.json` covers S1
- [ ] V1.2 `go test -run TestLifecycleCommands ./src/core/cli` covers S3
- [ ] V1.3 manual: after archive, `qrtx docs gen --change docs-qrtx-process-flow` writes the lifecycle page; covers S6

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-qrtx-process-flow`.
- C2 Rule 2 → the implementing PR archives the change, and S6 checks the page after it.
- C3 Rule 3 → Validate names the checks of this change.
- C4 Rule 4 → the Edit tool, nothing chained with a test or commit.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the only new folder is `diagrams/`, which holds the spec.

## Review

- R1 A1,Q2 the acceptance names a review step while Q2 listed no review command → Q2 now lists `review-packet` and `critic-packet`.
- R2 S6,Q5 the page after archive depends on `docs gen` reading `diagrams/` of an archived change → docs/diagrams.md says an archived change keeps its folder, so S6 is a check and not new behaviour.
- R3 D2,C6 a new `diagrams/` folder under the change versus Rule 6 → not a conflict because it holds the spec.
- R4 task 1.2,D3 the usage strings are unexported constants of package `cli`, so a test in package `qrtx` cannot read them → the test moved to `src/core/cli/lifecycle_test.go`.
- R5 S6,V1.3 plain `docs gen` skips archived changes → S6 and V1.3 use `--change` and say a plain run does not regenerate the page.
