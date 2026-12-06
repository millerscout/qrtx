```change
name: kaneo-bearer-oidc
status: planning
packages: []
```

## Why

`kaneo-oidc-sso` made qrtx ready to send a verified OIDC token to Kaneo as `Authorization: Bearer`, and `tracker-login-pkce` added a signed-in route (`login.yaml`) that mints the same kind of token. What is missing for per-person audit without an API key is Kaneo itself: a stock Kaneo takes only its own key. That change belongs to the Kaneo project and cannot be made in this repository.

So the qrtx side is nearly finished. This change owns the three small things that remain in this repo: write down what Kaneo must accept (so the upstream request is concrete and testable), document the signed-in route for Kaneo beside the helper route, and keep the claims honest while no released Kaneo accepts a token. It plans no production code.

## User request

Plan `kaneo-bearer-oidc`, deferred from `tracker-credentials-federated` and `kaneo-oidc-sso`: Kaneo accepting a verified OIDC bearer token, with per-person audit and no API key. The Kaneo server change is upstream; work out what qrtx owns and what it depends on. What qrtx owns turned out to be docs in `docs/providers.md` and `examples/kaneo/README.md`.

## Acceptance

- `docs/providers.md` (Kaneo section) has a short "What Kaneo must accept" contract: what a verified token is, how it maps to a Kaneo user, what the audit trail then shows, and that the key route stays unchanged. It says plainly that no released Kaneo is known to do this.
- `docs/providers.md` and `examples/kaneo/README.md` show the bearer route two ways, a `helper` binding in `oidc.yaml` and a signed-in `login.yaml` host with `as: bearer`, with placeholders only, and say that stock Kaneo still needs the gateway route.
- Nothing about behaviour changes: a token Kaneo rejects still gives an `auth` error naming the binding or the login. The existing tests prove no key fallback for a helper host; for a login host that is an existing-behaviour assumption (the envelope is the same), not newly tested.
- The upstream requirement is written as a contract and an assumption, with a named follow-up slug for verifying it against a real Kaneo once one exists.

## Requirements

- Q1 The Kaneo docs SHALL state the upstream contract: what Kaneo must accept in `Authorization: Bearer`, what it must check, and how it maps the token to a user.
- Q2 The Kaneo docs and example SHALL show the signed-in (`login.yaml`, `as: bearer`) route beside the helper route, with placeholders only.
- Q3 The docs SHALL NOT claim that any Kaneo release accepts an OIDC token, and the existing sentence that the Kaneo plugin declares `api_key`, `bearer` and `gateway` SHALL stay as it is.
- Q4 qrtx SHALL keep its behaviour when Kaneo rejects a minted token: an `auth` error naming the binding or the login, one replay, and no fallback to the static key (non-regression, no code change).
- Q5 The key route and the gateway route SHALL keep working unchanged.

## Scenarios

- S1 (Q1) WHEN a reader opens the Kaneo section of `docs/providers.md` THEN a block lists the contract (a signed JWT in `Authorization: Bearer`, signature checked against the issuer's keys, `iss`, `aud` and `exp` checked, `email` or `sub` mapped to one Kaneo user, requests logged as that user, `x-api-key` and key bearers unchanged; for the login route, the audience is the login's `client_id` or configured `audience`, and any other audience depends on `login-audience-exchange`) and says no released Kaneo is known to meet it.
- S2 (Q2) WHEN a reader opens `docs/providers.md` and `examples/kaneo/README.md` THEN each shows a `helper` binding and a `login.yaml` host with `as: bearer` with `kaneo.example.com`, `<project id>`, `<audience>`, `https://idp.example.com` placeholders and no real host, and each says stock Kaneo needs the gateway route.
- S3 (Q3) WHEN the docs test runs THEN the sentence "The Kaneo plugin declares `api_key`, `bearer` and `gateway`" is still present (`TestDocsCredentialHardening`).
- S6 (Q3) WHEN a reader greps the Kaneo section of `docs/providers.md` and `examples/kaneo/README.md` for `accepts` and `supports` THEN every hit about OIDC carries "not yet", "does not accept" or "for a Kaneo that"; line 183's "A stock Kaneo accepts only its own API key" is an allowed form.
- S4 (Q4) WHEN Kaneo answers 401 to a minted token THEN, for a helper host, the call fails with `auth` naming the host and `oidc.yaml` after the one replay (`TestOIDCRejectedAfterReplay`) and the plugin sends only the minted token, never the key (`TestKaneoRejectedToken`); for a login host a second refusal returns `auth` with the sign-in hint and no third attempt (`TestLoginMintRetry`).
- S5 (Q5) WHEN the Kaneo plugin runs with a key from `credentials.yaml`, and with a key plus a gateway identity THEN the headers are exactly as before (`TestKaneoMintedToken` key subtest, `TestKaneoGatewayHeaders`).

## Decisions

