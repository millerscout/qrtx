# Phase measure and report

Every run here spends usage. Ask the user before the first one, even when this phase is accepted, and say how many follow: smoke (5 short runs), a pilot of 2, then 15. Ask again before a rerun (up to 15 more).

Test: manual, V1.4.

- [ ] 3.1 Write the conditions into `sdd/changes/task-route-before-after/results.md` before any run: commit, task file hashes, `qrtx` build version (`go version -m`) and Claude Code version, D2 to D5, the full command lines with both `--version` specs, and the outcome rules. verify: the file exists before the first output folder, covers S12
- [ ] 3.2 After the user agrees, with `DISABLE_AUTOUPDATER=1`, checking usage and the Claude Code version before each command: `telemetrybench smoke` (its `subagent` check must pass); a pilot `run --runs 1` of both versions, read with `routes`, not counted, stopping unless both passed and followed; then calibration (`off`, 5 runs) and the alternating runs (5 each), all with `--task` the routing task, `model=opus,effort=medium,files=<that side>` and new folders outside any repository. verify: both `runs.jsonl` files, covers S12
- [ ] 3.3 `telemetrybench routes` on both runs files first and decide any rerun (D3); only then `qrtx telemetry compare --a off --b on` with the same store. Record the numbers, the verdict and the limits in `results.md`, with no session ids or local paths (D10). verify: both commands' output matches the file, covers S12
- [ ] 3.4 In the routing section of `README.md`, replace "Whether this saves anything is unmeasured." with the result and its limit and keep or revise the sentences after it so they agree; add a CHANGELOG line, and ask the user whether repositories that turned routing on should keep it. verify: the text agrees with `results.md`, covers S12
