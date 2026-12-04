```change
name: docs-gen-drawio
status: complete
packages: []
issues: ["file:sdd-ss5xvs"]
```

## Why

The diagrams `qrtx docs gen` makes are read-only pictures: an SVG, Mermaid text and a local HTML page. A team that wants to move a box, add a note or restyle an arrow has to redraw the diagram by hand. A draw.io file (`.drawio`) opens in the free diagram editors the team already uses, so the generated diagram becomes a starting point they can edit. This change adds one `.drawio` per diagram spec as a wiki asset, drawn from the same spec and the same grid as the SVG.

## User request

{: id="user-request"}
docs-gen-drawio: a draw.io export of the spec.

`docs-gen-drawio`: a draw.io export of the spec.

Deferred from qrtx change `docs-gen-wiki-adapter`.

Tracker: `file:sdd-ss5xvs`

## Acceptance

- `qrtx docs gen` writes one `generated/<spec id>.drawio` wiki asset per diagram spec, a draw.io file with one page per flow, that opens in draw.io with the spec's boxes, their roles as colours and the numbered steps as arrows.
- Running `docs gen` twice gives byte-identical files, and a label with `<`, `&` or a quote cannot break the file.
- Each generated wiki page links to the `.drawio` file of every spec that has a flow.
- The SVG, Mermaid, spec Markdown and local HTML output do not change; the only change to a generated page is the added link lines.

## Requirements

- Q1 For each spec, `docs gen` SHALL produce one draw.io file whose pages are the spec's flows, in order, each titled with the flow's title and drawing every node of the spec at the same grid slot as the SVG, with its full label, on the SVG's dark background, with off-flow nodes at the SVG's opacity, and the flow's steps as arrows labelled `<n>` or `<n>. <step label>`. Ids SHALL be derived from the spec, flow and node ids, never from a counter or map order.
- Q2 The file SHALL be byte-identical on every run, uncompressed, and carry no time, commit id or absolute path.
- Q3 Every label, title and source path SHALL be XML-escaped, and the file SHALL contain no link to a file or URL and no script.
- Q4 The generated page SHALL link to the `.drawio` asset of each spec that has a flow, and the built-in stores (`fs` and the object-store engine) SHALL store it with a draw.io media type and no content check; an external plugin may type it by its own rules.
- Q5 A spec with no flows SHALL produce no `.drawio` file and no link line; the lint limits (12 nodes, 6 flows) SHALL bound the file.
- Q6 The SVG, Mermaid and local HTML renderers and the `fs` publish behaviour SHALL stay as they are.

## Scenarios

- S1 (Q1) WHEN a spec has 3 nodes and a flow of 2 steps, the second with step label `reads` THEN the file has one page named with the flow title, 3 node cells at the SVG grid slots with the role colour as stroke and `fontColor` `#f1f5f9`, the unused node with `opacity=35`, the page background `#0f172a`, and 2 edges between the right node ids labelled `1` and `2. reads`.
- S2 (Q1) WHEN a spec has 2 flows THEN the file has 2 pages in flow order, each with a unique diagram id, the root cells `0` and `1`, and its own edges with ids that do not clash with node ids.
- S3 (Q2) WHEN `docs gen` runs twice with no change THEN every `.drawio` asset is byte-identical and the second publish reports it unchanged.
- S4 (Q3) WHEN a node label is `a<b> & "c"`, longer than 22 characters, and its source is `x&y.go` THEN the file parses as XML, no style has `html=1`, and the label read back through an XML parser equals the full label.
- S5 (Q3) WHEN a spec whose texts contain no URL words is rendered THEN the file has no `href`, `link` or `<script` attribute or element, no `javascript:` and none of the `host`, `agent` or `etag` attributes draw.io's own export adds.
- S6 (Q4) WHEN the page of a view is generated THEN it has a link line to `assets/generated/<spec id>.drawio` for each spec that has a flow, and `PutAsset` of both the `fs` store and the object-store engine accepts the file with media type `application/vnd.jgraph.mxfile` and returns it unchanged.
- S7 (Q5) WHEN a spec has no flows THEN no `.drawio` asset exists for it.
- S8 (Q6) WHEN `docs gen` runs THEN the SVG assets, the local HTML pages and the output of `RenderSpecMarkdown` are byte-identical to before, the Mermaid blocks are unchanged, and the only difference in a generated page is the link lines.

## Decisions

