```change
name: docs-drilldown-up-button
status: complete
packages: []
```

## Why

A reader who lands on a drilled-down diagram from a link or the address bar has no trail, so `← Back` is disabled and the only way to the diagram that opens this one is to find it by hand. An `↑ Up` button next to Back goes one level up the drill-down, whatever way the reader arrived. The page computes the parent of each view once on load from the `data-opens` maps already in the page, so no generator output other than the template changes.

## User request

Add an "Up" button at the top of the generated local diagram pages (`docs/generated/*.html`, written by `qrtx docs gen`, template in `src/core/docs_html.go`) so a reader can go from a diagram to the diagram that opens it, even without a trail. Optionally bind Alt+ArrowUp.

## Acceptance

- A page with drill-down shows `↑ Up` beside `← Back`, enabled when the current view has a parent, disabled at the top.
- Pressing Up on a view opened from the address hash goes to the diagram that opens it; repeated presses reach the top; Back then returns through the Up steps.
- A page with no `data-opens` keeps its crumbs bar hidden and gains no visible change.
- SVG assets and wiki markdown are unchanged.

## Requirements

- Q1 The page SHALL carry an `#up` button in the crumbs bar, shown only when the bar is (the page has a `data-opens`).
- Q2 The parent of a view SHALL be the first view in document order whose same-page `data-opens` value is that view; `.html#` targets are skipped; a view is never its own parent.
- Q3 A view that is not the first view of its spec (ids `v-<spec>-<flow>`) and has no parent of its own SHALL take the parent of its spec's first view.
- Q4 `#up` SHALL be disabled when the current view has no parent, and enabled otherwise, after every landing (tab, Up, Back, hash change, load).
- Q5 Up SHALL behave as Back when the previous crumb is the parent, and otherwise open the parent as a box would (push a crumb, save the current view's zoom).
- Q6 Alt+ArrowUp SHALL do what Up does.
- Q7 A page with no opens SHALL render as before (bar hidden, no `data-opens`).

## Scenarios

- S1 (Q1) WHEN a page has opens THEN its HTML holds `id="up"` and the parent-map script.
- S2 (Q2) WHEN view B is opened by boxes of views A and C, A first in the document THEN the parent of B is A.
- S3 (Q3) WHEN view `v-s-g` is the second flow of spec `s` and `v-s-f` (first) is opened from A THEN Up from `v-s-g` goes to A.
- S4 (Q4) WHEN the reader lands on the top view THEN Up is disabled.
- S5 (Q5) WHEN the trail is A, B and B's parent is A THEN Up pops B like Back; WHEN the trail is only B THEN Up pushes A and Back returns to B.
- S6 (Q7) WHEN a page has no opens THEN it holds no `data-opens` and its bar stays hidden.
- S8 (Q6) WHEN the reader presses Alt+ArrowUp on a view with a parent THEN the page behaves as after pressing Up; on a view without one nothing happens.
- S7 (Q2) WHEN a box opens `other.html#v-x-y` THEN it makes no parent entry.

## Decisions

- D1 The parent map is built in the page script from `.view[data-opens]`, once on load. Rejected: writing a `data-parent` attribute in Go because the page already holds all the data and the generated output would grow on every view.
- D2 Up reuses `back()` and `go()` so zoom and trail handling stay in one place. Rejected: a separate navigation path because the two would drift.

## Risks

- A cycle in the opens graph (A opens B, B opens A) → Up moves one step per press and never loops by itself; a view is never its own parent.
- The page template is shared by every generated page → the existing golden and HTML tests cover the output; a page without opens gets the same hidden bar.

Deploy: n/a (a generated page template; regenerate with `qrtx docs gen`)

Rollback: n/a (revert the commit; nothing persists)

## Observed

- `src/core/docs_html.go` holds the template: `<nav class="crumbs" id="crumbs" ... hidden>` with `#back` and `#trail`, `trail()`, `land()`, `go()`, `back()`, and the `data-opens` loop that marks boxes.
- `src/core/docs_links_test.go` `TestRenderHTMLOpens` checks the crumbs bar and script strings, and that a page with no opens holds no `data-opens`.

## Assumptions

- Spec and flow ids hold no hyphen, so `id.split('-')[1]` is the spec id.

## Non-goals

- Cross-page Up (a view whose parent is on another page).
- Changes to SVG assets or wiki markdown.

## Tasks

- [x] 1.1 Add the `#up` button, the parent map, `up()` and the Alt+ArrowUp binding to `src/core/docs_html.go`.
- [x] 1.2 Extend `TestRenderHTMLOpens` in `src/core/docs_links_test.go` (covers S1,S6).
- [x] 1.3 Mention Up in `docs/diagrams.md` and add `changelog.d/docs-drilldown-up-button.md`.

## Validate

- [x] V1.1 go test ./src/core -run 'TestRenderHTMLOpens|TestDocsGenOpensSVGPlain' covers S1,S6
- [x] V1.2 manual: open a deep view of a generated architecture page by hash in the browser, press Up to the top, then Back covers S2,S3,S4,S5,S7,S8

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan precedes the code.
- C2 Rule 2 (plan, code, archive in one PR) → the branch carries the plan, the code and the archive.
- C3 Rule 3 (Validate lines are targeted) → V1.1 uses a `-run` filter.
- C4 Rule 4 (Edit tool, no chained edit and test) → edits use the Edit tool and tests run as their own command.

## Review

- None: small template change; checked the plan against `src/core/docs_html.go` and `TestRenderHTMLOpens`.
