### Added

- **`qrtx update` brings every project up to date** (change `sync-projects`): it refreshes the sdd skills already installed in a project, asks about each `.sdd.yaml` option not set yet, and updates the plugins once. `qrtx update --all` covers every project qrtx remembers (added by `init`, `skills install`, `skills refresh` and `update`), `--list` shows which are behind, and `--dry-run` writes nothing. After a foreground `self-update`, one line says how many other projects are behind.

### Changed

- **`skills refresh` writes through a symlinked skill that stays inside the project** (change `sync-projects`): a link that leads outside the project, or nowhere, is skipped with the reason. The stamp is now rewritten only when it changes.
