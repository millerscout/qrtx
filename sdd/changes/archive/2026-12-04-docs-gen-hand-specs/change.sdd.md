```change
name: docs-gen-hand-specs
status: complete
packages: []
```

## Why

`qrtx docs gen` only draws diagrams qrtx builds itself (architecture, workflow, BDD). A team that hand-writes a flow cannot get it into the wiki or the local pages, the 12-node grid cannot hold a real pipeline, and the local pages cannot be panned or zoomed. GitHub issue millerscout/qrtx#106 asks for all of that. The approach: read `diagrams/*.json` from a change folder, give those specs their own larger limits on a grid that grows by rows, and add pan and zoom to the local page script.

## User request

Issue millerscout/qrtx#106: a flow diagram of the target process that can be checked by eye, animated the qrtx way, and diagrams that can be navigated by left-click drag to pan and wheel to zoom. The user chose items 1, 2, 4 and 6 of the issue, plus item 3 as an opt-in. Item 5 (animated arrows in Mermaid blocks) is not part of this change.

## Acceptance

- A spec file at `sdd/changes/<slug>/diagrams/<name>.json` shows up after `qrtx docs gen` as a wiki SVG per flow, a wiki page chunk and a local page `docs/generated/spec-<slug>.html`.
- A hand-written spec of 30 nodes draws every node in its own slot, with no two boxes overlapping.
- Existing generated diagrams (up to 12 nodes) keep their bytes: `flow.svg` and `flow-motion.svg` goldens do not change.
- On a local page, left-drag pans, the wheel zooms toward the cursor, double click fits, and the +, −, Fit and 100% buttons work.
- Running `qrtx docs gen` twice gives byte-identical output.
- `qrtx docs lint <file>` and `docs gen` name the file, the flow and the step of every error.
- A node may name a `group` (a domain or service). Each group is drawn in its own colour, and the SVG, the draw.io file and the local page show a legend of the groups.
- By default the local pages carry no animation. With `--animate-local` the flow arrows move, and nothing is hidden when reduced motion is set.

## Requirements

- Q1 `docs gen` SHALL render every valid `sdd/changes/<slug>/diagrams/*.json` of each change it generates, in sorted file order, to wiki SVGs, a draw.io file, a markdown chunk and one local page.
- Q2 A hand-written spec SHALL be checked against hand-written limits (48 nodes, 16 flows) and generated specs SHALL keep 12 nodes and 6 flows.
- Q3 The SVG and draw.io renderers SHALL place nodes on a grid of four columns whose rows grow with the node count, and a spec of 12 nodes or fewer SHALL render exactly as before.
- Q4 A hand-written spec that fails parse or lint SHALL stop `docs gen` before anything is written, and its error SHALL name the file, flow and step.
- Q5 Two hand-written specs, or a hand-written spec and a generated one, SHALL NOT overwrite each other's assets.
- Q6 Every local page SHALL support pan and zoom with pointer events and a CSS transform, no library and no network request.
- Q7 The local page animation SHALL be off by default and on only with `--animate-local`, and it SHALL not play under `prefers-reduced-motion`.
- Q8 `docs gen` SHALL write the same bytes on every run.
- Q9 A node with a `group` SHALL be drawn in that group's colour, and a diagram with groups SHALL carry a legend; a spec with no groups SHALL render exactly as before.

## Scenarios