- D1 The contract lives in `docs/providers.md` (Kaneo section) and is linked from `examples/kaneo/README.md`, not in a new file. Rejected: a new `docs/kaneo-upstream.md`, because the Kaneo section already holds the two routes and one more file to keep in step is a stale-doc risk.
- D2 The contract is written as what qrtx sends and what Kaneo must therefore accept, not as a design for Kaneo's internals. Rejected: proposing Better Auth plugin settings or code for Kaneo, because the Kaneo maintainers own that and qrtx cannot verify it from here.
- D3 No new Kaneo code or test in this change. The plugin already declares `bearer`, sends a minted token through `kit.BearerAuth`, and has tests for the minted, rejected and gateway paths; a login-minted token reaches the plugin in the same envelope field, so another plugin test would repeat `TestKaneoMintedToken`. Rejected: a Kaneo plugin test for a login host, because core and the plugin meet only at the envelope that those tests already cover.
- D4 Verifying against a real Kaneo is a separate slug, `kaneo-bearer-oidc-verify`, started when a Kaneo release accepts a token. Rejected: a fake Kaneo that validates JWT signatures here, because it would prove the fake, not the upstream behaviour the contract depends on.
- D5 Score band: simple. Planning artifacts and two doc files, one phase, no code. Rejected: splitting docs from contract into two phases, because both edit the same section and ship together.

## Risks

- The contract is written from how a Better Auth based Kaneo is understood to work, not from its source → it is labelled an upstream requirement, not a promise, and the follow-up slug verifies it.
- A reader binds a helper to a stock Kaneo and gets a 401 → the docs say stock Kaneo needs the gateway route and the error already names the binding (`kaneo-oidc-sso` D6).
- The docs drift when Kaneo ships support → S6 checks the wording by grep once, and the follow-up slug owns the update.

Deploy: n/a (documentation only; no binary, script or data moves).

Rollback: n/a (documentation only; revert the commit).

## Observed

- `src/qrtx-tracker-kaneo/provider/kaneo.go:133` `Capabilities` returns `AuthSchemes: []string{"api_key", "bearer", "gateway"}`.
- `src/qrtx-tracker-kaneo/provider/bearer_test.go:74` `TestKaneoMintedToken` covers the key route, a minted token with no `credentials.yaml` entry, and a token plus gateway; `:137` `TestKaneoRejectedToken` covers a 401 on the minted token with no key sent; `gateway_test.go` has `TestKaneoGatewayHeaders`.
- `src/core/login_mint_test.go:108` `TestLoginMintRetry` covers a rejected login token: one refresh, one replay, no third attempt. `src/core/login_mint_test.go:47` `TestLoginMintEnvelopeAndChecks` covers the envelope a login host sends. The Kaneo plugin is not in those tests; they use a fake plugin with `api_key bearer` schemes.
- `docs/providers.md:183-203` has the Kaneo bullet, the gateway route and the bearer route (helper only). `docs/providers.md:226-242` documents `login.yaml`, including a Kaneo example only for `as: gateway`; there is no Kaneo example for `as: bearer`.
- `examples/kaneo/README.md:61-74` section 5 shows the gateway route and the helper bearer route, and has no `login.yaml` route.
- `src/core/tracker_docs_test.go:26` pins "The Kaneo plugin declares `api_key`, `bearer` and `gateway`".
- `changelog.d/README.md`: changelog entries are fragments, `changelog.d/<slug>.md` with a `### ` heading.
- `qrtx change propose-context --change kaneo-bearer-oidc`: no overlap, no `existing_behaviour` rows; archived `kaneo-oidc-sso` (Q1 to Q5, D1 to D6), `tracker-credentials-federated` (D8: stock Kaneo needs the gateway until upstream accepts a token) and `login-gateway` (D1 to D8) were read instead.
- Not checked: whether any released Kaneo accepts an OIDC token, and how its auth is configured. Research is outside this repository.

## Assumptions

- Upstream requirement (not work in this repo): Kaneo's API accepts a signed OIDC ID token in `Authorization: Bearer`, verifies it against the issuer's published keys, checks `iss`, `aud` and `exp`, maps `email` (or `sub`) to one Kaneo user, and records actions as that user. Tokens and API keys are told apart by the server; `x-api-key` and key bearers keep working. Until a release does this, the gateway route is the only OIDC route that works with Kaneo.
- A login-minted token and a helper-minted token reach the Kaneo plugin identically (the envelope `token` field), so one set of plugin tests serves both.
- A Kaneo that accepts the token will accept the audience the binding names; which audience it expects is Kaneo's configuration.

## Non-goals

- Any change to Kaneo itself, a fork, or a patch carried here.
- A qrtx-side token exchange service (`tracker-credentials-federated` D8).
- Verifying the contract against a real Kaneo (`kaneo-bearer-oidc-verify`).
- Audience exchange for an IAP-style audience (`login-audience-exchange`, planned elsewhere).
- Production code, new plugin schemes or new `oidc.yaml` or `login.yaml` fields.

