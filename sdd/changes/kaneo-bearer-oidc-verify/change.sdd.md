```change
name: kaneo-bearer-oidc-verify
status: planning
packages: []
```

## Why

`kaneo-bearer-oidc` (#158) wrote the contract a Kaneo must meet to accept an IdP-issued OIDC token as `Authorization: Bearer`, and documented the helper and `login.yaml` (`as: bearer`) routes. It says no released Kaneo is known to accept one, and its D4 and Deferred left verification to this slug, "started when a Kaneo release accepts a token". Web research found no confirmed release that does (Kaneo has OIDC browser login and a device flow that issues Kaneo's own session bearer; sources were mostly third-party mirrors, so this is unverified either way).

So instead of waiting, this change ships a repeatable, opt-in probe that works now and again whenever a Kaneo version changes, plus a results table, and makes the docs wording move only on evidence. The probe is the existing read-only `qrtx tracker check` against a Kaneo bound by bearer; no new Go code. The first run may truthfully record `rejected` for stock Kaneo, which still closes "is it shipped yet" for that version.

Backlog item `file:sdd-hzczys` (added by PR #160) is not in this checkout, so the change was scaffolded with `qrtx change new`; the issue is named here for the archive step.

## User request

Plan `kaneo-bearer-oidc-verify` (planning only): a repeatable probe plus recorded results for whether a Kaneo accepts an IdP-issued OIDC token as `Authorization: Bearer`, so the Kaneo docs change only on evidence. Backlog `file:sdd-hzczys`.

## Acceptance

- `examples/kaneo/README.md` has a probe runbook: bind a Kaneo by bearer (helper or `login.yaml`), run `qrtx tracker check --json`, confirm which user Kaneo recorded, and classify the result as `accepted`, `rejected`, `accepted-but-wrong-user` or `unreachable`, with what to record (Kaneo version, issuer, audience, route, date).
- `docs/providers.md` (Kaneo section) has a "Verified against" table with columns version, date, route, outcome, and no real host, token or user in it.
- The sentence "no released Kaneo is known to meet it" and the "does not accept a token yet" wording change only in a change that records an `accepted` row with a Kaneo version; this change records what the probe found and leaves the wording alone otherwise.
- No new Go subcommand and no production code.

## Requirements

- Q1 The runbook SHALL let a reader probe a Kaneo with only `qrtx tracker check` (read-only by default) and name the outcome from observable output.
- Q2 The runbook SHALL define `accepted` as: the check passes AND the Kaneo-side record shows the token's user, so a pass that acts as the wrong user, or as no user, is never `accepted`.
- Q3 The docs SHALL keep the "not yet" wording unless an `accepted` row with a Kaneo version exists.
- Q4 The results table and any recorded output SHALL carry placeholders only: no real host, token, email or project id.
- Q5 The probe SHALL leave the existing behaviour alone: a rejected token still gives an `auth` error naming the binding or login after one replay, with no key fallback, and the key and gateway routes are untouched.

## Scenarios

- S1 (Q1) WHEN the probe runs against a stock Kaneo bound by bearer and Kaneo answers 401 THEN `qrtx tracker check --json` exits non-zero with a failed `list_issues` row (`capabilities` makes no Kaneo call and always passes; `create_issue` also fails with `--allow-writes`) whose error is `auth` naming the host and the `oidc.yaml` binding or the login, and the runbook classes it `rejected`; a 403 is also `auth` and `rejected`, but names no binding.
- S2 (Q1) WHEN the failed row's error has no `HTTP <n>` status (DNS, refused, timeout) THEN the runbook classes it `unreachable`; WHEN Kaneo answered with any other non-auth status (3xx, 404, 5xx, other 4xx) THEN it is `rejected` with the status noted.
- S3 (Q2) WHEN the check passes against a Kaneo that accepts the token and the runbook's follow-up step (`qrtx tracker check --allow-writes` on a throwaway project, then finding the task titled `qrtx tracker check <time>` and reading its creator or activity entry in Kaneo's UI or activity log, not the plugin's assignee field, which `check` clears and which is blank by design) shows the token's email or `sub` THEN the outcome is `accepted`.
- S4 (Q2) WHEN the check passes but Kaneo shows another user, or no user, THEN the outcome is `accepted-but-wrong-user`, it is recorded as a failure of the contract, and the docs wording is not relaxed.
- S5 (Q3) WHEN a reader greps `docs/providers.md` and `examples/kaneo/README.md` for OIDC "accepts/supports" statements about Kaneo THEN each (lines 183, 203, 217 of providers.md and 66, 91 of the README at proposal time) carries "not yet", "does not accept", "no released Kaneo is known" or "for a Kaneo that" unless the results table has an `accepted` row with a version.
- S6 (Q4) WHEN a reader reads the results table and the runbook examples THEN only `kaneo.example.com`, `idp.example.com`, `<audience>`, `<project id>`, `<kaneo version>` and `<date>` style placeholders appear, and recorded rows hold no token or email.
- S7 (Q5) WHEN the Kaneo tests and the docs tests run THEN `TestKaneoMintedToken`, `TestKaneoRejectedToken`, `TestKaneoGatewayHeaders`, `TestLoginMintRetry`, `TestOIDCRejectedAfterReplay`, `TestDocsCredentialHardening` and `TestDocsCredentialFollowups` still pass and "The Kaneo plugin declares `api_key`, `bearer` and `gateway`" is still present.

## Decisions

- D1 The probe is the existing `qrtx tracker check`, documented as a runbook. Rejected: a new Go subcommand (`qrtx tracker verify-bearer`), because `check` already exercises the auth path and a new command adds permanent surface for what is a one-off per Kaneo version.
- D2 `accepted` needs a Kaneo-side look at the acting user, done with `check --allow-writes` on a throwaway project (the test task's creator). Rejected: calling a read-only check a pass, because `check` reads capabilities and `list_issues` only, which proves the token was let in, not who Kaneo thinks it is; the contract's value is per-person audit. The write step is opt-in, on a throwaway project the reader names, and says so before it runs.
- D3 Four outcomes only: `accepted`, `rejected` (any answer from Kaneo that is not a success, status noted), `accepted-but-wrong-user`, `unreachable` (no HTTP status at all). Rejected: a per-status-code taxonomy or a fifth outcome for 5xx, because the next action differs only on these four and the status goes in the row's note.
- D4 Docs wording moves only with an `accepted` row that carries a Kaneo version, in the same change that adds the row; the one edit made without such a row is the pointer at `docs/providers.md:183` ("verified later by `kaneo-bearer-oidc-verify`" becomes "see Verified against"), which would otherwise name the change that just landed, and "does not accept a token yet" stays. Rejected: relaxing the wording on a single pass without a version, because a version-less claim cannot be re-checked and would drift as the contract text did.
- D5 Results live in a table in `docs/providers.md`, beside the contract, with the runbook in `examples/kaneo/README.md` section 5. Rejected: a new `docs/kaneo-verified.md`, for the same stale-file reason as `kaneo-bearer-oidc` D1.
- D6 No helper script: the runbook is four commands (bind, `check --json`, `check --allow-writes`, read the creator) and the classification is a table, so a wrapper would only hide the one manual step (reading Kaneo). Rejected: `examples/kaneo/verify-bearer.sh`, because it cannot do the Kaneo-side read and would give a false pass signal. Reopen only if the cold review finds the commands error-prone.
- D7 Table rows record a version string the reader types, not a detected one. Rejected: having qrtx read the Kaneo version, because the plugin declares no such call and adding one is production code.
- D8 This change does not run the probe against a real Kaneo; the table ships with the rows the author can honestly fill, and none are invented. Rejected: a placeholder `rejected` row for "stock Kaneo", because no real run backs it and a recorded row is a claim.

## Risks

- No known Kaneo release accepts an IdP JWT, so the first real run likely records `rejected` → the plan says so up front; `rejected` is a valid, useful row, and wording stays.
- A tester pastes a real token, email or host into a row → S6 and the runbook say to record placeholders and the classification only.
- `check --allow-writes` creates, moves and archives a test task on a real Kaneo → the runbook uses a throwaway project and states the writes before the step.
- Docs drift when Kaneo ships support → S5 greps the wording; a later change that adds an `accepted` row owns the update.

Deploy: n/a (documentation only; no binary, script or data moves).

Rollback: n/a (documentation only; revert the commit).

## Observed

- `src/core/tracker_open.go:186-232` `CheckTracker` runs `tracker.ConformanceWith` against the configured backend; a hosted backend is only read unless `allowWrites` is set, and `docs/tracker-protocol.md:219-220` documents `check` as read-only (capabilities, `list_issues`) and `--allow-writes` as also create, get, update, transition, comment. `qrtx tracker check --help` lists `check [--backend <name>] [--allow-writes] [--json]`.
- `docs/providers.md:183-203` holds the Kaneo bullet (declares `api_key`, `bearer`, `gateway`; "does not accept a token yet ... verified later by `kaneo-bearer-oidc-verify`"), the helper and signed-in bearer routes and "What Kaneo must accept"; no "Verified against" table exists (`grep -rn "Verified against" docs` finds nothing).
- `examples/kaneo/README.md:57-90` section 5 has the gateway, bearer and signed-in bearer routes and the line "Stock Kaneo does not accept a token yet".
- `src/core/tracker_docs_test.go:12,50` `TestDocsCredentialHardening` and `TestDocsCredentialFollowups` pin the Kaneo sentence (line 26 per the archived plan).
- Archived `kaneo-bearer-oidc`: D4 (this slug), Deferred (this slug, "starts when upstream ships"), S6 (grep rule that every OIDC "accepts/supports" hit carries "not yet", "does not accept" or "for a Kaneo that"), tests `bearer_test.go` `TestKaneoMintedToken`/`TestKaneoRejectedToken`, `login_mint_test.go` `TestLoginMintRetry`.
- `qrtx tracker list` in this checkout shows only `file:sdd-ytziv7`; `file:sdd-hzczys` (PR #160) is absent. `qrtx change propose-context --change kaneo-bearer-oidc-verify`: no overlap, no `existing_behaviour`, one `text` code hit (`src/core/change.go:79`) that is not relevant.
- Not checked: whether any released Kaneo accepts an IdP JWT, and the exit code of `tracker check --json` on a failed row (apply task 1.1 reads `src/core/` to confirm before the runbook states it).

## Assumptions

- No known Kaneo release accepts an IdP JWT; the first honest probe may record `rejected`. This is unverified in both directions.
- Kaneo shows a creator or acting user on a task, so the `--allow-writes` test task is enough to see the mapped user. If it does not, `accepted` cannot be reached from `check` alone and the runbook says to use Kaneo's activity log instead.
- `qrtx tracker check --json` prints its rows and exits non-zero when a row fails (read in `src/cli/tracker.go` by the reviewer; the runbook wording is re-checked against it at apply).
- Kaneo records a creator or activity entry for the test task; the plugin sends none (`src/qrtx-tracker-kaneo/provider/write.go` create body has no user), so this is Kaneo's own behaviour and unverified.
- The reader running the probe has a Kaneo and an IdP; without one this change ships the runbook and an empty table, which is the intended state.

## Non-goals

- Any change to Kaneo, a fork or a patch.
- A new Go subcommand, plugin call or version detection (D1, D7).
- Running the probe against a real Kaneo in this change (D8).
- Audience exchange (`login-audience-exchange`, already done) or any new `oidc.yaml` or `login.yaml` field.

## Deferred

- Closing `file:sdd-hzczys` (`qrtx tracker close`) happens at archive, once PR #160 has added it.

## Tasks

- [ ] 1.1 In `examples/kaneo/README.md` section 5 add "Verify a bearer route": bind with a helper or `login.yaml`, leave out of `credentials.yaml`, `qrtx tracker check --json`, then `qrtx tracker check --allow-writes` on a throwaway project and read the test task's creator in Kaneo; add the four-outcome table (S1 to S4 wording) and the "record" list (version, issuer, audience, route, date); state the exit behaviour after reading `src/core` and `src/core/tracker_cmd*.go` for what `check --json` prints on `auth`. verify: `grep -n 'Verify a bearer route' examples/kaneo/README.md`; `grep -c 'accepted-but-wrong-user' examples/kaneo/README.md`; covers S1,S2,S3,S4
- [ ] 1.2 In `docs/providers.md` Kaneo section add a "Verified against" table (`| Kaneo version | Date | Route | Outcome |`) with a one-line rule (D4) that the "not yet" wording changes only with an `accepted` row carrying a version, and a link to the runbook; add no invented row; change only the pointer on line 183 to "see Verified against" (D4); keep "does not accept a token yet" and "The Kaneo plugin declares `api_key`, `bearer` and `gateway`". verify: `grep -n 'Verified against' docs/providers.md`; `go test ./src/core -run 'TestDocsCredentialHardening|TestDocsCredentialFollowups'`; covers S5,S6,S7
- [ ] 1.3 Add `changelog.d/kaneo-bearer-oidc-verify.md` with a `### ` heading. verify: `head -1 changelog.d/kaneo-bearer-oidc-verify.md`; covers S6
- [ ] 1.4 Run the probe once if a Kaneo is available and add its row; otherwise leave the table empty and say so in the report. verify: manual (needs user: a Kaneo to probe); covers S1

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestDocsCredentialHardening|TestDocsCredentialFollowups'` covers S7
- [ ] V1.2 `go test ./src/qrtx-tracker-kaneo/provider -run 'TestKaneoMintedToken|TestKaneoRejectedToken|TestKaneoGatewayHeaders'` covers S7
- [ ] V1.3 `go test ./src/core -run 'TestOIDCRejectedAfterReplay|TestLoginMintRetry'` covers S7
- [ ] V1.4 manual: `grep -n -i 'accepts\|supports' docs/providers.md examples/kaneo/README.md` and check each OIDC hit in the Kaneo text against S5 and D4, covers S5
- [ ] V1.5 manual: read the new runbook and table; only placeholders, no token, email or real host, covers S1,S2,S3,S4,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/kaneo-bearer-oidc-verify/change.sdd.md` and passes `finish-propose` before any doc edit.
- C2 Rule 2: plan, code and archive in one PR → the plan stays a local commit; the first push carries plan, docs and archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters and one package each; V1.4 and V1.5 are greps and reads.
- C4 Rule 4: Edit tool, no chained edit and test → tasks 1.1 to 1.3 are applied with Edit and each verify runs in its own call.
- C5 Rule 5: Long test runs go in the background → all checks are filtered and take seconds.
- C6 Rule 6: No empty or useless folders → files are added only under `sdd/changes/kaneo-bearer-oidc-verify/` and `changelog.d/`, and D6 adds no script folder.

## Review

- R1 S2,D3,A1 `unreachable` for any non-auth failure would mislabel a Kaneo that answered 5xx or 400 (`src/qrtx-kit/http.go:284-303`) → S2 and D3: `unreachable` only when the error has no HTTP status; other non-auth answers are `rejected` with the status noted (chosen here, no user question: it changes no other scenario).
- R2 S1,Q5 a 403 maps to `auth` without the binding hint or replay (`http.go:150,292`) → S1 narrowed to 401; a 403 is `rejected` and names no binding.
- R3 M3,S1 `capabilities` makes no Kaneo call, so the failing row is `list_issues` (and `create_issue` with writes) → S1 names them; exit is non-zero with rows printed first.
- R4 D2,S3,Q2 the plugin sends no creator (`write.go:164-215`); `check` clears the assignee → S3 reads the creator or activity entry in Kaneo's UI by the task title `qrtx tracker check <time>`, blank assignee expected; the Kaneo behaviour stays in Assumptions as unverified.
- R5 A3,D4 the "verified later by this slug" pointer at `docs/providers.md:183` goes stale once this lands → D4 and task 1.2 change only that pointer.
- R6 S5 the phrase "no released Kaneo is known to meet it" matched none of S5's phrases → S5 adds it and names the lines.
- R7 Constitution and S7 → not a conflict because C1 to C6 match the rules, doc edits do not create folders, and the pinned sentence is at `docs/providers.md:182`.
