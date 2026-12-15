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
- On the local page every node is named for screen readers by its full label, even when the box shows it cut (a C4 box adds its type line); a box that opens a diagram is named `Open <title>`. The wiki and standalone SVG carry no names.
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

## What `docs gen` does after it builds the pages

- `--local-only` writes `docs/generated` and the docs state and does not open, read or write the wiki
  (so `docs.wiki.mode: direct` leaves `docs/wiki` untouched). A run without it writes the wiki as before.
- `--open` opens each HTML page in the default browser; without it nothing opens. On Linux it needs a display.
- A page with several diagrams that nothing else opens (the scenario page of a change, not the drill-down
  views of the architecture page) asks, on a terminal, which one it opens on, listing at most 12. The answer is
  saved in the docs state (not in `.sdd.yaml`) and the question is not asked again. Without a terminal the
  saved answer is used, or the first diagram. `--default-diagram <page>=<view id>` sets it without asking, and
  `docs.default_diagram` in `.sdd.yaml` (page name to view id) is a hand-written choice that wins and is never
  rewritten. An answer whose diagram is gone falls back to the first one and is asked again.
- It ends with one line per page: `docs/generated/<name>.html`, its size, its number of diagrams, `written`
  or `unchanged`, and its `file://` address.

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

## Animated images

The animated SVG and the animated Mermaid graph need a viewer that runs CSS or Mermaid 11. An
animated image plays anywhere an image shows: a README, a pull request, a chat, a wiki that strips
CSS. `qrtx docs gen --gif` draws one for each flow that has steps, with no tool other than qrtx:

```bash
qrtx docs gen --local-only --no-llm --gif
```

- The frames are drawn from the same SVG the wiki gets, so the picture is the one you know. A
  flow plays in sequence: a dim picture that holds for a second, then each step in turn with its
  wire and its two boxes lit and its line of text white. The loop is the one of the animated SVG
  (`motionTiming`, at most 11 s). The architecture view and a flow of more than 100 steps play as
  four frames of running dashes instead, so the number of frames does not grow with the steps.
- Files go to `docs/generated/anim/<name>.gif` and, unless `--local-only` is given, to the wiki as
  assets next to the SVGs (`generated/<name>.gif`).
- The wiki page shows the GIF in place of the SVG picture, as a markdown image whose title lists
  the steps, so hovering it shows them: `![Flow](x.gif "1. A → B: label&#10;2. B → C")`. The SVG
  asset, the draw.io link and the Mermaid block stay. A host that drops the `title` attribute loses
  only the tooltip.
- Images are drawn at twice the size of the SVG, so they stay sharp on high-density screens (a wiki
  scales them to its column). A file has at most 512 KiB; `--anim-max-kb <KiB>` changes the limit.
  One over it is drawn again at 150%, 100%, 75% and at 50% of the SVG size; a flow that plays step by step is then tried as four running-dash
  frames, and if it is still over, no file is written, `docs gen` warns with the
  diagram, the size and the limit, and the page keeps its SVG picture. The run still succeeds.
- The first frame is the whole picture, so a viewer that does not animate shows a complete
  diagram. Running `docs gen` again writes the same bytes and leaves the files alone.
