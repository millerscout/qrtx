```change
name: docs-opens-hardening
status: complete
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
- Q2 The anchor of a section SHALL be unique on its page: the second diagram with a title SHALL take the suffix that GitHub-style markdown gives a repeated heading, counted over every heading of the page.
- Q3 `docs lint` of a file in a `diagrams/` folder SHALL find the repository root from the file path and resolve each `opens` against the diagrams of all active changes, ignoring a sibling file that does not load, and a file outside such a folder SHALL keep checking the form only.
- Q4 An overview SHALL have at most 12 boxes at every level, every box SHALL open an existing diagram, and the name of every slice of a split directory SHALL satisfy the form `opens` and the wiki path rules accept, however many slices there are.
- Q5 `docs gen` SHALL keep its output for a repository with no repeated title and no overview.

## Scenarios

- S1 (Q1) WHEN `docs gen` publishes a spec whose box opens another change's diagram to a file wiki store in a temporary directory THEN the link line names a page that exists in the store and an anchor that exists in it.
- S2 (Q2) WHEN a page holds two diagrams both titled "Payments" THEN the first anchor is `#payments`, the second is `#payments-1`, and each link line reaches its own section.
- S3 (Q3) WHEN `docs lint` runs on `sdd/changes/shop/diagrams/a.json` whose box opens `ghost` THEN it exits 1 and prints the path as given on the command line, then `diagram "main": node "gateway" opens "ghost", which does not exist`.
- S8 (Q3) WHEN `docs lint` runs on a `diagrams/` file next to a sibling that does not parse THEN the sibling's error is not reported and the file's own `opens` are still resolved against the other diagrams.
- S9 (Q4) WHEN one directory holds 120 packages THEN every slice name, including the tenth and later, passes the `opens` form and the wiki path rules, and each slice's box opens its diagram.
- S4 (Q3) WHEN `docs lint` runs on a spec outside a `diagrams/` folder with the same `opens` THEN it exits 0.
- S5 (Q4) WHEN the architecture has 150 top-level directories THEN the overview of overviews and each overview have at most 12 boxes and every box opens an existing diagram.
- S6 (Q4) WHEN a directory is split into nested namespaces THEN the overview of its overview opens the next one and a click path reaches a package diagram.
- S7 (Q5) WHEN the existing goldens are rendered THEN they are unchanged.

## Decisions

- D1 The wiki check runs against the file wiki store of the tests (`src/core/wiki/fs`), the same path rules `docs gen` publishes through, and extends `TestDocsGenOpensWikiLinks`, which today compares the link lines only as strings. Rejected: a mock of the wiki because the point is the real path rules. The anchor rule itself cannot be checked against the repository, since the store keeps raw markdown and has no heading renderer; S1 and S2 prove the rule this change writes, and the wiki host's renderer stays an assumption.
- D2 `docs lint` resolves targets for a file inside a folder named `diagrams/`, which is what `IsHandSpecPath` accepts, by walking up from the file to the directory that holds `sdd/changes`, and by loading the specs of the active changes leniently, so a broken sibling is skipped and not reported. This MODIFIES the Non-goals of `docs-diagram-drilldown`, which left lint without targets. Rejected: making every lint resolve, because a spec read from anywhere has no repository.
- D3 Duplicate titles are numbered on the page by a counter kept where the targets are built in `docs_gen.go`, and stored in `navTarget`; not forbidden. Rejected: requiring unique titles because a hand-written spec cannot know the titles of the generated diagrams on the same page.
- D5 The slice names of a split directory are built from a counter that always yields a valid id (`part10` after `part9`), not from a rune, because `string(rune('1'+i))` in `src/core/docs_arch.go` gives `:` for the tenth slice and the id then fails the `opens` form and the wiki segment rule. Rejected: limiting a directory to nine slices because a directory of 109 packages is legitimate.
- D4 Overview shapes are fixed by new tests that read the generated specs, with a browser check done once by hand. Rejected: a screenshot golden because the repository has none.

## Risks

- Lint loads every change and gets slow → it loads only the specs, and the tests time one run.
- Slice ids change for an existing large repository, so wiki pages that held old slice ids move → only the tenth slice onward was invalid; ids for slices 1 to 9 stay as they are, and the test of S9 asserts that.
- This change and `docs-code-level-drilldown` both edit `docs_gen.go`, `docs/diagrams.md` and `CHANGELOG.md` → this change is built first, so its goldens stay unchanged (S7) and the other regenerates its own.
- The numbering rule differs from the real wiki renderer → S1 checks the anchor against the store's page text, and the Assumptions name the rule.

Deploy: n/a (generated files and a lint check).

Rollback: n/a (nothing persists).

## Observed

