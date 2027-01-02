### Added

- **`cleanup_ignore` in `qrtx config`** (change `cleanup-ignore-setting`): `qrtx config set cleanup_ignore target/,dist/` writes the list of ignored paths that `change cleanup` deletes with a merged worktree; `config get` shows it and `config unset` removes it.

### Changed

- **Cleanup refusal names the setting** (change `cleanup-ignore-setting`): a worktree refused for ignored files now says how to list them with `qrtx config set cleanup_ignore`, and that listed files are deleted without asking.
