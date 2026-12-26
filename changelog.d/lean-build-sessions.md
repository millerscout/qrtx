### Added

- **A builder agent to try** (change `lean-build-sessions`): `qrtx install` writes `agents/qrtx-builder.md`, an agent with only file, search and shell tools, and a project that sets `apply_builder: phase` has `/sdd-apply` hand each phase to it. It is off by default and unmeasured: nothing shows yet that it saves context or money.

### Changed

- **Rotation lines after any edit** (change `lean-build-sessions`): `sync rotate --hook` now gives the due line after an edit of any file of the project, not only of the change's own files, and stays silent for calls made by an agent inside the session.
- **Leaner apply sessions** (change `lean-build-sessions`): `/sdd-apply` now reads source by search and line range, lists in the handoff Notes where the next phase looks, and says that a go-ahead which named archiving covers archiving each child that hands back and a session replaced for a full context (with `handoff_in_app` on). Run `qrtx skills refresh` to get the new skill text.
- **Newer default model for the handoff session** (change `lean-build-sessions`): an unset `handoff_model` now names `claude-sonnet-5-6`.
