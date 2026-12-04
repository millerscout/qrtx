# Phase workflow and docs

- [ ] 2.1 Extend `.github/workflows/release-tag.yml`: after the tag step, run `scripts/release-cut.sh "$SHA"`, for `workflow_run` events only, then `git push --atomic origin HEAD:main refs/tags/$tag`; nothing writes otherwise. covers S6,S7. verify: `go test . -run ReleaseTag` and `actionlint`-free read of the file; manual V1.3
- [ ] 2.2 Rewrite the Releasing section of `CONTRIBUTING.md` (keep `## Unreleased` above a hand-dated heading; manual fallback after a failed cut) and add a `CHANGELOG.md` entry under Unreleased. covers S5. verify: `grep -n "release-cut" CONTRIBUTING.md`
- [ ] 2.3 Archive the change in this PR with `qrtx change archive auto-release-on-merge --run-validate`. verify: `qrtx change status --change auto-release-on-merge`
