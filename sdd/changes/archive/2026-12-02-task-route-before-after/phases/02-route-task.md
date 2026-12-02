# Phase routing task

Test: `go test ./scripts/telemetrybench/`

- [x] 2.1 `scripts/telemetrybench/testdata/route-task/start/`: `go.mod.in` naming a module, a package with two exported stubbed functions (parse `name=count` lines; format them sorted), a visible test per function, and an sdd change with two accepted phases whose test is that function's test. No private names, and no word that matches a routing risk term (D9). verify: a test verifies the copied start, and on a copy with the solution and ticked boxes finish-apply succeeds, covers S5
- [x] 2.2 `versions/off/` and `versions/on/`, each a `.sdd.yaml` differing only in `routing.enabled`. verify: a test runs both through the runner with the stand-in and calls `RouteChange` on each resulting working directory, covers S1,S5
- [x] 2.3 `task.json` and `prompt.md`: tools include `Agent`; allowed rules include `Agent`, `Bash(qrtx *)` and the Go commands the skill, phase tests and Validate lines need; the prompt tells the agent to read `.claude/skills/sdd-apply/SKILL.md`, follow it for the change, run each command on its own, start no subagent except for a routed phase (telling subagents the same), and not commit; timeout 900 seconds. verify: a test finds an allowed rule for every command in the task's manifest and phase files, covers S5
- [x] 2.4 The task's copy of `sdd-apply`, with a test that it equals the shipped text. verify: the test, covers S7
- [x] 2.5 Hidden test in the package `zzcheck` under `hidden/`, `check` being `go test -count=1 ./zzcheck`, and a reference solution under `testdata/`; generalise the stand-in to copy a solution folder (D8). verify: start fails, solution passes, also beside a broken extra test file, covers S6
