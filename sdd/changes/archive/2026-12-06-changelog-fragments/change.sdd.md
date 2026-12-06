```change
name: changelog-fragments
status: complete
packages: []
```

## Why

Every pull request adds its bullet under `## Unreleased` in `CHANGELOG.md`, so any two open pull requests edit the same few lines and the second to merge conflicts, as the status call graph, the opens hardening and `file-symbol-graph` did on the same day. The conflict is only about where the bullet goes, never about what it says. If each change adds its own file and the release step folds those files into the changelog, two pull requests never touch the same line and the release still reads as it does today.

## User request

"there's a smarter way to push things on change log? it always bring conflicts like that", then "Plan the changelog fragments change": one fragment file per change in place of an edit to `CHANGELOG.md`, collected into the changelog by the release step.

## Acceptance

- A change adds `changelog.d/<slug>.md` and does not edit `CHANGELOG.md`; two such changes merge with no conflict.
- When a merge releases, `CHANGELOG.md` gets one dated section holding the entries of every fragment, grouped under `### Added`, `### Changed`, `### Fixed` and the other headings the fragments use, and the fragments are removed in the same release commit.
- A repository state that releases today still releases: a bullet written directly under `## Unreleased`, and a hand-dated heading, work as before, and a hand-dated release also collects the fragments.
- `CONTRIBUTING.md` tells a contributor to add a fragment.

## Requirements

- Q1 `scripts/release-cut.sh` SHALL count a fragment as an entry, so a merge with a fragment and an empty `## Unreleased` releases; a `CHANGELOG.md` with no `## Unreleased` heading still skips, fragments or not.
- Q2 `scripts/changelog-collect.sh` SHALL fold the legacy `## Unreleased` body and every fragment into `## Unreleased` of `CHANGELOG.md` in place: lines before any `###` stay on top, then the sections in the order Added, Changed, Fixed, Removed and any other heading in first-seen order, entries of one heading in file-name order with the legacy entries first, and the folded text appearing once, under the dated heading only; entries are not deduplicated.
- Q3 A heading SHALL be the `### ` line with a trailing `\r` and trailing spaces removed, compared case-sensitively, and the first spelling seen SHALL be the one written.
- Q4 The cut SHALL run the collector, then date the section as today, and delete the collected fragments in the same release commit; the commit and the tag exist only in the local clone until the workflow's atomic push succeeds, so a rejected push leaves the fragments on main.
- Q5 A merge with no bullet under `## Unreleased` and no fragment SHALL release nothing, as today.
- Q6 A fragment that does not start with a `### <Heading>` line with text, is empty, has a `## ` line or has no bullet, SHALL stop the collector with a message that names the file and SHALL change nothing; `--dry-run` of the cut SHALL run the same check before it prints `cut vX.Y.Z`.
- Q7 A fragment SHALL be a file `changelog.d/*.md` other than the exact name `README.md`; any other file of that folder is ignored.
- Q8 `qrtx change finish-apply` SHALL not report a file under the top-level `changelog.d/` as a changed file that no task names, and SHALL still report a `README.md` elsewhere.
- Q9 The result SHALL be deterministic and SHALL keep the line ending of the `## Unreleased` line: the same tree always gives the same `CHANGELOG.md`.
- Q10 A hand-dated release SHALL be possible with fragments present: running the collector before the heading is renamed folds them into the section being dated.

## Scenarios

