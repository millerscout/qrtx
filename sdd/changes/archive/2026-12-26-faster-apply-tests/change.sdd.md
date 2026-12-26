```change
name: faster-apply-tests
status: complete
packages: []
issues: ["kaneo:fwtq779xf38mu375ewpwi5ep"]
```

## Why

An `/sdd-apply` of a small change (`init-and-config-options`) took 10m42s, and about two thirds of it was waiting. Three blocking runs of the CLI tests took about 72s each because the filter word `Config` also matched two animated-image tests that take 48s together. The session then sat idle for about two minutes while the critic read, and the whole-tree short suite ran twice (before and after the critic's fixes), the second time holding the archive for three minutes. The fix is two-part: the two slow tests skip under `-short`, as the other slow tests of this repository do, and the `sdd-apply` and `sdd-archive` skills tell the agent to anchor its filters, iterate with `-short`, keep working while the critic reads, and run the whole tree once.

## User request

{: id="user-request"}
"do check why is takin so much time to execute the propose, apply in the qrtx cli repo configuration it took 11 minutes", then, after the diagnosis, "Fix both": (1) make `TestDocsAnimateConfigPublish` and `TestDocsAnimateConfigGen` in `src/core/cli/docs_animate_config_test.go` cheap under `-short`, and (2) tighten `src/core/skills/sdd-apply/SKILL.md` so long runs go to the background, test filters are anchored and the short suite runs once.

Tracker: `kaneo:fwtq779xf38mu375ewpwi5ep` (http://localhost:5173/dashboard/workspace/Z0qy5G6a2TR5idns1vpSGElLQhc6vSkT/project/ku3moxj5q9g4xqo5dxavg9zn/task/fwtq779xf38mu375ewpwi5ep)

## Acceptance

- The filter that cost 72s per run in the slow apply, run with `-short` (`go test -short ./src/core/cli -run 'Config|Init|Setup|SkillsRefresh|Update|Help' -count=1`), finishes in under 40s on the same machine.
- Without `-short` the two animated-image tests still run and pass, so CI coverage is unchanged.
- `/sdd-apply` tells the agent to anchor `-run` filters and add `-short` while iterating, to keep working while the critic reads, and to run the whole-tree check once, after the last code edit.
- `/sdd-archive` does not ask for a whole-tree run that already passed after the last code edit.

## Requirements

- Q1 A `-short` run of the CLI tests SHALL skip the two animated-image tests and say so.
- Q2 A run without `-short` SHALL still run both animated-image tests.
- Q3 The `sdd-apply` skill SHALL tell the agent how to keep test time down: anchored filters with `-short` while iterating, work that goes on while the critic reads, and one whole-tree run after the last code edit.
- Q4 The `sdd-archive` skill SHALL accept a whole-tree run that passed after the last code edit instead of asking for another.
- Q5 The six habit phrases `TestSkillApplyAgentHabits` already checks in the `sdd-apply` skill SHALL stay in its text.

## Scenarios

- S1 (Q1) WHEN `go test -short ./src/core/cli -run '^TestDocsAnimateConfig' -count=1 -v` runs THEN both tests print `--- SKIP` with a reason naming `-short`, and the package reports `ok`.
- S2 (Q2) WHEN `go test ./src/core/cli -run '^TestDocsAnimateConfig' -count=1 -v` runs THEN both tests print `--- PASS`.
- S3 (Q3) WHEN the embedded `sdd-apply` skill is read THEN it holds the three new sentences (anchored filter with `-short`, work while the reviewer reads, whole tree once after the last code edit), checked by `TestSkillApplyAgentHabits`.
- S4 (Q4) WHEN the embedded `sdd-archive` skill is read THEN step 3 says a whole-tree run that passed after the last code edit is not repeated, checked by `TestSkillArchiveNoRepeatSuite`.
- S5 (Q5) WHEN `TestSkillApplyAgentHabits` runs THEN the six phrases it checked before this change are still found.

## Decisions

- D1 Skip both tests whole under `-short` with `t.Skip`. Rejected: shrinking the diagrams, because the oversize case needs an image above the default size limit and a smaller one would stop testing it. Rejected: renaming the tests so `Config` does not match, because they would still cost 48s in every whole-package run.
- D2 The skill asks for `-short` on targeted runs while iterating, and keeps Validate lines targeted and without `-short`, except a line whose purpose is to prove a skip (V1.1 here). Rejected: `-short` in Validate lines, because `finish-apply` is the last local proof and a Validate line that names one of the skipped tests must run it.
- D3 The whole-tree check runs once, in the background, after the last code edit (after the critic's fixes when step 5 runs). Rejected: starting it while the critic reads, because the critic's fixes change code and force the second run this change removes.
- D4 While the reviewer reads, the agent writes what does not depend on its answer (docs, the changelog fragment, task ticks). Rejected: dropping the critic for speed, because that is a separate question about its value, not about wasted waiting.
- D5 `sdd-archive` step 3 accepts a pass from this session only when no code was edited after it. Rejected: dropping the suite from archive, because a session that archives without having applied (validate role) has no earlier run.

## Risks

- A bug in the animated-image config path goes unseen by a local `-short` run → CI runs the full suite on every push (`.github/workflows/ci.yml:83`), and a change that touches that code names these tests in its Validate lines, which run without `-short`.
- An agent reads "once" as "skip the whole-tree run" → the sentence names when it runs (after the last code edit) and D5 keeps the archive step asking for it when none passed.
- Installed skill copies keep the old text until refreshed → `qrtx update` and `qrtx skills refresh` rewrite them after the release, as for every skill edit.

PRs: one for the change

Deploy: n/a (no data and no other process; installed skill copies take the new text on the next `qrtx skills refresh` or `qrtx update`)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- The slow apply, from the session transcript: the apply ran 10m42s. `go test ./src/core/cli -run 'Config|Init|Setup|SkillsRefresh|Update|Help' -count=1` ran three times in the foreground (78s, 73s, 80s; `ok github.com/millerscout/qrtx/src/core/cli 71.376s`). The session was idle 113s between starting the critic and its answer. `go test -short ./...` ran before the critic and again after its fixes; `src/core` alone took 150s, and the archive waited 180s on the second run.
- Re-run here with `-json`: the same filter took 76s wall, 95 top-level tests; `TestDocsAnimateConfigPublish` 36.57s and `TestDocsAnimateConfigGen` 11.68s, the next slowest 4.02s.
- `src/core/cli/docs_animate_config_test.go`: both tests render GIF, WebP or APNG files through `docs gen` and `docs publish`; `bigSequence` (16 participants, 64 messages) exists to exceed the default size limit. Neither test checks `testing.Short()`.
- Convention for slow tests: `src/core/cli/daemon_test.go:127`, `src/core/cli/setup_test.go:325` and `src/core/cli/tracker_kaneo_test.go:77` skip under `testing.Short()`; `CONTRIBUTING.md` (Local test loop) lists the skipped groups and says CI never uses `-short` (`.github/workflows/ci.yml:83` runs `go test ./...`).
- `src/core/skills/sdd-apply/SKILL.md`: step 3 already says "Run a test run longer than about a minute in the background and keep working while it runs"; step 4 says `go test -short ./...` is the fast whole-tree check while iterating; step 5 (the critic) says nothing about what the author does while the reviewer reads. Nothing mentions anchoring a `-run` filter.
- `src/core/skills/sdd-archive/SKILL.md` step 3: "Run the project's test suite when runtime code changed", with no word on a run that already passed.
- `src/core/skills/skills_test.go` `TestSkillApplyAgentHabits` checks six phrases of the apply skill with `strings.Contains`; `Read("sdd-apply")` returns the embedded text.

## Assumptions

- The agent's choice of filter and of foreground runs is steered by skill text only; no hook enforces it, and none is added here.
- 40s is a safe bound for the acceptance run: 76s measured minus 48s for the two tests leaves about 28s.

## Non-goals

- Making the animated-image rendering itself faster.
- Changing when the critic runs or which model it uses.
- Reducing the context a session carries into apply (sessions by role already covers it).
- The 150s of `src/core` under `-short`.

## Deferred

- Profile `go test -short ./src/core` (150s) and mark or speed up its slowest tests.

## Tasks

- [x] 1.1 `src/core/cli/docs_animate_config_test.go`: start `TestDocsAnimateConfigGen` and `TestDocsAnimateConfigPublish` with `if testing.Short() { t.Skip("renders animated images; skipped with -short") }`. covers S1,S2. verify: `go test -short ./src/core/cli -run '^TestDocsAnimateConfig' -count=1 -v` prints two `--- SKIP` lines
- [x] 1.2 `src/core/skills/sdd-apply/SKILL.md`: in step 3 add a bullet after the background one (anchor a `-run` filter to the tests meant and add `-short` while iterating, since a bare word such as `Config` also matches slow unrelated tests; a targeted run that took over a minute goes to the background the next time); in step 4 replace the sentence "While iterating, `go test -short ./...` is the fast whole-tree check" with one saying the whole-tree `go test -short ./...` runs once, in the background, after the last code edit, which is after the critic's fixes when step 5 runs; in step 5 add a bullet that the author writes docs, the changelog fragment and task ticks while the reviewer reads. Extend `TestSkillApplyAgentHabits` in `src/core/skills/skills_test.go` with the three new phrases. covers S3,S5. verify: `go test ./src/core/skills -run '^TestSkillApplyAgentHabits$' -count=1`
- [x] 1.3 `src/core/skills/sdd-archive/SKILL.md` step 3: a whole-tree run that passed in this session after the last code edit is not repeated. Add `TestSkillArchiveNoRepeatSuite` to `src/core/skills/skills_test.go`. covers S4. verify: `go test ./src/core/skills -run '^TestSkillArchiveNoRepeatSuite$' -count=1`
- [x] 1.4 `CONTRIBUTING.md` (Local test loop): add the animated docs images to the tests `-short` skips, say to anchor a `-run` filter, and correct the sentence that says the nightly job runs the full suite (only CI does). Add `changelog.d/faster-apply-tests.md`. verify: `scripts/changelog-collect.sh --check` exits 0

## Validate

- [x] V1.1 `go test -short ./src/core/cli -run '^TestDocsAnimateConfig' -count=1 -v` covers S1
- [x] V1.2 `go test ./src/core/skills -run '^(TestSkillApplyAgentHabits|TestSkillArchiveNoRepeatSuite)$' -count=1` covers S3,S4,S5
- [x] V1.3 manual: `go test ./src/core/cli -run '^TestDocsAnimateConfig' -count=1 -v` prints two `--- PASS` lines (48s, run once in the background during apply, not re-run by `finish-apply`) covers S2
- [x] V1.4 manual: `time go test -short ./src/core/cli -run 'Config|Init|Setup|SkillsRefresh|Update|Help' -count=1` reports `ok` in under 40s (the first Acceptance bullet; run once) covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks; the archive is committed with the code.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 each name tests with an anchored `-run`; the 48s run is a manual line so `finish-apply` does not repeat it.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task is edited with the Edit tool and verified in a separate call.
- C5 Rule 5: Long test runs go in the background → V1.3 runs in the background; tasks 1.2 and 1.3 make the skills say when the whole-tree run happens.
- C6 Rule 7: One go-ahead per change between plan and PR → the user's "Fix both" covers the scope; push and PR are asked once, naming both.

## Review

- R1 Risks, `CONTRIBUTING.md` the nightly job does not run the full suite (it runs the real GitHub tracker check and `TestSoak`); only CI's `go test ./...` covers the skipped tests → the risk names CI only, and task 1.4 corrects the `CONTRIBUTING.md` sentence.
- R2 D2,V1.1 D2 rejected `-short` in Validate lines while V1.1 uses it → D2 now excepts a line whose purpose is to prove a skip.
- R3 D3,Q5, task 1.2 step 4 of the apply skill already calls `go test -short ./...` the check "while iterating", which would stand next to "once" → task 1.2 replaces that sentence, and Q5 is narrowed to the six phrases S5 checks.

## Gaps

- G1 Acceptance no task or Validate line measured the under-40s bullet → applied: V1.4, a manual timed run.
- G2 Observed whether any workflow passes `-short`, which would drop the two tests from CI → none: `.github/workflows/ci.yml:83` runs `go test ./...` and `CONTRIBUTING.md` forbids `-short` in a workflow.
- G3 Scope the `sdd-propose` skill also starts a second reader → none: its step 6b already tells the author to run `finish-propose` and write the gap check while the reviewer reads.
- G4 Scope `go test -short ./src/core` takes 150s → deferred: Deferred.
