```change
name: docs-code-level-drilldown
status: complete
packages: []
```

## Why

The drill-down of `docs-diagram-drilldown` takes a reader from the whole system to a diagram of packages, and stops there: a package box opens nothing. The reader who wants to know what is inside `src/core/cli` has to leave the diagram. A package box should open one more diagram, its own: the files of the package and what each one declares, so the path from system to code is one click per level.

## User request

"whats next?" after the drill-down merged; the reply listed "package boxes in the architecture diagram don't open anything yet; opening them to a code-level view is the deferred part", and the user answered "ok plan the 4 steps".

## Acceptance

- In the generated architecture diagram, a package box opens a diagram of that package, on the local page and as a line in the wiki list under the diagram.
- The package diagram has one box per Go file of the package (no test files), labelled with the file name and its count of exported declarations, with no wires between them.
- A package with up to 12 files shows one box per file; one with more shows 11 boxes and a twelfth box that counts the rest; a package with one file shows one box.
- A repository whose packages are few (the architecture fits in one diagram) gets a code diagram per package too, and the existing golden of the small architecture changes only by those diagrams and the `opens` of its boxes.

## Requirements

- Q1 `docs gen` SHALL write one code diagram per Go package shown in an architecture diagram, up to 60 packages, with a box per non-test file.
- Q2 A package box of the architecture diagram SHALL open the code diagram of that package through `opens`.
- Q3 The code diagram SHALL have at most 12 boxes, the generated-spec node limit: a package of more than 12 files SHALL show 11 file boxes and one box counting the rest.
- Q4 The output SHALL be byte-identical across runs.
- Q5 A package none of whose files can be read SHALL get no code diagram and its box SHALL open nothing, with a warning in the `docs gen` output; the architecture and the other packages SHALL be unchanged.
- Q6 The architecture page of a large repository SHALL not grow without bound: at most 60 code diagrams SHALL be written, for the packages with the most importers first (counted from `GoPackage.Imports` over the whole repository, ties by path), and the other package boxes SHALL open nothing.
- Q7 The code diagrams SHALL not be sent to the LLM prose step, and the ids of the code specs and of their boxes SHALL be unique even when two directories or two file names differ only by `-`, `_` or `.`.

## Scenarios

- S1 (Q1) WHEN `docs gen` runs on a repository with a package of three non-test Go files THEN the output holds a code diagram of that package with three boxes, none of them a `_test.go` file.
- S2 (Q2) WHEN the local page of the architecture is open and the reader clicks the box of that package THEN the code diagram is shown, and Back returns to the architecture.
- S3 (Q3) WHEN a package has 15 Go files THEN its code diagram has 11 file boxes and one box `4 more files`, 12 nodes in all, and `docs gen` accepts it under the generated-spec limit.
- S4 (Q4) WHEN `docs gen` runs twice THEN every code diagram and the local page are identical.
- S5 (Q5) WHEN every file of a package fails to parse, for example a broken `package` clause, THEN no code diagram is written for it, its box opens nothing, the output names the file, and the architecture and the other packages are the same as without it.
- S7 (Q5) WHEN one file of a package has an error in a function body THEN that package still gets its code diagram with all its files, because only the import scan is strict today.
- S8 (Q7) WHEN `src/core-cli` and `src/core_cli` are both packages THEN their code specs have different ids, each box opens its own diagram, and `docs lint` accepts both.
- S9 (Q7) WHEN `docs gen` runs with the LLM prose step enabled THEN the prompt holds only the architecture specs, not the code specs, and its cache key is unchanged.
- S10 (Q1) WHEN a package has two files whose names normalise to the same id (`a-b.go`, `a_b.go`) THEN their boxes have different ids.
- S6 (Q6) WHEN the repository has 400 packages THEN 60 code diagrams are written, for the 60 most imported packages (ties by path), the other 340 package boxes open nothing, and the output says how many were left out.

## Decisions

- D1 The code diagram is a flow spec generated like the architecture one, one node per file. Rejected: a C4 component diagram because C4 `component` elements need a declared technology and boundary, and a file is not a component of the system.
- D6 The file list and declaration counts come from a separate function that reads the files of one package, not from a change to `scanGoPackages`, which `src/core/docs_bdd.go` and `src/core/docs_components.go` also call through `ScanGoPackages`. Rejected: a second full parse inside `scanGoPackages` because it would slow and change two other callers.
- D7 The code specs live in their own list of the architecture view (`ArchView.Code`), added to the page and to `archTargets` but not to `ArchView.Specs`, so `TestDocsGen` and the prose step, which read `Specs`, are unchanged. Rejected: appending to `Specs` because `TestDocsGen` asserts its length and `llmView` would send 60 more specs to the model.
- D8 Ids come from `docNodeID`, with a numeric suffix added on a collision, in sorted order, so the same tree gives the same ids. Rejected: failing on a collision because two directories differing by `-` and `_` are legal.
- D2 The data is the syntactic scan already used by the architecture (`scanGoPackages`), extended with file and exported-declaration names. Rejected: the type-checked finder for every package because it needs a loadable module and is slow; the file level does not need it.
- D3 The diagram of a package is written as a spec of the generated `architecture` page, named `code_<package id>`, and a package box opens it by id; the 60 limit keeps the page bounded. Rejected: a separate page per package because the wiki would gain one page per package.
- D5 No wires between files in this change. Rejected: wires from the syntactic scan because it sees package-qualified calls (`wiki.Open()`), not calls between files of one package, so a wire would need the type-checked finder, which D2 rejects.
- D4 Over 12 files, 11 are boxes and the extra files are one box that counts them, not further overviews. Rejected: nested overviews because a package with more than 12 files is rare and the count already tells the reader to read the directory.

