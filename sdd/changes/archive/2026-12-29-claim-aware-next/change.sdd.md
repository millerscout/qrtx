```change
name: claim-aware-next
status: complete
packages: []
issues: ["kaneo:apn3rbr5v19fp6tey952cz71"]
```

## Why

A chat asked for the next change picks it from the files in `sdd/changes`, and learns that another chat holds it only when its own claim is refused. A chat that is planning a change holds no claim at all, so nothing stops another from taking it. The fix shows live holders where the choice is made and gives planning a claim. The claim stays the check that decides.

## User request

{: id="user-request"}
"there`s a chat/session working on the task, but another chat tried to get, why it didn`t check before try?" Then: "plan the fix with /sdd-propose". Asked whether planning chats are covered too, the user chose "Yes, cover planning".

Added during apply (2026-12-29): "add it (orca id, name)", confirmed by the user in the build chat: record and show the holder's Orca chat id and chat name.

Tracker: `kaneo:apn3rbr5v19fp6tey952cz71`

## Acceptance

- Asked for the next change without naming one, a chat does not start a change that another live chat holds, and says in one line which ones it skipped.
- `qrtx change list --claims` and `qrtx change status` show who holds a change.
- A change that another chat is planning counts as held.
- A chat told to build a named change that another chat is planning, or whose first open task or card another chat holds, stops and names the holder.
- A holder that is an Orca chat is also shown with its Orca chat id and chat name.

## Requirements

- Q1 `change list` SHALL mark, when asked with `--claims`, each change another live session holds, and SHALL print the same bytes as before without the flag.
- Q2 `change status` SHALL report the other live sessions that hold the change, and SHALL not choose a held change by itself while a free one exists.
- Q3 Both commands SHALL write nothing and SHALL still answer when claims cannot be read.
- Q4 A chat asked for the next change SHALL skip held changes and say so.
- Q5 A planning chat SHALL hold a claim on its change until planning ends.
- Q6 A build of a named change SHALL stop when another live session is planning it, and task claims SHALL keep their present effect.

- Q7 A claim made from an Orca chat SHALL keep the chat id, and both commands SHALL show it with the chat's current name; claims without it and older qrtx SHALL keep working.

## Scenarios

- S18 (Q7) WHEN a claim is made with `ORCA_AGENT_SESSION_ID` set THEN `claimed_by` has `orca_chat` and, when `orca agent list` answers with that chat, `orca_chat_name`, and the `change list --claims` line adds `orca chat <name> <id>`.
- S19 (Q7) WHEN Orca is missing or does not answer, or the chat is not listed, THEN the id is shown without a name and the command still exits 0; a claim without an id is shown as before and Orca is not called.
- S20 (Q7) WHEN a claim is made with `--session` naming another session THEN the caller's Orca chat id is not recorded on it.

