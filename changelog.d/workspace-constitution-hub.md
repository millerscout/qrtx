### Added

- **Shared rules for several repositories** (change `workspace-constitution-hub`): a `workspace:` block in `.sdd.yaml` makes qrtx read a lock file in the repo (`sdd/workspace-constitution.lock.md`) as a second constitution. Its rules are named `<name>/Rule N`, and plans cite them that way; `finish-propose` fails when the lock is missing and warns when a lock with a header was edited by hand or is stale. See `docs/workspace-lock.md`.

### Fixed

- **Rule citations pick the longest name**: when a plan's Constitution line matched several rules, the choice compared the rule's full title length instead of the matched name's, so a longer name did not always win.