- `src/core/docs_links.go` `mdAnchor` makes the anchor from the title alone and `htmlNav.wikiLinks` writes it, so two equal titles give one anchor.
- `src/core/docs_links.go` `lintOpens` checks the form and `ResolveOpens` resolves targets only from `docs_gen.go`.
- `TestDocsGenOverviewShapes` in `src/core/docs_overview_test.go` already covers overviews of overviews, slicing and a 20-namespace overview, with the `ov__top` box limit; only the 150-directory and 120-package cases are new.
- `src/core/docs_arch.go` names the slices of a split directory with `string(rune('1'+i))`, which is `:` from the tenth slice, so the id fails `opensRE` in `src/core/docs_links.go` and `segmentRE` in `src/core/wiki/wiki.go`.
- `IsHandSpecPath` in `src/core/docs_handspec.go` accepts any `.json` whose parent folder is named `diagrams`; `runDocsLint` in `src/core/cli/docs.go` prints the path as given, and `TestDocsLintCLIHandSpec` expects it; `loadAllHandSpecs` in `src/core/docs_links.go` fails a named slug when one sibling does not load.
- `TestDocsGenOpensWikiLinks` in `src/core/docs_links_test.go` checks the link lines of `out.Pages` as strings; `src/core/wiki/fs/fs.go` stores raw markdown and has no anchor logic, so the numbering rule cannot be checked against it.
- Existing tests and docs the tasks use: `TestHTMLPageUnchangedByAnimation` in `src/core/docs_render_test.go`, `docs/diagrams.md` and `CHANGELOG.md`.
- `navTarget` in `src/core/docs_links.go` holds the page, view and title of a target and no ordinal; `RenderSpecMarkdown` in `src/core/docs_md.go` writes `### <spec title>` as the heading of each flow spec, so the anchor of a link is `mdAnchor` of that title; the sequence, use case and C4 renderers have their own headings, which task 1.1 reads before it numbers anything.
- Names this change adds, not yet in the repository: `TestWikiLinks`, `TestDocsLintOpens`.
- The Non-goals of `sdd/changes/archive/2026-12-05-docs-diagram-drilldown/change.sdd.md` name lint resolution, unique titles and the unverified wiki path.

## Assumptions

- The wiki host numbers a repeated heading with `-1`, `-2` as GitHub does. Nothing in the repository can check this; S1 and S2 prove the rule this change writes, and a wiki that numbers differently is a change to D3 only.
- The heading a page writes for a diagram is its spec title (`RenderSpecMarkdown`); task 1.1 confirms this first and the anchor of a link points at that heading.

## Non-goals

- A diagram of the wiki links themselves.
- Changing how the local page navigates.

## Deferred

- None.

## Tasks

### Phase 1 Links and lint accepted

- [x] 1.1 In `src/core/docs_links.go` and `src/core/docs_gen.go` count the headings of a page, store the numbered anchor in `navTarget`, and write it in `wikiLinks`; first confirm in `RenderSpecMarkdown` which heading a diagram gets; verify: `go test -run TestWikiLinks ./src/core`; covers S2
- [x] 1.2 In `src/core/docs_links_test.go` extend `TestDocsGenOpensWikiLinks` so it writes the pages to `src/core/wiki/fs` and checks that every link line names a page the store lists and an anchor that is a heading of that page; verify: `go test -run TestDocsGenOpensWikiLinks ./src/core`; covers S1
- [x] 1.3 In `src/core/cli/docs.go` and `src/core/docs_links.go` make `docs lint` of a `diagrams/` file find the repository root, load the other specs leniently and resolve its `opens`; verify: `go test -run TestDocsLintOpens ./src/core/cli`; covers S3,S4,S8

### Phase 2 Overview shapes accepted

- [x] 2.1 In `src/core/docs_overview_test.go` extend `TestDocsGenOverviewShapes` with a 150-directory, a nested and a 120-package architecture, assert the box limit and that every `opens` resolves; verify: `go test -run TestDocsGenOverviewShapes ./src/core`; covers S5,S6
- [x] 2.2 In `src/core/docs_arch.go` build slice names from a counter that yields a valid id; verify: `go test -run TestDocsGenOverviewShapes ./src/core`; covers S9
- [x] 2.3 Update `docs/diagrams.md` and `CHANGELOG.md`; verify: `go test -run TestHTMLPageUnchangedByAnimation ./src/core`; covers S7

## Validate

- [x] V1.1 `go test -run 'TestWikiLinks|TestDocsGenOpensWikiLinks|TestDocsGenOverviewShapes|TestHTMLPageUnchangedByAnimation' ./src/core` covers S1,S2,S5,S6,S7,S9
- [x] V1.2 `go test -run 'TestDocsLintOpens|TestDocsLintCLIHandSpec' ./src/core/cli` covers S3,S4,S8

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
- R3 Q2,M1 the numbering rule is assumed to be the wiki's → the store keeps raw markdown, so S1 and S2 prove the rule this change writes and the assumption names the host; a different rule changes D3 only.
- R4 Q4,D5 the slice name `string(rune('1'+i))` gives `:` from the tenth slice, which `opensRE` and the wiki segment rule refuse → D5, S9 and task 2.2.
- R5 Q3,D2 a broken sibling spec would make lint report another file's error → D2 loads leniently and S8 proves it.
- R6 S3,D2 S3 first promised the path `a.json` while lint prints the path as given → S3 now says as given.
