### Changed

- **`skills refresh` asks about `pr_sync`** (change `pr-sync-in-skills-refresh`): when `.sdd.yaml` does not set it, `qrtx skills refresh` now asks whether to bring the branch up to date with the default branch before a PR (`off`, `rebase` or `merge`; a blank answer is `off`) and appends the answer. Run `qrtx skills refresh` to be asked.
