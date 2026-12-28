```change
name: slim-skills-and-hook-output
status: complete
packages: []
issues: ["kaneo:b8n7n1sd8vems4izjembkjxc"]
```

## Why

A token audit of this repo's sessions found the bundled skills are the largest prompt-prefix cost qrtx ships: `sdd-propose` is 27,976 B and `sdd-apply` 25,356 B, and about 12 KB of that is `handoff_in_app`, Orca-worker, sessions-by-role and hand-back text that a project without `handoff_in_app: true` (the default) never uses but loads on every `/sdd-propose` and `/sdd-apply`. The audit also pointed at the `UserPromptSubmit` inbox hook and at the builder agent inheriting an expensive model.

The approach: move the conditional text into `references/*.md` files the core skill reads only when its condition holds, tighten the rest of the prose, let the install and refresh code handle more than one file per skill, and let a project choose the model the builder runs on. The hook part is dropped: the code already does what the audit asked for (see Observed).

## User request

{: id="user-request"}
Slim skills and hook output

Started from qrtx change `slim-skills-and-hook-output`.

Tracker: `kaneo:b8n7n1sd8vems4izjembkjxc` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/b8n7n1sd8vems4izjembkjxc)

From the thread: "now check ways to optimize token usage on claude", then "yes, propose the slim skills and hook output change". The user chose: drop the hook part (already done), do both the split and the prose tightening, and make the builder model configurable.

## Acceptance

- A1 In a project that does not set `handoff_in_app: true`, the two core skills `sdd-propose` and `sdd-apply` together are at least 12,000 B smaller than today's 53,332 B, and neither carries the hand-back, Orca-worker or sessions-by-role text.
- A2 In a project that sets `handoff_in_app: true`, every instruction the skills held before is still reachable: the core skill names the reference file and the condition, and each moved paragraph is in a reference file word for word.
- A3 `qrtx install`, `qrtx skills refresh`, `qrtx update` and `qrtx setup` write, hash, refresh and check every file of a skill. A reference file the user edited is kept, and one an older bundle wrote and this bundle drops is removed only when untouched.
- A4 `qrtx config get apply_builder_model` prints the model alias `/sdd-apply` passes when it starts the builder (default `sonnet`; `opus`, `haiku` and `inherit` are allowed), and `inherit` passes none.

## Requirements

- Q1 The core skills SHALL hold only the text every project needs, and SHALL send a project with `handoff_in_app: true` to a reference file for the rest.
- Q2 Moved text SHALL stay word for word in the reference files, so no instruction is lost.
- Q3 The skill installer SHALL write, hash and refresh every file of a skill, including `references/*.md`.
- Q4 A reference file a person edited SHALL be kept by install and refresh, as `SKILL.md` already is.
- Q5 An install made by an older qrtx (only `SKILL.md`, a stamp without reference hashes) SHALL keep working and SHALL gain the reference files on the next refresh.
- Q6 A skill whose reference file is missing SHALL show as not ok to `qrtx skills list` and `qrtx install --check`.
- Q7 `apply_builder_model` SHALL pick the model `/sdd-apply` names for the builder, and the builder agent file SHALL stay the same for every project.

## Scenarios

