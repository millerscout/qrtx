```change
name: handoff-in-app-on
status: complete
packages: []
issues: ["kaneo:bw834hyn2zxgdizq0hj9xkn6"]
```

## Why

In this repository a handoff only prints a prompt and launch lines, so a person starts the next session by hand and the old one stays open. `handoff_in_app: true` makes `qrtx change handoff` print the steps by which the agent does that itself in the Claude desktop app.

## User request

{: id="user-request"}
"Make it permanent" (the `handoff_in_app` setting, for the whole repository).

Started from qrtx change `handoff-in-app-on`.

Tracker: `kaneo:bw834hyn2zxgdizq0hj9xkn6` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/bw834hyn2zxgdizq0hj9xkn6)

## Acceptance

- Every checkout of the repository that has this change reads `handoff_in_app` as `true`.

## Requirements

- Q1 The repository's `.sdd.yaml` SHALL turn `handoff_in_app` on.

## Scenarios

- S1 (Q1) WHEN `qrtx config get handoff_in_app` runs in a checkout with this change THEN it prints `true`.

## Decisions

- D1 Set the key in the tracked `.sdd.yaml` with `qrtx config set`. Rejected: setting it in each worktree, because new worktrees would start with it off.

## Risks

- A handoff now starts sessions for anyone who works on this repository in the desktop app → it is an app-only step, and a session is still archived only when the go-ahead names archiving.

PRs: one for the change

Deploy: n/a (a tracked setting)

Rollback: `qrtx config unset handoff_in_app` and commit.

## Observed

- `src/core/handoff.go` prints the in-app steps only when the key is true and the host is the desktop app; an archive step requires a go-ahead that named archiving.
- `.sdd.yaml` had no `handoff_in_app` key, so the default `false` applied.

## Assumptions

- "Permanent" means committed for the whole repository, not a per-user setting; `qrtx config` has no per-user file.

## Non-goals

- Changing what the handoff steps do, or archiving sessions without a go-ahead that names it.

## Deferred

(None.)

## Tasks

- [x] 1.1 `.sdd.yaml`: set `handoff_in_app: true` with `qrtx config set`. covers S1

## Validate

- [x] V1.1 manual: `qrtx config get handoff_in_app` prints `true` (run and read on 2026-12-26); covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before the edit.
- C2 Rule 2: plan, code and archive in one PR → one branch holds all three.
- C3 Rule 3: Validate lines are targeted → V1.1 reads one key.

## Review

- None: simple band (one file, one check), Rule 7.
