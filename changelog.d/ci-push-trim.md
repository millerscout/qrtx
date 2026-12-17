### Changed

- A push to `main` no longer repeats the `test`, `e2e` and `keychain` jobs that the pull request already ran; it runs `race`, `fuzz` and the changelog check. This saves five test jobs, two e2e jobs and three keychain jobs (one macOS, one Windows) per merge. Two pull requests that merge cleanly but break each other now show up in `race` on `main` rather than in `test`.
