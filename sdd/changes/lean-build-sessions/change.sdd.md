```change
name: lean-build-sessions
status: planning
packages: []
issues: ["kaneo:zqh9ffrr7or2j1panefy3lzo"]
```

## Why

A build session spends its context before it spends its time. On 2026-12-26 the change `global-tracker-defaults` needed three build sessions for 31 tasks: each started with about 74k of the 319k tokens at which Claude Code compacts already used, and the second read 121k more before its first edit. Rotation lines arrive only at task ticks, the handoff names a model one version behind, and the apply skill has no rule about how to read source. This change fixes those four, and ships, off by default, a builder agent with six tools that `/sdd-apply` can hand a phase to, so the fixed cost is paid once per change instead of once per rotation. Whether the builder saves anything is not known: it stays off until a trial on a real change says so.

## User request

{: id="user-request"}
Lean build sessions

After a build session of `global-tracker-defaults` ran "more than 10 minutes" and handed off, the user asked: "do check if any improvement should be made also and otpimization", then "lets check those 5 opportunities, also a way to improve the fixed overhead? we use qrtx already we should manage to reduce it", and answered "Plan it" to "Plan these fixes as one qrtx change with /sdd-propose?". The five opportunities named were: the fixed overhead of a session, whole-file reads, the margin before compaction, the refused automatic start, and sessions left open after a handoff. The stale default in `src/core/repoconfig.go` (`DefaultHandoffModel`) was a sixth, fixed by hand in one worktree and asked for here as the default.

Started from qrtx change `lean-build-sessions`.

Tracker: `kaneo:zqh9ffrr7or2j1panefy3lzo` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/zqh9ffrr7or2j1panefy3lzo)
## Acceptance

- **Warned in time:** a build session that edits source for a long stretch is told to prepare its handoff, and to stop, at its next edit after the limit, not only at its next task tick.
- **Right model:** a handoff with no `handoff_model` set starts the next session on `claude-sonnet-5-6`.
- **Reads less:** the apply skill tells a session to read source by search and line range, and to leave the next session a short list of where to look.
- **One go-ahead covers archiving:** where sessions start their successor, the apply skill says the go-ahead that named archiving also covers it, so a session does not ask again.
- **A builder to try:** after `qrtx install`, a project can turn on `apply_builder: phase`, and `/sdd-apply` then hands each phase to a builder agent that has only file, search and shell tools; with the key absent nothing changes.
- **Measurable:** one command prints, for the sessions that built a change, how much context each started with, peaked at and spent before its first edit, with builder use counted apart; the numbers for `global-tracker-defaults` are recorded as the baseline.
- **Honest claim:** the docs say the builder is off by default and unmeasured, and what result would change that.

## Requirements

- Q1 `sync rotate --hook` SHALL give the rotation line that is due after an Edit or Write of any file of the project that is not another change's plan, and SHALL stay silent in every other case as before.
- Q2 `scripts/rotationbench` SHALL replay the rule of Q1, so its counts match what the hooks do.
- Q3 `change handoff` SHALL name `claude-sonnet-5-6` when `handoff_model` is unset, and SHALL keep honouring a set value, `off` and `inherit`.
- Q4 The shipped `sdd-apply` skill SHALL carry a rule for reading source by search and range, a rule for the handoff Notes to say where the next phase looks, and SHALL say that a go-ahead that named archiving covers archiving each child that hands back and a session replaced because its context is full.
- Q5 `qrtx install` SHALL write the builder agent file next to the user-level skills, keep a copy the user edited, report it in `install --check`, and `qrtx remove` SHALL remove only that file; `qrtx update` SHALL refresh a copy that is there and create none.
- Q6 `.sdd.yaml` SHALL accept `apply_builder` with the values `off` and `phase`, default `off`, through `qrtx config`.
- Q7 The shipped `sdd-apply` skill SHALL hand a phase to the builder agent only where `apply_builder` is `phase`, keep claims, the phase test and ticks in the main session, and build the phase itself when the builder fails.
- Q8 `scripts/buildbench` SHALL read transcripts, change nothing, and print per session the context figures of Acceptance with builder requests counted apart.
- Q9 The documentation SHALL record the baseline, without session ids or local paths, and claim nothing about the builder that was not measured.

