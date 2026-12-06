```change
name: docs-opens-hardening
status: planning
packages: []
```

## Why

`docs-diagram-drilldown` merged with four cases it did not prove: the wiki link lines were checked against golden text and never against a real wiki store, the overview layouts with nested or more than 12 boxes were not drawn and looked at, two diagrams with the same title get the same wiki anchor so a link may reach the wrong one, and `qrtx docs lint` checks only the form of `opens`, so a typo shows up at `docs gen` and not when the author runs lint. Each can send a reader to the wrong place or let an author ship a dead box.

## User request

"whats next?" listed these as unverified drill-down cases; the user answered "ok plan the 4 steps".

## Acceptance

- A wiki link line written for a box that opens another diagram resolves to that diagram's section in the wiki store `docs gen` publishes to.
- Two diagrams of one page with the same title each get their own wiki link, and a link reaches the diagram it names.
- `qrtx docs lint <file>` inside a `sdd/changes/<slug>/diagrams/` folder reports an `opens` that names no diagram of the repository, with the file, diagram and box, as `docs gen` does.
- An architecture overview of more than 12 boxes, and one of nested namespaces, are drawn within the limits and every box opens a diagram that exists.

## Requirements

- Q1 The wiki link of an `opens` box SHALL be the path of the generated page and the anchor of the target section, as the wiki store lists it.
- Q2 The anchor of a section SHALL be unique on its page: the second diagram with a title SHALL take the suffix the wiki renderer gives a repeated heading.
- Q3 `docs lint` of a file in a `diagrams/` folder SHALL resolve each `opens` against the diagrams of all active changes, and a file outside such a folder SHALL keep checking the form only.
- Q4 An overview SHALL have at most 12 boxes at every level, and every box SHALL open an existing diagram.
- Q5 `docs gen` SHALL keep its output for a repository with no repeated title and no overview.

## Scenarios

- S1 (Q1) WHEN `docs gen` publishes a spec whose box opens another change's diagram to a file wiki store in a temporary directory THEN the link line names a page that exists in the store and an anchor that exists in it.
- S2 (Q2) WHEN a page holds two diagrams both titled "Payments" THEN the first anchor is `#payments`, the second is `#payments-1`, and each link line reaches its own section.
- S3 (Q3) WHEN `docs lint` runs on `sdd/changes/shop/diagrams/a.json` whose box opens `ghost` THEN it exits 1 and prints `a.json: diagram "main": node "gateway" opens "ghost", which does not exist`.
- S4 (Q3) WHEN `docs lint` runs on a spec outside a `diagrams/` folder with the same `opens` THEN it exits 0.
- S5 (Q4) WHEN the architecture has 150 top-level directories THEN the overview of overviews and each overview have at most 12 boxes and every box opens an existing diagram.
- S6 (Q4) WHEN a directory is split into nested namespaces THEN the overview of its overview opens the next one and a click path reaches a package diagram.
- S7 (Q5) WHEN the existing goldens are rendered THEN they are unchanged.

## Decisions

- D1 The wiki check runs against the file wiki store of the tests, the same code `docs gen` publishes through. Rejected: a mock of the wiki because the point is the real path rules.
- D2 `docs lint` resolves targets by loading the repository's active changes, as `docs gen` does, only for a file inside a `diagrams/` folder. This MODIFIES the Non-goals of `docs-diagram-drilldown`, which left lint without targets. Rejected: making every lint resolve, because a spec read from anywhere has no repository.
- D3 Duplicate titles are numbered on the page, not forbidden. Rejected: requiring unique titles because a hand-written spec cannot know the titles of the generated diagrams on the same page.
- D4 Overview shapes are fixed by new tests that read the generated specs, with a browser check done once by hand. Rejected: a screenshot golden because the repository has none.

## Risks

- Lint loads every change and gets slow → it loads only the specs, as `loadAllHandSpecs` does, and the tests time one run.
- The numbering rule differs from the real wiki renderer → S1 checks the anchor against the store's page text, and the Assumptions name the rule.

Deploy: n/a (generated files and a lint check).

Rollback: n/a (nothing persists).

## Observed

- `src/core/docs_links.go` `mdAnchor` makes the anchor from the title alone and `htmlNav.wikiLinks` writes it, so two equal titles give one anchor.
- `src/core/docs_links.go` `lintOpens` checks the form and `ResolveOpens` resolves targets only from `docs_gen.go`.
- `src/core/docs_overview_test.go` covers the overview of a small and a split directory.
- Existing tests and docs the tasks use: `TestHTMLPageUnchangedByAnimation` in `src/core/docs_render_test.go`, `docs/diagrams.md` and `CHANGELOG.md`.
- Names this change adds, not yet in the repository: `TestWikiLinks`, `TestWikiLinkResolves`, `TestDocsLintOpens`, `TestOverviewShapes`.
- The Non-goals of `sdd/changes/archive/2026-12-05-docs-diagram-drilldown/change.sdd.md` name lint resolution, unique titles and the unverified wiki path.

## Assumptions

- The wiki renderer numbers a repeated heading with `-1`, `-2` as GitHub does; S1 and S2 check this against the wiki page of the file store, and a different rule is a change to D3.

## Non-goals

- A diagram of the wiki links themselves.
- Changing how the local page navigates.

## Deferred

- None.

## Tasks

### Phase 1 Links and lint review

- [ ] 1.1 In `src/core/docs_links.go` give a repeated title the numbered anchor; verify: `go test -run TestWikiLinks ./src/core`; covers S2
- [ ] 1.2 In `src/core/docs_links_test.go` publish to a file wiki store and check that every link line resolves; verify: `go test -run TestWikiLinkResolves ./src/core`; covers S1
- [ ] 1.3 In `src/core/cli/docs.go` make `docs lint` of a `diagrams/` file resolve its `opens`; verify: `go test -run TestDocsLintOpens ./src/core/cli`; covers S3,S4

### Phase 2 Overview shapes review

- [ ] 2.1 In `src/core/docs_overview_test.go` add a 150-directory and a nested architecture and assert the box limit and that every `opens` resolves; verify: `go test -run TestOverviewShapes ./src/core`; covers S5,S6
- [ ] 2.2 Update `docs/diagrams.md` and `CHANGELOG.md`; verify: `go test -run TestHTMLPageUnchangedByAnimation ./src/core`; covers S7

## Validate

- [ ] V1.1 `go test -run 'TestWikiLinks|TestWikiLinkResolves|TestOverviewShapes|TestHTMLPageUnchangedByAnimation' ./src/core` covers S1,S2,S5,S6,S7
- [ ] V1.2 `go test -run TestDocsLintOpens ./src/core/cli` covers S3,S4

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-opens-hardening`.
- C2 Rule 2 → the implementing PR archives the change.
- C3 Rule 3 → Validate names the tests of this change, not the suite.
- C4 Rule 4 → the Edit tool for every edit, nothing chained with a test or commit.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the change adds no folder.

## Review

- R1 Q4,S5 150 top-level directories give 13 overview boxes, above the 12 limit → not a conflict because `overviewSpecs` in `src/core/docs_arch.go` recurses with `level+1` and packs the boxes above into a further overview, so S5 proves existing behaviour; if it fails, task 2.1 fixes the recursion.
- R2 D2,Q3 lint of a `diagrams/` file would load every active change on each run → not a conflict because `loadAllHandSpecs` reads specs only, and the Risks name the timing test.
- R3 Q2,M1 the numbering rule is assumed to be the wiki's → S1 and S2 check the anchor against the store page; a different rule changes D3 only.
