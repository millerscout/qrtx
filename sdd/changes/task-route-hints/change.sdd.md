```change
name: task-route-hints
status: complete
packages: []
```

## Why

Every phase of a change is applied on whatever model the agent happens to run, so a docs phase costs as much as a locking phase. The idea taken from AgentCompress (arXiv 2601.05191) is "choose compute per task". qrtx hosts no model, so here it means: fixed rules give each roadmap phase a tier, and `sdd-apply` runs the phase on that tier's Claude model, behind a toggle that is off by default. One telemetry screen on one exercise showed Sonnet 51 percent cheaper than Opus at API prices with all runs passing; the saving on a subscription limit is not measured.

## User request

Plan the integration of https://github.com/Mudassiruddin7/AgentCompress, possibly as a rewrite inside qrtx, with the research cited in its own document. The user answered "Yes, plan it", "Yes, revise it" to measuring first, and "Usage-only check". On 2026-11-30, after both attempts of the first usage block were disturbed by other Claude use, the user said the goal is to implement it and answered: "lets implement with a feature toggle and later do the b4 after".

## Acceptance

- **Off by default:** with no `routing` block in `.sdd.yaml`, apply, `change status`, existing manifests and files behave as before.
- **Visible hint:** `qrtx change route --change <slug>` shows a tier, a model and reasons for each phase, and `--json` gives the same with the toggle state.
- **Toggle on:** `sdd-apply` runs each open phase on its tier's model when the host allows it, and retries a failed `standard` phase once on `strong`.
- **Safe rules:** on a table of archived phases that the user has reviewed, no phase labelled `strong` is routed `standard`.
- **Override:** a `tier` attribute on a roadmap line wins over the rules and survives accepting a phase and writing phase tasks.
- **Ready for before/after:** with a `routing` block, on or off, each phase attempt leaves a record that names the session, tier, test result and the model qrtx chose, empty when it chose none.

## Requirements

- Q1 The rules SHALL give `strong` to phase text that holds a listed risk term, matched without regard to case where a word starts: at the start of the text or after any character that is not a letter or digit. Every other readable phase SHALL get `standard`.
- Q2 A benchmark test SHALL run the rules over labelled rows stored under `testdata/fixtures/route_bench/`, fail when a `strong` row is routed `standard`, and log the exact matches of the rules, those of always-`standard`, and how many rows the rules route `standard`.
- Q3 `qrtx change route --change <slug>` SHALL print one entry per roadmap phase in roadmap order, whatever its status. A change whose roadmap names no phase file SHALL get one entry for its task files: `phases/*.md` when that folder exists, else the `## Tasks` section.
- Q4 A non-empty `tier` attribute of `standard` or `strong` on the attribute line of a roadmap phase SHALL replace the computed tier, with source `override`, even when the phase file cannot be read. Any other non-empty value, or a `tier` in a roadmap that names no phase file, SHALL be an error.
- Q5 A phase without an override whose file is missing, unnamed, unreadable, empty or outside the change directory SHALL get `strong`, with source `rules` and a reason saying the phase could not be read.
- Q6 `--json` SHALL print `slug`, `configured`, `enabled`, `models` (the configured model of `standard` and of `strong`, whether or not a phase uses it) and `phases`, each with `id`, `phase`, `file`, `status`, `tier`, `model`, `source` (`rules` or `override`) and `reasons`, all keys always present.
- Q7 `route` SHALL write nothing, and existing commands, JSON goldens and manifests without `tier` SHALL behave as before.
- Q8 `.sdd.yaml` SHALL accept a `routing` block with `enabled` (default false) and `models`, a map from `standard` and `strong` to a model name (defaults `sonnet` and `opus`). Another key under `models`, an empty name or a non-boolean `enabled` SHALL be an error of `route` and `route-log` only; other commands SHALL ignore the block's content. `configured` is true when the block exists.
- Q9 `qrtx change route-log --change <slug> [--phase <id>] --attempt <1|2> --result <pass|fail> [--model <name>] [--agent <id>]` SHALL append one JSON line to `routing-<date>.jsonl` in the local telemetry store directory (`$QRTX_TELEMETRY_DIR`, else the default that `docs/telemetry.md` names), readable by the owner only and never inside the repository, with `time`, `project`, `project_hash`, `slug`, `phase`, `tier`, `source`, `enabled`, `attempt`, `result`, `model`, `agent` and `session`; `phase`, `tier`, `source` and `enabled` come from qrtx, and an unknown value stays an empty string. `--phase` SHALL be omitted only for the whole-change entry. It SHALL fail, writing nothing, without a `routing` block, for an unknown or missing phase or for a bad flag value.
- Q10 When `route --json` reports `enabled` and the host can run a subagent on a chosen model, `sdd-apply` SHALL run each open phase in a subagent on that entry's `model`, run the phase's test itself, and record the attempt. A host that cannot SHALL apply in place, say that the tier was not applied, and record the attempt without a model.
- Q11 With `enabled` false and `configured` true, `sdd-apply` SHALL apply as before and record each attempt without a model. With `configured` false, or when `route` fails for any reason, a qrtx without it included, it SHALL apply as before, record nothing and, for a failure other than a missing subcommand, tell the user.
- Q12 A failed `standard` phase whose tier was applied SHALL be retried exactly once on the `strong` model, keeping the first attempt's edits; a second failure, or a failed `strong` phase, SHALL stop the apply as a failed test does today.

