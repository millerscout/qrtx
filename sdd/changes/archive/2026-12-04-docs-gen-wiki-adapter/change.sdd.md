```change
name: docs-gen-wiki-adapter
status: complete
packages: []
```

## Why

qrtx has no auto-documenting. A plan or archived change leaves text only: `contract.sdd.md` `## Behaviour` blocks and a hand-ticked `## Wiki` checkbox. Nobody can see the architecture, the change workflow or what a scenario does without reading code, and the wiki roadmap item `wiki-adapter` was never built.

The approach borrows the model of the architecture-diagram skill the user pointed to (github.com/konraddzbik/architecture-diagram-skill): a diagram is a small spec of **nodes** plus ordered **flows**, where each flow is a linear sequence of steps between nodes, so a reader steps through what happens instead of staring at boxes and arrows. qrtx applies that one model to three views and fills it from code, not by hand:
1. **Architecture:** nodes are the repository's Go packages (a package with a `contract.sdd.md` links to it); each flow is an import chain from a `cmd/*` binary, so it shows structure and not runtime calls.
2. **Workflow:** nodes are the lifecycle stages and tools; flows are propose, apply, archive and sync.
3. **BDD:** each `S<n>` scenario of a change becomes a flow, WHEN at the start and THEN at the end.

The spec renders to a static SVG per flow (for the wiki), a self-contained interactive HTML page (local), Mermaid text and a Markdown description. The work is four reviewable pieces: a `wiki@v1` contract with a built-in `fs` engine that stores pages and SVG, the spec with its lint and renderers, the three generated views, then `propose-context` enrichment and publish at archive.

## User request

The user asked for auto-documenting built into qrtx: generate the C4 diagrams, the workflow and similar views, use them to enrich the plan, and add them to the wiki through the integration. They asked whether the wiki supports SVG, then said to add the wiki adapter to the plan. They then pointed to the architecture-diagram skill as the way they like to solve the architecture problem, and asked for the same approach for BDD and for the workflow.

## Acceptance

- `qrtx docs gen` writes, for the repository, an architecture view, a workflow view and, for each change, a BDD view, and running it twice with no code change produces identical output.
- Each view can be stepped through flow by flow in a local self-contained HTML page, and exists as a static SVG per flow.
- A page the user wrote by hand in the wiki survives every regeneration and publish; only text between generated markers changes.
- The wiki stores and returns the generated SVGs, and an SVG carrying a script is not stored as is.
- `qrtx change propose-context --change <slug>` lists the components the change touches and their neighbours, with a diagram source, next to the existing output.
- Archiving a change publishes the refreshed docs to the wiki and, when the change has a `## Wiki` task, ticks it; if the wiki is unreachable, or the publish cannot even be queued, the archive still completes, and `qrtx docs publish --retry` sends what is queued.

## Requirements

- Q1 The `wiki@v1` contract SHALL carry pages as text and assets as bytes (SVG included), be served by the existing adapter kit as a new `kind`, and leave the `tracker` kind and its protocol unchanged.
- Q2 The built-in `fs` wiki engine SHALL store each page and asset with a version, SHALL write atomically, and SHALL reject a write whose base version is stale.
- Q3 A generated chunk SHALL be written only between its own begin and end markers, and text outside any marker SHALL never be modified or removed by generation or publish.
- Q4 The wiki SHALL refuse to store an SVG that contains script, event-handler attributes, `foreignObject` or external references, and SHALL name the offending construct.
- Q5 `qrtx docs gen` SHALL derive a diagram spec (nodes and linear flows) deterministically for the architecture, workflow and BDD views, with no LLM and no network. Architecture nodes SHALL come from every Go package in the repository, and a `contract.sdd.md` SHALL only add a link and its behaviour to the node.
- Q6 `propose-context` SHALL add the touched components and their graph neighbours, and SHALL keep every existing field and its truncation behaviour.
- Q7 Archive SHALL publish the generated docs and tick `## Wiki` when the change has one (warning, not failing, when the tick cannot be written), and neither a wiki failure nor a failure to queue the publish SHALL block or undo the archive move.
- Q8 The operator SHALL see what was generated, what was published, what is queued, how many Go packages have a contract and how many scenarios have no mapped component, through `qrtx docs status`.
- Q9 A spec SHALL be linted before rendering: unique ids, every step naming existing nodes, flows linear, at most 12 nodes per diagram and at most 6 flows per view, with a non-zero exit and the reason on failure.
- Q10 The BDD view SHALL turn each scenario of a change into one flow whose end steps are the WHEN actor and the THEN result, and whose middle steps are the components that the change's tasks name for that scenario.
- Q11 Generated HTML SHALL be one self-contained file that makes no network request, and generated SVG SHALL pass the wiki's own SVG check.