- S1 (Q1) WHEN `## Unreleased` is empty and `changelog.d/a.md` holds `### Added` and one bullet THEN the cut prints `cut v0.9.1` and the dated section holds that bullet under `### Added`.
- S2 (Q2) WHEN two fragments `a.md` and `b.md` both hold `### Added` and `b.md` also holds `### Fixed` THEN the dated section has one `### Added` with the bullet of `a.md` then the one of `b.md`, then one `### Fixed`.
- S3 (Q2) WHEN `## Unreleased` holds `### Changed` with a bullet and a fragment holds `### Added` THEN `### Added` comes before `### Changed`, and a bullet written directly under `## Unreleased` with no heading stays above both.
- S4 (Q3) WHEN one fragment writes `### Added ` with a trailing space and another `### Added` THEN there is one `### Added` section, spelled as the first.
- S5 (Q4) WHEN the cut succeeds THEN the release commit deletes the collected fragments, keeps `changelog.d/README.md`, and each entry appears once under the dated heading and not under the fresh `## Unreleased`.
- S6 (Q4) WHEN the push of main and the tag is rejected, with the fragment tracked THEN the fragment is still in `changelog.d/` on the remote main.
- S7 (Q5) WHEN `## Unreleased` has no bullet and `changelog.d/` has only `README.md` THEN the cut prints `skip: Unreleased has no entry` and exits 0.
- S8 (Q1) WHEN `CHANGELOG.md` has no `## Unreleased` heading and a fragment exists THEN the cut prints the existing skip about the heading and exits 0.
- S9 (Q6) WHEN a fragment has no `### ` heading as its first line THEN the collector and the cut exit 1 naming that file, and no file and no tag changed.
- S10 (Q6) WHEN `release-cut.sh --dry-run` runs with that bad fragment THEN it exits 1 and prints no `cut v`.
- S11 (Q7) WHEN `changelog.d/` holds `README.md`, `notes.txt` and `readme.md` only THEN the cut collects nothing.
- S12 (Q8) WHEN a change adds `changelog.d/x.md` and `docs/README.md` and no task names either THEN `finish-apply` prints no `diff check:` line for the first and one for the second.
- S13 (Q9) WHEN the changelog has CRLF line endings THEN the collected lines end with CRLF too, and two runs from the same tree are identical.
- S14 (Q10) WHEN a contributor runs the collector and then renames `## Unreleased` to a dated heading THEN the same pull request carries the fragment deletions, and `release-tag.sh` tags that heading.
- S15 (Q4) WHEN `release-tag.sh` runs on the release commit THEN it finds the new dated heading and tags it as before.

## Decisions

- D1 One file per change, `changelog.d/<slug>.md`, holding the markdown that would have gone under `## Unreleased`, starting with a `### <Heading>` line. Rejected: `.gitattributes` `CHANGELOG.md merge=union` because it keeps both sides but duplicates and misorders `### Added` headings and hides a real mistake; and generating entries from the archived change because archived plans are written for reviewers, not for a release note.
- D2 The collector is a bash and awk script, `scripts/changelog-collect.sh`, called by `scripts/release-cut.sh` and by hand. Rejected: a `qrtx` subcommand because `release-cut.sh` runs in a CI clone that does not build `qrtx`, and the script is already bash.
- D3 The collector rewrites `## Unreleased` in place and removes the fragments, then the unchanged dating step runs; the legacy body and the fragments share one heading order. Rejected: appending the fragments after the legacy body as extra sections because that repeats `### Added` twice in one release, and a second collection path inside the dating awk because a hand-dated release needs the same fold (Q10).
- D4 The collector deletes the fragments it folded, and the cut stages `CHANGELOG.md` and, when it folded a fragment, the folder with `git add -A -- changelog.d`, so the deletions land in the release commit (the pathspec fails when no `changelog.d` exists anywhere, which the existing release tests hit); a hand-dating pull request carries the same deletions. `release-cut.sh` finds the collector next to itself with `$(dirname "${BASH_SOURCE[0]}")`, because the release tests run it by absolute path from a throwaway repo that has no `scripts/`. Rejected: deleting them in a later commit because a failure between the two would release the same entries twice; and a path list passed to `git rm` because a name with a space or an untracked fragment breaks it.
- D5 `## Unreleased` stays in `CHANGELOG.md`, and a missing heading still skips, so a pull request opened before this change and a hand-dated release need no migration. Rejected: removing the heading because `release-tag.sh` and the hand-dated flow of `CONTRIBUTING.md` read it.
- D6 Whether a pull request has a fragment is not checked by ci in this change. Rejected: a ci gate now because the release already skips a merge with no entry, and a gate would block docs-only and typo-only merges that the constitution exempts.
- D7 Heading match is exact-case after stripping `\r` and trailing spaces. Rejected: a case-insensitive match because `Added` and `added` are a typo to correct, and silently merging them hides it.