- S1 (Q1) WHEN another live session claims a task of change `a`, or a card under `a`'s `issues:`, and `qrtx change list --claims` runs THEN the line for `a` is `a`, a tab and `claimed by <peer name> (<first 8 of the session id>)`, or the whole id alone when it has no name, and every other line is the bare slug.
- S17 (Q2) WHEN two running sessions share the holder's name THEN `change list --claims` and `claimed_by` mark the name as shared, so nobody messages it as if it were one chat.
- S2 (Q1) WHEN `qrtx change list` runs without `--claims` while claims exist THEN the output is one slug per line, as today.
- S3 (Q2) WHEN `qrtx change status --change a` runs while another live session holds `a` THEN the JSON has `claimed_by` with each holder's session, name, key, worktree and branch.
- S4 (Q1,Q2) WHEN the only claim on a change is the caller's own, its session's lease has expired, or sync never ran THEN neither command marks it, and no state file is created.
- S5 (Q2) WHEN `qrtx change status` runs without `--change` and the first change is held while a later one is free THEN it prints the first free one and stderr names each skipped change and its holder.
- S6 (Q2) WHEN `qrtx change status` runs without `--change` and every change is held THEN it prints the first with `claimed_by`, stderr says all are held, and the exit code is 0.
- S7 (Q3) WHEN the sync state file cannot be parsed THEN both commands print their normal output with no marks, one warning on stderr, and exit 0.
- S8 (Q4) WHEN the user asks a chat for the next change without naming one and another live chat holds the likeliest candidate THEN the chat runs `qrtx change list --claims`, starts none of the held ones, and names them in one line.
- S9 (Q4) WHEN every active change is held THEN the chat says so and starts none.
- S10 (Q5) WHEN `/sdd-propose` has scaffolded change `a` THEN `qrtx sync status` shows a claim `a/plan` by that session, taken before the scaffold, and another session's `change list --claims` marks `a`.
- S11 (Q5) WHEN the go-ahead is answered, either way, or the chat drops the plan THEN on a yes or a drop `a/plan` and the issue claims the planning chat took are released, before any next session starts (in plan mode, after `finish-propose` passes); on a request to revise they are kept.
- S12 (Q5) WHEN the claim on `a/plan` is refused THEN `/sdd-propose` stops before the scaffold, names the holder and writes no plan files.
- S13 (Q5) WHEN a planning session ends or stays idle past its lease THEN `a` is no longer marked.
- S14 (Q6) WHEN `/sdd-apply a` runs while another live session holds `a/plan` THEN it stops before editing, names the holder and gives the way out: answer in the planning chat, or `qrtx sync claim a/plan --release --session <id>`.
- S16 (Q2) WHEN a caller with no session id runs `qrtx change status` without `--change` THEN no change is skipped and `claimed_by` is still reported.
- S15 (Q6) WHEN `/sdd-apply a` runs while another session holds only a task of `a` THEN the existing claim step decides, as today.

## Decisions

- D1 A session holds a change when it is live, is not the caller, and claims a key starting `<slug>/` or a card listed under the manifest's `issues:`. One function answers this for `change list`, `change status` and the Orca start check (`checkClaims`). Rejected: a second claim registry for changes, because the existing claims already say it.
- D2 `change list` shows holders only behind `--claims`. Rejected: marking the default output, because scripts and skills read it as one slug per line.
- D3 Planning claims the key `<slug>/plan` with the existing `sync claim`, before `change new` or `tracker start`, and releases it at a drop, before any next session starts, and otherwise at the go-ahead yes (plan mode: D6). Rejected: a bare `<slug>` key, because every reader matches the `<slug>/` prefix; a new claim kind, because an older qrtx would not read it.
- D4 The "next" rule goes in the CLAUDE.md block qrtx installs, and in `/sdd-apply` step 1. Rejected: the skill alone, because the chat in the incident chose the change before it loaded any skill; a `qrtx change next` command, because which change is next is a judgement over the plan and handoff files.
- D5 `/sdd-apply` stops early only on another session's `<slug>/plan`. Rejected: stopping on any `claimed_by`, because a session that runs phases as Orca workers, or a second builder on another task, works on a change someone else holds tasks of.
- D6 In plan mode the claim is taken when the plan is accepted, before the scaffold, and released after `finish-propose` and before any handoff or build, because `sync claim` writes and there is no change folder to pick before that. Rejected: claiming in plan mode, because it must write nothing.
- D7 A card ref is matched by the existing linker, which compares refs as written first and may ask the tracker plugin within its 2 second budget. When it cannot tell, the change is not marked and stderr says so. Rejected: marking every change on doubt, because one unreachable tracker would hide all work.
- D11 A holder is shown by peer name and session id, so that a chat working in parallel can ask it, with `SendMessage` and the name, when a task will be done. Ticked tasks already arrive in `sync inbox`. Rejected: the name or the id alone, because a name can be shared and an id cannot be messaged.
- D12 The claim also stores the Orca chat id, in a new optional field filled from `ORCA_AGENT_SESSION_ID` when the claimer is the calling session. The chat name is the title `orca agent list` gives, read when shown and never stored, and Orca is called only when a holder has a chat id. This reverses D11's first rejection of the field, on the user's request. Rejected: storing the name, because a chat can be renamed; using the peer name as the chat name, because they can differ.
- D9 A caller with no session id gets `claimed_by` but `change status` skips nothing for it, because its own claim can look like another's. Rejected: skipping anyway, because it could pass over the caller's own change.
- D10 `orca start` keeps reading the state as today and shares only the matching rule. Rejected: refusing on an unreadable state, a change nobody asked for.
- D8 The rotation hooks treat `<slug>/plan` like any task claim, so a planning chat that must hand off is pointed at its own change. A released `<slug>/plan` claim is ignored there, so a chat that planned one change and builds another is still pointed at the one it builds. Rejected: counting released planning claims, because two candidates name no change.

