### Changed

- **Faster `finish-propose`** (change `finish-propose-single-scan`): `qrtx change finish-propose` computes the review hints of a plan once instead of twice and no longer scans every Go package for a components report it never printed. It prints the same stdout, stderr and exit code, except that a `components:` warning (a failed package scan) no longer appears. `qrtx change propose-context` is unchanged.
