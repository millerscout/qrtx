```change
name: docs-diagram-drilldown
status: complete
packages: []
```

## Why

The user wants to click into a namespace and navigate inside it to understand how it works. Today every generated diagram is a flat picture: a large architecture is split into several unrelated diagrams, and a hand-written diagram cannot point to the diagram that explains one of its boxes. C4 is built on this idea: each box on one level opens the next level. This change adds a link from a box to another diagram, navigation on the local page and in the wiki, and an overview of namespaces in the generated architecture view so a reader can start at the whole system and go down to a package.

## User request

"the c4 is important as well we should plan in the future click into a namespace and navigate inside of it to understand how it works", then "plan all three". This is the third of three changes: `docs-diagram-kinds`, `docs-c4-diagrams` and this one.

## Acceptance

- A box (flow node, use case, participant, actor or C4 element) can name another diagram with `opens`, and on the local page a click on it shows that diagram.
- The page shows a breadcrumb of the diagrams the reader came through, a back button, and the address carries the open diagram so a link to a page opens at that diagram.
- A drag that pans the diagram never counts as a click.
- Boxes that open something look different and can be opened with the keyboard.
- In the wiki, where an SVG cannot hold a link, each diagram is followed by a list of links to the diagrams its boxes open.
- When the architecture has more diagrams than fit on one, `docs gen` adds an overview whose boxes are the namespaces, and a click on a namespace opens its diagram of packages.
- A target that does not exist is reported with the file, the diagram and the box.

## Requirements

- Q1 A box SHALL accept an optional `opens` naming a diagram of the same change by its id, or of another change as `<slug>/<id>`.
- Q2 Lint SHALL reject an `opens` of a wrong form, and generation SHALL reject one whose target does not exist, and the error SHALL name the file, the diagram and the box.
- Q3 The local page SHALL open the target diagram when a box with `opens` is clicked or activated with Enter, and SHALL treat a pointer that moved more than four pixels as a pan, not a click.
- Q4 The local page SHALL keep a breadcrumb of the diagrams opened, a back button and an address fragment naming the open diagram, and a page opened with a fragment SHALL show that diagram.
- Q5 Opening a diagram by a click SHALL show it fitted to the viewport in a new breadcrumb entry, and going back to an entry of the same page SHALL restore the zoom and position that entry had.
- Q6 The wiki page SHALL list, after each diagram, a link to each diagram its boxes open, since the SVG holds no link.
- Q7 When the generated architecture is split into more than one diagram, `docs gen` SHALL add an overview diagram with one box per top-level namespace, each opening the diagram that holds its packages (or, for a namespace split further, its own overview, and for a namespace cut into slices one box per slice), an overview SHALL hold at most 12 boxes, and a single-diagram architecture SHALL be unchanged.
- Q8 The same input SHALL give the same bytes on every run, and the SVG SHALL stay free of links and scripts.

## Scenarios

- S1 (Q1) WHEN a node has `opens` set to `payments` and the change has a diagram with that id THEN the lint passes, and WHEN it is set to `billing/main` THEN the diagram `main` of the change `billing` is the target.
- S2 (Q2) WHEN the node `gateway` of file `a.json` names the target `ghost` THEN `docs gen` prints the file, the diagram id and `node "gateway" opens "ghost", which does not exist`, and `docs gen` writes nothing.
- S3 (Q3) WHEN the reader clicks a box with `opens` THEN the target diagram is shown, WHEN a pointer moves 20 pixels before release THEN the diagram pans and no diagram opens, and WHEN the box has focus and Enter is pressed THEN the target opens.
- S4 (Q4) WHEN the reader opens two diagrams in turn THEN the breadcrumb shows all three titles, the back button returns to the second, and the address fragment names the diagram on screen.
- S5 (Q4) WHEN a page is opened with the fragment of a diagram THEN that diagram is shown with its breadcrumb starting there, and WHEN the fragment names no diagram THEN the first diagram is shown.
- S6 (Q5) WHEN the reader zooms into diagram A, opens B and goes back THEN A is shown at the zoom and position it had, and B was shown fitted on arrival.
- S7 (Q6) WHEN a diagram has two boxes that open diagrams THEN the wiki chunk lists two links under the diagram, each naming the box and the target.
- S8 (Q7) WHEN the architecture of a repository splits into diagrams for `cmd`, `wiki` and `tracker` THEN an overview diagram shows three namespace boxes, each opening its diagram, and WHEN the architecture fits in one diagram THEN no overview is added and the architecture SVG and wiki goldens are unchanged (every local page gains the hidden breadcrumb bar and the navigation script, so the HTML page golden changes once).
- S11 (Q7) WHEN two small namespaces share one packed diagram THEN their two overview boxes open that same diagram, and WHEN a namespace holds more than 12 packages THEN its box opens an overview of its own sub-namespaces, built by the same rule, WHEN all its packages share one sub-directory and are cut into slices THEN its overview has one box per slice, and WHEN a repository has 20 top-level directories THEN no overview holds more than 12 boxes and an overview of overviews sits above them.
- S12 (Q7) WHEN a spec has no flow, as an overview has none, THEN it still gets a wiki SVG asset, a view on the local page with no steps and no Next or Previous buttons, and a box that opens it shows that view.
- S9 (Q8) WHEN `docs gen` runs twice THEN every asset and page is identical, and no SVG contains `href` or `<script`.
- S10 (Q3) WHEN a box has `opens` THEN its group carries a pointer cursor and a focus outline, and a box without `opens` does not.

