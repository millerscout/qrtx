```change
name: kaneo-project-picker
status: complete
packages: []
issues: []
```

## Why

`qrtx tracker setup kaneo` asks for "Kaneo project id (in the project's URL)" (`src/core/cli/setup.go:236`). The user has to open Kaneo, find the project, and copy a opaque id out of a URL. Kaneo already knows the projects the key can see, so setup should list them and let the user pick one by typing a few letters.

Approach: a new optional tracker op, `list_places`, that the Kaneo plugin answers by calling Kaneo's own list endpoints. Core calls it during setup, with the binding the user just described (key, OIDC helper, login or keyless) held in a throwaway directory, so nothing is written to the real credential files before the user has chosen. The list is a numbered list with type-to-filter, read through the same line prompt setup already uses.

## User request

"would be nice if we list the available projects so user could select (with search) instead of asking the id of the project (kaneo)". Answers in this session: a numbered list with filter (no arrow-key TUI); the change works for every auth route, not only a plain key; it is planned on its own branch.

## Acceptance

- On a terminal, `qrtx tracker setup kaneo --url <url>` with a key bound and no `--project` prints the projects the key can see as `workspace / project` lines, and typing part of a name narrows the list; typing a number picks that project and setup goes on exactly as if `--project <id>` had been given.
- The same holds when the host is bound by `--oidc-helper`, `--login-issuer` (after `qrtx tracker login`) or `--keyless` with a gateway.
- `--project <id>` skips the list and makes no extra request. Without a terminal, a missing `--project` still fails with `missing --project`.
- When the list cannot be fetched (refused key, unreachable server, older plugin, nothing listed), setup says why in one line and asks for the project id as before; it never fails because of the list.
- Nothing is written to `credentials.yaml`, `oidc.yaml`, `login.yaml` or `.sdd.yaml` by the listing step, and no secret value is printed or stored.

## Requirements

- Q1 `tracker setup kaneo` SHALL offer the projects the bound credential can see as a filterable numbered list when `--project` is missing on a terminal.
- Q2 The listing SHALL work through the binding the user described (env, command, keychain, OIDC helper, login, keyless) without writing it to the user's credential files first.
- Q3 `--project`, a non-terminal run and every list failure SHALL behave as they do today (flag wins with no request; error `missing --project`; typed prompt).
- Q4 The new `list_places` op SHALL be optional and invisible to every other command and plugin: a plugin that does not declare it is never sent it.
- Q5 The Kaneo plugin SHALL list only what the credential can read and SHALL treat an empty project as valid for this op alone.
- Q6 The picker SHALL read only through the line prompt (`ask`/`promptIn`) so it is testable and never needs raw mode.

## Scenarios

- S1 (Q1) WHEN setup runs on a terminal with `--url`, `--token-env` and no `--project` and the key sees two workspaces with three projects THEN the output lists three `workspace / project` lines numbered 1 to 3 and typing `2` continues setup with that project's id in `.sdd.yaml` and the credential scopes.
- S2 (Q1) WHEN the user types `bill` at the project prompt THEN only entries whose workspace, name, slug or id contain `bill` (case-insensitive) are listed, renumbered from 1, and typing a number then picks from the filtered list.
- S3 (Q1) WHEN the filter matches nothing THEN setup says so and asks again; an empty line or end of input ends the prompt with `missing --project` after offering to type the id.
- S4 (Q1) WHEN more than 20 entries match THEN the first 20 are shown with a `+N more, type to narrow` line.
- S5 (Q2) WHEN the host is bound by `--oidc-helper`, or by `--login-issuer` with a stored login, or by `--keyless` THEN the list is fetched through that route and the real `oidc.yaml`, `login.yaml` and `credentials.yaml` are unchanged by the listing.
- S6 (Q2) WHEN `--login-issuer` is given and nobody has run `qrtx tracker login` THEN setup prints that the list needs a login (`qrtx tracker login <host>`) and asks for the project id.
- S7 (Q3) WHEN `--project proj1` is given THEN the fake Kaneo records no `GET /api/workspace` or `GET /api/project` request from setup.
- S8 (Q3) WHEN setup has no terminal and no `--project` THEN it exits with `missing --project` and makes no list request.
- S9 (Q3) WHEN the key is refused (401 or 403), the server is down, the plugin is older and does not declare `list_places`, or the key sees no project THEN setup prints one line naming the reason and asks for the id as before, and exit code and files are what a typed id would give.
- S10 (Q4) WHEN `qrtx tracker check`, `list` or any other command runs against a Kaneo plugin THEN no `list_places` request is made, and the GitHub, Jira, Planka and `file` backends are unchanged.
- S11 (Q5) WHEN the plugin gets `list_places` with a config that has a `url` and no `project` THEN it answers with the workspaces and projects the credential can read, archived projects left out; every other op with an empty project returns the `invalid` error it returns today.
- S12 (Q2) WHEN the listing step ends, by success, failure or interrupt THEN the throwaway credential directory is removed and held mode 0600 while it lived, and it holds only references (env var name, command, keychain name), never a value.
- S13 (Q6) WHEN the picker runs in tests THEN scripted lines on `promptIn` drive it through filter, number and end of input with no terminal dependency.

