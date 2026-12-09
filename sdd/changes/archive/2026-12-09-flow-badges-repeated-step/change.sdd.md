```change
name: flow-badges-repeated-step
status: complete
packages: []
issues: ["kaneo:zkipi7bhxv1lovfme5js9zfs"]
```

## Why

In a flow diagram, a step repeated between two boxes that sit close together has no room on its wire for its badge. `badgePoint` in `src/core/docs_svg.go` then hangs the badge below the curve, and that last resort checks other badges but never the boxes, so the badge can land inside a box. The archived `docs-gen-flow-layout` promised that no badge overlaps a box.

## User request

{: id="user-request"}
Flow badges: a repeated step can put a badge off its wire or inside a box. Found by a cold review of `docs-gen-flow-layout`. Decide: reject repeated steps in `LintSpec`, or stack the badge on the wire. The owner chose to keep repeated steps legal and stack the badges on the wire clear of boxes. Tracker: `kaneo:zkipi7bhxv1lovfme5js9zfs`.

## Acceptance

- A flow whose steps repeat a pair on a row wrap, such as n03 to n04, n04 to n03, n03 to n04 below a chain of five nodes, draws every badge clear of every box and of every other badge.
- A flow that never reaches the hang fallback draws the same bytes as today (every flow in the docs goldens), so the goldens do not change.
- `LintSpec` still accepts a repeated step.

## Requirements

- Q1 The hang fallback of `badgePoint` SHALL first search positions above and below the middle of the curve, inside the canvas and below the title, and SHALL take the nearest one whose badge circle (radius `svgBadgeR`) overlaps no box and no placed badge.
- Q2 When no such position exists, the fallback SHALL then behave exactly as it does today (below the middle only, clear of badges only), so no flow loses a badge.
- Q3 A flow that never reaches the hang fallback SHALL keep its bytes.
- Q4 `LintSpec` SHALL keep accepting a repeated step.

## Scenarios

- S1 (Q1) WHEN a spec of 8 nodes has the flow n00 to n01 to n02 to n03 to n04, then n04 to n03, then n03 to n04 THEN `checkBadges` reports no badge over a box and no two badges stacked, and every badge has `cy` of at least 51.
- S2 (Q2) WHEN a direct `badgePoint` call has boxes covering every candidate position THEN it returns the position today's fallback returns (below the middle, clear of badges), and a flow of that kind still has one badge per step.
- S3 (Q3) WHEN the docs goldens (`testdata/docs/flow.svg`, `flow-motion.svg`, `page.html`) and the existing `TestBadgePlacement`, `TestFlowOrder` and `TestRenderSVG` cases are rendered THEN they are unchanged and pass.
- S4 (Q4) WHEN `LintSpec` is given a spec with a repeated step THEN it returns no problem.

## Decisions

- D1 Add a first search to the hang fallback: positions alternately below and above the middle, nearest first, in steps of `2*r` (30 px, `r` = `svgBadgeR + svgBadgePad`), at most `2*len(placed)+2` positions, each kept only if its badge circle (radius `svgBadgeR`, the margin `checkBadges` uses) overlaps no box and no placed badge and its `cy` lies between `40+svgBadgeR` (below the title) and the lowest box bottom plus `svgBadgeR`; then today's loop (below only, badges only) runs unchanged as the second search. Rejected: reject repeated steps in `LintSpec`, because the owner chose to keep them legal and `TestBadgePlacement` already accepts them.
- D2 Leave the badge off the curve when the wire is too short for two badges, as today; the offset is bounded by the search (up to `2*r*(len(placed)+1)` px), and the fix is "clear of boxes", not "on the line". Rejected: stack badges on the curve itself, because a 40 px wire cannot hold two badges of radius 11.
- D3 Only the hang fallback changes, so a flow that finds a free point on the curve keeps its bytes. Rejected: reorder the first two passes, because that would move badges in flows with no repeats and change the goldens.

## Risks

- A flow with many repeats runs out of clear positions → Q2 keeps today's behaviour for that case and S2 checks it.
- Moving a badge above the curve puts it over the row above's wire → the search checks only boxes and badges, as the first two passes do; wires are not checked anywhere today, so this adds no new class of overlap.

Deploy: n/a (a rendering change in one function; no data or process)

Rollback: n/a (revert the commit; generated SVGs are rebuilt by `qrtx docs gen`)

## Observed