## Scenarios

- S1 (Q1) WHEN a phase of one documentation task also says "Migrate the stored claims" THEN its tier is `strong` and a reason names the matched term; "embrace" does not match the term `race`, and "block" does not match `lock`.
- S2 (Q1) WHEN a phase says `QRTX_CREDENTIALS`, "lockfile" or "goroutine" on a continuation line THEN its tier is `strong`; a phase with no term is `standard`.
- S3 (Q2) WHEN `go test . -run TestRouteBench -v` runs THEN it passes and logs the three counts; a table test shows that the same check fails for a `strong` row routed `standard`.
- S4 (Q3) WHEN the change has roadmap phases marked `review`, `accepted` and `planning` THEN all three are listed in order with their status.
- S5 (Q3) WHEN the change keeps its checkboxes in `change.sdd.md`, or has `###` headings and no phase file THEN there is exactly one entry with empty `phase` and `file`; when it also has a `phases/` folder, a risk term in one of those files makes the entry `strong`.
- S6 (Q4) WHEN a roadmap line holds `tier="light"` or `tier="huge"` THEN the command exits non-zero and the error names the phase, the value and the two allowed values; a `tier` in a roadmap that names no phase file also exits non-zero, saying why.
- S7 (Q4,Q7) WHEN a roadmap with a `tier` is accepted and its phase tasks are written, or is parsed and rendered again THEN the attribute is still there.
- S8 (Q5) WHEN a phase has no override and its file is missing, unnamed, empty, `../x.md` or a symlink leaving the change THEN it is listed `strong` with a reason, and the other phases are routed normally.
- S9 (Q6,Q8) WHEN `.sdd.yaml` has no `routing` block THEN `--json` has every key with `configured` and `enabled` false and the default models; WHEN it sets `models.standard` THEN that name is in the `standard` entries; WHEN no phase is `strong` THEN `models` still names the `strong` model.
- S10 (Q8) WHEN `models` holds `light`, an empty name, or `enabled` is not a boolean THEN `route` and `route-log` exit non-zero naming the key and `change status` works as before.
- S11 (Q7) WHEN `route` runs THEN no file in the repository changes; WHEN a manifest holds no `tier` THEN rendering it and the JSON goldens give the same bytes as before.
- S12 (Q3) WHEN the change does not exist or `--change` is missing THEN the command exits non-zero with a message.
- S13 (Q9) WHEN two attempts are recorded THEN the store's routing file holds two lines with every field, the repository is unchanged, and the lines have the session of the caller and the tier qrtx computed.
- S14 (Q9) WHEN `route-log` runs without a `routing` block, with attempt `3`, result `ok` or an unknown phase THEN it exits non-zero and no file is created or changed.
- S15 (Q10,Q11) WHEN the installed `sdd-apply` text is read THEN it tells the agent to read `change route --json`, what to do for each of the three toggle states, a failing `route` and a host that cannot choose a model, and it names no host or model.
- S16 (Q12) WHEN the `sdd-apply` text is read THEN it allows one retry on `strong` for a failed `standard` phase, keeps the edits and stops after the second failure.

