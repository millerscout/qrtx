### Fixed

- **No more "run: qrtx init" when the global skills apply** (change `update-init-hint`): `qrtx update`, `qrtx update --all` and `qrtx skills refresh` in a directory without project sdd skills now say the global ones in the Claude config dir apply there, instead of suggesting `qrtx init`. Without global skills, and for a directory named in `qrtx update <dir>`, the hint is unchanged.