- D1 One `.drawio` per spec with a page per flow. Rejected: one file per flow, because it would double the assets in the wiki; and one page with every flow, because arrows would cross and the step numbers would be ambiguous.
- D2 The XML inside each page is written uncompressed. Rejected: draw.io's deflate and base64 form, because it cannot be read in a diff and compressed bytes can differ between Go versions, which would break byte-identical output.
- D3 Positions come from the SVG's grid (`nodeSlot`) and its box size, the page background is the SVG's `#0f172a`, boxes use fill `#1e293b`, `fontColor` `#f1f5f9`, the role colour as stroke, edges `#cbd5e1`, and an off-flow node uses the SVG's `opacity=35` with `textOpacity=35`. Rejected: leaving layout to draw.io's auto layout, because it needs the app and would differ from the SVG.
- D4 The file is a wiki asset only, like the SVGs: it is not written under `docs/generated`, and in `pr` mode it is committed to the docs branch with the SVGs. Rejected: also writing it under `docs/generated`, because that directory is the local HTML preview.
- D5 The export is one way: edits made in draw.io are not read back. Rejected: a round trip, because the spec is the source and a second one would drift.
- D6 It is always generated, with no flag. Rejected: an opt-in flag, because the cost is one small file per spec.
- D7 A node's source path goes in the cell's `tooltip` attribute, not in a `link`. Rejected: `link`, because a repository-relative path is not a link draw.io can open and the file must hold no link.
- D9 A node is an `object` element wrapping an `mxCell`, so the source path can be its `tooltip`; the label is the full label in the `object`'s `label` attribute, and no style sets `html=1`, so draw.io shows it as plain text. Rejected: the truncated label of the SVG, because the box wraps text and the full name is what a reader edits; and a `tooltip` on a bare `mxCell`, which draw.io ignores.
- D10 Every `diagram` has an `id` and a `name`; its `mxGraphModel` has the root cells `0` and `1`; edge cells are `edge="1"` with `source`, `target` and a relative `mxGeometry`. No `host`, `agent` or `etag` attribute is written. Rejected: copying draw.io's own export header, because those attributes name an app version and a time, which would break byte-identical output.
- D8 `wiki.MediaTypeFor` maps `.drawio` to `application/vnd.jgraph.mxfile`. Rejected: leaving `application/octet-stream`, because a viewer would not offer to open it in draw.io.

## Risks

- A draw.io release rejects the hand-written XML → the file uses only the elements and attributes the format documents, and a test parses it as XML and checks the structure through the `object` wrappers.
- The added link lines rewrite every generated page once, and in `pr` mode the first publish opens a pull request that touches every generated page and adds the new assets → the chunk markers keep the change inside generated text, and the next run is a no-op (S3); the pull request says so in its first line.
- A draw.io release rejects an element → the plan uses only `mxfile`, `diagram`, `mxGraphModel`, `root`, `object`, `mxCell` and `mxGeometry`.

Deploy: n/a (the asset is new; an older qrtx ignores it and the added link line points at a file an older wiki lacks until the next `docs gen`).

Rollback: n/a (`git revert` removes the renderer; assets already published stay in the wiki and are removed by hand).

## Observed

New names this plan adds, absent from the repository today: `RenderDrawio`, `docs_drawio.go`, `docs_drawio_test.go`, `testdata/docs/flow.drawio`, `application/vnd.jgraph.mxfile`, `mxfile`, `mxGraphModel`, `mxCell`, `mxGeometry`, `.drawio`. `docs_spec.go` defines `DocSpec`, `DocNode`, `DocFlow`, `DocStep`, `MaxSpecNodes` and `MaxSpecFlows`, and `LintSpec` rejects specs over those limits. `docs_svg.go` has `renderFlowSVG`, `nodeSlot`, `svgBoxW`, `svgBoxH`, `roleColour` and draws every spec node with the off-flow ones at opacity 0.35. `docs_gen.go` `addView` writes `generated/<spec>__<flow>.svg` assets and the Markdown and Mermaid blocks into `Pages["generated/<view>.md"]`. `wiki/wiki.go` `MediaTypeFor` knows `.svg`, `.png`, `.md` and `.mmd`; the stores check only SVG content. `docs_gen_test.go` `TestDocsGen` compares `generated/architecture.md` and `generated/workflow.md` to the goldens `testdata/docs/arch-small.md` and `testdata/docs/workflow.md`, and `docs_render_test.go` compares `RenderSpecMarkdown` to `testdata/docs/spec.md`, so the link line must go in `addView`, not `RenderSpecMarkdown`; `docs_gen.go` documents `Assets` as SVGs. `DocsOutput.Assets` reaches `docs_pr.go`, which commits the wiki directory, and `PublishDocs` passes an empty media type, which both built-in stores accept for the extension. `wiki.MediaTypeFor` is documented by extension in `docs/wiki-protocol.md`, the only document that lists media types. `docs/wiki-protocol.md` documents media types by extension, and `CHANGELOG.md` has an Unreleased section.

