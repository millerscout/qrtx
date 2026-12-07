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
  architecture, workflow and scenario views are flow diagrams, so they follow the scheme too. So do
  sequence, use case and C4 diagrams; a C4 box keeps its C4 colour in both schemes, and the
  lifelines of a sequence keep theirs.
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

## C4 diagrams

Set `"kind": "c4"` and a `"level"` of `context`, `container` or `component` for a C4 diagram. A
spec lists `elements` and `relationships`; there is no Mermaid block and no draw.io file.

- An **element** has an `id`, a `name`, a `type` of `person`, `system`, `container` or
  `component`, and optionally a `technology`, a `description`, `external: true` and a `group`.
  The box shows the name, a `[Container: Go]` line and the description cut after three lines.
  Persons get a head and shoulders; external elements are grey.
- An element can name a `boundary`, which must be a system or container. The element it names
  is drawn as a dashed frame around its members instead of as a box, and the members take whole
  rows inside it. Boundaries do not nest, and a frame may not name a boundary itself.
- A **relationship** has `from`, `to`, a `label` and optionally a `technology`, shown as
  `label [technology]` on the arrow. An arrow joins the two boxes in a straight line.
- Elements fill a grid in list order, three columns wide for six elements or fewer and four
  otherwise, so put elements that talk to each other next to each other. A `group` colours an
  element's stroke as in the other kinds. The legend lists the element types present and the
  groups present.
- A spec has up to 48 elements and 96 relationships.

Examples: `src/core/testdata/docs/c4-context.json` and `src/core/testdata/docs/c4-container.json`.
Clicking from one diagram into another is not part of this kind yet.

## Opening one diagram from another

Any box can lead to another diagram with `"opens"`: a flow `node`, a sequence `participant`, a
use case `actor` or `usecase`, or a C4 `element`. The value is the `id` of a diagram of the same
change, or `<change>/<id>` for one of another change. A C4 element drawn as a frame (one that
others name as their `boundary`) is not a box and cannot open anything.

```json
{"id": "web", "label": "Web", "role": "user", "opens": "payments"}
```

- `qrtx docs lint <file>` checks the form of the value. For a file inside
  `sdd/changes/<slug>/diagrams/` it also checks every target against the diagrams of that change
  and of the active ones, skipping a sibling file that does not parse. `docs gen` checks every
  target the same way, not only for the changes you name, and stops before writing anything with
  `a.json: diagram "main": node "gateway" opens "ghost", which does not exist`.
- On the local page a box that opens something has a pointer cursor and a focus outline. Click
  it, or focus it with Tab and press Enter, to show that diagram, fitted to the viewport. A drag
  that moves more than four pixels pans and never opens. A breadcrumb shows the diagrams you
  came through; each crumb but the last is a link to that diagram, and the browser's Back and
  Forward step through the diagrams you opened. The address (`#v-<id>-<flow>`) names the diagram
  on screen, so a link to the page opens there. A target in another change is a link to that
  change's page.
- A spec with no `flows` is drawn as one picture of its boxes with no steps, so it can be a
  target.
- The wiki holds plain SVG, which cannot carry a link. Under each diagram it lists one line per
  box that opens another: `- Gateway opens [Payments](generated/spec-shop.md#payments)`. When
  two diagrams of one page share a title, the second link takes the numbered anchor a repeated
  heading gets (`#payments-1`).

When the generated architecture has more packages than fit in one diagram, `docs gen` adds an
**Architecture overview** with one box per top-level directory, named for the directory and with
its package count on a second line (`12 packages`). A directory cut into slices names each slice
by the packages it spans (`urlcheck … webhook`), never `part N`. A box opens
the diagram that holds those packages; small directories that share a diagram share a target; a
directory split further has an overview of its own, and one cut into slices has one box per
slice. An overview has at most 12 boxes, with an overview of overviews above when there are more.
A package box of the architecture opens the **code diagram** of that package: one box per
non-test Go file, labelled `(n) file.go` where `n` counts the exported top-level names the file
declares (functions, methods, types, constants and variables), with no wires between the boxes.
A package of more than 12 files shows 11 file boxes and a twelfth `N more files`. `docs gen`
draws these for the 60 packages that most packages import (ties by path) and says how many it
left out; the boxes of the others open nothing. A file whose package clause does not parse is
left out with a warning naming it, and a package with no readable file gets no diagram. The code
diagrams are on the architecture page and in its wiki list, and are not sent to the prose step.

