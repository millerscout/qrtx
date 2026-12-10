```change
name: workspace-constitution-hub
status: complete
packages: []
issues: ["kaneo:on3c1657hrt9ihxpkm24ctat"]
```

## Why

qrtx can work in a gitless folder that holds several repositories (an Orca task folder). Today a constitution belongs to one repository, and nothing in that folder says which repositories belong to the project. The project needs one constitution that binds all of its repositories, and a list of those repositories, both synced between machines and users.

This repository keeps one small, open piece of that: it reads a shared-rules file that sits in each repository and checks plans against it. Anyone can write that file by hand. Managing it for a whole team (the repository list, adding a repository, refreshing every repository's copy, proposals into the shared rules) is done by a separate tool outside this repository and is named under Deferred. This change is only the open piece.

## User request

{: id="user-request"}
"We need to plan a way to have a global constitution for a project in qrtx. qrtx may work on a gitless folder and sync new repositories, but we need a way to know, on that folder, what repositories are available for it to work. That way we may have a project constitution between them, that may be synced between machines/users." Follow-ups: use a dedicated hub repository for the shared rules; the managing side is a team-membership feature kept out of this repository; this repository gets only a small seam.

Tracker: `kaneo:on3c1657hrt9ihxpkm24ctat`

## Acceptance

- A repository whose `.sdd.yaml` says `workspace:` has its shared rules, read from a lock file in the repo, listed by `qrtx constitution show` after its own rules, each named `<name>/Rule N: …`.
- A plan cites a shared rule as `<name>/Rule N` and a repo rule as `Rule N`, and both pass `finish-propose` even when both files hold a "Rule 1".
- `finish-propose` fails when `workspace:` is set and the lock file is missing, and only warns when a lock that carries a header was edited by hand or is older than `max_age`.
- A lock written by hand, with no header, loads without any warning.
- A repository with no `workspace:` key behaves exactly as before, and the CLI needs no licence, no network and no hub to read the lock.

## Requirements

- Q1 The `.sdd.yaml` `workspace:` block SHALL make `LoadConstitution` return the lock file's rules as a second document with scope `workspace`, after the repo's own documents, each rule titled `<name>/<title>`.
- Q2 A plan's Constitution line SHALL cite a shared rule by `<name>/Rule N`, and a bare `Rule N` SHALL resolve to repo rules only.
- Q3 A repository without `workspace:` SHALL load, show, cite and accept rules exactly as today.
- Q4 When `workspace:` is set and the lock file is missing, `finish-propose` SHALL fail naming the lock path, and `change new`, `constitution show`, `propose-context` and `review-packet` SHALL warn and carry on.
- Q5 When a lock's header is present and its body does not match the hash in the header, or the header's `fetched` time is older than `max_age`, the commands SHALL warn and never fail; a lock with no header SHALL load silently.
- Q6 `constitution accept` SHALL write only to the repo's own constitution file and leave the lock file untouched.
- Q7 The `constitution show --json` and `propose-context --json` output SHALL keep every existing field, and add `scope` only on the workspace document.
- Q8 Reading the lock SHALL need no network, no hub and no licence.
- Q9 `constitution propose` SHALL reject a proposal whose title matches an existing shared rule, as it does for a repo rule.

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` has `workspace: {name: qrtx}` and the lock holds `## Rule 1: Safe` THEN `qrtx constitution show` prints the repo's rules, then the lock path with `qrtx/Rule 1: Safe`.
- S2 (Q2) WHEN the repo and the lock both hold a Rule 1 and the plan has `C1 qrtx/Rule 1 → …` and `C2 Rule 1 → …` THEN `finish-propose` passes, and a line citing only `Rule 3` that only the lock holds fails with "names no rule".
- S3 (Q3) WHEN `.sdd.yaml` has no `workspace:` key THEN `constitution show` output, `--json` output and `finish-propose` behave as they did before this change, and `scope` appears nowhere.
- S4 (Q4) WHEN `workspace:` is set and the lock is missing THEN `finish-propose` exits non-zero and names the lock path, even when the repo has no constitution file of its own, and `constitution show` and `change new` exit 0 with a `warning:` line on stderr.
- S5 (Q5) WHEN a lock with a header has a body edited after the hash was written THEN `finish-propose` exits 0 and prints `warning: workspace lock … edited by hand`; WHEN its `fetched` is 31 days old and `max_age` is the default 30 days THEN it prints a stale warning; WHEN `fetched` is 29 days old THEN it prints nothing; WHEN the lock has no header THEN its rules load and nothing is printed.
- S6 (Q6) WHEN a pending proposal is accepted in a repo with a lock THEN the repo's `sdd/constitution.md` gains `## Rule N+1` numbered from that file alone and the lock file is byte-identical.
- S7 (Q7) WHEN `constitution show --json` runs with a lock THEN the repo document has no `scope` key and the workspace document has `"scope": "workspace"`.
- S8 (Q8) WHEN `HOME` holds no licence file, `PATH` holds no `git`, and the hub is unreachable THEN `constitution show` exits 0 and lists the workspace rules; WHEN `workspace.name` holds a space or `/` THEN loading `.sdd.yaml` fails naming the key.
- S9 (Q9) WHEN the lock holds `## Rule 4: No force pushes` and `constitution propose "No force pushes" --evidence …` runs THEN it exits non-zero naming the existing rule and its lock path, and the queue is unchanged.

## Decisions

- D1 The shared rules reach the CLI as a lock file in each repo (default `sdd/workspace-constitution.lock.md`) read by `LoadConstitution`, not by reading the hub at run time. Rejected: reading a hub checkout through a relative path such as `../hub/sdd/constitution.md` because it breaks in CI, on a single-repo clone and on another machine's layout.
- D2 Shared rules are named by prefix: the workspace document's rule titles become `<name>/<title>` (`name` defaults to `W`), so the existing longest-match in `citedRule` keeps working with no new matcher. Rejected: an ambiguity error for a bare name that matches both scopes, because a prefixed title cannot collide with a repo title, so the case cannot happen.
- D3 A missing lock fails only `finish-propose`; a modified or old lock only warns, and only when it carries a header. Rejected: failing every command on a missing lock, because `change new` and `constitution show` must still work on a fresh clone before any tool has written the lock. Rejected: warning on a headerless lock, because a hand-kept file is a supported way to use the seam and a standing warning would nag every such user. Rejected: a hub round trip to decide "stale", because the CLI never uses the network (Q8); staleness is the header's own `fetched` age against `max_age`.
- D4 The CLI does not offer `--scope workspace` on `constitution propose` or `accept`. Accepting a proposal into the shared rules means writing to the hub checkout, which belongs to the tool that manages it (Deferred). Rejected: appending to the lock, because the next refresh would overwrite it.

## Risks

- An older qrtx ignores the unknown `workspace:` key and silently drops the shared rules from plan checks → document the minimum version in `docs/workspace-lock.md`, and have the managing tool write that version in the lock header.
- A half-written lock with a header (the writing tool killed midway) → the hash in the header will not match the body, so the reader warns (S5); the writing tool writes the lock atomically (Deferred).
- A hand-edited lock with a header drifts from the hub → the warning in S5; a refresh by the managing tool restores it.

Deploy: ship this reader in a qrtx release first; the tool that writes locks ships after, and repos add `workspace:` to `.sdd.yaml` last. Old binaries keep working through the window (they ignore the key).

Rollback: revert the commit. Repos that already hold `workspace:` and a lock keep working, with the shared rules no longer checked; the lock file stays on disk and nothing is lost.

## Observed

- `ConstitutionFiles` in `src/core/constitution.go` reads the `constitution:` list of the repo's `.sdd.yaml` (or `sdd/constitution.md`), joins each path onto `repoRoot`, and errors when a listed file is missing.
- `citedRule` in `src/core/constitution.go` matches a plan bullet against every loaded rule by full title or `ruleKey` (the text before `:`, ` — ` or ` - `), and is meant to keep the longest match, but it compared the matched name's length with the length of the best rule's whole title (`len(name) > len(best)`), so a longer name could lose to a shorter one; task 1.5 fixes that. Two files that both hold a "Rule 1" cannot be told apart today. With a prefixed title such as `qrtx/Rule 1`, `containsWord` still matches the bare `Rule 1` inside it (`/` is not a word byte), and the longer name must win, which is what D2 relies on.
- `validateConstitutionSection` in `src/core/constitution.go` is called from `src/core/finish.go:50` and returns an error for a missing section or a line naming no rule; it returns nil early when no document loads.
- `src/core/finish.go:34-38` already prints `warning:` lines to stderr for the whole-suite Validate check, so a warning does not change the exit code.
- `AcceptProposal` in `src/core/constitution_queue.go:194` appends `## Rule N: …` to `files[0]` of `ConstitutionFiles`, so while the lock is not in that list it cannot be written.
- `ProposeRule` in `src/core/constitution_queue.go:124` compares a proposal title with every loaded rule.
- `LoadConstitution` is also called by `src/core/change.go:80` (the new plan's Constitution hint), `src/core/propose_context.go:197` and `src/core/review.go:100`.
- `RepoConfig` in `src/core/repoconfig.go` is decoded with plain `yaml.Unmarshal` (line 114, no `KnownFields`); the `constitution` key is a list of strings; the constitution usage is in `src/core/cli/cli.go:24`.
- `IsProject` in `src/core/verify.go` treats a folder holding `.sdd.yaml` as a project, so a repo with `workspace:` stays one.
- `syncScope` in `src/core/sync.go` falls back to `path:<root>` outside git; no change needed here.
- An Orca task folder keeps a `.orca-task-folder.json` that lists its member repos with absolute paths and inode fields; it belongs to Orca and is per machine, so it is at most a one-time import source for the managing tool.
- `changelog.d/README.md` requires one fragment per change, named `changelog.d/<slug>.md`.

## Assumptions

- The shared rules live in a hub repository the team chooses; the managing tool maintains its manifest and workspace constitution.
- Repos are identified by remote URL plus a mount name in the managing tool's manifest, never by an absolute path.
- Older binaries ignore `workspace:` without an error (the decoder is not strict).
- The default `max_age` is 30 days (`720h`); a team can change it in `.sdd.yaml`.
- Workspace rules come before repo rules in listings, and a repo may add rules but not waive a shared one; waivers are a later feature of the managing tool.

## Non-goals

- No licence check, notice or key reading in this repository; the managing tool owns whatever it needs.
- No manifest, `workspace` command, hub sync, Orca import or hub write in this repository.
- No waiver of a shared rule by a repo.
- No change to `constitution propose`/`accept` flags (D4).

## Deferred

- `workspace-manifest` (managing tool, outside this repository): the hub's manifest of repos, `workspace list|add|sync|status|import-orca`, writing each repo's lock atomically with the header this change defines, proposals into the hub, claims keyed by manifest name, waivers.

## Tasks

- [x] 1.1 answered: the managing side is a team-membership feature and stays out of this repository.
- [x] 1.2 answered: this repository gets a small seam only.

### Phase 1 Lock layer: config, loader, prefixed names, show accepted

- [x] 1.3 In `src/core/repoconfig.go` Add a new workspace block to `RepoConfig` (yaml key `workspace`) with a name, a lock path and a maximum age, default the name to `W`, the lock to the file named in D1 and the age to 720h, and reject a name holding anything but letters, digits, underscore or hyphen, and in `src/core/workspace_lock_test.go` add `TestWorkspaceLockConfig`; verify: `go test -run TestWorkspaceLockConfig ./src/core`; covers S8
- [x] 1.4 In the new file `src/core/workspace_lock.go` Add `ParseWorkspaceLock` (an optional first line holds the name, hub, commit, a sha256 of the body and the fetched time in an HTML comment, body after it) and `WorkspaceLockStatus` returning ok, missing, modified, stale or unchecked (no header) with the message, and in `src/core/workspace_lock_test.go` Add `TestWorkspaceLockParseAndStatus`; verify: `go test -run TestWorkspaceLock ./src/core`; covers S5
- [x] 1.5 In `src/core/constitution.go` Add `Scope` (JSON key scope, omitted when empty) to `ConstitutionDoc`, and make `LoadConstitution` append the lock as a workspace document with every rule titled name-slash-title, leaving `ConstitutionFiles` and `AcceptProposal` unchanged, and in `ProposeRule` (`src/core/constitution_queue.go:124`) strip the name prefix of a workspace rule before the title comparison, make `citedRule` in `src/core/constitution.go` compare the length of the matched name (it compared the rule's whole title, so a longer name could lose), and in `src/core/workspace_lock_test.go` Add `TestWorkspaceConstitutionLoad`, `TestWorkspaceConstitutionCite`, `TestWorkspaceConstitutionAccept` and `TestWorkspaceConstitutionPropose`; verify: `go test -run TestWorkspaceConstitution ./src/core`; covers S1,S2,S3,S6,S7,S9
- [x] 1.6 In `src/core/cli/` make `constitution show` print the scope and lock path, and `warning:` lines for a modified or stale lock, and in the new file `src/core/cli/workspace_test.go` Add `TestConstitutionShowWorkspace`, with a case that runs with no licence file, no git on PATH and no network; verify: `go test -run TestConstitutionShowWorkspace ./src/core/cli`; covers S1,S7,S8

### Phase 2 Gate and docs: finish-propose fails on a missing lock, warns otherwise accepted

- [x] 2.1 In `src/core/constitution.go` make `validateConstitutionSection` return an error naming the lock path when the status is `missing`, checked before its early return for a repo with no documents, in `src/core/finish.go` print `warning:` lines for modified and stale locks, and in `src/core/cli/cli.go` print the missing, edited or stale warning from `change new`, `propose-context`, `review-packet` and `constitution show` and carry on (the core functions have no stderr), and in `src/core/workspace_lock_test.go` Add `TestWorkspaceGateFinish` and in `src/core/cli/workspace_test.go` Add `TestWorkspaceGateChangeNew`; verify: `go test -run TestWorkspaceGate ./src/core ./src/core/cli`; covers S4,S5
- [x] 2.2 In the new file `docs/workspace-lock.md` write the lock header, the minimum qrtx version and the rule-naming contract, Add the workspace row to the table in `docs/config.md`, and Add the new file `changelog.d/workspace-constitution-hub.md`; verify: `scripts/changelog-collect.sh --check`; covers S5

## Validate

- [x] V1.1 `go test -run TestWorkspaceLock ./src/core`; covers S5,S8
- [x] V1.2 `go test -run TestWorkspaceConstitution ./src/core`; covers S1,S2,S3,S6,S7,S9
- [x] V1.3 `go test -run TestConstitutionShowWorkspace ./src/core/cli`; covers S1,S7,S8
- [x] V2.1 `go test -run TestWorkspaceGate ./src/core ./src/core/cli`; covers S4,S5

## Constitution

- C1 Rule 1 → this plan lives in this repository, and the work of the managing tool is named under Deferred as a dependency, not written as task lines here.
- C2 Rule 2 → the plan, the code in tasks 1.3 to 2.2 and the archive land on one branch in one pull request.
- C3 Rule 3 → every Validate line is a `-run` filter on one package (`./src/core` or `./src/core/cli`).
- C7 Rule 7 → one go-ahead covers scope, the implementation session, push, PR and accepting both phases; a changed Decision (D1 to D4) or a wider scope voids it.
- C8 Rule 8 → this change adds no credential and reads none; Non-goals keep any licence handling out of this repository.

## Review

- R1 A5 hint `omitempty-vs-presence` points at a field named `key` in `src/core/sync.go:50`, from the word "key" in "no `workspace:` key" → not a conflict because no struct field named `key` is involved; `scope` is omitted when empty on purpose, so repo documents keep their old JSON (Q7, S7).
- R2 D1,Q4 hint `uncited-callers`: `LoadConstitution` is also called by `src/core/change.go:80`, `src/core/propose_context.go:197` and `src/core/review.go:100` → not a conflict because the loader never errors on a missing lock (the status is a separate call), so those commands still run; task 2.1 adds the missing-lock warning to each of the three, and `change.go:80` lists the lock path in the new plan's Constitution hint only when the lock loads, which is wanted. A bad `workspace.name` is a config error for all three, as any other bad `.sdd.yaml` key is.
- R3 Q4,S4 `validateConstitutionSection` returns nil early when no documents load, so a repo with no constitution of its own and a missing lock would pass `finish-propose` → task 2.1 checks the lock status before that return, and S4 says so.
- R4 Q9 `ProposeRule` at `src/core/constitution_queue.go:124` compares a proposal title to every loaded rule, and a prefixed `qrtx/Rule 4: …` would not match the bare title → task 1.5 strips the prefix there, with Q9 and S9.
- R5 Q5,S5,D3 a standing warning on a headerless lock would nag users of the hand-kept file → Q5, S5 and D3 now say a headerless lock loads silently, and only a headed lock is hash and age checked.
- R6 Q4,S4 `change new` was promised a warning with no task and no test → task 2.1 now covers `change.go` and adds `TestWorkspaceGateChangeNew`.