## Risks

- A fragment with a wrong heading is found only when the cut runs, after the merge → Q6 stops the cut with the file name and changes nothing, `--dry-run` shows it, and `changelog.d/README.md` states the format.
- Fragments cut in one run are ordered by file name, not by merge time → documented in `CONTRIBUTING.md`; the order inside a heading carries no meaning.
- The cut runs on main and deletes files, so a bug in the collector could lose entries → S5 and S6 test the commit and the rejected push, and the entries stay in git history either way.
- A hand-dated release made without running the collector would leave the fragments for the next cut under the wrong version → `CONTRIBUTING.md` says to run the collector first (S14), and the cut files leftovers under the next version rather than losing them.
- `release-cut.sh` and `release-tag.sh` are covered by tests that build a throwaway git repo → the new scenarios extend those tests and the existing ones must pass unchanged.

Deploy: merge the change; the first cut after it reads fragments. A pull request opened earlier that edits `## Unreleased` still works, so no ordering is needed.

Rollback: revert the commit; fragments that already exist stay as files, and the next manual edit of `CHANGELOG.md` can fold them in with the collector.

## Observed

- `scripts/release-cut.sh` counts the bullets under `## Unreleased` with one awk (`entries`), skips when there are none or the heading is missing, and dates the section with a second awk that prints a fresh `## Unreleased` above the new heading and keeps the old body under it; it commits `Release vX.Y.Z` with `git add CHANGELOG.md` only, tags, and never pushes.
- `scripts/release-tag.sh` reads the first `## ` heading of `CHANGELOG.md` that is not `## Unreleased` and tags the commit that introduced it with `git log --first-parent -S`; the workflow `.github/workflows/release-tag.yml` runs the cut after `ci` and pushes main and the tag together.
- `CONTRIBUTING.md` section "Releasing" tells the contributor to add a bullet under `## Unreleased` and describes the hand-dated flow; `sdd/constitution.md` exempts "CHANGELOG entries for a change already archived here" from Rule 1.
- `src/core/diffcheck.go` `diffExcluded` exempts `sdd/`, `contract.sdd.md`, `CHANGELOG.md` (by `path.Base`, at any depth), `go.sum` and `testdata/`; `docs/config.md` documents that list.
- `src/core/release_cut_test.go` has `cutRepo`, `relRepo` and `TestReleaseCutAtomicPushRejected`, `TestReleaseCutDatesUnreleased`, `TestReleaseCutNoEntry`, `TestReleaseCutLineEndingsAndBullets` and more; `r.commit(...)` there writes `CHANGELOG.md` only, so a fragment test commits its fragment first.
- The headings in `CHANGELOG.md` today are `### Added` (21), `### Fixed` (12), `### Changed` (10), `### Removed` (2) and single uses of `### Compatibility`, `### Testing` and `### Changed (breaking for JSON readers)`.
- Names this change adds, not yet in the repository: `scripts/changelog-collect.sh`, `changelog.d/README.md`, `TestChangelogCollect`, `TestReleaseCutFragments`, `TestDiffExcludedFragments`.

## Assumptions

- A fragment holds the same markdown a contributor writes under `## Unreleased` today, so no new syntax is learned; the answer would change Q2 and D1 if a different shape were wanted.
- `changelog.d/` at the repository root is acceptable; no other file uses the name.

## Non-goals

- A ci check that a pull request has a fragment (D6).
- Migrating the entries already in `CHANGELOG.md`.
- Making `release-tag.sh` itself collect fragments: a hand-dated release runs the collector first (Q10).

## Deferred

- None.

## Tasks

### Phase 1 Fragments collected by the cut accepted