With a `go.mod` at the repository root, that module is the one read. Without one, `docs gen` finds
every `go.mod` below the root (not under a dot directory, `vendor`, `node_modules` or `testdata`),
resolves the imports of each package against the module of its directory, and loads each module
for `--callgraph types` from its own directory. Packages keep the path from the repository root,
so a Go module in `workers/dss` shows `workers/dss/internal/gates`. A module that fails to load is
a warning and the others still draw; two `go.mod` files with the same module path use the first by
directory and warn. A `go.work` is not read.

## The call graph of the repository

`qrtx docs status --graph` prints the status as before, then a Mermaid flowchart of the whole
repository: one edge for each package that calls another, found by the syntactic finder (it only
parses, so it is quick and needs no docs state; a repository where `docs gen` never ran gets it
too). The edges into the packages that most packages import come first; at most 60 are drawn,
and the lines after the block say how many edges were left out and how many packages call and
are called by none. The first line counts the edges and packages drawn. Paste the block into the wiki or any Mermaid viewer. It writes nothing.
`docs status` without the flag prints what it always did.

## Previewing without writing

`qrtx docs gen` writes the wiki, `docs/generated` and the docs state, so it cannot run while a
session may only read (plan mode). `qrtx docs preview` builds the same pages in memory with the
same generator and writes nothing: no page, no HTML, no docs state, no publish queue, no
type-checked run record and no LLM command.

```bash
qrtx docs preview                          # the pages, their sizes and the diagram ids on each
qrtx docs preview --page workflow          # one page; Mermaid blocks are cut to 40 lines
qrtx docs preview --page architecture --full
qrtx docs preview --diagram propose_steps  # one diagram as Mermaid; <page>/<id> when an id is on two pages
cat spec.json | qrtx docs preview --spec - --hand   # lint and draw a spec you are drafting
cat spec.json | qrtx docs lint --hand -
```

- Without `--callgraph`, preview uses the syntactic finder and ignores `docs.callgraph.auto`, so
  the architecture page can differ from the one `docs gen` writes when `gen` picks the
  type-checked finder; add `--callgraph types` to compare.
- `--change <slug>` (repeatable) and `--callgraph types|syntactic` work as in `docs gen`. The
  type-checked finder falls back to the syntactic one, with a line saying so, when it cannot load
  the module.
- A spec on stdin has no path, so the targets of its `opens` are not checked; the output says so.
  `--hand` gives it the hand-written limits (48 nodes, 16 flows).
- A change that does not exist yet has no scenario page; preview the other changes' pages.
- The commands safe while planning are `change list`, `change status`, `propose-context` (not
  `--refresh-graph`), `review-packet`, `critic-packet`, `constitution show`, `verify-ast`,
  `docs status [--graph]`, `docs lint` and `docs preview`. A test runs each and checks that the
  tree is unchanged. Whether a plan-mode session lets a command run is that tool's own setting.

## Drawing a process

The **Change workflow** page of `qrtx docs gen` is a worked example: the lifecycle of a change in
one diagram, where `/sdd-propose`, `/sdd-apply` and `/sdd-archive` open a diagram of their own
that lists the commands the skill runs, in order (`Propose: the commands`, `Apply: the commands`,
`Archive: the commands`). Click a skill box on `docs/generated/workflow.html`, then **Back**. In the
wiki the same links are the list under the diagram, for example
`- /sdd-propose opens [Propose: the commands](generated/workflow.md#propose-the-commands)`. The
commands the diagrams name are checked against the usage of `qrtx change` and `qrtx sync`, so a
renamed command fails a test instead of staying in the picture.