## Decisions

- D1 Deterministic rules in `route.go`. Rejected: porting the AgentCompress controller because qrtx hosts no weights, the repository has no license file, and the authors' notebook does not reach the paper's results.
- D2 Build the hint, the toggle and the apply step now. Rejected: waiting for a subscription usage check because both attempts at its first block were disturbed by other Claude use and the user chose to implement behind a toggle.
- D3 Off by default, in `.sdd.yaml`. Rejected: on by default because the saving on a usage limit and the quality on real phases are unmeasured.
- D4 Two tiers, mapped to model names in config. Rejected: model names in code because the user wants to try Haiku and other models later; a third tier because nothing shows it saves.
- D5 qrtx sets no effort level and starts no model; the host's agent does the delegation. Rejected: a qrtx runner that calls Claude because qrtx would then handle sign-in and permissions.
- D6 The skill reads the toggle and models from `route --json`. Rejected: the agent parsing `.sdd.yaml` because two readers could disagree.
- D7 `## Rollback:`, `Deploy:` and `## Risks` do not affect the tier. Rejected: forcing `strong` on a non-n/a `Rollback:` because those lines are per change, and nine of the eleven archived changes with phase files have one.
- D8 The benchmark fails only on `strong` routed `standard`; exact matches are reported. Rejected: an 80% held-out gate because the author of the rules sees all 38 phases, which come from only eleven changes.
- D9 Fixture rows hold a copy of each phase's text. Rejected: reading `sdd/changes/archive/` from the test because the fixture must stay stable and part of the module download.
- D10 A separate `route` subcommand. Rejected: new keys in `change status` because its output is read by hosts and pinned by tests.
- D11 A bad `tier` value is an error of `route`, and apply then runs without routing. Rejected: warning and using the rules because a typo in an override would silently lower a phase; stopping apply because a repository with routing off must behave as before.
- D12 `RouteChange` is exported for `cli` and listed as unstable in `doc.go`. Rejected: declaring it stable before anything else uses it.
- D13 `WriteRoadmap` replans from the request and resets statuses, so it also starts without tiers. Rejected: merging old tiers into a new plan because phase ids may name different work.
- D14 An unreadable phase gets `strong`. Rejected: `standard` because with the toggle on it would lower a phase that nothing looked at.
- D15 One retry, keeping the edits. Rejected: reverting the failed attempt because apply must not discard files in the user's tree; more retries because they hide a plan problem and spend usage.
- D16 Records are written when the block exists, on or off, into the local owner-only telemetry store. Rejected: the change directory because archive would commit and push session and agent ids; recording only when on because the "before" side would have no record; telemetry events alone because they cannot say which phase or result a token belongs to.
- D17 The labels are approved by the user accepting the command phase. Rejected: an approval inside a task because apply would carry on past it.
- D18 Subscription usage stays unmeasured; the files under `usage-check/` are kept as a record and reusable exercise. Rejected: deleting them because the later before/after can reuse the task and scripts.
- D19 `route --json` lists the models of both tiers (user, during apply, 2026-11-30). Rejected: a retry model on each phase entry because it repeats one name; retrying only when some phase shows the strong model because Q12 would fail for a change whose phases are all `standard`.

## Observed

