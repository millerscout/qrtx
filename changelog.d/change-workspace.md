### Added

- **A busy folder gets its own workspace** (change `change-workspace`): inside Orca, a `change handoff --delegate` build from a folder where other work runs now moves the change to a workspace on branch `<slug>` with `qrtx workspace move <slug>` before anything starts. A free folder builds as before, and `--here` builds in the folder anyway. Run `qrtx update` for the skills.
- **`cleanup_ignore`** (change `change-workspace`): list ignored build output in `.sdd.yaml` so that `change cleanup` can remove a merged workspace that holds it.

### Changed

- **Root and chain steps name the change's folder** (change `change-workspace`): their checks, handoffs and `change chain` run there, and the chain's workers start in that folder whatever folder the caller is in.
