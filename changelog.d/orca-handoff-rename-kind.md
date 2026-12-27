### Fixed

- **Rename step of the Orca handoff** (change `orca-handoff-rename-kind`): the steps `qrtx change handoff` prints inside Orca told the agent to rename the new session "when the kind is chat", but Orca answers a chat with `outcome.kind` `structured`, so a literal reading skipped the rename. The step now reads `result.outcome.kind` and `result.outcome.sessionId`, renames for `structured` and skips, with one line saying why, for `terminal`, any other kind or a missing session id. See [docs/orca.md](docs/orca.md).
