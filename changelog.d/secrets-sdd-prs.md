### Changed

- **The secret scan now covers plan-only pull requests** (change `secrets-sdd-prs`): the `gitleaks` scan moved from a job of `ci` to its own `secrets` workflow, which has no path filter, so a pull request that touches only `sdd/` is scanned too.