- S1 (Q1) WHEN a change has `diagrams/b.json` and `diagrams/a.json` THEN `docs/generated/spec-<slug>.html` lists a's flows before b's and the wiki has `generated/<slug>__<spec>__<flow>.svg` for each flow.
- S2 (Q2) WHEN a hand-written spec has 40 nodes and 10 flows THEN `qrtx docs lint` prints OK, and WHEN it has 49 nodes THEN lint names the limit of 48.
- S3 (Q2) WHEN the workflow or architecture view has more than 12 nodes THEN `docs gen` still fails lint on the 12-node limit.
- S4 (Q3) WHEN a spec has 30 nodes THEN the SVG has 8 rows, every box lies inside the viewBox, and no two boxes share a slot.
- S5 (Q3) WHEN a spec has 12 nodes THEN its SVG equals the existing golden `flow.svg` byte for byte.
- S6 (Q4) WHEN `diagrams/bad.json` names a node that does not exist in step 3 of flow `main` THEN `docs gen` exits non-zero with `sdd/changes/<slug>/diagrams/bad.json: flow "main" step 3 names node ...`, and no wiki page or HTML file is written.
- S7 (Q5) WHEN changes `a` and `b` each hold a spec with id `pipeline` THEN their SVG assets are `generated/a__pipeline__main.svg` and `generated/b__pipeline__main.svg`, and neither overwrites the other.
- S8 (Q6) WHEN the page script runs in a browser THEN a left-drag moves the diagram, a wheel tick scales it around the cursor, and double click restores the fit.
- S9 (Q7) WHEN `docs gen` runs without the flag THEN `docs/generated/*.html` contain no `@keyframes`, and WHEN it runs with `--animate-local` THEN they contain the motion style inside a `prefers-reduced-motion: no-preference` block.
- S10 (Q8) WHEN `docs gen` runs twice with the same inputs THEN every file under `docs/generated` and every asset is identical.
- S11 (Q9) WHEN a spec has nodes in groups `billing` and `auth` THEN billing's nodes share one stroke colour, auth's nodes share another, the SVG has a legend naming both groups with those colours, and WHEN a spec has more than 12 groups or a group name that is not snake_case THEN lint names the node.

## Decisions

- D1 A new `LoadHandSpecs(repoRoot, slug)` in `docs_handspec.go` reads them. Hand-written specs live in `sdd/changes/<slug>/diagrams/*.json`, found by the same active-or-archived lookup as `readChangeText`, so a change's diagrams stay with it. Rejected: a repo-level `docs/diagrams/` because the issue ties a diagram to a change and the BDD view already works per slug.
- D2 Hand-written specs use 48 nodes and 16 flows. A `LintSpecLimits(spec, maxNodes, maxFlows)` function carries the limits, and `LintSpec` calls it with the existing constants. Rejected: raising `MaxSpecNodes` because generated views must keep their promise (docs-gen-callgraph Q7).
- D3 A new `gridHeight(n)` helper in `docs_svg.go` gives the grid height for n nodes, and `nodeSlot` reads the row from it. The grid grows by rows: columns stay four, and the row of node `i` is `i/4`. For the first three rows the y values are the existing `svgRows`, so a spec of 12 nodes or fewer is byte-identical. Rows after the third continue at 179 units apart (the gap between rows 2 and 3), so row 4 is at y=571. Rejected: subgraphs, because they need a second layout concept and no spec in sight needs more than 48 nodes.
- D4 Hand-written asset names are `generated/<slug>__<spec>__<flow>.svg`, the draw.io file is `generated/<slug>__<spec>.drawio`, and the page is `generated/spec-<slug>.md` with chunk id `spec-<slug>`. Generated names keep their current form. Rejected: relying on spec ids alone because two changes could pick the same id.
- D5 Pan and zoom are added to every local page, for all views. The issue's Q7 forbids animation on local pages, not interaction, and the page already carries an inline script. Rejected: a flag for pan/zoom because it is not motion.
- D6 A `WithAnimateLocal()` docs option, set by `--animate-local`, switches on the flow-dash style for the inline SVG, wrapped in `@media (prefers-reduced-motion: no-preference)`. Rejected: step-sequence keyframes on the local page because the page already steps through flows with Next and Previous.
- D8 `DocNode` gets an optional `group` string (snake_case like ids). Group colours come from a fixed palette of 12, assigned in order of first appearance in `spec.Nodes`, so the same spec gives the same colours. A node with a group uses the group colour for its stroke; the role keeps its place in lint and JSON but is not drawn when a group is set. The legend is a row of swatches below the grid and above the captions, and the page height grows by one legend row only when groups exist. Rejected: colouring by a free hex value in the spec because it breaks the fixed-colour rule of the renderers and invites unreadable palettes; and a palette keyed by group name hash because two names can collide.
- D7 The prototype named in the issue is not in this repository, so pan and zoom are written afresh with the technique the issue describes: pointer events, a CSS transform, a non-passive wheel listener. Rejected: a pan and zoom library because the page's CSP allows only inline script and the issue asks for no dependency.

