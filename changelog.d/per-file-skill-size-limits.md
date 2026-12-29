### Changed

- The size test for the `sdd-propose` and `sdd-apply` skills now holds one limit per skill (27,500 B and 19,000 B) instead of one sum for both, so a change to one skill no longer fails CI because the other used the margin.