- `roadmap.go`: `parseRoadmap` reads `id`, `status` and `file` with `parseBlockLine`; `blockAttr` can read a further `tier` attribute. `renderRoadmap` rebuilds attribute lines from `roadmapPhase`.
- `repoconfig.go`: `RepoConfig` decodes `.sdd.yaml`; a missing file is an empty config. This repository has no `.sdd.yaml`.
- `change.go`: `SummarizeChange` and `taskFiles` give status and task files. `cli/cli.go` `runChange` dispatches the `change` subcommands, and its usage string lists them.
- `skills/sdd-apply/SKILL.md` has one step that implements open phases; `skills/skills_test.go` rejects host names in skills. `sdd-apply` today names no model.
- `cli/sync.go` resolves the calling session with `qrtx.ResolveSession`; the telemetry hook exports `QRTX_SESSION`. `qrtx telemetry status` on 2026-11-30 showed telemetry enabled and the receiver running on this machine.
- `docs/telemetry.md`: the session report gives tokens and cost per model and agent name; an advisor sends no request event.
- `propose_bench.go` has `loadPlanJSONL`, used with fixtures under `testdata/fixtures/`.
- Apply, 2026-11-30: `find sdd/changes/archive -path '*/phases/*.md'` finds 38 phase files in 11 of 24 archived changes (the plan's earlier count of 21 was wrong for this checkout). 38 labels (17 `strong`) were written before any rule. The initial terms matched 20 phases and routed 4 `strong` ones `standard`. With `rewrit`, `listener` and `worktree` added to catch them, the rules route 12 `standard`, none of them labelled `strong`, and match 29 labels exactly (always-`standard`: 21).
- `usage-check/results.md` holds the screen result and both disturbed attempts.
- Apply, 2026-11-30, phase 4: `models` added to `route --json` (D19). `qrtx change finish-apply` exited 0 with V1.1 to V1.4 run and V1.5 skipped as manual; V1.5 had not run then.
- V1.5, 2026-11-30 (user: "Run V1.5"): **passed**. Fixture `~/bench/route-v15` (one `standard` phase, `routing.enabled: true`), `qrtx` built from this branch, main session `--model opus --effort medium`, advisor off, hooks on. The agent was told to read and follow the fixture's `.claude/skills/sdd-apply/SKILL.md`, because a personal skill of the same name may otherwise be used. It started a subagent on `sonnet`, ran the test itself, and recorded attempt 1 `pass` with model `sonnet`. `qrtx telemetry report --session` showed `claude-opus-5-5` 12 requests, 0.1800 USD, and `claude-sonnet-5-5` 3 requests, agent source `agent:custom`, 0.0351 USD (API-price estimates). Stream in `~/bench/route-v15-run/stream.jsonl`, sha256 `dae1e140c663f3eab53d767757366df586bb7e236f0680f8e9d28eadd9e6d201`. Not exercised: retry, `enabled: false`, a failing `route`, a host without model choice. No saving was measured.
- Apply, 2026-11-30, phase 3: a record's `phase` is the phase `id` of `route --json`; `change route` is left out of the stored telemetry commands (Q7); `project` is `ProjectID` and `project_hash` its hex suffix. A fallback session id is recorded empty. A phase without an id gets the slug of its heading. Keys directly under `routing` other than `enabled` and `models` are ignored. `go test ./...`, `go vet ./...` and `GOOS=windows go vet ./...` passed.

## Assumptions

- The agent drafts the 38 labels (`standard`, `strong`: the lowest tier judged safe) and the user reviews them.
- The initial risk terms are `migrat`, `concurren`, `race`, `deadlock`, `credential`, `secret`, `authoriz`, `delet`, `data loss`, `lock` and `goroutin`. The rules phase may change the list while Q1, Q2 and S1 hold; it added `rewrit`, `listener` and `worktree`.
- The host that runs `sdd-apply` with the toggle on can start a subagent on a named model and wait for it.

## Risks

- A subagent starts without the main conversation, and the main agent still runs on its own model → routing can cost more than it saves; off by default and measured by the before/after.
- A `standard` model passes the phase test with worse work → the same test and Validate gate both; review the first routed changes.
- A retry on top of a failed attempt can inherit its mistakes → one retry only, then stop.
- The agent follows the skill text loosely → each attempt is recorded, and the manual check in Validate watches one real apply.
- 38 phases from one repository can overfit the term list, and three terms were added to fit four of them → no saving or safety on new phases is claimed from the benchmark.
- Installed skill copies that the user edited are not updated without `--force` → the docs and changelog say so.
- Other worktrees edit `runChange` in `cli/cli.go` → rebase before apply.

Deploy: release qrtx, then reinstall the skills (`--force` for an edited copy), a personal `sdd-apply` included because it may be used instead of the project's copy; routing stays off until a repository sets `routing.enabled: true`.

Rollback: set `routing.enabled: false`, or remove the block to stop records too; routing record files may stay, and `qrtx telemetry disable --purge` removes the store.

## Non-goals

- No weights, quantization or trained controller, and no code from the AgentCompress repository.
- No `light` tier and no effort setting.
- No host hook, no proxy and no change to the main session's model.
- No handling of Claude credentials by qrtx, and qrtx starts no model.
- No before/after measurement in this change.

## Deferred

- `task-route-before-after`: apply the same fixed change in fresh copies with `routing.enabled` false and true, alternating, several runs each; compare cost per change and per model from local telemetry, pass rate and retries from the routing records. "Before" means the toggle-off runs of that comparison, not earlier unrelated work. `telemetrybench` must allow subagents first. Joining tokens to a phase uses the record's session, agent and time.
- `task-route-light-tier`: a third tier on Haiku, and later experiments across Haiku, Sonnet and Opus (asked for 2026-11-30). A tier is added only if a measurement shows it saves usage.
- `task-route-host-hook`: a host router, only if the records show misroutes the rules cannot fix.

## Tasks

### Phase usage check
{: id="phase-01" status="accepted" file="phases/01-usage-check.md"}

### Phase rules and benchmark
{: id="phase-02" status="accepted" file="phases/02-rules-and-benchmark.md"}

### Phase route command and toggle
{: id="phase-03" status="accepted" file="phases/03-route-command.md"}

### Phase apply follows the route
{: id="phase-04" status="accepted" file="phases/04-apply-routing.md"}

## Validate

- [x] V1.1 `go test . -run 'TestRoute' -v` covers S1,S2,S3,S4,S5,S7,S8,S9,S10,S13
- [x] V1.2 `go test ./cli/ -run 'TestChangeRoute|TestSkillCommandsExist'` covers S6,S11,S12,S14
- [x] V1.3 `go test ./skills/` covers S15,S16
- [x] V1.4 `go test ./... && go vet ./...` covers S11
- [x] V1.5 manual: spends usage, only after the user agrees: in a copy of a small change with `routing.enabled: true`, run `sdd-apply` and confirm from the routing records and `qrtx telemetry report --session` that a `standard` phase ran on the `standard` model.

## Constitution

- C1 Rule 1 → the plan lives in this repository under `sdd/changes/task-route-hints/` and passes `finish-propose` before any code changes.

## Review

- R7 Q9,D16 records in the change directory would be committed with session ids, against the local-only handling in `docs/telemetry.md` → Q9, S13, D16 and task 3.4: the local telemetry store.
- R2 Q3,Q9 the whole-change entry has no phase id for `route-log` → Q9: `--phase` is omitted for it.
- R3 Q7,Q8,S10 a typed `routing` field would make a bad value break every command that loads `.sdd.yaml` → Q8, S10 and task 3.2: only the route code checks it.
- R4 A1,D11,Q11 a bad `tier` would stop apply in a repository with routing off → Q11, D11 and task 4.1: apply runs without routing and says so.
- R5 Q12,Q10 a retry on `strong` is impossible on a host that cannot choose a model → Q12: only when the tier was applied.
- R6 [M2] other users of `sdd/changes` (cli/tracker.go, cmd/qrtx/main.go, living.go, propose_context.go, scripts/telemetrybench and others) → not a conflict because they read manifests and phase files or build paths, the routing records live outside `sdd/changes`, and the term list M2 is data used only by the new rules.
- R1 Q5,D14 an unreadable phase was routed `standard`, which with the toggle on would lower unseen work → Q5, S8 and D14: `strong`.