- [x] 1.1 Add `scripts/changelog-collect.sh` and `src/core/changelog_collect_test.go`, which folds `changelog.d/*.md` (not `README.md`) and the legacy Unreleased body into `## Unreleased` in place and deletes the files it folded, fails with the file name on a bad fragment, and has a `--check` mode that only validates and deletes nothing; verify: `go test -run TestChangelogCollect ./src/core`; covers S2,S3,S4,S9,S11,S13
- [x] 1.2 In `scripts/release-cut.sh` and `src/core/release_cut_fragments_test.go` count fragments as entries, run `--check` before the dry-run exit, run the collector (found next to the script) before dating, and stage the changelog and `changelog.d` together in the release commit; verify: `go test -run TestReleaseCutFragments ./src/core`; covers S1,S5,S6,S7,S8,S10,S15
- [x] 1.3 In `src/core/diffcheck.go` and `src/core/diffcheck_fragments_test.go` exempt files under the top-level `changelog.d/` in `diffExcluded` and add them to the list in `docs/config.md`; verify: `go test -run TestDiffExcludedFragments ./src/core`; covers S12
- [x] 1.4 Add `changelog.d/README.md` with the format and `changelog.d/changelog-fragments.md` as this change's own entry (the changelog itself is not edited), and update `CONTRIBUTING.md` Releasing (fragments, and running the collector before a hand-dated release); verify: `go test -run 'TestReleaseCutFragments|ReleaseTag' ./src/core`; covers S14

## Validate

- [x] V1.1 `go test -run 'TestChangelogCollect|TestReleaseCutFragments' ./src/core` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S13,S15
- [x] V1.2 `go test -run 'TestDiffExcludedFragments|ReleaseCut|ReleaseTag' ./src/core` covers S12,S14

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/changelog-fragments`.
- C2 Rule 2 → the implementing PR archives the change.
- C3 Rule 3 → Validate names the tests of this change and the release tests, not the whole suite.
- C4 Rule 4 → the Edit tool, nothing chained with a test or commit.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → `changelog.d/` always holds `README.md`, so the folder is never empty.

## Review

- R1 Q4,S6 the script never pushes, so "a failed push leaves fragments" held only through the workflow's atomic push → Q4 says the commit and tag are local until that push, and S6 extends `TestReleaseCutAtomicPushRejected` with a tracked fragment.
- R2 D4 only `CHANGELOG.md` is staged, and an untracked fragment or a name with a space breaks `git rm` → D4 has the collector delete the files and the cut stage the folder with `git add -A`, and the tests commit the fragment before cutting.
- R3 Q10,S14 a hand-dated release would leave the fragments for the next cut → the collector also runs by hand before the heading is renamed, and `CONTRIBUTING.md` says so.
- R4 Q3,S4 "same heading" was undefined → Q3 and D7 define it, exact case, first spelling kept.
- R5 Q2,S3 a headingless legacy bullet and a legacy `### Changed` had no stated place → Q2 keeps headingless lines on top and reorders headings, and S3 shows it.
- R6 Q1,S8 the heading guard skips before fragments are counted → D5 and Q1 keep the skip and S8 states it.
- R7 Q6,S10 `--dry-run` could print `cut v` for a cut that fails → Q6 runs the check first.
- R8 Q2,S5 the old body would stay under the dated heading and duplicate → D3 folds in place and S5 checks each entry once.
- R9 Q8,S12 `diffExcluded` matches `path.Base` → Q8 is a top-level prefix and S12 keeps a `docs/README.md` reported.
- R10 S15 `release-tag.sh -S` heading detection → not a conflict because `-S` matches the new heading text in `CHANGELOG.md` alone, and deleting fragments in the same commit does not change it.
- R11 Q9,S13 fragments in CRLF → Q2 and Q9 strip `\r` on read and write the line ending of the `## Unreleased` line.
- R12 Q4 fetch and main-moved checks → not a conflict because fragments are read from HEAD, which equals origin/main, so the collected set is the tested tree.
- R13 Q7,S11 what counts as a fragment → Q7 names `*.md` except the exact `README.md` and ignores the rest.
- R14 Constitution C1-C6 → not a conflict because each rule has a line and C6 holds while `README.md` stays.
