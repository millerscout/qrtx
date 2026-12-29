### Fixed

- **A build reports back inside Orca** (change `orca-report-to-root`): after a `--delegate` handoff the chat you planned in stays open as the root, the started session sends it a report with `orca agent send`, and that session closes only when the root sends `CLOSE: <slug>`. Run `qrtx update` to refresh the installed skills.
