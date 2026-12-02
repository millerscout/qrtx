```change
name: remove-routing
status: planning
packages: []
```

## Why

The before/after benchmark of per-phase model routing (change `task-route-before-after`) measured a regression. On one small two-phase change with the main session on opus at medium effort, routing on cost 46.6% more than off at API prices (median 0.3431 against 0.2341 USD, 5 runs each, all 15 passing and followed; noise band 18.0%). The opus share of an `on` run alone (0.2979) cost more than a whole `off` run. The README says routing is off by default and has no measured saving, so it carries code, a skill rule, records and docs for something that only costs more. Removing it is smaller than keeping it, and `git` history keeps the code if a long-session measurement ever makes it worth bringing back.

## User request

After the measurement showed routing costs more, remove the feature. The user asked whether any of the tooling being removed will be needed again; the answer is that the generic bench runner and `files=` stay, and what exists only for routing goes. The user also wants the AgentCompress paper (per-step precision routing, arXiv 2601.05191) recorded as plausible but not worth following until its results are shown on real runs.

## Acceptance

- `qrtx change route` and `qrtx change route-log` no longer exist, and `sdd-apply` no longer tells an agent to route, retry on another model or record attempts.
- A repository whose `.sdd.yaml` still has a `routing:` block, or whose roadmap has `tier=` attributes, keeps working: nothing errors and nothing changes for any other command.
- Routing records already in a telemetry store are still deleted by `telemetry disable --purge`.
- The README, `docs/` and the CHANGELOG say routing was removed and why, with the measured numbers; nothing else describes it as a feature.
- `telemetrybench run`, `compare` and `files=` still work; its `routes` command and the routing fixture are gone.
- `docs/routing-evidence.md` says the AgentCompress paper is plausible but not adopted, gives the checked reasons with their sources, and says what would change that.

## Requirements

- Q1 The `route` and `route-log` subcommands SHALL not exist, and a call to either SHALL fail without writing anything.
- Q2 Repositories set up for routing SHALL keep working: a leftover `routing:` block and `tier=` attributes SHALL be ignored by every command.
- Q3 Stored routing records SHALL stay removable with `telemetry disable --purge`, and report and status SHALL be unchanged.
- Q4 The shipped `sdd-apply` skill SHALL apply phases in the session without routing, and an older installed copy that still calls `route` SHALL carry on when the command is unknown.
- Q5 The bench SHALL keep its generic runner and `files=` and lose only what judged routing.
- Q6 The documentation SHALL describe routing only as removed.
- Q7 The repository SHALL record why the AgentCompress results are not followed yet, using only facts read from primary sources.

## Scenarios

- S1 (Q1) WHEN `qrtx change route --change <slug>` or `qrtx change route-log --change <slug> --attempt 1 --result pass` is run THEN it exits non-zero with `unknown change subcommand`, and no `routing-<date>.jsonl` file is created in the store.
- S2 (Q2) WHEN `.sdd.yaml` holds a well-formed `routing:` block that is valid, empty or of the wrong shape (a scalar, or a `models` key the old command rejected) THEN `change status`, `change verify`, `change finish-apply` and `skills install` give the same output and exit code as with no block.
- S3 (Q2) WHEN a roadmap phase line carries `tier="strong"`, `tier="standard"` or a value the old command rejected THEN `change status` and `change verify` succeed and report the same phases as without the attribute.
- S4 (Q3) WHEN the store holds `routing-<date>.jsonl` written by an earlier version THEN `telemetry report` and `telemetry status` ignore it, and `telemetry disable --purge` deletes it.
- S5 (Q4) WHEN `qrtx skills install` writes `sdd-apply` THEN the text holds no `qrtx change route`, `route-log`, `models.strong` or subagent-per-phase rule, and still holds the claim, Decision, scenario-coverage and `finish-apply` rules.
- S6 (Q4) WHEN an older installed `sdd-apply` runs `qrtx change route --change <slug> --json` against this build THEN the error names an unknown subcommand, the case that older text already treats as "apply as above and record nothing".
- S7 (Q5) WHEN `telemetrybench run` compares two versions with `files=` THEN it behaves as before (its existing tests pass), and `telemetrybench routes` fails as an unknown command.
- S8 (Q6) WHEN the repository is searched for `route-log`, `routing:` or `change route` outside `CHANGELOG.md`, test files and `sdd/changes/` THEN no match describes a feature that exists.

- S9 (Q6) MODIFIES task-route-before-after/S12 WHEN routing is removed THEN the README has no routing section and no claim about its cost, and the CHANGELOG `Removed` entry holds the measured numbers; the archived plan's S12 was true when it was archived.
- S10 (Q7) WHEN a reader opens `docs/routing-evidence.md` THEN it says the AgentCompress results are plausible and not adopted, lists each checked fact with its source, and lists what would change that.

