```change
name: login-audience-exchange
status: complete
packages: []
```

## Why

A login host (`login.yaml`) mints the ID token the issuer returns for the login's own `client_id`. A tracker behind an IAP-style gateway wants a token whose `aud` is the gateway's audience, not the login client. `login-gateway` (#156) routes the minted token to `Proxy-Authorization`, but said that a gateway wanting another audience "needs the deferred `login-audience-exchange`"; `tracker-login-pkce` D7 deferred the same thing. Approach: a host may carry an `exchange` block naming the target audience. Core then refreshes as today, treats the fresh ID token as an RFC 8693 `subject_token`, posts it to the stored token endpoint with `grant_type=urn:ietf:params:oauth:grant-type:token-exchange` and the target `audience`, checks the answer and hands that token to the plugin (in the bearer or gateway slot, by `as`).

## User request

Plan `login-audience-exchange`, deferred from `tracker-login-pkce` and `login-gateway`: RFC 8693 token exchange so a `qrtx tracker login` host can mint a token for an audience other than its `client_id` (IAP-style gateway audiences). The change sits in `src/qrtx-kit/login.go`, `src/core/login_refresh.go`, `src/core/login_flow.go`, `src/core/tracker_exec.go` (`mintLoginHost`) and the setup flags in `src/core/cli/login.go`.

## Acceptance

- With an `exchange: {audience: A}` block on a login host (and `as: gateway` or the default bearer), one request to the tracker carries a token whose `aud` is `A`, minted from the one login, one keychain entry; `qrtx tracker check` succeeds after `qrtx tracker login <host>`.
- A host without `exchange` behaves exactly as after #156: no extra request to the issuer, no new key in its `login.yaml` entry.
- A refused, malformed or wrong-audience exchange gives an `auth` error that says the exchange failed, never says the login was revoked, never holds a token, and leaves the login (refresh token) usable once the binding or the issuer is fixed.
- The exchanged token is reused until its margin like any login token, a 401 forces one refresh-and-exchange and one replay, and `logout` removes the one entry as before.
- The subject token and the exchanged token appear in no file, log, stderr, error message or outbox entry written by core.
- `qrtx tracker setup … --login-exchange-audience A [--login-exchange-resource R]` writes the binding after asking, and `docs/providers.md` describes it, its issuer requirements and the IAP caveat.

## Requirements

- Q1 For a host with `exchange`, core SHALL mint the credential by refreshing the login, posting the fresh ID token as `subject_token` (type `urn:ietf:params:oauth:token-type:id_token`) with the target `audience` (and `resource` when set) to the token endpoint found by discovery at login (the one stored with the entry), and using the answer's `access_token` as the minted token.
- Q2 `login.yaml` SHALL accept `exchange: {audience, resource}` per host; `audience` is required, `resource` optional, any other key, a non-map value, or an empty or non-string audience SHALL be refused at load naming the file, the host and the allowed keys; `exchange` SHALL be refused together with a top-level `audience` or `token: access`.
- Q3 Core SHALL check the exchanged token before using or caching it: it must be a JWT whose `aud` includes the target audience, and not expired, while the host's `expect` is checked on the subject ID token; otherwise it SHALL refuse with an `auth` error naming the cause and store nothing as usable.
- Q4 When the refresh succeeds but the exchange fails, core SHALL keep the rotated refresh token in the keychain entry, SHALL NOT delete the entry for an `invalid_grant`, `invalid_target` or `unsupported_grant_type` answer of the exchange, and SHALL name the exchange (not the login) in the error.
- Q5 The exchanged token SHALL be cached in the keychain entry and in memory under the existing margin and `login.lock` rules, and a cached token whose `aud` is not the current target SHALL NOT be reused; a healthy cached token SHALL cause no issuer request.
- Q6 `qrtx tracker login <host>` for an `exchange` host SHALL perform the exchange before storing anything, and SHALL store nothing when it fails.
- Q7 The subject token, the exchanged token and the client secret SHALL be scrubbed from every error, stderr line and log, and the exchange SHALL post only to the token endpoint that passed `endpointOK` at discovery and is stored with the entry.
- Q8 A 401 on an exchanged credential SHALL force one refresh-and-exchange and one replay, capped at one, as for any login credential.
- Q9 `setup` SHALL write `exchange` only when `--login-exchange-audience` is given, so a default host's entry is re-marshalled unchanged and an older core keeps reading a file with no `exchange` host.
- Q10 `exchange` SHALL compose with `as`: the exchanged token goes to the slot `as` names, and the plugin scheme check, scope allowlist and redaction behave as for a login without `exchange`.

## Scenarios

- S1 (Q1) WHEN a host has `exchange: {audience: A}` and the test issuer supports token exchange THEN the issuer sees a refresh grant followed by one exchange POST with `grant_type`, `subject_token` (the fresh ID token), `subject_token_type`, `audience=A`, `client_id` and, with `client_secret_env`, the secret, and the plugin's envelope carries the answer's token in `token`.
- S2 (Q10) WHEN the host is also `as: gateway` THEN the envelope has `gateway` set to the exchanged token and `token` empty, and the tracker sees it in `Proxy-Authorization`.
- S3 (Q9) WHEN a host has no `exchange` THEN the issuer sees only the refresh grant, as after #156, and `login.yaml` written by `setup` for it has no `exchange` key.
- S4 (Q2) WHEN `login.yaml` has `exchange:` null, a string, a list, a map without `audience`, an empty audience, an unknown key (for example `actor_token`), a literal secret key, or `exchange` with a top-level `audience` or `token: access` THEN loading fails naming the file, the host and the allowed keys.
- S5 (Q3) WHEN the exchange answers an opaque token, a JWT whose `aud` lacks A, an expired token, or a subject ID token failing `expect` THEN the call fails with an `auth` error naming the cause and the target audience, nothing is stored or cached as usable, the entry still holds the rotated refresh token, and the message holds no token.
- S6 (Q4) WHEN the refresh rotates the refresh token and the exchange then answers `invalid_target` or `invalid_grant` THEN the keychain entry holds the rotated refresh token and no short-lived token, is not deleted, the error says the token exchange for audience A failed, and the next call after the binding is fixed succeeds without `qrtx tracker login`.
- S7 (Q4) WHEN the exchange fails at the network or answers `unsupported_grant_type` THEN the same holds and the error says the issuer may not support RFC 8693 token exchange.
- S8 (Q4) WHEN the issuer answers `invalid_grant` to the refresh itself of an `exchange` host THEN the entry is deleted and the error says the login was revoked, as before.
- S9 (Q5) WHEN a cached exchanged token has more than the margin left THEN a second call in the same process makes no issuer request and 0 keychain reads, and a new process (memory cache cleared) makes 0 issuer requests and 1 keychain read (counted through the fake store).
- S10 (Q5) WHEN the host's `exchange.audience` is changed from A to B while the entry holds a token for A THEN the cached token is not reused and a new exchange for B runs.
- S11 (Q5) WHEN two processes find no usable token THEN under `login.lock` one refreshes and exchanges and the other reuses the stored result, so the issuer sees one exchange and no refresh token is presented twice.
- S12 (Q6) WHEN `qrtx tracker login <host>` runs against an `exchange` host and the exchange succeeds THEN the entry holds the refresh token and the exchanged token with its exp; when the exchange fails THEN login exits non-zero with `nothing was stored` and the keychain is unchanged.
- S13 (Q7) WHEN the issuer or a plugin echoes the subject token, the exchanged token or the client secret in an error body or on stderr THEN core replaces each with `[redacted]`, and an exchange never posts to any URL but the stored token endpoint (a stored endpoint failing `endpointOK` is an auth error before any POST).
- S14 (Q8) WHEN the tracker answers 401 to an exchanged token THEN core drops the cached token, refreshes and exchanges once, replays once, and a second 401 returns `auth` with the sign-in-again hint and no third attempt.
- S15 (Q9) WHEN `qrtx tracker setup kaneo --login-issuer I --login-client-id C --login-exchange-audience A --yes` runs THEN `login.yaml` has `exchange: {audience: A}` (also when the host was bound without it: reported as changed), the same command without the flag leaves no `exchange` key, `credentials.yaml` and `oidc.yaml` are unchanged, and an empty audience or a `--login-exchange-resource` without an audience is refused before anything is written.
- S16 (Q3) WHEN the exchange answers a token with more than the margin left but a subject ID token near its own expiry THEN the exchanged token is used and cached by its own exp, and the subject expiry plays no part.
- S17 (Q10) WHEN a plugin does not declare the scheme `as` names THEN the call fails with the `qrtx plugin update` hint before the keychain is read and before any exchange, as for #156.
- S18 (Q4) WHEN `logout` runs on an `exchange` host THEN the entry is removed and the refresh token revoked at the issuer as before, and no revocation of the exchanged token is attempted.

## Decisions

- D1 `exchange` is a nested block on the login host (`exchange: {audience, resource}`), not new top-level keys. Rejected: reusing the top-level `audience`, because it already means "must appear in the login token's `aud`" and would silently change what it checks for existing hosts; rejected: a separate `exchange.yaml`, because the exchange needs the login's refresh token, client and token endpoint, which live with the host.
- D2 The subject token is always the fresh ID token from the refresh, checked against `client_id` as today; `token: access` and a top-level `audience` are refused with `exchange` (Q2). Rejected: letting an access token be the subject, because its audience is the API's and the plan would need a second claim check for no stated need.
- D3 The exchange posts to the `token_endpoint` stored at login (at interactive login, the one just discovered, which passed `endpointOK` before it is stored) and does no further discovery. Rejected: re-reading discovery at each mint or a configurable endpoint, because the stored endpoint already passed `endpointOK` and a configurable one would let a file send the subject token elsewhere.
- D4 `LoginBinding.Mint()` returns the target audience and no `expect` when `exchange` is set, so `usableToken` and the final check on the exchanged token use the target audience. Because `pickToken` also runs `b.Mint()`, an exchange host skips `pickToken` on the refresh or code answer: it requires an `id_token` (an exchange-host error when missing), then runs `checkIDToken` and `checkClaims(b.SubjectMint(), …)` on it, and only the exchange answer goes through `b.Mint()`. The in-memory cache (`cachedCredential`) does no claim check, so the target audience is added to `tokenKey` and an edited `exchange.audience` misses the old entry even in a long-lived process (S10). A new `SubjectMint()` returns the client-id view with `expect` for the ID token check (an exchanged token need not carry `email`, so `expect` judges the identity where it is reliable). Rejected: applying `expect` to the exchanged token, because issuers differ in which claims an exchanged token keeps. Rejected: tagging the cache entry with its audience, because `aud` is already in the token and changing the binding is handled by the claim check (S10).
- D5 Immediately after the refresh POST succeeds, before any subject check or the exchange, `refreshLogin` stores the rotated refresh token with an empty short-lived token (aborting if that store fails while the token rotated, as today); the exchanged token is stored after it passes Q3. A refresh answer whose ID token fails the subject check therefore also keeps the rotated refresh token. Rejected: storing once at the end, because a failed exchange would lose the rotated refresh token that the issuer already invalidated the old one for (S6). The exchange's own `invalid_grant` is mapped to an exchange error, never to the revoked-login deletion in `refreshLogin` (S6, S8).
- D6 One exchange per mint: every refresh at the margin is a refresh plus an exchange (two issuer calls), and nothing but the final token is cached. Rejected: caching the subject token to skip the refresh, because ID tokens are short-lived and a second cached secret widens the keychain entry for little gain.
- D7 Interactive login runs the same exchange before `storeLoginEntry` and stores nothing when it fails (S12). Rejected: storing the login and failing later, because a person who just finished the browser step would then see an auth error on the first tracker call for a binding mistake.
- D8 The exchanged token's slot is `as`, via the existing `loginSlotCredential` in `mintLoginHost`; the scheme check stays at the top of the function. Rejected: a new slot, because `bearer` and `gateway` already name the two headers.
- D9 `actor_token`, `requested_token_type`, `scope` and `resource` lists are not sent; `resource` (one value) is. Rejected: modelling the whole RFC, because the stated need is an audience, and an unknown key is refused so a later change can add one without a silent no-op.
- D10 No issuer capability check beyond the issuer's own answer; an `unsupported_grant_type` or HTTP failure gets the RFC 8693 hint (S7). Rejected: reading `grant_types_supported` at login, because it is optional in discovery and many issuers omit it.

## Risks

- The issuer may not implement RFC 8693 at all (Google's own endpoints do not exchange an end-user ID token for an IAP audience) → the failure names the exchange and RFC 8693 (S7), docs name the issuers that do (Keycloak, Okta with a token-exchange policy, Auth0 custom) as examples to verify, and the IAP caveat is stated plainly.
- The exchanged token may lack `email` or `sub` → `expect` is checked on the subject ID token only (D4), so nothing refuses a token for a missing claim.
- An exchange for a different audience widens what the refresh token can reach → the target is a file entry the person writes, `setup` shows it before writing, and `scopes` still limits which repos or projects may use the host.
- An older core meets `exchange` in `login.yaml` and rejects the whole file, which fails every plugin call on that machine (oidc and credentials hosts too), and `withoutLoginSecrets` then fails open on the load error → `setup` writes `exchange` only when asked, so only machines that use it are affected; Deploy orders core first, and Rollback removes the block before the binary is reverted.
- Two issuer calls per refresh double the load and failure surface → the exchanged token is cached by its own exp (S9) and refresh stays under `login.lock` (S11).

Deploy: ship core and the kit together. `exchange` is read only by the new core. Update every machine's core before running `setup … --login-exchange-audience` there; no plugin change is needed, since the minted token reaches the plugin in the same `token` or `gateway` field as before.

Rollback: remove the `exchange` block from the host first, then revert the commit or the binary (an older core refuses a file that still holds the block); the keychain entry stays valid because a cached token for the exchange audience fails the claim check of the unchanged binding and is re-minted, and `logout` still removes it.

## Observed

- `src/qrtx-kit/login.go:21-41` `LoginBinding` has `Audience`, `Token`, `As`, `Expect`; `:60-63` `loginHostKeys` lists the allowed keys and `LoadLogin` (`:166-230`) refuses any other host key for the whole file; `:93-111` `WantAudience` and `Mint()` build the claim view; `:124-161` `Validate`; `:254-295` `BindLogin` rewrites the whole file, so a default host is re-marshalled.
- `src/core/login_refresh.go:175-214` `mintLogin` returns `AdapterCredential{Token: tok}` from `usableToken` or `refreshLogin`; `:217-270` `refreshLogin` posts the refresh grant, maps `errInvalidGrant` to `vaultDelete` (`:232-236`), checks the ID token, calls `pickToken`, then stores `next` once; `:138-150` `usableToken` judges a cached token with `checkClaims(b.Mint(), …)`.
- `src/core/login_flow.go:187-194` `tokenResponse` has `AccessToken`, `IDToken`, `RefreshToken`, `ExpiresIn`; `:213-262` `postToken` posts a form to an endpoint and wraps `invalid_grant` in `errInvalidGrant`; `:292-337` `pickToken` selects the token by `TokenKind()`, runs `checkClaims(b.Mint(), …)` and derives exp from the JWT or `expires_in`; `:488-526` interactive login calls `pickToken` then `storeLoginEntry`, printing `(nothing was stored)` on a check failure.
- `src/core/login_store.go:75-87` `loginEntry` holds `RefreshToken`, `Token`, `Exp`, `Issuer`, `ClientID`, `TokenEndpoint`, `RevocationEndpoint`; no audience is stored with the token.
- `src/core/tracker_exec.go:336-367` `mintLoginHost` checks the scheme for `b.Slot()`, the scope allowlist, the memory cache, then `mintLogin` and `loginSlotCredential` (`:370-376`), and stores via `storeCredential`; `:380-390` `dropCachedCredential(rejected)` drops the keychain token for a login host.
- `src/core/tracker_oidc.go:178-215` `checkClaims` compares `aud` (string or list) and `email`/`sub` with `expect`; an opaque access token skips the audience check unless `m.Token == "id"`.
- `src/core/cli/login.go:83-150` `loginFromFlags` and `describeLogin` carry the setup flags and the change description (including `--login-as`).
- `docs/providers.md:242` says "an IAP-style audience is not supported here" for `as: gateway`; `sdd/changes/archive/2026-12-06-login-gateway/change.sdd.md` Deferred and `tracker-login-pkce` D7 name this slug.
- `qrtx change propose-context --change login-audience-exchange` reports no overlap, no packages and no `existing_behaviour`; the only prior promises are the archived `tracker-login-pkce` (S13 token as bearer, S19 opaque access token refused) and `login-gateway` (S1 to S12), which this change keeps (S2, S3, S17).
- Nothing in the repo implements RFC 8693 today (`grep -rn "token-exchange" src` finds nothing).

## Assumptions

- The first target issuers are ones that implement RFC 8693 on their token endpoint and accept a refresh-fresh ID token as `subject_token` with an `audience` parameter (Keycloak-style); this was not verified against a live issuer, tests use a fake issuer.
- The exchange answer carries the token in `access_token` and it is a JWT with the target in `aud`; an opaque answer is refused (Q3), as Q11 of `tracker-login-pkce` does for access tokens.
- The client that did the login is allowed by the issuer to exchange tokens for the target audience; core sends the same `client_id` and optional secret as the refresh.
- A gateway such as IAP that does not issue exchanged tokens through RFC 8693 is out of reach; this change makes no claim that Google IAP works.

## Non-goals

- Making Google IAP work with a Google end-user login; that depends on the issuer, not on core.
- `actor_token`, delegation, `requested_token_type`, scope lists, or several audiences.
- Revoking the exchanged token at logout, and a qrtx-hosted exchange service.
- A second login or a second keychain entry for the exchanged token.
- Exchange for `oidc.yaml` hosts (they mint by helper or CI source, not from a refresh token).

## Deferred

- None: the request is one feature; an `actor_token` or a multi-audience exchange would be planned when someone names the need.

## Tasks

- [x] 1.1 In `src/qrtx-kit/login.go` add `Exchange *LoginExchange` (`yaml:"exchange,omitempty"`, fields `Audience` `yaml:"audience"` and `Resource` `yaml:"resource,omitempty"`) to `LoginBinding`, `exchange` to `loginHostKeys`, a strict `exchange` branch in the `LoadLogin` key loop (map only, keys `audience` and `resource`, string non-empty audience, literal-secret keys named as secrets), `Validate` refusing a nil-audience block and `exchange` with a top-level `audience` or `token: access`, `Mint()` returning the target audience when `Exchange != nil`, and `SubjectMint()` returning the client-id view. Tests in `src/qrtx-kit/login_test.go`. verify: `go test ./src/qrtx-kit -run TestLoginExchange` covers S3,S4
- [x] 1.2 Add `src/core/login_exchange.go` with `exchangeToken(host, b, e, subject, secret)` posting the RFC 8693 form to `e.TokenEndpoint` through `postToken`, returning an exchange-specific error type that wraps the issuer's code (never compared with `errInvalidGrant`, so the exchange's `invalid_grant` cannot reach the deletion), the RFC 8693 hint for `unsupported_grant_type` and network failures, then checking the answer with `checkClaims(b.Mint(), …)` and the exp rules of `pickToken`; remember both tokens with `rememberLoginSecrets`. Tests in `src/core/login_exchange_test.go` on the fake issuer. Extend the fake issuer in `src/core/login_flow_test.go` with the exchange grant. (Apply note: `refreshExchange` lives in `login_exchange.go`, called from `refreshLogin`.) verify: `go test ./src/core -run TestLoginExchangeToken` covers S1,S5,S7,S13,S16
- [x] 1.3 In `src/core/login_refresh.go` make `refreshLogin`, when `b.Exchange != nil`, store the rotated refresh token with an empty `Token` right after `postToken` succeeds, skip `pickToken`, require `id_token`, check it with `checkIDToken` and `checkClaims(b.SubjectMint(), …)` (this is where `expect` runs), call `exchangeToken`, and add `b.Mint().Audience` to `tokenKey` in `mintLoginHost`/`dropCachedCredential`; map an exchange failure to an auth error that keeps the entry (never `vaultDelete`), store the exchanged token and exp after it passes, and return it; the refresh's own `invalid_grant` still deletes (S8). Cache hits in `mintLogin` stay as they are. Edit `src/core/tracker_exec.go` for `loginTokenKey`. verify: `go test ./src/core -run 'TestLoginExchangeRefresh|TestLoginExchangeReuse|TestLoginExchangeLock'` covers S1,S6,S8,S9,S10,S11,S14
- [x] 1.4 In `src/core/login_flow.go` make the interactive login run `exchangeToken` in place of `pickToken` for an exchange host (same subject checks as task 1.3, building the entry from the discovery result `d`), before `storeLoginEntry`, storing the exchanged token and exp and nothing when it fails (`(nothing was stored)`). verify: `go test ./src/core -run TestLoginExchangeFlow` covers S12
- [x] 1.5 Confirm `mintLoginHost` in `src/core/tracker_exec.go` needs no change beyond a test that an exchanged token lands in the slot `as` names, the scheme check still runs before any keychain read or exchange, and logout deletes the one entry without touching the exchanged token. Test in `src/core/login_exchange_test.go` (Apply note: `tracker_exec.go` did change, for `loginTokenKey` in task 1.3, and nothing else there). verify: `go test ./src/core -run 'TestLoginExchangeSlot|TestLoginExchangeLogout'` covers S2,S17,S18
- [x] 1.6 In `src/core/cli/login.go` add `--login-exchange-audience` and `--login-exchange-resource` to `loginFromFlags` (refusing a resource without an audience and an empty audience before any write) and include `exchange` in `describeLogin` so re-running setup reports a change; a default host never gains an `exchange` key. Also refuse the flags without `--login-issuer` in `src/core/cli/setup.go`. Test in `src/core/cli/login_test.go`. verify: `go test ./src/core/cli -run TestSetupLoginExchange` covers S15
- [x] 1.7 Document `exchange` in `docs/providers.md` (replace the "IAP-style audience is not supported" sentence at line 242 with a pointer; give a Keycloak-style example, the issuer requirements, the expect caveat and the Google IAP caveat) and add `changelog.d/login-audience-exchange.md`. verify: `grep -n 'exchange:' docs/providers.md`

## Validate

- [x] V1.1 `go test ./src/qrtx-kit -run TestLoginExchange` covers S3,S4
- [x] V1.2 `go test ./src/core -run "TestLoginExchange"` covers S1,S2,S5,S6,S7,S8,S9,S10,S11,S12,S13,S14,S16,S17,S18
- [x] V1.3 `go test ./src/core/cli -run TestSetupLoginExchange` covers S15

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/login-audience-exchange/change.sdd.md`, passed through `finish-propose` before any code.
- C2 Rule 2 → the plan stays a local commit; nothing is pushed until the code is ready, and the first push carries the plan, the code and the archive together after `finish-apply` exits 0 and `/sdd-archive` has run.
- C3 Rule 3 → V1.1 to V1.3 use `-run` filters or one package.
- C4 Rule 4 → edits use the Edit tool and no edit is chained with a test, commit or push.
- C5 Rule 5 → the targeted tests run in under a minute; anything longer goes in the background.
- C6 Rule 6 → tests fake the keychain and the issuer through the existing seams, close every listener, and no empty folder is added; the planning worktree is removed after the PR merges.

## Review

- R1 D4,task 1.3,task 1.4,S1,S12 `pickToken` runs `checkClaims(b.Mint(), …)` on the ID token, and `Mint()` now returns the target audience, so every exchange refresh and login would fail before the exchange → D4 and tasks 1.3 and 1.4 skip `pickToken` for an exchange host and check the subject with `checkIDToken` plus `SubjectMint()`; `expect` runs there.
- R2 D5,task 1.3,S5,A3 `refreshLogin` returned on a subject check failure before any store, discarding a rotated refresh token → D5 and task 1.3 store the rotated refresh token right after the refresh POST; S5 says the entry keeps it.
- R3 RB,K4,Deploy reverting only the commit leaves `exchange` in a file an older core refuses, which fails every plugin call and makes `withoutLoginSecrets` fail open → Rollback removes the block first; K4 names the machine-wide effect.
- R4 D4,S10,Q5 `cachedCredential` does no claim check and is keyed by host and scope, so an edited audience would keep serving the old token in a long-lived process → D4 puts the target audience in `tokenKey`; task 1.3 does it.
- R5 Q7,D3,S13,D7 at interactive login the endpoint is discovered, not yet stored → Q7 and D3 say "found by discovery and stored with the entry"; task 1.4 builds the entry from `d`.
- R6 hint omitempty-vs-presence S4 → not a conflict because S4's `token` is the `login.yaml` `token: access` key refused at load, not `loginEntry.Token`; D5's empty-Token store relies on that omitempty and on `usableToken` treating "" as absent.
- R7 S6,S8,D5 `errInvalidGrant` deletes only inside `refreshLogin` after the refresh POST → not a conflict because task 1.2 gives the exchange its own error type and says it is never compared with `errInvalidGrant`.
- R8 S9 named no window and no observable → S9 counts keychain reads through the fake store: 0 in the same process, 1 in a new one.
- R9 C1 to C6 each rule has a claim and V1.1 to V1.3 are targeted → not a conflict because no rule is broken.
