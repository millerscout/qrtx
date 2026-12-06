# Changelog fragments

Add one file here for each change, named after it: `changelog.d/<slug>.md`. Do not edit
`CHANGELOG.md`: two pull requests that both add a line under `## Unreleased` conflict, and two
that each add a file do not.

A fragment holds what you would have written under `## Unreleased`, and its first line is a
`### ` heading:

```markdown
### Added

- **Short title** (change `<slug>`): what a user sees now, and what to run.
```

Use `### Added`, `### Changed`, `### Fixed` or `### Removed`; a fragment can hold several
headings. Matching is exact: `### added` is another heading.

When a merge releases, `scripts/release-cut.sh` runs `scripts/changelog-collect.sh`. It folds
every fragment into `## Unreleased` (one section per heading, the sections in the order Added,
Changed, Fixed, Removed and then the others, entries of one heading in file-name order),
dates it as the next version, and deletes the fragments in the release commit. This file is
never collected.

The `changelog` job of `ci` runs `scripts/changelog-collect.sh --check` on every pull request, so a
bad fragment fails there, with its file name, instead of stopping the release. To check a fragment
before you push, run the same command yourself. A fragment
that is empty, does not start with a `### ` heading that has text, holds a `## ` line, or has no
bullet stops the release and names the file. Entries are not deduplicated.

For a hand-dated release (a minor or major version), run `scripts/changelog-collect.sh` first,
then rename `## Unreleased` to the dated heading; the pull request carries the deletions.