## Risks

- A large repository doubles its diagram count → Q6 and D3 cap the code diagrams at 60; the 60 extra SVGs, the page size and the weight of the local page are unmeasured, so task 1.3 records them for this repository and names the envelope it found (the wiki store test `TestWikiAssetOverEnvelope` in `src/qrtx-kit/wiki_test.go` shows one exists).
- Plans that edit the same files (`docs_gen.go`, `docs/diagrams.md`, `CHANGELOG.md`, `testdata/docs/arch-small.md`) conflict → build `docs-opens-hardening` first, then this one, and regenerate the golden here with `UPDATE_GOLDEN=1`.
- A package box that opens a diagram without edges looks empty → the diagram is drawn with all boxes undimmed as in the flowless-spec case of the drill-down, and each box shows its declaration count.

Deploy: n/a (generated files only; `docs gen` rewrites them).

Rollback: n/a (generated files only; revert the commit and run `docs gen`).

## Observed

- `src/core/docs_arch.go` `archSpec` builds one node per package with `Source` and no `opens`; `GoPackage` holds `Dir`, `Imports`, `Calls` and `HasContract`, with no file list.
- `src/core/docs_links.go` resolves `opens` as an id of the same change or `<change>/<id>`, and `lintOpens` limits the form.
- The archived change `sdd/changes/archive/2026-12-05-docs-diagram-drilldown/change.sdd.md` Deferred section names the code level as its own change.
- A spec with no flows is drawn as one view with no steps (D9 of that change), so a package diagram needs no steps.
- `archTargets` in `src/core/docs_gen.go` is built from the architecture's overviews and specs only, and `llmView` takes `arch.Specs`, which `src/core/docs_llm.go` sends to the model; `TestDocsGen` asserts `len(out.Arch.Specs)` is 1, and `src/core/testdata/docs/arch-small.md` is the golden of the small architecture.
- `splitArch` in `src/core/docs_arch.go` puts every package in exactly one architecture diagram; `GoPackage` holds only outgoing imports, so the importer count is new.
- `docNodeID` maps `-`, `_`, `/` and `.` to `_`, so two directories can share an id; `specIDRE` in `src/core/docs_spec.go` rejects an id that starts with a digit.
- `goImportsInPackage` in `src/core/graph.go` uses `parser.ImportsOnly`, so only a broken `package` clause or import block fails the scan; `TestCallgraphTypeErrorAndSyntaxError` in `src/core/docs_callgraph_test.go` shows a body error is already a warning.
- Golden files are refreshed with the environment variable `UPDATE_GOLDEN=1`, read in `src/core/docs_render_test.go`.
- Existing tests and docs the tasks use: `TestDocsGen` in `src/core/docs_gen_test.go`, `docs/diagrams.md` and `CHANGELOG.md`.
- Names this change adds, not yet in the repository: `codeSpec`, `ArchView.Code`, `TestScanGoPackages`, `TestCodeSpec`.
- Measured in task 1.4 with `qrtx docs gen --no-llm` on this repository (31 packages, so 31 code diagrams, none cut by the 60 limit): `docs/generated/architecture.html` 138154 bytes, the wiki page `architecture.md` 21975 bytes, 117 assets in the wiki folder of which 31 are `code_*.svg`. No baseline before the change was measured, and no wiki size limit was reached.

## Assumptions

- The architecture page can hold 60 extra specs without passing the wiki page-size limit; task 1.3 checks it on this repository.
- Exported declarations are counted from the syntax tree, not from type information.
- A package whose import block does not parse fails the whole scan today (`scanGoPackages` returns `nil, nil, err`); S5 needs task 1.1 to make that a warning for that package. A body error already is a warning, so S7 needs no change.
- A repository with no Go package returns `ErrNoComponents` and has no architecture at all, so it needs no scenario here.

## Non-goals

- Wires between the files of a package.
- Functions or types as boxes; the file is the lowest level.
- Packages written in other languages.
- Showing the contract or scenarios of the package.

## Deferred

- A wire per call between files from the type-checked finder, as its own change once boxes alone prove too sparse.

## Tasks

### Phase 1 Files of a package accepted