## Scenarios

- S1 (Q1) MODIFIES rotation-phase-boundary/S11 WHEN the hook input is a `PostToolUse` of `Edit` or `Write` whose `file_path` is a source file inside the project (for example `src/core/x.go`), a change is picked, no compaction was recorded and the transcript is at 205k THEN `sync rotate --hook` prints one JSON object whose `additionalContext` is the prepare line; WHEN a second such edit follows at 210k THEN it prints nothing.
- S2 (Q1) WHEN the edited file is outside the project root, or under `sdd/changes/archive/`, or under `sdd/changes/<slug>/` of a change that is not the picked one, or no line is due, or the transcript, the plan or `.sdd.yaml` cannot be read, or the directory is not a qrtx project THEN the hook prints nothing and exits 0; WHEN the hook input holds a non-empty `agent_id` (the call was made by an agent inside the session), for an Edit, a Write or a `change tick` command, THEN no rotation line is printed and the session's rotation marker is not written, so the main conversation's next call still gets the line.
- S3 (Q1) WHEN a source edit arrives at 315k (no compaction recorded, so the ceiling is 311950) THEN the hook prints the ceiling line once; WHEN the next user prompt arrives at 316k THEN `sync inbox --hook --brief`, the hook that gives the line on a prompt, adds no rotation line, because the same marker already holds that step.
- S4 (Q2) WHEN `rotationbench` replays a transcript of a session that works on a change and edits a source file past the phase limit before its next tick THEN the new rule counts the prepare at that edit, an edit under `sdd/changes/archive/` counts for neither rule, and the earlier rule's counts are unchanged; its header says that it cannot tell another change's folder from the picked one, because a transcript does not name the picked change.
- S5 (Q3) MODIFIES handoff-session-model/S1 WHEN `.sdd.yaml` has no `handoff_model` THEN `change handoff`, its `--json`, each launch line and the in-app start step name `claude-sonnet-5-6`, and `qrtx config list` shows that id as the default; WHEN `handoff_model: claude-sonnet-5-5` is set THEN that id is named everywhere instead.
- S6 (Q4) WHEN `qrtx skills install` writes `sdd-apply` THEN its text tells the agent to find a symbol by search and read the lines around it, to read a whole file only when it is short or about to be rewritten, and to write under the handoff Notes the files and symbols the next open phase touches.
- S7 (Q4) WHEN the same text is read THEN the go-ahead bullet says that, where `handoff_in_app` is on, a go-ahead that named archiving covers archiving each child that hands back and a session replaced because its context is full, and the sentences `A change needs at most one go-ahead between its accepted plan and its pull request` and `stands in for `accepted` on every roadmap line` are still there.
- S8 (Q5) WHEN `qrtx install` runs on an empty config folder THEN `agents/qrtx-builder.md` exists beside `skills/`, its frontmatter names `qrtx-builder`, lists exactly the tools Read, Edit, Write, Bash, Grep and Glob and holds no `model` key, and a second run reports it unchanged; WHEN `qrtx skills install` (with or without `--dir`) or `qrtx init` runs in a project THEN no agent file is written and their output is what it was.
- S9 (Q5) WHEN the installed file differs from the bundled one THEN `qrtx install` keeps it and says so, as it does for an edited skill; WHEN `qrtx remove` runs THEN an unedited `qrtx-builder.md` is gone, any other file in `agents/` is untouched, and `agents/` itself is removed only when it is left empty.
- S10 (Q5) WHEN an install made by an older qrtx has no `agents/qrtx-builder.md` THEN `qrtx install --check` names it missing and exits non-zero, and `qrtx install` creates it without changing the hooks, the permissions or the CLAUDE.md block; WHEN `qrtx update` runs on that install THEN it creates no agent file, and WHEN the file is there as an older bundled copy THEN `qrtx update` replaces it with the current one.
- S11 (Q6) WHEN `.sdd.yaml` has no `apply_builder` THEN `qrtx config get apply_builder` prints `off` and `qrtx config list` shows it with default `off`; WHEN `qrtx config set apply_builder phase` runs THEN the key is written and `get` prints `phase`; WHEN `set` is given any other value THEN it exits non-zero and writes nothing; WHEN the file holds another value by hand THEN `get` prints `off`.
- S12 (Q7) MODIFIES remove-routing/S5 WHEN `qrtx skills install` writes `sdd-apply` THEN its text holds one builder paragraph that applies only when `qrtx config get apply_builder` prints `phase` (any other output, an error included, means skip the paragraph), names the agent `qrtx-builder`, runs one builder at a time, has the main session run the phase test and tick the tasks, and has it build the phase itself when the builder fails, its test fails, or no agent of that name is available (it then tells the user in one line to run `qrtx install`); the text still holds none of `qrtx change route`, `route-log`, `models.strong`, `subagent`, `--model` and `routing`.
- S13 (Q8) WHEN `buildbench --dir <fixtures> --change demo` reads a folder with two sessions of change `demo`, one of which has a `subagents/agent-*.jsonl` file THEN it prints one row per session with its first-request context, peak context, context at its first Edit or Write, requests, output tokens, cache-read and cache-creation tokens, the builder's requests and tokens in their own columns, and a total row; a request stored twice counts once; the command exits 0 and no file under `<fixtures>` changes.
- S14 (Q8) WHEN no session in `--dir` worked on the named change THEN the command says so and exits non-zero; WHEN a transcript holds a line that is not JSON THEN the line is skipped and the count of skipped lines is printed.
- S15 (Q9) WHEN the change is built THEN `docs/routing-evidence.md` holds a section on the builder with the baseline rows for `global-tracker-defaults`, holds no session id and no home path, says the builder is off by default and unmeasured, and names the result that would make it the default.