## Risks

- Pan and zoom change every existing local page, so `testdata/docs/page.html` changes → refresh that one golden and review the diff.
- A very tall grid makes the wiki SVG large → the 48-node limit caps it at 12 rows.
- `CHANGELOG.md` and `README.md` are edited by the `plugin-download` change too → touch them last and keep each edit to a few lines.

Deploy: n/a (docs generation only; no data persists beyond generated files).

Rollback: n/a (revert the commit; `docs gen` rewrites the generated files).

## Observed

- `docs_svg.go` `nodeSlot` returns `svgCols[i%4]` and `svgRows[(i/4)%3]`, so a 13th node lands on the first slot again. `svgGridH` is 500 and the caption lines sit below it.
- `docs_drawio.go` `drawioPage` positions nodes with `nodeSlot` and sets the page size from `svgGridH`.
- `docs_spec.go` holds `MaxSpecNodes = 12` and `MaxSpecFlows = 6`, checked inside `LintSpec`.
- `cli/docs.go` `runDocsLint` calls `ParseSpec` then `LintSpec`; `docs_gen.go` `GenerateDocsWith` never reads a spec file.
- `docs_gen.go` `addView` names assets `generated/<spec>__<flow>.svg` and writes `<view>.html` through `RenderHTML`.
- `docs_html.go` has one inline script with a click handler, `.stage svg{max-width:100%;height:auto}` and a CSP that allows inline script.
- `docs_bdd.go` `readChangeText` finds a slug under `sdd/changes` or under `archive`.
- `testdata/docs/page.html` is the golden for the local page; `docs_render_test.go` refreshes goldens with `UPDATE_GOLDEN=1`.
- Existing tests this change extends: `TestSpecLint` in `docs_spec_test.go`, `TestRenderSVG`, `TestRenderHTML` and `TestHTMLPageUnchangedByAnimation` in `docs_render_test.go`, `TestDrawioStructure` and `TestDrawioGolden` in `docs_drawio_test.go`, `TestDocsGen` in `docs_gen_test.go`, `TestDocsLintCLI` and `TestDocsGenCLI` in `cli/docs_test.go`. `TestHTMLPageUnchangedByAnimation` fails when the local page holds `@keyframes` or `prefers-reduced-motion`, which is the default-off promise of Q7.
- Names the tasks use. Existing: `LintSpec`, `nodeSlot`, `DocNode`, `GenerateDocsWith`, `docs_spec.go`, `docs_svg.go`, `docs_drawio.go`, `docs_html.go`, `docs_gen.go`, `qrtx docs lint`, `docs gen`, `testdata/docs/page.html`, `CHANGELOG.md`, `README.md`. New, added by this change: `LintSpecLimits`, `gridHeight`, `Group`, `LoadHandSpecs`, `docs_handspec.go`, `WithAnimateLocal()`, `--animate-local`, `spec-<slug>`, `diagrams/`, `hand limits`.
- `qrtx constitution show` lists Rules 1 to 5.

## Assumptions

- The wiki store accepts a chunk and assets for a page it has not seen, as it does for the BDD pages.
- Spec JSON files use the existing `DocSpec` format plus the optional node `group` field (D8).
- Item 5 of the issue (Mermaid arrows) and the `docs status` call graph report are not part of this change.

## Non-goals

- Animating arrows in Mermaid code blocks (issue item 5).
- Subgraphs or node grouping.
- Fixing the `qrtx docs status` call graph and unmapped scenario report.
- Any change to the workflow, architecture or BDD view output.

## Deferred

None.

## Tasks

### Phase 1 Limits, grid layout and group colours accepted

