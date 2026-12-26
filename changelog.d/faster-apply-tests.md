### Changed

- **Less waiting in `/sdd-apply`** (change `faster-apply-tests`): the skill now says to anchor `-run` filters and add `-short` while iterating, to write docs and ticks while the critic reads, and to run the whole-tree check once, after the last code edit; `/sdd-archive` does not repeat a whole-tree run that already passed. The two animated-image tests of `docs gen` and `docs publish` (48s together) are skipped under `go test -short`; CI still runs them. Run `qrtx skills refresh` to get the new skill text.
