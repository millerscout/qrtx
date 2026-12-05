```change
name: docs-gen-style
status: planning
packages: []
```

## Why

The flow diagram has one fixed dark look, and the local page lets a reader step through a flow but not explore it. The wiki SVG already moves (CSS keyframes, shipped in docs-gen-animated), so the gap is looks and exploration: a wiki or page shown in a light theme gets a dark slab, the dimmed caption and lit colours were picked for dark only, and pointing at a box tells the reader nothing. The plan keeps the dark drawing as the default and adds a light palette chosen by `prefers-color-scheme`, and a hover highlight on the local page.

## User request

"i just opened the map made and im curious why it doesnt have nothing fancy (svg) with movement and better colors ?", then "do both, plan it as docs-gen-style". Movement already shipped in `docs-gen-animated` (found while planning); what is left is better colours, with light and dark support, and a highlight when the reader points at a box on the local page. Layout was fixed separately in `docs-gen-flow-layout`.

## Acceptance

- A flow SVG shown in a light colour scheme (a wiki page or a browser set to light) is drawn on a light background with readable text, and in a dark scheme looks as it does today.
- The animation still plays in both schemes, keeps its reduced-motion switch, and its lit colours stay readable on both backgrounds.
- On the local page the Light / dark button changes the diagram too, and pointing at a box highlights that box and the wires that touch it and dims the rest, without disturbing Next and Previous.
- The wiki SVG still passes `wiki.CheckSVG`, has no script and no link, and the same input gives the same bytes.
- Sequence, use case, C4, draw.io and Mermaid output are unchanged.

## Requirements

- Q1 The flow SVG SHALL carry a `<style>` with a light palette under `@media (prefers-color-scheme: light)` and a class on each element it recolours, and SHALL keep its current dark colours as presentation attributes, which are what a renderer that ignores the style shows.
- Q2 The text and background pairs of both palettes SHALL meet a contrast ratio of 4.5 to 1, checked by a test.
- Q3 The animation SHALL use one set of keyframes for both schemes, taking its colours from custom properties, and SHALL keep the reduced-motion rule.
- Q4 The SVG SHALL stay inside what `wiki.CheckSVG` accepts and SHALL be byte-identical across runs.
- Q5 The local page SHALL define the same palette for its dark and light themes and the inline diagram SHALL take its colours from it, so the Light / dark button recolours page and diagram together.
- Q6 On the local page, hovering or focusing a node SHALL highlight it and the wires that touch it and dim the others, and leaving SHALL restore them, with no effect on the step state.
- Q7 Other diagram kinds and exports SHALL be unchanged.

## Scenarios

- S1 (Q1) WHEN a flow is rendered THEN the SVG has a `<style>` whose `@media (prefers-color-scheme: light)` block recolours the background, title, node card, text, wire, badge, arrow and caption classes, and every recoloured element still has its dark fill or stroke as an attribute.
- S2 (Q2) WHEN the contrast ratio is computed for every text colour against the background it sits on, in the dark and the light palette, THEN each is at least 4.5.
- S3 (Q3) WHEN a flow of n steps is rendered in sequence mode THEN the keyframes name custom properties instead of literal colours, there is one set of keyframes whatever the scheme, and the `prefers-reduced-motion: reduce` rule is present.
- S4 (Q4) WHEN `docs gen` runs twice THEN every SVG is identical, and `wiki.CheckSVG` accepts each of them, including one with the style block and custom properties.
- S5 (Q5) WHEN the local page is rendered THEN its style defines the palette variables for `:root` and for `:root.light`, the inline diagram has no `<style>` of its own, and its classes read those variables.
- S6 (Q6) WHEN the pointer enters a node of the open flow THEN that node, its wires and the nodes at their other ends stay at full opacity and everything else dims, and WHEN it leaves THEN all return to what the step state shows.
- S7 (Q6) WHEN the reader has pressed Next twice and then hovers a node THEN the step counter, the lit wire and the caption do not change, and keyboard focus on a node highlights it in the same way.
- S8 (Q7) WHEN the sequence, use case and C4 goldens and the draw.io and Mermaid outputs are rendered THEN they are byte-identical to today.

## Decisions

