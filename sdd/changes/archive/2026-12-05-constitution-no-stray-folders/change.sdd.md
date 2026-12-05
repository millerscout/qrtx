```change
name: constitution-no-stray-folders
status: complete
packages: []
```

## Why

After the credentials work merged, two worktree folders were left behind next to the repository even though `git worktree remove` had succeeded: `qrtx-credentials-federated` and `qrtx-gorace-fix`. Each held only a `.sdd` state folder that a qrtx sync hook probably wrote after the removal, because the session's shell was still standing in the removed path. Nothing in the constitution tells an agent to check for this, so empty or state-only folders pile up beside the repository. Approach: add one rule to `sdd/constitution.md` that says what an agent removes and checks when its work ends.

## User request

Clean up the leftover worktree folders, and add a rule to the qrtx constitution so agents do not leave empty or useless folders behind. Edit `sdd/constitution.md`.

## Acceptance

- `qrtx constitution show` lists `Rule 6: Leave no empty or useless folders` after Rule 5.
- The rule tells an agent what to remove when its work ends, what to check before reporting done, and not to run a command from a path it is about to remove.

## Requirements

- Q1 The constitution SHALL carry a rule that an agent removes the folders it created (a worktree folder and any state a hook wrote into it, scratch and temporary directories, empty folders) and checks for leftovers before reporting its work done.

## Scenarios

- S1 (Q1) WHEN `qrtx constitution show` runs in the repository THEN its output lists `Rule 6: Leave no empty or useless folders` after Rule 5 and the earlier five rules are unchanged.

## Decisions

- D1 The rule is a working rule for agents, like Rules 4 and 5, and names the check: `git worktree list` and a listing of the parent folder. Rejected: a code guard that stops `qrtx sync` from creating `.sdd` under a path that no longer exists, because that is a behaviour change with its own plan; it is deferred as `sync-no-stray-state`.
- D2 The rule says to change directory out of a worktree before removing it. Rejected: leaving it unsaid, because the leftover state came from a hook that ran with the removed folder as the working directory.

## Risks

- Other open plans cite Rules 1 to 5 in their `## Constitution` sections → they need no change; a plan cites only the rules it touches.

Deploy: n/a (a text file in the repository).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- `ls -d` of the parent folder after `git worktree remove ../qrtx-credentials-federated ../qrtx-gorace-fix` listed both folders again; each held only `.sdd/.gitignore`, `.sdd/state.json` and `.sdd/sync.lock`, eight kilobytes, created at 18:02 and again at 18:05 after the folders were removed (read with `ls -la`).
- `git worktree list` no longer listed either worktree, so the folders were not tracked by git.
- `find .. -maxdepth 2 -type d -empty` printed `../lara-berry/services`, an empty folder that is not part of this work.
- `sdd/constitution.md` ends at `## Rule 5: Long test runs go in the background`; `src/core/constitution_test.go` builds its own fixture rule lists and does not read this file.

## Assumptions

- A sync hook run for the archived session wrote the state, since its working directory was the removed worktree. Not confirmed from the hook's own log.

## Non-goals

- Changing `qrtx sync` or any hook (deferred as `sync-no-stray-state`).
- Removing `../lara-berry/services`, which belongs to another project.

## Deferred

- `sync-no-stray-state`: `qrtx sync` and the hooks should not create `.sdd` under a path that does not exist as a repository.

## Tasks

- [x] 1.1 Add `## Rule 6: Leave no empty or useless folders` to the end of `sdd/constitution.md`. verify: `qrtx constitution show` prints `Rule 6: Leave no empty or useless folders` and the first five rules; covers S1
{: id="task-1"}

## Validate

- [x] V1.1 `qrtx constitution show` lists Rule 6 after Rule 5; covers S1
- [x] V1.2 `go test ./src/core -run Constitution` passes (regression only: those tests use fixture rules, not this file)

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here before the constitution is edited.
- C2 Rule 2: archive in the implementing PR → the PR archives the change.
- C3 Rule 3: Validate lines are targeted → V1.2 uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → the edit and each check run as separate commands.
- C5 Rule 5: Long test runs go in the background → both checks take seconds.
- C6 Rule 6: Leave no empty or useless folders → this change adds the rule, and its own worktree folder and any state a hook wrote into it are removed once its PR merges.

## Review

- R1 Q1,S1 constitution show lists `##` headings in file order → not a conflict because the file has only `## Rule` headings, so Rule 6 follows Rule 5.
- R2 S1 tests read the real constitution → not a conflict because every constitution test uses inline fixtures; nothing pins the rule count.
- R3 Risks open plans cite Rules 1 to 5 → not a conflict because a plan is checked only at finish-propose and needs one cited rule per C bullet.
- R4 Q1 accepted proposals number from the highest rule → not a conflict because a hand-written Rule 6 is the highest.
- R5 Constitution section lacks a C line for the touched Rule 6 → a C6 line is added after the rule exists, because the validator rejects a bullet naming no existing rule.
- R6 V1.2 does not read the real file → V1.2 is marked regression only and V1.1 is the check for S1.
- R7 Why states the hook cause as fact while the assumption says unconfirmed → the Why now says the hook probably wrote it.
- R8 D2 wording → not a conflict because the rule text matches D2.