- S1 (Q1) WHEN the bundled skills are read with the core files only THEN `sdd-propose` plus `sdd-apply` total at most 41,332 B and neither holds the text `Hand-back:`, `Phases as Orca workers` or `Sessions by role`.
- S2 (Q1) WHEN a project sets `handoff_in_app: true` THEN the core skill tells the agent to read `references/handoff.md` before the step that needs it, and names the setting as the condition.
- S3 (Q2) WHEN the moved paragraphs listed in the test are compared with the reference files THEN each occurs in one of them word for word.
- S4 (Q3) WHEN `qrtx install` runs on an empty config folder THEN each skill folder holds `SKILL.md` and its `references/*.md`, and the stamp holds one hash per file.
- S5 (Q3) WHEN `skills refresh` runs with an untouched reference file from an older bundle THEN it is updated, and WHEN the new bundle no longer ships a reference file an older one wrote and it is untouched THEN it is removed.
- S6 (Q4) WHEN a person edited a reference file THEN install and refresh report it kept and leave its bytes, and a dropped reference file that was edited is kept too.
- S7 (Q5) WHEN a config folder holds an older install (`SKILL.md` only, stamp without reference keys) THEN `qrtx skills list` reports the skills stale (their `SKILL.md` is the older text), and the next `skills refresh` writes the new `SKILL.md`, the reference files and their hashes.
- S8 (Q6) WHEN a skill's `SKILL.md` matches the bundle but a reference file is missing THEN `qrtx skills list` reports that skill stale and `qrtx install --check` exits non-zero, and `skills refresh` writes the missing file.
- S11 (Q4) WHEN a person edited a reference file and the untouched `SKILL.md` is removed by `qrtx install --remove` THEN the skill folder, the edited file and its stamp entry are kept, and the output says kept.
- S9 (Q7) WHEN `apply_builder_model` is unset THEN `qrtx config get apply_builder_model` prints `sonnet`, WHEN it is `opus`, `haiku` or `inherit` THEN it prints that value, and WHEN it is anything else (a full model id, an unknown word, a list) THEN it prints `sonnet` and says the value was ignored.
- S10 (Q7) WHEN `apply_builder` is `phase` THEN the `sdd-apply` text says to run `qrtx config get apply_builder_model` and pass what it prints as the builder's model unless it prints `inherit`, and `agents/qrtx-builder.md` has no `model:` line.

## Decisions

- D1 Reference files live at `sdd-<name>/references/<topic>.md` and are embedded with the skills (`//go:embed sdd-*/SKILL.md sdd-*/references/*.md`). Rejected: one extra skill per branch because every skill's description sits in the always-loaded list, so a new skill costs prefix tokens on every session.
- D2 The stamp keeps one hash per file in its existing `skills` map, keyed `sdd-apply` for `SKILL.md` and `sdd-apply/references/handoff.md` for a reference. Rejected: a new stamp field because an older qrtx reading the stamp would ignore it and treat reference files as edited.
- D8 A reference file is required whenever the bundled skill ships it: a skill is `ok` only when `SKILL.md` and every reference match the bundle, `stale` when an untouched copy of an older bundle differs or a reference is missing, and `edited` when any file was edited. Rejected: requiring a reference only when the stamp names it, because a project that lost a file after a refresh would then show ok.
- D9 `skills list` prints `<name>` TAB `<state>` for the project's `.claude/skills`, else the global folder, and names the folder on stderr (the user's answer on 2026-12-28, during apply: it printed names only, so Q6, S7 and S8 had nothing to report through). Rejected: narrowing Q6, S7 and S8 to `install --check` and `skills refresh` because the user chose the listed state.
- D3 The hook part is dropped. `sync inbox --hook` prints only when events exist (`src/core/cli/sync.go:1222-1261`, events are consumed, and the rotation line stays once per level), `OfferProposals` is throttled (`src/core/constitution_queue.go:287`) and `RotationDecide` keeps a per-session marker so each level fires once (`src/core/rotation.go:203-250`). Rejected: a per-session output hash because it would add state for output that already does not repeat.
- D4 The builder model is the config key `apply_builder_model`, read by `/sdd-apply` and passed as the model when it starts the builder; the agent file gets no `model:` line. Rejected: writing the model into `agents/qrtx-builder.md` on install because that file is installed user-wide while `.sdd.yaml` is per project, so two projects could not differ.
- D5 `apply_builder_model` is an enum option like `apply_builder` (`src/core/config_options.go:238`): `sonnet` (default), `opus`, `haiku` or `inherit`, an alias because the Agent tool's `model` argument takes an alias and refuses a full model id. Rejected: resolving it like `handoff_model` (`HandoffModelID`, `src/core/repoconfig.go:290`), which names a full id that the Agent tool would refuse.
- D6 Moved text is copied word for word; only text that stays in the core skill is tightened, and only by cutting words, not instructions. Rejected: rewriting moved paragraphs, because S3 could then not prove nothing was lost.
- D7 Tests that read the whole skill text (`TestSkillsHandoffToggle`, `TestSkillsByRole`, `TestSkillsPRAccount`, `TestSkillApplyBuilder` and the like) read core plus references through one helper, so their promises still hold. Rejected: dropping the assertions because they guard rules earlier changes promised.