## Assumptions

- Dark role colours from the SVG (`roleColour`) are acceptable on draw.io's default white canvas, with a dark fill for the boxes as in the SVG.

## Non-goals

- Reading edits back from a draw.io file.
- A draw.io export of the local HTML page's interactivity or the motion of the SVG.
- Compressed draw.io files, and the diagrams.net URL form.

## Deferred

- None.

## Tasks

### Phase 1 Draw.io export accepted

- [x] 1.1 Add `docs_drawio.go` with `RenderDrawio(spec DocSpec) string`: an `mxfile` with a `diagram` page per flow, each an uncompressed `mxGraphModel` with a cell per node at its `nodeSlot` (role colour stroke, off-flow nodes faded, source in `tooltip`) and a numbered edge per step, every text XML-escaped; verify: `go test . -run Drawio`; covers S1,S2,S4,S5,S7
- [x] 1.2 In `wiki/wiki.go` map `.drawio` to `application/vnd.jgraph.mxfile` in `MediaTypeFor`, and test a `.drawio` `PutAsset` through `wiki/fs` and `wiki/objstore`; verify: `go test ./wiki/... -run Media`; covers S6
- [x] 1.3 In `docs_gen.go` `addView`, add the asset `generated/<spec id>.drawio` for each spec with flows and a link line to it in the page body (not in `RenderSpecMarkdown`), and update the comment on `Assets`; verify: `go test . -run Drawio`; covers S3,S6,S7,S8
- [x] 1.3a Refresh the goldens `testdata/docs/arch-small.md` and `testdata/docs/workflow.md` and make `TestDocsGen` and `TestDocsPublish` pass with the added asset and link; verify: `go test . -run DocsGen`; covers S3,S8
- [x] 1.4 Add `testdata/docs/flow.drawio` as a golden file and the tests in `docs_drawio_test.go`, including the XML parse, escape, determinism and no-link checks; verify: `go test . -run Drawio`; covers S1,S2,S3,S4,S5,S7,S8
- [x] 1.5 Add a `.drawio` line to `docs/wiki-protocol.md` and the Unreleased entry to `CHANGELOG.md`; verify: manual: the entry names `.drawio`; covers S6

## Validate

- [x] V1.1 `go test . -run Drawio` covers S1,S2,S3,S4,S5,S6,S7,S8
- [x] V1.2 `go test ./wiki/... -run Media` covers S6
- [x] V1.3 `go test . -run DocsGen` covers S3,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `docs-gen-drawio`, planned before any code.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 1.5 and V1.3.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use `-run` filters.

## Review

- R1 S6,S7,Q5 a link for a spec with no flow would point at a missing file → Q4, Q5 and S6 limit the link to specs with a flow.
- R2 A4,S8,Q6 the link line changes the architecture and workflow goldens → task 1.3a and V1.3 refresh them; the link goes in `addView`, so the `spec.md` golden is untouched; S8 says so.
- R3 K1,D7 a `tooltip` on a bare `mxCell` is ignored → D9 uses the `object` wrapper and the risk lists the elements.
- R4 S4,Q1 `html=1` would parse the label as HTML, and the SVG truncates labels → D9 omits `html=1` and uses the full label; S4 tests a long label through an XML parser.
- R5 M1,A1 the SVG colours are for a dark canvas → D3 and Q1 set the background, fill, font and edge colours; S1 asserts them.
- R6 S1 "faded" was undefined → D3 names `opacity=35` and `textOpacity=35`.
- R7 Q1,S2 draw.io needs diagram ids, root cells and edge attributes → Q1 and D10 name them, with ids derived from spec ids.
- R8 S1 the edge label format → S1 fixes `<n>` and `<n>. <step label>`.
- R9 S5 a URL word in a label would fail the search → S5 uses a spec without URL words and names the attributes and elements.
- R10 Q4,D8 only the built-in stores type the asset → Q4 and S6 say so and run both stores.
- R11 D4,K2 pr mode commits the asset → D4 and K2 now say so.
- R12 D6,K2 D6 said six files per spec → D6 says one; K2 covers the first publish in pr mode.
- R13 the `Assets` comment says SVGs → task 1.3 updates it.
- R14 C1,C2,C3 and the media-type document → not a conflict because `docs/wiki-protocol.md` is the only document listing media types and task 1.5 updates it.
- R15 Q3,S4 the critic found control characters and invalid UTF-8 in a label made the file unparseable, and a tab or carriage return not surviving a conforming parser → `drawioText` drops what XML 1.0 forbids and writes tab, newline and carriage return as character references; `TestDrawioControlCharacters` added.
