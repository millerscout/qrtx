### Changed

- **`docs gen` reads Go modules below the repository root** (change `docs-nested-go-module`): in a repository with no `go.mod` at the root, such as a web project with its Go module in `workers/dss`, the architecture page now draws the imports and calls between that module's packages, and `--callgraph types` loads each module from its own directory instead of failing with "no package of the module could be loaded". A repository with a root `go.mod` is unchanged. Run `qrtx docs gen` to rewrite the pages.