- D1 Recolour with classes and a `<style>` block, and keep the dark colours as presentation attributes. A CSS rule beats an attribute, so the light block overrides them, and a renderer that ignores the style (a rasteriser or a sanitiser that drops it) still shows the dark picture it shows today. Rejected: `var()` inside presentation attributes, because browsers do not take it there reliably; and two SVG files per diagram, because the wiki page embeds one asset.
- D2 The animated colours (lit wire, dim wire, caption) come from custom properties declared in the style, so one set of keyframes serves both schemes. Rejected: a second set of keyframes inside the light media block, because it doubles the style for a flow of up to 100 steps.
- D3 Only the flow kind changes. The sequence, use case and C4 renderers keep their dark background rectangle, so they stay legible on a light page. Rejected: theming every kind now, because each has its own renderer and goldens, and the dark slab is a correct picture, only not a light one.
- D4 The palettes are fixed constants and a test checks their contrast. Rejected: user-chosen themes, because the group colours already give a free choice and a custom theme could fail contrast silently.
- D5 Hover is local page only, driven by `data-from` and `data-to` attributes that the inline diagram adds to wires and a few lines of script. The wiki SVG gets no hover, because it must not hold script, and a CSS-only hover in an image does not run. Rejected: hover in the wiki SVG through `:hover` rules, because an SVG shown through `<img>` receives no pointer events.
- D6 No gradients, shadows or filters. Rejected: them, because renderers differ and the bytes would depend on effects that a sanitiser may drop.

## Risks

- A renderer that supports `prefers-color-scheme` but not custom properties inside keyframes shows a lit wire with no colour → each animated rule gives a literal fallback before the `var()` declaration, which S3 checks.
- The page golden and the flow goldens change once → only `flow.svg`, `flow-motion.svg` and `page.html` are refreshed, and S8 holds every other golden still.
- Another plan edits the same renderers (`docs-c4-diagrams`, `docs-diagram-drilldown` also touch `src/core/docs_html.go`) → the hover script and the style are added in separate blocks so a rebase is mechanical.

Deploy: n/a (generated files only; nothing persists and no other process is involved)

Rollback: n/a (generated files only; regenerating with the previous binary restores the old look)

## Observed

- `src/core/docs_svg.go` `renderFlowSVG` writes every colour as an attribute: the background rectangle `#0f172a`, text `#e2e8f0` and `#f1f5f9`, the node card fill `#1e293b`, wire stroke `#cbd5e1`, the badge, the arrow marker, and the caption `#cbd5e1`; it adds no class to them except `wire`, `node`, `cap`, `base` and `glow`.
- `src/core/docs_motion.go` `motionStyle` emits the keyframes with literal colours (`motionDim` `#cbd5e1`, `motionLit` `#2dd4bf`, caption `fill:#94a3b8` to `fill:#ffffff`), and a `prefers-reduced-motion: reduce` rule. A lit caption of white on a light background would not be readable, which is why the keyframes must change too.
- `src/core/docs_layout.go` `legendSVG` writes its swatch fill `#1e293b` and text `#e2e8f0` as attributes.
- `src/core/docs_html.go` has `:root` and `:root.light` variables (`--bg`, `--fg`, `--card`, `--line`, `--acc`), a theme button that toggles the `light` class, `svg .wire`, `svg .node.hot` rules, and a step script that sets `hot` on nodes; it has no hover rule. The inline diagram is `renderFlowSVG` with `inline` set, which emits no `<style>`.
- `src/core/wiki/svg.go` `CheckSVG` rejects script, handlers, links and CSS `url()`, `image-set()` and `@import`, and allows `<style>` otherwise.
- Tests that cover the output: `TestRenderSVG`, `TestMotionBothModes`, `TestHTMLPageUnchangedByAnimation` and `TestRenderHTML` in `src/core/docs_render_test.go`, and `TestDocsGen`, which runs the generator end to end; goldens `src/core/testdata/docs/flow.svg`, `src/core/testdata/docs/flow-motion.svg` and `src/core/testdata/docs/page.html`.
- Names the tasks use, existing: `src/core/docs_svg.go`, `src/core/docs_motion.go`, `src/core/docs_layout.go`, `src/core/docs_html.go`, `src/core/docs_render_test.go`, `docs/diagrams.md`, `CHANGELOG.md`, `renderFlowSVG`, `legendSVG`, `motionStyle`. New, added by this change: `svgTheme`, `themeStyle`, `TestThemeContrast`, `TestThemeStyle`, `TestHoverMarkup`.

