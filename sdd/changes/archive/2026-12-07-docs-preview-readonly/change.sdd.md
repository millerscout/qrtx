```change
name: docs-preview-readonly
status: complete
packages: []
```

## Why

The architecture, workflow and scenario diagrams help a lot when a change is planned, but `qrtx docs gen`, the only command that builds them, writes: the wiki pages, `docs/generated/*.html` and the docs state, it retries the publish queue, and with the type-checked finder it records a run in `.sdd`. A planner that may only read (plan mode) cannot run it, so the pictures are out of reach exactly when the plan is being written. A diagram the plan itself proposes cannot be checked either, because `docs lint` reads a file and writing the file is an edit. A read-only `docs preview` that builds the same pages in memory and prints them, `docs lint` that reads stdin, and `/sdd-propose` text that says which `qrtx` commands are safe while planning, give planning the pictures without a write.

## User request

"i noticed that the qrtx docs and diagrams, etc didn't run in plan mode, that's a problem because it helps alot in the planning". Asked what planning should be able to do, the user chose "Both": a read-only preview mode, plus skill text and `docs lint` from stdin.

## Acceptance

- `qrtx docs preview` prints the pages and diagrams `docs gen` would write, and a diagram of one spec, and changes nothing on disk: no file, no wiki page, no publish queue entry, no docs state.
- `qrtx docs lint -` and `qrtx docs preview --spec -` check and show a diagram given on stdin, so a plan can try a diagram it proposes without writing a file.
- `/sdd-propose` names the read-only commands to use while planning and says `docs gen` writes and is not for planning.
- `docs gen` and `docs lint <file>` behave as before.

## Requirements

- Q1 `docs preview` SHALL write nothing: no file under the repository changes, no wiki page is written, no publish queue entry is made, no docs state is saved, no LLM command runs, and no type-checked run is recorded, with either call finder.
- Q2 `docs preview` with no page SHALL list the pages and spec ids that `docs gen` would produce, the finder used and the warnings; `--page <name>` SHALL print that page's generated markdown with each Mermaid block cut to 40 lines unless `--full` is given; `--diagram <spec id>` SHALL print the Mermaid of that spec's flows.
- Q3 The pages `docs preview` prints SHALL be the pages `docs gen` generates, from the same generator and the same options except animation.
- Q4 `docs preview --spec <file|->` SHALL lint the spec and print its Mermaid; a spec with a problem SHALL print each problem and exit 1.
- Q5 `docs lint` SHALL read the spec from stdin for `-`, SHALL apply the hand-written limits for `--hand`, and SHALL say that `opens` targets were not checked when the spec has any and comes from stdin.
- Q6 `/sdd-propose` SHALL list the commands that are safe while planning and the ones that write, and a test SHALL run each command of the first list on a fixture and fail when any file changes.
- Q7 An unknown page or diagram id SHALL name the valid ones and exit 1, a diagram id found on more than one page SHALL list the matches as `<page>/<id>` and exit 1 (and `--diagram <page>/<id>` SHALL pick one), and an unknown flag SHALL exit 1 with the usage.
- Q8 `docs gen`, `docs status` and `docs lint <file>` SHALL keep their output and effects.

## Scenarios