## Deferred

- `kaneo-bearer-oidc-verify`: run the bearer route against a released Kaneo that accepts a token, confirm the contract, and update the Kaneo docs; starts when upstream ships.

## Tasks

- [ ] 1.1 In `docs/providers.md` (Kaneo section) add the "What Kaneo must accept" contract block, a `login.yaml` host with `as: bearer` example beside the helper route, and the statement that no released Kaneo is known to accept a token, keeping the sentence "The Kaneo plugin declares `api_key`, `bearer` and `gateway`" (line 183 may be reworded around it, e.g. "stock Kaneo does not accept a token yet", and its pointer "upstream item `kaneo-bearer-oidc`" becomes "an upstream Kaneo change (verified by `kaneo-bearer-oidc-verify`)"; the contract text states the login audience clause of S1); the `login.yaml` block writes `as: bearer` explicitly with a comment "(the default; written out here for clarity)"; in `examples/kaneo/README.md` section 5 add the signed-in route and a link to the contract; add `changelog.d/kaneo-bearer-oidc.md`. verify: `grep -n 'What Kaneo must accept' docs/providers.md`, `grep -c 'as: bearer' docs/providers.md examples/kaneo/README.md`, `go test ./src/core -run 'TestDocsCredentialHardening|TestDocsCredentialFollowups'`; covers S1,S2,S3,S6

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestDocsCredentialHardening|TestDocsCredentialFollowups'` covers S3
- [ ] V1.2 `go test ./src/qrtx-tracker-kaneo/provider -run 'TestKaneoMintedToken|TestKaneoRejectedToken|TestKaneoGatewayHeaders'` covers S4,S5
- [ ] V1.3 `go test ./src/core -run 'TestOIDCRejectedAfterReplay|TestLoginMintRetry'` covers S4
- [ ] V1.4 manual: `grep -n 'What Kaneo must accept' docs/providers.md`; read the new blocks: only `kaneo.example.com`, `idp.example.com`, `<project id>`, `<audience>` placeholders, covers S1,S2
- [ ] V1.5 manual: `grep -n -i 'accepts\|supports' docs/providers.md examples/kaneo/README.md` and check each OIDC hit in the Kaneo text against S6, covers S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/kaneo-bearer-oidc/change.sdd.md` and passes `finish-propose` before any change to the docs.
- C2 Rule 2: plan, code and archive in one PR → the plan stays a local commit; the first push carries the plan, the doc edits and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters and one package each; V1.4 is a grep.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → task 1.1 is applied with Edit and each check runs in its own call.
- C5 Rule 5: Long test runs go in the background → the checks are filtered and take seconds; anything longer goes in the background.
- C6 Rule 6: Leave no empty or useless folders → the plan adds files only in `sdd/changes/kaneo-bearer-oidc/` and `changelog.d/`, both with content.

## Review

- R1 S3,V1.1,V1.4,D3 S3's "no accepts without not yet" half had no check and D3 forbids a new test → S3 split: S3 (sentence kept, `TestDocsCredentialHardening`) and S6 (manual grep, new V1.5); Risks reworded.
- R2 S3,docs/providers.md:183 the rule as worded failed on "A stock Kaneo accepts only its own API key" → S6 names that form as allowed; task 1.1 says line 183 may be reworded.
- R3 S4,V1.2,V1.3 the cited tests do not each prove the queued write or the no-key header for a login host → S4 narrowed to what each test proves (helper: `TestOIDCRejectedAfterReplay`, `TestKaneoRejectedToken`; login: `TestLoginMintRetry` replay cap and hint).
- R4 Q4,A3 no test shows core withholds the key for a login host → Q4 and Acceptance reworded as non-regression, and the login case named an existing-behaviour assumption.
- R5 S2,V1.4,task 1.1 `as: bearer` is the omitted default and `example.com` grep cannot show "no real host" → task 1.1 writes it explicitly with a clarifying comment; V1.4 is a read of the new blocks.
- R6 Observed line citations offset in the packet excerpts → not a conflict because they match the real files for the test files; line numbers re-verified at apply time.
- R7 docs-only scope hint → not a conflict because kit, core and plugin already support a `bearer` login host and Kaneo declares `bearer` (Observed); the unproven link is the login-to-plugin envelope equality, named in Assumptions and Q4.
- R8 test names hint → not a conflict because every cited test exists in the named package (`TestOIDCRejectedAfterReplay`, `TestLoginMintRetry` in `./src/core`; the three Kaneo tests in `./src/qrtx-tracker-kaneo/provider`).
- R9 S5,V1.2 → not a conflict because `TestKaneoMintedToken` has the key subtest and `TestKaneoGatewayHeaders` exists.
- R10 Constitution → not a conflict because `packages: []` fits a docs-only change and each Validate line is filtered.