- `docs gen` lists each file with its size, frames and state, like it does for the pages.
  Without `--gif`, or `gif` in [`docs.animate`](#animating-by-default), nothing changes: no file,
  no folder and no change to a page.
- The local HTML view of a flow or sequence that got an image in the run shows an "Animated copy"
  link to `anim/<file>` (the first format named). It is only a link: the page still loads no image.

Two more formats draw the same frames, and the three can be asked for together:

| Flag | Format | When to use it |
|---|---|---|
| `--gif` | GIF, at most 256 colours | plays everywhere: README, PR, chat, e-mail |
| `--apng` | animated PNG | the same pixels as the GIF in a PNG that most current browsers play; not e-mail clients |
| `--webp` | animated WebP, lossless | the smallest of the three for these flat pictures; needs a browser or wiki that plays animated WebP |

```bash
qrtx docs gen --webp --gif   # the page embeds the WebP, the GIF is published beside it
```

- Every format gets its own file and its own size check against `--anim-max-kb`: a picture that is
  too big as GIF can still fit as WebP.
- The wiki page embeds one image, the format named **first**: on the command line, or in
  `docs.animate` when the command line names none; the others are
  written to `docs/generated/anim/` and published as assets only. If the first one cannot be written
  (it failed, or it is over the limit), the page embeds the first of the others that was.
- A format that fails costs a warning that names it; the other formats and the SVG are not affected.
- Which wikis play APNG and animated WebP was not confirmed; GIF is the one every viewer plays.
- A sequence diagram gets the same images: message *i* is lit in frame *i* (its arrow, and the
  heads of the two lifelines it joins), the lifelines and activation bars stay drawn, and the
  hover title lists the numbered messages. Use-case and C4 diagrams have no steps, so they get no
  image.

## Local pages

The pages under `docs/generated/` can be panned and zoomed: drag with the left button, use the
wheel to zoom toward the cursor, double click to fit, or use the `+`, `−`, `Fit` and `100%`
buttons. They stay still by default. `qrtx docs gen --animate-local`, or `local` in
[`docs.animate`](#animating-by-default), makes the arrows run; nothing moves for a reader who has
asked for reduced motion.

## Animating by default

The flags above apply to one run. To animate every run, list what you want in `.sdd.yaml`:

```yaml
docs:
  animate: [local, wiki, gif]
```

| Name | Same as |
|---|---|
| `local` | `--animate-local` |
| `wiki` | `--animate-wiki` (needs Mermaid 11.4, and `docs gen` warns about it) |
| `gif`, `apng`, `webp` | `--gif`, `--apng`, `--webp`; the first one listed is embedded |

`docs gen` applies the list, and so do the publishes of `change archive` and `docs publish --retry`,
which have no flags. A flag adds to the list for one run, an image format named on the command line
comes before the listed ones, and `--anim-max-kb` applies to both; a publish has the default limit,
and names an image it leaves out. `docs gen --no-animate` leaves the list out for one run, and then
does not send a publish waiting in the queue: `docs publish --retry` sends it, animated.
`docs preview` ignores the list.

A name that is not in the table, or a value that is not a list, stops `docs gen` before it writes
anything and leaves a queued publish in the queue. Other commands are not affected.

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
- The flag is not remembered: the next `docs gen` without it writes the pages without animation,
  unless [`docs.animate`](#animating-by-default) lists `wiki`.
  `--animate-local` only moves the local pages and leaves the Mermaid text alone.
- A node whose id is a Mermaid keyword, such as `end`, is written with an `n_` prefix in the Mermaid
  text, with or without the flag, because a graph that names it does not draw. Its label is unchanged.

The page has no Back, Up or Diagram button. Where boxes open other diagrams, the breadcrumb is
the navigation: click a crumb, click a box, or use the browser's Back and Forward. `Alt+↑` goes
to the diagram that opens the one you are on, even when you arrived from a link or the address
bar and have no trail. A diagram opened from boxes on several diagrams has the first one in the
page as its parent; a diagram opened only from another page has none. A line under the heading
says what to click. A spec with flows is drawn as **one picture** of every box and every arrow
of all its flows: no tab per flow and no step panel. A spec with exactly one flow and no `edges`
is a walkthrough and keeps its stepped view. Each picture has a title, a description and a hidden
list of its boxes and links for screen readers. With scripts blocked every picture is shown. The Mermaid pages of the wiki are not changed.

Each box shows its whole label (wrapped to five lines, the rest cut with the whole text in the
tooltip) and each arrow carries its words on the line, with the step number in a flow. Boxes are
put in layers along the arrows: left to right, wrapping to a new row every few layers, so an
arrow that wraps stays vertical. The picture draws every arrow of the spec once (the steps of
all its flows, plus its `edges`), so the journey reads end to end. An arrow is a curve, and when
the curve would cross a box in between, it is drawn as a line that runs only in the gaps between
boxes, so no line is drawn over a box.

The words of an arrow are placed just above or below its line, kept at least 10 pixels from
boxes and from other words and, where there is room, off the lines of other arrows; lines that
share a gap between boxes keep at least 10 pixels apart. The **Labels: boxed / plain** button in
the page header draws the words with or without their box (plain words get an outline in the
page colour so they stay legible).

The generated architecture and overview pages are drawn as a **node graph** instead: each box is
a card with one port per link (input ports on the left, output ports on the right, each named by
the box at the other end, with the import count where there is one), and each link is a curve from
an output port to an input port with no words on the line (the words are in the tooltip). Links
are drawn behind the cards. Drag a card to move it and its links follow; the position is kept
only while the page is open. A hand-written spec asks for the same with `"view": "nodes"` (the
default is `"layered"`); a walkthrough of one flow with no `edges` keeps the layered picture and
its step highlight. The wiki SVG, markdown, Mermaid and draw.io output is unchanged.

When an architecture has more than one diagram, the architecture page opens on a graph of every
package: a compact node per package (the shared directory left off its name), the packages of a
namespace gathered in a dashed island, a thin curve per import (at most 600), and every node
opening the diagram that holds its package. Hover a node to see only its links. The graph is
drawn on the page only: the wiki pages keep the overview diagrams, and the page does not draw
them. Above every picture a strip of linked nodes shows the path from that root to the diagram on
screen, with the current one marked; a diagram that is not on screen leaves no heading line on
the page.

A box carries a small icon for its `status`: a green check for `built`, a dashed circle and a
dashed outline for `proposed`, an amber triangle for `gap`, a blue question mark for `ask`. Set
`status` on a node, or leave it empty: it is then read from a tag word in parentheses in the
label (`built`, `existing`, `OBSERVED`, `PROPOSED`, `GAP`, `ASK`; the strongest wins). The
legend names the statuses the picture uses.

`terms` is an optional map from an id a box mentions (`D8`, `OQ-17`, `G2`, `D30(c)`) to one
sentence (at most 200 characters, at most 60 terms), and a node may carry a `detail` of one or
two sentences (at most 400). Hovering, focusing or tapping a box fills a card under the picture
with the label, status, detail, the sentence of each id and the source; the wiki markdown lists
the terms under the diagram. qrtx never guesses what an id means: `docs gen` prints a warning
for each id a box of a hand-written spec mentions with no entry in `terms`, and the box keeps
the bare id. `note` is one line under the heading.

`edges` is an optional list of `{"from", "to", "label"}` for arrows that belong to no flow. A
generated architecture diagram uses it for the imports between its packages (at most 40 per
diagram; `docs gen` prints how many it left out). Where every box of a diagram is named by a
path, the directories they share are left off the label drawn and kept in the tooltip. A
generated overview draws an arrow between two boxes, worded with the number of imports.

When an architecture has too many packages to follow by directory (a directory of 30 packages),
the boxes are cut by their place in the import graph, not by name: **Entry points** (a `cmd`
directory), **Top level** (nothing imports them), **Services** and **Foundations** (they import
nothing here). A layer over twelve packages is cut into numbered parts, the packages with the
longest chains of imports below them first.
