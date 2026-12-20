```change
name: providers-init-refresh-doc
status: complete
packages: []
issues: ["kaneo:esea159phtlhcrmzc2rogdn3"]
```

## Why

`docs/providers.md` tells a project with installed skills to re-run `qrtx init` to refresh their wording. `qrtx skills refresh`, which `qrtx update` runs, is the command for that now, and `init` does more than refresh skills.

## User request

{: id="user-request"}
Fix the line in `docs/providers.md` that says "Re-run `qrtx init` to refresh the wording" so it names `qrtx skills refresh`.

Tracker: `kaneo:esea159phtlhcrmzc2rogdn3`

## Acceptance

- `docs/providers.md` tells the reader to run `qrtx skills refresh` (or `qrtx update`, which runs it) to refresh the skill wording, and no longer says to re-run `qrtx init` for it.

## Requirements

- Q1 `docs/providers.md` SHALL name `qrtx skills refresh` as the way to refresh installed skills, matching `docs/config.md`.

## Scenarios

- S1 (Q1) WHEN a reader opens the Kaneo tracker section of `docs/providers.md` THEN the skills line names `qrtx skills refresh` and `qrtx update`, says an edited skill is kept, and `grep -n "Re-run \`qrtx init\`" docs/providers.md` prints nothing.

## Decisions

- None: the request names the line and the replacement command.

## Risks

- The new sentence could promise refresh behaviour the CLI does not have → it repeats only what `docs/config.md` already says (an edited skill is kept).

Deploy: n/a (documentation only)

Rollback: n/a (documentation only)

PRs: one for the change

## Observed

- `docs/providers.md:545`: "Projects that already have the skills installed keep their local copies (`qrtx init` skips edited skills); the moves above are made by the CLI, so old skill text still works. Re-run `qrtx init` to refresh the wording."
- `docs/config.md:65` says `qrtx skills refresh` updates the installed sdd skills and `qrtx update` runs it; `docs/config.md:66` says a skill that was edited is kept.

## Assumptions

- No other line of `docs/providers.md` tells the reader to re-run `init` for skills.

## Non-goals

- Other mentions of `qrtx init` that describe setting up a project.

## Tasks

- [x] 1.1 Rewrite the last sentences of `docs/providers.md:545` to name `qrtx skills refresh` and `qrtx update`, keeping the note that edited skills stay. verify: `grep -n "Re-run \`qrtx init\`" docs/providers.md` prints nothing and `grep -n "skills refresh" docs/providers.md` prints the line, covers S1

## Validate

- [x] V1.1 `go test ./src/core -run 'TestDocsKaneo|TestDocsPlanka|TestDocsSecrets' -count=1` (the doc tests that read `docs/providers.md` still pass) covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this one-task plan passes `finish-propose` before the edit.
- C2 Rule 2: plan, code and archive in one PR → one commit carries the plan archive and the doc edit.
- C3 Rule 3: Validate lines are targeted → V1.1 names tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → the doc is edited with the Edit tool and checked in its own call.
- C5 Rule 6: Leave no empty or useless folders → the worktree `qrtx-providers-doc` is removed after the merge.
- C6 Rule 7: One go-ahead per change between plan and PR → the user is asked once for push and PR, together with the `gh` account switch.
- C7 Rule 9: Sync the base before the PR → `qrtx change sync-base` runs before the push.
