```change
name: docs-diagram-kinds
status: complete
packages: []
```

## Why

`qrtx docs gen` draws one kind of diagram: boxes on a grid joined by linear flows. People who document a system with UML need two more: a use case diagram (actors outside a system boundary, use cases inside, include and extend relations) and a sequence diagram (a lifeline per actor or service, numbered messages in time order, activation bars). The user supplied a ticket vending example that shows both. Both kinds should live in the same spec files as the flow diagrams, share the group colours, the legend and the pan and zoom page, and leave room for the C4 and drill-down changes that follow (`docs-c4-diagrams`, `docs-diagram-drilldown`).

## User request

"i mean use cases, flow diagram, also this example" with an image of a use case diagram (Ticket Selling System: Buy Subscription, Make Charges, Buy Tickets, Survey Sales; actors Clerk, Credit Card Service, Supervisor, Ticket Vending Machine; `<<Include>>` relations) next to a sequence diagram of Buy Tickets (actor, Box Office and Credit Card Service lifelines, activations, numbered messages 1 to 3.1.1.2). Follow-up from the user: C4 matters too, and a reader should later be able to click into a namespace and navigate inside it. This change is the first of three; the other two are planned in their own slugs.

## Acceptance

- A spec file in a change's `diagrams` folder with `kind` set to `sequence` is drawn as a sequence diagram: one lifeline per participant, numbered messages from top to bottom in file order, reply messages dashed, and activation bars where a message marks one.
- A spec with `kind` set to `usecase` is drawn as a use case diagram: a system boundary box, ovals for use cases inside it, actors outside it, a line from each actor to the use cases it takes part in, and labelled include and extend arrows between use cases.
- The ticket vending example of the request can be written as two spec files and renders recognisably like the image.
- Both kinds appear in the wiki as SVG assets and on the local page with pan and zoom, and take the `group` colours and the legend.
- A spec with no `kind`, or `kind` set to `flow`, renders byte for byte as before.
- `qrtx docs lint` and `docs gen` name the file, the diagram and the message or relation of every error in the new kinds.

## Requirements

- Q1 A spec SHALL carry an optional `kind` of `flow`, `sequence` or `usecase`, an empty `kind` SHALL mean `flow`, and a flow spec SHALL render exactly as before.
- Q2 A sequence spec SHALL list `participants` and ordered `messages` and SHALL be drawn with one lifeline per participant and the messages top to bottom in list order.
- Q3 A use case spec SHALL list `actors`, `usecases` and `links` and SHALL be drawn with the use cases inside a system boundary and the actors outside it.
- Q4 Lint SHALL reject a sequence or use case spec that names an unknown participant, actor or use case, a duplicate id, a field that belongs to another kind, or a size over the limits, and every error SHALL name the file and the message, link or relation.
- Q5 Participants and actors SHALL take the colour of their `group` and the diagram SHALL carry the legend, as flow nodes do.
- Q6 The new kinds SHALL appear on the local page with the same pan and zoom, and a sequence diagram SHALL step through its messages with the Next and Previous buttons.
- Q7 The same input SHALL give the same bytes on every run.

## Scenarios

- S1 (Q2) WHEN the ticket vending sequence spec has three participants and nine messages THEN the SVG has three lifelines and nine numbered arrows from top to bottom in file order, and each arrow starts and ends on the lifelines of its participants.
- S2 (Q2) WHEN a message has `reply` set THEN its arrow is dashed, and WHEN a message has `activate` set THEN the receiving lifeline carries an activation bar from that message to the last later message that goes from the receiver back to the sender, or to the last message of the diagram when there is none.
- S3 (Q4) WHEN message 3 of a sequence spec names a participant `ghost` THEN lint prints the file, the diagram id and `message 3 names participant "ghost"`, and `docs gen` stops before it writes anything.
- S4 (Q3) WHEN the ticket vending use case spec has four actors and four use cases THEN the SVG has a boundary box titled with the system, four ovals inside it, four actors outside it, a line from each actor to its use cases and an arrow labelled `<<include>>` from Buy Subscription to Make Charges.
- S5 (Q4) WHEN a use case spec has 25 use cases or a `messages` field THEN lint names the limit of 24 or the field that does not belong to the kind.
- S6 (Q1) WHEN a spec has no `kind` THEN every existing golden, `flow.svg`, `flow-motion.svg`, `flow.drawio` and `page.html`, is unchanged, because the script and style that step a sequence are written into a local page only when it holds a sequence or use case spec.
- S7 (Q5) WHEN two participants share the group `payments` and one is in `billing` THEN the first two lifeline heads share one stroke colour, the third has another, and the legend names both groups.
- S8 (Q6) WHEN the local page holds a sequence diagram of nine messages THEN Next lights message 1 and its caption, nine presses light them in order, and drag, wheel and double click act on the diagram as they do for a flow.
- S9 (Q7) WHEN `docs gen` runs twice on the two ticket files THEN every asset and page is identical.
- S10 (Q1) WHEN a spec has `kind` set to `state` THEN lint says to use flow, sequence or usecase.

