### Added

- **Model for the handoff session** (change `handoff-session-model`): `qrtx change handoff` now names a model, `claude-sonnet-5-5` by default, in the in-app start step, the `claude` and `orca` launch lines, a `Model:` line and the `model` key of `--json`, so a build or validate session no longer inherits the starting session's model. Set `handoff_model: <id>` in `.sdd.yaml` to change it, or `off` / `inherit` to name none.