## Decisions

- D1 The mid-turn rotation line is due after an Edit or Write of any file inside the project root that is not under another change's folder or the archive. Rejected: ticks and plan edits only (rotation-phase-boundary D9), because the second build session crossed the phase limit while editing source at 196k and got its first line at 253k, at its next tick. Rejected: every tool call, because the hook reads the transcript tail each time and a line in the middle of a read cannot be acted on.
- D2 The ceiling stays at 85% of the compaction point. Rejected: 80% now, because both sessions handed off without a compaction (peaks 289k and 300k of 319k), the share was set from a `rotationbench` replay (rotation-phase-boundary D1), and D1 above removes the cause of the late line; the backlog card that reruns the bench owns any new share.
- D3 `DefaultHandoffModel` becomes `claude-sonnet-5-6`, still one constant. Rejected: the alias `sonnet` (handoff-session-model D2: the session tool and the launcher take a model id). Rejected: the model of the session that hands off, because a planning session on another model would start builds on it, the mistake the key exists to prevent.
- D4 No command that prints a trimmed plan. Rejected: a `change apply-context` subcommand, because in the measured plan the sections apply does not read were 10.3k of 36.7k characters, about 2.6k tokens per session against some 215k of work.
- D5 The reading rule is skill text. Rejected: a hook that blocks `cat` of a source file, because reading a short file whole is right, and a blocked command costs a turn.
- D6 The builder is an agent file with six tools and no `model` key, so it runs on the session's model. Rejected: a cheaper model per phase, because that is the routing that measured 46.6% dearer (`docs/routing-evidence.md`). Rejected: the general-purpose agent, because it carries every tool of the session, connectors included.
- D7 `apply_builder` is `off` or `phase`, default `off`. Rejected: on by default, because nothing is measured and routing shipped the same way before it was removed. Rejected: no key and a trial from a hand-edited skill, because a trial has to run the text that would ship.
- D8 The main session keeps the claims, runs the phase's test and ticks; the builder never ticks, commits or pushes, and reports the files it changed and the commands it ran. Rejected: the builder ticking, because a tick would then rest on an unchecked report, and the tick's rotation line would land in the builder.
- D9 The agent file belongs to the `skills` part of an install. Rejected: a new `agents` part, because manifests written by older versions list their parts and would read as partial installs.
- D14 Only `qrtx install` writes the agent file, at `agents/qrtx-builder.md` in the tool's config folder, through its own function in `src/core/skills`, not as one more result of `Install` or `InstallKeep`. Rejected: also writing it from `qrtx skills install` and `qrtx init`, because `--dir X` would put it outside the folder the user named, `Install` fails on an edited copy where the agent must be kept, and `TestInstall` counts one result per skill. A project without a user-level install builds in the session (S12).
- D10 The trial on a real change is its own change, `lean-builder-trial`. Rejected: inside this one, because Rule 2 archives this change with its pull request and a trial needs another change built with the key on.
- D11 `buildbench` picks the sessions that ran `qrtx change tick --change <slug>`, which leaves out the session that only planned the change, and results are written as numbers. Rejected: session ids as arguments recorded in the plan, because committed files hold no session ids (task-route-before-after D10).
- D12 The apply skill names archiving as covered only where `handoff_in_app` is on and the go-ahead named it, for each child that hands back (`parent-handback`, merged while this change was built) and for a session replaced because its context is full; constitution Rule 7 is not edited. Rejected: archiving on any go-ahead, because the handoff's own step archives "only after … the user's go-ahead named archiving" (`src/core/handoff.go`).
- D13 A start that auto mode refuses is still reported in one line and not retried, as the skill says today. Rejected: any wording that gets the session started another way, because the refusal is the user's own guard.

