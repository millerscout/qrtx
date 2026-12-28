### Added

- **Wait for blockers** (change `wait-for-blockers`): `qrtx change wait --change <slug> [--timeout <minutes>]` prints the blockers of a change that have not landed and exits 0 when none is open, 1 while one is, 2 when it cannot tell. A blocker has landed when its card is closed or its change is archived on origin's default branch. `/sdd-apply` stops while a blocker is open, `qrtx change chain` waits for it before it starts the build session, and `qrtx change finish-propose` warns when overlapping changes have no `blocks` link. See [sync.md](docs/sync.md).
