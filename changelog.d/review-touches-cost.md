### Changed

- **Faster caller search in review hints** (change `review-touches-cost`): the review hints check a line for the symbol's call pattern before they ask whether it is a definition, so `verify`, `finish-propose` and `finish-apply` are faster on plans that name symbols. Output is unchanged.