## Scenarios

- S1 (Q1) WHEN a `wiki` envelope reaches a plugin that serves only `tracker`, or a `tracker` envelope reaches a wiki-only plugin, THEN it fails with `invalid` and every existing tracker test still passes.
- S2 (Q1) WHEN an SVG asset is put and then read back THEN the bytes and the `image/svg+xml` type are identical.
- S3 (Q2) WHEN two writers put the same page with the same base version THEN exactly one succeeds and the other gets a conflict error naming the current version.
- S4 (Q2) WHEN the process is killed during a write THEN the page holds either the old or the new version in full, never a partial file.
- S5 (Q3) WHEN a page has hand-written text above and below a generated chunk and the chunk is regenerated THEN the text outside the markers is byte-identical.
- S6 (Q3) WHEN a page has a begin marker with no end marker THEN generation refuses to write, reports the page, and changes nothing.
- S7 (Q4) WHEN an SVG with a `<script>` element, an `onload` attribute, a `foreignObject` or an `href` to another host, or a CSS `url(...)` or `@import` to another host is put (the SVG namespace URI `xmlns="http://www.w3.org/2000/svg"` is exempt) THEN the put fails and names the construct, and a clean SVG is stored.
- S8 (Q5) WHEN `qrtx docs gen` runs twice with no change in between THEN every output file is byte-identical; no output file contains a timestamp, a commit id or an absolute path.
- S9 (Q5) WHEN the repository has no Go package THEN `qrtx docs gen` says there are no components for the architecture view, exits non-zero, and writes no empty diagram; the workflow view is still written.
- S10 (Q6) WHEN a change lists a package with graph neighbours THEN propose-context names the package, its callers and callees, and a diagram source, and the existing `code_hits`, `overlap` and `existing_behaviour` fields are unchanged.
- S11 (Q7) WHEN a change is archived and the wiki is unreachable THEN the change is moved to `archive/`, `## Wiki` stays unticked, and the publish is queued.
- S12 (Q7) WHEN `qrtx docs publish --retry` sends a queued publish and it succeeds THEN the page is updated once and the `## Wiki` task is ticked, and running it again changes nothing.
- S13 (Q8) WHEN `qrtx docs status` runs THEN it lists the last generation time, the published page versions, any queued publishes, the Go packages that have a contract out of all Go packages, and the scenarios with no mapped component.
- S14 (Q9) WHEN a spec has a step naming a node that does not exist, a duplicate id, or a branching flow THEN lint exits non-zero, names the flow and step, and nothing is rendered.
- S15 (Q9) WHEN the component graph has more than 12 nodes THEN the architecture view is split by top-level directory into several diagrams, each within the 12-node limit and carrying at most 6 flows (the first 6 binary chains in sorted order, the rest counted in `docs status`), and lint passes on each.
- S16 (Q10) WHEN a scenario's covering tasks name files in two graph packages THEN its flow runs actor, package A, package B, result in that order; WHEN no task names a file that maps to a package THEN the flow is the two steps actor and result.
- S17 (Q11) WHEN the generated HTML is opened with the network blocked THEN it renders and steps through every flow, and a scan of the file finds no `href`, `src` or `url(` target that starts with `http` (the SVG namespace URI is exempt).
- S18 (Q11) WHEN a generated SVG is put through the wiki `put_asset` THEN it is accepted.
- S19 (Q7) WHEN a change with no `## Wiki` section is archived and the publish succeeds THEN the docs are published, no checkbox is added, and the output says there was no `## Wiki` task to tick.
- S20 (Q7) WHEN the publish cannot be queued (the docs queue is unwritable) THEN the archive still moves the change, the failure is printed with the command to run later, and the exit code is 0.
- S21 (Q1) WHEN `qrtx-wiki-http` serves an asset THEN the response carries `Content-Security-Policy: sandbox` and `X-Content-Type-Options: nosniff`.
- S22 (Q7) WHEN the `## Wiki` box exists but its file cannot be written THEN archive prints a warning naming the file, still exits 0, and `docs status` shows the publish as done and the tick as pending.

