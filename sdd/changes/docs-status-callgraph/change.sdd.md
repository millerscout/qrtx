```change
name: docs-status-callgraph
status: planning
packages: []
```

## Why

`qrtx docs status` prints counts: packages, contracts, scenarios with no mapped component and the call finder's last run. It cannot show which packages call which, so a reader who sees "calls 14 of 40 packages" has to run `docs gen` and open the architecture to learn where the calls are. The status should be able to print the call graph itself as a diagram.

## User request

"docs status call graph" from the list of next steps; asked "Status output as a diagram" when the plan asked what it should show, so `docs status` gives the graph as a diagram and not only as text.

## Acceptance

- `qrtx docs status --graph` prints a Mermaid flowchart of the in-repo packages, one edge per package that calls another, and the count of edges.
- `qrtx docs status` without the flag prints what it prints today, byte for byte.
- A package with no call to or from another package is left out of the graph and counted on one line.
- The graph is limited to 60 edges and says how many it left out.

## Requirements

- Q1 `docs status --graph` SHALL print the syntactic call graph of the repository as Mermaid text after the status lines.
- Q2 `docs status` without `--graph` SHALL print the status it prints today.
- Q3 The graph SHALL show at most 60 edges, ranked by how many packages import the callee, then by path, and SHALL print the number of edges left out.
- Q6 The graph SHALL leave out the packages with no call to or from another package and SHALL print how many it left out.
- Q4 The graph SHALL not write a file, a wiki page or the docs state, so status stays read-only.
- Q5 The graph output SHALL be byte-identical across runs on the same tree.

## Scenarios

- S1 (Q1) WHEN `docs status --graph` runs in a repository where `a` calls `b` and `b` calls `c` THEN the output has a Mermaid block with the nodes `a`, `b`, `c` and the edges `a --> b`, `b --> c`, followed by the lines of Q3 and Q6.
- S2 (Q2) WHEN `docs status` runs without the flag THEN its output is the same as the existing test expects.
- S3 (Q3) WHEN the repository has 100 call edges THEN the graph has 60, those into the callees with the most importers (ties by path), and a line `40 edges left out`.
- S7 (Q6) WHEN 3 of 20 packages have no call to or from another THEN the graph has the other 17 and a line `3 packages without calls`.
- S4 (Q4) WHEN `docs status --graph` runs THEN no file of the repository or the wiki changes.
- S5 (Q5) WHEN it runs twice THEN both outputs are identical.
- S6 (Q1) WHEN the repository has no Go package THEN the status prints `call graph: no packages` and exits 0.

## Decisions

- D1 The graph is computed on the call with the syntactic finder, which is fast. Rejected: the type-checked finder because status is a quick command and the type-checked one needs a loadable module; the architecture page keeps the type-checked graph.
- D2 The output is Mermaid text on stdout. Rejected: an SVG file because status writes nothing (Q4), and a reader can paste Mermaid into the wiki or a terminal viewer.
- D3 A flag, `--graph`, and not the default. Rejected: always printing it because the status output is read by hooks and has a fixed shape.
- D4 The 60-edge limit ranks edges by the number of importers of the callee, then by path. Rejected: ranking by call count because `GoPackage.Calls` keeps only the first function called per package, not a count, and alphabetical because it would cut the busiest packages by chance.

## Risks

- A hook that parses the status output breaks → D3 keeps the default output unchanged and S2 covers it.
- The syntactic finder names a call that the type-checked graph does not → the output says which finder made it.

Deploy: n/a (a read-only flag).

Rollback: n/a (nothing persists).

## Observed

- `src/core/cli/docs.go` `runDocsStatus` takes no argument (`docs status: takes no arguments`) and prints the wiki mode, the docs state and the wiki pages.
- `src/core/docs_arch.go` `scanGoPackages` takes a call finder and fills `GoPackage.Calls` with a called package and its first function.
- `src/core/docs_state.go` keeps only counts and the type-checked finder's last run, no edges.
- Existing docs the tasks use: `docs/diagrams.md` and `CHANGELOG.md`.
- Names this change adds, not yet in the repository: `CallGraphMermaid`, `TestCallGraphMermaid`.
- `TestDocsStatus` already exists in `src/core/cli/docs_test.go` and checks today's status output; S2 reuses it, and task 1.2 adds the `--graph` cases to it.

## Assumptions

- The syntactic finder runs in under two seconds on this repository; task 1.2 times it and records it.

## Non-goals

- Storing the graph between runs.
- A graph of functions.

## Deferred

- None.

## Tasks

### Phase 1 The graph flag review

- [ ] 1.1 In `src/core/docs_arch.go` add `CallGraphMermaid` that renders the edges of `[]GoPackage` limited to 60 by importers of the callee, then path; verify: `go test -run TestCallGraphMermaid ./src/core`; covers S1,S3,S5,S6,S7
- [ ] 1.2 In `src/core/cli/docs.go` accept `--graph` in `runDocsStatus` and print the graph after the status; verify: `go test -run TestDocsStatus ./src/core/cli`; covers S2,S4
- [ ] 1.3 Update the usage line, `docs/diagrams.md` and `CHANGELOG.md`; verify: `go test -run TestDocsStatus ./src/core/cli`; covers S2

## Validate

- [ ] V1.1 `go test -run TestCallGraphMermaid ./src/core` covers S1,S3,S5,S6,S7
- [ ] V1.2 `go test -run TestDocsStatus ./src/core/cli` covers S2,S4

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-status-callgraph`.
- C2 Rule 2 → the implementing PR archives the change.
- C3 Rule 3 → Validate names the tests of this change.
- C4 Rule 4 → the Edit tool, nothing chained with a test or commit.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the change adds no folder.

## Review

- R1 D4,S3 the first draft ranked by call count, but `GoPackage.Calls` in `src/core/docs_arch.go` holds the first function per called package, not a count → D4 ranks by the callee's importers.
- R2 A3,S7 the acceptance left out packages without calls but no scenario proved it → Q6 and S7 added.
- R3 Q4,D2 stdout Mermaid and a read-only status agree → not a conflict because nothing writes.
- R4 task 1.1,Q3 task 1.1 said ranking by call count while Q3 and D4 rank by importers → task 1.1 says importers, then path.
- R5 S1,Q3,Q6 S1 said the output ends with the block while Q3 and Q6 add lines after it → S1 now says the block is followed by those lines.
- R6 S2,Observed `TestDocsStatus` already exists in `src/core/cli/docs_test.go` → S2 reuses it, and the Observed section no longer lists it as new.
