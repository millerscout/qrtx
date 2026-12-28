```change
name: skills-never-downgrade
status: complete
packages: []
issues: ["kaneo:kpnwxxg3o72d56gy3gxmt9ep"]
```

## Why

The session-start repair of an older `qrtx` rewrites the installed skills with its own, older bundle when they differ from it, so skills a newer qrtx installed lose their text (the `AskUserQuestion` wording of PR 297 vanished that way). The skills stamp already records the version that wrote them, but nothing compares it with the running binary. This change makes the automatic repair leave skills alone that a newer qrtx wrote.

## User request

{: id="user-request"}
"check it and try to fix when we're on an update to stop/start/restart", said after the installed `sdd-propose` lost its PR 297 wording to an older binary's repair: make the automatic skill repair in `src/core/install/heal.go` stop downgrading skills, and check that `qrtx update` already hands the daemon over to the new binary.

Tracker: `kaneo:kpnwxxg3o72d56gy3gxmt9ep`

## Acceptance

- A binary older than the version recorded in the skills stamp leaves the installed skills and the stamp alone at session start and says so in one line.
- A binary equal to or newer than the stamp refreshes stale skills as today.
- A stamp version that is empty or is not `vN.N.N` (with an optional suffix) behaves as today.
- An explicit `qrtx install`, `qrtx skills refresh` and `qrtx update` still write what they are asked to.

## Requirements

- Q1 The automatic repair SHALL NOT refresh skills when the stamp's base version is greater than the running version.
- Q2 The automatic repair SHALL refresh stale skills when the stamp's base version is equal to or lower than the running version.
- Q3 A stamp version that is empty or has no `vN.N.N` base SHALL behave as today.
- Q4 Explicit writers (`install`, `skills refresh`, `update`) SHALL behave as today.
- Q5 A pseudo-version or dirty stamp SHALL count by its `vN.N.N` base.

## Scenarios

- S1 (Q1) WHEN the stamp says `v0.11.111`, the running version is `v0.11.110` and an installed skill differs from the bundle THEN `Heal` in skills mode changes no skill file and not the stamp, and returns one line naming both versions.
- S2 (Q2) WHEN the stamp says `v0.11.100` and the running version is `v0.11.110` THEN `Heal` refreshes the stale skills as before.
- S3 (Q3) WHEN the stamp version is empty or `dev` THEN `Heal` refreshes the stale skills as before.
- S4 (Q4) WHEN the stamp says `v0.11.111` and the running version is `v0.11.110` THEN `InstallClaude` through `qrtx install` and `skills.RefreshWith` still update the files.
- S5 (Q5) WHEN the stamp says `v0.11.101-0.20261228165712-a629551deede+dirty` THEN a running `v0.11.100` leaves the skills alone and a running `v0.11.101` refreshes them.
- S6 (Q1) WHEN the repair of the hooks runs in all mode (`HealAll`) and the skills are newer than the binary THEN the hooks are repaired, and the skill files, the stamp and the agent file are left alone, and the repair message does not say a skill remains.

## Decisions

- D1 Only the automatic repair (`Heal`, in skills and all mode) skips the skill refresh when the stamp's base version is greater than the running version; explicit writers are untouched. Rejected: guarding every writer, because an install or refresh by an older binary is a deliberate act.
- D2 Both versions are reduced to their `vMAJOR.MINOR.PATCH` base and compared; a `-…` pseudo-version part or `+dirty` suffix is dropped. The helper lives in `src/core/skills`, which `src/core/install` already imports. Rejected: `versionNewer` in `src/core/self_update.go`, because it returns false for any version that is not a plain release, which is the build I installed from; rejected also a helper in `src/core`, because `install` cannot import it without a cycle.
- D3 Equal bases refresh as today. Rejected: ranking a `+dirty` stamp above a clean release of the same base, because the two cannot be ordered and it would block repairs.
- D4 The skipped repair says `qrtx: skills were installed by <stamp> (this is <running>); left as they are; run qrtx install to replace them`, at most once a day through the existing notice stamp. Rejected: silence, because the person would not learn why the text differs from the binary.
- D5 `Assess` drops a skill that is newer than the binary from both `Stale` and `Clear` and reports it in a new `Assessment.Newer`, which `Heal` turns into the D4 line; `Heal` also sets a new `Env.KeepNewerSkills` on the `Env` it hands to `InstallClaude`, and `installSkills` then skips `skills.InstallKeep`, `RefreshWith`, `RecordStamp` and the agent file (`installAgent`, `skills.WriteAgent`) in that run (S6). Rejected: guarding only `Assess`, because the all-mode repair calls `InstallClaude`, which rewrites the skills, the stamp and the stamped agent file with the older version.

## Risks

- A stamp left by a development build with a high base blocks repairs from every older release until `qrtx install` is run → D4's line says how to replace them.
- A stamp that is newer by mistake (a hand-edited file) leaves skills stale → the line in D4 names both versions, and `qrtx install` replaces them.
- The all-mode repair still repairs hooks while skills are skipped → S6 covers it.

Deploy: ship with the next qrtx release; only a binary that holds this fix protects the skills, so an older binary keeps the old behaviour until the person runs `qrtx update`.

Rollback: revert the commit; nothing persists beyond the stamp that already exists.

PRs: one for the change

## Observed

