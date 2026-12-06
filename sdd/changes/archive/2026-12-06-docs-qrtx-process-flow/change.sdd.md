```change
name: docs-qrtx-process-flow
status: complete
packages: []
```

## Why

The user wants a flowchart of a target process and has not got the steps, and suggested using qrtx itself as the example. qrtx already draws its own process: `docs gen` writes the "Change workflow" page from `WorkflowSpec()` (propose, apply, archive and sync flows). That page is one level deep, so it does not show the commands a reader runs inside each step, and it does not use the drill-down. Making the propose, apply and archive boxes open an inner diagram of their commands gives the project a drill-down example drawn from a real process, with no second page that repeats the first, and a documented template for drawing the user's own process once the steps are known.

## User request

"your target-process flowchart" from the list of next steps; the user answered "i dot have but we may use qrtx as an example". After a review of the plans, the example is the existing change workflow page made deeper, not a new lifecycle page beside it.

## Acceptance

- On the generated "Change workflow" page, the `/sdd-propose`, `/sdd-apply` and `/sdd-archive` boxes open a diagram of the commands that step runs, on the local page and as a line in the wiki list.
- Every command named in those diagrams exists in the usage of `qrtx change` or `qrtx sync`, or is listed as one the check cannot read.
- `docs/diagrams.md` has a section "Drawing a process" that shows the workflow page as the worked example, and a skeleton of a hand-written process (one spec per file, `opens` between them) with the fields to replace.
- The existing flows of the workflow page are unchanged.

## Requirements

- Q1 `WorkflowSpec` SHALL set `opens` on the propose, apply and archive nodes, naming three new generated diagrams of the same page: `propose_steps`, `apply_steps` and `archive_steps`.
- Q2 The workflow page SHALL be built with navigation targets for those diagrams, as the architecture page is, so the local page opens them and the wiki lists them.
- Q3 Each inner diagram SHALL have at most 12 nodes and draw the commands of that step in order, each box showing the command and the file or skill it comes from.
- Q4 A test SHALL check that each `qrtx change ...` and `qrtx sync ...` command the inner diagrams name, and each `--flag` in its label, appears in `changeUsage` or `syncUsage`; any other `qrtx` command SHALL be listed in the test's `uncheckedCommands` or the test fails. None is listed today, because no diagram names one.
- Q5 `docs/diagrams.md` SHALL describe how to draw a process: one `diagrams/*.json` per diagram, `opens` between them, and which fields to change; `docs lint` of such a file SHALL be shown accepting the form.
- Q6 The output SHALL be byte-identical across runs, and the flows already on the page SHALL keep their bytes.

## Scenarios

- S1 (Q1) WHEN the workflow page is generated THEN the propose, apply and archive nodes each carry `opens` of one of the three diagrams, and the three diagrams are on the page.
- S2 (Q2) WHEN the local page of the workflow is open and the `/sdd-propose` box is clicked THEN the propose diagram is shown, and Back returns to the workflow.
- S3 (Q2) WHEN the wiki page is written THEN under the workflow diagram there is one line per opening box, `- /sdd-propose opens [..](generated/workflow.md#..)`, and its anchor is a heading of the page.
- S4 (Q3) WHEN `LintSpec` runs on each inner diagram THEN it passes under 12 nodes and 6 flows.
- S5 (Q4) WHEN the test reads the commands of the inner diagrams THEN each `qrtx change` and `qrtx sync` command and each `--flag` in a label is in the usage string, and a command it cannot read that is not in `uncheckedCommands` fails the test.
- S6 (Q5) WHEN a reader follows the "Drawing a process" section with a two-file skeleton THEN `qrtx docs lint` accepts both files and `qrtx docs gen --change <slug>` writes a page whose first box opens the second diagram.
- S7 (Q6) WHEN `docs gen` runs twice THEN the workflow page and its assets are identical, and the existing flows' Mermaid and SVG bytes equal the golden before this change.
- S8 (Q1) WHEN an `opens` of `WorkflowSpecs` names a diagram that is not in it THEN `TestWorkflowDrilldown` fails, because generated specs never go through `ResolveOpens` and a wrong target would otherwise give a box with no link and no error.
- S9 (Q2) WHEN the workflow page is generated THEN its local page `workflow.html` holds `data-opens` on the three boxes, and the assets `generated/propose_steps__propose.svg`, `apply_steps__apply.svg` and `archive_steps__archive.svg` exist.

