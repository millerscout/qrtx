### Added

- **A held change is skipped** (change `claim-aware-next`): `qrtx change list --claims` and `claimed_by` in `qrtx change status` show which other live session holds a change, with its Orca chat id and title. `/sdd-propose` claims `<slug>/plan` while it plans, and `/sdd-apply` and the CLAUDE.md block skip held changes when asked for the next one. Run `qrtx update`, then `qrtx install`.