## Decisions

- D1 A new optional plugin op `list_places` returning `{"places":[{"id","label","detail"}]}`, declared in `capabilities.ops`, called only by setup. Rejected: core calling Kaneo's HTTP API directly because the repo keeps every tracker API call inside the plugin, and core would then need Kaneo's auth headers and gateway rules a second time.
- D2 Credentials for the listing come from a throwaway directory: setup writes the plan's binding (key reference, OIDC, login or keyless) with scope `*` into a 0600 temp dir and points `QRTX_CREDENTIALS`, `QRTX_OIDC` and `QRTX_LOGIN` at it for the one call, then removes it. For a host bound in two files (a key or keyless beside a gateway) the directory also holds the host's other slots, read from the real files and widened to `*`; the real files are only read. Rejected: writing the real files before the project is known because a cancelled setup would leave a half binding and Rule 8 wants nothing saved the user has not confirmed; rejected: a typed-id fallback for non-key routes because the user asked for every route.
- D3 Setup asks for the auth source before the project (url, then key/OIDC/login, then project). Rejected: keeping the current order because a token is needed to list; the final files and prompts are unchanged for scripted runs.
- D4 The picker is a numbered list with type-to-filter read through `ask`. Rejected: an arrow-key picker because it needs raw mode and a terminal dependency, and the user chose the numbered list.
- D5 Every list failure degrades to the existing typed prompt with one explanatory line. Rejected: failing setup because a convenience must not block the flow it replaces.
- D6 The plugin reads `GET /api/workspace` then `GET /api/project?workspaceId=<id>` (Kaneo source, `apps/api/src/workspace` and `project`), skips archived projects, and labels each place `<workspace name> / <project name>` with `slug` and the id as detail. Rejected: guessing from `GET /api/project/<id>` because there is no id yet.
- D8 One guard in the plugin's dispatch refuses every op except `capabilities` and `list_places` when the project is empty. Rejected: a check inside each op because model.go, relations.go and write.go each build their own `invalid()` errors and a missed site would send `/api/project/` requests.
- D7 The op is named `list_places`, not `list_projects`, and Planka's `--board` picker is deferred. Rejected: a Kaneo-only name because Planka has the same gap and would need a second op for the same shape.

## Risks

- Kaneo 2.50.0 may differ from the source I read for the list endpoints (the source read is the current main branch) → verify against the `examples/kaneo` instance in a manual step, keep the failure path (S9) as the safety net, and record the result in Observed when run.
- `QRTX_CREDENTIALS`, `QRTX_OIDC` and `QRTX_LOGIN` might not reach the plugin through the allowlisted environment, since core resolves keys itself → core reads the temp files in-process for its own minting (as it does for the real ones) and the test in V1.3 proves the real files are untouched.
- An empty project reaching an existing op → one guard in the provider and a test that every op other than `capabilities` and `list_places` still returns `invalid`.
- Moving the auth prompts before the project prompt changes the order scripted terminal sessions see → only flags were scripted before; prompt text is unchanged and `go test ./src/core/cli -run TestSetup` covers it.

Deploy: ship the plugin (`qrtx-tracker-kaneo`) and core together in one release; an old plugin with a new core simply does not declare `list_places` and setup uses the typed prompt, and a new plugin with an old core is never sent the op.

Rollback: n/a (nothing persists; reverting the commit restores the typed prompt, and the throwaway directory is removed after each use).

PRs: one for the change

## Observed

- `src/core/cli/setup.go:233-244` asks `--url`, then `--project` ("Kaneo project id (in the project's URL)"), then the token env, so the key is known only after the project.
- `src/core/cli/setup.go:48-58` `need` prompts through `ask` only when `isTerminal()`; otherwise it returns `missing <flag>`. Prompt tests drive `promptIn`.
- `src/qrtx-tracker-kaneo/provider/kaneo.go:104` `Init` rejects an empty project with `validID`; `kaneo.go:143` lists the ops the plugin declares.
- `src/qrtx-kit/credentials.go:229-236,258-290` credentials are keyed by host and checked against `scopes`; `*` is accepted; `QRTX_CREDENTIALS` (`credentials.go:67`), `QRTX_OIDC` (`oidc.go:53`) and `QRTX_LOGIN` (`login.go:61`) move each file.
- `src/core/tracker_exec.go:146-200,269-356` core mints the credential per op from the plugin's reported host and `cred_scope`.
- `src/qrtx-tracker-kaneo/provider/fakeapi/fakeapi.go` serves only `GET /api/project/<id>` and per-project routes; there is no workspace or project list route.
- Kaneo source (`usekaneo/kaneo`, `apps/api/src/workspace/index.ts` and `project/index.ts`): `GET /api/workspace` returns `[{id,name,slug,...}]`; `GET /api/project?workspaceId=<id>[&includeArchived=true]` returns `[{id,workspaceId,slug,name,...}]`. Read from the default branch, not from 2.50.0.
- Checked against the `v2.50.0` tag of `usekaneo/kaneo` (apply): `apps/api/src/workspace/index.ts` serves `GET /` (`listWorkspaces`, needs the key scope `workspace:read`, archived workspaces left out) and `apps/api/src/project/index.ts` serves `GET /?workspaceId=` (`listProjects`, archived left out unless `includeArchived`); both return plain arrays. A key without `workspace:read` gets 403, which is the S9 path. Not run against a live instance.
- Combined routes (apply): a keyless or key host with a gateway in `oidc.yaml` or `login.yaml` needs both files, so the throwaway directory also carries the host's other slots read from the real files (read only, scopes widened to `*`), see D2.
- Docs that tell the user to copy the id from the URL: `examples/kaneo/README.md` section 4 and `docs/providers.md`.
- `go.mod` has no terminal or TUI library, which fits D4.
- `qrtx constitution show` lists eight rules; Rules 1, 2, 3, 4, 5 and 8 touch this plan.