## Risks

- A builder reports work it did not do → the main session runs the phase test and reads `git status --short` before it ticks (D8, S12).
- A phase is too large for the builder's own context → the paragraph tells the main session to build the phase itself when the builder fails; the trial records how often that happened.
- Hooks also run for the tool calls of any agent inside a session, so its edits could take the once-only rotation line from the main conversation → the line is skipped, marker untouched, when the hook input holds `agent_id` (S2).
- The rotate hook now reads the transcript tail on every project edit → each call takes the path a plan-file edit already takes, reads at most 512 KB (`rotationTail`), and returns before any read when the hook input has no transcript path.
- The builder costs more than it saves, as routing did → it is off by default, the docs say it is unmeasured, and `lean-builder-trial` decides between default and removal.
- The model id goes stale again when Sonnet moves on → `docs/config.md` already tells how to set `handoff_model`; this change only moves the default.

Deploy: `qrtx update` installs the binary and refreshes the skills; `qrtx install` creates the agent file, which `qrtx update` then keeps current (`RefreshHeld` creates nothing). Until `qrtx install` is run, a project with `apply_builder: phase` builds in the session and says so. A new skill text with an older binary is safe: `qrtx config get apply_builder` fails there, and the paragraph treats an error as off. An older skill text with the new binary never mentions the builder.

Rollback: install the previous binary and delete `agents/qrtx-builder.md`; an `apply_builder` key left in `.sdd.yaml` is ignored by an older binary, which does not decode the file strictly (remove-routing D2).

PRs: one for the change

## Observed

