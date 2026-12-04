# Phase release cut script

- [ ] 1.1 Write `scripts/release-cut.sh` with `--dry-run`: skip unless origin/main's tip is the sha, an `## Unreleased` heading exists, it has a `- ` bullet and a version heading exists; else rewrite the top and commit `Release vX.Y.Z` as the bot, tag it; never push. covers S1,S2,S3,S4,S8. verify: `go test . -run ReleaseCut`
- [ ] 1.2 Add `release_cut_test.go` using the `relRepo` helpers in `release_tag_test.go`: S1, S2, S3, S4, S5 and S8 in a temp repo with a bare origin. covers S1,S2,S3,S4,S5,S8,S9. verify: `go test . -run ReleaseCut`
