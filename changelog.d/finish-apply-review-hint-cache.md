### Changed

- **Faster review hints** (change `finish-apply-review-hint-cache`): `symbolUse.match` checks that a line contains the symbol's name before it runs the call patterns, so `verify`, `finish-propose` and `finish-apply` spend less time on plans that name symbols. Measured on a plan with eight review lines: 12 in-process runs, median about 400 ms before and about 142 ms after, with byte-identical review packets on five plans. Nothing is stored.
