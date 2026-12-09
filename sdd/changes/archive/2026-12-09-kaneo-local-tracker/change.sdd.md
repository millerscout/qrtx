```change
name: kaneo-local-tracker
status: complete
packages: []
```

## Why

This repository keeps its backlog in `sdd/issues.jsonl`. The owner runs a local Kaneo on `http://localhost:5173` and wants the repository's tracker to be that Kaneo, so the backlog is a board, not a file. The project the repository will use already exists in that Kaneo and is bound in the owner's user-level `credentials.yaml`, but it holds a stale copy of an older backlog.

## User request

"we should configure our tracker to use this kaneo instead of jsonl". Answers to the two questions that decide the plan: commit `.sdd.yaml` so every worktree and session on this machine uses Kaneo, and reuse the existing Kaneo project (the one the `qrtx-board` checkout already points at), not a new one. The change touches `.sdd.yaml`, `sdd/issues.jsonl`, `sdd/tracker-moves.jsonl` and the tracker section of `README.md`.

## Acceptance

- In any worktree of this repository on this machine, `qrtx tracker list` shows the backlog from the local Kaneo project with no per-worktree setup, because `.sdd.yaml` is committed.
- The three items open in `sdd/issues.jsonl` (`sdd-wph6s7`, `sdd-wtbeau`, `sdd-lir2hc`) are in the Kaneo project exactly once, and their old `file:sdd-…` refs resolve.
- The seven items that were already open in the Kaneo project are accounted for: those whose change is archived on main are closed, the others stay open and are named in the PR, none is duplicated.
- On a machine with no Kaneo or no credentials binding (CI, a clone), `qrtx change list`, `verify`, `propose-context` and `archive` still run, and `qrtx tracker list` fails with an `auth` or unreachable message that names the fix; CI stays green.
- `README.md` says where this repository's backlog lives now, and what a clone without that Kaneo sees.

## Requirements

- Q1 The committed `.sdd.yaml` SHALL point this repository's tracker at the local Kaneo project and keep the old file backend in `tracker.previous`, so `file:sdd-…` refs keep resolving.
- Q2 The switch SHALL copy each open item of `sdd/issues.jsonl` into the Kaneo project exactly once, and SHALL NOT duplicate or silently close an item the Kaneo project already holds.
- Q3 Commands that do not need the tracker SHALL keep working where Kaneo is unreachable or unbound, and tracker commands SHALL fail with a message that names the fix.
- Q4 No credential, token or key SHALL be written to a committed file; the Kaneo key stays in the owner's user-level `credentials.yaml`.
- Q5 The switch SHALL be run from one checkout, and other worktrees SHALL pick it up by rebasing onto main, not by running setup again.

## Scenarios

- S1 (Q1) WHEN a new worktree is cut from main after the switch and `qrtx tracker list` runs THEN it lists the Kaneo project's open items and `git ls-files .sdd.yaml` shows the file tracked.
- S2 (Q1) WHEN `qrtx tracker get file:sdd-lir2hc` runs after the switch THEN it resolves to the Kaneo item copied from it.
- S3 (Q2) WHEN `qrtx tracker setup kaneo … --migrate copy --migrate-scope open` has run and `qrtx tracker list` is read THEN `sdd-wph6s7`, `sdd-wtbeau` and `sdd-lir2hc` each appear once, and re-running setup with the same URL and project only rewrites the block and creates no second copy.
- S4 (Q2) WHEN the seven items already in the Kaneo project are reconciled THEN the ones an archive on main names unambiguously (the auto-card item by `2026-12-07-auto-card-all-backends`, the IAP key-proxy item by `2026-12-08-kaneo-iap-key-proxy`, the speed-check item by `2026-12-08-approval-waits`, which closed `sdd-ytziv7`) are closed with the change named, the four others (`tracker-next-task`, `Flow badges`, two `Flow layout` items) stay open and are listed in the PR for the owner, and the open count is 3 plus 4.
- S5 (Q3) WHEN `QRTX_CREDENTIALS` points at a file with no `localhost:5173` binding and `qrtx change list`, `qrtx change propose-context` and `qrtx change verify` run in the repository THEN they exit as they do today (propose-context prints `warning: tracker backlog unavailable` and continues) and `qrtx tracker list` exits 1 with an `auth` message naming `qrtx tracker setup`.
- S6 (Q3) WHEN the repository's CI jobs run with `.sdd.yaml` committed THEN `go test ./...` and `go run ./src/qrtx change verify --change tic-tac-toe` pass, because no test or step reads the repository root's tracker config.
- S7 (Q4) WHEN a reader greps the changed and added files for a token, a key or an `x-api-key` value THEN there is none; `.sdd.yaml` holds only the URL and project id.
- S8 (Q5) WHEN a worktree cut before the switch runs `qrtx tracker add` THEN it still writes `sdd/issues.jsonl`, and after rebasing onto main the same command writes Kaneo; the PR description tells other sessions to rebase before adding backlog items.

