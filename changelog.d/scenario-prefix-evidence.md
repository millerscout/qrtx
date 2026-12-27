### Fixed

- **Scenarios with text before `WHEN` are read** (change `scenario-prefix-evidence`): a line such as `S2 (Q1) MODIFIES old/S1 WHEN … THEN …`, or one with a comma after `WHEN` or `THEN`, now gets evidence, shows in the BDD view and is exported by `qrtx docs features`. This reverses the `gherkin-export` promise that a `MODIFIES` line is not exported, so a committed `features/*.feature` file of such a change fails `qrtx docs features --check` until you regenerate it with `qrtx docs features`. Past runs are not backfilled: run the check again to record it.
