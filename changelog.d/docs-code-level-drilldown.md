### Added

- **A package box opens the files of the package** (change `docs-code-level-drilldown`): in the generated architecture, a package box opens a code diagram with one box per non-test Go file, labelled `(n) file.go` with `n` its exported top-level names, and no wires. A package of more than 12 files shows 11 boxes and an `N more files` box. `docs gen` draws these for the 60 most imported packages (ties by path), says how many it left out, and lists the links in the wiki under the architecture diagram. A package whose files do not parse no longer stops `docs gen`: it stays in the diagram with a warning and gets no code diagram. Regenerate with `qrtx docs gen`; the architecture page and its wiki page grow by the code diagrams.

### Fixed

- **`docs gen` no longer stops on two directories that differ only by `-`, `_` or `.`** (change `docs-code-level-drilldown`): `src/core-cli` and `src/core_cli` gave their boxes the same id and the run ended with `duplicate node id`; the boxes now get a numeric suffix. A file whose import block does not parse costs only its own imports and is named in a warning, where it used to stop the whole run.
