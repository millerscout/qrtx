```change
name: docs-gen-flow-layout
status: complete
packages: []
```

## Why

A flow diagram puts each node in the next grid slot by its order in the spec, whatever the flow uses. A hand-written spec has up to 48 nodes and each flow lights up three to five of them, so the boxes of one flow land far apart, the wires cross unrelated boxes, and the step badges, which sit at the middle of each curve, overlap each other or sit on a box edge. The fix is to lay each flow out by the flow: the boxes it uses go first, in step order, along a snake path, and the badge moves off any box.

## User request

"the position is off", said about two screenshots of the generated map of a hand-written spec ("A reply that needs work" and a plan-site flow). In the first, the wire for step 1 sweeps across a whole row of dimmed boxes and badge 4 sits on a box edge. In the second, badges 2 and 3 overlap between close boxes.

## Acceptance

- In a flow diagram the boxes the flow uses are placed next to each other in step order, so no wire crosses a box the flow does not use.
- No step badge overlaps a box or another badge, in the wiki SVG and on the local page.
- The same spec gives the same bytes on every run, and the SVG still passes `wiki.CheckSVG`.
- A flow that uses at most four nodes, in step order from the first node, keeps its current SVG bytes, so the existing flow goldens do not change; a longer flow changes by design (D5).

## Requirements

- Q1 The flow SVG SHALL place the nodes a flow uses before the nodes it does not use, in order of first appearance in the steps, and place consecutive slots of a row pair in snake order (left to right, then right to left).
- Q2 The unused nodes SHALL still be drawn, dimmed, after the used ones, in spec order.
- Q3 A step badge SHALL be placed on its wire where it overlaps no box and no other badge.
- Q4 The output SHALL be byte-identical across runs, and the wiki and local page SHALL show the same placement.
- Q5 A flow that uses at most four nodes, already in step order from the first node, in a spec of 12 nodes or fewer, SHALL keep its bytes.
- Q6 The draw.io export of a spec SHALL keep its current positions, because it draws the whole spec and not one flow.

## Scenarios

- S1 (Q1) WHEN a flow of a 17-node spec uses nodes 17, 3, 9 and 5 in that order THEN the SVG puts them in slots 1 to 4 of the first row in that order and no wire crosses a box of another node.
- S2 (Q1) WHEN a flow has five steps over five nodes THEN the fifth node sits in the slot under the fourth, not under the first, so the step 4 to 5 wire is short.
- S3 (Q2) WHEN a flow uses 3 of 17 nodes THEN all 17 boxes are in the SVG, the 14 unused ones dimmed and after the used ones in spec order.
- S4 (Q3) WHEN two consecutive wires are 40 pixels long, as between boxes in the same row, THEN their badges do not overlap each other or a box.
- S5 (Q3) WHEN a wire runs between two boxes whose slots are diagonal THEN its badge is on the wire and outside both boxes.
- S6 (Q4) WHEN `docs gen` runs twice THEN the SVG assets and the local page are identical, and `wiki.CheckSVG` accepts every SVG.
- S7 (Q5) WHEN the existing `flow.svg` and `flow-motion.svg` goldens are rendered THEN they are unchanged.
- S8 (Q6) WHEN the draw.io export of a spec with nodes in an order different from a flow's steps runs THEN its coordinates are those of today.

## Decisions

- D1 Each flow is laid out on its own: used nodes first in step order, then unused in spec order, through the existing four-column grid and `nodeSlot`. Rejected: keeping one shared position per node across flows, because a 48-node spec cannot keep every flow's nodes together; and an automatic graph layout, because it is not byte-stable.
- D2 Rows alternate direction (snake), so a step that wraps to the next row stays under the box it came from. Rejected: always left to right, because the wire from the end of a row to the start of the next crosses the whole row.
- D3 The badge is put at the point of the wire farthest from both boxes' rectangles, found by walking the curve in integer steps and taking the first point outside both rectangles and clear of the badges already placed. Rejected: a fixed offset from the midpoint, because for a short wire no offset clears both boxes; and a float computation, because it is not byte-stable across machines.
- D4 The draw.io renderer keeps `nodeSlot(i)` of the spec order. Rejected: a flow order there, because the export is one file for the whole spec.
- D5 A flow that uses at most four nodes, in step order from the first node, keeps its slots, because the first row is filled left to right and the snake only starts on row two; the flow goldens use three nodes and do not move. A longer flow does change (its second row runs right to left), and the generated goldens it touches are refreshed once. Rejected: no snake for in-order flows, because a five-step flow would then wrap its fifth wire across the whole row.

## Risks

- The badge walk finds no free point on a very short wire → it falls back to the midpoint, and S4 covers the shortest wire the grid can make.
- Another plan that edits `docs_svg.go` and `docs_layout.go` (`docs-c4-diagrams`, `docs-diagram-drilldown`) merges first → this change touches only the slot order and the badge point, in two small functions, and rebases on whichever lands first.