- The automatic skill refresh: `src/core/install/heal.go:207-221` (`HealSkills` calls `installSkills` when `a.Stale` is not empty); the all-mode repair calls `InstallClaude` at `heal.go:233`.
- A skill is called stale when it differs from the bundle and the stamp hash matches the installed file: `src/core/skills/refresh.go` `state`, called by `States(dir, version)`; `Assess` adds it to `Stale` at `src/core/install/heal.go:131-134`.
- The stamp holds the writer's version: `stamp.Version` at `src/core/skills/refresh.go:26`, read by `StampVersion(dir)` at `refresh.go:96`; `RefreshWith` rewrites it at `refresh.go:423`.
- `versionNewer` ignores any version that is not a plain `vN.N.N`: `src/core/self_update.go:178`.
- The scratch build I installed from printed `qrtx v0.11.101-0.20261228165712-a629551deede+dirty` (`qrtx-new version`), a pseudo-version that `versionTriple` rejects.
- The daemon already hands over after an update: `src/core/sync_daemon.go:351` logs `program … was replaced … handing over to a new daemon`; tests `TestDaemonReplacedBinary` (`src/core/cli/daemon_test.go:334`), `TestUpdateHandsOver` (`src/core/cli/update_test.go:551`) and `TestDaemonProgramReplaced` (`src/core/sync_daemon_program_test.go:258`); after `qrtx update` `qrtx sync status` printed `daemon: running (pid 63909 since 2026-12-28T16:36:03-03:00, version v0.11.111`.

## Assumptions

- `Env.Version` is the running binary's version string, the same one `RecordStamp` writes.
- `qrtx update` replaces the binary before it refreshes the skills, so the stamp never gets ahead of the binary that wrote it.

## Non-goals

- Stopping or restarting the daemon on update: the daemon already hands itself over.
- A guard for a binary whose own version has no `vN.N.N` base (a build without VCS stamping prints `(devel)`): it still refreshes skills at a session start.
- A stamp written by a branch build (`v0.11.101-0.…`) is still replaced at a session start by a release whose base is equal or higher (D3): the guard compares bases only.
- A guard for explicit `qrtx install`, and `config get` in the install allowlist (`kaneo:g5fag3ntsaiekla96etqpj4m`).

## Deferred

- `qrtx install` warning when it would write older skills than the stamp: a later slug if wanted.

## Tasks

### Phase skills never downgrade
{: id="phase-01" status="accepted" file="phases/01-heal-keeps-newer-skills.md"}

## Validate

- [x] V1.1 `go test ./src/core/install/ ./src/core/skills/ -count=1 -short` passes with the new tests. covers S1,S2,S3,S4,S5,S6
- [x] V1.2 `head -1 changelog.d/skills-never-downgrade.md` prints `### Fixed`. covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → planned with `/sdd-propose` in plan mode, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → task 1.5 archives on the same branch.
- C3 Rule 3: Validate lines are targeted → V1.1 runs two packages with `-short`.
- C4 Rule 4: Edit tool, no chained edit and test → tasks edit with the Edit tool and run each check as its own call.
- C5 Rule 5: long test runs go in the background → both packages finish in seconds (`go test ./src/core/install/` took 0.3 s); anything over a minute goes to the background.
- C6 Rule 7: one go-ahead per change → this plan's approval names push, PR and the PR account.
- C7 Rule 9: sync the base before the PR → task 1.5 runs `qrtx change sync-base` after the archive.

## Review

- R1 callers `maintainHeal` → not a conflict because only `sync begin --hook` passes `HealSkills` (`src/core/cli/install.go:55-56`), and every other path is notice-only.
- R2 D5,S6 the all-mode repair also rewrites the agent file through `installAgent` → changed D5 and S6: the flag also skips the agent file.
- R3 D5,D4,S1 a newer skill stays in `Clear`, so `Healthy()` is false and the notice path prints "run qrtx install" → changed D5: `Assess` drops it from `Stale` and `Clear` and reports it in `Newer`.
- R4 S6 the post-repair `Assess` would report the skill as remaining → changed D5 (same fix as R3).
- R5 M1 `Env.Version` is `qrtx.CurrentVersion()` (`src/core/cli/install.go:129`) → not a conflict because it is the value `RecordStamp` writes.
- R6 `installGlobal` serves `qrtx install` and `qrtx update` → not a conflict because the flag is set only inside `Heal`.
- R7 same as R2 → changed D5.
- R8 D5,S1 `installSkills` calls `skills.RecordStamp` unconditionally (`src/core/install/install.go:423`), which would write the older version into the stamp → changed D5: the flag also skips the stamp write; Observed citation fixed to `src/core/install/install.go`.
- R9 the stamp holds one version for all skills → not a conflict because a newer stamp makes every skill newer, so the guard skips all of them together.
- R10 `qrtx update` writers (`src/core/cli/update.go`) → not a conflict because update is explicit and swaps the binary before refreshing.
- R11 `skills refresh` and the project stamp listing → not a conflict because they are explicit or read-only.
- R12 constitution Rules 1-9 against C1-C7 → None: each touched rule has a C line; Rule 6 and Rule 8 are not touched.

- R13 (critic of the diff) a binary whose version has no `vN.N.N` base (a build without VCS stamping, such as `-buildvcs=false` or one made outside the repo, prints `(devel)`; a normal build in the repo prints a `v0.11.101-0.…` pseudo-version, which does count) never trips the guard, so a development build still refreshes skills a newer release wrote → set aside: a person who builds from source expects their bundle installed, and refusing would block that; the guard protects release binaries, which is the case that failed. Stated in Non-goals.

## Gaps

- G1 Tasks: task 1.3 named only skill files → applied: tasks 1.2 and 1.3 now cover the stamp, the agent file and the `Assess` change of D5.
- G2 Scenarios: a stamp that is newer by mistake has no scenario → none: D4's line names both versions and `qrtx install` replaces them, which S4 already covers.
- G3 Opportunities: `qrtx install` could warn before writing older skills → deferred: Deferred section.
