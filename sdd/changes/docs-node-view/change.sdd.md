```change
name: docs-node-view
status: planning
packages: []
```

## Why

The generated architecture pages draw one box per package with an arrow for every import, and the arrows carry their words ("12 imports") on the line. On a real page the words and the lines pile up in the gaps between columns (the user's screenshots of `stage_lifecycle` and the architecture pages). The user asked for a node-graph view like litegraph.js for the architecture: each node is a card with ports, links join ports, the words leave the lines, and the graph is easy to move around in. The chosen approach is a small renderer of our own, written in Go for the picture and a few lines of inline script for dragging, fed by the same spec; the pages must stay self-contained, so the library itself cannot be used.

## User request

"about the archtecture would be wiser use a node-like to show it would remove the clutter on the text and easier to navigate, quite like https://github.com/jagenjo/litegraph.js/" and, asked whether it replaces the layered picture or sits next to it: "just node on this case" (architecture pages only, replacing the layered picture there).

## Acceptance

- A1 An architecture page draws each package as a node card with one port per link: input ports on its left, output ports on its right, each port named by the box at the other end, and each link is a curve from an output port to an input port.
- A2 No words are drawn on the lines of a node graph; the wording of a link (for example the import count) is in its tooltip and in the port text (a link with no words shows its two box names), and hovering a node highlights it, its links and the boxes at their other ends.
- A3 A node can be dragged with the pointer and its links follow it; pan, zoom, the status badge and opening a box that links to another diagram keep working.
- A4 A hand-written spec and every other output (wiki SVG, markdown, Mermaid, draw.io) is unchanged, unless the spec asks for `view: "nodes"`.
- A5 With scripts blocked the node graph is still drawn (dragging is the only thing lost).

## Requirements

- Q1 An architecture diagram SHALL render in the HTML page as a node graph with a card per box, one port per link, and a curve per link from the output port of its source to the input port of its target, with no words on the lines.
- Q2 The wording of each link SHALL stay reachable: in the link's tooltip, in the port text, and in the text alternative.
- Q3 A node SHALL be draggable, its links SHALL follow it while it moves, and the existing hover highlight, status badge, card, pan, zoom and opening of linked diagrams SHALL keep working.
- Q4 A spec without `view: "nodes"` and every output other than the HTML page SHALL stay byte for byte as it is.
- Q5 Rendering SHALL be deterministic and SHALL NOT make `docs gen` fail on any spec that rendered before; with scripts blocked the graph SHALL still be drawn.

## Scenarios

- S1 (Q1) WHEN a spec has `view` set to `nodes` and boxes with links THEN its picture has a `node` group per box, a port circle per link end (input on the left edge, output on the right edge), a path per link starting at an output port and ending at an input port, and no `bt` text on any link line
- S2 (Q1) WHEN a box has three links out and one link in THEN its card is tall enough for three port rows and the ports sit inside the card
- S3 (Q2) WHEN a link has the words "12 imports" THEN its tooltip says "from to: 12 imports", the output port text names the target box with the words, and the text alternative lists the pair with its words
- S4 (Q4) WHEN a spec has no `view` THEN its picture is the layered picture as `docs-journey-clarity` drew it, and the wiki SVG, markdown, Mermaid and draw.io of every spec are unchanged
- S5 (Q1) WHEN the architecture page and the overview pages of a repository are generated THEN the specs `archSpec` and `overviewSpec` build are drawn as node graphs, a hand-written spec is not, and the JSON of a generated spec (the LLM request) is byte for byte as before
- S6 (Q3) WHEN a node is dragged by (dx, dy) THEN the node group is moved by that amount and every link that starts or ends at it is redrawn from the moved port, and a press that moves four pixels or less opens a linked diagram and a longer one does not, and a second pointer does not move the card
- S7 (Q5) WHEN the same specs are rendered twice THEN the pages are identical, and a page with a node graph has the paths in the markup (the drag script only moves them)
- S8 (Q3) WHEN the pointer is over a node THEN the node, its links and the nodes at their other ends are highlighted and the rest dims, as in the layered picture, and the port circles keep their size
- S9 (Q1) WHEN a spec with `view` set to `nodes` has exactly one flow, no `edges` and so keeps its stepped walkthrough THEN that picture stays the layered one with its step highlight

## Decisions

- D1 A renderer of our own, in `src/core`, with the same node and link classes as the layered picture, so hover, badges, the card and the opens links keep working. Rejected: embedding litegraph.js because the page's CSP allows only inline script and no external file, the page must work offline, and the library is large and draws on a canvas, which would lose the text alternative and the wiki-safe structure.
- D2 One port per link, ordered by the position of the box at the other end, so links that go up leave from upper ports. Rejected: one port per box (every link of a box would leave from one point, which is the clutter the user wants gone) and one port per distinct neighbour (a pair linked both ways would share a port and hide the direction).
- D3 Links are cubic curves with horizontal tangents (the litegraph style), drawn behind the cards; a link that skips a layer may pass behind a card. Rejected: routing around cards as the layered picture does, because a node graph reads by following a link from port to port, a link behind a card keeps that, and the user chose this style for the architecture knowing it.
- D4 Nodes start in layers from left to right in one row (the existing layering of the arrows), and a dragged position is kept only while the page is open. Rejected: saving positions in the page (the page is regenerated and has no storage) and a wrapped snake layout (ports on the left and right would then run backwards).
- D5 A hand-written spec opts in with `view: "nodes"`; the architecture and overview builders set an unexported flag instead, so the JSON of a generated spec (which goes into the LLM request and its cache key) does not change. Rejected: switching every picture (the user liked the layered picture for the journey specs) and a layered / nodes toggle (the user said nodes only for this case).
- D7 The node graph replaces only the whole picture (every arrow of the spec, from `specEdges`); a walkthrough of one flow with no `edges` keeps the layered picture, because its step highlight needs the step classes a node graph does not carry. Rejected: step numbers on node-graph links (they are words on the lines).
- D6 The words leave the lines: no label on a node-graph link. Rejected: the boxed / plain label toggle for node graphs, which has nothing to toggle.

## Risks

- A box with very many links makes a tall card → the port rows are the only height, at 20 pixels each, and pan and zoom are there; a page with more than 40 links per diagram is already capped by `MaxSpecEdges`.
- Dragging fights pan → a pointer down on a node stops the pan handler, and a drag shorter than three pixels is a click.
- Many parallel curves between the same two layers overlap → ports spread the link ends over the card height, and hover highlights one link at a time.
- A change to the page script breaks pages with no node graph → the drag script is written only when a page has a node graph, so the other pages and the golden stay as they are.

Deploy: n/a (a generated local page; `qrtx docs gen` rewrites it)

Rollback: n/a (nothing persists; revert the change and run `qrtx docs gen`)

## Observed

- `src/core/docs_arch.go` builds the architecture and overview specs in `archSpec` and `overviewSpec`, each with `Edges` between its boxes and no flows or only call flows; `renderFlowSVG` in `src/core/docs_svg.go` sends an inline picture to `renderLayered` in `src/core/docs_layered.go`.
- The layered picture writes `node n-<id>` groups and `wire lay` groups with `data-from` and `data-to`, which the hover script in `src/core/docs_html.go` (`htmlHoverScript`) and the card script in `src/core/docs_terms.go` read; the node graph reuses them.
- The user's screenshots of `stage_lifecycle` (DSS scratch copy) show three parallel lines in the gap before the last column with their words on them.
- The page CSP is `default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:`, so an external library cannot load.

## Assumptions

- The architecture specs in the DSS fixture are the test of the look (`architecture.html` of the scratch copy).
- Port text of 19 characters fits a 240-pixel card, and a longer name is cut with the whole text in the tooltip.

## Non-goals

- Saving node positions, editing links, a node palette, and a layered / nodes toggle.
- Changing hand-written diagrams, or the wiki SVG, markdown, Mermaid and draw.io output.

## Deferred

(none)

## Tasks

### Phase 1 Node graph drawing accepted

- [ ] 1.1 Add the tests `TestNodeViewPorts`, `TestNodeViewNoLineWords`, `TestNodeViewLinkTooltip` and `TestNodeViewBackLinkAndLongNames` in `src/core/docs_nodes_test.go` (a link that goes back loops below and stays in the picture, the words of a link survive a long box name). Add `renderNodes` in `src/core/docs_nodes.go`: card per box with a header, a port row per link, a status badge, a curve from each output port to its input port, links drawn before cards, `data-from` and `data-to` on each link; verify: `go test ./src/core -run 'TestNodeViewPorts|TestNodeViewNoLineWords|TestNodeViewLinkTooltip|TestNodeViewBackLinkAndLongNames'`; covers S1,S2,S3

### Phase 2 Opt in and page wiring accepted

- [ ] 2.1 Add the tests `TestNodeViewOptIn`, `TestNodeViewArchitecturePages`, `TestNodeViewDeterministic` and `TestNodeViewWalkthroughStaysLayered` in `src/core/docs_nodes_test.go`. In `src/core/docs_spec.go` add `View` and an unexported flag to `DocSpec` with a lint for the values of `View`; in `src/core/docs_svg.go` send a whole picture of such a spec to `renderNodes`; in `src/core/docs_arch.go` set the flag in `archSpec` and `overviewSpec`; verify: `go test ./src/core -run 'TestNodeViewOptIn|TestNodeViewArchitecturePages|TestNodeViewDeterministic|TestNodeViewWalkthroughStaysLayered'`; covers S4,S5,S7,S9

### Phase 3 Dragging accepted

- [ ] 3.1 Add the tests `TestNodeViewDragScript` and `TestNodeViewScriptOnlyWithGraph` in `src/core/docs_nodes_test.go`. In `src/core/docs_nodes.go` keep the drag script, written by `RenderHTML` in `src/core/docs_html.go` only when the page has a node graph; in the page script of `src/core/docs_html.go` make the pan skip a node of a node graph and turn the `qopen` event into `go`, with one threshold of four pixels; the links are redrawn from the moved ports; regenerate `src/core/testdata/docs/page.html` if it changes; verify: `go test ./src/core -run 'TestNodeViewDragScript|TestNodeViewScriptOnlyWithGraph|TestHTMLPageUnchangedByAnimation'`; covers S6,S7,S8

### Phase 4 Docs and scorecard accepted

- [ ] 4.1 Add the `view` field and the node graph to `docs/diagrams.md` and create `changelog.d/docs-node-view.md`; verify: `scripts/changelog-collect.sh --check`; covers S4
- [ ] 4.2 Regenerate the scratch DSS copy, read the architecture page in headless Chrome (dark and light), drag a node and read the moved link back; verify: manual, see V1.3; covers S1,S6,S8

## Validate

- [ ] V1.1 `go test -run 'TestNodeViewPorts|TestNodeViewNoLineWords|TestNodeViewLinkTooltip|TestNodeViewBackLinkAndLongNames|TestNodeViewOptIn|TestNodeViewArchitecturePages|TestNodeViewDeterministic|TestNodeViewWalkthroughStaysLayered' ./src/core` covers S1,S2,S3,S4,S5,S7,S9
- [ ] V1.2 `go test -run 'TestNodeViewDragScript|TestNodeViewScriptOnlyWithGraph|TestHTMLPageUnchangedByAnimation' ./src/core` covers S6,S7,S8
- [ ] V1.3 manual: render the scratch DSS architecture page, read it dark and light, drag a node and read the moved link back covers S1,S6,S8

## Constitution

- C1 Rule 1 → this plan is an sdd change made with `qrtx change new`, on the branch of the two archived docs changes.
- C2 Rule 2 → plan, code and archive go in the same PR as the two archived changes.
- C3 Rule 3 → every Validate line names its tests with `-run`; V1.3 is manual.
- C4 Rule 4 → every edit is made with the Edit tool and tests run in their own command.
- C5 Rule 5 → `go test -short ./...` runs in the background at the end of the build.
- C6 Rule 6 → the change adds files with content only; scratch renders live in the scratchpad.

## Review

- R1 Q1/D5/S5: a generated spec has flows as well as edges → D7: the node graph is the whole picture only, a walkthrough keeps the layered one (S9).
- R2 A2/S8: nothing handles a pointer over a link → A2 and S8 now say hover is on a node.
- R3 D1/S8: the hover and focus rules give every `circle` without the class `head` a heavy stroke → port circles carry the class `head`.
- R4 Q3/S6: a node press must not start the pan, and must still open a linked box with one threshold (4 pixels) → the pan handler skips a node of a node graph, the drag script divides by the zoom and sends an event the page script turns into `go`.
- R5 A2/Q2/S3: an owned edge hides the flow's words in `specEdges` → a link with no words shows a bare "from → to" and the port text is the box name only (A2).
- R6 Q4/S4: the JSON of a spec goes into the LLM request and its cache key → D5: an unexported flag, no new JSON for generated specs (S5).
- R8 Critic F1/F3/F5/F6: a link that goes back was a straight line outside the picture, a long box name cut the words off the port, the drag script was not pointer-aware, and the alt listed self links that are not drawn → fixed: back links loop below inside a wider picture, the name is cut and the words stay, one pointer owns a drag and holds the capture, self links are left out of the alt; tests `TestNodeViewBackLinkAndLongNames` and the drag script test.
- R9 Critic F2/F4: `specEdges` keeps the last of two `edges` for one pair (existing behaviour of `docs-whole-graph`, not changed here), and a port with a very wide name can touch the port on the other side of the card → not fixed: a pair listed twice is a spec mistake, and the card is 330 pixels with 23 characters a side.
- R10 Rule 4: a `sed -i` rename in `docs_nodes_test.go` that did not match was followed by a `perl -pi` that did; neither was chained with a test run → disclosed here and in the PR.
- R7 Q5: ports count every link → a diagram has at most `MaxSpecEdges` edges, so port rows are bounded; the 19-character port text is a layout choice in the code (`nodePortTxt`).
