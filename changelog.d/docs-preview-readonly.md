### Added

- **Read-only docs preview for planning** (change `docs-preview-readonly`): `qrtx docs preview` lists the pages `docs gen` would write, prints one page (`--page`, Mermaid blocks cut to 40 lines unless `--full`) or one diagram (`--diagram <id>`), and renders a spec you are drafting (`--spec <file|->`), and it writes nothing. `qrtx docs lint` reads a spec from stdin (`-`) and takes `--hand` for the hand-written limits. The `/sdd-propose` skill lists the commands that are safe while planning and the ones that write. To get it, update the binary with `qrtx self-update` once released, then run `qrtx skills install --force` to refresh the installed skill text.

### Fixed

- `qrtx docs status` no longer creates the wiki folder when it does not exist yet.