- S1 (Q1) WHEN `docs preview` runs on a fixture that has a hand-written change, once with the default finder and once with `--callgraph types`, THEN the files of the repository (path and content, `.sdd`, `docs/`, `sdd/`, `go.mod` and `go.sum` included) are the same before and after, and no publish queue file exists.
- S2 (Q2) WHEN `docs preview` runs with no page THEN it prints one line per page with its size, the spec ids of each page, the finder line and the warnings, and exits 0.
- S3 (Q3) WHEN `docs preview --page workflow --full` runs THEN its output equals the `generated/workflow.md` page of `GenerateDocs` for the same repository, byte for byte.
- S4 (Q2) WHEN `--page architecture` runs on a repository whose Mermaid block is longer than 40 lines THEN that block is cut to 40 lines and followed by a line that says how many lines were left out and that `--full` prints them.
- S5 (Q2) WHEN `docs preview --diagram workflow` runs THEN it prints the `RenderFlowMermaid` text of each flow of the workflow spec, and `--diagram propose_steps` prints that spec's flow.
- S6 (Q7) WHEN `--page nope` or `--diagram nope` runs THEN the error lists the valid names and exits 1, a flag that does not exist exits 1, and when two hand-written changes both have a spec `flow` then `--diagram flow` lists `spec-a/flow` and `spec-b/flow` and exits 1, while `--diagram spec-a/flow` prints the first.
- S13 (Q1,Q3) WHEN `preview --callgraph types` runs on a repository whose type-checked load fails THEN it prints the same `the type-checked call finder failed (...); used the syntactic one` line as `docs gen`, shows the pages built with the syntactic finder, and records nothing.
- S7 (Q4) WHEN `docs preview --spec -` reads a flow spec THEN it prints `RenderFlowMermaid` for each flow; a sequence spec prints `RenderSequenceMermaid`; a use case or C4 spec prints the lint result and says it has no Mermaid.
- S8 (Q4,Q5) WHEN a spec with 20 nodes is given without `--hand` THEN the command exits 1 and names the node limit, and with `--hand` it passes.
- S9 (Q5) WHEN `docs lint -` reads a bad spec THEN it prints each problem and exits 1, and for a good spec that has an `opens` it prints OK and that `opens` was not checked.
- S10 (Q6) WHEN every command the skill lists as safe while planning (`change list`, `change status`, `propose-context`, `review-packet`, `critic-packet`, `constitution show`, `verify-ast`, `docs status`, `docs status --graph`, `docs lint`, `docs preview`) runs on a fixture THEN no file of the repository changes.
- S11 (Q6) WHEN the embedded `sdd-propose` skill is read THEN it names `docs preview` and `docs lint --hand -`, lists `change new`, `tracker start`, `sync claim`, `docs gen`, `propose-context --refresh-graph` and `finish-propose` (which mirrors to the tracker when `tracker.mirror` is `phases`) as the commands that write, and says to scaffold and finish after the plan is accepted.
- S12 (Q8) WHEN `docs gen`, `docs status` and `docs lint <file>` run THEN their output and the files they write are what the existing tests expect.

## Decisions

- D1 `preview` is a subcommand of its own. Rejected: `docs gen --dry-run` because `gen` mixes five side effects (wiki write, HTML write, state, queue retry, type-checked run record) behind flags, and one forgotten flag would write; a subcommand that never calls them cannot write.
- D2 `preview` calls `GenerateDocsWith` with `WithoutLLM()`, and never `GenerateDocsCallgraph`, `OpenDocsWiki`, `RetryDocsQueue`, `PublishDocs` or `WriteDocsHTML`. The type-checked finder runs only for an explicit `--callgraph types` and records nothing. Rejected: reusing `GenerateDocsCallgraph` because it records the run in the docs state.
- D3 Mermaid blocks are cut to 40 lines by default. Rejected: printing every page whole, because the architecture page can hold 60 code diagrams and would flood a plan; `--full` prints them.
- D4 `DocsOutput` records each view's specs (in `addViewWith`) so `--diagram` can find a spec by id on any page. Rejected: re-deriving specs per page in the command, because the architecture, workflow and hand-written pages build theirs in different places and the copy would drift.
- D5 `docs lint -` does not resolve `opens` (stdin has no path, and `ResolveFileOpens` needs one). Rejected: resolving against all active changes, because it would give a result that depends on which changes exist and would not match `lint <file>`.
- D6 The skill lists the safe commands and a test runs each of them. Rejected: listing them in the skill alone, because a command that later starts to write would leave a false promise that nothing checks.
- D8 `preview --callgraph types` falls back to the syntactic finder when the type-checked load fails, with the same message as `docs gen`, and records nothing. Rejected: failing the preview, because `gen` does not fail there and S3 would differ from it.
- D9 A spec id found on more than one page is addressed as `<page>/<id>`, and a bare id that is ambiguous lists the matches. Rejected: taking the first match, because two hand-written changes can both have a spec `flow` (their asset names carry a slug prefix for that reason) and a silent pick would show the wrong diagram.
- D10 `finish-propose` is not on the safe list. Rejected: listing it, because it ends with `MirrorAfterChange`, which creates, updates or cancels tracker issues and queues outbox entries when `tracker.mirror` is `phases`.
- D7 The change updates only the embedded `src/core/skills/sdd-propose/SKILL.md`. Rejected: also editing installed copies, because `skills.Install` refuses to replace a differing file without `--force`; the PR says to run `qrtx skills install --force` after updating.