## Assumptions

- The key used for setup can read the workspace list; a key that cannot gets the S9 path.
- The plugin and core ship in one release, as they do today.
- 20 entries is a readable page for a terminal.

## Non-goals

- No arrow-key or full-screen picker.
- No change to `qrtx init` flows beyond what `tracker setup kaneo` already prints.
- No listing on Planka, GitHub or Jira.

## Deferred

- `planka-board-picker`: the same list for `--board`, using the same `list_places` op.

## Tasks

### Phase list_places op in the Kaneo plugin
{: id="phase-01" status="accepted" file="phases/01-list-places-op.md"}

### Phase picker in tracker setup
{: id="phase-02" status="accepted" file="phases/02-setup-picker.md"}

### Phase docs and changelog
{: id="phase-03" status="accepted" file="phases/03-docs.md"}

## Validate

- [ ] V1.1 `go test ./src/qrtx-tracker-kaneo/provider -run 'TestListPlaces|TestEmptyProject'` covers S11
- [ ] V1.2 `go test ./src/core/cli -run 'TestSetupPicker(List|Filter|Page|Empty)'` covers S1,S2,S3,S4,S13
- [ ] V1.3 `go test ./src/core/cli -run 'TestSetupPickerRoutes|TestSetupPickerTempFiles'` covers S5,S6,S12
- [ ] V1.4 `go test ./src/core/cli -run 'TestSetupPickerFallback|TestSetupPickerFlag|TestSetupPickerOldPlugin'` covers S7,S8,S9
- [ ] V1.5 `go test ./src/core ./src/core/cli -run 'TestListPlacesNotSent'` covers S10
- [x] V1.6 `go test ./src/core -run 'TestDocsKaneoProjectPicker'` covers the docs wording (S1)

## Constitution

- C1 Rule 1: sdd plans with sdd → planned in `sdd/changes/kaneo-project-picker/` and passes `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → phase 3 archives the change on the same branch.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter.
- C4 Rule 4: Edit tool, no chained edit and test → each task edits with the Edit tool and runs its check as a separate command.
- C5 Rule 5: long runs in the background → the full `./src/core/...` run after phase 2 goes in the background.
- C6 Rule 8: credentials saved by reference, never by value → D2 and S12: the throwaway files hold env names, commands and keychain names only, mode 0600, removed after the call.

## Review

- R1 K3 `invalid()` is also used by model.go:31,228,361 and relations.go:80,85,201 for unrelated input errors, and none of them checks the project is set, so a per-op guard would miss sites → D8 and task 1.2 put one guard in the dispatch wrapper before any op except `capabilities` and `list_places`, with `TestEmptyProjectRefused` calling every declared op.
- R2 D2,S5,S6 the login route caches by host and the real scope check reads the binding's scopes (`tracker_exec.go:362,369`), so a temp `login.yaml` with scope `*` passes the check and a stored login (kept per host) is found without a project → not a conflict because the token store is per host; an unlogged host fails in `mintLogin` and S6 handles it.
- R3 S12,D2 a deferred removal does not run when the user presses Ctrl-C mid-listing → task 2.3 removes the directory on `os.Interrupt` as well as by `defer`.

## Gaps

- G1 Validate V1.6 the docs assertion lives in `src/core/docs_kaneo_sso_test.go`, package `core`, not `cli` → applied: V1.6 and task 3.1 run `go test ./src/core -run TestDocsKaneoProjectPicker`.
- G2 Risks K1 the list endpoints come from the default branch, not Kaneo 2.50.0 → none: the failure path S9 covers a mismatch, and the manual check is named in K1.
- G3 Acceptance A2 the OIDC and keyless routes are proved against fakes only → deferred: `kaneo-bearer-oidc-verify-run` (backlog sdd-wtbeau) already owns running against a real OIDC Kaneo.
