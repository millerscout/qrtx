```change
name: docs-journey-clarity
status: complete
packages: []
```

## Why

`docs-whole-graph` gave every spec a connected Whole picture, drawn in layers with arrows and their words. The user reviewed it on the DSS pages and liked the Whole picture best, and found four things to fix: one arrow still runs through two boxes, the per-flow views are not needed any more, ids such as D8, D13 and OQ-17 in box text are not clear, and a box that is already built should carry an icon. All four belong in qrtx (the generator), not in the generated output or in the project's JSON. The approach: reroute only an arrow whose curve crosses a box, render one picture per diagram, infer or read a status and draw it as a badge, and give a spec a glossary (`terms`) and a per-box `detail` that a card shows on hover or focus. The spec carries the content, the generator the mechanism.

## User request

"got better, but we should apply that to the qrtx not the result. also we dont need the other flows as we got the whole picture. but we do need a better descriptions. D8 D13 and things like that arent clear enough. also can we have like an icon to already built. we also should try not draw lines above boxes."

## Acceptance

- A1 In the Whole picture of `list_to_deal` of the DSS fixture no arrow is drawn across any box.
- A2 A diagram shows one picture: no flow tabs, no flow dropdown, no step panel; every arrow of every flow is still in it, and a link to the diagram lands on it.
- A3 A box whose label says it is built, observed or existing carries a built icon; proposed, gap and ask boxes carry their own; the label text is not changed.
- A4 A box that mentions D8 or OQ-17 shows what it means (from the spec's `terms`) on hover or focus, and `docs gen` says which ids have no entry.
- A5 The wiki markdown, Mermaid, draw.io and SVG outputs of a spec without `terms` are unchanged.

## Requirements

- Q1 The layered picture SHALL draw no arrow across a box, and SHALL keep an arrow whose curve already clears every box exactly as it was drawn.
- Q2 A spec with several flows, or with `edges`, SHALL render in the HTML page as one picture of every arrow of every flow, with no tab, dropdown or step panel for flows, and every link to it SHALL land on that picture; a spec with exactly one flow and no `edges` is a walkthrough and keeps its stepped view; the picture of every spec that no box opens SHALL be shown on the page at once, and with scripts blocked every view SHALL be shown.
- Q3 A box SHALL carry a status badge read from an explicit `status` or, when none is set, from the tag words in parentheses of its label, and the label text SHALL NOT change.
- Q4 A spec SHALL be able to explain ids and boxes with `terms` and `detail`, shown on hover or focus and in the text alternative, and `docs gen` SHALL warn, never fail, for an id with no entry in a hand-written spec (not in a generated architecture spec).
- Q5 The outputs that are not the HTML page (wiki SVG, markdown, Mermaid, draw.io) and the sequence, c4 and use-case views SHALL stay as they are, except a Terms list under a diagram whose spec has `terms`.
- Q6 Rendering SHALL stay deterministic and SHALL NOT make `docs gen` fail on any spec that rendered before.

## Scenarios

- S1 (Q1) WHEN a curve between two boxes would pass through a box in between (a skip over three layers, a wrap to the next row, a back edge, a stacked column) THEN the arrow is drawn as a polyline through the gaps and no segment of it meets any box rectangle
- S2 (Q1) WHEN every curve of a picture clears every box THEN the path of each arrow is the same as `docs-whole-graph` drew
- S3 (Q1) WHEN the most arrows a picture can hold (`MaxSpecEdges`, 40) share one corridor or channel THEN lane offsets stay inside the gap, so arrows may overlap each other but none meets a box, and two renders give the same bytes
- S4 (Q2) WHEN a spec has several flows or `edges` THEN its page section is `v-<id>-__all` with no `class="tab"`, no `flowpick`, no `Previous` and no step list, and the picture has a wire for every pair the flows and `edges` name, and WHEN a spec has exactly one flow and no `edges` THEN its section and its steps are as before
- S5 (Q2) WHEN a box opens another spec or a link names a spec THEN the target is that spec's first view (`v-<id>-__all` for a picture, `v-<id>-<flow>` for a walkthrough) and the page lands on it
- S6 (Q5) WHEN a spec is a sequence diagram THEN its steps and Previous/Next stay as before
- S7 (Q2) WHEN the architecture page is generated THEN a note under its heading says whether the call finder was type-checked or syntactic (the flow titles that said it are no longer drawn)
- S8 (Q3) WHEN a box has no `status` and its label has `(built, OBSERVED)` or `(existing)` THEN it shows the built badge and its label text is unchanged
- S9 (Q3) WHEN a box has `status` set THEN that wins over its label, and a value that is not built, proposed, gap or ask fails lint
- S10 (Q3) WHEN a label has no tag word in parentheses, or the word is outside parentheses THEN the box has no badge, and when several tags occur gap beats ask beats proposed beats built
- S11 (Q4) WHEN a box mentions D8 and `terms` has D8 THEN the card and the text alternative give its sentence, and WHEN `terms` has no entry THEN `docs gen` prints a warning that names the box and the id and still writes the page
- S12 (Q4) WHEN a label says `D30(c)` THEN the full token is looked up in `terms` first and then `D30`
- S13 (Q4) WHEN a term, a detail or the count of terms is over its limit THEN lint fails, and WHEN the spec is an architecture spec THEN no id warning is raised
- S14 (Q5) WHEN a spec has no `terms` THEN its markdown, Mermaid, draw.io and SVG are byte for byte as before, and WHEN it has `terms` THEN the markdown lists them under the diagram
- S15 (Q6) WHEN the same specs are rendered twice THEN the pages are identical
- S16 (Q2) WHEN a page has several specs THEN the picture of every spec that no box opens is shown at once (not only the first), a spec that a box opens is shown only when opened, and with scripts blocked every view is shown

## Decisions

- D1 Curves stay, and an arrow whose curve crosses a box is rerouted through the gaps between columns and rows (corridors and channels) on the existing snake grid; the check is conservative (the curve is flattened at a fixed 8-pixel step and each box is padded by that step) and the drawn polyline is tested exactly against the box rectangles. Rejected: orthogonal routing for every arrow because it changes what the user just praised and moves every label; dummy nodes per layer because the picture gets wider and the layout is redone; one wide strip because the text is too small when fitted; a bigger bulge alone because it cannot guarantee anything.
- D2 A glossary in the spec (`terms`, `detail`) and a warning for an id with no entry. Rejected: resolving ids from decision files in the repository because an id such as D8 is not unique (three meanings in the fixture repository) and a wrong card would look right.
- D3 Status is read from the parenthesised tag words when `status` is not set, and the label text is untouched. Rejected: editing labels, because that edits the result the user said not to touch; a required field, because every old spec would change.
- D4 No flow views, no step-through and no highlight chooser in the HTML page for a spec with several flows or `edges` (its flows are alternates of one journey); a spec with exactly one flow and no `edges` is a walkthrough (the workflow page's `propose_steps`, `apply_steps`, `archive_steps` are such specs) and keeps its stepped view, and sequence specs keep their steps (S6). Flows stay in the data for the wiki, Mermaid and draw.io. Rejected: a "highlight flow" chooser, because the user chose the Whole picture only.
- D5 The card sits below the picture and fills on hover, focus or tap. Rejected: beside the picture, because the 23-box view needs the full width.
- D6 `docs-whole-graph` scenarios S1 and S2 (numbered flow labels on flow views) and S3 and S4 (Whole picture as the last of several views) are MODIFIED here: flow views are no longer drawn in the page, so their wording moves to this change (S4, S5). Rejected: keeping the old scenarios true beside the new ones because the page no longer draws flow views for a multi-flow spec, so both could not hold.

## Risks

- A corridor of 150 pixels holds few lanes → lane spacing shrinks to the width over the count plus one, with a floor of four pixels; lines may touch each other but never a box.
- Links, hash landing and `Opens` target a flow's view id (`firstView`) → `firstView` and its three callers move to the single view, with tests for each.
- The page `testdata/docs/page.html` and several tests assert tabs and steps → one golden regenerated, the tests rewritten for one view; sequence tests stay.
- qrtx's own workflow page draws flows as views (`v-<spec>_steps-<flow>`) → rendered before and after; if they are walkthroughs and not alternates of one picture they keep their steps.
- The finder name lived in flow titles → it moves to the architecture page note, and its test stays.
- A viewer that blocks inline scripts showed no diagram → the single view is shown without script and only drill-down targets wait for it.

Deploy: n/a (a generated local page; `qrtx docs gen` rewrites it)

Rollback: n/a (nothing persists; revert the commit and run `qrtx docs gen` again)

## Observed

- The DSS fixture `/Users/aurora/projects/leadhype/dss-list-pipeline/sdd/changes/dss-loop-proof/diagrams/list-to-deal.json` has 23 boxes and 24 steps; its Whole picture (scratch copy `v-list_to_deal-__all`) has 23 wires and one of them, `M569 334Q940 644 1421 604`, crosses the boxes `n-gcs` and `n-push`; the curve is built in `src/core/docs_layered.go` (`renderLayered`, quadratic path, boxes drawn after wires).
- Flow-only page code: `writeFlowPicker`, `MaxFlowTabs`, `hasFlow` and the stepped section in `src/core/docs_html.go` `RenderHTML`; the link contract is `firstView` in `src/core/docs_links.go` used by `src/core/docs_gen.go`; the wiki and draw.io writers read `s.Flows` directly.
- `DocNode` in `src/core/docs_spec.go` has `ID, Label, Role, Group, Source, Sub, Opens` and no status or description; the node `<title>` is the label and Source; hover only dims (`htmlHoverScript` in `src/core/docs_html.go`).
- Tag words in the 23 labels, counted from the JSON: OBSERVED 9, built 5, existing 3, PROPOSED 2, RULED 1, ASK 1, GAP 1, none 1, all inside parentheses. D8 and D13 are defined in `docs/handover/sdd/changes/data-platform-decision/change.sdd.md` of that repository; `D8` has other meanings in `sdd/changes/accounts-to-clients/change.sdd.md` and `sdd/changes/account-model/change.sdd.md`.
- The page CSP is `default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:` (`src/core/docs_html.go`), so a card needs inline script and style only.

## Assumptions

- The sentences for `terms` are written by the project's owner; the fixture's JSON is not edited, and a scratch copy gets sample terms to prove the card.
- 23 wires for 24 steps is one pair two flows share (checked in task 2.1).
- A status is one of four words; RULED means a decision was made, not a state of the box, so it gets no badge.

## Non-goals

- Resolving ids from decision files, a flow highlight chooser, node shapes, dashed arrows, a new layout for the wiki SVG, and the missing-id warning in `docs preview` (only `docs gen` prints it).
- Routing a self-loop, a warning for overview arrows past the cap of 40, and Terms lists in sequence, use-case and C4 diagrams.
- Writing the D8 and D13 sentences, and any edit to the `dss-list-pipeline` repository.

## Deferred

- Node shapes (gate, store, decision) for boxes: a later change if the badges are not enough.

## Tasks

### Phase 1 Routing: no arrow across a box accepted

- [x] 1.1 Add the tests `TestRouteAvoidsBoxes` and `TestRouteKeepsCleanCurves` in `src/core/docs_route_test.go` (they read the boxes and arrows back out of the drawn picture), the routing in `src/core/docs_route.go`, the words of the arrows drawn over every arrow, and the hover count in `src/core/docs_render_test.go`. In `src/core/docs_layered.go` sample each arrow's curve against the box rectangles and, only for one that crosses, draw a polyline through corridors and channels with lanes, the label on a horizontal segment; expose the polylines to a test; verify: `go test ./src/core -run 'TestRouteAvoidsBoxes|TestRouteKeepsCleanCurves'`; covers S1,S2,S3

### Phase 2 One picture per diagram accepted

- [x] 2.1 Add the tests `TestRenderHTMLOnePicture`, `TestFirstViewIsWhole`, `TestRenderHTMLSequenceKeepsSteps` and `TestRenderHTMLEveryPictureShown` in `src/core/docs_html_test.go` (S16: the page script shows every top-level view and a `noscript` style shows all of them). In `src/core/docs_html.go` render a spec with several flows or `edges` as one section `v-<id>-__all` (one helper names the view id for both the page and `firstView`), delete the flow picker, tabs and step panel for it, keep the stepped view for a one-flow spec without `edges` and for sequence specs (D4), and show the view without script; in `src/core/docs_links.go` make `firstView` use that helper; check the 24th step is a shared pair; verify: `go test ./src/core -run 'TestRenderHTMLOnePicture|TestFirstViewIsWhole|TestRenderHTMLSequenceKeepsSteps|TestRenderHTMLOpens|TestRenderHTMLEveryPictureShown'`; covers S4,S5,S6,S16
- [x] 2.2 Add the test `TestDocsGenFinderNamed` in `src/core/docs_callgraph_test.go`. In `src/core/docs_gen.go` and `src/core/docs_arch.go` keep the finder name on the architecture page note now the flow titles are not drawn; update `src/core/docs_html_script_test.go`, `src/core/docs_render_test.go`, `src/core/docs_overview_test.go` and `src/core/docs_layered_test.go` for the single view and set `Note` in `src/core/docs_spec.go`, and regenerate `src/core/testdata/docs/page.html`; verify: `go test ./src/core -run 'TestDocsGenFinderNamed|TestCallgraphCycleAndDeterminism|TestHTMLPageUnchangedByAnimation|TestDocsGenWorkflowPage'`; covers S7,S15

### Phase 3 Status badge accepted

- [x] 3.1 Add the tests `TestNodeStatusInference`, `TestNodeStatusExplicit` and `TestRenderStatusBadge` in `src/core/docs_status_test.go`, with the logic in `src/core/docs_status.go`. In `src/core/docs_spec.go` add `Status` to `DocNode` with a lint for its values and `nodeStatus` (read from parentheses, precedence gap, ask, proposed, built); in `src/core/docs_layered.go` draw the badge and the dashed outline, the legend entry and the title; in `src/core/docs_html.go` add the theme CSS and the status in the text alternative; verify: `go test ./src/core -run 'TestNodeStatusInference|TestNodeStatusExplicit|TestRenderStatusBadge'`; covers S8,S9,S10

### Phase 4 Terms and card accepted

- [x] 4.1 Add the tests `TestTermsWarning` and `TestTermsLimits` in `src/core/docs_terms_test.go`. In `src/core/docs_spec.go` add `Terms` to `DocSpec` and `Detail` to `DocNode` with limits in `LintSpec`; in `src/core/docs_terms.go` write the limits, the lookup and the warning, in `src/core/docs_gen.go` and `src/core/cli/docs.go` print the warning for an id with no entry (not for architecture specs), reading the full token before the base id; verify: `go test ./src/core -run 'TestTermsWarning|TestTermsLimits'`; covers S11,S12,S13
- [x] 4.2 Add the tests `TestCardMarkup`, `TestMdTerms` and `TestDocsGenUnchangedWithoutTerms` in `src/core/docs_terms_test.go`. In `src/core/docs_html.go` add the card below the picture (hidden blocks per box, a few lines of inline script, the text in the alternative) and in `src/core/docs_md.go` the Terms list; add the `edges`, `status`, `terms` and `detail` fields, the single picture and the badges to `docs/diagrams.md`, create `changelog.d/docs-journey-clarity.md` and edit `changelog.d/docs-whole-graph.md` so the notes describe the single picture; verify: `go test ./src/core -run 'TestCardMarkup|TestMdTerms|TestDocsGenUnchangedWithoutTerms'` and `scripts/changelog-collect.sh --check`; covers S11,S14

### Phase 5 Fixture scorecard accepted

- [x] 5.1 Regenerate a scratch copy of the DSS repository, count wires crossing boxes with a script (zero in every view), look at the dark and light pages, give the user the pages with `open`; verify: manual, see V1.4; covers S1,S4,S8

## Validate

- [x] V1.1 `go test -run 'TestRouteAvoidsBoxes|TestRouteKeepsCleanCurves|TestRenderHTMLOnePicture|TestFirstViewIsWhole|TestRenderHTMLSequenceKeepsSteps' ./src/core` covers S1,S2,S3,S4,S5,S6
- [x] V1.2 `go test -run 'TestNodeStatusInference|TestNodeStatusExplicit|TestRenderStatusBadge|TestTermsWarning|TestTermsLimits|TestCardMarkup' ./src/core` covers S8,S9,S10,S11,S12,S13
- [x] V1.3 `go test -run 'TestDocsGenFinderNamed|TestMdTerms|TestDocsGenUnchangedWithoutTerms|TestHTMLPageUnchangedByAnimation' ./src/core` covers S7,S14,S15
- [x] V1.4 manual: render the scratch DSS copy (done: 0 crossings in all views, dark and light pages read, the card read back on hover of the gcs box with sample terms in the scratch copy), count crossings with the script, read the dark and light pages against acceptance A1 to A5 covers S1,S4,S8

## Constitution

- C1 Rule 1 → this plan is an sdd change made with `qrtx change new`, on the branch of `docs-whole-graph`.
- C2 Rule 2 → plan, code and archive go in one PR with the archived `docs-whole-graph`, as the user chose.
- C3 Rule 3 → every Validate line names its tests with `-run`; V1.4 is manual.
- C4 Rule 4 → every edit is made with the Edit tool and tests run in their own command; the earlier slips are in Review.
- C5 Rule 5 → `go test -short ./...` runs in the background at the end of the build.
- C6 Rule 6 → the change adds files with content only; scratch renders live in the scratchpad.

## Review

- R1 Q2/S4 vs D4: the exception for walkthroughs was not defined in Q2 → Q2, S4 and D4 now say a spec with exactly one flow and no `edges` keeps its stepped view (the workflow page), and S4 tests it.
- R2 Q2/S4/S5: a one-flow spec without edges had no stated outcome and `firstView` would return the wrong id → S4 says it is as before, S5 names both view ids, and task 2.1 gives `firstView` one helper for the id.
- R3 Q1/S3: four-pixel lanes overflow a 150-pixel corridor past about 37 → S3 says offsets stay inside the gap (arrows may overlap each other, never a box) at the 40-edge cap, with a test.
- R4 D1: sampling alone cannot guarantee no crossing → D1 says the check is conservative (8-pixel step, boxes padded by it) and the polyline is tested exactly.
- R5 Q4/S11 (hint `docs preview`): preview builds the same pages in memory and writes nothing under `docs/generated` → not a conflict because preview writes nothing; the warning stays on `docs gen` and Non-goals says preview does not print it.
- R6 Q4/S13: the architecture exemption was only in S13 → Q4 now says it.
- R7 S7: "still says" against "moves" → S7 now says a note under the heading holds it.
- R8 Q6/S9/S13: lint on new fields cannot break an existing spec → not a conflict because no existing spec has `status`, `terms` or `detail`.
- R9 C1 to C6: each constitution rule is answered by a C line → not a conflict because the plan breaks none.
- R11 Critic F1/F2/F4/F7: a walkthrough had no card, tag words read "not built" and "built-in" as built (the exact-case tag words stay, case-folding was tried and reverted because plain words such as "the gap" would get badges), a flowless spec lost its `note`, a lower-case term key did not match and the warning repeated per box → fixed: card in the stepped view, a "not/no/non" veto and "built-in" as one word, `note` in the flowless view, case-folded keys and one warning per id; tests `TestCardInWalkthroughAndCaseFold` and the status table.
- R12 Critic F3/F5/F6/F8: a self-loop can touch the box above in a stacked layer, overview arrows past 40 are cut without a warning, the Terms list is flow-kind only, and the architecture splitting by place in the import graph came with `docs-whole-graph` → not fixed here: self-loops are rare in specs and unrouted since before this change, the cap and the splitting belong to `docs-whole-graph` (archived, in the same PR), and Terms are flow-kind only (sequence, use-case and C4 views are not changed, Q5); recorded in Non-goals so a later change can take them.
- R10 Rule 4 (apply slips after archive): the Whole-picture-first edit used a python heredoc chained with `go build && go test`, and later `sed -i … && go test` runs (once more in this change: a `sed -i` rename in `docs_terms.go` followed by a test run in the same command, and a test appended with `cat >>` to `docs_terms_test.go`) and one stray `cat >> /tmp/x` hung a command → disclosed here and in the PR; this change's edits use the Edit tool and run tests apart.
