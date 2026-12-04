```change
name: docs-gen-animated
status: complete
packages: []
issues: []
```

## Why

The flow diagrams that `qrtx docs gen` writes are still pictures. An animated flow shows direction and order at a glance, and the user wants an eye-catching animated SVG in the wiki itself, not only on a local page. Research found that CSS animation runs when an SVG is shown through `<img>` (which is how the wiki pages embed it), as long as the keyframes and a reduced-motion rule are inside the SVG file. The wiki's SVG safety check refuses SMIL elements and scripts but not CSS, so no safety rule has to change.

## User request

{: id="user-request"}
docs-gen-animated: animated SVG flows (CSS keyframes) in wiki assets. The user asked for "an animated svg" that is "sexy" and "eye opening", said research or external tools are fine, and chose both looks "depending on the scenario": sequential playback and continuous flowing dashes.

Decided with the user: both motion modes exist; the plan picks which one a flow gets by its view.

## Acceptance

- Every flow SVG that `qrtx docs gen` writes to the wiki is animated with CSS inside the file, and still passes the SVG safety check unchanged.
- Flows of the BDD and workflow views play in sequence: each step lights up in order, a glow travels along its arrow, and the loop repeats.
- Flows of the architecture view show continuous flowing dashes on every arrow.
- A flow can choose its mode with `motion` in its spec, and an unknown value is reported by `docs lint`.
- With `prefers-reduced-motion`, nothing moves and every step stays visible; text is never hidden by the animation.
- Output stays byte-identical between runs, and the local HTML page behaves as before.

## Requirements

- Q1 The wiki SVG of a flow SHALL be animated with CSS in a `<style>` inside the file, SHALL use no SMIL element and no script, and SHALL pass `CheckSVG` unchanged.
- Q2 Each flow SHALL have a motion mode, `sequence` or `flow`, defaulting to `sequence` for the BDD and workflow views and to `flow` for the architecture view, overridable by `motion` in the spec, and an unknown `motion` SHALL be a lint problem naming the flow and the value; the spec parser SHALL accept the `motion` field.
- Q3 The SVG SHALL carry a `prefers-reduced-motion: reduce` rule that turns every animation off and leaves every step visible.
- Q4 The animation SHALL NOT hide text: node labels and step captions stay visible at every moment, and dimming stays above a minimum opacity.
- Q5 The output SHALL be byte-identical between runs, with timings computed from the step count and index by integer arithmetic.
- Q6 The animation SHALL be bounded: a loop SHALL last at most 12 seconds for any number of steps, because the step time is derived from the step count.
- Q7 The animation SHALL be emitted only for the wiki SVG, not the inline SVGs of the local page, and the local HTML page, the Markdown and the Mermaid output SHALL be unchanged by this change.

## Scenarios

- S1 (Q1) WHEN a flow SVG is generated THEN it contains a `<style>` with `@keyframes`, contains no `<animate>`, `<set>` or `<script>`, and `CheckSVG` accepts it.
- S2 (Q2) WHEN the architecture, BDD and workflow views are generated THEN the architecture SVGs use the `flow` mode and the BDD and workflow SVGs use the `sequence` mode.
- S3 (Q2) WHEN a spec flow sets `motion` to `flow` THEN that flow uses `flow` in any view and `docs lint` accepts the spec.
- S10 (Q2) WHEN a spec file sets `motion` to `spin` THEN `docs lint` exits 1 with a message naming the flow and `spin`, not a generic unknown-field error.
- S4 (Q3) WHEN the SVG is read THEN it has a `prefers-reduced-motion: reduce` rule that sets `animation: none` on every animated element.
- S5 (Q4) WHEN the SVG is read THEN every node label and step caption is present as text, and neither its CSS nor its `opacity` attributes have `display: none`, `visibility: hidden` or an opacity below 0.35.
- S6 (Q5) WHEN `docs gen` runs twice with no source change THEN every SVG is byte-identical, and a golden file exists for each mode.
- S7 (Q6) WHEN a flow has 1, 6, 30, 100, 101 or 2000 steps THEN every `animation-duration` in its CSS is at most 12 seconds and no animation has a delay.
- S8 (Q7) WHEN the local HTML page is generated THEN its inline SVGs contain no `@keyframes` and the page is byte-identical to a golden taken before this change.
- S9 (Q1) WHEN `PublishDocs` writes the animated SVGs THEN the wiki accepts every one.

