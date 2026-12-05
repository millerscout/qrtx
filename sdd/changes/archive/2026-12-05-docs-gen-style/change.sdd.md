```change
name: docs-gen-style
status: complete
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
- Q2 The text and background pairs of both palettes SHALL meet a contrast ratio of 4.5 to 1, and the lit wire, dim wire and glow strokes SHALL meet 3 to 1 against the background of each palette, checked by a test.
- Q3 The animation SHALL use one set of keyframes for both schemes, taking its colours from custom properties, each declared as a literal followed by the same property with `var(--name, literal)`, and SHALL keep the reduced-motion rule.
- Q4 The SVG SHALL stay inside what `wiki.CheckSVG` accepts and SHALL be byte-identical across runs.
- Q5 The local page SHALL define the same palette for its dark and light themes and the inline diagram SHALL take its colours from it, so the Light / dark button recolours page and diagram together.
- Q6 On the local page, hovering or focusing a node SHALL highlight it and the wires that touch it and dim the others, and leaving SHALL restore them, with no effect on the step state.
- Q7 Other diagram kinds and exports SHALL be unchanged.

## Scenarios

- S1 (Q1) WHEN a flow is rendered THEN the SVG has a `<style>` whose `@media (prefers-color-scheme: light)` block recolours the background, title, node card, text, wire, badge, arrow and caption classes, and every recoloured element still has its dark fill or stroke as an attribute.
- S2 (Q2) WHEN the contrast ratio is computed for every text colour against the background it sits on, and for the lit wire, dim wire and glow colours against the background, in the dark and the light palette, THEN each text pair is at least 4.5 and each stroke pair at least 3.
- S3 (Q3) WHEN a flow of n steps is rendered in sequence mode THEN each animated colour is a literal declaration followed by the same property with `var(--name, literal)`, there is one set of keyframes whatever the scheme, and the `prefers-reduced-motion: reduce` rule is present.
- S4 (Q4) WHEN `docs gen` runs twice THEN every SVG is identical, and `wiki.CheckSVG` accepts each of them, including one with the style block and custom properties.
- S5 (Q5) WHEN the local page is rendered THEN its style defines the palette variables for `:root` and for `:root.light`, the inline diagram has no `<style>` of its own, and its classes read those variables.
- S6 (Q6) WHEN the page is rendered THEN each inline wire carries `data-from` and `data-to`, each inline node has `tabindex="0"`, the standalone SVG has neither, and the page holds hover and focus rules and a script that leave the step state alone; and WHEN a reader points at a node in the browser THEN that node, its wires and the nodes at their other ends stay at full opacity and the rest dim, and WHEN the pointer leaves THEN all return to what the step state shows (the behaviour is checked by hand, V1.5).
- S7 (Q6) WHEN the reader has pressed Next twice and then hovers a node, or tabs to it, THEN the step counter, the lit wire and the caption do not change, and the focused node is highlighted as under the pointer (checked by hand, V1.5; the script's code does not write the step state, checked by `TestHoverMarkup`).
- S8 (Q7) WHEN the sequence and use case SVGs with groups, the page golden, and the draw.io and Mermaid outputs are rendered THEN the sequence and use case SVGs equal goldens taken before the change and the draw.io and Mermaid tests still pass.

## Decisions

- D1 Recolour with classes and a `<style>` block, and keep the dark colours as presentation attributes. A CSS rule beats an attribute, so the light block overrides them, and a renderer that ignores the style (a rasteriser or a sanitiser that drops it) still shows the dark picture it shows today. Rejected: `var()` inside presentation attributes, because browsers do not take it there reliably; and two SVG files per diagram, because the wiki page embeds one asset.
- D2 The animated colours (lit wire, dim wire, caption) come from custom properties declared in the style, so one set of keyframes serves both schemes. Rejected: a second set of keyframes inside the light media block, because it doubles the style for a flow of up to 100 steps.
- D3 Only the flow kind changes. The sequence, use case and C4 renderers keep their dark background rectangle, so they stay legible on a light page. Rejected: theming every kind now, because each has its own renderer and goldens, and the dark slab is a correct picture, only not a light one.
- D4 The palettes are fixed constants and a test checks their contrast. Rejected: user-chosen themes, because the group colours already give a free choice and a custom theme could fail contrast silently.
- D7 `legendSVG` output stays byte-identical, because the sequence and use case renderers share it. The light block reaches the legend of a flow through descendant selectors (`.legend rect`, `.legend text`), which the legend's existing class makes possible. Rejected: adding classes inside `legendSVG`, because it would change the sequence and use case bytes that Q7 promises.
- D8 (found in apply by the independent critic) Group and role outlines get a darker light-scheme variant, mapped by the dark colour as an attribute selector (`svg.q-flow [stroke="#f472b6"]`) to a custom property, so the shared `legendSVG` swatches follow the scheme without a class; `TestThemeContrast` holds each light outline at 3 to 1 on the light card. The generated architecture, workflow and scenario views are flow diagrams and so follow the scheme as well. Rejected: leaving the dark palette on the light card, because pale yellow and green outlines measured 1.5 to 1.
- D5 Hover is local page only, driven by `data-from` and `data-to` attributes that the inline diagram adds to wires, a `tabindex="0"` on inline nodes so they can take focus, and a few lines of script. The hover code restores each element to the step state (`cur`, `done`, `hot`), not to a fixed value. The wiki SVG gets no hover, because it must not hold script, and a CSS-only hover in an image does not run. Rejected: hover in the wiki SVG through `:hover` rules, because an SVG shown through `<img>` receives no pointer events.
- D6 No gradients, shadows or filters. Rejected: them, because renderers differ and the bytes would depend on effects that a sanitiser may drop.

## Risks

- A renderer that parses `var()` but cannot resolve it would drop the property rather than use an earlier declaration → each animated colour is written `var(--name, literal)` with the literal as the fallback inside the call, and a literal declaration before it for a parser that drops `var(`, which S3 checks.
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
- Names the tasks use, existing: `src/core/docs_svg.go`, `src/core/docs_motion.go`, `src/core/docs_layout.go`, `src/core/docs_html.go`, `src/core/docs_render_test.go`, `docs/diagrams.md`, `CHANGELOG.md`, `renderFlowSVG`, `legendSVG`, `motionStyle`. Also existing: `src/core/docs_kinds_test.go` (`TestRenderSVGSequence`, `TestRenderSVGUseCase`) and `TestDrawioLeavesOtherRenderers` in `src/core/docs_drawio_test.go`; `legendSVG` is called by the flow, sequence and use case renderers. New, added by this change: `svgTheme`, `themeStyle`, `TestThemeContrast`, `TestThemeStyle`, `TestHoverMarkup`, `TestKindsGolden`, `src/core/testdata/docs/sequence.svg`, `src/core/testdata/docs/usecase.svg`.

## Assumptions

- A browser or wiki that renders an SVG through `<img>` applies `prefers-color-scheme` to it from the operating system or browser setting, which is how a light wiki page gets the light drawing.
- The existing node and wire classes are enough hooks for hover; only `data-from`, `data-to` and the inline `tabindex` are new, and none of them is in the standalone SVG.

## Non-goals

- Theming the sequence, use case and C4 kinds, the draw.io export and the Mermaid block.
- Gradients, shadows and other effects.
- Hover or any script in the wiki SVG.
- A user-defined theme.

## Deferred

- `docs-gen-style-kinds`: light palettes for the sequence, use case and C4 renderers.

## Tasks

### Phase 1 Theme the flow SVG accepted

- [x] 1.0 Before any change, add `TestKindsGolden` in `src/core/docs_kinds_test.go` and save today's sequence and use case SVGs with groups as `src/core/testdata/docs/sequence.svg` and `src/core/testdata/docs/usecase.svg`; verify: `go test -run TestKindsGolden ./src/core`; covers S8
- [x] 1.1 In `src/core/docs_layout.go` add `svgTheme`, the dark and light colour tokens (text, background, card, and the lit, dim and glow strokes), and `themeStyle`, which returns the custom property declarations and the `@media (prefers-color-scheme: light)` block; verify: `go test -run TestThemeContrast ./src/core`; covers S2
- [x] 1.2 In `src/core/docs_svg.go` give the recoloured elements classes, keep their dark attributes, and write `themeStyle` into the standalone SVG, reaching the legend through `.legend rect` and `.legend text` and leaving `legendSVG` unchanged; verify: `go test -run TestThemeStyle ./src/core` and `go test -run TestKindsGolden ./src/core`; covers S1,S4,S8
- [x] 1.3 In `src/core/docs_motion.go` make `motionStyle` read the lit, dim and caption colours from the custom properties, each with a literal fallback, only when its new `themed` argument is set, so the call in `src/core/docs_sequence.go` passes false and keeps its bytes; verify: `go test -run TestMotionBothModes ./src/core`; covers S3
- [x] 1.4 Refresh `src/core/testdata/docs/flow.svg` and `src/core/testdata/docs/flow-motion.svg` and check the other goldens did not move; verify: `go test -run TestRenderSVG ./src/core`; covers S1,S3,S8

### Phase 2 Page theme and hover accepted

- [x] 2.1 In `src/core/docs_html.go` declare the palette variables for `:root` and `:root.light` and read them from the inline diagram, and in `src/core/docs_svg.go` add `data-from` and `data-to` to inline wires and `tabindex="0"` to inline nodes only; verify: `go test -run TestHoverMarkup ./src/core`; covers S5
- [x] 2.2 In `src/core/docs_html.go` add the hover and focus rules and script, kept apart from the step script, add `TestHoverMarkup` to `src/core/docs_render_test.go`, and refresh `src/core/testdata/docs/page.html`; verify: `go test -run TestRenderHTML ./src/core` and `go test -run TestHTMLPageUnchangedByAnimation ./src/core`; covers S6,S7
- [x] 2.3 Describe the themes and hover in `docs/diagrams.md` and add an Added entry to `CHANGELOG.md`; verify: `go test -run TestDocsGen ./src/core`; covers S8

## Validate

- [x] V1.1 `go test -run TestThemeContrast ./src/core`; covers S2
- [x] V1.2 `go test -run TestThemeStyle ./src/core`; covers S1,S4
- [x] V1.3 `go test -run TestMotionBothModes ./src/core`; covers S3
- [x] V1.4 `go test -run TestHoverMarkup ./src/core`; covers S5,S6,S7
- [x] V1.5 `go test -run TestHTMLPageUnchangedByAnimation ./src/core`; covers S6,S7
- [x] V1.6 `go test -run TestKindsGolden ./src/core`; covers S8
- [x] V1.7 `go test -run TestDrawioLeavesOtherRenderers ./src/core`; covers S8
- [x] V1.8 manual: open a regenerated page in the browser pane, press Next twice, hover a node, move the pointer away, press Tab to focus a node, and press Light / dark; the counter, lit wire and caption hold throughout, the hover and the focus dim the rest and restore on leaving, and the diagram changes theme; covers S6,S7

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan is `sdd/changes/docs-gen-style/`, passed through `qrtx change finish-propose` before code changes.
- C2 Rule 2 (archive in the implementing PR) → apply runs `/sdd-archive docs-gen-style` on the implementing branch before the PR merges.
- C3 Rule 3 (Validate lines are targeted) → V1.1 to V1.4 name one test each by `-run`; no full-suite line.
- C4 Rule 4 (Edit tool, no chaining) and Rule 5 (long tests in the background) → apply edits with Edit or Write and runs each command separately; the tests here are single-package `-run` runs.

## Review

- R1 Q7, S8 and D3 against task 1.2: `legendSVG` is shared with the sequence and use case renderers, so adding classes there changes their bytes → fixed: D7 leaves `legendSVG` alone and reaches the legend through `.legend rect` and `.legend text`; task 1.0 saves goldens of both kinds first and `TestKindsGolden` holds them.
- R2 S8 and V1.4 against the named tests: no named test compared the page golden or the other kinds → V1.5 runs `TestHTMLPageUnchangedByAnimation`, V1.6 `TestKindsGolden` and V1.7 `TestDrawioLeavesOtherRenderers`.
- R3 S6 and S7 against V1.3 to V1.5: Go tests can see only the markup and the script's text, not the dimming → S6 and S7 now name what a test sees and what is checked by hand, and V1.8 adds the pointer leaving and Tab focus.
- R4 Q6, S7 and D5: a plain `<g>` cannot take focus → D5, task 2.1 and S6 add `tabindex="0"` on inline nodes only.
- R5 S3, Q3 and the risk line: a `var()` declaration that parses but cannot resolve does not fall back to an earlier declaration → the colour is `var(--name, literal)` with the literal inside the call, plus a literal declaration before it; S3 and Q3 say so.
- R6 Q2 and S2: the lit wire, dim wire and glow are strokes the text test did not cover → Q2 and S2 add a 3 to 1 ratio against the background for them, and task 1.1 defines their light values in `svgTheme`.
- R7 D1, D2 and D5 hints → not a conflict because browsers apply `prefers-color-scheme` and custom properties to an SVG shown through `<img>`, `var()` resolves in keyframes, and `:hover` does not fire inside `<img>`.
- R8 Q4 and S4 hint → not a conflict because `wiki.CheckSVG` allows `<style>` and rejects only `@import`, `image-set(` and `url(` with a non-fragment target, so `@media`, custom properties and `var(--x, #fff)` pass; S4 keeps a test of it.
- R9 inline-only claim hint → not a conflict because `renderFlowSVG` with `inline` set skips `motionStyle`, and wires and nodes carry only classes today; the hover rules must override the opacity attributes and restore to the step state, which D5 now says.
- R10 C1 to C4 → not a conflict because the plan, the archive step, the targeted Validate lines and the single-command edits each follow their rule.
- R11 V1.2 and task 1.3: `TestMotionBothModes` and `TestRenderSVG` were not in Validate → V1.3 runs `TestMotionBothModes`; `TestRenderSVG` stays a task check.