## Decisions

- D1 Commit `.sdd.yaml` with the localhost URL and project id. Rejected: keep it untracked, because a new worktree does not inherit an untracked file, so each session would fall back to the file backend. The user chose this.
- D2 Reuse the existing Kaneo project, as the user chose. Rejected: a new project, because the user wants the board that already exists; the cost is the reconciliation in S4.
- D3 Move with `--migrate copy --migrate-scope open`, so the three open items are created once and old refs resolve; closed items are not copied. Rejected: `--migrate-scope all`, because 24 closed items would land in a project that already has stale closed ones, and nothing reads them; and `keep`, because it would leave the three open items only in the file.
- D4 Keep `sdd/issues.jsonl` in git, no longer written, as the record behind `tracker.previous`. Rejected: delete it, because archived plans cite `file:sdd-…` refs and history readers look there.
- D5 Close a stale Kaneo item only when an archive on main names it unambiguously (checked in `sdd/changes/archive/`); leave the rest open. Rejected: cancel all seven, because four cannot be tied to one archived change: `tracker-next-task` is named as a card in `2026-12-07-auto-card-all-backends`, so its work is a follow-up, and the two `Flow layout` items share a title with `2026-12-05-docs-gen-flow-layout` without saying which part they track; closing them could lose open work.
- D6 Do not add a CI or clone fallback beyond what exists: tracker reads already fail with a clear `auth` message and `propose-context` already warns and continues (S5). Rejected: a new "tracker unavailable, use file" mode, because it is code the owner did not ask for and the existing behaviour already holds.

## Risks

- A session in a worktree cut before the switch writes `sdd/issues.jsonl` after the switch, so its new items never reach Kaneo → S8 and the PR text tell sessions to rebase first; a stray jsonl item is copied by hand with `qrtx tracker add`.
- Two clones run the copy and create duplicates → run it from this worktree only (Q5); the move log is committed so a resume skips copied items.
- The setup asks for a credential value for `localhost:5173` → the binding already exists in the owner's `credentials.yaml`; keep it, and stop and ask the owner if setup wants a key (Rule 8).
- A tester without Kaneo reads the committed `.sdd.yaml` as a requirement → the README note says tracker commands then fail and the rest works.

Deploy: from this worktree, run setup once (copy), reconcile the seven items, commit `.sdd.yaml`, `.gitattributes`, `sdd/tracker-moves.jsonl` and the README note in the one PR; other worktrees rebase after it merges.

Rollback: revert the commit; items created in Kaneo after the switch exist only there, so add each by hand with `qrtx tracker add` (not `setup file --migrate copy`, which would duplicate the three items `sdd/issues.jsonl` still holds).

## Observed

