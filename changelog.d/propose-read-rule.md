### Changed

- **Planning sessions read by range** (change `propose-read-rule`): `/sdd-propose` now has the same source-reading rule as `/sdd-apply`. Run `qrtx install` to refresh the installed skills.
- **Rotation shares** (change `propose-read-rule`): `session_rotate_at` and `session_rotate_at_phase` accept a share of the compaction point, such as `55%`, and `0%` turns their lines off. `qrtx config` shows a share as `N%`.

### Fixed

- **Percentage read as tokens** (change `propose-read-rule`): a value such as `session_rotate_at_phase: 78` now means 78% of the compaction point, not 78 tokens. Any value from 1 to 100 is read as a share.