- [x] 1.1 In `src/core/docs_code.go` add a function that reads the non-test files of one package with exported declaration counts, with `src/core/docs_code_test.go` and `src/core/docs_code_scan_test.go`, and in `src/core/docs_arch.go` make a file whose import block does not parse a warning that costs only that file's imports instead of failing the scan, and give the architecture boxes unique ids; verify: `go test -run 'TestScan|TestCodeSpecIDsDoNotClash' ./src/core`; covers S1,S5,S7
- [x] 1.2 In `src/core/docs_code.go` add `codeSpec` that turns a package into a flow-less spec of at most 12 boxes, the last one counting the files beyond 11, with unique ids; verify: `go test -run TestCodeSpec ./src/core`; covers S1,S3,S4,S8,S10
- [x] 1.3 In `src/core/docs_code.go`, `src/core/docs_arch.go` and `src/core/docs_gen.go` count importers, write `ArchView.Code` for the 60 most imported packages, add it to the page and to `archTargets` but not to `Specs` or `llmView`, and set `opens` on those package boxes; verify: `go test -run TestDocsGen ./src/core`; covers S2,S5,S6,S9
- [x] 1.4 Regenerate the golden `src/core/testdata/docs/arch-small.md` with `UPDATE_GOLDEN=1 go test -run TestDocsGen ./src/core`, review its diff, and record the size of the architecture page and of the local page for this repository in Observed; verify: `go test -run TestDocsGen ./src/core`; covers S4
- [x] 1.5 Update `docs/diagrams.md` and add the fragment `changelog.d/docs-code-level-drilldown.md`; verify: `go test -run TestDocsGen ./src/core`; covers S4

## Validate

- [x] V1.1 `go test -run 'TestScan|TestCode|TestDocsGen' ./src/core` covers S1,S3,S4,S5,S6,S7,S8,S9,S10
- [x] V1.2 manual: serve `docs/generated/architecture.html`, click a package box, then Back; covers S2

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-code-level-drilldown`.
- C2 Rule 2 → the implementing PR archives the change; the last task of the PR is `/sdd-archive`.
- C3 Rule 3 → each Validate line names the tests it runs, not the whole suite.
- C4 Rule 4 → files are changed with the Edit tool, and no edit is chained with a test, commit or push.
- C5 Rule 5 → `go test -short ./src/core` before commit runs in the background.
- C6 Rule 6 → the change adds no folder.

## Review

- R1 A2,D2,D5 the acceptance promised a wire per cross-file call, while D2 uses the syntactic scan, which sees only package-qualified calls → A2 now says no wires (D5) and Non-goals names wires between files.
- R2 Q1,Q6,D3 Q1 wrote one diagram per package while D3 puts them all in one page, which a 400-package repository would make unbounded → Q1 and Q6 cap at 60 by import count, S6 proves the cap.
- R3 K2,A3 a diagram with no steps and no wires could look empty → each box shows its declaration count and A3 keeps the one-box and 12-node cases.
- R4 Q3,S3,A3 12 file boxes plus a count box is 13 nodes, above the 12-node limit of generated specs in `src/core/docs_spec.go` → 11 file boxes and one count box (Q3, S3, D4).
- R5 S5,Q5 a body error is already a warning and only a broken import block fails the scan (`src/core/graph.go`, `TestCallgraphTypeErrorAndSyntaxError`) → S5 narrowed to an unparseable import block, S7 covers the body error, task 1.1 changes only the former.
- R6 S2,task 1.3 the `code_<id>` specs must be in `archTargets` or every package box opens nothing → task 1.3 adds them there.
- R7 D3,TestDocsGen adding 60 specs to `ArchView.Specs` breaks `TestDocsGen` (`len(out.Arch.Specs)` is 1) and sends them to the LLM → D7 keeps them in `ArchView.Code`.
- R8 D2,D6 a second parse inside `scanGoPackages` also changes `docs_bdd.go` and `docs_components.go` → D6 reads one package at a time in a new function.
- R9 Q6,GoPackage "most imported" needs an inbound count and `GoPackage` holds only outgoing imports → Q6 and task 1.3 count importers over the repository.
- R10 Q7,docNodeID directories or files differing by `-`, `_` or `.` share an id and overwrite each other's asset → D8, S8 and S10.
- R11 A4 the old acceptance line for "no Go files" was vacuous because there is then no architecture → replaced by the small-architecture golden line.
- R12 S8,Q7 (found by the critic when building) the architecture boxes of `src/core-cli` and `src/core_cli` still shared one id and `docs gen` aborted on the duplicate node id, a fault of main that S8 promises away → `archSpec` gives its boxes and flows unique ids with the same numeric-suffix pass, and `TestCodeSpecIDsDoNotClash` now runs lint and `GenerateDocs`.
- R13 S5,Q5 a file with a broken import block dropped the imports of its whole package, losing wires and importer counts → imports are read per file with `goImportsLenient`, and only the broken file is named in a warning.
- R14 S6,Q6 the 60 were picked before the files were read, so an unreadable package took a slot → the ranking is read until 60 diagrams are written, and unreadable packages are warned about and take none.
