### Added

- **`docs status --graph`** (change `docs-status-callgraph`): prints a Mermaid flowchart of the packages that call each other, after the usual status lines, with no docs state and no write. At most 60 edges are drawn, the ones into the most imported packages first, and the output says how many edges and how many packages without calls were left out. `docs status` without the flag is unchanged.