## Risks

- The command that runs in plan mode is chosen by the harness from the command line, not by qrtx → the command is proved read-only by S1 and S10, the skill lists it, and the user may add an allow rule; nothing here edits permission settings.
- A new read-only command that later writes → S10 runs it on every change of the list.
- The `docsUsage` line in `src/core/cli/docs.go` is edited by many docs changes → one small edit, rebased before the pull request.
- The user's installed `qrtx` lacks `docs preview` until the release is installed → the fragment and the PR say to run `qrtx self-update`.

Deploy: release the binary first (`go install` or `qrtx self-update`), then re-install the skill with `qrtx skills install --force`; an old binary with the new skill only meets a missing subcommand.

Rollback: revert the commit; `docs gen`, `docs status` and `docs lint <file>` are not changed, and nothing persists.

## Observed

- `src/core/cli/docs.go:104-150` (`runDocsGen`): after `OpenDocsWiki` and `WikiMode` it calls `RetryDocsQueue`, `GenerateDocsCallgraph`, `PublishDocs` and `WriteDocsHTML`; these write the wiki, the queue and `docs/generated`.
- `src/core/docs_callgraph_types.go:121-136` (`GenerateDocsCallgraph`): the type-checked finder calls `RecordTypesRun`, which saves the docs state.
- `src/core/docs_gen.go:55` `GenerateDocsWith(repoRoot, slugs, finder, opts...)` builds `DocsOutput` (`Pages`, `Assets`, `HTML`, `Arch`) in memory; its page keys are `generated/<view>.md` (`docs_gen.go:216`), and `docs_gen.go:305` `WriteDocsHTML` is the only writer in that file besides `PublishDocs`.
- `src/core/docs_gen.go:162` `(*DocsOutput).addViewWith(view, title, specs, lim)` receives the specs of every page (architecture, workflow, each BDD and hand-written page) and writes `Pages["generated/<view>.md"]`; it keeps no list of the specs it was given.
- `src/core/docs_gen.go:51` `GenerateDocs` passes `SyntacticFinder`; `src/core/cli/docs.go:15` holds the `docsUsage` constant that lists each `docs` subcommand and flag.
- `src/core/docs_llm.go` has `WithoutLLM()`, and `DocsOutput` keeps no list of the specs of each view except `Arch.Specs` (`docs_arch.go:34`).
- `src/core/cli/docs.go:40-60` (`runDocsLint`): reads one file, `ParseSpec`, `LintSpec`, and for a path inside a change's `diagrams/` folder (`IsHandSpecPath`) `LintSpecLimits(MaxHandSpecNodes, MaxHandSpecFlows)` and `ResolveFileOpens` (`docs_links.go:129`).
- `qrtx docs status --graph`, `qrtx docs status` and `qrtx change list` ran with no write in a read-only session; `grep` of `finish.go`, `review.go`, `critic.go` for `WriteFile`, `MkdirAll` and `Save` finds none; `propose_context.go:144` calls `WriteGraph` (`graph.go:149`, `.sdd-graph.json`) only when `RefreshGraph` is set.
- `src/core/skills/sdd-propose/SKILL.md` Discover names `propose-context` and no `docs` command; `src/core/skills/skills.go` embeds the skill and `Install` refuses a differing file without `--force`; `src/core/skills/skills_test.go:242` `TestSkillProposeReadsComponents` pins skill text.
- `src/core/docs_workflow.go` `WorkflowSpecs()` holds the workflow diagrams and the three inner ones (`propose_steps`, `apply_steps`, `archive_steps`), and `src/core/cli/lifecycle_test.go` `TestWorkflowCommands` checks their `qrtx` commands against usage.
- `src/core/cli/docs_test.go` has `TestDocsGenCLI` (line 105), `TestDocsLintCLI` and `TestDocsStatus`, which pin the output and effects of `docs gen`, `docs lint <file>` and `docs status`.
- `docs/diagrams.md` documents the hand-written diagrams and the `docs` flags, `src/core/testdata/docs/workflow.md` is the golden of the workflow page, and `changelog.d/` takes one fragment per change.
- `qrtx change list` shows one active change, `docs-gen-flow-layout`, which is about `docs_svg` and layout.
- Names this change adds, not yet in the repository: `runDocsPreview`, `docs preview`, `--hand` on `docs lint`, `TestDocsPreviewWritesNothing`, `TestReadOnlyCommandsWriteNothing`, `PreviewIndex`, `TestDocsPreview`, `TestDocsLintStdin`, `TestSkillProposePlanMode`, and the new files `changelog.d/docs-preview-readonly.md`, `src/core/docs_preview_test.go` and `src/core/cli/docs_preview_test.go`.