## Decisions

- D1 The example is qrtx's own process, drawn by deepening the existing `WorkflowSpec`. Rejected: a new hand-written lifecycle page next to it because `docs gen` already writes `generated/workflow.md` with the same flows, so a second page would repeat the first and drift from it; and an invented business process because invented steps look real.
- D2 The inner diagrams are generated specs in `src/core/docs_workflow.go`, not files under a change's `diagrams/` folder. Rejected: a hand-written spec because a generated page must not depend on a change that archive moves, and one JSON file holds one spec so the inner diagrams would need three more files.
- D3 The documentation, not a spec file, is the template for the user's own process, with a skeleton in `docs/diagrams.md`. Rejected: a sample spec file in the repository because it would be a folder or file for one use (Rule 6) and the user's steps are not known.
- D4 The commands are checked against the usage strings by a test in package `cli`, where `changeUsage` and `syncUsage` are readable, using `qrtx.WorkflowSpecs`. Rejected: a test in package `qrtx` because `cli` imports `qrtx` and the usage strings are unexported there.
- D5 The inner diagrams name only the commands the usage lines or the skill files show. Rejected: drawing every step of the skills because claim, tracker and constitution steps would pass 12 nodes, and the skill text, not a diagram, is where they belong.

## Risks

- The inner diagrams drift from the skills and the CLI → Q4 checks the commands that `qrtx change` and `qrtx sync` show, and names the rest as unchecked.
- The workflow golden changes → task 1.3 regenerates it with `UPDATE_GOLDEN=1` and the diff is reviewed; S7 holds the old flows' bytes. The workflow page has no local-page golden, so S9 checks `workflow.html` by assertion.
- `docs-code-level-drilldown` and `docs-mermaid-animation` also change `docs_gen.go` and the goldens → this change is built last, after `docs-opens-hardening`, and rebased.

Deploy: n/a (generated pages and docs).

Rollback: n/a (revert the commit and run `docs gen`).

## Observed