## Risks

- An agent skips the reference file when `handoff_in_app` is on and acts on the core text alone → the core text names the file and the condition at the step that needs it (S2), and a test pins the sentence.
- A partial install leaves a skill without its reference files → `skillStates` (`src/core/install/install.go:443-473`, `SKILL.md` only today) is changed in task 1.3 to check every file (D8, S8); `Installed` only tells whether a skill folder exists and stays as it is.
- A reference file renamed later leaves a stale file in users' config folders → refresh removes an untouched file the bundle dropped (S5).
- The saving is smaller than hoped for a project that sets `handoff_in_app: true`, which pays one extra Read → A1 is stated for the default and the size of each reference is recorded under Observed.
- Deploy: ship the reader and writer of reference files and the split skills in one release; an older qrtx that reads the newer stamp ignores the extra keys, and an older install without references keeps working because the core skill stays complete for the default path.
- Rollback: revert the release; a config folder that holds reference files from the new bundle keeps them harmlessly, and the older refresh does not touch files it does not know.
- PRs: one for the change

## Observed

- The hook part is already done: `src/core/cli/sync.go:1228-1280` prints the header and lines only when `len(evs) > 0` and the inbox consumes events; `src/core/constitution_queue.go:287` skips a proposal offered within `proposalOfferEvery`; `src/core/rotation.go:203-250` stores a marker so each ceiling step, the prepare line and each finished phase fire once (`src/core/cli/rotation.go:317-338` writes the marker).
- Skills embed only `sdd-*/SKILL.md` (`src/core/skills/skills.go:15`); `Read`, `Install` and `InstallKeep` (`skills.go:21-130`) handle one file per skill. The stamp `.qrtx-skills.json` holds one hash per skill (`src/core/skills/refresh.go:19-60`, `writeStamp`). Other sites: `src/core/install/install.go:403-470` (`skillStates`, per-skill byte compare), `src/core/skills/refresh.go` (`RefreshWith`, `Installed`), `src/core/cli/skills_refresh.go:78,241`, `src/core/cli/update.go:374`, `src/core/cli/setup.go:945`, `src/core/cli/cli.go:836,888`, `src/core/projects.go:156`.
- Sizes today: `src/core/skills/sdd-propose/SKILL.md` 27,976 B (133 lines), `sdd-apply/SKILL.md` 25,356 B (66 lines), `sdd-archive/SKILL.md` 4,695 B. The longest `sdd-apply` paragraphs are lines 48 (sessions by role, 2,392 B), 54 (parent, 2,299 B), 53 (child, 1,613 B), 46 (1,480 B), 58 (Orca workers, 1,147 B), 50 (hand-back, 842 B), 52 (837 B); in `sdd-propose` line 113 (the `handoff_in_app` paragraph of step 10, 2,941 B). Together the `handoff_in_app` text is about 12 KB.
- `src/core/skills/skills_test.go` (1,064 lines) holds many tests that read the skill text with `skills.Read` and assert on it (`TestSkillsHandoffToggle`, `TestSkillsByRole`, `TestSkillsPRAccount`, `TestSkillApplyBuilder`, `TestSkillsMentionHandoff`, `TestSkillsPRSplit`, `TestSkillsQuietChild`); text moved into a reference file breaks them unless they read it too.
- `.claude/skills/` in this repo is gitignored (`.gitignore:19`); the source is `src/core/skills/sdd-*/`.
- After the split (2026-12-28, `wc -c`): `sdd-propose/SKILL.md` 25,210 B, `sdd-apply/SKILL.md` 15,628 B, together 40,838 B (12,494 B under 53,332); `sdd-apply/references/handoff.md` 10,537 B, `sdd-propose/references/handoff.md` 3,039 B. To meet the bound, three `handoff_in_app` sentences inside paragraphs that stay (step 3, the go-ahead, session rotation) moved to the `sdd-apply` reference word for word.
- The builder agent is installed user-wide by `qrtx install` (`src/core/install/install.go:353-375`, `src/core/skills/agent.go`) and has no `model:` line (`src/core/skills/agents/qrtx-builder.md:1-4`). `apply_builder` is an enum option (`src/core/config_options.go:238`, `src/core/repoconfig.go:81,335`). `handoff_model` names a full model id (`config_options.go:188`, `repoconfig.go:287-300`), which the Agent tool's `model` argument refuses (alias only), so `apply_builder` is the pattern to follow (D5). `.claude/skills` is also named by `src/core/cli/wizard.go:504` (a message) and `src/core/docs_workflow.go:132` (workflow node sources: the skill file stays where it is, so it still resolves).
- `qrtx change propose-context --change slim-skills-and-hook-output` reports no overlap. `perf-second-round` is in flight in another session and touches `src/core/review*.go`, `git_places.go`, `tracker_lifecycle.go`, `manifest_quality.go` and the Kaneo provider; this plan touches none of them.

