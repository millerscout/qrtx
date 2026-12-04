# Phase architecture, workflow and BDD views

- [x] 3.1 Add the architecture view in `docs_arch.go` from a walk over every Go package built on `goImportsInPackage`, `moduleImportToPkg` and `loadPackageExports`: one node per Go package (the `cmd/*` packages are the binaries; `testdata` directories are excluded), each linked to its package contract when it has one, edges from a module-prefix resolver that needs no contract. One flow per binary: a chain that starts at the binary and follows the first unvisited in-repo import in sorted order until none is left. Split by top-level directory when a diagram would have more than 12 nodes; each diagram keeps the first 6 chains in sorted order and `docs status` counts the rest. Files: `docs_arch.go`.

  verify: `go test . -run TestDocsGen` runs on a fixture module with three packages and one contract against a golden file, covers a graph of 13 nodes that splits into diagrams that each lint clean, and a directory with no Go package returns the no-components error. covers S9,S15
{: id="phase-03-task-1"}
- [x] 3.2 Add the workflow view in `docs_workflow.go`: nodes for the lifecycle stages and tools, one flow each for propose, apply, archive and sync, from a fixed table whose sources a test checks exist. Files: `docs_workflow.go`.

  verify: `go test . -run TestDocsGen` compares to a golden file and runs generation twice for identical bytes. covers S8
{: id="phase-03-task-2"}
- [x] 3.3 Add the BDD view in `docs_bdd.go`: parse `## Scenarios`; read each phase task as its checkbox line plus the indented lines up to the next checkbox, and take `covers S<n>` from its verify line; Validate `V` lines are not used. Map each backticked path in the task to the longest Go package directory that is a prefix of it, ignore paths under no Go package (`docs/config.md`, `schema/wiki/v1/`), and order the packages by task order, then path. The actor step is the WHEN clause and the result step is the THEN clause, each verbatim and cut at 60 characters. A scenario with no mapped package gets the two-step flow. Files: `docs_bdd.go`.

  verify: `go test . -run TestBDDFlow` covers a scenario with two mapped packages, one with none, and a task naming a file outside every package. covers S16
{: id="phase-03-task-3"}
- [x] 3.4 Add `qrtx docs gen [--change <slug>]` in `cli/`: lint each spec, render SVG, Mermaid, Markdown and HTML under `docs/generated/` with no timestamp, commit id or absolute path in any file, and write the SVG, Mermaid and Markdown chunks to the configured wiki; the HTML stays local. Files: `docs_gen.go`, `cli/docs.go`.

  verify: `go test ./cli/ -run TestDocsGenCLI` runs against a temp `fs` wiki, checks hand-written text survives a second run and the HTML is not in the wiki. covers S5,S8,S9,S18
{: id="phase-03-task-4"}