- `docs gen` always writes `generated/workflow.md` titled "Change workflow" from `WorkflowSpec()` in `src/core/docs_workflow.go`: eleven nodes (planner, `/sdd-propose`, propose-context, `change.sdd.md`, `/sdd-apply`, finish-apply, `/sdd-archive`, contracts, tracker, sync daemon, wiki) and four flows (propose, apply, archive and sync), with no `opens`.
- Generated specs never reach `ResolveOpens`, which runs over hand-written specs only (`loadAllHandSpecs` in `src/core/docs_links.go`), so a wrong `opens` of a generated spec is silent: `find` fails and the box has no link.
- `TestWorkflowSources` in `src/core/docs_gen_test.go` checks only `WorkflowSpec()`, the golden of `workflow.md` is asserted in `TestDocsGen`, and `src/core/docs_render_test.go` counts the workflow assets, so adding three diagrams changes that count.
- `viewLimits` in `src/core/docs_gen.go` has a `targets` field and an `archTargets` map is built for the architecture page.
- `htmlNav.find` in `src/core/docs_links.go` turns a bare `opens` id into `self + "/" + id`, and a view with no `self` therefore looks up `"/"+id`; the prose view takes `WorkflowSpec()` at `src/core/docs_gen.go` line 90 and sends it to the model.
- `src/core/docs_gen.go` builds that page with `addView` and no navigation targets, while the architecture page uses `addViewWith` with `archTargets`, so `opens` on the workflow needs the second form.
- `LoadHandSpecs` in `src/core/docs_handspec.go` reads one spec per `diagrams/*.json`; `runDocsLint` in `src/core/cli/docs.go` checks only the form of `opens`, and `ResolveOpens` runs in `docs gen`.
- `changeUsage` in `src/core/cli/cli.go` and `syncUsage` in `src/core/cli/sync.go` are unexported usage strings of package `cli`; `constitution`, `tracker` and `verify-ast` are other commands whose usage this test does not read; `propose-context` is in `changeUsage` and is checked.
- The workflow golden is `src/core/testdata/docs/workflow.md`; `src/core/testdata/docs/page.html` is the golden of an unrelated spec page (`TestHTMLPageUnchangedByAnimation` renders `renderSpec()`), so the workflow's local page has no golden.
- The skills this process comes from are `src/core/skills/sdd-propose/SKILL.md`, `src/core/skills/sdd-apply/SKILL.md` and `src/core/skills/sdd-archive/SKILL.md`.
- `addViewWith` in `src/core/docs_gen.go` writes `view+".html"` for every view, so the workflow's local page is the entry `workflow.html` of the output, written under `docs/generated/` by the CLI (not read in this review); the folder is empty in this worktree until `docs gen` runs.
- Golden files are refreshed with the environment variable `UPDATE_GOLDEN=1`, read in `src/core/docs_render_test.go`.
- Existing tests and docs the tasks use: `TestDocsGen` in `src/core/docs_gen_test.go`, `TestHTMLPageUnchangedByAnimation` in `src/core/docs_render_test.go`, `docs/diagrams.md` and `CHANGELOG.md`.
- Names this change adds, not yet in the repository: `WorkflowSpecs` (called as `qrtx.WorkflowSpecs` from package `cli`), `TestWorkflowDrilldown`, `TestWorkflowCommands`, `propose_steps`, `apply_steps`, `archive_steps`.

## Assumptions

- The groups and roles of the existing workflow nodes are kept; the inner diagrams reuse the roles `orch` for skills and `compute` for commands.
- The user's own flowchart is a separate request once its steps are known, and uses the section this change writes.

## Non-goals

- Drawing the user's real process.
- Changing the lifecycle or the skills.
- A hand-written lifecycle spec in a change's `diagrams/` folder.
- Claim, tracker and constitution steps in the inner diagrams.

## Deferred

- The user's target-process flowchart, as its own change once the steps exist.

## Tasks

### Phase 1 Deeper workflow page accepted

- [x] 1.1 In `src/core/docs_workflow.go` add `WorkflowSpecs` with the workflow and the `propose_steps`, `apply_steps` and `archive_steps` diagrams, and set `opens` on the three nodes; in the new file `src/core/docs_workflow_test.go` add `TestWorkflowDrilldown`, which asserts every `opens` of `WorkflowSpecs` names a diagram of it, that the specs lint and that their sources exist; verify: `go test -run TestWorkflowDrilldown ./src/core`; covers S1,S4,S8
- [x] 1.2 In `src/core/docs_gen.go` build the workflow page from `WorkflowSpecs` with the `targets` field of `viewLimits` keyed `"/"+id` as `archTargets` is, and keep the prose view on `WorkflowSpec()` alone so the model is not sent the inner diagrams; verify: `go test -run TestDocsGen ./src/core`; covers S2,S3,S7
- [x] 1.3 Regenerate `src/core/testdata/docs/workflow.md` with `UPDATE_GOLDEN=1 go test -run TestDocsGen ./src/core`, review the diff and check that the existing flows are unchanged, make `TestMotionDefaultsByView` in `src/core/docs_render_test.go` match architecture assets by `generated/arch_` so that `archive_steps__archive.svg` is not read as one, and in `TestDocsGenWorkflowPage` (in `src/core/docs_workflow_test.go`) assert `data-opens` in the workflow local page and the inner assets; verify: `go test -run 'TestDocsGen' ./src/core`; covers S7,S9
- [x] 1.4 In the new file `src/core/cli/lifecycle_test.go` add `TestWorkflowCommands`, which reads `qrtx.WorkflowSpecs`, checks each `qrtx change` and `qrtx sync` command against `changeUsage` and `syncUsage`, and lists the unchecked commands by name; verify: `go test -run TestWorkflowCommands ./src/core/cli`; covers S5
- [x] 1.5 Serve `docs/generated/workflow.html`, click `/sdd-propose`, then Back; verify: manual: the propose diagram opens and Back restores the workflow; covers S2
{: nodiff}
- [x] 1.6 In `docs/diagrams.md` add the section "Drawing a process" with the workflow page as the example and a two-file skeleton, run that skeleton through `docs lint` and `docs gen --change`, and add the entry as the fragment `changelog.d/docs-qrtx-process-flow.md`; verify: `go test -run TestDocsGen ./src/core`; covers S6

