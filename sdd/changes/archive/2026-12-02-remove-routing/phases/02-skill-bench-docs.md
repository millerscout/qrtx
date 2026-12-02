# Phase remove the skill, bench command and docs

Test: `go test ./skills/ ./scripts/telemetrybench/`

- [x] 2.1 In `skills/sdd-apply/SKILL.md` delete the three routing rules of step 3, and replace `TestSkillApplyRouting` in `skills/skills_test.go` with a test that the shipped text holds no routing rule and still holds the claim, scenario-coverage and `finish-apply` rules. verify: that test, covers S5
- [x] 2.2 A test that the previous skill text's route call, run as `qrtx change route --change tally --json`, gets an error naming an unknown subcommand. verify: the test, covers S6
- [x] 2.3 Delete `scripts/telemetrybench/routes.go`, `routes_test.go`, `route_task_test.go` and the folder `scripts/telemetrybench/testdata/route-task`, remove `routes` from `scripts/telemetrybench/main.go` and its usage text, and drop helpers only they used; reword the sample path in `diffcheck_test.go` that names the deleted `routes.go`. verify: `go test ./scripts/telemetrybench/` passes, and `telemetrybench routes` fails as an unknown command, covers S7
- [x] 2.4 Remove the "Model routing" section and the two command rows from `README.md`, the Model tiers section of `docs/format.md`, the `routing` section of `docs/config.md`, and the Routing records section, the `routes` command text and the routing mention in the purge text of `docs/telemetry.md`; keep the "Two setups of one task" text about `files=`. verify: the search in V1.4, covers S8
- [x] 2.5 Add to `CHANGELOG.md` under `Removed`: routing is gone, why, and the numbers (46.6% more, 5 runs each, noise band 18.0%), and that a leftover block is ignored. verify: the text matches the measured result, covers S8
- [x] 2.6 Write `docs/routing-evidence.md`: the paper is plausible and not adopted; each reason with its source (D8); what would change it: a baseline that was run, measured costs, a benchmark others can run. Remove the routing text from the README so it agrees (D9). verify: V1.5 and the search in V1.4, covers S9,S10