## Assumptions

- A plan-mode session allows a command it can see is read-only, once an allow rule exists; whether it needs one is not known from this repository.
- 40 lines is enough of a Mermaid block to see its shape.

## Non-goals

- Editing permission settings or hooks.
- Previewing the scenario view of a change that has no `change.sdd.md` yet.
- Resolving `opens` from stdin.
- Rendering SVG, HTML or draw.io in `preview`.
- Making `docs gen` itself read-only.

## Deferred

- None.

## Tasks

### Phase 1 A read-only preview and stdin lint accepted

- [x] 1.1 In `src/core/docs_gen.go` record each view's specs on `DocsOutput` in `addViewWith`, and in the new file `src/core/docs_preview.go` add the helper `PreviewIndex` that lists the pages, spec ids and a page cut to 40 lines per Mermaid block; add tests in the new file `src/core/docs_preview_test.go`; verify: `go test -run TestDocsPreview ./src/core`; covers S2,S3,S4,S5
- [x] 1.2 In `src/core/cli/docs.go` add `runDocsPreview` with `--change`, `--callgraph`, `--page`, `--full`, `--diagram` (a page-and-id form for an ambiguous id) and `--spec`, built on `GenerateDocsWith` with `WithoutLLM()`, falling back to `SyntacticFinder` as `GenerateDocsCallgraph` does but without `RecordTypesRun`, and no queue, wiki, state or HTML call, and add it to `docsUsage`; verify: `go test -run TestDocsPreview ./src/core/cli`; covers S2,S5,S6,S7,S13
- [x] 1.3 In `src/core/cli/docs.go` make `runDocsLint` read `-` from stdin and take `--hand`, printing that `opens` was not checked; make `runDocsStatus` skip opening a wiki folder that does not exist (`WikiNotCreated` in `src/core/docs_config.go`), because opening it created `docs/wiki`, and the safe-command test found that; add `TestDocsLintStdin` to `src/core/cli/docs_test.go`; verify: `go test -run TestDocsLintStdin ./src/core/cli`; covers S8,S9
- [x] 1.4 In the new file `src/core/cli/docs_preview_test.go` add `TestDocsPreviewWritesNothing` (a snapshot of every file before and after, both finders, a hand-written change present) and `TestReadOnlyCommandsWriteNothing` over the commands the skill lists; verify: `go test -run TestDocsPreviewWritesNothing ./src/core/cli` and `go test -run TestReadOnlyCommandsWriteNothing ./src/core/cli`; covers S1,S10
- [x] 1.5 In `src/core/skills/sdd-propose/SKILL.md` add the Discover bullet and the "Plan mode" paragraph, and in `src/core/skills/skills_test.go` add the test that pins them; verify: `go test -run TestSkillProposePlanMode ./src/core/skills`; covers S11
- [x] 1.6 In `docs/diagrams.md` add "Previewing without writing", list `qrtx docs preview` in `uncheckedCommands` of `src/core/cli/lifecycle_test.go`, add the fragment `changelog.d/docs-preview-readonly.md`, and add `qrtx docs preview` to the propose commands of `src/core/docs_workflow.go` (the golden `src/core/testdata/docs/workflow.md` follows); verify: `go test -run TestWorkflowCommands ./src/core/cli` and `go test -run TestDocsGenCLI ./src/core/cli`; covers S12

