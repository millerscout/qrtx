### Added

- **A card for every change, made when the change begins** (change `auto-card-all-backends`): on a hosted tracker, `qrtx change new <slug>` now creates the card, links it under `issues:` and starts it, and `qrtx change finish-propose` does the same for a change that has none, so the board shows To Do → In Progress → In Review → Done without `qrtx tracker card`. The file backend, `tracker.auto_card: false`, a change that already links an issue and a slug whose card is finished make no card, and a tracker that is down only warns (`qrtx tracker card <slug>` retries). The Kaneo, Planka, Jira and GitHub plugins each have a test of the whole flow against their fake API.

### Changed

- **GitHub refuses `tracker.review_status`** (change `auto-card-all-backends`): a GitHub issue has no status to hold a review stage, so the setting used to behave as "started". `qrtx tracker setup` and `qrtx tracker check` now stop with a message saying so; remove the line to carry on.
- **`/sdd-propose` no longer runs `qrtx tracker card` first** (change `auto-card-all-backends`): `change new` makes the card, and `tracker card` stays as the retry. Projects with the skills installed keep their old text, which still works; `qrtx init` refreshes it.
