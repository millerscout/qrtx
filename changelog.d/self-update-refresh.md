### Added

- **Self-update refreshes skills and asks about new options** (change `self-update-refresh`): after an update, or when already up to date, `qrtx self-update` runs `qrtx skills refresh` with the new binary in the current project. It replaces sdd skills that are older untouched copies, keeps ones you edited, and asks about each `.sdd.yaml` option that is not set yet (today `pr_mode`). Run `qrtx skills refresh` yourself any time; `--no-prompt` only lists what is missing.
