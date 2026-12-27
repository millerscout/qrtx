### Changed

- **`qrtx workspace start` always starts the agent as a chat** (change `orca-surface-chat`): `orca agent launch` and `orca worktree create` now carry `--surface chat`, so an Orca set to open agents in terminals no longer leaves a bare shell tab for the agent. When Orca falls back to a terminal anyway, the start still succeeds and says so in one line. The `orca.yaml` setup tab of a new workspace is unchanged. See [docs/orca.md](docs/orca.md).