- `src/core/cli/rotate.go`: `runRotate` returns unless the tool is Edit or Write and `underChanges(file)`; `midTurnLine` also returns unless the file is under `sdd/changes/<picked>/`. `src/core/cli/sync.go:1064` gives the same line after a Bash command that holds `change tick`. So no line can follow a source edit.
- `src/core/rotation.go` `RotationDecide`: order ceiling, phase, prepare; the prepare line is due once the context is at or above the phase limit; the marker makes each line appear once. `src/core/repoconfig.go:224,230`: ceiling 85%, phase limit 55% of the compaction point; `src/core/compactpoint.go`: the point is learned per model, `DefaultCompactPoint` otherwise.
- Measured on 2026-12-26 from the transcripts of the two build sessions of `global-tracker-defaults` (point 319k): first request 74k and 75k; stop at 289k and 300k; no compaction; first session prepare line at 205k and ceiling line at 277k; second session first Edit at 196k, prepare line at 253k, ceiling line at 283k, both on a Bash tick.
- The first request of a build session was 40k characters of system prompt, 118k of tool definitions (58 tools: browser 24k, artifacts 19k, iOS simulator 9k), 51k of environment text and 6k of CLAUDE.md, memory and brief. None of it is written by qrtx.
- `src/core/repoconfig.go:248`: `DefaultHandoffModel = "claude-sonnet-5-5"`. Other sites of that id that describe the default: `README.md:65`, `docs/config.md:22`, `docs/sync.md:102`, `src/core/cli/handoff_test.go:649`. `CHANGELOG.md:25` is history, and `scripts/telemetrybench/captured_test.go` and `src/qrtx-telemetry/testdata/smoke/` are recorded runs: neither changes.
- `src/core/skills/sdd-apply/SKILL.md`: step 3 has no rule on reading source; line 42 (prepare) asks for Notes on "what the plan does not hold"; the go-ahead bullet covers "scope, starting the session, push and PR". `src/core/skills/sdd-propose/SKILL.md:111` already has the go-ahead question name "archiving each session that hands off" where `handoff_in_app` is on. `sdd/constitution.md` Rule 7 lists what one go-ahead covers and does not list archiving.
- `src/core/skills/skills_test.go:196` `TestSkillApplyHasNoRouting` fails when `sdd-apply` holds `subagent`, `--model`, `routing`, `qrtx change route`, `route-log` or `models.strong`.
- `src/core/skills/skills.go`: skills are embedded as `sdd-*/SKILL.md` and written by `Install` and `InstallKeep`. `src/core/install/install.go`: `allParts` is block, hooks, permissions, skills; `installSkills`, `removeSkills`, `skillStates`, `CheckClaude` and `Inventory` handle the skills part; `RefreshHeld` (used by `qrtx update`) refreshes what is there and creates nothing; `removeSkills` deletes the folder of each item. `src/core/cli/cli.go:721` (`qrtx skills install`, through `skills.Install`) and `src/core/cli/setup.go:914` (`qrtx init`, through `skills.InstallKeep`) write project skills into `<root>/.claude/skills`. `src/core/skills/skills_test.go:19` `TestInstall` expects one result per skill. qrtx ships no agent file today; `~/.claude/agents/` on this machine holds three files that are the user's.
- `src/core/config_options.go`: `enumOption` builds a key with fixed values, as `pr_mode` and `diff_check` do; `ConfigOptions` is the list `qrtx config` shows.
- `scripts/rotationbench/main.go:359-365`: the new rule replays an Edit or Write only when `qrtx.UnderChanges(path)`, and a Bash command that matches `change tick`.
- Subagent requests are stored in `<project folder>/<session id>/subagents/agent-*.jsonl`, apart from the session's own transcript (seen under `~/.claude/projects/` on this machine); `contextTokens` in `src/core/cli/rotation.go` skips entries marked `isSidechain`.
- `docs/routing-evidence.md`: routing ran each phase in a subagent on a cheaper model, cost 46.6% more on one small two-phase change, and "did not test a long session, where a large context could be reused across many phases".
- `hookInput` (`src/core/cli/sync.go:23-39`) does not read `agent_id`. https://code.claude.com/docs/en/hooks (read 2026-12-26, first 100k characters) says tool hooks fire for a subagent's calls with `agent_id` and `agent_type` in the input; `agent_type` is also set for a whole session started with `--agent`, so only `agent_id` marks an inner call.
- In the second session `start_session` was called as asked by the user without the user having asked in that turn; auto mode refused it, the session reported it and started the session after the user's yes.

## Assumptions

