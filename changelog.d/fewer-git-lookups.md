### Changed

- **Faster hooks and sync daemon** (change `fewer-git-lookups`): qrtx asks git where the repository is once per process instead of before every use of its state folder, which on macOS cuts up to about half of what a sync hook or `qrtx tracker list` takes. A running daemon may take up to 30 seconds to notice a changed git setting.

### Fixed

- **A project opened through a symlink to a repository subfolder** (change `fewer-git-lookups`): it now uses that repository's state folder; before, every sync command warned and kept no state. In the rare case where the old path led into another repository's `.git`, run `qrtx tracker outbox` before updating: entries queued there stay there.
