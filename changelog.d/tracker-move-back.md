### Added

- **Move a card by hand** (change `tracker-move-back`): `qrtx tracker move <ref>... --to <status>` sets cards to a board status, so a card can go back to Planned without dragging it on the board. `--to` also takes `backlog`, `unstarted`, `started`, `completed` or `canceled`; the `file` and `github` backends take only those.
