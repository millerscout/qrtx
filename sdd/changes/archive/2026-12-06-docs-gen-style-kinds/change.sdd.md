```change
name: docs-gen-style-kinds
status: complete
packages: []
```

## Why

`docs-gen-style` (PR #123) gave the flow diagrams a light and a dark palette, a Light / dark button
on the local page and a hover highlight. Sequence, use case and C4 diagrams were left dark and
without hover (`docs/diagrams.md`: "sequence, use case and C4 diagrams stay dark"), so a page that
mixes kinds, or a wiki that shows a flow next to a sequence diagram, changes style from one
diagram to the next and reads badly in a light theme. The approach is the one already shipped:
reuse the `svgTheme` custom properties and the `svg.q-flow` rules, give the three kinds the
classes those rules select, and let the hover script follow a wire's ends. The hover then keys on
`data-from` and `data-to` on any element, so a diagram kind added later by `docs-code-level-drilldown`
or `docs-qrtx-process-flow` gets hover by writing those two attributes.

## User request

"plan docs-gen-style-kinds": give sequence, use case and C4 diagrams the same light and dark theme
as flow diagrams (the wiki SVG follows `prefers-color-scheme`, the local page follows its Light /
dark button) and the same hover highlight.

## Acceptance

- A sequence, a use case and a C4 SVG written for the wiki show a light picture under
  `prefers-color-scheme: light` and the dark picture otherwise, and a renderer that ignores the
  style shows the dark picture it shows today.
- On the local page the Light / dark button recolours sequence, use case and C4 diagrams with the
  page, and pointing at or tabbing to a box, participant, actor, use case or element highlights it
  and the wires that touch it and dims the rest.
- Text outside the C4 boxes stays readable in both schemes, and a C4 box keeps its C4 colour.
- Stepping through a sequence with Next and Previous, the Opens links and pan and zoom work as they do today.

## Requirements

- Q1 The sequence, use case and C4 SVG for the wiki SHALL carry a light palette under `prefers-color-scheme: light` and keep their dark colours as attributes.
- Q2 The inline diagrams of those kinds SHALL take their colours from the page's custom properties, so the Light / dark button recolours them.
- Q3 Hovering or focusing a node of those kinds SHALL highlight the node and the wires that touch it.
- Q4 The features the kinds already have SHALL keep working: stepping, animation, Opens links, groups with their legend, C4 colours.
- Q5 Every theme colour this change gives to text or to a stroke SHALL meet the contrast the flow theme holds (4.5 to 1 for text, 3 to 1 for strokes) in both schemes; the C4 fills with their ink and the decorative lifeline and boundary strokes keep today's colours.
- Q6 The wiki SVG SHALL stay inside what `wiki.CheckSVG` accepts and the same spec SHALL give the same bytes on every run.

## Scenarios

- S1 (Q1) WHEN a sequence, a use case or a C4 spec is rendered for the wiki THEN the file has a `<style>` with the dark properties, the same under `prefers-color-scheme: light`, and the original colour attributes on every element.
- S2 (Q2) WHEN the local page holds a sequence, a use case and a C4 view and the button turns the page light THEN each svg root has class `q-flow` and no `<style>` of its own, so `:root.light` recolours it.
- S3 (Q3) WHEN the pointer or the keyboard focus is on a sequence participant, a use case oval or an actor, or a C4 box THEN that node and the wires that name it in `data-from` and `data-to` are marked, the others dim, and the marks clear when the pointer or focus leaves.
- S4 (Q4) WHEN a sequence is stepped with Next and Previous THEN the current message and the participants it joins are lit as before, and hovering a participant does not change the step.
- S5 (Q4) WHEN a spec has groups, `opens` links or C4 element types THEN the group legend takes the light colours, a box that opens another diagram still takes focus and navigates, and each C4 box and its legend swatch keep their C4 fill.
- S6 (Q5) WHEN each theme token pair the three kinds use for the title, relation and frame labels, legend text and arrows is checked against its background THEN each meets 4.5 to 1 for text and 3 to 1 for strokes in the dark and the light scheme.
- S7 (Q6) WHEN the same sequence, use case and C4 specs are rendered twice and checked with `wiki.CheckSVG` THEN the bytes are equal and the check passes.
- S8 (Q4) WHEN a sequence with up to 100 messages is rendered for the wiki THEN the animation keyframes read their colours from the custom properties and a longer one still plays as flowing dashes.
- S9 (Q3) WHEN a participant sends no message, an actor has no link, or a C4 spec has boundary frames and no relationships THEN hovering that node lights it alone and clears when the pointer leaves, and the SVG still passes `wiki.CheckSVG`.

## Decisions

- D1 Reuse the tokens, `svgStrokes` and `themeRules()` of `src/core/docs_layout.go` and the `svg.q-flow` scope: give the three SVG roots `class="q-flow"` and the elements the classes `bg ti cd nl ns ar bd bt` where their colour is a theme colour. Rejected: a second palette per kind because three palettes would drift and each needs its own contrast test.
- D2 Keep the C4 fills (`c4Person`, `c4System`, `c4Container`, `c4Component`, `c4External`) and their ink in both schemes, and recolour only the page around them: background, title, arrows, labels, frame outline, frame title and group legend. Rejected: lightening the C4 fills because the C4 model's colours mean the element type and each already has a fixed contrast with its ink.
- D3 The hover script follows `data-from` and `data-to` on any element, not only `.wire`: give sequence messages, use case links and relations, and C4 relationships `data-from` and `data-to` in the inline svg only, and select on those attributes. Keep `.wire` for flows. Rejected: adding the class `wire` to use case and C4 lines because the page script reads `s<N>` from every `.wire` class when it steps.
- D4 Pass `themed` true to `motionStyle` for the sequence renderer so its animation colours read the custom properties as the flow's do. Rejected: keeping literals because a light sequence would animate dark-scheme dim and lit colours on a light background.
- D5 C4's legend swatches keep their fill, so the shared `.legend rect` card fill must not reach them: mark the C4 legend entries with their own class and scope the card fill to the group legend. Rejected: overriding the swatch fill inline because the rule then fights the attribute.
- D6 Theme and hover stay inline-only for interaction (`data-from`, `tabindex`) and standalone-only for the `<style>`, exactly as for flows. Rejected: a script in the wiki SVG because `wiki.CheckSVG` refuses scripts.

## Risks

- A theme rule recolours something it should not (a C4 swatch, an activation bar, a person figure's ink) → S5 and S6 check the legend, the boxes and every colour pair; the goldens `sequence.svg`, `usecase.svg` and a new C4 golden show the bytes.
- The hover script marks a node that has no wire (an actor with no link) and dims everything → a node with no wire still lights alone and clears on leave, covered by S3.
- The page's step state and hover share classes → hover uses `hl` and `hov` only and clears first, S4 holds it.
- Existing markup assertions pin today's bytes (counts of `fill="#1e293b"` rects, `class="node"` matches), as `rectRE` did in docs-gen-style → task 1.1 updates those assertions before the goldens are refreshed.
- Other open docs plans (`docs-mermaid-animation`, `docs-qrtx-process-flow`, `docs-code-level-drilldown`) name `src/core/docs_render_test.go`, `src/core/docs_gen.go` and, for the first, `src/core/docs_sequence.go`, and regenerate page goldens → the new tests go in a new file `src/core/docs_kinds_theme_test.go`, and whichever change lands second rebases and regenerates `page.html`, `sequence.svg` and `usecase.svg`.

Deploy: n/a (diagram renderers and the local page: nothing persists and no other process is involved; wiki pages pick up the new SVG at the next `qrtx docs gen`).

Rollback: n/a (revert the commit; regenerate the docs).

## Observed

- `src/core/docs_sequence.go:96-105`: the sequence svg root has no class; `motionStyle(motion, len(spec.Messages), false)` is called only for the wiki file (`!o.inline`); colours are literals (`#0f172a` background, `#cbd5e1` wires, `#475569` lifelines, `#1e293b` heads and bars, `#f1f5f9` and `#e2e8f0` text).
- `src/core/docs_sequence.go:155`: a message is `<g class="wire sN"><path class="base" …>`; there is no `data-from` or `data-to`; participants are `<g class="node n-<id>">` in the inline svg only.
- `src/core/docs_usecase.go:106-160`: no class on the root; links are `<line class="link">`, relations `<g class="relation">`, ovals and actors `<g class="node n-<id>">` inline; the boundary stroke is `#475569` and its title `#94a3b8`; no style element.
- `src/core/docs_c4.go:302-411`: no class on the root; relationships are `<path class="relation">`, labels `<g class="rlabel">` over a `#0f172a` rect, frames `<g class="frame">`, boxes `<g class="node c4box n-<id>">` with the fixed fills of lines 33-37 and `c4LegendSVG` (line 266) writes a swatch whose `fill` is the C4 colour.
- `src/core/docs_layout.go:84-190`: `svgTheme` tokens, `svgStrokes`, `themeRules()` whose selectors start with `svg.q-flow` and which include `.legend rect` and `.legend text`, and `themeStyle()` for the standalone file.
- `src/core/docs_html.go:112-145`: `themeCSS()`, `htmlHoverCSS` and `htmlHoverScript` (the hover script), which marks `.wire` elements and reads `data-from` and `data-to`, and the page script that steps over `.wire` elements by their `s<N>` class (lines 81-86).
- `src/core/docs_html.go:161-194`: `writeKindView` writes the sequence, use case, C4 and flow views through the same page script, so the page-side change is the hover script and the classes.
- `src/core/docs_gen.go:164-174`: the three renderers' standalone output is written as wiki assets.
- `src/core/docs_kinds_test.go:142-146` (`TestKindsGolden`): the `sequence.svg` and `usecase.svg` goldens; there is no C4 golden; `src/core/docs_layout_test.go:229` (`TestThemeContrast`) and `src/core/docs_render_test.go:109` (`TestHoverMarkup`) hold the flow's checks and are the pattern.
- `src/core/testdata/docs/page.html` is the page golden, written by `TestHTMLPageUnchangedByAnimation` (`src/core/docs_render_test.go:171`); `src/core/docs_html.go:125` sets `svg.q-flow .node{outline:none}` and shows focus on `rect` only.
- `docs/diagrams.md:35-36` says sequence, use case and C4 diagrams stay dark; `CHANGELOG.md` has an `## Unreleased` section for the entry.

- `src/core/docs_html.go:~42-43` (page CSS) has `svg .node.hot rect{stroke-width:4}` and `svg .opens:hover rect, svg .opens:hover ellipse`, both without `circle`, so a sequence or use case actor (a `circle` and a `path`) is never marked when stepped and shows no hover when it opens another diagram.
- `sdd/changes/docs-mermaid-animation/change.sdd.md`, `sdd/changes/docs-qrtx-process-flow/change.sdd.md` and `sdd/changes/docs-code-level-drilldown/change.sdd.md` each name `src/core/docs_render_test.go`; the first also names `src/core/docs_sequence.go`.
- `TestKindsTheme`, `TestHoverKinds`, the helper `wireEnds` and the file `src/core/docs_kinds_theme_test.go` do not exist yet (`grep -rn` over `src` finds none); `TestRenderSVGSequence` (`src/core/docs_kinds_test.go:77`), `TestRenderSVGUseCase` (`src/core/docs_kinds_test.go:156`), `TestRenderSVGC4` (`src/core/docs_c4_test.go:121`), `TestRenderSVGC4Boxes` (`src/core/docs_c4_test.go:167`), `TestDocsGenKinds` and `TestRenderHTMLKinds` (`src/core/docs_kinds_test.go:211,251`) do.

## Assumptions

- A light C4 page keeps the C4 colours of its boxes, since the model's colours name the element type.
- The tokens that exist (`bg`, `title`, `card`, `text`, `src`, `wire`, `badge`, `dim`, `lit`, `glow`, `cap`) cover the three kinds; no new token is needed.
- Lifeline and boundary strokes `#475569` already meet 3 to 1 on the light background, so they keep their attribute colour.

## Non-goals

- Changing the layout of any kind, the Mermaid output, or the draw.io file.
- Theming the C4 element fills, or changing their ink: white on `#438dd5` is 3.49 to 1 today and stays.
- Changing the decorative lifeline and boundary strokes `#475569`: 2.36 to 1 on the dark background today, 7.24 to 1 on the light one.
- Lighting a C4 boundary frame on hover: frames are not nodes.
- A new hover behaviour for wires themselves (pointing at a wire).
- Accessible names (`aria-label`) on nodes: they take focus through `tabindex` and keep their text children, as flow nodes do.

## Deferred

None.

## Tasks

### Phase 1 Theme the three kinds accepted

- [x] 1.1 In `src/core/docs_sequence.go`, `src/core/docs_usecase.go` and `src/core/docs_c4.go` put `class="q-flow"` on the root and the theme classes on the elements that carry theme colours, write `themeStyle()` before the motion style for the standalone file only, and pass `themed` true from the sequence renderer, first updating the markup assertions of `TestRenderSVGSequence`, `TestRenderSVGC4` and `TestRenderSVGUseCase` that pin today's classes and colour counts; verify: `go test -run TestRenderSVGSequence ./src/core`, then `go test -run TestRenderSVGC4 ./src/core`; covers S1,S2,S8
- [x] 1.2 In `src/core/docs_c4.go` and `src/core/docs_layout.go` mark the C4 legend entries with a class of their own and scope the `.legend rect` card rule to the group legend, so C4 swatches and boxes keep their fill; verify: `go test -run TestRenderSVGC4Boxes ./src/core`; covers S5
- [x] 1.3 Extend `TestThemeContrast` in `src/core/docs_layout_test.go` to the frame title, relation label and legend colours the three kinds use, and add `TestKindsTheme` in the new file `src/core/docs_kinds_theme_test.go` for S1, S2, S7 and S8; verify: `go test -run TestKindsTheme ./src/core`, then `go test -run TestThemeContrast ./src/core`; covers S1,S2,S6,S7,S8
- [x] 1.4 Add a C4 golden next to the sequence and use case goldens in `TestKindsGolden` (`src/core/docs_kinds_test.go`, whose markup assertions are updated for the new classes), refresh `src/core/testdata/docs/sequence.svg` and `usecase.svg` and add `src/core/testdata/docs/c4.svg` with `UPDATE_GOLDEN=1`, and read the diff for colour, class and sequence keyframe changes only; verify: `go test -run TestKindsGolden ./src/core`; covers S1,S7

### Phase 2 Hover on the local page accepted

- [x] 2.1 In `src/core/docs_sequence.go`, `src/core/docs_usecase.go` and `src/core/docs_c4.go` write `data-from` and `data-to` on messages, links, relations, relationships and C4 relationship labels (`rlabel`), and `tabindex="0"` on nodes, in the inline svg only, through one helper `wireEnds` in `src/core/docs_layout.go` that the flow renderer in `src/core/docs_svg.go` also uses; verify: `go test -run TestHoverKinds ./src/core`; covers S3,S7,S9
- [x] 2.2 In `src/core/docs_html.go` make the hover script and `htmlHoverCSS` select on `[data-from]` as well as `.wire`, scope the dimming to the kinds' wires without touching the step classes, add `ellipse` and `circle` to the focus-visible rule, to `svg .node.hot` and to `svg .opens` so ovals and actors show focus, the current step and the Opens hover, and refresh the page golden `src/core/testdata/docs/page.html` with `UPDATE_GOLDEN=1` (held by `TestHTMLPageUnchangedByAnimation`), reading the diff for hover changes only, and update the hover rule it expects in `TestHoverMarkup` (`src/core/docs_render_test.go`); the person head `circle.head` is left out of those circle rules with `:not(.head)`; verify: `go test -run TestHTMLPageUnchangedByAnimation ./src/core`, then `go test -run TestHoverMarkup ./src/core`, then `go test -run TestRenderHTMLKinds ./src/core`; covers S3,S4,S5
- [x] 2.3 Add `TestHoverKinds` in `src/core/docs_kinds_theme_test.go` for the markup of each kind (ends on every wire and `rlabel`, every node focusable, the focus, step and Opens rules name `rect`, `ellipse` and `circle`, nothing in the wiki file, a participant with no message, an actor with no link and a frames-only C4 spec all render and pass `wiki.CheckSVG`) and the Opens and step script still present; verify: `go test -run TestHoverKinds ./src/core`; covers S3,S4,S5,S9
- [x] 2.4 Update `docs/diagrams.md` (drop "sequence, use case and C4 diagrams stay dark") and `CHANGELOG.md`; verify: `go test -run TestDocsGenKinds ./src/core`; covers S5
- [x] 2.5 Open the generated page from a local server in the Browser pane, hover and Tab a sequence participant, a use case oval and a C4 box, press Light / dark, and press Next on the sequence, then load the written sequence, use case and C4 SVG files themselves from the same server with the pane's colour scheme set to light and to dark; verify: manual: the node and its wires light, the rest dims, the step state is unchanged, the colours follow the page, and each standalone file shows the light picture in the light scheme and the dark one in the dark scheme; covers S1,S2,S3,S4
{: nodiff}

## Validate

- [x] V1.1 `go test -run TestKindsTheme ./src/core` covers S1,S2,S7,S8
- [x] V1.2 `go test -run TestThemeContrast ./src/core` covers S6
- [x] V1.3 `go test -run TestKindsGolden ./src/core` covers S1,S5
- [x] V1.4 `go test -run TestHoverKinds ./src/core` covers S3,S4,S5

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/docs-gen-style-kinds/change.sdd.md`, written before any code and passed through `finish-propose`.
- C2 Rule 2 → the implementing branch runs `/sdd-archive` after `finish-apply` and commits the archive move with the code.
- C3 Rule 3 → V1.1 to V1.4 and every task check use `-run` filters in one package.
- C4 Rule 4 → the apply edits with the Edit tool and runs tests, commits and pushes as separate commands.
- C5 Rule 5 → every check is a short `-run` filter; a wider package run, if one is needed, goes in the background.
- C6 Rule 6 → no new folder is created; the new golden `src/core/testdata/docs/c4.svg` goes into the existing `testdata/docs`.

## Review

- R10 S9, K2 no scenario covered a node with no wire, or a C4 spec of frames only (`negative_scenarios` was 0) → added S9 and tied it to tasks 2.1 and 2.3.
- R11 Q4, S4 the page CSS marks the current step on `rect` only and the Opens hover on `rect` and `ellipse`, so an actor is never marked → task 2.2 widens `svg .node.hot` and `svg .opens` to `circle`.
- R12 task 2.3, Risks the three other open docs plans name `src/core/docs_render_test.go` → the new tests move to `src/core/docs_kinds_theme_test.go` and a Risk names the rebase order.
- R1 docs/generated src/core/cli/docs.go:140 the uncited hint is the CLI line that counts the local pages `docs gen` writes; the pages come from `renderHTMLNav`, which this plan changes through `writeKindView` and the hover script → not a conflict because the count and the message do not depend on the svg bytes.
- R2 D3, `src/core/docs_html.go:81-86` a sequence message is already `class="wire sN"` and the page script reads `s<N>` from every `.wire`; the hover selector adds `[data-from]` and leaves `.wire` alone, so a sequence message matches both, and use case and C4 lines carry only `data-from` and so never reach the stepping code → not a conflict because S4 keeps the step test and task 2.3 checks the script is unchanged.
- R3 D6, `src/core/wiki/svg.go:14-48` `CheckSVG` refuses `<script>`, handlers, `foreignObject`, `set` and `animate`, and accepts a `<style>` (the sequence file already has one) → not a conflict because the plan adds a `<style>` and attributes only; S7 runs the check on all three kinds.
- R4 D2, S6 the frame title, relation label and legend text sit on `bg`, `cap`, `capdim` and `src` colours and the C4 box text keeps its attribute ink on the fixed fill → narrowed Q5 and S6 to the theme tokens: measured, white ink on `#438dd5` is 3.49 to 1 and the lifeline `#475569` on `#0f172a` is 2.36 to 1, both colours that exist today, so the C4 fills and the decorative strokes go in Non-goals and task 1.3 tests only the token pairs.
- R6 D2, S5 the C4 fills stay as they are, so the 3.49 to 1 of the container box in both schemes is a standing property of the C4 palette, not something this change adds → not a conflict because Non-goals names it.
- R7 D1, S5, `src/core/docs_html.go:125` `htmlHoverCSS` sets `svg.q-flow .node{outline:none}` after the `.opens:focus` outline and shows focus only on `rect`, so ovals and actors that gain `q-flow` would show no focus, including ones that open another diagram → task 2.2 adds `ellipse` and `circle` to the focus rule and `TestHoverKinds` checks it.
- R8 task 2.2 a change to `htmlHoverCSS` or `htmlHoverScript` changes every page, so the page golden `src/core/testdata/docs/page.html` (held by `TestHTMLPageUnchangedByAnimation`) changes → task 2.2 names the golden and its test.
- R9 S3, C4 relationship labels `rlabel` sit outside the relation path, so hover would dim the arrow and leave its label → task 2.1 gives `rlabel` the same `data-from` and `data-to`; C4 frames are not nodes and never light, which Non-goals names.
- R5 K2, S3 an actor or element with no wire still lights alone → not a conflict because the script marks the node itself before it looks for wires, as it does for a flow node with no step.
