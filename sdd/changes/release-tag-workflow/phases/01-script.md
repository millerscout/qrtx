# Phase release script

- [ ] 1.1 Write a Go test in the root package that builds throwaway git repos and runs the release script against them: a dating commit, an `Unreleased` top, an existing tag, a later commit, a merge-commit dating, a malformed heading, a lower version, a malformed heading left on top, the latest release rerun; it fails because the script does not exist. verify: `go test . -count=1` fails before 1.2. covers S1,S2,S3,S4,S6,S7,S11,S12
{: id="phase-01-task-1"}
- [ ] 1.2 Write `scripts/release-tag.sh`: read the top `## ` heading of `CHANGELOG.md` at the sha; in this order: skip (exit 0, notice) for an existing tag, `Unreleased`, or a sha that is not the oldest `--first-parent` commit that gained the heading; fail naming the heading when it is malformed or not above the highest `vX.Y.Z` tag; otherwise create the annotated tag `vX.Y.Z` on the sha under the `github-actions[bot]` identity. `--dry-run` prints the version it would tag and creates nothing. verify: `go test . -count=1`. covers S1,S2,S3,S4,S6,S7,S11,S12
{: id="phase-01-task-2"}