## Decisions

- D1 Add the wiki as a new `kind` on the existing adapter kit (`providers/kit/serve.go` dispatches by `kind`) and the built-in `fs` engine behind it. Rejected: a separate plugin protocol because the envelope, error codes and plugin discovery already exist and tracker-providers Q11 prepared the kit for it.
- D2 Build only the `fs` driver now. Rejected: `gcs` and `s3` in the first change because the user needs a working wiki, not three stores, and the contract is the same for all of them. They go in Deferred.
- D3 Generate the spec and every output in Go, deterministically. Rejected: LLM-written HTML as the skill does, because LLM output differs on every run, which breaks S8 and makes each regeneration a noisy diff. An optional LLM command that adds prose is Deferred.
- D4 Use the skill's model, nodes plus linear flows, as the one spec for architecture, workflow and BDD. Rejected: Mermaid as the primary format because it shows structure but not a sequence a reader can step through. Mermaid stays as an export.
- D5 Render SVG in Go with a fixed grid layout (columns and rows at fixed positions, like the skill's grid), with no external renderer. Rejected: mermaid-cli (needs Node and Chromium, which does not fit a single Go binary) and a D2 dependency (size and licence unchecked). This removes the earlier render command, so SVG needs no configuration.
- D6 Write our own HTML template and CSS. Rejected: copying the skill's `template.html`, because its files were not read in this planning pass (only the README and `SKILL.md`), and copying would carry its MIT notice into this repository. If the apply step reuses any of its text or CSS, it keeps the MIT notice in `NOTICE`.
- D7 Keep the generated HTML local (`docs/generated/*.html`) and do not publish it to the wiki. Rejected: publishing it as an asset, because HTML carries script by design and would defeat the SVG check (Q4). The wiki gets SVG, Mermaid and Markdown.
- D8 Adopt the skill's limits: at most 12 nodes per diagram, at most 6 flows per view, linear flows only. Rejected: branching and parallel steps in v1 because they need a layout the grid cannot give; a branch becomes two flows. An over-limit graph is split (S15) instead of cluttered.
- D9 Build the BDD flow from the scenario text for the ends and from the files named in the covering tasks, mapped to packages through the graph, for the middle (S16). Rejected: asking the planner to annotate each scenario with components, because it adds work to every plan and plans written before it would have none. Rejected: guessing components from words in the scenario, because that is not deterministic.
- D10 Mark generated chunks with `<!-- qrtx:begin <id> -->` and `<!-- qrtx:end <id> -->` and treat everything else as the user's. Rejected: regenerating whole pages because it would overwrite hand-written text (S5).
- D11 Sanitize SVG on put by rejecting unsafe constructs. Rejected: silently stripping them because a diagram that changed on the way in is a surprise, and the error tells the author what to fix.
- D12 Publish at archive through a separate docs queue (a `docs-queue/` directory next to the tracker outbox, in `trackerStateDir`, which is not tracked by git), written after the move succeeds and sent by `qrtx docs publish --retry`, which `qrtx docs gen` and `qrtx docs status` also run first. Rejected: reusing the tracker outbox (`queueArchiveTracker` in `tracker_lifecycle.go:391`) because it is tracker-only (`sendEntry` in `tracker_outbox.go:353` answers `invalid` to any other op and the entry is then dropped from retry), drains only for changes with linked issues (`cli/cli.go:445-460`), and its queueing failure aborts the archive (`change.go:367-370`), which S20 forbids. Rejected: publishing inline in `ArchiveChange` because a wiki outage would then block the archive (S11), and Rule 2 requires archive to land with the PR.
- D13 Do the work before `gherkin-export` and `test-evidence`, which the roadmap placed first. The user asked for the wiki now; the BDD view here reads scenarios straight from `change.sdd.md` and does not export `.feature` files or need test evidence. Rejected: waiting for those changes because nothing here depends on them. Exporting Gherkin and linking evidence are Deferred.
- D14 Name the plugin binary `qrtx-wiki-http` and the command `qrtx docs`. Rejected: the roadmap's `sdd-wiki-http` because the tool was renamed to qrtx; `sdd/` paths and `.sdd.md` files keep their names.
- D15 Build architecture nodes from every Go package and use a contract only as enrichment. Rejected: reusing `BuildGraph` as is, because it is gated on `contract.sdd.md` and gives an empty diagram on this repository, which would fail the first acceptance bullet. `BuildGraph` and `graph_neighbors` stay unchanged for their current callers.
- D16 Leave archive's own task check alone: a `## Wiki` checkbox that the user wrote by hand in a non-phased change is counted by `ChangeProgress` and already blocks archive until ticked, while a phased change counts only `phases/*.md` (`change.go:181-193`). Rejected: excluding `## Wiki` from the count, because that changes archive behaviour for every existing plan and is not needed for this change. The new publish adds no checkbox and no blocking task.
- D17 Publish at archive only when `.sdd.yaml` has a `docs.wiki` block. Rejected: always on, because every archive in every project would then create `docs/wiki` and `docs/generated` for a project that never asked for docs.

## Risks

- Inline SVG can carry scripts, and a wiki viewer may render it → S7 rejects unsafe constructs on put, our own renderer emits none (S18), and `qrtx-wiki-http` sets `Content-Security-Policy: sandbox` and `X-Content-Type-Options: nosniff` on assets (S21).
- Few packages have a `contract.sdd.md` (two in this repository, both under `testdata/`) → the architecture view draws every Go package and links a node to its contract only when one exists; `docs status` shows how many have one (S13), and S9 refuses an empty diagram.
- A BDD flow for a scenario that no task covers has only its two ends → the flow is still written and `docs status` counts scenarios with no component (S13), so a thin plan is visible.
- A retried publish ticks `## Wiki` inside the archived manifest, which can be after the PR merged → the tick is best-effort, `docs status` is the source of truth for what was published, and a missing or already ticked box is left alone.
- Two machines publish to the same `fs` wiki at once → Q2 base-version conflict (S3) rejects the second writer instead of overwriting, and the entry stays queued for `qrtx docs publish --retry`.
- The `## Wiki` checkbox does not exist in the template today, so some archived or active changes lack it → the archive step adds no checkbox when the section is absent and says so (S19). No archived change under `sdd/changes/archive/` has one today.
- A fixed grid layout can look cramped for dense graphs → the 12-node limit and the split (S15) keep each diagram on the grid.

Deploy: ship the `wiki@v1` contract and the `fs` engine first, then the spec, lint and renderers, then the three views and `qrtx docs gen`, then the propose-context fields, then the archive publish. Each phase works alone; an older qrtx ignores the new `kind` and the `docs` section of `.sdd.yaml`.

Rollback: n/a for code. For data, delete the generated chunks between their markers and `docs/generated/`; hand-written text is never touched by this change.

## Observed

- `providers/kit/serve.go:32-52` dispatches an envelope by `kind` and answers `invalid` for a kind the plugin does not serve; this is where `wiki` is added.
- `adapter.go:1-30` re-exports the adapter envelope and error codes from `tracker`; `docs/tracker-protocol.md` documents the envelope and plugin discovery that `wiki@v1` reuses.
- `spec_sections.go:84-102` and `finish.go:238` parse `covers S<n>` only into a set of scenario ids for the coverage check; nothing links a `covers` clause to the files of its own task, so the BDD view needs its own parser (task 3.3).
- `graph.go:16-64` defines `DependencyGraph` and `BuildGraph`, which only walks packages with a `contract.sdd.md` (`FindContractPackages`). Only `testdata/pkgok` and `testdata/pkgdrift` have one in this repository, so a contract-gated architecture view would be empty on qrtx itself. `goImportsInPackage` (`graph.go:118`) reads the imports of any package, but `moduleImportToPkg` (`graph.go:105-115`) returns an empty result unless the target directory has a `contract.sdd.md`, so the view needs its own module-prefix resolver and a walk over all Go packages (D15). There are 23 Go package directories outside `testdata` here, 5 of them `cmd` binaries, so the 12-node split applies to this repository.
- `ast_exports.go:21` `loadPackageExports` gives exported symbols per package, used for node detail.
- `change.go:338-380` `ArchiveChange` validates, queues tracker writes with `queueArchiveTracker` before moving, promotes behaviour, then renames. `queueArchiveTracker` is defined in `tracker_lifecycle.go:391`; `queueEntry` in `tracker_outbox.go:103` refuses a hand-edited tracker block, and an error there aborts the archive.
- `change.go:195-212` `ChangeProgress` parses the whole `change.sdd.md` for a change without `phases/`, and the `phases/*.md` files for a phased one; `ArchiveChange` refuses while `Done < Total`.
- `tracker_outbox.go:52` puts the tracker outbox in `trackerStateDir`, not in the tracked plan directory.
- `living.go` appends archived scenarios to each package contract's `## Behaviour` section.
- `propose_context.go:19-75` defines `ProposeContextOpts`, `ProposeContextReport` and `ProposeContext`; `ProposeContextReport` already has `graph_neighbors` (contract import edges touching the draft packages, built by `graphNeighbors` at line 153); the new `components` field reuses it and adds each package's callers and callees as separate lists plus a diagram source.
- `docs/format.md` defines `- S<n> (Q<n>) WHEN … THEN …` scenarios and `covers S1,S2` on tasks and Validate lines, which is the input of the BDD view.
- `sync_watch_test.go:34` and `CHANGELOG.md:104` show a `## Wiki` checkbox exists in manifests as a manual task; no Go code generates or reads it.
- `sdd/changes/archive/2026-11-26-tracker-providers/change.sdd.md:165` and `qrtx-product/docs/product-plan.md:40` describe the wiki engine as planned, not built. No file under `docs/` mentions SVG, images or attachments.
- `skills/sdd-propose/SKILL.md` is the embedded planner skill that `cli/setup.go:617` installs into `.claude/skills`; it tells a planner what to read from propose-context.
- `go.mod` has no Mermaid, D2 or SVG library.
- The architecture-diagram skill (read: its repository page and `SKILL.md` v1.7.0, MIT licence) uses nodes plus linear flows, a seven-role colour set, a fixed grid, at most about 12 nodes and 6 flows, and keeps checking and export in dependency-free scripts while the HTML is written by the model from a template. Its template, scripts and examples were not read.
- `qrtx constitution show` lists Rule 1 (sdd plans with sdd) and Rule 2 (archive in the implementing PR). Active changes `release-tag-workflow` and `tracker-assignee` both list `packages: []`, so there is no declared overlap.

## Assumptions

- "The wiki" means the built-in engine from the roadmap, with the `fs` driver. If the user means Confluence or the GitHub wiki, only the phase 1 driver changes; the generator and chunks stay the same.
- "The same approach for BDD and workflow" means the same nodes-and-flows spec and outputs, not Gherkin `.feature` files.
- The interactive HTML is for local reading; the wiki gets the static SVG, Mermaid and Markdown.
- One repository, one wiki root, set by a `docs:` block in `.sdd.yaml`; the default root is `docs/wiki`, and the block also turns on publishing at archive (D17).
- Generated pages live under `docs/generated/` in the wiki root and are named by view, package and flow.

## Non-goals

- `gcs` and `s3` drivers, PR drafts and an LLM command.
- Parsing prose in WHEN or THEN to find components.
- Changing archive's task counting or the tracker outbox.
- Exporting `.feature` files, linking wiki pages to test evidence, and draw.io export.
- Branching or parallel flow steps, and drag-to-edit layout.
- A wiki viewer UI; the engine and `qrtx-wiki-http` only store and serve bytes.
- Two-way sync from wiki edits back into contracts.

## Deferred

- `wiki-object-store`: `gcs` and `s3` drivers with conditional writes.
- `wiki-pr-drafts`: generated chunks proposed as a pull request instead of written directly.
- `wiki-llm-enrich`: a pluggable LLM command that adds prose around generated chunks and names components for scenarios no task covers.
- `gherkin-export`: `.feature` files from scenarios, and `wiki-evidence-links` to join them to `test-evidence` once both exist.
- `docs-gen-callgraph`: architecture flows from static call-graph analysis, so a flow shows real calls instead of an import chain.
- `docs-gen-drawio`: a draw.io export of the spec.

## Tasks

### Phase wiki contract and fs engine
{: id="phase-01" status="accepted" file="phases/01-wiki-contract-fs-engine.md"}

### Phase diagram spec, lint and renderers
{: id="phase-02" status="accepted" file="phases/02-spec-lint-renderers.md"}

### Phase architecture, workflow and BDD views
{: id="phase-03" status="accepted" file="phases/03-views.md"}

### Phase propose-context enrichment
{: id="phase-04" status="accepted" file="phases/04-propose-context-enrichment.md"}

### Phase publish at archive
{: id="phase-05" status="accepted" file="phases/05-publish-at-archive.md"}

## Validate

- [ ] V1.1 `go test ./providers/kit/ ./wiki/... -run 'TestWiki'` covers S1,S2,S3,S4,S7
- [ ] V1.2 `go test ./cmd/qrtx-wiki-http/ -run TestAssetHeaders` covers S21
- [ ] V2.1 `go test . -run 'TestChunk|TestSpecLint|TestRender'` covers S5,S6,S14,S17,S18
- [ ] V3.1 `go test . ./cli/ -run 'TestDocsGen|TestBDDFlow|TestDocsPublish'` covers S5,S8,S9,S15,S16,S18
- [ ] V4.1 `go test . -run TestProposeContextComponents` covers S10
- [ ] V5.1 `go test . ./cli/ -run 'TestDocsQueue|TestArchivePublish|TestDocsStatus'` covers S11,S12,S13,S19,S20,S22
- [ ] V6.1 `go test ./... -run 'Tracker|Kit'` shows existing tracker behaviour unchanged, covers S1

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan is `sdd/changes/docs-gen-wiki-adapter/` in this repository, passed through `qrtx change finish-propose` before any code changes.
- C2 Rule 2 (archive in the implementing PR) → once `finish-apply` exits 0, apply runs `/sdd-archive docs-gen-wiki-adapter` on the implementing branch (step 7 of `sdd-apply`), so the archive move and contract edits land in the same pull request as the code.

## Review

- R1 D1,S1 `providers/kit/serve.go:39-52` answers `invalid` for an unserved kind in both directions → not a conflict because S1 matches the code.
- R2 Q6,S10 `ProposeContextReport` already has `graph_neighbors` (`propose_context.go:62`) → changed Observed and task 4.1: `components` reuses that graph and adds callers and callees as separate lists plus a diagram.
- R3 D12 `queueArchiveTracker` is defined in `tracker_lifecycle.go:391`, not `change.go` → changed the D12 citation.
- R4 D12,S11,S12 the tracker outbox is tracker-only (`sendEntry`, `tracker_outbox.go:353`) and drops an entry whose op it does not know → changed D12: a separate docs queue and `qrtx docs publish --retry` (tasks 5.1, 5.2).
- R5 A5,S12 retry had no trigger, and the archive CLI drains only for changes with linked issues → changed D12 and A5: `qrtx docs publish --retry`, run also by `docs gen` and `docs status`.
- R6 Q7,S20 a tracker-queue failure aborts the archive (`change.go:367-370`) → changed Q7, added S20, and task 5.2 queues after the move and exits 0 on failure.
- R7 A5,Q7,S19 no archived change has a `## Wiki` section → changed A5 and Q7 to "when present", added S19.
- R8 K1,S21 nothing set a CSP header → added S21 and task 1.5: `qrtx-wiki-http` sends `Content-Security-Policy: sandbox` and `X-Content-Type-Options: nosniff`.
- R9 Q4,S7 CSS `url(...)` and `@import` were external references the check missed → changed S7 and task 1.4.
- R10 K2,S13 `docs status` did not list coverage → changed Q8, S13 and task 5.3.
- R11 A1,S9 S9 read as refusing the whole command when there are no contracts → fixed in the redraft: S9 refuses only the architecture view and still writes the workflow view.
- R12 C1 `finish-propose` has not run yet → not a conflict because it is the next step and gates any code.
- R31 Q4,S7 the independent critic showed animate/set elements, `url()` in presentation attributes, an xml-stylesheet instruction and CSS escapes got past the SVG check → fixed in `wiki/svg.go` with tests; D11 still holds (refuse, never strip).
- R32 Q7,S22 the critic noted a failed `## Wiki` tick left no record → the queue entry now stays with `tick_pending`, `docs status` shows it and the next `docs publish --retry` ticks it.
- R13 A3,D5 the SVG text depended on an optional render command → not a conflict because D5 now renders SVG in Go, so S2, S18 and A3 hold without configuration.
- R14 4.2 `cli/setup.go:617` installs skill copies with `skills.InstallKeep` → not a conflict because task 4.2 edits the embedded source in `skills/sdd-propose/SKILL.md` and `init` copies it; an edited local copy is reported as skipped, not overwritten.
- R15 Q5 `scripts/telemetrybench/guard.go:16` reads `CLAUDE_CONFIG_DIR` for telemetry → not a conflict because docs generation reads neither it nor the Claude config.
- R16 Q5,S9,A1 the architecture view was gated on contracts, and this repository has none outside `testdata/` → added D15: nodes from every Go package, contracts as enrichment, and changed S9 to refuse only when there is no Go package.
- R17 Q7,S11,D16 `ChangeProgress` counts a hand-written `## Wiki` box for a non-phased change, so archive can refuse before any publish → not a conflict because this change adds no box and no blocking task; D16 records the existing behaviour and leaves it alone.
- R18 D12 the docs queue location → changed D12: a `docs-queue/` directory in `trackerStateDir`, next to the tracker outbox, not under tracked `sdd/`.
- R19 S8 timestamps, commit ids or paths in output would break byte-identical output → changed S8; the generation time lives in the `docs status` state file, not in any output.
- R20 Q5,D15,3.1 `moduleImportToPkg` drops edges to packages without a contract, and the import graph gives no call paths → changed Observed and task 3.1: a module-prefix resolver, and a flow defined as a first-import chain per binary.
- R21 Q10,S16,3.3 `covers` is not linked to a task's files in any existing parser, and WHEN and THEN have no extraction rule → changed task 3.3: a new parser (task = checkbox plus its verify line, longest package prefix, non-Go paths ignored, `V` lines unused) and the ends are the clauses verbatim; added a Non-goal against parsing prose.
- R22 Q6,S10,4.1 components would share the `graph_neighbors` cap → changed 4.1: its own 20-line limit, and `graph_neighbors` untouched.
- R23 Non-goals,1.5 the non-goal read as forbidding the HTTP server → changed Non-goals to "no wiki viewer UI"; `qrtx-wiki-http` is in scope.
- R24 Q7,S22 a tick that cannot be written had no reported outcome → changed Q7, task 5.2, added S22: warning, exit 0.
- R25 S21,S12,S5,S18 V1.1, V5.1 and V3.1 did not run all their tests → changed those Validate lines.
- R26 S17,Q4 the SVG namespace URI would trip the `http` scan → changed S7 and S17: namespace exempt, scan `href`, `src` and `url(` targets.
- R27 S15,Q9 the 6-flow limit was unproven for a split diagram → changed S15 and task 3.1: first 6 chains per diagram, rest counted in `docs status`.
- R28 2.1 `source` could hold an absolute path → changed 2.1: repo-relative.
- R29 K3 the retry path of a rejected second writer was unnamed → changed the risk: the entry stays queued for `docs publish --retry`.
- R30 D12 `trackerStateDir` is `<git common dir>/sdd` or `.sdd` with a `.gitignore`, untracked either way → not a conflict because the queue is untracked.