- A1 `claude-sonnet-5-6` is the id the desktop app and the `claude` launcher accept for the current Sonnet; the two build sessions ran on it.
- A2 `agent_id` is absent from the hook input of the main conversation's own tool calls. The hooks page says the field identifies the agent a hook fired in but does not state its absence on main calls; if it were present there, every mid-turn line would go silent, which the prompt-time line from `sync inbox` would still cover. Task 1.2 checks it on a live session.
- A3 An agent file with a `tools` list gets only those tools and none of the session's connectors. Not measured here; `buildbench` on the trial shows the builder's first-request size.
- A4 The user wants the builder shipped off by default and tried on the next phased change, as offered ("measured on one change before becoming default") and answered with "Plan it".

## Non-goals

- Trimming the desktop app's own system prompt, tool list or connectors: they are not written by qrtx, and a session cannot be started with fewer of them from the handoff steps.
- Making the automatic start need no approval: auto mode's refusal stands (D13).
- Changing the 85% and 55% shares (D2).
- A command that prints a trimmed plan (D4).
- Turning the builder on by default, or claiming it saves context or money.
- Archiving sessions that were opened before this change, or editing constitution Rule 7.

## Deferred

- `lean-builder-trial`: build the next phased change with `apply_builder: phase`, run `buildbench` on it, compare with the baseline in `docs/routing-evidence.md`, and either make `phase` the default or remove the builder.

Not a new card: the backlog card `kaneo:di9aktb9y2werz6wh9rn5m7x` (rerun `scripts/rotationbench` and adjust the two shares) owns any change to 85% and 55%; it now replays the rule of D1.

## Tasks

### Phase rotation on edits
{: id="phase-01" status="accepted" file="phases/01-rotation-on-edits.md"}

### Phase handoff model
{: id="phase-02" status="accepted" file="phases/02-handoff-model.md"}

### Phase apply skill rules
{: id="phase-03" status="accepted" file="phases/03-apply-skill-rules.md"}

### Phase builder agent
{: id="phase-04" status="accepted" file="phases/04-builder-agent.md"}

### Phase bench and baseline
{: id="phase-05" status="accepted" file="phases/05-bench-baseline.md"}

## Validate

- [ ] V1.1 `go test ./src/core/cli -run '^TestRotateHook' -count=1` covers S1,S2,S3
- [ ] V1.2 `go test ./scripts/rotationbench -count=1` covers S4
- [ ] V2.1 `go test ./src/core/cli -run '^TestHandoffDefaultModel$' -count=1` covers S5
- [ ] V3.1 `go test ./src/core/skills -run '^TestSkillApplyReadRules$|^TestSkillApplyAgentHabits$' -count=1` covers S6,S7
- [ ] V4.1 `go test ./src/core/skills -run '^TestBuilderAgent' -count=1` covers S8
- [ ] V4.2 `go test ./src/core/install -run '^TestBuilderAgent' -count=1` covers S8,S9,S10
- [ ] V4.3 `go test ./src/core -run '^TestConfigApplyBuilder' -count=1` covers S11
- [ ] V4.4 `go test ./src/core/skills -run '^TestSkillApplyBuilder$|^TestSkillApplyHasNoRouting$' -count=1` covers S12
- [ ] V5.1 `go test ./scripts/buildbench -count=1` covers S13,S14
- [ ] V5.2 manual: `docs/routing-evidence.md` has the builder section with the baseline rows, no session id and no home path covers S15

## Constitution

- C1 Rule 1 → the change is planned here with `/sdd-propose` and built with `/sdd-apply`.
- C2 Rule 2 → plan, code and archive land in one pull request (`PRs: one for the change`); the trial that needs another change is deferred to `lean-builder-trial` (D10).
- C3 Rule 3 → every Validate line names a `-run` filter or one package, or is a manual check; none runs `go test ./...`.
- C4 Rule 4 → the builder file carries the Edit-tool and no-chaining rules (task 4.1), and the read rule of 3.1 adds to step 3 without removing them (`TestSkillApplyAgentHabits` stays in V3.1).
- C5 Rule 5 → the whole-tree check runs once in the background after the last code edit, as the apply skill says; no task chains it.
- C6 Rule 6 → `qrtx remove` deletes `agents/` only when it is left empty (S9), and `scripts/buildbench/testdata` holds the fixtures its test reads.
- C7 Rule 7 → the rule's text is not edited; the skill only says that a go-ahead which named archiving covers it (D12, S7).

