### Added

- **Merged cards close themselves** (change `auto-land-merged`): where `tracker.review_status` is set on a hosted tracker, the sync daemon fetches origin's default branch and moves a card in review to Done once every change it links is archived there. It is on by default, and the first pass also closes the backlog of merged cards. Each close shows in `qrtx sync inbox`; set `tracker.auto_land: false` to turn it off (see `docs/config.md`).
