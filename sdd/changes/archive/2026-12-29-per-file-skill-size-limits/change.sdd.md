```change
name: per-file-skill-size-limits
status: complete
packages: []
issues: ["kaneo:klz6g7gssb53bfsrv9sm7djw"]
```

## Why

`TestSkillsSlim` caps the two core skills together at 41,332 B. At the merge of `slim-skills-and-hook-output` they left under 100 B free, so an unrelated change that adds a sentence to either fails CI. Two merges into `main` broke the cap while that change was open. Each file gets its own limit with room to grow.

## User request

{: id="user-request"}
In `src/core/skills/skills_test.go`, replace the combined size limit of the `sdd-propose` and `sdd-apply` cores with one limit per file.

From the thread: after the research on size budgets, "yes, plan the per-file size limits".

Tracker: `kaneo:klz6g7gssb53bfsrv9sm7djw`

## Acceptance

- A1 A change that adds up to 2,000 B to `sdd-propose/SKILL.md` and to `sdd-apply/SKILL.md` passes the size test.
- A2 A core skill that grows past its own limit fails the test, and the message names the skill, its size and the limit.

## Requirements

- Q1 Each core skill SHALL have its own size limit: 27,500 B for `sdd-propose`, 19,000 B for `sdd-apply`.
- Q2 The size test SHALL keep its other checks: the absent headings, the pointer to the reference file, joined bullets and the moved lines.

## Scenarios

- S1 (Q1) MODIFIES slim-skills-and-hook-output/S1 WHEN each core is within its own limit THEN `TestSkillsSlim` passes, whatever the two add up to.
- S2 (Q1) WHEN one core is over its limit and the other is far under its own THEN the test fails and names that skill, its size and its limit.
- S3 (Q2) WHEN the limits change THEN the absent-heading, pointer, joined-bullet and moved-line assertions are still in the test.

## Decisions

- D1 Fixed limit per file, written in the test. Rejected: a combined limit because every change to either file draws on one margin; a committed baseline file because parallel branches would conflict on it; a comparison with the merge base because two changes that each pass can add up past any limit.
- D2 27,500 B and 19,000 B. Rejected: 28,000 B for `sdd-propose` because the moved step 10 paragraph (about 2,950 B) would fit back under it unnoticed by size.
- D3 This drops the earlier promise that the two cores stay 12,000 B under 53,332 B (slim-skills A1): the limits add up to 46,500 B. The user approved per-file limits knowing that. Rejected: keeping the 41,332 B sum beside the per-file limits because it is the check that blocks unrelated changes.

## Risks

- The cores creep up to the limits over many changes → the limits are still hard caps, and raising one is a visible edit to the test.
- Text moved to a reference returns to a core under the limit → the heading and pointer assertions stay; the size check alone catches only the large blocks.

Deploy: n/a (test only; no shipped code or data changes)

Rollback: n/a (nothing persists)

PRs: one for the change

## Observed

- On `origin/main` (2026-12-28): `src/core/skills/sdd-propose/SKILL.md` is 25,026 B and `sdd-apply/SKILL.md` 16,226 B (`git show origin/main:<path> | wc -c`).
- `TestSkillsSlim` in `src/core/skills/skills_test.go` sums both and fails over 41,332 B (`if size > 41332`).
- The `sdd-propose` step 10 paragraph now in `references/handoff.md` is 3,039 B with its heading lines.

## Assumptions

- No other test or CI step caps these files' size.

## Non-goals

- Editing the skill texts, or moving more paragraphs into reference files.
- Limits for `sdd-archive` or for reference files.

## Deferred

- Moving the session rotation and builder paragraphs of `sdd-apply` into a reference file.

## Tasks

- [x] 1.1 `src/core/skills/skills_test.go` `TestSkillsSlim`: replace the summed size check with a per-skill limit (D2), the failure naming skill, size and limit; leave the other assertions as they are. covers S1,S2,S3. verify: `go test ./src/core/skills/ -run '^TestSkillsSlim$' -count=1`
- [x] 1.2 `changelog.d/per-file-skill-size-limits.md`: a `### Changed` fragment. covers S1. verify: `head -1 changelog.d/per-file-skill-size-limits.md` prints `### Changed`

## Validate

- [x] V1.1 `go test ./src/core/skills/ -run '^TestSkillsSlim$' -count=1` covers S1,S3
- [x] V1.2 `manual:` with the `sdd-apply` limit set to 1 for one run, the test fails naming `sdd-apply`, its size and the limit; then restore it. covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan passes `finish-propose` before the test is edited.
- C2 Rule 2: plan, code and archive in one PR → one branch from `origin/main`.
- C3 Rule 3: Validate lines are targeted → V1.1 runs one test.
- C4 Rule 4: Agents edit with the Edit tool → task 1.1 is an Edit, its test a separate command.
- C7 Rule 7: One go-ahead per change → asked once, naming push, PR and the PR account.
- C9 Rule 9: Sync the base before the PR → done after the archive commit.

## Review

- None: a second reader checked the sizes against `origin/main`, D2 against the moved paragraph, the S1 change to slim-skills/S1, the assertions Q2 keeps, the absence of other size caps in tests, CI and scripts, and the Constitution lines; the packet had no hints.
