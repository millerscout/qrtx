### Added

- **Animation by default** (change `docs-animate-config`): `docs.animate` in `.sdd.yaml`, a list of `local`, `wiki`, `gif`, `apng` and `webp`, makes `qrtx docs gen`, the publish at archive and `docs publish --retry` animate without flags. Flags add to the list, `docs gen --no-animate` leaves it out, and a bad value is reported by its key. `docs/config.md` now lists it and `docs.default_diagram`.
