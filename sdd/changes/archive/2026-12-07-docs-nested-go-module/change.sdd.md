```change
name: docs-nested-go-module
status: complete
packages: []
```

## Why

`qrtx docs gen` reads the Go module from `go.mod` at the repository root only. A repository whose Go module sits in a subdirectory (the DSS project: a Next.js repository with its Go module at `workers/dss/go.mod`) gets architecture pages with no import edges and no call flows: the syntactic finder has no module path, and the type-checked finder runs `./...` from the repository root and ends with "no package of the module could be loaded". The reader sees boxes with no relations between them. The plan finds every Go module below the root, resolves imports and loads types per module, and leaves a repository with a root `go.mod` as it is.

## User request

The user pasted an LLM's explanation of why the DSS flow diagrams were few: qrtx's own code diagrams were empty because `docs gen` reported "type-checked call finder failed: no package of the module could be loaded". The reply that followed named the cause (the Go module is `workers/dss/go.mod`, not at the root) and listed this as a separate change, `docs-nested-go-module`. The user then answered "Yes, plan it".

## Acceptance

- In a repository with no root `go.mod` and one Go module in a subdirectory, `qrtx docs gen` draws import edges between that module's packages, and the architecture page has `Imports from <dir>` or `Calls from <dir>` flows, as it does for a repository with a root module.
- With `--callgraph types` the type-checked finder loads that module from its own directory and draws call flows; it no longer ends with "no package of the module could be loaded".
- Package boxes and titles keep the repository-relative directory (`workers/dss/internal/gates`), so the module directory is the prefix the reader sees.
- A repository with two or more Go modules gets each resolved from its own directory, and one module that fails to load costs a warning, not the other modules' diagrams.
- A repository with a root `go.mod` produces the same pages, ids and labels as before (the existing goldens do not change).

## Requirements

- Q1 For a repository with a root `go.mod`, `docs gen` SHALL scan and load only that module and SHALL produce the same output as before.
- Q2 For a repository with no root `go.mod`, `docs gen` SHALL find each `go.mod` below the root (skipping dot directories, `vendor`, `node_modules` and `testdata`) and resolve the imports of its packages against that module path, with package directories staying relative to the repository root.
- Q3 With two or more modules, an import SHALL resolve to the module with the longest matching module path, and of two modules with the same path only the first by directory order SHALL be used (the other is neither resolved nor loaded) with a warning.
- Q7 When modules nest (`a` and `a/b`, no root `go.mod`), the type-checked finder SHALL attribute each loaded package to the directory of the module it was loaded from, and a package directory under no module SHALL get no resolved imports.
- Q4 The type-checked finder SHALL load each module from its own directory, SHALL turn a module that fails to load into a warning while another module loads, and SHALL return the "no package of the module could be loaded" error only when no module loaded.
- Q5 `docs gen` on a repository with no `go.mod` at all SHALL behave as it does today: no import edges, no error.
- Q6 Two runs on the same tree SHALL give the same modules in the same order, so the pages are byte-identical.

## Scenarios

- S1 (Q1) WHEN the repository has a root `go.mod` and another `go.mod` in `examples/x` THEN `docs gen` output is the same as before this change, the nested module's packages get no resolved imports, and the existing goldens pass unchanged.
- S2 (Q2) WHEN the repository has no root `go.mod` and one module at `workers/dss` whose package `workers/dss/cmd/api` imports `workers/dss/internal/gates` THEN the architecture page has an `Imports from workers/dss/cmd/api` flow with that edge.
- S3 (Q2) WHEN a `go.mod` sits under `node_modules`, `vendor`, `testdata` or a dot directory THEN it is not a module and its packages get no resolved imports.
- S4 (Q3) WHEN there are modules at `workers/dss` (path `x.io/dss`) and `workers/reply` (path `x.io/reply`) and a package of the first imports `x.io/reply/core` THEN the edge goes to `workers/reply/core`, and an import of `x.io/dss/core` goes to `workers/dss/core`.
- S5 (Q3) WHEN two `go.mod` files declare the same module path THEN the one first by directory order is used, the other is not loaded by the type-checked finder, and the run prints a warning naming both directories.
- S11 (Q7) WHEN modules sit at `a` and `a/b` and a loaded package of `a/b` calls a package of `a` THEN the call is attributed to `a/b/...` (not to `a/...`), and a Go file at `tools/x.go` under no module has no resolved imports.
- S6 (Q4) WHEN `--callgraph types` runs on a repository with a module at `workers/dss` THEN the page has `Calls from <dir> (type-checked)` flows and `docs: call graph: type-checked finder` is printed.
- S7 (Q4) WHEN one of two modules does not load (a type error that stops loading, or a missing dependency) THEN a warning names its directory, the other module's calls are drawn and the finder is still `type-checked`.
- S8 (Q4) WHEN no module loads THEN the finder returns "type-checked call finder: no package of the module could be loaded" and `docs gen` falls back to the syntactic finder as today.
- S9 (Q5) WHEN the repository has no `go.mod` anywhere THEN `docs gen` writes the pages it writes today, with no edges and no error.
- S10 (Q6) WHEN `docs gen` runs twice on a repository with three modules THEN the two outputs are identical.