- `qrtx tracker list` in a scratch folder bound to `localhost:5173` and project `ntirw5678bfjp7za5rq4577o` lists 7 open items (titles: auto-card, `kaneo-iap-key-proxy`, `tracker-next-task`, `Flow badges`, two `Flow layout`, `speed-check`) and 17 canceled test or onboarding items; `qrtx tracker check --json` passes read-only there. `sdd/issues.jsonl` on main has 27 rows and 3 open (`qrtx tracker list` before the switch).
- The `qrtx-board` checkout has an untracked `.sdd.yaml` with `backend: kaneo`, `previous: [{backend: file, mode: copy}]` and an untracked `.gitattributes`; its `sdd/issues.jsonl` has 18 rows and it is 49 commits behind main.
- With a `.sdd.yaml` for Kaneo and a credentials file with no hosts, run in this worktree on 2026-12-09: `qrtx change list` exit 0; `qrtx change propose-context` exit 0 with `warning: tracker backlog unavailable: tracker kaneo list_issues: auth: host localhost:5173 is not bound …`; `qrtx tracker list` exit 1 with `auth: host localhost:5173 is not bound … run \`qrtx tracker setup\``.
- `docs/providers.md` "Switching backends": `copy` creates each selected issue, updates plans, and old refs resolve; progress is in `sdd/tracker-moves.jsonl`, committed with `merge=union` in `.gitattributes`; run it from one clone.
- Archived changes that match stale items: `sdd/changes/archive/2026-12-07-auto-card-all-backends/` (it also names `tracker-next-task` as a card), `2026-12-08-kaneo-iap-key-proxy/` and `2026-12-08-approval-waits/` (closes `file:sdd-ytziv7`, the speed-check item); `2026-12-05-docs-gen-flow-layout/` shares a title with the two `Flow layout` items but does not name them, and no archive names the badges item.
- `.github/workflows/ci.yml` runs `go test ./...` and `go run ./src/qrtx change verify --change tic-tac-toe`; no test reads the repository root's `.sdd.yaml` (`RepoRoot()` is called in `src/core/storedindex_test.go`, two bench tests, `planning_test.go`, `graph_test.go` and `change_validation_test.go`; none reads tracker config, and CI's verify runs with `QRTX_REPO=examples/tic-tac-toe`).
- Files naming `sdd/issues.jsonl`: `README.md` lines 74, 82, 89, 94, `docs/format.md`, `docs/tracker-protocol.md`, `docs/providers.md`; the code and tests that read it are unchanged by this plan.

## Assumptions

- The user's `credentials.yaml` binding for `localhost:5173` covers this project's scope, because `qrtx tracker check` passed with it.
- The four items that are not in an archive are still wanted; this plan does not judge them.
- The Kaneo instance stays on this machine; nobody else needs the project id to resolve.

## Non-goals

- Running Kaneo for CI or other contributors, or changing the sandbox Kaneo.
- Copying the 24 closed items.
- A fallback tracker mode (D6) or any change to qrtx code.

## Tasks

- [x] 1.1 From this worktree only, run `qrtx tracker setup kaneo --url http://localhost:5173 --project ntirw5678bfjp7za5rq4577o --yes --migrate copy --migrate-scope open`, keeping the existing credentials binding; verify: `qrtx tracker check --json` passes and `qrtx tracker list` shows each of `sdd-wph6s7`, `sdd-wtbeau`, `sdd-lir2hc` once, covers S2,S3
- [x] 1.2 Reconcile the seven stale items: close the auto-card, `kaneo-iap-key-proxy` and `speed-check` items (`qrtx tracker close` takes no comment, so the archived change for each goes in the PR description), leave the other four; verify: `qrtx tracker list` shows 7 open items, 3 copied plus 4 stale, covers S4
- [x] 1.3 Add to `README.md` under "Backlog and issue trackers" a short note: this repository's backlog is a local Kaneo (`.sdd.yaml`), clones without it can run every command but `tracker`, and sessions rebase before adding items; verify: `grep -n 'local Kaneo' README.md`, covers S8
- [x] 1.4 Run `qrtx change finish-apply --change kaneo-local-tracker` and `/sdd-archive kaneo-local-tracker`; verify: finish-apply exits 0 and the change sits under `sdd/changes/archive/`, covers S1
- [x] 1.5 Commit `.sdd.yaml`, `.gitattributes`, `sdd/tracker-moves.jsonl`, the README note and the archive together; verify: `git ls-files .sdd.yaml .gitattributes sdd/tracker-moves.jsonl` lists all three, covers S1

## Validate

- [x] V1.1 manual: in a scratch worktree off the branch, `QRTX_CREDENTIALS=<file with no hosts> qrtx change list`, `qrtx change propose-context --change tic-tac-toe` and `qrtx tracker list` give the results in S5, covers S5; remove the scratch worktree when the check ends
- [x] V1.2 `go test ./src/core -run 'TestTracker|TestPlanningMapDogfood|TestBuildGraphIncludesDogfoodEdge|TestValidateChangeManifestActiveRepoChange' -count=1` with `.sdd.yaml` present in the worktree passes (the last three resolve the repository root), and CI's full test job is read after the PR is open, covers S6
- [x] V1.3 manual: `git diff origin/main -- .sdd.yaml .gitattributes README.md sdd/tracker-moves.jsonl | grep -i -E 'token|api[_-]?key|bearer|eyJ'` prints nothing, covers S7
- [x] V1.4 manual: in a worktree cut from main before the branch merges, `qrtx tracker list` still reads the file backend, and after the merge a rebased worktree reads Kaneo, covers S8; remove the scratch worktree when the check ends

