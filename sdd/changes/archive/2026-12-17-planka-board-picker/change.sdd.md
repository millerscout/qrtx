```change
name: planka-board-picker
status: complete
packages: []
issues: []
```

## Why

`qrtx tracker setup planka` asks for "Planka board id (the number in the board's URL)" (`src/core/cli/setup.go:224`). The user has to open Planka, open the board, and copy a 19-digit id out of the address bar. Planka already knows which boards the key can see, so setup should list them and let the user pick one by typing a few letters, as `tracker setup kaneo` now does for projects (change `kaneo-project-picker`, merged in #224).

Approach: reuse what that change built. The optional `list_places` op, the numbered filter picker (`pickPlace`) and the throwaway credential directory already exist; this change adds the Planka half (the plugin answering `list_places`) and generalises the Kaneo-only setup helper so both backends share it.

## User request

The deferred follow-up of `kaneo-project-picker`: "Planka: the same list for `--board`, using the same `list_places` op." In the thread the user asked, for Kaneo: "list the available projects so user could select (with search) instead of asking the id of the project", with a numbered list plus filter, every auth route, and a branch of its own. Then: "plan the planka-board-picker follow-up".

## Acceptance

- On a terminal, `qrtx tracker setup planka --url <url> --token-env <VAR>` with no `--board` prints the boards the key can see as `project / board` lines, and typing part of a name narrows the list; typing a number picks that board and setup goes on exactly as if `--board <id>` had been given.
- The list works for a key bound by env, command or keychain. `--oidc-helper` and `--login-issuer` are accepted by `planSetup` for Planka, but the Planka plugin does not declare the `bearer` auth scheme, so core refuses those bindings for every Planka op, the listing included: setup prints that reason and asks for the id as below (apply found this; the plan had assumed the token would travel as `X-Api-Key`).
- `--board <id>` skips the list and makes no extra request. Without a terminal, a missing `--board` still fails with `missing --board`.
- When the list cannot be fetched (key refused, server unreachable, older plugin, no board listed), setup says why in one line and asks for the board id as before; it never fails because of the list.
- Nothing is written to `credentials.yaml`, `oidc.yaml`, `login.yaml` or `.sdd.yaml` by the listing step, and no secret value is printed or stored.
- Each listed board shows the key's role on it (editor, viewer, or no membership), because qrtx can only write cards on a board where the key's user is an editor.
- `tracker setup kaneo` behaves exactly as it did before this change.

## Requirements

- Q1 `tracker setup planka` SHALL offer the boards the bound credential can see as a filterable numbered list when `--board` is missing on a terminal.
- Q2 The listing SHALL work through the key the user described (env, command, keychain) without writing it to the user's credential files first, and SHALL fail with the reason, never write, for the OIDC and login bindings the Planka plugin cannot use.
- Q3 `--board`, a non-terminal run and every list failure SHALL behave as they do today (flag wins with no request; error `missing --board`; typed prompt).
- Q4 The Planka plugin SHALL accept a config with a `url` and no `board` for `list_places` alone, and SHALL refuse every other op in that case with the `invalid` error it returns today.
- Q5 The Planka list SHALL contain only boards the credential can see, labelled with their project, and SHALL show the key's role on each.
- Q6 The Kaneo picker and every other backend SHALL be unchanged by the sharing of the setup helper.

## Scenarios

- S1 (Q1) WHEN setup runs on a terminal with `--url`, `--token-env` and no `--board` and the key sees two projects with three boards THEN the output lists three `project / board` lines numbered 1 to 3 and typing `2` continues setup with that board's id in `.sdd.yaml` and the credential scope.
- S2 (Q1) WHEN the user types `bill` at the board prompt THEN only boards whose project, name or id contain `bill` (case-insensitive) are listed, renumbered from 1, and typing a number then picks from the filtered list.
- S3 (Q2) WHEN the host is bound by `--oidc-helper` THEN the listing fails with core's reason (the plugin does not declare the `bearer` scheme), setup prints `could not list the boards (…); enter the board id instead`, and the real `oidc.yaml` and `credentials.yaml` are unchanged.
- S4 (Q2) WHEN `--login-issuer` is given and nobody has run `qrtx tracker login` THEN setup prints the reason (no `qrtx tracker login` hint, since signing in cannot help a plugin without the `bearer` scheme) and asks for the board id.
- S5 (Q2) WHEN the listing step ends, by success, failure or interrupt THEN the throwaway credential directory is removed, and it held only references (env var name, command, keychain name), never a value.
- S6 (Q3) WHEN `--board <id>` is given THEN the fake Planka records no `GET /api/projects` request from setup.
- S7 (Q3) WHEN setup has no terminal and no `--board` THEN it exits with `missing --board` and makes no list request.
- S8 (Q3) WHEN the key is refused (401), the server is down, the plugin is older and does not declare `list_places`, or the key sees no board THEN setup prints one line naming the reason and asks for the id as before, and exit code and files are what a typed id would give.
- S9 (Q3) WHEN the list holds a board whose id is not all digits THEN it is left out, because setup rejects such an id anyway.
- S10 (Q4) WHEN the plugin gets `list_places` with a config that has a `url` and no `board` THEN it answers with the boards the key can see; a wrong key gets the `auth` error.
- S11 (Q4) WHEN the plugin gets any other op except `capabilities` with a config that has no `board` THEN it returns the `invalid` error it returns today, makes no request, and `capabilities` still reports the host and declares `list_places`.
- S12 (Q5) WHEN the key's user is an editor of one board, a viewer of another and has no membership on a third THEN the list labels each `<project> / <board>` and its detail names `editor`, `viewer` or `no membership`; boards the key cannot see are absent.
- S13 (Q6) WHEN `tracker setup kaneo` runs through the same scripted cases as before this change THEN every output and file is identical, and no other backend is sent `list_places`.

## Decisions

- D1 Generalise `pickKaneoProject` and `listKaneoPlaces` in `src/core/cli/setup_places.go` into one `pickPlace` driven by a small `placeSource` value (backend name, noun, token prompt, whether keyless is allowed, the message an older plugin gives) and make the Kaneo and Planka cases of `planSetup` each pass theirs. Rejected: a second `pickPlankaBoard` copy because the throwaway-directory and credential-reading code is the delicate part (Rule 8), and a copy would have to be fixed twice.
- D2 The plugin reads `GET /api/projects` once, which in Planka v2 returns `items` (projects) and `included.boards` and `included.boardMemberships` (the current user's), and joins them in memory. Rejected: one request per project (`GET /api/projects/<id>`) because the single call already carries every visible board and a per-project loop adds requests for no data.
- D3 Each place is labelled `<project> / <board>` with the detail `<board id> <role>`, the role taken from the current user's board membership (`editor`, `viewer`) or `no membership` when none exists (an admin sees shared projects' boards without one). Boards are listed whatever the role. Rejected: hiding boards that are not editable because a board would then silently be missing from the list, and the user can still want read-only setup or fix the membership; the role is shown so the choice is informed.
- D4 The plugin follows the Kaneo pattern: `Init` accepts an empty board, the HTTP client is opened lazily (scope `*` when listing), one `Ready()` guard in the kit dispatch refuses every op but `capabilities` and `list_places`, and `Capabilities` reports the host when no client exists. `Ready()` returns the exact message `Init` returns today for a bad board (`tracker.config.board "" must be a Planka board id`), so an older plugin and a refused op read the same. Rejected: a per-op board check because the provider has many ops (`planka.go` get, create, update, transition, comment) and a missed site would build `/api/boards//...` requests.
- D5 An older Planka plugin is recognised by its own `must be a Planka board id` message and setup says to run `qrtx plugin update`. Rejected: matching on any `invalid` error because that would blame the plugin for an unrelated bad URL.
- D6 Keyless listing is not offered for Planka. `planSetup`'s Planka case does not accept `--keyless` (it still requires a token), so the picker uses the same condition for asking for the token. Rejected: allowing a keyless list because setup would then fail later at its real token prompt, after the user picked a board.
- D7 Ids that are not all digits are left out of the list. Rejected: listing them because `planSetup` refuses them (`--board … must be a Planka board id (digits)`) right after the pick.

## Risks

- The `GET /api/projects` shape comes from the Planka `v2.3.1` source (the version `examples/planka` runs), not from a live server → the fake follows that source, the S8 failure path is the safety net for a mismatch, and a manual run against `examples/planka` (not part of this change's checks) would settle it.
- Sharing the helper could change the Kaneo picker → the existing `TestSetupPicker*` and `TestListPlacesNotSent` tests run unmodified (S13) and are a Validate line.
- Planka accepts only its own API key in `X-Api-Key` (`APIKeyAuth`) and the plugin declares no `bearer` scheme, so OIDC and login bindings cannot list → the listing fails on the S8 path with core's reason and setup asks for the id (found in apply; S3 and S4 pin it).
- A Planka with many projects returns a large body → one request, read once, and the picker already pages at 20.

Deploy: ship `qrtx-tracker-planka` and core in one release; an old plugin with a new core does not declare `list_places` and setup uses the typed prompt, and a new plugin with an old core is never sent the op.

Rollback: n/a (nothing persists; reverting the commit restores the typed prompt, and the throwaway directory is removed after each use).

PRs: one for the change

## Observed

- `src/core/cli/setup.go:219-240` the Planka case asks `--url`, then `--board` ("Planka board id (the number in the board's URL)"), rejects a non-digit id, then asks for the token env; it does not look at `p.bind.Keyless`.
- `src/core/cli/setup.go:252-259` the Kaneo case already calls `pickKaneoProject` when `--project` is empty and `isTerminal()`, and falls back to `need`.
- `src/core/cli/setup_places.go` holds `pickKaneoProject`, `listKaneoPlaces` (plugin name `kaneo`, the `must be a Kaneo project id` marker and the Kaneo wording are hard-coded), `writePlacesBindings` and `setEnv`; only the first two are Kaneo-specific.
- `src/qrtx-tracker-planka/provider/planka.go:48-77` `Init` rejects an empty board and builds the client with `kit.NewClient(c.URL, board, …, APIKeyAuth)`; `planka.go:80-94` `Capabilities` declares seven ops and no `list_places`, and reports no `Host`.
- `src/qrtx-tracker-kaneo/provider/kaneo.go:94-142` `Init`, `openClient` and `Ready` are the pattern D4 copies; `src/qrtx-kit/provider.go` has the `Placer` and `Readier` interfaces already.
- `src/qrtx-tracker-planka/provider/fakeapi/fakeapi.go:213-232` `handle` rejects any path with fewer than three parts and reads `parts[2]` as the id, so `GET /api/projects` (two parts) needs its own branch; the fake serves one board only and has no project or board-list route.
- Planka `v2.3.1` source (`plankanban/planka`, `server/api/controllers/projects/index.js`): `GET /api/projects` returns `{items: [project…], included: {boards, boardMemberships, …}}`. An admin gets every shared project's boards; any other user gets the projects of boards they are a member of. `BoardMembership` has `role` `editor` or `viewer`, and `Board` has `projectId` and `name`. Read from source, not run. The memberships are the current user's only (`BoardMembership.qm.getByUserId(currentUser.id)` in the same controller), so the role shown is the key's own.
- Apply: core refuses any OIDC or login binding for a plugin that does not declare `bearer` or `gateway` (`src/core/tracker_exec.go:321,358`), and the Planka plugin declares neither, so those routes cannot list; `src/core/cli/setup_places.go` adds the `qrtx tracker login` hint for Kaneo only.
- `docs/providers.md:449-464` and `examples/planka/README.md:47-50` tell the user to copy the board id from the URL; `docs/tracker-protocol.md:73` says `list_places` runs with "a Kaneo `url` with no `project`".
- `src/core/docs_kaneo_sso_test.go` holds `TestDocsKaneoProjectPicker`, the pattern for the docs check.
- `qrtx constitution show` lists nine rules; Rules 1, 2, 3, 4, 5, 8 and 9 touch this plan.

## Assumptions

- The key used for setup is a Planka API key, sent as `X-Api-Key`; a key that cannot list gets the S8 path.
- The plugin and core ship in one release, as they do today.
- 20 entries per page (the shared picker) is readable for boards too.
- A board id from the list is the same id the URL shows (`/boards/<id>`).

## Non-goals

- No arrow-key picker; no change to the shared picker's wording or paging.
- No listing on GitHub or Jira, and no change to `qrtx init` beyond what `tracker setup planka` prints (`init --tracker planka` runs the same setup, `setup.go:829`).
- No running against a live Planka; the fake follows the v2.3.1 source.
- No change to which Planka auth routes `planSetup` accepts, and no `bearer` scheme for the Planka plugin: making OIDC and login work for Planka is a separate change.

## Deferred

- None. A Jira project picker would be a separate change if wanted; it is not asked for here.

## Tasks

### Phase list_places op in the Planka plugin
{: id="phase-01" status="accepted" file="phases/01-list-places-op.md"}

### Phase shared picker and Planka setup
{: id="phase-02" status="accepted" file="phases/02-setup-picker.md"}

### Phase docs and changelog
{: id="phase-03" status="accepted" file="phases/03-docs.md"}

## Validate

- [ ] V1.1 `go test ./src/qrtx-tracker-planka/provider -run 'TestListPlaces|TestEmptyBoardRefused'` covers S10,S11,S12
- [ ] V1.2 `go test ./src/core/cli -run 'TestSetupPlankaPicker(List|Filter|Skip)'` covers S1,S2,S9
- [ ] V1.3 `go test ./src/core/cli -run 'TestSetupPlankaPicker(Routes|TempFiles)'` covers S3,S4,S5
- [ ] V1.4 `go test ./src/core/cli -run 'TestSetupPlankaPicker(Fallback|Flag|OldPlugin)'` covers S6,S7,S8
- [ ] V1.5 `go test ./src/core/cli -run 'TestSetupPicker|TestListPlacesNotSent'` covers S13
- [ ] V1.6 `go test ./src/core -run 'TestDocsPlankaBoardPicker'` covers the docs wording (S1)

## Constitution

- C1 Rule 1: sdd plans with sdd → planned in `sdd/changes/planka-board-picker/` and passes `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → task 3.3 archives the change on the same branch.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter.
- C4 Rule 4: Edit tool, no chained edit and test → each task edits with the Edit tool and runs its check as a separate command.
- C5 Rule 5: long runs in the background → the full `./src/...` run after phase 2 goes in the background.
- C6 Rule 8: credentials saved by reference, never by value → D1 shares the throwaway-directory code, and S5 proves the files hold references only and are removed.
- C7 Rule 9: sync the base before the PR → task 3.3 runs `qrtx change sync-base` after the archive.
- C8 Rule 7: one go-ahead per change between plan and PR → the user's accept of this plan is the one go-ahead; it must name push and PR, or be asked once naming both, and a changed Decision voids it.

## Review

- R1 A2,S3,K3 Planka's client sends every credential as `X-Api-Key` (`planka.go:44`) and the plugin declares no `bearer` scheme → apply showed core refuses OIDC and login bindings for Planka (`does not declare the "bearer" auth scheme`), so A2, Q2, S3, S4 and K3 now say the listing fails with that reason and setup asks for the id; Non-goals names a Planka `bearer` scheme as a separate change.
- R2 K1,S10,S12 the fake's `handle` rejects paths under three segments (`fakeapi.go:217-221`), so `GET /api/projects` cannot be served as it stands → task 1.2 already adds a branch in `handle` for the two-part path before the id is read; not a new conflict.
- R3 D4,D5,S11 `Init` rejects an empty board with a fixed message that D5 matches on → D4 now says `Ready()` returns the same message.
- R4 D6 `--keyless` and `--login-google-iap` apply to Kaneo only (`setup.go:156`), so the Planka token condition needs no keyless case → not a conflict because D6 already says so.
- R5 D1,A1 the Planka case calls `need(--board)` before any picker → not a conflict because task 2.2 puts `pickPlace` ahead of it.
- R6 D5,S8 an older plugin fails `Init` on the empty board at `capabilities`, so the probe returns the `must be a Planka board id` error → not a conflict because D5 matches that message.
- R7 Rule 6, Rule 7 Rule 7 had no C line → C8 added; Rule 6 not a conflict because task 3.3 archives the change folder.
- R8 .claude/skills hint (cli.go, skills_refresh.go, docs_workflow.go, projects.go) skill installation code does not touch setup or the Planka provider → not a conflict because the plan edits none of it.

## Gaps

- G1 Validate V1.5 `-run TestSetupPicker` is an unanchored pattern and does not match `TestSetupPlankaPicker*`, so it runs only the Kaneo tests as S13 needs → none: V1.2 to V1.4 name the Planka tests separately.
- G2 Scenarios no scenario covers the real Planka against `examples/planka` → deferred: Non-goals and K1 name it; a manual run is the follow-up, not a task.
- G3 Observed the Planka `v2.3.1` source was read for the shape of `GET /api/projects` but its `Board` has no archive flag → none: Planka v2 has no archived boards, so nothing is filtered.
- G4 Tracker the card for this change could not be created (Kaneo at localhost:5173 was down) → none: not a plan gap; run `qrtx tracker card planka-board-picker` once Kaneo is up.
