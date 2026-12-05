```change
name: docs-c4-diagrams
status: complete
packages: []
```

## Why

C4 is how many teams explain a system: who uses it (context), what it is built from (containers), and what is inside one container (components). The user said C4 is important and that, later, a reader should be able to click into a namespace and navigate inside it. C4 diagrams are not linear flows: an element is a person, a software system, a container or a component, it has a name, a technology and a description, and relationships are labelled arrows between any two elements. This change adds the `c4` kind to the spec format created by `docs-diagram-kinds`, drawn with the usual C4 look. Clicking from one level into the next is the follow-up change `docs-diagram-drilldown`.

## User request

"the c4 is important as well we should plan in the future click into a namespace and navigate inside of it to understand how it works", then "plan all three" (diagram kinds, C4 and drill-down). This is the second of the three.

## Acceptance

- A spec file with `kind` set to `c4` is drawn as a C4 diagram: persons, software systems, containers and components as boxes that show the name, the type and technology line and a short description, and labelled relationship arrows between them.
- External systems are drawn grey and internal elements in the blue shades of C4, and a legend names the element types that appear.
- An element can sit inside a boundary box that carries the name of its system or container.
- A context diagram and a container diagram of qrtx can be written as two spec files and render legibly.
- The diagram appears in the wiki as an SVG asset and on the local page with pan and zoom, and takes the `group` colours when a group is set.
- `qrtx docs lint` and `docs gen` name the file, the diagram and the element or relationship of every error.

## Requirements

- Q1 A `c4` spec SHALL have a `level` of `context`, `container` or `component`, and SHALL list `elements` and `relationships`, each element SHALL have a `type` of `person`, `system`, `container` or `component`, a name, and optionally a `technology`, a `description`, `external` and a `boundary`.
- Q2 The renderer SHALL draw each element with its name, its type and technology line and its description truncated after three lines with an ellipsis, persons with a head and shoulders shape, and external elements in grey, in a box tall enough for the name, the type line and three description lines.
- Q3 An element with a `boundary` SHALL be drawn inside the boundary box of the element it names, and the box SHALL carry that element's name and type.
- Q4 Each relationship SHALL be drawn as a labelled arrow from one element to another with its `technology` in brackets.
- Q5 Lint SHALL reject a `c4` spec with an unknown element in a relationship, a boundary that is not a system or container, a boundary cycle, a duplicate id, a field of another kind, or a size over the limits, and each error SHALL name the file and the element or relationship.
- Q6 The legend SHALL list the element types present and the group names present, and nothing else, and a `group` SHALL colour an element's stroke as for flow nodes.
- Q7 The diagram SHALL appear on the local page with pan and zoom, and the same input SHALL give the same bytes on every run.

## Scenarios

- S1 (Q1) WHEN the qrtx context spec has a developer person, the qrtx system and two external systems THEN the SVG has four boxes, the person with a head shape, the external ones grey, and a relationship arrow labelled `Runs commands` from the developer to qrtx.
- S2 (Q2) WHEN an element has a technology and a description THEN its box shows the name, `[Container: Go]` and the description wrapped inside the box without overflowing it.
- S3 (Q3) WHEN three components name the container `cli` as their boundary THEN the SVG draws one dashed box around the three, titled with the name of `cli` and its type.
- S4 (Q4) WHEN a relationship has the technology `HTTPS` THEN its label reads the text then `[HTTPS]`.
- S5 (Q5) WHEN a relationship names the element `ghost` THEN lint prints the file, the diagram id and `relationship 2 names element "ghost"`, and `docs gen` writes nothing.
- S6 (Q5) WHEN a component names another component as its boundary, or two elements name each other THEN lint names the element and says a boundary must be a system or container and must not loop.
- S7 (Q6) WHEN a diagram holds a person, a system and an external system and no group THEN the legend lists those three types and nothing else.
- S8 (Q6) WHEN two containers have different groups THEN their strokes differ and the legend names both groups.
- S10 (Q3) WHEN a diagram has two boundaries with three members each and an element with no boundary THEN each box surrounds only its own members, no non-member lies inside a box, and the two boxes do not overlap.
- S11 (Q5) WHEN a container that is the boundary of other elements names a system as its own boundary THEN lint names the element and says boundaries do not nest.
- S9 (Q7) WHEN the local page shows a c4 diagram THEN drag, wheel and double click act on it, and two `docs gen` runs give identical files.

## Decisions