## Decisions

- D1 Remove the feature, not only default it off. Rejected: keeping it off by default because it carries two subcommands, a config block, a record format, a skill rule and a bench command for a measured regression, and the README would still have to explain it.
- D2 Ignore a leftover `routing:` block and `tier=` attributes silently instead of rejecting them. Rejected: an error or a warning because `.sdd.yaml` is not decoded strictly today, repositories that turned routing on would break on upgrade, and old manifests and archives carry `tier=`. The `Tier` field and its parsing are deleted; a roadmap rewritten by qrtx drops the attribute.
- D3 Keep deleting `routing-*` files in `telemetry disable --purge`, with `sourceRouting` kept only for that. Rejected: dropping it because users who turned routing on have files qrtx created, and purge promises to remove everything qrtx wrote.
- D4 Leave `route-log` out of the recorded commands. Rejected: recording it because the command no longer exists and stored usage must not name it.
- D5 Keep `telemetrybench run`, `compare` and `files=`; remove `routes` and the routing fixture. Rejected: keeping the fixture because its skill copy and prompt are built around `route` and `route-log`, and git history keeps it if a new skill test needs a model. Rejected: removing `files=` because it is generic and is the way to compare two settings of one task.
- D6 Drop the deferred `task-route-long-session`, `task-route-light-tier` and `task-route-host-hook`. Rejected: keeping them because each presupposes routing; a future long-session measurement starts as a new plan that cites the archived result.
- D7 Say the removal in the CHANGELOG under `Removed`, and mark the README section gone, with the numbers. Rejected: editing the earlier `Added` entries because they were true for v0.9.0.

- D8 Record the paper in a short page, `docs/routing-evidence.md`, that cites only what was read directly from the paper (arXiv HTML v2) and the project page: FP16 cost is "calibrated estimation", the task-success scorer is not stated, SciQA-Multi and CodePlan have no results, the introduction says more than 32 points over INT8 while Table 1 shows 8.7, and the project page says its notebook is not a reproduction claim. Notebook facts known only from a subagent report stay out until the lines are opened and confirmed. Rejected: a longer review or a verdict on the paper because only plausibility and a bar for adopting it are needed, and an unverified claim in a public repository would be worse than none.
- D9 The README routing section and its measured sentence are deleted with the feature, and `task-route-before-after` is archived first while that sentence is still true. Rejected: editing the archived S12 because archived plans keep their history; this plan's S9 says what changes.

## Risks

- A user relies on routing and loses it on upgrade → the CHANGELOG says what was removed and why, a leftover block is ignored so nothing breaks, and the numbers show it cost more.
- An older `sdd-apply` copy still tells the agent to call `route` → the error is the unknown-subcommand case that text already handles (S6).
- Removing `Tier` changes a manifest when qrtx rewrites its roadmap → only the ignored attribute is dropped, and archived manifests are not rewritten.
- A shared file edited by many changes (CHANGELOG, README) conflicts → rebase on main before the apply PR.

Deploy: one binary release. Skills installed from an older version keep working (S6); `qrtx skills install` refreshes them.

Rollback: revert the pull request. Leftover routing records and config blocks were never touched.

## Observed

- Result of `task-route-before-after` (its `results.md` lands with that change): `qrtx telemetry compare --a off --b on` printed `verdict: regression`, change 46.6%, noise band 18.0%, 5 of 5 passed on each side.
- `repoconfig.go` decodes `.sdd.yaml` with `yaml.Unmarshal` and no `KnownFields`, so unknown keys are ignored today; `Routing` is only an undecoded `yaml.Node` that `route.go` reads.
- `roadmap.go` keeps `Tier` in `roadmapPhase`, reads `tier=` in the phase parser and writes it in `renderRoadmap`; `route.go` is the only code that validates its value.
- `cli/cli.go` dispatches `route` and `route-log`; an unknown change subcommand returns `unknown change subcommand: <name>`. `recorded` in `cli/telemetry.go` lists `route-log`.
- `telemetry/routing.go` holds `RoutingRecord` and `ReadRouting`; `telemetry/store.go` holds `AppendRouting` and `sourceRouting`, which `purge` deletes. `report` and `status` do not read routing files.
- `skills/sdd-apply/SKILL.md` step 3 holds the three routing rules (route each phase, record an attempt, retry once) and its route-failure case already says to carry on when the subcommand is unknown. `skills/skills_test.go` has `TestSkillApplyRouting`.
- The AgentCompress paper (arXiv 2601.05191, HTML v2, read directly) gives no formula for its TFLOPs cost, no split between quantization and pruning, no scorer for task success, no results for two of its three benchmarks, and an introduction claim of 32 points that Table 1 does not show; the project page (read directly) says its notebook is "not a reproduction claim".
- `scripts/telemetrybench/routes.go` and `routes_test.go` judge routing records; `route_task_test.go` and `testdata/route-task` are the fixture; `run.go`, `task.go` and `claude.go` hold the generic runner and `files=`.
- Docs that describe it: `README.md` (section "Model routing" and two command rows), `docs/format.md` (Model tiers), `docs/config.md` (`routing`), `docs/telemetry.md` (Routing records, the `routes` command and the sentence in the purge text), `doc.go`. No contract under `sdd/` or `testdata/` promises routing, so `existing_behaviour` is empty and `packages: []` is right.

