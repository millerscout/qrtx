### Added

- **One PR or one per phase** (change `pr-mode`): set `pr_mode: change` (the default) or `pr_mode: phase` in `.sdd.yaml`. `qrtx change propose-context` prints it; `/sdd-propose` plans phases that merge alone in `phase` mode, and `/sdd-apply` opens a PR per phase.