## Names the plan adds

`Files` (lists a skill's bundled files) and `ReadFile` are new functions of `src/core/skills`, `TestApplyBuilderModel`, `TestSkillsSlim`, `TestSkillRefsBundled`, `TestSkillRefsInstall`, `TestSkillRefsRefresh` and `TestSkillRefsOldStamp` are new tests, `apply_builder_model` is a new config key, and `changelog.d/slim-skills-and-hook-output.md` is the changelog fragment this change adds.

## Assumptions

- The stamp format change of D2 is read safely by the previous qrtx release (it ignores unknown keys in the `skills` map); task 1.2 tests this by reading a stamp with extra keys.
- `/sdd-apply` can pass a model alias when it starts a builder (the Agent tool takes a `model` argument limited to `sonnet`, `opus`, `haiku` and `fable` in this host), so no agent file change is needed. A host whose tool takes no `model` argument ignores the key.

## Non-goals

- Changing what the `sync inbox`, rotation or proposal hooks print (D3).
- Changing `sdd-archive`, which is 4,695 B.
- Changing the agent file's tool list or body.
- Trimming `CLAUDE.md`, the memory index, MCP or connector instructions: they are outside qrtx.

## Deferred

(none)

## Tasks

### Phase skill reference files
{: id="phase-01" status="accepted" file="phases/01-reference-files.md"}

### Phase split and tighten skills
{: id="phase-02" status="accepted" file="phases/02-split-skills.md"}

### Phase builder model
{: id="phase-03" status="accepted" file="phases/03-builder-model.md"}

## Validate

- [x] V1.1 `go test ./src/core/skills/ -run 'TestInstall|TestSkillRefs|TestRefresh|TestStamp' -count=1` covers S4,S5,S6,S7
- [x] V1.2 `go test ./src/core/install/ ./src/core/cli/ -run 'TestSkill|TestInstall|TestUpdate|TestSetup' -count=1` covers S4,S7,S8,S11
- [x] V1.3 `go test ./src/core/skills/ -run 'TestSkillsSlim|TestSkillsHandoffToggle|TestSkillsByRole|TestSkillsPRAccount|TestSkillApplyBuilder' -count=1` covers S1,S2,S3,S10
- [x] V1.4 `go test ./src/core/ -run 'TestApplyBuilderModel' -count=1` covers S9
- [x] V1.5 `manual:` byte count of the two core skills and of each reference file, written under Observed, covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is written and passed through `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → one branch for this change (not `perf-second-round`); its plan, code and archive are pushed together after apply.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 use `-run` filters and named packages, no `./...`.
- C4 Rule 4: Agents edit with the Edit tool → skill text is moved with Edit and Write, tests run as their own commands.
- C5 Rule 5: Long test runs go in the background → the `src/core/cli` and `src/core/install` runs go in the background when they pass a minute.
- C6 Rule 6: Leave no empty or useless folders → byte-count scratch files stay in the scratchpad, and an empty `references/` folder is not left behind by refresh (S5).
- C7 Rule 7: One go-ahead per change between plan and PR → asked once, after the plan, naming push, PR, the `millerscout` account and starting and archiving sessions.
- C9 Rule 9: Sync the base before the PR → `qrtx change sync-base` runs after the archive commit.

## Review

- R1 D2 S4 S5 `writeStamp` and `RefreshWith` only hash and refresh `SKILL.md` today → task 1.2 says it is new code: a loop over every bundled file.
- R2 S5 K3 C6 `RefreshWith` has no removal path → task 1.2 adds a pass over stamp keys of dropped references: remove when the hash matches, keep when edited, remove an emptied references folder.
- R3 S7 S8 both describe a missing reference and cannot both hold → S7 now says stale because an older install's `SKILL.md` differs; S8 covers a matching `SKILL.md` with a missing reference; D8 states the rule.
- R4 K2 `skillStates` reads only `SKILL.md` (`install.go:454`) → task 1.3 and K2 say it must change to compare every file (D8).
- R5 A3 S6 the remove path deletes the whole skill folder for an `ok` or `stale` state → D8 and task 1.3: any edited file makes the state `edited`, so the folder is kept; S11 added.
- R6 A1 S1 K4 53,332 − 12,000 = 41,332, so the bound follows → not a conflict because the arithmetic holds; V1.5 re-measures after the split.
- R7 C7 Rule 8 no credential is stored → not a conflict because no value is written anywhere.
- R8 `CLAUDE_ENV_FILE` hint → not a conflict because the change reads and writes no session environment.
- R9 `.claude/skills` hints (`setup.go:945`, `projects.go:137`, `update.go:162`) → not a conflict because they call `InstallKeep` and `StampVersion`, which task 1.2 and 1.3 keep and extend; `wizard.go:504` prints a message and `docs_workflow.go:132` resolves the skill file, which stays where it is.
- R10 `sdd/changes` hints → not a conflict because they are path strings.
- R11 `CLAUDE_CONFIG_DIR` hints → not a conflict because the stamp stays where it is read from.
- R12 D3 the cited range of `sync.go` was wrong and the error path also prints the rotation line → D3 cites 1222-1261 and says the rotation line stays once per level.
- R13 D4 M2 `qrtx-builder.md` has no `model:` line → not a conflict because it holds today and S10 keeps it.
- R15 M1 the scripts under `scripts/` that name `CLAUDE_ENV_FILE`, `sdd/changes` or `CLAUDE_CONFIG_DIR` (bench and transcript tools) → not a conflict because they read transcripts, the change folder path or the config folder path, and none reads the skills stamp or a skill folder, so M1 holds while they run.
- R14 D5 `apply_builder_model` is not defined yet → not a conflict because D5 describes a new option.

## Gaps

- G1 Tasks the frontmatter and host-name test would not scan the new reference files, so a host name could slip into moved text → applied: task 2.1 extends it to the references.
- G2 Observed no other code embeds skill paragraphs or cites their line numbers (`skills.Read` is called only from the installer and `skills list`) → none: nothing else reads the moved text.
- G3 Scenarios the saving is checked only by a size bound (S1, V1.5), not by a session measurement → deferred: a before and after token measurement of a real `/sdd-propose` run is left for the user to repeat with the audit commands of this thread.
- G4 Non-goals the audit also found duplicate user and project copies of the skills (about 90 tokens), four stale worktrees under `.claude/worktrees/` and connector instructions (about 1k tokens) → none: all are local setup outside qrtx's code, listed under Non-goals.
- G5 Phases phase 2 needs phase 1's embed of reference files, and phase 3 edits the same `sdd-apply` text as phase 2 → none: the phases run in that order in one PR (`pr_mode: change`).