## Risks

- A chat ignores the written rule → a held task or card claim is still refused; a change that is only being planned has `/sdd-apply`'s own stop and no refusal from `sync claim`.
- A planning chat waits more than the one hour lease for an answer → its claim expires; named in Non-goals.
- A planning claim left behind blocks a build in another session and `qrtx orca start` → S11 releases it at the go-ahead; a live chat renews its lease, so a forgotten claim lasts until that chat ends, and `qrtx sync claim <slug>/plan --release --session <id>` removes it.
- A session without `QRTX_SESSION` can see its own claim as another's and fail to release it → D9, the lease ends it, and hooked sessions have the id set.
- `orca-report-to-root` is being planned in the same checkout and may edit `sdd-propose/references/handoff.md` and `sdd-apply` → build this from `main` in its own branch and rebase on whichever lands first; do not edit that folder.

- An older qrtx, a still-running old daemon included, rewrites the state file without the chat id → only the id and chat name go missing; the hold stays.

Deploy: the new binary first, then `qrtx install`, which updates the skills and the CLAUDE.md block. The automatic session-start repair refreshes only the skills; an outdated block gets a notice to run `qrtx install`, and until then only the `/sdd-apply` step carries the "next" rule. New skills with an old binary: `--claims` is ignored and no holder is shown, as today. Old skills with a new binary: only a bare `change status` differs, by choosing a free change.

Rollback: revert the commit and install the previous release; `<slug>/plan` claims expire with their leases.

PRs: one for the change

## Observed

- In project `leben`, session `bf5f3cb7` got "lets work on nex", ran `ls sdd/changes`, read `handoff.md`, started `/sdd-apply living-system-map`, then ran `qrtx change status`, `qrtx change wait` and `qrtx sync claim living-system-map/2.1`. Only the last reported the holder: `qrtx: living-system-map/2.1 is claimed by session 9a429267-…`. It edited nothing.
- `src/core/cli/cli.go` `case "list"` prints bare slugs and ignores other arguments; `case "status"` takes `slugs[0]` when `--change` is missing and reports no claims; its help text is `changeUsage`.
- `src/core/sync_daemon.go` `ReadScopedClaims` reads the claims of the project's scope without writing, with a live flag from the session lease.
- `src/core/orca_start.go` `checkClaims` already refuses on another live session's `<slug>/` or linked card claim, through `linker.linkingDocs` (`src/core/hook_links.go`).
- `src/core/install/install.go` `Block` is the CLAUDE.md text, `ensureBlock` replaces an older one, and `ReadOnlyAllow` lets `change list` and `change status` run without a prompt.
- `src/core/skills/sdd-propose/SKILL.md` claims only an issue it starts from. A plan started from words holds no claim: on 2026-12-29 `orca-report-to-root` was in `sdd/changes` and `qrtx sync status` listed no claim.
- `src/core/skills/sdd-apply/SKILL.md` step 1 releases each task claim when its task is done.
- Not there yet, added by this change: the `claimed_by` field, the `<slug>/plan` claim key, and its steps in `references/handoff.md` of `sdd-propose` (the file exists, `src/core/skills/sdd-propose/references/handoff.md`).
- `src/core/handoff.go` `SessionChange` counts released claims too, through the event log.
- `syncClaim` and `syncSession` in `src/core/sync.go` hold no Orca id; `SessionInfo`, built by `ResolveSession`, is what `Claim` copies into a claim. `orcaIsChat` in `src/core/orca_close.go` reads `orca agent list`, whose entries carry `orcaSessionId`, `kind` and `title`.
- `PeerNames` (`src/core/peername.go`) gives a holder's peer name; `CHANGELOG.md` has an empty Unreleased section.
- `src/core/install/heal.go` counts an outdated block as partial, not broken; the `HealSkills` session-start repair writes skills only.
- `docs/sync.md` documents claims, the one hour lease, and how hooks pick a session's change from its claims.

