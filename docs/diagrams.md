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
  Nodes sit on a grid of four columns whose rows grow with the node count.
- A node may name a `group` (snake_case, at most 12 per spec): a domain or a service. Each group
  is drawn in its own colour and listed in a legend under the grid, in the SVG, the draw.io file
  and the local page.
- `qrtx docs lint <file>` checks a spec and uses the larger limits for a file inside a
  `diagrams/` folder. Every error names the file, the flow and the step; `docs gen` stops
  before writing anything when a spec has one.

## Local pages

The pages under `docs/generated/` can be panned and zoomed: drag with the left button, use the
wheel to zoom toward the cursor, double click to fit, or use the `+`, `−`, `Fit` and `100%`
buttons. They stay still by default. `qrtx docs gen --animate-local` makes the arrows run;
nothing moves for a reader who has asked for reduced motion.