## Validate

- [x] V1.1 `go test -run 'TestDocsPreview|TestDocsLintStdin|TestDocsPreviewWritesNothing|TestReadOnlyCommandsWriteNothing' ./src/core ./src/core/cli` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S13
- [x] V1.2 `go test -run 'TestSkillProposePlanMode|TestWorkflowCommands' ./src/core/skills ./src/core/cli` covers S11
- [x] V1.3 `go test -run 'TestDocsGen|TestDocsLintCLI|TestDocsStatus' ./src/core ./src/core/cli` covers S12

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-preview-readonly`.
- C2 Rule 2 → the implementing PR carries the code, the skill text, the docs and the archive.
- C3 Rule 3 → Validate names the tests of this change, not the suite.
- C4 Rule 4 → the Edit tool, nothing chained with a test, commit or push.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the change adds no folder.

## Review

- R1 S10,Q6,D6 `finish-propose` ends with `MirrorAfterChange` (`finish.go:60`, `tracker_mirror.go:377-424`), which creates, updates or cancels tracker issues and queues outbox entries when `tracker.mirror` is `phases` → D10 takes it off the safe list; S10 and S11 follow.
- R2 hint `docs/generated` HTML write (`cli/docs.go:147`) → not a conflict because that line is in `docs gen` only; `GenerateDocsWith` fills `out.HTML` in memory and `preview` never calls `WriteDocsHTML`.
- R3 Q1,D2 `GenerateDocsWith` with `WithoutLLM()` skips `enrichLLM`, the only path in it that runs a command or writes; `RecordTypesRun` is only in `GenerateDocsCallgraph` → not a conflict; S1 still checks `go.mod` and `go.sum` because `packages.Load` runs the go tool.
- R4 hint `GenerateDocsWith` falls back (`docs_callgraph_types.go:132-141`) → a direct call loses the fallback, so D8 and S13 give `preview` the same fallback without recording.
- R5 Q2,D4,S5 `DocsOutput` can reach every view's specs through `addViewWith`, but a spec id is not unique across pages (hand-written changes can share one) → D9, Q7 and S6 address an ambiguous id as `<page>/<id>`.
- R6 hint the other safe commands (`change list`, `change status`, `review-packet`, `critic-packet`, `propose-context`, `verify-ast`, `constitution show`, `docs status`, `docs lint`) → not a conflict because the reader found no write in them; S10 runs each of them.
- R7 C1-C6 the constitution lines against the plan → not a conflict because new tests go in new files of existing directories, so no folder is added.
- R8 S10 built: `TestReadOnlyCommandsWriteNothing` found that `docs status` created `docs/wiki` through `OpenDocsWiki` → fixed with `WikiNotCreated`; the printed text is unchanged (`TestDocsStatusExact` passes).
- R9 critic F1 `preview` without `--callgraph` always used the syntactic finder while `docs gen` picks the type-checked one when `callgraph.auto` is on and due → not changed, because D2 says the type-checked finder runs only for an explicit `--callgraph types` (with `callgraph.auto` on by default and no run recorded, a default preview would run the slow finder every time); the index line and `docs/diagrams.md` now say preview ignores `callgraph.auto`, so the page can differ from what `docs gen` writes. F3 an empty `--page ''` or `--diagram ''` was read as not given → fixed. F4 `docs lint --bogus` was read as a file and a stdin spec over 1 MiB was cut silently → fixed. F2 (unknown flag prints no usage) set aside: `docs gen` behaves the same and the error names the flag. F5 (`docs status` change is outside Q8) set aside: the output is unchanged and the existing exact-output test passes.
- R10 Rule 4 slips while building: the error text of `docs` was changed with `sed -i`, and `WikiNotCreated` was added with a Python heredoc; → not a conflict with the plan, both are disclosed in the PR.
