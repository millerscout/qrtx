### Changed

- **Faster review sources** (change `review-source-load-cost`): the review hints read the repository's source files and parse its Go files on every core instead of one at a time, and parse the text already read instead of reading each Go file a second time, so `verify`, `finish-propose` and `finish-apply` are faster on plans that name symbols. Measured on a plan with eight review lines, alternated with the previous build: median about 154 ms before and about 103 ms after, with the same file list and definitions (compared with the sequential code). Nothing is stored.