## Decisions

- D1 One spec format, one file per diagram, with an optional `kind` and the fields of that kind: `participants` and `messages` for a sequence, `system`, `actors`, `usecases`, `links` and `relations` for a use case. `ParseSpec` keeps refusing unknown fields, and lint refuses a field that belongs to another kind. The checks of `LintSpecLimits` that need `nodes`, the no-nodes error, the node and flow limits and the group checks, apply only to the flow kind; a sequence or use case spec is checked by the rules of its own kind (participants, actors and use cases), so a spec with participants and no nodes passes. Rejected: a new file extension or a second loader, because `LoadHandSpecs` already reads and sorts the `diagrams` folder and one folder should hold all of a change's diagrams.
- D2 Sequence messages are their own list, not a flow. A flow is a chain where each step starts where the last ended, and a sequence message goes between any two participants. Rejected: reusing `DocFlow` with the chain rule lifted, because it would loosen a lint rule that flow specs rely on.
- D3 A sequence message has `from`, `to`, `label`, optional `reply` and optional `activate`; numbering is the position in the list (1, 2, 3, and so on) and nesting such as 3.1.1.1 is written by the author in `label`. Rejected: computing nested numbers from a `parent` field, because the example needs it only as text and a tree would double the lint rules.
- D4 The use case renderer draws ovals in rows inside the boundary and the actors in two columns on its left and right, with the layout fixed by list order, like the grid. Rejected: a force-directed layout, because it would not be byte-stable across machines.
- D5 Use case diagrams get an SVG and a local page but no Mermaid block, since Mermaid has no use case diagram. Sequence diagrams get a Mermaid `sequenceDiagram` block beside the SVG. Rejected: approximating a use case with a Mermaid flowchart, because it would show a different picture than the SVG.
- D6 The draw.io export stays for flow specs only. Rejected: exporting the new kinds now, because draw.io's UML shapes need their own mapping; it is listed under Deferred.
- D7 Limits for hand-written specs are 16 participants and 64 messages for a sequence, and 12 actors, 24 use cases and 48 links or relations for a use case. Rejected: no limit, because the SVG size would be unbounded.
- D8 This change adds no `opens` field. `ParseSpec` refuses unknown fields, so a spec that carries `opens` fails to parse until `docs-diagram-drilldown` adds it, and the kinds are written so that field can be added to every box type later without changing their layout. Rejected: adding `opens` now, because drill-down has its own plan (`docs-diagram-drilldown`) and a field with no behaviour would be accepted and ignored.

## Risks

- A sequence diagram with many messages becomes tall → the 64-message limit caps the height and pan and zoom handles the rest.
- The page script assumes a flow's `.wire` and `.node` classes → the new SVGs use the same class names for messages and heads, and a scenario checks Next and Previous.
- `CHANGELOG.md` is touched by other changes → one short entry, added last.

Deploy: n/a (docs generation only; no data persists beyond generated files).

Rollback: revert the commit, then delete the sequence and use case SVG assets and pages that `docs gen` already wrote to the wiki and to `docs/generated`, which git does not track and a revert does not remove, and run `docs gen` again; nothing else persists.

## Observed

- `docs_spec.go` holds `DocSpec` (id, title, `Nodes`, `Flows`), `DocNode`, `DocFlow`, `LintSpecLimits`, `ParseSpec` with `DisallowUnknownFields`, and the hand-written limits, from the merged-ready change `docs-gen-hand-specs` (pull request 110).
- `docs_handspec.go` has `LoadHandSpecs`, which reads `diagrams/*.json` of a change in name order and lints each file with the hand limits.
- `docs_gen.go` `addViewWith` writes one SVG asset per flow, a draw.io asset per spec and `RenderHTMLWith` for the local page.
- `docs_html.go` renders a tab per flow with Previous and Next, a viewport with pan and zoom, and a script that toggles `.wire` and `.node` classes.
- `docs_motion.go` styles a flow's wires as `wire s<n>` groups for the wiki SVG motion.
- `docs_layout.go` has the group palette, `legendSVG` and `gridHeight`.
- `docs_mermaid.go` renders a flowchart block per flow.
- Mermaid draws a sequence as a `sequenceDiagram` block and has no use case diagram; `TestRender` in `docs_render_test.go` checks the Mermaid output.
- Existing tests this change extends: `TestSpecLint`, `TestRenderSVG`, `TestRenderHTML`, `TestDocsGen`, `TestDocsLintCLI`, `TestDrawioGolden`.
- Names the tasks use, existing: `DocSpec`, `ParseSpec`, `LintSpecLimits`, `LoadHandSpecs`, `docs_spec.go`, `docs_gen.go`, `docs_html.go`, `docs_md.go`, `docs_layout.go`, `docs/diagrams.md`, `CHANGELOG.md`. New, added by this change: `kind`, `docs_sequence.go`, `docs_usecase.go`, `docs_spec_kinds.go`, `docs_md_kinds.go`, `docs_kinds_test.go`, `testdata/docs/ticket-sequence.json`, `testdata/docs/ticket-usecase.json`.