## Decisions

- D1 The animation is CSS keyframes inside the SVG's own `<style>`. Rejected: SMIL `<animate>`, because `CheckSVG` refuses it and loosening a security check for looks is not worth it; and script, for the same reason.
- D2 The mode is chosen by view, with an optional `motion` override in the spec. Rejected: choosing by step count, because one view would then mix looks; and running both modes on one flow, because it is visual noise.
- D3 The travelling glow is a second path over each arrow with `pathLength="100"`, a short dash and an animated `stroke-dashoffset`. The glow path does not copy the arrowhead marker. Rejected: `offset-path` motion, because support on SVG elements inside an image is uneven.
- D4 Sequence mode gives each step a delay of its index times a fixed step time and a shared loop that adds a pause; flow mode gives every arrow the same dash speed. Rejected: random or time-based offsets, because output must be byte-identical.
- D5 Dimming uses opacity no lower than 0.35, unused nodes keep their 0.35 and are not animated, and no SVG filter is used. Rejected: a blur filter, because it costs rendering time and adds a reference the safety check has to read.
- D6 The static drawing stays the base, so a viewer with no CSS animation shows the picture as it is today. Rejected: starting from a hidden state, because text would vanish where animation is unsupported.
- D7 The local HTML page keeps its own tabs and controls. Rejected: reusing the animation there, because the inline SVGs are driven by its script.
- D8 `renderFlowSVG` emits the animation only when the inline option is off, so the page output is untouched; the page has its own rules for captions and wires that the animation would collide with. Rejected: one renderer path for both, because the page would change.
- D9 Sequence mode uses percentage keyframes inside one loop with no delays; the step time is the smaller of 1.2 seconds and 10 seconds divided by the step count, plus a 1 second pause, computed in centiseconds. A flow of more than 100 steps plays as flowing dashes instead, because a shorter step time cannot keep the loop under 12 seconds and the file grows with every step. Rejected: a per-step delay, because delay plus duration passes the 12 second bound.
- D10 `DocFlow` gains `Motion string` with the JSON key `motion` and `omitempty`, so existing specs marshal as before, and `LintSpec` reports `flow "<id>" has motion "<value>"; use sequence or flow`. Rejected: validating only at render time, because `docs lint` must name the flow.

## Risks

- A viewer ignores CSS inside an image-embedded SVG and shows a still picture → the base drawing is complete without animation (D6).
- The animation makes the page heavy or distracting → bounded loop (Q6), reduced-motion rule (Q3) and a calm default speed.
- The SVG files grow and the golden files change → the golden files are updated in this change and each step adds a fixed amount of CSS.

Deploy: n/a (output files only; an older qrtx rewrites them without animation).

Rollback: n/a (`git revert` restores the static SVG; the wiki assets are regenerated by `docs gen`).

## Observed

`docs_svg.go` `renderFlowSVG` writes each flow as a static SVG: a `wire` group per step (a curved path with `marker-end` and a numbered circle), a `node` group per node and a `cap` text line per step; only the inline variant adds a per-step class `s<n>`. `wiki/svg.go` `CheckSVG` refuses `script`, `foreignObject`, `set`, `animate`, `animateTransform` and `animateMotion` elements, `on*` attributes, a non-fragment `href`, and CSS `@import`, `image-set(` and a non-fragment `url(`; it has no rule against `<style>` or `@keyframes`. `docs_spec.go` holds `DocFlow`, `LintSpec` and `ParseSpec`, which rejects an unknown JSON field before `LintSpec` runs; `docs lint` in `cli/docs.go` prints each lint problem and exits 1, and `cli/docs_test.go` tests it. The unused-node dimming is an `opacity` attribute of 0.35 in `renderFlowSVG`. `docs_gen.go` `addView` writes each flow's SVG asset for its view. `docs_html.go` `RenderHTML` is the local page. `docs_render_test.go` holds the render tests and `testdata/docs/flow.svg` is the golden file of a flow. `go test ./... -run Render` is the narrow check for them.