## Decisions

- D1 `opens` is a field of a box, with the same name on every kind: a flow node, a use case, a participant, an actor and a C4 element. Rejected: a separate links list on the spec, because the target belongs to the box it explains and a rename of the box would leave a stale entry.
- D2 A target is the id of a spec of the same change, or `<slug>/<id>` for a spec of another change, and it resolves to the first flow view of that spec (a spec with no flow is rendered as one view, see D9). Targets are resolved against the hand-written specs of every change that `ListChanges` returns and the generated views, not only the slugs named on the command line, so a valid target in a change that was not named is found. Rejected: file paths as targets, because ids already name diagrams everywhere else and the file layout can change; and resolving only against the named slugs, because `docs gen` with a slug would then report a good target as missing.
- D3 Navigation without leaving the page works among the views of one generated HTML page. A change already gets more than one page (`bdd-<slug>.html` for its scenarios and `spec-<slug>.html` for its hand-written diagrams), so a target on another page, in another change or in the other view of the same change, is a link to that page with the fragment, and the browser's own back button returns. Rejected: one page for the whole repository, because it would grow with every change and break the byte-stable small pages; and merging the scenario and diagram pages of a change, because that changes pages that exist today.
- D4 The breadcrumb is the reader's path, kept in the page, not the structure of the specs. Rejected: deriving a hierarchy from `opens`, because two boxes may open the same diagram and a loop is legal.
- D5 Click and pan are told apart at release, by the target recorded when the pointer went down and by distance: a pointer that moved four pixels or less and went down on a box that opens something is a click on that box. The decision does not rely on the browser's `click` event, because the viewport captures the pointer on press and the browser may deliver that event to the viewport instead of the box. Rejected: a modifier key, because the user asked for plain click navigation and drag already pans; and listening for `click` on the box, for the capture reason above.
- D6 The wiki gets a link list, not a clickable SVG. `CheckSVG` refuses any `href` that does not start with `#` and the wiki page embeds each SVG as an image, where a link would not work either. Rejected: an image map or an HTML embed, because the wiki store only accepts plain SVG and markdown.
- D7 The namespace overview has one box per top-level directory key of the packages, using the same key rule as `splitArch`, and each box opens the diagram that holds the packages of that key. `splitArch` packs several small keys into one shared diagram, so those boxes open the same diagram. A key that is too big for one diagram and is split further by directory gets its own overview built by the same rule one level down, and its box opens that overview. A key whose packages share one sub-key is cut by `splitArch` into `part` slices, and its overview has one box per slice, so no package is out of reach. An overview is itself a spec and obeys the limit of 12 boxes: with more than 12 top-level keys the keys are packed into overviews of at most 12 boxes, and an overview of those overviews is added above them. An architecture that fits in one diagram gets no overview. Rejected: one diagram per namespace by force, because it would produce one-box diagrams for small namespaces and undo the packing `splitArch` does to keep diagrams readable.
- D9 The breadcrumb, the fragment and the zoom state belong to a view, which is one flow of one spec, and a breadcrumb entry holds the zoom and position of its view. Opening a target through a click always adds a new entry, fitted on arrival, even when the target was visited before, and going back restores the entry. A spec with no flow, such as an overview, is rendered as one view with no steps, and gets an SVG, a page view and a wiki asset. Rejected: one state per diagram id, because a spec with several flows has several views and a loop would share one state; and giving the overview an invented flow, because it would draw arrows that mean nothing.
- D8 A namespace box shows the number of packages it holds; a package box keeps its `source` path and opens nothing in this change. Rejected: opening a package into its scenarios or code now, because the code level needs its own design and is left to a later change.