## Review

- R1 S3,Q1 the line on a prompt comes from `sync inbox --hook --brief`, not from the heartbeat hook → S3 names the inbox hook.
- R2 S4,Q2 the bench does not know the picked change, so it cannot apply the "another change's folder" rule → S4 and task 1.3 leave out only the archive and the header says what the bench cannot tell.
- R3 D11,S13 picking sessions that edited the plan would count the planning session → D11 and task 5.1 pick sessions that ran `change tick --change <slug>`.
- R4 S11 a plain `enumOption` prints a hand-written bad value as refused, not `off` → task 4.4 gives the key its own `resolve`, as `edit_guard` has.
- R5 S12 the routing test also forbids `subagent`, `routing` and `--model` → S12 and task 4.5 list all six strings.
- R6 Q5,S10 `qrtx update` runs `RefreshHeld`, which creates nothing → Q5, S10 and Deploy say `qrtx install` creates the file and update only refreshes it; S12 has the session build the phase when the agent is missing.
- R7 S8,D9 `qrtx init` and `qrtx skills install --dir` would write the agent outside the folder they manage, and `Install` fails on an edited copy → D14: only `qrtx install` writes it; S8 says the project commands write none.
- R8 S9 routing the agent through the skills loop of `removeSkills` would delete the user's `agents/` folder, and the stamp tracks skills only → tasks 4.2 and 4.3 give the agent its own remove branch and a stamp entry.
- R9 S8 `TestInstall` counts one result per skill → task 4.2 keeps the agent out of `Install` and `InstallKeep`.
- R10 C3 Rule 3 says a `-run` filter or one package → C3 restated.
- R11 hint omitempty-vs-presence (S8) → not a conflict because S8 reads the agent file's frontmatter, not a marshalled struct; `Handoff.Model` is dropped only when empty, which S5 does not claim.
- R12 hint uncited-writer (`.claude/skills`, `sdd/changes`, `.claude/projects`) → not a conflict because, of the uncited files, only `src/core/cli/setup.go:914` writes skills, which D14 and task 4.3 now leave unchanged on purpose; the others read plan files or transcripts whose format this change keeps, and D9 holds since only the install code writes the manifest's parts.
- R13 S1,S3,S5 the figures (phase limit 201850, ceiling 311950, one ceiling line for 315k and 316k) and the sites of the default model id were checked against `src/core/rotation.go`, `src/core/repoconfig.go` and a search → not a conflict because they match.

## Gaps

- G1 Risks the benchmark task of phase 01 could not fail, since `BenchmarkRotation` does not cover the new gate → applied: the task is removed and the risk line says what bounds the cost.
- G2 Phase 05 task 5.2 depends on transcripts of 2026-12-26 still being on this machine → applied: it falls back to the figures under Observed and says so.
- G3 Acceptance "Reads less" is delivered by skill text only, and nothing measures whether sessions follow it → deferred: `lean-builder-trial` reads the context at first edit from `buildbench` for sessions built under the new text.
- G4 Deferred the result that would make the builder the default (fewer sessions, no more tokens) was chosen while planning, not by the user → none: it is written in task 5.2 for the user to change when accepting the plan, and it binds only the deferred trial.
- G5 Opportunity `qrtx change handoff` could write a "Where to look" heading under Notes for the session to fill → deferred: not asked for; the skill rule of task 3.3 is enough to try first.
- G6 Constitution Rule 7 does not list archiving among what a go-ahead covers, while `sdd-propose` already names it → none: D12 keeps the rule as it is, and a rule edit is the user's to propose.
