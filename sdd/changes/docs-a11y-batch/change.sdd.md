```change
name: docs-a11y-batch
status: planning
packages: []
```

## Why

`docs-gen-style-kinds` (merged) left four accessibility and style gaps in the local docs page and the diagram SVGs, each filed as a backlog item: the C4 container box reads at 3.49 to 1 (white on `#438dd5`), inline nodes take focus but have no accessible name, the sequence lifelines and use case boundary read at 2.36 to 1 on the dark background, and a C4 boundary frame that opens a diagram shows no hover. They are small and live in the same renderers, so they are planned as one batch. Four other sessions are changing the same docs area right now, so the plan splits the work by which files the siblings touch: phase 1 uses only files nobody else edits, phase 2 waits until the siblings have merged.

## User request

Plan as one batch the four backlog items `file:sdd-yx7onx` (C4 container box ink contrast: darken the fill or use dark ink, keeping the C4 colour meaning), `file:sdd-bbf44u` (`aria-label` from the node label on diagram nodes in the local page for flow, sequence, use case and C4), `file:sdd-lb4m7v` (sequence lifelines and use case boundary stroke `#475569` on `#0f172a` is 2.36:1; add a theme token for decorative strokes, it is 7.24:1 on light) and `file:sdd-qrvy3k` (a C4 boundary frame with `opens` is a self-closing rect, so `.opens:hover rect` never matches; it needs a rule for the frame itself). `file:sdd-5wphmd` (verify a layout fix) is a check, not a change, and stays out. Planning only; other sessions are changing the docs generator and local page, so overlap is part of the job.

## Acceptance

- The ink of every C4 box type reads at 4.5 to 1 or more on its fill, in the dark and the light scheme; the container box goes from 3.49 to 5.11, and the five C4 fill colours do not change.
- In the local page, a node of a flow, a sequence, a use case and a C4 diagram has an `aria-label` equal to its full label (not the 22-rune cut one), and a node that opens another diagram is still named `Open <title>`.
- The sequence lifelines and the use case boundary read at 3 to 1 or more on the background in the dark scheme (2.36 becomes 3.75) and stay at 7.24 in the light scheme, through one new theme token.
- A C4 boundary frame that has `opens` shows the accent stroke on hover and on keyboard focus; a frame without `opens` does not change.
- The wiki and standalone SVG gain no `aria-label`, `role` or `tabindex`; no wire, group outline or other stroke changes colour.
- Phase 1 changes none of the files the sibling docs changes edit (S11); phase 2 starts only after they merge.

## Requirements

- Q1 The ink of each C4 box type SHALL read at 4.5 to 1 or more on that box's fill, and the five C4 fill colours SHALL stay as they are.
- Q2 Every inline node of a flow, sequence, use case or C4 diagram SHALL carry an accessible name equal to its full label, and a node that opens another diagram SHALL keep the name `Open <title>`.
- Q3 The sequence lifeline and the use case system boundary SHALL take a theme token for decorative strokes that reads at 3 to 1 or more on the background in both schemes.
- Q4 A C4 boundary frame that has `opens` SHALL show the hover and focus stroke, and a frame without `opens` SHALL not.
- Q5 The wiki and standalone SVG, the wires, the group outlines and the other themed strokes SHALL stay as they are.
- Q6 The first phase SHALL edit none of the files that an active sibling change edits, and the phase that does SHALL start after those changes have merged.

## Scenarios