## Assumptions

- A browser or wiki that renders an SVG through `<img>` applies `prefers-color-scheme` to it from the operating system or browser setting, which is how a light wiki page gets the light drawing.
- The existing node and wire classes are enough hooks for hover; only `data-from` and `data-to` are new.

## Non-goals

- Theming the sequence, use case and C4 kinds, the draw.io export and the Mermaid block.
- Gradients, shadows and other effects.
- Hover or any script in the wiki SVG.
- A user-defined theme.

## Deferred

- `docs-gen-style-kinds`: light palettes for the sequence, use case and C4 renderers.

## Tasks

### Phase 1 Theme the flow SVG review

- [ ] 1.1 In `src/core/docs_layout.go` add `svgTheme`, the dark and light colour tokens, and `themeStyle`, which returns the custom property declarations and the `@media (prefers-color-scheme: light)` block; verify: `go test -run TestThemeContrast ./src/core`; covers S2
- [ ] 1.2 In `src/core/docs_svg.go` give the recoloured elements classes, keep their dark attributes, and write `themeStyle` into the standalone SVG, and in `src/core/docs_layout.go` do the same for `legendSVG`; verify: `go test -run TestThemeStyle ./src/core`; covers S1,S4
- [ ] 1.3 In `src/core/docs_motion.go` make `motionStyle` read the lit, dim and caption colours from the custom properties, each with a literal fallback; verify: `go test -run TestMotionBothModes ./src/core`; covers S3
- [ ] 1.4 Refresh `src/core/testdata/docs/flow.svg` and `src/core/testdata/docs/flow-motion.svg` and check the other goldens did not move; verify: `go test -run TestRenderSVG ./src/core`; covers S1,S3,S8

### Phase 2 Page theme and hover review

- [ ] 2.1 In `src/core/docs_html.go` declare the palette variables for `:root` and `:root.light` and read them from the inline diagram, and in `src/core/docs_svg.go` add `data-from` and `data-to` to inline wires only; verify: `go test -run TestHoverMarkup ./src/core`; covers S5
- [ ] 2.2 In `src/core/docs_html.go` add the hover and focus rules and script, kept apart from the step script, and refresh `src/core/testdata/docs/page.html`; verify: `go test -run TestRenderHTML ./src/core`; covers S6,S7
- [ ] 2.3 Describe the themes and hover in `docs/diagrams.md` and add an Added entry to `CHANGELOG.md`; verify: `go test -run TestDocsGen ./src/core`; covers S8

## Validate

- [ ] V1.1 `go test -run TestThemeContrast ./src/core`; covers S2
- [ ] V1.2 `go test -run TestThemeStyle ./src/core`; covers S1,S3,S4
- [ ] V1.3 `go test -run TestHoverMarkup ./src/core`; covers S5
- [ ] V1.4 `go test -run TestRenderHTML ./src/core`; covers S6,S7,S8
- [ ] V1.5 manual: open a regenerated page in the browser pane, press Next twice, hover a node and press Light / dark; the counter holds, the hover dims the rest and the diagram changes theme; covers S6,S7

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan is `sdd/changes/docs-gen-style/`, passed through `qrtx change finish-propose` before code changes.
- C2 Rule 2 (archive in the implementing PR) → apply runs `/sdd-archive docs-gen-style` on the implementing branch before the PR merges.
- C3 Rule 3 (Validate lines are targeted) → V1.1 to V1.4 name one test each by `-run`; no full-suite line.
- C4 Rule 4 (Edit tool, no chaining) and Rule 5 (long tests in the background) → apply edits with Edit or Write and runs each command separately; the tests here are single-package `-run` runs.

## Review

- None: `qrtx change review-packet` has not been read by a second reader with fresh context; the author re-read `src/core/docs_svg.go`, `src/core/docs_motion.go`, `src/core/docs_html.go` and `src/core/wiki/svg.go` and found no conflict between D1 to D6 and the scenarios.
