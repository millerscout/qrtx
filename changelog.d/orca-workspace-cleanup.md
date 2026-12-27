### Added

- **Remove an Orca workspace on cleanup** (change `orca-workspace-cleanup`): when Orca lists the worktree, `qrtx change cleanup <slug>` removes it with `orca worktree rm --run-hooks`, so it leaves Orca's sidebar and the archive script of `orca.yaml` runs. It refuses while Orca shows an agent at work there, and uses `git worktree remove` as before when Orca cannot be asked.