## Decisions

- D1 Package directories stay relative to the repository root, so a package of `workers/dss` is `workers/dss/internal/gates`: `moduleDirIn` joins the module directory to the path below the module path (the module's own root package is the module directory, not "."), and nothing else is prefixed when rendering. Rejected: module-relative directories with a prefix added when rendering, because the directory is the key of imports, ids, `Source`, `Opens` and code-diagram file reads, and two modules can hold the same relative directory.
- D2 A root `go.mod` wins: with one at the root only that module is used, as today. Rejected: also scanning modules nested under a root module, because it changes the output of a repository such as one with an `examples/` module, and the existing goldens would move.
- D3 `CallFinder.Find` takes the list of modules in place of one module path, and the import resolver `moduleDirIn` takes the longest matching path. Rejected: calling the finder once per module and merging, because an edge from one module to another would be lost and the dir set differs per call.
- D4 The type-checked finder runs `packages.Load` once per module with `Dir` set to the module directory. Rejected: one load from the repository root with a `go.work`, because DSS has none and writing one would change the user's repository.
- D5 A failing module is a warning when another module loaded; with one module the error stays fatal as today (so the fallback to the syntactic finder, and `TestCallgraphTypesFailureOnNoModule`, keep their meaning). Rejected: failing the whole run on the first module that does not load, because one broken module would hide every other module's diagrams.
- D6 Entry detection and roles (`cmd/` prefix, `src/qrtx*`) keep looking at the start of the repository-relative directory. Rejected: matching `cmd/` below the module directory in this change, because it changes which flows a repository gets (`Calls from <entry>`) and needs its own scenarios; the fallback (packages nothing imports) already gives flows for a nested module.

## Risks

- A repository with many `go.mod` files (a monorepo of 30 modules) runs `packages.Load` 30 times and can be slow → the type-checked finder is already opt-in or windowed (`CallgraphSettings`), the syntactic finder needs no load, and the run prints the module count so the cost is visible.
- A module that needs a private dependency fails to load → it is a warning naming the module directory and its other modules still draw (S7); the syntactic finder is the fallback for it.
- Other callers of `ScanGoPackages` (`docs_bdd.go`, `docs_components.go`, `docs_llm.go`, `cli/docs.go`) see more resolved imports in a repository with no root module → they only gain edges, and a repository with a root module is unchanged (S1).

Deploy: n/a (a library change in one binary; nothing persists and no other process is involved).

Rollback: n/a (revert the change; `docs gen` rewrites the generated pages and the docs state keeps the window of the type-checked finder only).

## Observed

- Failure reproduced on a copy of a nested-module repository (`/Users/aurora/projects/leadhype/dss-list-pipeline`, module `github.com/leadhype1/dss/workers/dss` at `workers/dss/go.mod`, 44 package directories): `qrtx docs gen --callgraph types` printed `docs: the type-checked call finder failed (type-checked call finder: no package of the module could be loaded); used the syntactic one` and `docs: call graph: syntactic finder`; the architecture page had 0 `Calls from` or `Imports from` flows (`grep -c` on `docs/generated/architecture.html`).
- `src/core/graph.go:91` `goModulePath(repoRoot)` reads only `repoRoot/go.mod` and returns "" when absent; it is called by `scanGoPackages` (`src/core/docs_arch.go:78`), `BuildGraph` (`src/core/graph.go:73`) and `storedgraph.go:259`.
- `src/core/docs_arch.go:77-140` `scanGoPackages` walks the repository (skips dot directories, `vendor`, `node_modules`, `testdata`), resolves an import by `strings.HasPrefix(imp, module+"/")` and then calls `finder.Find(repoRoot, module, dirList)`; with `module == ""` the switch gives no target, so no import edge.
- `src/core/docs_callgraph.go:25-28` `CallFinder.Find` has the signature `func(repoRoot, module string, dirs []string)`; `moduleDirOf(module, imp)` at `:40` is used by `syntacticCalls` (`:88`), `typedCalls` (`src/core/docs_callgraph_types.go:42,70`) and `storedgraph.go:582`.
- `src/core/docs_callgraph_types.go:33-40` loads `./...` with `Dir: repoRoot` and returns the error at `:85` when `used == 0`; `src/core/docs_callgraph_test.go:156-163` `TestCallgraphTypesFailureOnNoModule` calls `typedCalls(root, "example.com/m", []string{"a"})` on an empty directory.
- The only `go.mod` in this repository is the root one (`find . -name go.mod`), so its goldens and tests exercise the root-module path only.
- Names this change adds: `goModule`, `findGoModules`, `moduleDirIn`, `src/core/docs_modules.go`, `src/core/docs_modules_test.go`, `TestDocsNestedModule`, `TestFindGoModules`, `TestModuleDirIn`, `TestCallgraphTypesNestedModules`, `TestCallgraphTypesOneModuleFails`.

## Assumptions

- Go modules are found by `go.mod` files only; a `go.work` is not read (DSS has none).
- A module path is the first `module` line of its `go.mod`, read as `goModulePath` reads it.
- `docs gen` is run from the repository root; `repoRoot` is that directory.
- The labels a reader sees for DSS (`workers/dss/...`) are the wanted "module directory prefix"; no extra heading is added.

## Non-goals

- Reading a `go.work`, `replace` directives, or vendored copies of other modules.
- Finding entry packages below a module directory (D6), and `BuildGraph` and `moduleImportToPkg` (contract packages, `src/core/graph.go`) and the stored code index (`goModulePath` at `src/core/storedgraph.go:259` and `moduleDirOf` at `:582`), which keep the root module and are unchanged.
- Languages other than Go.

## Deferred

- Entry detection by `cmd/` below the module directory (D6): a separate change if the fallback flows read badly for DSS.

## Tasks

### Phase 1 Find modules below the root, resolve imports and load types per module accepted

- [x] 1.1 In the new file `src/core/docs_modules.go` add `goModule` (`Dir`, `Path`), `findGoModules(repoRoot)` (the root module alone when `go.mod` is at the root, else every `go.mod` below it outside dot directories, `vendor`, `node_modules` and `testdata`, sorted by directory, a repeated module path kept once with a warning) and `moduleDirIn(mods, imp)` (longest matching module path, the directory joined with the rest, `.` for the root); verify: `go test -run 'TestFindGoModules|TestModuleDirIn' ./src/core`; covers S1,S3,S4,S5,S9,S10
- [x] 1.2 In `src/core/docs_callgraph.go` change `CallFinder.Find` and `syntacticCalls` to take the modules and use `moduleDirIn`, keep `moduleDirOf` for `storedgraph.go`, and in `src/core/docs_arch.go` make `scanGoPackages` call `findGoModules`, resolve imports with `moduleDirIn` and add the module warnings to its result; verify: `go test -run 'TestDocsNestedModule|TestCallgraph|TestDocsGen' ./src/core`; covers S1,S2,S4,S9
- [x] 1.3 In `src/core/docs_callgraph_types.go` load each module with `Dir` set to the module directory, collect the packages of all modules, make a module that fails to load a warning when another loaded and keep the "no package of the module could be loaded" error when none did, map each package to a directory with the module it was loaded from (not by first-wins path), and update every test call site of `typedCalls`, `syntacticCalls` and `Find` in `src/core/docs_callgraph_test.go` for the new signature (`TestCallgraphTypesFailureOnNoModule` and the ones around `:228`); verify: `go test -run 'TestCallgraph' ./src/core`; covers S6,S7,S8,S11
- [x] 1.4 In `src/core/docs_modules_test.go` add `TestDocsNestedModule` (one nested module draws `Imports from`, a root module with a nested one is unchanged, two modules resolve across paths, determinism), `TestCallgraphTypesNestedModules` and `TestCallgraphTypesOneModuleFails` (both skipped under `-short`), including modules at `a` and `a/b` and a file under no module; verify: `go test -run 'TestDocsNestedModule|TestCallgraphTypesNestedModules|TestCallgraphTypesOneModuleFails' ./src/core`; covers S2,S4,S6,S7,S10,S11
- [x] 1.5 In `docs/diagrams.md` say that modules below the root are found when there is no root `go.mod`, and add `changelog.d/docs-nested-go-module.md` (`### Changed`); verify: `scripts/changelog-collect.sh --check`; covers S9

## Validate

- [x] V1.1 `go test -run 'TestFindGoModules|TestModuleDirIn|TestDocsNestedModule' ./src/core` covers S1,S2,S3,S4,S5,S9,S10
- [x] V1.2 `go test -run 'TestCallgraphTypes' ./src/core` covers S6,S7,S8
- [x] V1.3 `go test -run 'TestDocsGen|TestHTMLPageUnchangedByAnimation' ./src/core` covers S1
- [x] V1.4 manual: run `qrtx docs gen --callgraph types` on a copy of `/Users/aurora/projects/leadhype/dss-list-pipeline` and check that `docs/generated/architecture.html` has `Calls from workers/dss/...` flows and no "no package" message covers S6

## Constitution

- C1 Rule 1 → this plan is an sdd change planned with `qrtx change`, and its plan is the first commit of the PR.
- C2 Rule 2 → plan, code and archive go in one PR; the plan PR carries the plan first and the build adds code and archive to the same branch.
- C3 Rule 3 → every Validate line names the tests it runs with `-run` (V1.1 to V1.3) and V1.4 is manual.
- C4 Rule 4 → tasks 1.1 to 1.5 are done with the Edit tool and tests run in their own command, not chained to an edit.
- C5 Rule 5 → `go test -short ./...` runs in the background at the end of the build.
- C6 Rule 6 → the change adds two files with content (`src/core/docs_modules.go`, `src/core/docs_modules_test.go`) and the fragment, and no empty folder.

## Review

- R1 D1,S2,S4 `moduleDirOf` returns a module-relative dir, so "no prefixing code" was false → fix: D1 now says `moduleDirIn` joins the module directory, and task 1.1 returns the module directory for the module's root package.
- R2 Q2,Q3,D3 modules can nest (`a`, `a/b`) and longest import path does not say which owns a directory → fix: Q7 and S11; the type-checked finder attributes a package to the directory of the module it was loaded from, and `./...` from `a` already leaves out `a/b`.
- R3 Q2,S9 a directory under no module (for example `tools/x.go`) has no owner → fix: Q7 and S11 say it gets no resolved imports.
- R4 Q3,S5,D4 two modules with one path would both map to the first directory in `typedCalls` → fix: Q3 and S5 drop the later module from the list so it is not loaded, and task 1.3 maps packages by the module they were loaded from.
- R5 D3 other root-only callers (`storedgraph.go:259,582`, `BuildGraph` at `graph.go:73`, `moduleImportToPkg`) → fix: Non-goals name them as unchanged and task 1.2 keeps `moduleDirOf`.
- R6 D5,Q4 test call sites of `typedCalls` and `Find` pass a module string → fix: task 1.3 now updates them.
- R8 S6,Q4 build: V1.4 was run with a built binary on a throwaway copy of the nested-module repository: `docs gen --callgraph types` printed `docs: call graph: type-checked finder` and the architecture page now has 26 `Calls from workers/dss/` mentions (before: the fallback message and none); the html page listing is identical before and after → fix: none needed.
- R10 Q5,S9 build: the first version skipped parsing a directory under no module, which dropped the "imports not read" warning for a file that does not parse (every directory when no `go.mod` exists) → fix: `scanGoPackages` parses every directory and skips only target resolution for a directory under no module; `TestDocsNestedModule` pins the warning. The independent critic only read the code and ran nothing, which is how it passed.
- R9 Rule 4 build: one `sed -i` (in the same command as `gofmt`, `go build` and `go vet`) added the `path/filepath` import to `src/core/docs_callgraph_types.go`, and two Edit calls failed on tab indentation and were redone → fix: disclosed in the PR; the rest used the Edit and Write tools.
- R7 D2,S1 root `go.mod` stays one module with directory "." → not a conflict because `findGoModules` returns that single entry and `moduleDirIn` joins "." to the rest, which gives today's directories.
