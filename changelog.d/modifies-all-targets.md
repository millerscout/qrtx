### Fixed

- **Every `MODIFIES` target is hidden** (change `modifies-all-targets`): a promise that says `MODIFIES a/S4 and a/S6` now hides both older promises in the `existing_behaviour` section of `propose-context`, not only the first. Lists joined by commas or `and` work, also with the slug left out after the first (`a/Q2 and S3`). A `D<n>` target hides nothing, because contracts hold no decisions.