## Validate

- [x] V1.1 `go test -run 'TestWorkflowDrilldown|TestWorkflowSources|TestDocsGen|TestHTMLPageUnchangedByAnimation' ./src/core` covers S1,S3,S4,S7,S8,S9
- [x] V1.2 `go test -run TestWorkflowCommands ./src/core/cli` covers S5
- [x] V1.3 manual: follow "Drawing a process" with a two-file skeleton; `qrtx docs lint` accepts both and `qrtx docs gen --change <slug>` opens the second from the first; covers S6

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-qrtx-process-flow`.
- C2 Rule 2 → the implementing PR archives the change.
- C3 Rule 3 → Validate names the tests and checks of this change, not the suite.
- C4 Rule 4 → the Edit tool, nothing chained with a test, commit or push.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the change adds no folder and no sample file (D3).

## Review

- R1 A1,Q2 the first draft added a lifecycle page beside the existing one → D1 deepens `WorkflowSpec`, because `docs gen` already writes the workflow page from it.
- R2 Q1,D2 one `diagrams/*.json` holds one spec, so a hand-written `lifecycle.json` could not hold the inner diagrams → D2 generates them in `docs_workflow.go`.
- R3 S6,Q5 `docs lint` checks only the form of `opens` → S6 runs `docs gen --change` too, and `docs-opens-hardening` makes lint resolve targets.
- R4 Q4,D4 the usage strings are unexported in package `cli` and the commands include ones whose usage the test does not read → the test sits in `cli` and names the unchecked commands.
- R5 Observed the skills cited lived in the main checkout, not this worktree → they cite `src/core/skills/sdd-*/SKILL.md`.
- R6 S7,Q6 the workflow golden changes → task 1.3 regenerates it and S7 keeps the old flows' bytes.
- R7 task 1.3,S7 `page.html` is the golden of an unrelated spec page, not the workflow's local page → dropped from 1.3, and S9 asserts `data-opens` in `workflow.html` instead.
- R8 Q1,S8 generated specs never go through `ResolveOpens`, so a wrong target is silent → `TestWorkflowDrilldown` asserts each target exists.
- R9 Observed the workflow has four flows, not three, and `TestWorkflowSources` and a workflow asset count in `src/core/docs_render_test.go` depend on the spec → Observed and tasks 1.1 and 1.3 name them.
- R11 Q4,S5 the critic found the archive box `qrtx sync claim` hid `--release` → the box reads `qrtx sync claim --release`, Q4 and S5 now say the test checks flags too and that `uncheckedCommands` is empty because no diagram names another command. The prose view keeps `WorkflowSpec()` alone on purpose (task 1.2).
- R10 task 1.3,S9 built: the inner assets are prefixed (`propose_steps__propose.svg`), so the workflow asset count needed no change, but `TestMotionDefaultsByView` matched `generated/arch` and read `archive_steps__archive.svg` as an architecture asset (the short suite found it) → it matches `generated/arch_` now; and `TestWorkflowSources` already covers `WorkflowSpec` only → the new `TestWorkflowDrilldown` checks the sources of every spec and S9 names the assets.
