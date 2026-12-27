```change
name: modifies-all-targets
status: complete
packages: []
issues: ["kaneo:j764kna0pp4cwl47850r25ca"]
```

## Why

A new promise can replace several older ones, written `MODIFIES a/S4 and a/S6`. `propose-context` hides only the first, so the planner of the next change still reads `a/S6` as true. The approach is to read the whole list of targets written right after `MODIFIES`.

## User request

{: id="user-request"}
`modifiesRE` in `src/core/living.go` matches one `[SQ]<n>` target right after the word `MODIFIES`, so in `MODIFIES a/S4 and a/S6` only `a/S4` is hidden from the `existing_behaviour` section of `propose-context`, and a `D<n>` target never is. `dropSuperseded` should hide every promise a later one modifies. Done means tests showing that `MODIFIES a/S4 and a/S6` hides both targets and that a `D<n>` target is handled (hidden, or a stated reason why not).

Tracker: `kaneo:j764kna0pp4cwl47850r25ca`

## Acceptance

- `existing_behaviour` no longer shows any promise named in a `MODIFIES` list, except the one that carries the list. Its note counts every hidden promise and names up to five.
- A `D<n>` target hides nothing, for a stated reason (D2), and does not stop the other targets of its list from being hidden.
- A promise that is only mentioned after the list stays visible.

## Requirements

- Q1 `dropSuperseded` SHALL hide every `S<n>` and `Q<n>` promise in the list of targets right after `MODIFIES`, except the promise that carries the list.
- Q2 `dropSuperseded` SHALL accept a `D<n>` target in that list and hide nothing for it.
- Q3 `dropSuperseded` SHALL leave visible every promise that is not in such a list.

## Scenarios

- S1 (Q1) WHEN a later promise says `MODIFIES a/S4 and a/S6` THEN neither `a/S4` nor `a/S6` is shown, and the note counts 2 and names both.
- S2 (Q1) WHEN the list is joined by commas or `, and`, repeats the word (`MODIFIES a/S1, MODIFIES a/S2`), or gives a later target without its slug (`a/Q2 and S3 WHEN`) THEN every listed promise is hidden, and a target without a slug takes the slug of the one before it.
- S3 (Q2) WHEN the only target is `a/D2` THEN the section is returned unchanged, with no note.
- S4 (Q2) WHEN the list is `a/D2 and a/S4` or `a/D2 and S4` THEN `a/S4` is hidden.
- S5 (Q3) WHEN a promise id follows the list in other words, such as `MODIFIES a/S4, which a/S5 needs`, `MODIFIES a/S4 and S6 stays` or an id after `WHEN` THEN that promise stays visible.
- S6 (Q3) WHEN the list includes the id of the promise that carries it THEN that promise stays visible and the other targets are hidden.

## Decisions

- D1 A list is `slug/<S|Q|D><n>` followed by any number of items joined by a comma, `and` or `, and`; an item without a slug takes the previous one, and counts only when what follows it is another joiner, `WHEN`, punctuation or the end of the line; the list ends at the first other word. Rejected: hiding every id found before `WHEN` or on the whole line, because prose such as `which a/S5 still needs` would hide a promise that still holds, which is worse than showing an old one.
- D2 A `D<n>` target hides nothing: `behaviourBlock` writes only Requirements and Scenarios into a `## Behaviour` section, so no `slug/D<n>` line is there to hide. Rejected: promoting decisions into contracts so they can be hidden, because it grows every contract and the request does not ask for it.

## Risks

- Prose right after the list could read as one more target → a target without a slug needs a list ending after it (D1). A full `slug/S<n>` id joined by a comma or `and` always counts, and the hidden note names what was hidden.

Deploy: n/a (only how a section is read changes; no file is rewritten)

Rollback: n/a (nothing persists)

PRs: one for the change

## Observed

- `src/core/living.go:198`: `modifiesRE` captures one `slug/[SQ]<n>` after `MODIFIES`; `dropSuperseded` (line 210) applies it with `FindAll`, so a repeated `MODIFIES a/S1, MODIFIES a/S2` already hides both.
- A probe test run through `go test -overlay <scratch>/overlay.json ./src/core -run TestProbeModifies -v -count=1` on c7a0a18 called `dropSuperseded`: `MODIFIES a/S4 and a/S6` hid only `a/S4`; `MODIFIES a/Q2 and S3` hid only `a/Q2`; `MODIFIES a/D2` hid nothing; a `MODIFIES a/S4` inside backticks hid `a/S4`.
- `src/core/living.go:56`: `behaviourBlock` writes `- slug/Q…` and `- slug/S…` lines only.
- Archived lines use `and` between two full ids (`sessions-by-role` S6) and a bare second id (`sync-projects` D4, a decision). `docs-page-ux` S15 names `Q2 to Q4` after its `THEN`, which are not targets.
- The hiding came with commit d35ac32 (qrtx pull request 75), which has no archived change, so no scenario here carries `MODIFIES <slug>/S<n>`.
- `src/core/living_test.go:161` and `:183` cover one target and the cap of the note. The repository has no package contract with a `## Behaviour` section outside test data.

## Assumptions

- `Q<n>` targets are promises too, since a contract lists requirements next to scenarios.

## Non-goals

- Changing `contract.sdd.md` files or what `change archive` writes into them.
- Promoting decisions (D2).
- Ranges such as `Q2 to Q4` as targets: no archived line writes one after `MODIFIES`.

## Deferred

- `modifies-quoted-text`: a `MODIFIES a/S4` quoted in backticks inside a promise hides `a/S4` today. This change does not touch that, but a quoted list now hides each of its targets.

## Tasks

- [x] 1.1 Add failing subtests to `src/core/living_test.go` named `TestDropSupersededTargetLists`, then read the whole target list in `src/core/living.go` (scan item by item: Go `regexp` has no lookahead for the D1 rule), state the D2 reason in the function comment, and add `changelog.d/modifies-all-targets.md`; verify: `go test ./src/core -run DropSuperseded -count=1`; covers S1,S2,S3,S4,S5,S6

## Validate

- [x] V1.1 `go test ./src/core -run DropSuperseded -count=1` covers S1,S2,S3,S4,S5,S6

## Constitution

- C1 Rule 1 → this plan precedes the code.
- C2 Rule 2 → the plan stays uncommitted until the code is ready; one pull request holds plan, code and archive.
- C3 Rule 3 → V1.1 names one package and a `-run` filter.
- C4 Rule 4 → edits use the Edit tool; tests and commits are their own calls.
- C5 Rule 7 → one go-ahead between this plan and the pull request.
- C6 Rule 9 → `.sdd.yaml` sets no `pr_sync`, so the rule does not apply.

## Review

- R1 Q1,A1,S6 the promise that carries a list stays visible, while Q1 and A1 said every listed one is hidden → Q1 and A1 now except it.
- R2 A1 the note names at most five hidden promises → A1 now says it counts all and names up to five.
- R3 K1,D1,S2 `a/S4 and S6 stays` would hide `a/S6` under D1 → D1 counts a slugless target only when the list ends after it; S5 and K1 updated.

## Gaps

- G1 Scenarios the repeated-`MODIFIES` form works today and no test pins it → applied: S2 includes it.
- G2 Non-goals a range such as `Q2 to Q4` reads as one target or none → applied: named in Non-goals.
- G3 Docs `/sdd-propose` asks for `MODIFIES old-slug/S3` and does not describe lists → none: that line stays true.