## Constitution

- C1 Rule 1 → this is the sdd plan for the change; a tracker switch is not a typo-only edit.
- C2 Rule 2 → config, move log, docs and archive land in one PR (task 1.4, 1.5); nothing is pushed before the code is ready.
- C3 Rule 3 → Validate lines are one targeted `-run` filter and three manual checks.
- C4 Rule 4 → every edit uses the Edit tool and no edit is chained with a test, commit or push.
- C5 Rule 5 → V1.2 is one `-run` filter and runs in the background if it passes a minute.
- C6 Rule 6 → the scratch worktrees of V1.1 and V1.4 are removed when each check ends, and the change's own worktree and the scratch folders are removed after the PR merges.
- C7 Rule 7 → the user's request is the go-ahead for scope; it names no push or PR, so the agent asks once, naming both, before pushing.
- C8 Rule 8 → no key is saved by value: the binding stays in the owner's user-level `credentials.yaml`, task 1.1 stops and asks if setup wants a key, and V1.3 greps the diff.

## Review

- R1 S3,D3,Q2: copy only creates the selected file issues, never reads or changes target items, and dedupes by the `migrate:file:sdd-…` client ref → not a conflict because the seven existing items are untouched, and `sdd-lir2hc` (created today) is none of the seven titles.
- R2 Observed (qrtx-board): that checkout copied only `sdd-ytziv7` to Kaneo, none of the three open items → not a conflict because the three are created once.
- R3 Q1,S2,D4: uncopied `file:` refs still read `sdd/issues.jsonl` and copied refs follow the move log → not a conflict because it supports D4.
- R4 Observed,D5,S4,1.2: the speed-check archive is `2026-12-08-approval-waits` → Observed and S4 name it.
- R5 Observed,D5,S4: `2026-12-05-docs-gen-flow-layout` shares a title with the two `Flow layout` items but does not name them → D5 keeps them open and lists them in the PR; S4's count stays 3 plus 4.
- R6 Observed,D5,S4: `2026-12-07-auto-card-all-backends` names `tracker-next-task` as a card → Observed and the D5 rationale are corrected; the item stays open.
- R7 Q2,D3,S2: `sdd-wph6s7`, `sdd-wtbeau` and `sdd-lir2hc` are the three open rows → not a conflict because the claim holds.
- R8 S6,Observed,V1.2: three more tests resolve the root and none reads tracker config → Observed lists them and V1.2 runs them.
- R9 S5,Q3: exit codes and messages match the code → not a conflict because S5 matches Observed.
- R10 Q3,A4: archive offline warns and returns nil when the tracker cannot open → not a conflict because archive still runs.
- R11 Rollback,D4: `setup file --migrate copy` would duplicate the three open items → Rollback now adds Kaneo-only items by hand.
- R12 1.4,1.5,C2: the commit task ran before the archive task → archive is 1.4, commit is 1.5.
- R13 V1.2,C3,C5: finish-apply runs only the first backticked span, which is one targeted filter → not a conflict because Rule 3 holds.
- R14 S3: a repeat setup takes the same-place branch and only rewrites the block → S3 states that.
- R15 C1,Rule 1 → not a conflict because the plan is in `sdd/changes` and runs after finish-propose.
- R16 C2,Rule 2 → not a conflict beyond R12.
- R17 C3,Rule 3 → not a conflict because each Validate line is one run or a manual line.
- R18 C4,Rule 4 → not a conflict because no task chains an edit with a test, commit or push.
- R19 C5,Rule 5 → not a conflict because V1.2 is one `-run` filter.
- R20 C6,Rule 6: the scratch worktrees of V1.1 and V1.4 were left to the end → V1.1, V1.4 and C6 remove them when each check ends.
- R21 C7,Rule 7 → not a conflict because the plan asks once, naming push and PR.
- R22 C8,Rule 8 → not a conflict because no credential is added and V1.3 greps the diff.