- Reproduction on 2026-12-09 on main: a throwaway test with `bigSpec(8)` and the flow in S1 fails `checkBadges` with `badge 6 at [990 231] overlaps the box at [890 213]` (`go test ./src/core -run TestZZReproRepeatedWrap`).
- `badgePoint` in `src/core/docs_svg.go` has two passes over `badgeSteps` (the first clear of boxes and badges, the second clear of badges) and then a hang loop that moves the badge down by `2*r*n` and checks `placed` only, never `boxes`.
- A prototype of D1 as written here (box circle radius `svgBadgeR`, above and below, bounded in y; badge at `cy` 171 in the reproduction's last badge) passed the same reproduction, `TestBadgePlacement`, `TestFlowOrder`, `TestRenderSVG`, and `go test ./src/core -run 'TestDocs|TestRender|TestFlow|TestSpec'`, with the goldens unchanged; it was reverted, so the apply step writes the code.
- `src/core/docs_layout_test.go` `TestBadgePlacement` already holds a repeated-step case with a comment that boxes "may be unavoidable between boxes this close"; this plan narrows that comment for the wrap case.
- The second report in the item, a badge 30 px off its curve on a 40 px wire, is the accepted fallback in D2.

## Assumptions

- The hang position needs to stay in the same column as the curve's middle, so the badge reads as belonging to that wire.
- Boxes are the only obstacle that matters here, as in the first two passes.

## Non-goals

- Wire crossings and routing, which the closed `Flow layout` items covered.
- Any change to `LintSpec`.

## Tasks

- [x] 1.1 In `src/core/docs_svg.go` add the box-clear search of D1 before the existing hang loop of `badgePoint`, which stays as the second search; verify: `go test ./src/core -run 'TestBadgePlacement|TestFlowOrder|TestRenderSVG' -count=1`, covers S2,S3
- [x] 1.2 In `src/core/docs_layout_test.go` add the S1 wrap case (with the `cy` bound) and the S2 direct `badgePoint` call to `TestBadgePlacement`, and assert `LintSpec` accepts the spec; verify: `go test ./src/core -run TestBadgePlacement -count=1`, covers S1,S4

## Validate

- [x] V1.1 `go test ./src/core -run 'TestBadgePlacement|TestFlowOrder|TestRenderSVG|TestRender' -count=1`, covers S1,S2,S3,S4

## Constitution

- C1 Rule 1 → this is the sdd plan for the change, planned before code.
- C2 Rule 2 → plan, code and archive land in one PR; nothing is pushed before the code is ready.
- C3 Rule 3 → Validate is one targeted `-run` filter.
- C4 Rule 4 → every edit uses the Edit tool and none is chained with a test, commit or push.
- C5 Rule 5 → the filter runs in seconds; it runs in the background if it passes a minute.
- C6 Rule 6 → the worktree and the throwaway test are removed; the prototype was reverted.
- C7 Rule 7 → the owner's choice (stack the badge) is the go-ahead for scope; it names no push or PR, so the agent asks once, naming both, before pushing.

## Review

- R1 S1,Q1,D1: the 15 px margin of the first two passes leaves no free position in the reproduction → the hang search uses the badge circle itself (`svgBadgeR`, the margin `checkBadges` uses) and the prototype of that passes S1 (Q1, D1).
- R2 A2,Q3,D1,D3: a dense flow with no repeat can reach the hang fallback → A2 now says a flow that never reaches the fallback keeps its bytes.
- R3 Q2,S2,D1: the second search changed order → the second search is today's loop unchanged (below only, badges only), and S2 tests it by a direct call.
- R4 D1: "two badge widths" is wrong → D1 says steps of `2*r` (30 px).
- R5 D2: the offset bound was understated → D2 states `2*r*(len(placed)+1)`.
- R6 A1,Q1,D1: an upward search could leave the canvas or cross the title → D1 and Q1 bound `cy` between `40+svgBadgeR` and the lowest box bottom plus `svgBadgeR`, and S1 asserts `cy` of at least 51.
- R7 D1,Q2: the search bound is new → not a conflict because task 1.1 replaces the code with it.
- R8 S2: testable by a direct `badgePoint` call → not a conflict because it is testable.
- R9 badgePoint callers: only `renderFlowSVG` calls it; `docs_layered.go` uses badges only for the legend → not a conflict because no other output changes.
- R10 A3,Q4,S4: `LintSpec` already accepts a repeated step in `TestBadgePlacement` → not a conflict because task 1.2 repeats the check.
- R11 S3: the goldens sit under `src/core/testdata/docs/` → not a conflict because the names are package-relative.
- R12 C1,Rule 1: the plan is written before code → not a conflict because the plan is first.
- R13 C2,Rule 2: no archive task → not a conflict because `/sdd-archive` is the Rule 2 step for the same PR.
- R14 C3,Rule 3: V1.1 is one `-run` filter → not a conflict because it is targeted.
- R15 C4,Rule 4: no task chains an edit with a test, commit or push → not a conflict because none does.
- R16 C5,Rule 5: the filter runs in seconds → not a conflict because the background fallback is stated.
- R17 C6,Rule 6: the throwaway test and the prototype are removed → not a conflict because no `TestZZRepro` remains.
- R18 C7,Rule 7: the agent asks once, naming push and PR → not a conflict because it matches Rule 7.
- R19 Rule 8: no credential is involved → not a conflict because the change touches none.
