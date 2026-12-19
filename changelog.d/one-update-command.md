### Changed

- **`qrtx update` updates everything** (change `one-update-command`): one run installs the latest qrtx over this binary, refreshes a complete global Claude Code install (skills, hooks, permissions, note), refreshes the current project (`--all`: every remembered one) and updates the plugins, with one result line per step. After a binary replace the new binary runs the rest. A step that cannot run is skipped with its reason and the others still run; a config dir that is not a complete install is left alone, and the global install step ends with the same check as `qrtx install --check`, failing the step when a part is missing or stale. New flags: `--check`, `--auto`, `--quiet`, `--no-binary`, `--no-install`. Outside a project a bare `qrtx update` is no longer a failure. The background check now runs `update --check --quiet` (or `update --auto --quiet` with `auto on`), and the notice ends with `run: qrtx update`.

### Removed

- **`qrtx self-update`** (change `one-update-command`): run `qrtx update` instead; `self-update` now exits non-zero with `self-update was removed; run: qrtx update`. The upgrade to this release is the last run of the old `qrtx self-update`, because the older binary's `update` has no binary step.
