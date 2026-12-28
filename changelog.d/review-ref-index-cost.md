### Changed

- **Faster review index** (change `review-ref-index-cost`): `buildRefIndex` lists dotted identifiers and quoted literals with byte scans instead of two regular expressions, so `verify`, `finish-propose` and `finish-apply` are faster on plans that name symbols. Measured on a plan with eight review lines: 12 in-process runs, median about 140 ms before and about 87 ms after, with the same index (compared on every line of the repository). Nothing is stored.