## Assumptions

- "Next" means the chat chooses among active changes in this project. Picking a tracker issue already skips claimed ones (`qrtx tracker next`).
- The user chose to cover planning chats.

## Non-goals

- Claims stay advisory and local to one machine.
- Between tasks or phases, a build that holds no task claim and no card claim is not shown as held.
- A planning chat idle past its lease is not shown as held.
- A plan drafted in plan mode is not held until it is accepted, because no change folder exists yet.

## Deferred

- None.

## Tasks

### Phase holders in list and status
{: id="phase-01" status="accepted" file="phases/01-holders.md"}

### Phase planning claim and the next rule
{: id="phase-02" status="accepted" file="phases/02-rules.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'ChangeHolders|OrcaStart'` covers S4
- [x] V1.2 `go test ./src/core/cli -run 'ChangeListClaims|ChangeStatusClaims'` covers S1,S2,S3,S5,S6,S7,S16,S17
- [x] V2.1 `go test ./src/core -run 'ClaimAwareSkillText'` covers S10,S11,S12,S14,S15
- [x] V2.4 `go test ./src/core/install -run 'Block'` covers S8,S9
- [x] V2.2 manual: with one chat holding a change, ask another for "next" and see it skip it and say so; with all held, see it start none; covers S8,S9
- [x] V2.3 `go test ./src/core -run 'ChangeHoldersPlanClaim'` covers S13

- [x] V1.3 `go test ./src/core ./src/core/cli -run 'OrcaChatClaim'` covers S18,S19,S20

## Constitution

- C1 Rule 1 → planned here and passed through `finish-propose` before code.
- C2 Rule 2 → plan, code and archive go in one PR.
- C3 Rule 3 → every Validate line has a `-run` filter.
- C4 Rule 4 → edits are made with the Edit tool, apart from tests and commits.
- C5 Rule 7 → one go-ahead covers scope, sessions, push, PR and the PR account.
- C6 Rule 9 → `qrtx change sync-base` runs after the archive commit, before the PR.

## Review

- R1 A4,Q6,D5,S15 a task hold did not stop every named build → applied: Acceptance narrowed to planning, or the first open task or card.
- R2 S12,S10 the claim came after plan files were written → applied: claim before the scaffold (D3, S10, S12, task 2.1).
- R3 D6,S11 plan mode released at the moment it claimed → applied: D6 releases after finish-propose; unheld drafting is a Non-goal.
- R4 S11 a request to revise released the claim → applied: released on yes or drop only.
- R5 D3,S12 a rotation planner was refused → applied: release before a rotation handoff (D3, task 2.1).
- R6 K1 the planning claim does not refuse task claims → applied: risk reworded.
- R7 D8 a released planning claim hid the built change → applied: D8 ignores it, task 2.4.
- R8 K3 a live chat keeps a forgotten claim → applied: risk reworded with the way out.
- R9 K4,Q2 callers with no session id → applied: D9.
- R10 S5 the old-skills promise was false → applied: Deploy line corrected.
- R11 V2.1 one Validate line held two commands → applied: split into V2.1 and V2.4.
- R12 D1 an unreadable state in orca start → applied: D10.

## Gaps

- G1 Requirements two planners racing on one new slug → none: the claim before the scaffold lets one win (S12).
- G2 Tasks `/sdd-propose` from an issue claims the issue and never released it → applied: S11 releases issue claims too.
- G3 Non-goals a build between tasks with no card holds nothing → deferred: Non-goals.
