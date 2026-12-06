```change
name: docs-code-level-drilldown
status: planning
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
- An architecture that fits in one diagram and has no Go files to read behaves as today.

## Requirements

- Q1 `docs gen` SHALL write one code diagram per Go package shown in an architecture diagram, up to 60 packages, with a box per non-test file.
- Q2 A package box of the architecture diagram SHALL open the code diagram of that package through `opens`.
- Q3 The code diagram SHALL have at most 12 boxes, the generated-spec node limit: a package of more than 12 files SHALL show 11 file boxes and one box counting the rest.
- Q4 The output SHALL be byte-identical across runs.
- Q5 A repository whose packages cannot be read SHALL still get its architecture diagram, with the package boxes opening nothing, and a warning in the `docs gen` output.
- Q6 The architecture page of a large repository SHALL not grow without bound: at most 60 code diagrams SHALL be written, for the most imported packages first, and the other package boxes SHALL open nothing.

## Scenarios

- S1 (Q1) WHEN `docs gen` runs on a repository with a package of three non-test Go files THEN the output holds a code diagram of that package with three boxes, none of them a `_test.go` file.
- S2 (Q2) WHEN the local page of the architecture is open and the reader clicks the box of that package THEN the code diagram is shown, and Back returns to the architecture.
- S3 (Q3) WHEN a package has 15 Go files THEN its code diagram has 11 file boxes and one box `4 more files`, 12 nodes in all, and `docs gen` accepts it under the generated-spec limit.
- S4 (Q4) WHEN `docs gen` runs twice THEN every code diagram and the local page are identical.
- S5 (Q5) WHEN the package directory has a file that does not parse THEN the architecture is still written, that package box opens nothing, and the output names the file.
- S6 (Q6) WHEN the repository has 400 packages THEN 60 code diagrams are written, for the 60 most imported packages (ties by path), the other 340 package boxes open nothing, and the output says how many were left out.

## Decisions

- D1 The code diagram is a flow spec generated like the architecture one, one node per file. Rejected: a C4 component diagram because C4 `component` elements need a declared technology and boundary, and a file is not a component of the system.
- D2 The data is the syntactic scan already used by the architecture (`scanGoPackages`), extended with file and exported-declaration names. Rejected: the type-checked finder for every package because it needs a loadable module and is slow; the file level does not need it.
- D3 The diagram of a package is written as a spec of the generated `architecture` page, named `code_<package id>`, and a package box opens it by id; the 60 limit keeps the page bounded. Rejected: a separate page per package because the wiki would gain one page per package.
- D5 No wires between files in this change. Rejected: wires from the syntactic scan because it sees package-qualified calls (`wiki.Open()`), not calls between files of one package, so a wire would need the type-checked finder, which D2 rejects.
- D4 Over 12 files, 11 are boxes and the extra files are one box that counts them, not further overviews. Rejected: nested overviews because a package with more than 12 files is rare and the count already tells the reader to read the directory.

## Risks

- A large repository doubles its diagram count → Q6 and D3 cap the code diagrams at 60.
- A package box that opens a diagram without edges looks empty → the diagram is drawn with all boxes undimmed as in the flowless-spec case of the drill-down, and each box shows its declaration count.

Deploy: n/a (generated files only; `docs gen` rewrites them).

Rollback: n/a (generated files only; revert the commit and run `docs gen`).

## Observed

- `src/core/docs_arch.go` `archSpec` builds one node per package with `Source` and no `opens`; `GoPackage` holds `Dir`, `Imports`, `Calls` and `HasContract`, with no file list.
- `src/core/docs_links.go` resolves `opens` as an id of the same change or `<change>/<id>`, and `lintOpens` limits the form.
- The archived change `sdd/changes/archive/2026-12-05-docs-diagram-drilldown/change.sdd.md` Deferred section names the code level as its own change.
- A spec with no flows is drawn as one view with no steps (D9 of that change), so a package diagram needs no steps.
- `archTargets` and `llmView` in `src/core/docs_gen.go` are built from the architecture's overviews and specs only, so new code specs must be added to both.
- Existing tests and docs the tasks use: `TestDocsGen` in `src/core/docs_gen_test.go`, `docs/diagrams.md` and `CHANGELOG.md`.
- Names this change adds, not yet in the repository: `codeSpec`, `TestScanGoPackages`, `TestCodeSpec`.

## Assumptions

- The architecture page can hold 60 extra specs without passing the wiki page-size limit; task 1.3 checks it on this repository.
- Exported declarations are counted from the syntax tree, not from type information.
- `goImportsInPackage` in `src/core/graph.go` returns a parse error and `scanGoPackages` then returns `nil, nil, err`, so one file that does not parse fails the whole architecture today; S5 needs task 1.1 to change that.

## Non-goals

- Wires between the files of a package.
- Functions or types as boxes; the file is the lowest level.
- Packages written in other languages.
- Showing the contract or scenarios of the package.

## Deferred

- A wire per call between files from the type-checked finder, as its own change once boxes alone prove too sparse.

## Tasks

### Phase 1 Files of a package review

- [ ] 1.1 In `src/core/docs_arch.go` extend `GoPackage` with its non-test files and exported declaration counts, read by a second full parse because the import scan stops at the imports, and make a file that does not parse a warning that leaves that package's files empty instead of failing the scan; verify: `go test -run TestScanGoPackages ./src/core`; covers S1,S5
- [ ] 1.2 In `src/core/docs_arch.go` add `codeSpec` that turns a package into a flow-less spec of at most 12 boxes, the last one counting the files beyond 11; verify: `go test -run TestCodeSpec ./src/core`; covers S1,S3,S4
- [ ] 1.3 In `src/core/docs_gen.go` write the code specs for the 60 most imported packages, add them to the specs and to `archTargets` of the architecture page (and to what `llmView` reads) so that `opens` resolves, and set `opens` on those package boxes; verify: `go test -run TestDocsGen ./src/core`; covers S2,S5,S6
- [ ] 1.4 Update `docs/diagrams.md` and `CHANGELOG.md`; verify: `go test -run TestDocsGen ./src/core`; covers S4

## Validate

- [ ] V1.1 `go test -run 'TestScanGoPackages|TestCodeSpec|TestDocsGen' ./src/core` covers S1,S3,S4,S5,S6
- [ ] V1.2 manual: serve `docs/generated/architecture.html`, click a package box, then Back; covers S2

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
- R5 S5,Q5 one unparseable file fails the whole scan today (`src/core/graph.go`) → task 1.1 turns it into a warning for that package and the assumption says so.
- R6 S2,task 1.3 the `code_<id>` specs must be in `archTargets` or every package box opens nothing → task 1.3 adds them there.