## Assumptions

- The routing feature was released in v0.9.0 and v0.10.0 is current; nothing outside this repository imports `RouteChange` or `LogRoute`.
- A pre-v1 removal needs no deprecation period; the docs mark the block `Unstable until v1`.

## Non-goals

- No change to `telemetry report`, `status`, `compare` or the receiver.
- No replacement cost saving and no new tier.
- No edit of archived changes or of `task-route-before-after`'s own plan, which keeps its measured history.

## Deferred

- A long-session measurement of any delegation scheme: a new plan, only if someone asks for it.

## Tasks

### Phase remove the code
{: id="phase-01" status="accepted" file="phases/01-code.md"}

### Phase remove the skill, bench command and docs
{: id="phase-02" status="accepted" file="phases/02-skill-bench-docs.md"}

## Validate

- [ ] V1.1 `go test ./...` covers S1,S2,S3,S4
- [ ] V1.2 `go test ./skills/ ./scripts/telemetrybench/` covers S5,S6,S7
- [ ] V1.3 `go vet ./... && GOOS=windows go vet ./...` covers S2
- [ ] V1.5 `docs/routing-evidence.md` exists and holds the sources, the reasons and what would change the verdict, covers S9,S10
- [ ] V1.4 `git grep -n -E 'route-log|routing:|change route' -- . ':!CHANGELOG.md' ':!sdd/changes' ':!*_test.go'` prints nothing that describes a feature, covers S8

## Constitution

- C1 Rule 1 → this plan lives under `sdd/changes/remove-routing/`, passes `finish-propose` before any code changes, and is applied with `/sdd-apply`.
- C2 Rule 2 → the apply pull request also archives the change with `/sdd-archive` after `finish-apply` exits 0, before it is opened for review.

## Review

- R1 D1 `sdd/changes` hint: change.go, cli/tracker.go, cmd/qrtx/main.go, diffcheck.go, living.go, propose_context.go, sync_watch.go and scripts/telemetrybench/smoke.go use the planning directory as a path, comment or error text, and none touches routing → not a conflict because the removal never reads or writes another change's data.
- R2 A1,Q1 `route.go` alone leaves `RouteChange`, `LogRoute` and `routeTier` used by `route_test.go`, `cli/route.go` and `cli/cli.go`, and `ReadRouting` used by the bench `routes` code → task 1.1 deletes them together with `telemetry/routing.go` (task 1.3) in one phase, and 2.3 deletes the bench side.
- R3 Q2,S2 the `Routing` field of `RepoConfig` is read only by `route.go`, and yaml.v3 ignores unknown keys → task 1.2 deletes the field and `doc.go` (task 1.4) stops naming it.
- R4 S3,D2 `roadmap.go` reads `tier=` only through `blockAttr` and writes it in `renderRoadmap` → not a conflict because deleting both leaves the `{:` line parsed as before; task 1.2 names the three sites.
- R5 Q3,D4 `AppendRouting`, `ReadRouting` and the comments in `telemetry/store.go` and `cli/telemetry.go` still mention routing → task 1.3 deletes the functions, keeps `sourceRouting` for purge and fixes the comments.
- R6 Q5,S7 `settingsStore` is used only by the `routes` command through `preconditions` → not a conflict because `preconditions` keeps it and `guard.go` stays; the routes tests share no helper with the others, and task 2.3 edits the usage text.
- R7 Q4,S5 `skills/skills_test.go` asserts the routing rules and would fail → task 2.1 rewrites it, and task 2.4 lists the doc sites (`README.md`, `docs/format.md`, `docs/config.md`, `docs/telemetry.md`) and the CHANGELOG.
- R8 C1,C2 → not a conflict because they match Rules 1 and 2 of `sdd/constitution.md`.
- R9 Q6 `diffcheck_test.go` uses the text "telemetrybench/routes.go" as sample task paths → task 2.3 rewords it, since it is only data but names a deleted file.