## Risks

- A target renamed in one file breaks a link in another → generation fails on a missing target and names both ends, and the error is checked by S2.
- Fragment navigation on a `file` page could clash with the existing tab buttons → the tab buttons and the fragment drive the same function, and S5 checks a page opened with a fragment.
- Keyboard focus on SVG groups differs between browsers → the page sets `tabindex` and a role, and S3 and S10 check them in a browser run.

Deploy: n/a (docs generation only; no data persists beyond generated files).

Rollback: revert the commit, then delete the overview assets and pages that `docs gen` already wrote to the wiki and to `docs/generated`, which git does not track and a revert does not remove, and run `docs gen` again; nothing else persists.

## Observed

- `src/core/docs_arch.go` `splitArch(pkgs, id, depth)` returns one group when there are at most `MaxSpecNodes` packages. Otherwise it keys each package by its first `depth+1` path parts, sorts the keys, and packs whole keys into a shared bucket of at most `MaxSpecNodes` packages (id `arch_<first key>`, title listing up to three keys); a key with more than `MaxSpecNodes` packages is split again with `depth+1`; when only one key exists it cuts slices with ids ending `_part1`, `_part2` and so on. `archSpec` draws one group and `docNodeID` makes a node id from a directory.
- `src/core/docs_gen.go` `addViewWith` writes assets and `src/core/docs_html.go` writes page views only per flow, so a spec with no flow gets no SVG, no view and no draw.io file today; the page script keeps one zoom state per view (`vp._z`) and fits a view only on its first visit; the viewport calls `setPointerCapture` on every primary press; `docs gen` with slugs loads only the named changes and uses `ListChanges` only when none is named (`cli/docs.go`); one change already gets two pages, `bdd-<slug>.html` and `spec-<slug>.html`; `addViewWith` lints each spec with the limit of 12 nodes for generated views.
- `src/core/wiki/svg.go` `CheckSVG` rejects a `script` or `foreignObject` element, event-handler attributes and any `href` whose value does not start with `#`; the wiki page embeds each SVG as an image.
- `src/core/docs_gen.go` `GenerateDocsWith` builds the architecture, workflow and scenario views and the hand-written views, and then `addViewWith` writes the pages; no view reads another view's diagrams today.
- `src/core/docs_html.go` has a tab per diagram, a viewport with pan and zoom and one click handler; there is no use of the address fragment and no history.
- `src/core/docs_svg.go` writes no link or script, and the wiki's `CheckSVG` refuses both.
- `src/core/docs_layout.go` has the node colour and the legend.
- `docs-gen-hand-specs` (#110), `docs-diagram-kinds` (#113) and `docs-c4-diagrams` (#121) are merged: `LoadHandSpecs`, the `kind` field and the sequence, use case and `c4` kinds exist, and `opens` must work on all of them. A C4 element that is a boundary is drawn as a frame, not a box, so a frame element takes no `opens` and lint says so (`src/core/docs_c4.go`, `lintC4`).
- Existing tests this change extends: `TestSpecLint`, `TestRenderHTML`, `TestDocsGen`, `TestDocsGenSplit`.
- Names the tasks use, existing: `src/core/docs_spec.go`, `src/core/docs_gen.go`, `src/core/docs_html.go`, `src/core/docs_arch.go`, `src/core/docs_md.go`, `docs/diagrams.md`, `CHANGELOG.md`. New, added by this change: `opens`, `src/core/docs_links.go`.

## Assumptions

- The three changes landed in the order `docs-diagram-kinds`, `docs-c4-diagrams`, then this one, which starts from `main`; the docs-gen-style work also edits `src/core/docs_html.go`, so rebase on it before phase 2.
- The wiki renders a markdown link to another page of the wiki with a fragment.
- Browsers used for the local page support pointer events, as the pan and zoom already needs.

## Non-goals

- Opening a package into its scenarios or its code.
- Generating a C4 diagram from the source.
- Search, or a map of every diagram of the repository.
- Restoring the zoom and position across a click into another change, which opens another page.
- `qrtx docs lint <file>` resolving targets: it checks one file and knows no other diagrams, so only the form of `opens` is linted and `docs gen` resolves the targets.
- Unique titles: two diagrams of one page with the same title get the same wiki anchor, so a wiki link may reach the first of them; titles are not required to differ.
- Links into a change that `docs gen` did not write in the same run: its boxes are checked but get no link.

## Deferred

- The code level: a package box that opens its source structure, as its own change once the namespace navigation has been used.

## Tasks

### Phase 1 The opens field and its lint accepted

- [x] 1.1 In `src/core/docs_spec.go` add `opens` to every kind of box and lint its form; verify: `go test -run TestSpecLint ./src/core`; covers S1
- [x] 1.2 Add `src/core/docs_links.go` with `ResolveOpens`, which checks every `opens` against the diagrams of the change and the other changes loaded in the same run and names the file, diagram and box of a missing target, and call it from `src/core/docs_gen.go` before anything is written; verify: `go test -run TestDocsGen ./src/core`; covers S1,S2

### Phase 2 Navigation on the local page accepted

- [x] 2.1 In `src/core/docs_html.go` mark boxes that open something, open the target on click or Enter, and tell a click from a pan by distance; verify: `go test -run TestRenderHTML ./src/core`; covers S3,S10
- [x] 2.2 In `src/core/docs_html.go` add the breadcrumb, the back button, the address fragment and the zoom and position restore, and fit a diagram when it is first opened; verify: `go test -run TestRenderHTML ./src/core`; covers S4,S5,S6

- [x] 2.3 In `src/core/docs_svg.go` (no box dimmed without steps), `src/core/docs_gen.go` and `src/core/docs_html.go` render a spec with no flow as one view with no steps and write its SVG and wiki asset, and decide click against pan at pointer release from the target recorded at press (D5); verify: `go test -run TestRenderHTML ./src/core`; covers S3,S12

### Phase 3 Wiki links accepted

- [x] 3.1 In `src/core/docs_links.go` (the link list) and `src/core/docs_gen.go` list the links to the opened diagrams after each diagram in the wiki chunk, and keep the SVG free of links; verify: `go test -run TestDocsGen ./src/core`; covers S7,S9

### Phase 4 Namespace overview accepted

- [x] 4.1 In `src/core/docs_arch.go` (tested in `src/core/docs_overview_test.go`) add the overview diagram with one box per namespace when the architecture is split, each box opening its `archSpec` diagram, and add nothing when it is not, sharing boxes for packed keys and nesting an overview for a key split further; verify: `go test -run TestDocsGenSplit ./src/core`; covers S8,S11
- [x] 4.2 Add a navigation section to `docs/diagrams.md` and an entry to `CHANGELOG.md`; verify: `go test -run TestDocsGen ./src/core`; covers S8

## Validate

- [x] V1.1 `go test -run 'TestSpecLint|TestDocsGen' ./src/core` covers S1,S2,S7,S8,S9,S11
- [x] V1.2 `go test -run TestRenderHTML ./src/core` covers S3,S4,S5,S6,S10,S12

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here and passes `finish-propose` before code.
- C2 Rule 2: archive in the implementing PR → the archive step runs on the implementing branch before its PR.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → edits use the Edit tool and tests run in their own commands.
- C5 Rule 5: Long test runs go in the background → runs over a minute go in the background.

## Review

- R1 Q5,D3 Q5 promises the zoom and position come back after going back, while D3 makes a cross-change click leave the page and lose the page state → Q5 holds within one page; a cross-change click opens another page, and the browser's own back button restores that page, so Q5 now says "of the same page" and Non-goals names the cross-change case.
- R3 D7,Q7 an overview with more than 12 top-level keys would fail the 12-box lint, and a key cut into slices would have one box opening only the first slice → D7 packs overviews into at most 12 boxes with an overview of overviews, and gives a sliced key one box per slice (S11).
- R4 D2,D9 a spec with no flow gets no SVG, view or asset today, so a box could open nothing → D9 renders it as one view with no steps and task 2.3 and S12 cover it.
- R5 D2,D9,Q5 the navigable unit is a flow view, one zoom state per view, fitted on first visit only → D2 resolves a target to the first flow view, D9 keeps state per breadcrumb entry, and Q5 says a click opens a new fitted entry.
- R6 D5,Q3 the viewport captures the pointer on press, so the browser may deliver `click` to the viewport and the box would never see it → D5 decides at release from the target recorded at press, and S3 is run in a browser.
- R7 D3 one change already has a scenario page and a diagram page, so the one-page rule was false → D3 now says same-page navigation is among the views of one page and any other page is a link.
- R8 D2,Q2 `docs gen <slug>` loads only the named changes, so a good `<slug>/<id>` target could look missing → D2 resolves against `ListChanges`.
- R2 Acceptance,D8 the acceptance says a reader can go from the whole system down to a package, while D8 makes a package box open nothing → not a conflict because the last click is on a namespace box, which opens the diagram of its packages; opening a package itself is the deferred code level.
