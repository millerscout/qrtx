### Added

- **`qrtx workspace start <slug>`** (change `orca-workspace-start`): one command you run opens Orca and starts a Claude agent on a change, in the checkout that holds it or in a new workspace on branch `<slug>` with the `orca.yaml` setup run. It refuses when another live session claims the change or an agent is at work there, and `--dry-run` shows what it would do.