## Assumptions

- `docs-gen-hand-specs` (pull request 110) is merged before this change is applied; this branch is cut from it.
- Authors write nested message numbers such as 3.1.1.1 by hand in the label.
- The wiki accepts a Mermaid `sequenceDiagram` block as it accepts the flowchart block.

## Non-goals

- C4 diagrams and clicking into a namespace (`docs-c4-diagrams`, `docs-diagram-drilldown`).
- Other UML diagrams: class, state, activity, component.
- Editing a diagram in a browser.

## Deferred

- draw.io export of the new kinds, as its own change once the shapes are mapped.

## Tasks

### Phase 1 Spec model and lint for the new kinds accepted

- [x] 1.1 In `docs_spec.go` and `docs_spec_kinds.go` add the optional `kind` and the participant, message, actor, use case, link and relation fields to `DocSpec`, and lint each kind with the limits of D7 and the file, diagram and message in every error; verify: `go test -run TestSpecLintKinds .`; covers S3,S5,S10
- [x] 1.2 Add the tests in `docs_kinds_test.go` and `testdata/docs/ticket-sequence.json` and `testdata/docs/ticket-usecase.json` from the user's example, and check that `LoadHandSpecs` reads them; verify: `go test -run TestDocsGenKinds .`; covers S1,S4

### Phase 2 Sequence diagrams accepted

- [x] 2.1 Add `docs_sequence.go` and group collection in `docs_layout.go` with the SVG renderer: lifeline heads in the group colours, dashed lifelines, numbered message arrows top to bottom, dashed replies, activation bars and the legend; verify: `go test -run TestRenderSVGSequence .`; covers S1,S2,S7,S9
- [x] 2.2 In `docs_sequence.go` add the `sequenceDiagram` block for a sequence spec, and in `docs_md.go` and `docs_md_kinds.go` the text description of both kinds; verify: `go test -run TestRenderSVGSequence .`; covers S1

### Phase 3 Use case diagrams accepted

- [x] 3.1 Add `docs_usecase.go` with the SVG renderer: boundary box, ovals in rows, actors left and right, actor lines, labelled include and extend arrows and the legend; verify: `go test -run TestRenderSVGUseCase .`; covers S4,S7,S9

### Phase 4 Wiring accepted

- [x] 4.1 In `docs_gen.go` write one SVG asset per sequence or use case spec and no draw.io file for them, and keep flow specs unchanged; verify: `go test -run TestDocsGenKinds .`; covers S6,S9
- [x] 4.2 In `docs_html.go` show the new kinds in the viewport with pan and zoom and step a sequence with Next and Previous; verify: `go test -run TestRenderHTMLKinds .`; covers S8
- [x] 4.3 Add a section to `docs/diagrams.md` and an entry to `CHANGELOG.md`; verify: `go test -run TestDocsLintCLI ./cli`; covers S6

## Validate

- [x] V1.1 `go test -run TestSpecLintKinds .` covers S3,S5,S10
- [x] V1.4 `go test -run TestRenderSVGSequence .` covers S1,S2,S7
- [x] V1.5 `go test -run TestRenderSVGUseCase .` covers S4
- [x] V1.2 `go test -run TestDocsGenKinds .` covers S6,S9
- [x] V1.3 `go test -run TestRenderHTMLKinds .` covers S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here and passes `finish-propose` before code.
- C2 Rule 2: archive in the implementing PR → the archive step runs on the implementing branch before its PR.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → edits use the Edit tool and tests run in their own commands.
- C5 Rule 5: Long test runs go in the background → runs over a minute go in the background.

## Review

- R1 D5,M3 D5 rules out a Mermaid block for use case diagrams while M3 assumes the wiki accepts a Mermaid block → not a conflict because D5 drops the block only for use cases and M3 is about the sequence block, which D5 keeps.
- R3 S6,Q6 S6 promised unchanged goldens while the page template had to change to step a sequence, which changes `page.html` → S6 now names `page.html` and the template additions are written only when a page holds a new kind.
- R4 D1,Q2 the existing lint rejects a spec with no nodes, so a sequence spec with only participants could not pass → D1 gates the node-based checks to the flow kind.
- R2 D2,Q2 a sequence message may go between any two participants while the flow lint rule requires each step to start where the last ended → not a conflict because D2 keeps messages out of `DocFlow`, so the flow rule is untouched and scenario S6 pins the flow output.
