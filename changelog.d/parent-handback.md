### Changed

- **The session that hands off takes the PR back** (change `parent-handback`): with `handoff_in_app: true`, the planning-to-build and build-to-validate handoffs now run `qrtx change handoff --delegate`. The starting session stays open as the parent, the new session hands its PR back to it, and the parent follows CI, lands the card and archives the child. A handoff for a full context archives the old session as before. Run `qrtx update` to get the new skills.
