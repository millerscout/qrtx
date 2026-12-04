# Phase heading choice

- [x] 1.1 In `scripts/release-tag.sh` pick the first `## ` heading that is not `## Unreleased`, and keep the later checks; print `skip:` when there is none. covers S1,S2,S3,S4,S6,S7. verify: `go test . -run ReleaseTag`
- [x] 1.2 Extend `release_tag_test.go` with a dated heading under `## Unreleased` (tags once, later commit skips), Unreleased over tagged headings, Unreleased alone, a malformed heading under Unreleased, and trailing spaces after Unreleased. covers S1,S2,S3,S4,S5,S7. verify: `go test . -run ReleaseTag`
- [x] 1.3 Archive the change in this PR with `qrtx change archive release-tag-version-heading --run-validate`. verify: `qrtx change status --change release-tag-version-heading`
