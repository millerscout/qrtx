```change
name: review-ref-index-cost
status: complete
packages: []
issues: ["kaneo:gwp9ch2lyrw3kg1nkn2x4eyr"]
```

## Why

After `finish-apply-review-hint-cache` (#298) the review hints take about 144 ms on a plan that names symbols, and a third of that is `buildRefIndex` reading every source line with two regular expressions to list dotted identifiers and quoted literals. The same lists can be read with a byte scan that returns the same strings, with nothing stored.

## User request

{: id="user-request"}
Speed up buildRefIndex, the follow-up named in the PR of finish-apply-review-hint-cache: after that change `buildRefIndex` is about 34% of the review-hint run, `goDefs` 22% and `loadSources` 14%.

Tracker: `kaneo:gwp9ch2lyrw3kg1nkn2x4eyr`

## Acceptance

- `buildRefIndex` returns the same `dotted` set and the same `literals` map as before for this repository's sources, and `review-packet`, `verify`, `finish-propose` and `finish-apply` print the same output.
- On `handoff-closes-old-chat` the median of 12 in-process runs of `ValidateChangeManifest` falls from about 144 ms to under 120 ms, measured with the command in Observed.
- Nothing is stored and no setting is added.

## Requirements

- Q1 The dotted-identifier scan SHALL return exactly the strings `srcDottedRE.FindAllString` returns, in the same order, for every line.
- Q2 The quoted-literal scan SHALL return exactly the first submatch of every match of `srcLiteralRE.FindAllStringSubmatch`, in the same order, for every line.
- Q3 `buildRefIndex` SHALL build the same index from the scans, and the hints and packets that read it SHALL NOT change.
- Q4 The change SHALL store nothing between runs.

## Scenarios

- S1 (Q1,Q2) WHEN every line of every source file of this repository is scanned and also matched by the two regular expressions THEN both give the same list.
- S2 (Q1) WHEN a line holds `9abc.def`, `a..b`, `a.`, `.a`, `a.B`, `a.b.`, `x1.y_2.z`, a non-ASCII byte next to a name, or nothing THEN the scan returns what `srcDottedRE` returns for it.
- S3 (Q2) WHEN a line holds `"ab"`, `"abc"`, `'a.b:c-d'`, two literals side by side, mixed quote marks such as `"abc'`, a literal with no closing quote, or a backtick literal THEN the scan returns what `srcLiteralRE` returns for it.
- S4 (Q3) WHEN `buildRefIndex` runs on this repository's sources THEN its `dotted` set and `literals` map equal the ones built with the regular expressions.
- S5 (Q3) WHEN the review tests and the review-packet snapshot tests run THEN their expected hints and packets are unchanged.
- S6 (Q4) WHEN `git status` is read after `verify` THEN it lists no file the change wrote.

## Decisions

- D1 Replace the two regular expressions with byte scans in `buildRefIndex`, and keep the regular expressions in the test file as the reference. Rejected: indexing only the tokens a plan asks about, because it changes what the index holds and in what order the hints list siblings, and needs its own proof; and rejected: a stored index, for the reason `finish-apply-review-hint-cache` D1 gave (stale data for a cost that is not parsing).
- D2 Scan bytes, not runes. Rejected: decoding runes because every character class in both expressions is ASCII, and a byte of a multi-byte character is never in a class, so a byte scan finds the same matches.
- D3 Leave `goDefs` (22%) and `loadSources` (14%) for a later change. Rejected: doing them now because each needs its own equivalence proof, and this change's target does not need them.

## Risks

- A scan that differs from the expression on a rare line drops or invents a sibling hint → S1 to S4 compare against the expressions on every line of this repository plus a table of edge cases.
- The gain is smaller than the profile suggests → the target is under 120 ms, and the PR reports the measured median either way.

PRs: one for the change

Deploy: n/a (no stored state; the binary alone changes).

Rollback: n/a (revert the PR; nothing persists).

## Observed

- Command, on `origin/main` at `0b28d6f` (includes #298): a scratch program calls `ValidateChangeManifest` 12 times on `handoff-closes-old-chat` with a CPU profile. Per run 142 to 154 ms, median about 145 ms.
- Profile (1.41 s in `ValidateChangeManifest`): `buildRefIndex` 33%, of which `regexp.FindAllString` 24% and `FindAllStringSubmatch` 8.5%; `goDefs` 22%; `loadSources` 14%; `reviewTouches` 41%.
- `buildRefIndex` is `src/core/review_refs.go:57`; its only uses of `srcDottedRE` and `srcLiteralRE` are at lines 66 and 71 (`grep -n "srcDottedRE\|srcLiteralRE" src/core/*.go`). It already skips a line with no `.` before the dotted expression and a line with no quote mark before the literal one.
- The index is built once per run by `reviewShare.refIndex` and read by `refHints` (`src/core/review_refs.go`); the tests that read it are `src/core/review_refs_test.go` and the snapshot tests in `src/core/review_snapshot_test.go`.
- `srcDottedRE` is `[a-z_][a-z0-9_]*(?:\.[a-z0-9_]+)+`, and `srcLiteralRE` is a quote mark, a letter or underscore, two or more of `A-Za-z0-9_.:-`, then a quote mark (the two marks may differ); both classes are ASCII.

## Assumptions

- Two or three milliseconds of the 24% is regexp setup that a scan keeps, so the gain is below the full share; the target of 120 ms leaves room for that.

## Non-goals

- Changing which tokens count as dotted identifiers or literals.
- A stored index, or any file the change writes.
- `goDefs` and `loadSources`.

## Deferred

- `goDefs` and `loadSources` cost (D3): re-profile after this change, and plan a second slug only if they still dominate.

## Tasks

### Phase byte scans for the reference index
{: id="phase-01" status="accepted" file="phases/01-byte-scans.md"}

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestDottedIdents|TestQuotedLiterals|TestScanEquivalence' -count=1` covers S1,S2,S3
- [x] V1.2 `go test ./src/core/ -run 'TestBuildRefIndexEquivalence|TestRefHints|TestReview' -count=1 -short` covers S4,S5
- [x] V1.3 manual: `git status --short` after `qrtx change verify --change handoff-closes-old-chat` lists no file the change wrote, and the 12-run median is under 120 ms covers S6

## Constitution

- C1 Rule 1: sdd plans with sdd → planned in `sdd/changes/review-ref-index-cost/`, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name test patterns in one package; CI runs the full suite.
- C4 Rule 4: Agents edit with the Edit tool → every task is an edit, never chained with a test, commit or push.
- C5 Rule 5: Long test runs go in the background → the equivalence tests read the repository once and run with `-run`.

## Review

- None: read `buildRefIndex`, both expressions and their only two uses; nothing else reads them, and `refHints` takes only the resulting maps.

## Gaps

- None: each Acceptance bullet has a task and a scenario, and the one risk (a scan that differs from its expression) is answered by S1 to S4.
