### Changed

- **Cheaper review hints and contract scan** (change `perf-hot-paths`): `qrtx change review-packet` runs its per-symbol regexps only on lines that contain the symbol, `roadmap` parsing builds its constant regexps once, and `FindContractPackages` walks with `filepath.WalkDir`. Output is unchanged. Three other suspected hot spots (the text-index fallback, the repeated repo walks and the git calls) were measured and left alone.