- S1 (Q1) WHEN the five C4 box types (person, system, container, component, external) are drawn THEN each text ink against its fill is at least 4.5 to 1, the container box is `#0f172a` on `#438dd5` (5.11) and the person, system, component and external boxes read 10.12, 5.62, 8.81 and 6.27.
- S2 (Q1) WHEN a C4 diagram is rendered THEN the fills are still `#08427b`, `#1168bd`, `#438dd5`, `#85bbf0` and `#999999` and the legend swatches match them.
- S3 (Q2) WHEN the inline SVG of a flow, a sequence, a use case and a C4 diagram is rendered, with a label longer than 22 runes and one holding `<`, `&` and `"` THEN every node `<g>` has `role="img"` and `aria-label` equal to the full label with the characters escaped (a C4 node's label is its name followed by its type line, e.g. `API [Container: Go]`).
- S4 (Q2) WHEN a node has an `opens` target and the page script runs THEN its `aria-label` is `Open <title of the target>` and its role is `link`, as before.
- S5 (Q5) WHEN the wiki or standalone SVG of the four kinds is rendered THEN no node has `aria-label`, `role` or `tabindex`.
- S6 (Q3) WHEN the theme token `deco` is checked against `bg` THEN it is at least 3 to 1 in the dark scheme (`#64748b`, 3.75) and the light scheme (`#475569`, 7.24), and `TestThemeContrast` lists the pair.
- S7 (Q3) WHEN a sequence and a use case are rendered THEN each lifeline has class `life` and the boundary has class `boundary ucbound` (so the existing count of `class="boundary` in the use case test is kept), the stroke attribute is `#64748b`, the theme style sets their stroke to `var(--q-deco,#64748b)`, and a light page paints them `#475569`.
- S8 (Q4) WHEN a page holds a C4 diagram whose boundary element has `opens` THEN the frame is `<rect class="boundary n-<id>">`, the script marks that rect `opens`, and the page CSS has a rule whose selector matches `rect.opens` on hover and on focus and sets the accent stroke.
- S9 (Q4) WHEN a C4 boundary frame has no `opens` THEN it never gets class `opens`, no hover rule applies to it, and a click on the empty inside of an opening frame still reaches the member box under it.
- S10 (Q5) WHEN the four kinds are rendered before and after phase 1 and phase 2 THEN the only changes are the container ink, the lifeline and boundary stroke, the class additions `life` and `ucbound`, the `deco` variable and its two rules in the theme `<style>` (which also changes `flow.svg` and `flow-motion.svg`), and the inline-only `role` and `aria-label`; the wire, group outline and legend colours are the same.
- S11 (Q6) WHEN phase 1 is complete THEN `git diff --name-only main` lists none of `src/core/docs_html.go`, `docs_svg.go`, `docs_layered.go`, `docs_spec.go`, `docs_arch.go`, `docs_gen.go`, `docs_allgraph.go`, `docs_links.go` or `src/core/testdata/docs/page.html`.

MODIFIES, from the archived `docs-gen-style-kinds`:

- S12 (Q1) MODIFIES docs-gen-style-kinds/D2 WHEN the container box is drawn THEN its ink is dark, where D2 kept white; the fills, which D2 kept, stay.
- S13 (Q3) MODIFIES docs-gen-style-kinds/S1 WHEN a sequence or use case is rendered for the wiki THEN the lifeline and boundary stroke attribute is `#64748b`, where S1 kept every original colour attribute; every other attribute stays.

## Decisions

- D1 The container box takes the dark ink `#0f172a` (5.11 to 1) and keeps the C4 fill `#438dd5`: the `dark` flag of `c4Fill` becomes true for `C4Box`, as it already is for components and external boxes. Rejected: darkening the fill to reach 4.5 with white because the white-on-fill pair that reaches it (about `#2e6db0`, 5.34) is nearly the system blue `#1168bd` (white at 5.62), so a container and a system would read as the same type, and `#438dd5` is the colour of c4model.com. Not asked of the user: both choices keep every scenario except the ink attribute.
- D2 A node name is written by the renderer, in a new helper `nodeName(o svgOpts, label string)` in `docs_layout.go` next to `nodeFocus`, as ` role="img" aria-label="<escaped full label>"` on the node `<g>`, for `inline` only. Rejected: setting it from the page script from `textContent`, because the rendered text is cut at 22 runes (`truncRunes`) and the script lives in `docs_html.go`, which two siblings edit. Rejected: `role="group"` because a group repeats the child text after its name. The `Open …` name from the script overrides it for a node that opens a diagram, so the order is renderer first, script second.
- D3 A theme token `deco` is added to `svgTheme` with dark `#64748b` and light `#475569`, and two rules map the new classes `life` (lifeline) and `ucbound` (use case boundary) to it. Rejected: raising `src` or `wire` because they are text and arrow colours with other contrast duties. Rejected: `#94a3b8` (6.96) because a decorative dashed line at that weight competes with the messages; 3 to 1 is the bar the other strokes hold. The light value is the colour today, so the light picture is unchanged.
- D4 The C4 frame keeps its class `boundary` and gets no `deco` rule; only the new `ucbound` class takes it. Rejected: styling `.boundary` because a C4 frame can carry a group colour stroke, which the rule would overwrite.
- D5 The frame hover is one CSS rule in `docs_html.go`: `svg rect.opens:hover,svg rect.opens:focus{stroke:var(--acc);stroke-width:4}`, written beside the existing `.opens:hover rect` rule. The frame has `fill="none"`, so only its dashed stroke is hit. Rejected: filling the frame transparent so the whole area hovers, because the frame encloses its member boxes and would take their clicks (S9).
- D6 The plan is split by file ownership. Phase 1 (C4 ink, names for sequence, use case and C4, in `docs_c4.go`, `docs_sequence.go`, `docs_usecase.go`, `docs_layout.go`) touches no file a sibling edits. Phase 2 (token, flow names, frame hover) edits `docs_html.go`, `docs_svg.go`, `docs_layered.go` and the `page.html` golden, so it starts after `docs-node-view`, `docs-label-overlap` and `docs-whole-graph-clean` have merged, then rebases and regenerates the golden. Rejected: building on a sibling branch because none is merged and each still moves. Rejected: one phase for all four because it would collide on `docs_html.go` and `page.html`. The token sits in phase 2 only because adding it changes the `page.html` golden (`themeVars` is written into it); its own code is in files nobody else edits.

## Risks

- `nodeFocus` has nine call sites in eight files today: `docs_c4.go`, `docs_sequence.go`, `docs_usecase.go` (two), `docs_nodes.go:175`, `docs_svg.go`, `docs_layered.go` and `docs_allgraph.go:228` (the last two are on main already but `docs_allgraph.go` is edited by `docs-node-view`, so it waits for phase 2) → phase 1 covers the sequence, use case, C4 and `docs_nodes.go` sites, phase 2 the other three, and `TestNodeNameCalls` in phase 2 fails while any site has no `nodeName(` beside it; a site a sibling adds is caught the same way.
- `role="img"` on a focusable group hides its children from assistive tools, so the name must carry the meaning that matters → the name is the full label (plus the type line for C4), the description and `Source` line are named in Non-goals, and a node that opens a diagram becomes `role="link"` with `Open <title>` from the script.
- The phase 2 golden `page.html` conflicts with siblings that also regenerate it → the golden is regenerated with `UPDATE_GOLDEN=1` after the rebase and the diff read; it is never merged by hand.
- A sibling merges after this change starts and moves a line phase 2 edits → each phase 2 task re-reads the live code, and `finish-apply` runs the targeted tests after the rebase.
- The frame hit area is the 3 px dashed stroke, a small target → the focus rule is added with the hover rule so a keyboard reader reaches the frame, and the larger hit area is rejected in D5.

Deploy: n/a (the pages and SVG are regenerated by `qrtx docs gen`; nothing persists and no other process is involved).

Rollback: n/a (revert the commit; the generated pages come back on the next `docs gen`).

## Observed

- `file:sdd-yx7onx`, `-bbf44u`, `-lb4m7v` and `-qrvy3k` read with `qrtx tracker get file:<id>`; each names `docs-gen-style-kinds` as its source. `qrtx change propose-context --change docs-a11y-batch` printed `overlap: (none)` and no `existing_behaviour`; the overlap below was found by reading the sibling worktrees.
- Contrast ratios computed with the WCAG relative-luminance formula: `#ffffff` on `#438dd5` 3.49, `#0f172a` on `#438dd5` 5.11, `#ffffff` on `#1168bd` 5.62, `#ffffff` on `#08427b` 10.12, `#0f172a` on `#85bbf0` 8.81, `#0f172a` on `#999999` 6.27, `#475569` on `#0f172a` 2.36, `#475569` on `#f8fafc` 7.24, `#64748b` on `#0f172a` 3.75, `#64748b` on `#f8fafc` 4.55.
- `src/core/docs_c4.go:67` `c4Fill` returns `c4Container, false` for `C4Box`, so its ink is `#ffffff` (line 382); the C4 boxes carry fill and ink as attributes and no theme rule fills them (`TestKindsThemeC4Legend`), so the ink is the same in both schemes. The container legend swatch is `add(box, "Container", c4Container)` at line 250.
- `src/core/docs_sequence.go:111` writes the lifeline `<line … stroke="#475569" …>` with no class; `src/core/docs_usecase.go:117` writes `<rect class="boundary" … stroke="#475569" …>`. A C4 frame is `<rect class="boundary n-<id>" … stroke="#64748b" …>` (`docs_c4.go:314-323`, group colour when the element has one), so the class `boundary` is shared and cannot carry the token rule.
- `src/core/docs_layout.go:90` `svgTheme` has no decorative-stroke token; `themeVars` is written into the standalone SVG and into the page style (`docs_html.go:146`), so a new token changes the `src/core/testdata/docs/page.html` golden. `TestThemeContrast` (`docs_layout_test.go:232`) checks `wire`, `dim`, `lit`, `glow` against `bg` at 3 to 1.
- `nodeFocus` (`docs_layout.go:204`) is the one place an inline node gets `tabindex`, and it tests `o.inline` of `svgOpts` (the wiki SVG has `inline` false); it is called at `docs_svg.go:333`, `docs_layered.go:470`, `docs_sequence.go:184`, `docs_usecase.go:147` and `160`, and `docs_c4.go:392`. No node has `aria-label` today. The page script at `docs_html.go:127-128` adds class `opens`, `tabindex`, `role="link"` and `aria-label="Open <title>"` to `.n-<id>` for each `data-opens` key.
- `docs_html.go:45` has `svg .opens:hover rect,…{stroke:var(--acc);stroke-width:4}`; it matches descendants of `.opens`, so it never matches an element that is itself the `rect` (the C4 frame). The frame has `n-<id>` only when inline (`docs_c4.go:316`).
- Archived `docs-gen-style-kinds` Q5, D2, S1 and R6: it kept the C4 ink and the decorative stroke colours as they were and named the 3.49 and 2.36 ratios in Non-goals; this change reverses those two.
- Overlap, by files each sibling changed since its merge-base with main (`git -C <worktree> diff --name-only`): `sdd-wholegraph` (branch `docs-node-view`, committed) edits `docs_html.go`, `docs_svg.go`, `docs_arch.go`, `docs_gen.go`, `docs_spec.go`, the new `docs_allgraph.go` and the `page.html` golden; `sdd-wg-fix` (`docs-label-overlap`) edits `docs_layered.go`; `sdd-wg-pr` (`docs-whole-graph-clean`) edits `docs_html.go`, `docs_svg.go`, `docs_layered.go`, `docs_links.go`, `docs_spec.go`, `docs_arch.go`, `docs_gen.go` and the `page.html` golden; `qrtx-backlog-kinds` edits `sdd/issues.jsonl` only. None edits `docs_c4.go`, `docs_sequence.go`, `docs_usecase.go` or `docs_layout.go`. `sdd/changes/docs-page-ux` is still `status: planning` on main, and the three branches show it archived there.
- The markup the tasks write, in the spelling they use: `role="img" aria-label="<html.EscapeString(label)>"` on the node `<g>`; the lifeline `<line>` gains class `life`; the use case `<rect>` becomes `boundary ucbound`; the labels are `p.Label` (sequence participant), `u.Label` (use case) and `a.Label` (actor), and the C4 name is `e.Name + " " + c4Typename(e)`; the theme rule is `rule(".life, svg.q-flow rect.ucbound", "stroke", "deco")`; the hover rule is `svg rect.opens:hover,svg rect.opens:focus{stroke:var(--acc);stroke-width:4}`; the test label is `a<b & "c"`; `fill="#ffffff"` is the container ink attribute today; `dark = true` is the new `c4Fill` result for `C4Box`.
- `themeRules` (`src/core/docs_layout.go:160`) writes the `svg.q-flow` rules from `svgTheme` through a local `rule(sel, prop, name)` helper, and `TestThemeContrast` holds the `stroke` pairs; the existing hover rule is at `src/core/docs_html.go:45` and the tests that pin it are `TestRenderHTMLOpens` and `TestHTMLPageUnchangedByAnimation`.
- Goldens are regenerated with `UPDATE_GOLDEN=1` (the `golden` helper of `src/core/docs_render_test.go`); the changelog check is `scripts/changelog-collect.sh --check`; `git diff --name-only main` lists a phase's files; the new test file names are all inside existing `_test.go` files.
- Names this change adds: the helper `nodeName`, the theme token `deco` with the CSS custom property `--q-deco`, the classes `life` and `ucbound`, and the tests `TestC4InkContrast`, `TestNodeNameKinds`, `TestThemeDeco`, `TestNodeNameFlow`, `TestNodeNameCalls` and `TestFrameOpensHover`.
- Tests that pin what changes: `TestThemeContrast`, `TestKindsTheme` and `TestKindsThemeC4Legend` (`docs_kinds_theme_test.go`), `TestHoverKinds` (`:101`), the C4 tests in `docs_c4_test.go` (box counts at lines 131, 137 and 346), and the goldens `sequence.svg`, `usecase.svg`, `c4.svg`, `flow.svg`, `flow-motion.svg` and `page.html` under `src/core/testdata/docs/`, which contain `#475569`.

## Assumptions

- The three sibling changes merge before phase 2 starts; if they do not, phase 1 ships and phase 2 is filed as the slug named in Deferred.
- A diagram node is the `<g class="node …">` with `tabindex`; the C4 frame, legend and wires are not nodes and get no name (a frame that opens is named by the script, like any opening element).
- The five container-ink, token and name changes alter the golden SVG files; they are regenerated with `UPDATE_GOLDEN=1` after the diff is read.
- The C4 label of a node is its `Name` followed by its type line (`[Container: Go]`), so a reader of assistive tools hears what kind of box it is; the C4 description and the flow `Source` line are not in the name (Non-goals).

## Non-goals

- Verifying the layout fix on the DSS flow diagram (`file:sdd-5wphmd`).
- Contrast of the C4 frame stroke `#64748b` (3.75 dark, 4.55 light, both above 3 already).
- Any change to the wiki and standalone SVG beyond the container ink and the lifeline and boundary attribute.
- Keyboard focus order, a skip link or a text alternative for edges; this change names nodes only.
- A larger hit area for the opening frame (D5).
- Exposing the C4 description and the flow `Source` line to assistive tools (`role="img"` hides them); the name carries the label and, for C4, the type line.

## Deferred

- `docs-a11y-batch-flow`: phase 2 (token, flow names, frame hover) as its own slug, only if the three sibling changes have not merged when phase 1 is applied; phase 1 then ships alone.

## Tasks

### Phase 1 Free files: C4 ink and names on sequence, use case and C4 (accepted when the user accepts the plan)

- [ ] 1.1 In `src/core/docs_c4.go` make `c4Fill` return `dark = true` for `C4Box`, so the container text is `#0f172a`; add `TestC4InkContrast` in `src/core/docs_c4_test.go` that computes the ratio of the ink to the fill of each of the five box types and fails under 4.5, and asserts the five fill constants; verify: `go test ./src/core -run 'TestC4InkContrast|TestKindsThemeC4Legend'`; covers S1,S2,S12
- [ ] 1.2 In `src/core/docs_layout.go` add `nodeName(o svgOpts, label string) string` (empty unless `o.inline`, else ` role="img" aria-label="<html.EscapeString(label)>"`) and call it beside `nodeFocus(o)` on the participant `<g>` in `docs_sequence.go`, the use case oval and actor `<g>` in `docs_usecase.go`, the C4 box `<g>` in `docs_c4.go` and the node card in `src/core/docs_nodes.go`, with the full label (`p.Label`, `u.Label`, `a.Label`, `e.Name + " " + c4Typename(e)`, the card's label); verify: `go test ./src/core -run 'TestNodeNameKinds'`; covers S3,S5
- [ ] 1.3 In `src/core/docs_kinds_theme_test.go` add `TestNodeNameKinds`: each of the three kinds, inline, with a 30-rune label and a label of `a<b & "c"`, has `aria-label` equal to the escaped full label and `role="img"` on every `class="node` group; the non-inline render has no `aria-label`, `role=` or `tabindex` on a node; and the page script string still sets `aria-label` `Open ` for an opening node; verify: `go test ./src/core -run 'TestNodeNameKinds|TestHoverKinds'`; covers S3,S4,S5
- [ ] 1.4 Regenerate `src/core/testdata/docs/c4.svg` with `UPDATE_GOLDEN=1` for the container ink, read the diff (only the ink of container texts changes), and update the C4 counts in `src/core/docs_c4_test.go` if a regex pins `fill="#ffffff"`; verify: `go test ./src/core -run 'TestKindsGolden|TestRenderSVGC4|TestC4InkContrast'`; covers S10
- [ ] 1.5 Check the file list: `git diff --name-only main` holds none of the files named in S11; verify: the output of `git diff --name-only main` names none of the files of S11; covers S11

### Phase 2 Shared files, after `docs-node-view`, `docs-label-overlap` and `docs-whole-graph-clean` merge: token, flow names, frame hover (review)

- [ ] 2.1 Rebase on main, then add `{"deco", "#64748b", "#475569"}` to `svgTheme` in `src/core/docs_layout.go`, add `life` to the lifeline `<line>` in `docs_sequence.go` and `ucbound` to the boundary `<rect>` in `docs_usecase.go` (its class becomes `boundary ucbound`; the pattern in `src/core/docs_kinds_test.go` is widened to `class="boundary` so it still counts one), change both stroke attributes to `#64748b`, add `rule(".life, svg.q-flow rect.ucbound", "stroke", "deco")` to `themeRules`, and add the pair `{"deco","bg"}` to the `stroke` list of `TestThemeContrast`; verify: `go test ./src/core -run 'TestThemeContrast|TestThemeDeco'`; covers S6,S7,S13
- [ ] 2.2 In `src/core/docs_svg.go`, `src/core/docs_layered.go`, `src/core/docs_allgraph.go` and any other non-test file where `nodeFocus(o)` is called after the rebase, add `nodeName(o, label)` with the full node label; add `TestNodeNameFlow` that renders a flow with a 30-rune label inline and checks the name, and a check that the count of `nodeFocus(` calls equals the count of `nodeName(` calls in non-test files; verify: `go test ./src/core -run 'TestNodeNameFlow|TestNodeNameCalls'`; covers S3,S5
- [ ] 2.3 In `src/core/docs_html.go` add `svg rect.opens:hover,svg rect.opens:focus{stroke:var(--acc);stroke-width:4}` after line 45's rule, and add `TestFrameOpensHover` in `src/core/docs_links_test.go`: a page with a C4 boundary element that has `opens` has the frame `<rect class="boundary n-<id>"`, the CSS has the `rect.opens:hover` and `rect.opens:focus` selectors, and a frame without `opens` is unchanged; verify: `go test ./src/core -run 'TestFrameOpensHover|TestRenderHTMLOpens'`; covers S8,S9
- [ ] 2.4 Regenerate `sequence.svg`, `usecase.svg`, `flow.svg`, `flow-motion.svg` and `page.html` with `UPDATE_GOLDEN=1`, read each diff (token, `life`, `ucbound`, names, one CSS rule only) and add a before and after check that the wire, group outline and legend colours are the same; verify: `go test ./src/core -run 'TestKindsGolden|TestRenderSVG$|TestHTMLPageUnchangedByAnimation|TestRenderHTML|TestThemeStyle'`; covers S10
- [ ] 2.5 Add `changelog.d/docs-a11y-batch.md` (one line per item) and one sentence in `docs/diagrams.md` that the local page names every node by its label; verify: `scripts/changelog-collect.sh --check`; covers S3

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestC4InkContrast|TestKindsThemeC4Legend|TestNodeNameKinds|TestHoverKinds'` covers S1,S2,S3,S4,S5,S12
- [ ] V1.2 the output of `git diff --name-only main` names none of the files of S11, run before phase 2 starts covers S11
- [ ] V2.1 `go test ./src/core -run 'TestThemeContrast|TestThemeDeco|TestNodeNameFlow|TestNodeNameCalls'` covers S3,S6,S7,S13
- [ ] V2.2 `go test ./src/core -run 'TestFrameOpensHover|TestRenderHTMLOpens|TestKindsGolden|TestHTMLPageUnchangedByAnimation'` covers S8,S9,S10
- [ ] V2.3 manual: `qrtx docs gen` on a repository with a C4 container diagram whose boundary opens another diagram, open the page in the browser pane in both themes, tab to the frame, and check the container text, the lifelines and the frame stroke covers S1,S7,S8

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/docs-a11y-batch/change.sdd.md`, written with `/sdd-propose` and passed through `qrtx change finish-propose`; code follows through `/sdd-apply`.
- C2 Rule 2 → plan, code and archive go in one PR; the plan is a local commit that is not pushed until the code is ready (task list ends with the archive on the same branch; phase 2 follows the sibling merges on the same branch, or the Deferred slug carries it in its own PR).
- C3 Rule 3 → every task and Validate line names a targeted `go test -run <names>` or a `git diff | grep` check, never the whole suite.
- C4 Rule 4 → edits go through the Edit tool, and a test, commit or push is never chained to an edit in one command (tasks 1.4 and 2.4 read the golden diff between the regenerate and the test).
- C5 Rule 5 → every verify line is a targeted `go test -run` that runs in seconds; no long suite is planned, and if a full `go test ./src/core` is run at finish-apply it goes in the background.
- C6 Rule 6 → no new folder; the files added are `changelog.d/docs-a11y-batch.md` and tests inside existing test files.
- C7 Rule 7 → one go-ahead covers this change from plan to PR; the phase 2 wait for the sibling merges is a sequencing note, not a second go-ahead, and the user is asked once, at the plan.

## Review

- R1 K1, task 2.2 `nodeFocus` is also called at `docs_nodes.go:175` and `docs_allgraph.go:228`, both already on main, and the plan listed only the renderers it knew → K1 now lists all nine sites; task 1.2 covers `docs_nodes.go` (no sibling edits it), task 2.2 covers `docs_allgraph.go` (edited by `docs-node-view`), and `TestNodeNameCalls` fails while any site lacks a name.
- R2 K2, M4, A2 `role="img"` hides the C4 type line, description and flow source, but the name held only the label → the C4 name is the name plus the type line (M4, S3, task 1.2); the description and `Source` line stay out and are named in Non-goals.
- R3 S7, task 2.1 `docs_kinds_test.go:167` counts `class="boundary"` and the plan replaced the class → the use case rect is `boundary ucbound`, and task 2.1 widens the test pattern to `class="boundary`.
- R4 S10, A5, Q5 "the only changed attributes" ignored the new classes and the theme `<style>` change in every standalone SVG → S10 reworded to list them.
- R5 tasks 1.4, 2.4, V2.2 `TestDocsGolden`, `TestRenderC4` and `TestC4` match no test → replaced with `TestKindsGolden`, `TestRenderSVGC4`, `TestRenderSVG$`, `TestHTMLPageUnchangedByAnimation`; `TestThemeDeco`, `TestFrameOpensHover`, `TestNodeNameKinds`, `TestNodeNameFlow`, `TestNodeNameCalls` and `TestC4InkContrast` are new.
- R6 hint C4 frame `n-<id>` and `opens` → not a conflict because `docs_c4.go:313-318` writes `<rect class="boundary n-<id>">` only when inline, the frame element has no box, and the script's `opens` lands on the rect.
- R7 hint `role="img"` against the script's `role="link"` → not a conflict because `docs_html.go:128` sets both after the render, so the script wins (S4, D2).
- R8 hint ink change against the C4 person head and legend → not a conflict because only the `C4Box` branch of `c4Fill` changes; the head uses the person ink (white) and the legend swatches use the fill constants.
- R9 hint phase 1 against the `page.html` golden → not a conflict because `page.html` embeds only the flow SVG, which phase 1 does not touch (S11).
