### Added

- **A pull request checks its changelog fragments** (change `changelog-ci-check`): the `ci` workflow has a `changelog` job that runs `scripts/changelog-collect.sh --check`. A fragment that is empty, has no `### ` heading, holds a `## ` line or has no bullet now fails the pull request with the file named, where it used to stop the release of main. The job writes nothing, and a pull request with no fragment passes. A test fails if the job is removed from `ci.yml`.