To draw a process of your own, keep one spec per file and let the overview open the detail. The
first file is `sdd/changes/<slug>/diagrams/release.json`:

```json
{
  "id": "release",
  "title": "Release",
  "nodes": [
    {"id": "dev", "label": "Developer", "role": "user"},
    {"id": "build", "label": "Build", "role": "orch", "source": ".github/workflows/ci.yml", "opens": "build_steps"}
  ],
  "flows": [
    {"id": "ship", "title": "Ship", "steps": [{"from": "dev", "to": "build", "label": "pushes a tag"}]}
  ]
}
```

The second is `sdd/changes/<slug>/diagrams/build_steps.json`:

```json
{
  "id": "build_steps",
  "title": "Build: the steps",
  "nodes": [
    {"id": "test", "label": "Run tests", "role": "compute"},
    {"id": "pack", "label": "Package", "role": "compute"}
  ],
  "flows": [
    {"id": "build", "title": "Build", "steps": [{"from": "test", "to": "pack", "label": "on green"}]}
  ]
}
```

`qrtx docs lint` on each file prints `spec release: OK (2 nodes, 1 flows)` and
`spec build_steps: OK (2 nodes, 1 flows)`. Then run `qrtx docs gen --change <slug>`; a wrong `opens` stops `docs gen` before it writes anything. Name
the overview's boxes after what the reader does, and keep the inner diagram to the commands or
steps of that one box.

## Local pages

The pages under `docs/generated/` can be panned and zoomed: drag with the left button, use the
wheel to zoom toward the cursor, double click to fit, or use the `+`, `−`, `Fit` and `100%`
buttons. They stay still by default. `qrtx docs gen --animate-local` makes the arrows run;
nothing moves for a reader who has asked for reduced motion.

## Animating the Mermaid graph in the wiki

Under each flow image the wiki page holds a Mermaid flowchart. `qrtx docs gen --animate-wiki`
gives each edge an id and the `animate` property of Mermaid 11, so the edges move in the wiki:

```text
a E1@-->|1 pushes a tag| b
E1@{ animate: true }
```

- The edge ids are `E1`, `E2` and so on, uppercase, so none can equal a node id. The flag changes
  the flow Mermaid of every page `docs gen` writes: architecture, workflow and hand-written flows.
  Sequence diagrams, the component diagram of `propose-context` and the dependency graph of the
  architecture keep their text.
- It needs a wiki that renders Mermaid 11.4 or later: that is the version it was checked on, older
  11.x minors are untested and Mermaid 10 does not draw the graph. `docs gen` warns about it when
  you pass the flag. Without the flag the text has no edge ids and any version draws it.
- It is not remembered: the next `docs gen` without the flag writes the pages without animation.
  `--animate-local` only moves the local pages and leaves the Mermaid text alone.
- A node whose id is a Mermaid keyword, such as `end`, is written with an `n_` prefix in the Mermaid
  text, with or without the flag, because a graph that names it does not draw. Its label is unchanged.

The page has no Back, Up or Diagram button. Where boxes open other diagrams, the breadcrumb is
the navigation: click a crumb, click a box, or use the browser's Back and Forward. `Alt+↑` goes
to the diagram that opens the one you are on, even when you arrived from a link or the address
bar and have no trail. A diagram opened from boxes on several diagrams has the first one in the
page as its parent; a diagram opened only from another page has none. A line under the heading
says what to click. A spec with several flows has a tab per flow (a dropdown from five flows)
and an **All boxes** view; a flow draws only the boxes its steps use, and the step panel shows
one step at a time. Each picture has a title, a description and a hidden list of its steps for
screen readers. The Mermaid pages of the wiki are not changed.
