### Changed

- **A finished chat stays open until the merge** (change `finish-before-close`): `qrtx orca close-self` now takes `--change <slug>`, which closes only once origin's default branch holds the archive of the change and otherwise says what is pending, or `--handed-off` for a chat whose change goes on in another session. A bare call closes nothing. `change chain` releases the chat that finished a change only once it is merged. Run `qrtx update`, then `qrtx install`.
