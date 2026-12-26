### Fixed

- **`tracker.mirror` no longer switches a global rule off** (change `global-tracker-defaults`, follow-up): `qrtx config set tracker.mirror` and `init --set tracker.mirror=…` wrote a `tracker:` block holding only `mirror`, which made a repository stop using its `trackers.yaml` rule without a word. They now refuse while a rule is in force and say to set `mirror` in the rule.