- [x] 1.1 Add `LintSpecLimits` and hand-written limits in `docs_spec.go`; make `LintSpec` call it with the existing constants. verify: `go test -run TestSpecLint .` covers S2,S3
- [x] 1.2 Make `nodeSlot` row-aware and add a `gridHeight(n)` helper in the new `docs_layout.go` (tested in `docs_layout_test.go`), used by `docs_svg.go`, and use it in the SVG viewBox, caption lines and `docs_drawio.go`. verify: `go test -run TestRenderSVG .` covers S4,S5
- [x] 1.3 Add `Group` to `DocNode`, lint it (snake_case, at most 12 groups), add the 12-colour palette and the legend to the SVG renderer and `docs_drawio.go`. verify: `go test -run TestRenderSVG .` covers S11
### Phase 2 Hand-written specs in docs gen accepted

- [x] 2.1 Add `LoadHandSpecs(repoRoot, slug)` in a new `docs_handspec.go`: sorted `diagrams/*.json`, parse, lint with hand limits, errors prefixed by the repo-relative file path. verify: `go test -run TestDocsGen .` covers S1,S6
- [x] 2.2 In `docs_bdd.go` reuse the shared change-folder lookup, and wire the specs into `GenerateDocsWith` in `docs_gen.go`: one view `spec-<slug>` per change with specs, asset names prefixed with the slug, lint before any output. verify: `go test -run TestDocsGen .` covers S1,S6,S7,S10
- [x] 2.3 In `cli/docs.go` (tested in `cli/docs_test.go`) make `qrtx docs lint` use the hand limits for files under a `diagrams/` folder and name the file in errors. verify: `go test -run TestDocsLintCLI ./cli` covers S2,S6
### Phase 3 Local page pan, zoom and opt-in animation accepted

- [x] 3.1 Add pan and zoom to `docs_html.go`: viewport wrapper, pointer drag, non-passive wheel zoom toward the cursor, double click fit, +, −, Fit and 100% buttons. verify: `go test -run TestRenderHTML .` and a browser check covers S8
- [x] 3.2 Add `WithAnimateLocal()` in `docs_llm.go` next to the other docs options and `--animate-local`: motion style for the inline SVG inside `prefers-reduced-motion: no-preference`. verify: `go test -run TestRenderHTML .` covers S9
- [x] 3.3 Refresh `testdata/docs/page.html` and review the diff. verify: `go test -run TestRenderHTML .` covers S5
- [x] 3.4 Add `docs/diagrams.md`, the `docs gen` usage text and the `CHANGELOG.md` entry; The readme has no `docs gen` section, so it is left alone. verify: `go test -run TestDocsLintCLI ./cli`

## Validate

- [x] V1.1 `go test -run 'TestSpecLint|TestRenderSVG|TestDrawio' .` covers S2,S3,S4,S5,S11
- [x] V1.2 `go test -run TestDocsGen .` covers S1,S6,S7,S10
- [x] V1.3 `go test -run 'TestRenderHTML' .` covers S5,S8,S9
- [x] V1.4 `go test -run 'TestDocsLintCLI|TestDocsGenCLI' ./cli` covers S2,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here and passes `finish-propose` before code.
- C2 Rule 2: archive in the implementing PR → the archive step runs on this branch after `finish-apply`, before the PR.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → edits use the Edit tool and tests run in their own commands.
- C5 Rule 5: Long test runs go in the background → the targeted runs above are short; any longer run goes in the background.

## Review

- R1 D3,Q3,S4 "same pitch" did not say which pitch, since rows 1-2 and 2-3 differ (168 and 179) → D3 now fixes 179 for rows after the third.
- R2 D4,Q5,S7 the draw.io file name was left as `<spec>.drawio`, so two changes with the same spec id would collide on it → D4 now prefixes it with the slug.
- R3 A3,K1 page.html changes while A3 names only the SVG goldens → not a conflict because A3 is about the SVG goldens; K1 and task 3.3 cover page.html.
- R4 `docs/generated` cli/docs.go:129 prints the count of html pages written → not a conflict because the new `spec-<slug>.html` pages are part of `out.HTML` and counted by the same line.