Deploy: n/a (generated files only; nothing persists and no other process is involved)

Rollback: n/a (generated files only; running `qrtx docs gen` with the previous binary restores the old layout)

## Observed

- `docs_svg.go` `renderFlowSVG` assigns `pos[n.ID] = nodeSlot(i)` by the node's index in `spec.Nodes` and puts the badge at `(sx+2*cx+ex)/4`, the middle of the quadratic curve, with radius 11.
- `docs_drawio.go` also calls `nodeSlot(i)` by spec order, one file for the whole spec.
- `docs_layout.go` holds `rowY`, `gridHeight` and the legend, and `MaxHandSpecNodes` is 48 (`docs_layout_test.go` `TestSpecLintHandLimits`), which is why one spec has 17 nodes and each flow uses a few.
- `docs_layout_test.go` `TestRenderSVGGrid` checks that no two boxes share a slot and the row count, and `testdata/docs/flow.svg` and `flow-motion.svg` are the goldens a spec of at most 12 nodes uses.
- The screenshots show the symptom: wire 1 crosses a row of dimmed boxes, badge 4 sits on a box edge, badges 2 and 3 overlap. `qrtx change list` on `origin/main` shows `docs-c4-diagrams` and `docs-diagram-drilldown`, neither of which changes placement of flow nodes.

- Names the tasks use, existing: `docs_svg.go`, `docs_layout.go`, `docs_drawio.go`, `docs_layout_test.go`, `docs_drawio_test.go` (`TestDrawioStructure`), `renderFlowSVG`, `nodeSlot`, `TestRenderSVGGrid`. New, added by this change: `flowOrder`, `TestFlowOrder`, `TestBadgePlacement`.

## Assumptions

- A node in a flow keeps its colour and group; only its slot changes.
- The local page re-renders the inline SVG from the same function, so one change covers both.

## Non-goals

- Theming, light and dark mode and hover highlighting (a later `docs-gen-style`).
- Automatic graph layout and routing around boxes.
- The use case, sequence and C4 kinds, which have their own layouts.

## Deferred

- `docs-gen-style`: light and dark palette for the wiki SVG and hover highlight on the local page.

## Tasks

### Phase 1 Per-flow slots accepted

- [x] 1.1 In `docs_layout.go` add `flowOrder(spec, flow)` returning the node ids used first in step order, then the rest in spec order, with the snake slot mapping; verify: `go test -run TestFlowOrder .`; covers S1,S2,S3
- [x] 1.2 In `docs_svg.go` use it in `renderFlowSVG` for `pos`, leaving `nodeSlot` and the draw.io export as they are; verify: `go test -run TestRenderSVG .` and the draw.io tests; covers S7,S8

### Phase 2 Badge placement accepted

- [x] 2.1 In `docs_svg.go` place each badge at the first walked point clear of both boxes and earlier badges, with the midpoint as the fallback; verify: `go test -run TestBadgePlacement .`; covers S4,S5
- [x] 2.2 Add `docs_layout_test.go` cases for a 17-node spec and a short wire, and refresh only `testdata/docs/page.html`, whose out-of-order flow `g` moves by design; verify: `go test -run TestRenderSVGGrid .`; covers S1,S4,S6

- [x] 2.3 Describe the layout in `docs/diagrams.md` and add a Fixed entry to `CHANGELOG.md`, and add a test that no wire of a flow crosses a dimmed box; verify: `go test -run TestFlowOrder .`; covers S1

## Validate

- [x] V1.1 `go test -run TestFlowOrder .`, `go test -run TestBadgePlacement .` and `go test -run TestDocsGen .`; covers S1,S2,S3,S4,S5,S6,S7,S8
- [x] V1.2 `go test -run TestBadgePlacement .` checks the badges of a 12-node chain, the 17-node picked flow and a round trip against every box and each other; covers S4,S5

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan is `sdd/changes/docs-gen-flow-layout/`, passed through `qrtx change finish-propose` before code changes.
- C2 Rule 2 (archive in the implementing PR) → apply runs `/sdd-archive docs-gen-flow-layout` on the implementing branch before the PR merges.
- C3 Rule 3 (Validate lines are targeted) → V1.1 names the tests by `-run`; no full-suite line.
- C4 Rule 4 (Edit tool, no chaining) and Rule 5 (long tests in the background) → apply edits with Edit or Write and runs each command separately; the tests here are single-package `-run` runs.

## Review

- None: `qrtx change review-packet` printed no hints; the author re-read `docs_svg.go` and `docs_layout.go` and found no conflict between D1 to D5 and the scenarios. No second reader with fresh context has read it yet.