## Assumptions

- Viewers that show the wiki page load the SVG through `<img>`, where CSS animation runs and script does not.
- The existing colour palette and layout of the flow SVG stay as they are.

## Non-goals

- Animating the Mermaid or Markdown output.
- Changing `CheckSVG`.
- Controls (play, pause) in the wiki SVG, which has no script.

## Deferred

- None.

## Tasks

### Phase 1 Animated renderer accepted

- [x] 1.1 In `docs_spec.go` add the optional `motion` field to `DocFlow` so `ParseSpec` accepts it, and a lint problem for an unknown value; verify: `go test . -run Spec`; covers S3,S10
- [x] 1.2 Add `docs_motion.go` with the style generator and in `docs_svg.go` add the animation style block with keyframes, the glow path, the `sequence` and `flow` modes and the reduced-motion rule, computed with integer arithmetic and left out of the inline variant; the glow path has no marker; verify: `go test . -run Render`; covers S1,S4,S5,S7,S8
- [x] 1.3 In `docs_gen.go` set the default mode per view; verify: `go test . -run Docs`; covers S2,S9
- [x] 1.4 Update `testdata/docs/flow.svg`, add the golden `testdata/docs/flow-motion.svg` for the other mode and the golden `testdata/docs/page.html` of the page output taken before the change, and add the cases in `docs_render_test.go` and a `docs lint` case in `cli/docs_test.go`; verify: `go test . -run Render`; covers S1,S4,S5,S6,S7,S8
- [x] 1.5 Add the Unreleased entry to `CHANGELOG.md`; verify: manual: the entry names the two modes and `prefers-reduced-motion`; covers S2

## Validate

- [x] V1.1 `go test . -run Render` covers S1,S4,S5,S6,S7,S8
- [x] V1.2 `go test . -run Docs` covers S2,S9
- [x] V1.3 `go test . -run Spec` covers S3,S10

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `docs-gen-animated`, planned before any code.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 1.5 and V1.3.

## Review

- R1 A6,Q7,S8,D7 the page calls the same renderer, so the animation could leak into the inline SVGs and collide with its own rules → D8 emits animation only when not inline, S8 compares to a golden taken before the change.
- R2 S5,Q4,D5 the 0.35 dimming is an XML attribute, not CSS, and keyframes could override it → S5 checks attributes and CSS, D5 keeps unused nodes at 0.35 and unanimated.
- R3 S7,Q6,D4,K3 delay plus duration passes 12 seconds and no step cap exists → D9 uses percentage keyframes in one loop with no delay and derives the step time from the step count; S7 tests 1, 6 and 30 steps; the risk no longer cites a step limit.
- R4 D3,Q1 not a conflict because `pathLength` does not move the marker and `CheckSVG` does not read it; the glow path must not copy the marker → D3 says so.
- R5 A4,Q2,S3 `ParseSpec` rejects the unknown field `motion` before lint runs → D10 adds the field and the lint rule, Q2 says the parser accepts it, S10 and task 1.1 cover it.
- R6 S5,docs_spec.go omitempty → not a conflict because that tag is on `DocStep.Label` and S5 checks SVG text, which always has labels and captions.
- R7 cli/docs.go the local page count message is unaffected → not a conflict because it counts the local HTML only.
- R8 C1,C2  → not a conflict because Rules 1 and 2 are the only rules and both are met.
- R9 Q6,S7,D9 critic: the step time floors at 1 centisecond, so a flow of 1001 or more steps passes 12 seconds → D9 plays a flow of more than 100 steps as flowing dashes and S7 tests 101 and 2000 steps.
