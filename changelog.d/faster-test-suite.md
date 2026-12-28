### Changed

- **The apply and archive skills run the project's local check, not the whole suite** (change `faster-test-suite`): `sdd-apply` and `sdd-archive` now follow the check the constitution or contributor docs name, and do not run a suite those documents leave to CI. Run `qrtx update` to get the new skills.
- **Testing qrtx no longer loads the machine** (change `faster-test-suite`): `go run ./scripts/shorttest` now tests only what differs from `origin/main`, under a load cap; `-all` keeps the old whole run. CI names the slowest tests of every pull request, and the change cleanup tests build their git repositories once.
