```change
name: pr-sync-in-skills-refresh
status: complete
packages: []
issues: ["kaneo:fy0p67k6rzum6pw2sqt0crnn"]
```

## Why

`sync-base-before-pr-and-defer-questions` added the `pr_sync` key, but `qrtx skills refresh` only asks about `pr_mode`, so a repository that updates qrtx is never offered the new key and has to find it in the docs. `refresh` already asks about every option in `ConfigOptions` that `.sdd.yaml` leaves unset; `pr_sync` needs an entry there.

## User request

Add `pr_sync` to the skills refresh prompt.

## Acceptance

- On a terminal, `qrtx skills refresh` asks about `pr_sync` when `.sdd.yaml` does not set it, takes `off`, `rebase` or `merge`, appends `pr_sync: <answer>` to `.sdd.yaml`, and prints `set pr_sync: <answer> in .sdd.yaml`.
- A blank answer takes `off`, which is the behaviour of the unset key.
- Once the key is in the file, `refresh` does not ask about it again.
- `docs/config.md` names `pr_sync` among the options `refresh` asks about.

## Requirements

- Q1 `skills refresh` SHALL ask about `pr_sync` when `.sdd.yaml` leaves it unset, and write the answer with the existing append helper.
- Q2 `skills refresh` SHALL leave the file as it is for an invalid answer, a missing answer or a key that is already set.

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` sets `pr_mode` but not `pr_sync` and the answer is `merge` THEN the output says `set pr_sync: merge in .sdd.yaml` and the file ends with `pr_sync: merge`, after every earlier byte.
- S2 (Q1) WHEN the answer to the `pr_sync` question is blank THEN the file gains `pr_sync: off`.
- S3 (Q2) WHEN the answer is `squash` THEN the output says `pr_sync must be off or rebase or merge` and `pr_sync left unset`, and the file is unchanged.
- S4 (Q2) WHEN `.sdd.yaml` already has `pr_sync` THEN `refresh` does not ask about it and does not change it.
- S5 (Q2) WHEN `refresh` runs with `--no-prompt` or without a terminal THEN it prints the `new option not set` line for `pr_sync` and writes nothing.

## Decisions

- D1 The question's default is `off`. Rejected: default `rebase`, because `off` is what an unset key means and a blank answer must not start rewriting history.
- D2 `pr_sync` is added to the existing option list, in order after `pr_mode`. Rejected: a separate prompt path, because the list already handles the terminal check, the blank answer, the appendability check and the already-set case.

## Risks

- A repository that already set `pr_sync` by hand is asked again → the list only asks for keys the file lacks, and S4 covers it.

Deploy: n/a (no persisted data; an older qrtx does not ask and ignores the key)

Rollback: n/a (no persisted data; remove the `pr_sync` line from `.sdd.yaml` by hand if it was answered wrongly)

## Observed

- `src/core/config_options.go` `ConfigOptions` holds one entry, `pr_mode`, and `SetConfigOption` refuses a value the entry does not list.
- `src/core/cli/skills_refresh.go` asks one question per missing option, takes the default on a blank answer and leaves the key unset on EOF.
- `src/core/config_options_test.go` assumes exactly one missing option (`len(miss) != 1`), so it must name both keys once `pr_sync` is listed.
- `src/core/cli/skills_refresh_test.go` answers one prompt with `phase` and checks the file ends with `pr_mode: phase`; the second prompt then meets EOF and leaves `pr_sync` unset.
- `docs/config.md` says refresh asks "today `pr_mode`".

## Assumptions

- The question wording follows the `pr_mode` one: a short sentence, then the values and the default.

## Non-goals

- Changing how `pr_sync` behaves.

## Deferred

(none)

## Tasks

### Phase 1 Ask about pr_sync accepted

- [x] 1.1 In `src/core/config_options.go` add the `pr_sync` entry to `ConfigOptions` with the values off, rebase and merge, the default off and a question about bringing the branch up to date before a PR; verify: go test -run TestSetConfigOptionKeepsFileAndAsksOnce ./src/core; covers S1,S2,S3,S4
- [x] 1.2 In `src/core/config_options_test.go` and `src/core/cli/skills_refresh_test.go` make the tests name both options, answer the new prompt, and check a blank answer, an invalid answer, an already-set key and `--no-prompt`; verify: go test -run TestSkillsRefresh ./src/core/cli; covers S1,S2,S3,S4,S5
- [x] 1.3 In `docs/config.md` say refresh asks about `pr_mode` and `pr_sync`, and add a changelog fragment `changelog.d/pr-sync-in-skills-refresh.md`; verify: qrtx change verify --change pr-sync-in-skills-refresh; covers S1

## Validate

- [x] V1.1 `go test -run 'TestSetConfigOption|TestMissingConfigOptions' ./src/core` covers S1,S2,S3,S4
- [x] V1.2 `go test -run 'TestSkillsRefresh' ./src/core/cli` covers S1,S2,S3,S4,S5

## Constitution

- C1 Rule 1 → this plan comes before the code.
- C2 Rule 2 → the plan, code and archive land in one pull request; this change stacks on the open pull request for `sync-base-before-pr-and-defer-questions`, which holds `pr_sync`.
- C3 Rule 3 → both Validate lines use a `-run` filter and one package.
- C4 Rule 4 → edits use the Edit tool and no command chains an edit with a test or commit.
- C5 Rule 5 → the Validate runs are short targeted tests.
- C6 Rule 6 → no folder is created beyond the change's own.
- C7 Rule 7 → the user asked for this change in one message and the plan has one phase, accepted with the go-ahead.
- C8 Rule 8 → no credential is involved.
- C9 Rule 9 → this repository leaves `pr_sync` unset, so the sync step does not apply.

## Review

- R1 S5 the `--no-prompt` path prints a line for every missing option, so a repository missing both keys gets two lines → not a conflict because the loop in `skills_refresh.go` handles each option separately, and S5 checks the `pr_sync` line.
