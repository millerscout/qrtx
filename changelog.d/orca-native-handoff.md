### Added

- **Orca steps for the handoff** (change `orca-native-handoff`): with `handoff_in_app: true` inside an Orca session, `qrtx change handoff` prints the steps by which the agent starts the next session as a chat (`orca agent launch`) and names it `<slug> · build` or `· validate`; the old session stays open, because Orca cannot close one. For `--role validate` a last step links the worktree to its PR with `orca worktree set`. New key `handoff_effort` (`low` to `max`, default `off`) adds `--effort` to the launch lines and steps when a model is named. See [docs/orca.md](docs/orca.md).

### Changed

- The `orca agent launch` line that `qrtx change handoff` prints now pins `--surface chat`.