- D1 C4 uses its own lists, `elements` and `relationships`, not nodes and flows, because relationships connect any two elements and a flow is a chain. Rejected: a role on a node plus flows, because the chain rule would forbid a context diagram where one system talks to three others.
- D2 The levels context, container and component are three spec files of the same `c4` kind, each with a `level` of `context`, `container` or `component` for the title and the legend, and nothing in this change links one to another. Rejected: one file holding all levels, because drill-down needs each level addressable on its own and the follow-up change links them.
- D3 The layout is a deterministic grid, three columns wide for six elements or fewer and four otherwise (seen on the first render: four columns put a context diagram's neighbours too far from the ones they talk to, and arrows crossed boxes), with labels wrapped onto up to three short lines so they fit between neighbours. Elements without a boundary keep list order; the members of one boundary are placed together as whole rows of the grid, starting on a new row, and may therefore move from their list position, so the bounding rectangle of a boundary holds only its own members and a margin. Rejected: automatic graph layout, because it is not byte-stable.
- D4 C4 colours are fixed: person dark blue, internal system blue, external grey, container mid blue and component light blue, as in the C4 model examples. Rejected: user-chosen colours, because C4 readers rely on the convention and `group` already gives a free choice through the stroke.
- D5 No Mermaid block for C4. Rejected: Mermaid's C4 syntax, because it is experimental and renders differently from the SVG.
- D6 No draw.io export for C4 in this change. Rejected: mapping to draw.io shapes now, because it can follow the other kinds together.
- D7 Limits for a `c4` spec are 48 elements and 96 relationships. Rejected: no limit, because the SVG size would be unbounded.
- D9 An element that other elements name as their `boundary` is drawn as the dashed frame, not as a box, and a frame may not itself name a boundary, so boundaries do not nest. Rejected: nested frames, because placing whole rows of members inside a frame that sits inside another frame cannot stay byte-stable on a four-column grid without a real layout engine; a system with containers, or a container with components, covers the C4 levels this change draws.
- D8 The code level of C4 is the architecture view qrtx already generates from the source, not a `c4` spec, and tying the two together is the job of `docs-diagram-drilldown`. Rejected: generating a `c4` spec from packages here, because the namespace navigation it needs is not designed yet.

## Risks

- Description text wrapped in a fixed box can overflow → the renderer wraps at a fixed width, truncates after three lines with an ellipsis in a box sized for them (Q2), and scenario S2 checks the box.
- Boundary boxes of different systems could overlap or cover other elements on the grid → members of one boundary take whole rows (D3) and S10 checks that no non-member lies inside a box and that boxes do not overlap.
- `docs-gen-flow-layout` also edits `docs_layout.go` and changes how a flow places its nodes → this change adds `docs_c4.go` with its own grid placement and touches `docs_layout.go` only to collect groups in `specGroups`, so a merge of either order is a small conflict at most; the flow goldens are not its business.

Deploy: n/a (docs generation only; no data persists beyond generated files).

Rollback: revert the commit, then delete the c4 SVG assets and pages that `docs gen` already wrote to the wiki and to `docs/generated`, which are not tracked by git and are not removed by a revert, and run `docs gen` again; nothing else persists.

## Observed

- The `kind` field, `LoadHandSpecs`, the group palette, `legendSVG` and the viewport script are merged (pull requests 110 and 113). The source now lives under `src/core/`, so every file below is `src/core/<name>`. `src/core/docs_spec.go` has `KindFlow`, `KindSequence`, `KindUseCase` and `KindOf`; `LintSpecLimits` switches on the kind to `lintSequence` and `lintUseCase` in `src/core/docs_spec_kinds.go`, which also has `strayFields`; `src/core/docs_gen.go` `addViewWith` switches on `KindOf` to write one SVG asset per spec; `src/core/docs_html.go` `writeKindView` draws a kind in the viewport; `src/core/docs_layout.go` `specGroups` collects the groups of nodes, participants, actors and use cases; this change adds the `c4` kind to each of those places.
- The fixtures of the other kinds are `src/core/testdata/docs/ticket-sequence.json` and `ticket-usecase.json`, tested by `src/core/docs_kinds_test.go` (`TestSpecLintKinds`, `TestRenderSVGSequence`, `TestRenderSVGUseCase`, `TestDocsGenKinds`, `TestRenderHTMLKinds`); the c4 tests go in a new `src/core/docs_c4_test.go`. Tests run with `go test -run <Name> ./src/core`.
- `docs_arch.go` builds the architecture view: `archSpec` makes one flow diagram of packages, `splitArch` splits a large tree by directory prefix, and `docNodeID` makes the ids; it is the source for the code level.
- `docs_layout.go` has `gridHeight`, `legendHeight` and `nodeColour`, which a c4 element can reuse for its stroke when it has a group.
- `docs_html.go` renders each diagram in a viewport with pan and zoom, and `docs_gen.go` `addViewWith` writes one SVG asset for each spec.
- Names the tasks use, existing: `src/core/docs_spec.go`, `src/core/docs_spec_kinds.go`, `src/core/docs_gen.go`, `src/core/docs_html.go`, `src/core/docs_layout.go`, `src/core/docs_md.go`, `src/core/docs_md_kinds.go`, `docs/diagrams.md`, `CHANGELOG.md`, `lintSequence`, `strayFields`, `specGroups`. New, added by this change: `src/core/docs_c4.go`, `src/core/docs_c4_test.go`, `src/core/docs_kinds_test.go`, `src/core/testdata/docs/c4-context.json`, `src/core/testdata/docs/c4-container.json`, `elements`, `relationships`, `lintC4`, `TestSpecLintC4`, `TestRenderSVGC4`, `TestDocsGenC4`, `TestRenderHTMLC4`.

## Assumptions

- `docs-gen-hand-specs` and `docs-diagram-kinds` are merged (pull requests 110 and 113), and the `src/` layout is in place.
- The qrtx context diagram has the people and systems the repository already names: the developer, the wiki, the tracker and the LLM command.

## Non-goals

- Clicking from one diagram into another and the namespace navigation (`docs-diagram-drilldown`).
- Generating C4 diagrams from the source.
- Text width is measured in characters, not pixels, so wide (CJK) or all-capital names and labels can overflow a box.
- The dynamic, deployment and system landscape C4 diagrams.

## Deferred

- `docs-diagram-drilldown`: links between levels and into a namespace.
- draw.io export of the new kinds.

## Tasks

### Phase 1 The c4 spec model and lint accepted

- [x] 1.1 In `src/core/docs_spec.go` add the `c4` kind with `elements` and `relationships`, and in `src/core/docs_spec_kinds.go` add `lintC4` (called from the kind switch, and `strayFields` for the other kinds' fields) with the limits of D7, the boundary rules and the file, diagram and element in every error; test it in `src/core/docs_c4_test.go`; verify: `go test -run TestSpecLintC4 ./src/core`; covers S5,S6,S11 (the unknown-kind message in `src/core/docs_kinds_test.go` changes with it)
- [x] 1.2 Add `src/core/testdata/docs/c4-context.json` and `src/core/testdata/docs/c4-container.json` for qrtx and check in `src/core/docs_c4_test.go` that they load and lint; verify: `go test -run TestDocsGenC4 ./src/core`; covers S1,S3

### Phase 2 The c4 renderer accepted

- [x] 2.1 Add `src/core/docs_c4.go` with the SVG renderer: grid placement with boundary members together, boxes with name, type and technology line and wrapped description, the person shape, grey external elements, dashed boundary boxes and labelled relationship arrows; verify: `go test -run TestRenderSVGC4 ./src/core`; covers S1,S2,S3,S4,S10
- [x] 2.2 In `src/core/docs_c4.go` draw the legend of the types present, and in `src/core/docs_layout.go` make `specGroups` collect the groups of c4 elements so their strokes use the group colours; verify: `go test -run TestRenderSVGC4 ./src/core`; covers S7,S8

### Phase 3 Wiring and docs accepted

- [x] 3.1 In `src/core/docs_gen.go` write the SVG asset of each `c4` spec (no Mermaid block, no draw.io file), in `src/core/docs_md.go` and `src/core/docs_md_kinds.go` describe it as text for the wiki page, and in `src/core/docs_html.go` show it in the viewport with pan and zoom; verify: `go test -run TestRenderHTMLC4 ./src/core`; covers S9
- [x] 3.2 Add a C4 section to `docs/diagrams.md` and an entry to `CHANGELOG.md`; verify: `go test -run TestDocsGenC4 ./src/core`; covers S9

## Validate

- [x] V1.1 `go test -run TestSpecLintC4 ./src/core` covers S5,S6,S11
- [x] V1.2 `go test -run TestRenderSVGC4 ./src/core` covers S1,S2,S3,S4,S7,S8,S10
- [x] V1.3 `go test -run TestDocsGenC4 ./src/core` covers S9
- [x] V1.4 `go test -run TestRenderHTMLC4 ./src/core` covers S9

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here and passes `finish-propose` before code.
- C2 Rule 2: archive in the implementing PR → the archive step runs on the implementing branch before its PR.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → edits use the Edit tool and tests run in their own commands.
- C5 Rule 5: Long test runs go in the background → runs over a minute go in the background.

## Review

- R1 Risks,S10 the risk that two boundaries overlap promised a check no scenario made → S10 now checks it and task 2.1 and V1.1 cite it.
- R3 Q6,S8 the legend was promised to list exactly the types while S8 expects group names in it → Q6 now lists the types and the group names present.
- R4 D3,Q3,S10 a boundary rectangle on a four-wide grid could cover non-members → D3 places members as whole rows and S10 checks for non-members inside a box.
- R5 D2,Q1 `level` appeared in a decision but not in the requirements, and Q5 rejects other fields → Q1 now requires `level`.
- R6 Q2,Risks a full description could not fit the 84 unit box and the risk truncated it → Q2 states the truncation and a taller box.
- R7 Rollback a revert leaves the untracked generated files in the wiki and `docs/generated` → Rollback now names the clean-up.
- R2 D8,Q1 D8 says the code level is the existing architecture view while Q1 lists no code element type → not a conflict because the four `type` values are person, system, container and component, the `level` field of D2 only names a diagram's level, and the code level is left to `docs-diagram-drilldown`.
