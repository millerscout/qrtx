### Fixed

- **`qrtx update --list` no longer calls a project without skills "behind"** (change `update-list-no-skills-label`): a remembered project that holds none of the sdd skills, so the global ones apply, was listed as `<path> - behind`, although `update --all` skips it and the "older skills" notice does not count it. It is now listed as `<path> - global`. Projects with skills keep `behind` and `current`.
