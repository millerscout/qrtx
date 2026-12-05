# Hand-written diagrams

`qrtx docs gen` draws the architecture, the change workflow and a scenario view
for each change. You can add your own flows next to a change: put one spec per
file in `sdd/changes/<slug>/diagrams/*.json` (an archived change keeps its
folder).

```json
{
  "id": "pipeline",
  "title": "Release pipeline",
  "nodes": [
    {"id": "dev", "label": "Developer", "role": "user", "group": "team"},
    {"id": "ci", "label": "CI", "role": "orch", "group": "build", "source": ".github/workflows/ci.yml"}
  ],
  "flows": [
    {"id": "push", "title": "Push to main", "steps": [{"from": "dev", "to": "ci", "label": "git push"}]}
  ]
}
```

- Files are read in name order. Each spec gets wiki SVGs `generated/<slug>__<spec id>__<flow id>.svg`,
  a draw.io file `generated/<slug>__<spec id>.drawio`, the page chunk `generated/spec-<slug>.md` and
  the local page `docs/generated/spec-<slug>.html`.
- A hand-written spec may have 48 nodes and 16 flows. The generated views keep 12 and 6.
  Nodes sit on a grid of four columns whose rows grow with the node count. Each flow is laid out
  by its own steps: the nodes it uses come first in step order (every second row runs right to
  left, so a step that wraps stays under the box it came from), and the other nodes follow dimmed.
  Step badges sit on their wire, clear of every box and of each other.
- A flow diagram follows the reader's colour scheme: the wiki SVG carries a light palette under
  `prefers-color-scheme: light` and keeps its dark colours as attributes, so a renderer that ignores
  the style shows the dark picture. The animation reads its colours from the same custom
  properties. On the local page the Light / dark button recolours the diagram with the page, and
  pointing at a box, or tabbing to it, highlights it and the wires that touch it. The generated
  architecture, workflow and scenario views are flow diagrams, so they follow the scheme too;
  sequence and use case diagrams (and the C4 kind, when it lands) stay dark.
- A node may name a `group` (snake_case, at most 12 per spec): a domain or a service. Each group
  is drawn in its own colour and listed in a legend under the grid, in the SVG, the draw.io file
  and the local page.
- `qrtx docs lint <file>` checks a spec and uses the larger limits for a file inside a
  `diagrams/` folder. Every error names the file, the flow and the step; `docs gen` stops
  before writing anything when a spec has one.

## Sequence and use case diagrams

A spec is a flow by default. Set `"kind": "sequence"` or `"kind": "usecase"` for a UML-style
diagram. Both take `group` for colour and a legend, and neither makes a draw.io file.

- **sequence** has `participants` (`id`, `label`, `group`, optional `actor: true` for a stick
  figure) and ordered `messages` (`from`, `to`, `label`, optional `reply: true` for a dashed
  return arrow and `activate: true` to open an activation bar on the receiver until the last
  later message back to the sender). Messages are numbered top to bottom. The wiki page also gets a Mermaid
  `sequenceDiagram`, and the local page steps through the messages with Next and Previous.
- **usecase** has `actors`, `usecases`, `links` (`actor`, `usecase`) and `relations`
  (`from`, `to`, `type` of `include` or `extend`, drawn dashed with a `<<include>>` label).
  Use cases sit inside a system boundary; actors stand outside it.

Examples: `testdata/docs/ticket-sequence.json` and `testdata/docs/ticket-usecase.json`.
`qrtx docs lint` names the file, the diagram and the message or link of every error.

## Local pages

The pages under `docs/generated/` can be panned and zoomed: drag with the left button, use the
wheel to zoom toward the cursor, double click to fit, or use the `+`, `−`, `Fit` and `100%`
buttons. They stay still by default. `qrtx docs gen --animate-local` makes the arrows run;
nothing moves for a reader who has asked for reduced motion.
