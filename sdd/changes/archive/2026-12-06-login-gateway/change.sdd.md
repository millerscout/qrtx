```change
name: login-gateway
status: complete
packages: []
```

## Why

`tracker-login-pkce` (#150) lets a person sign in once and have core mint short-lived tokens from a keychain refresh token. Today the minted token can only go to the tracker as its bearer credential (`Authorization`). A common deployment is the other way round: the tracker (Kaneo, for one) is behind an SSO-aware proxy that wants the signed-in identity in `Proxy-Authorization`, and the tracker still takes its own API key in `Authorization`. `oidc.yaml` already has a `gateway:` slot for that, fed by a helper or a CI source (`tracker-credentials-federated`); a login host has no way to fill it. Approach: a `login.yaml` host gets an `as` field, `bearer` (default, today's behaviour) or `gateway`, and with `as: gateway` the signed-in token goes in the gateway slot while the tracker key keeps coming from `credentials.yaml`.

The user chose (this session) that the gateway identity comes from the same login, one login and one keychain entry. A separate second login for the gateway, and a helper or CI source gateway beside a login bearer, are left out.

## User request

Plan `login-gateway`, deferred from `tracker-login-pkce`: a gateway identity (`Proxy-Authorization`) minted from a login, like the `oidc` gateway slot. The change is in `src/qrtx-kit/login.go`, `src/core/tracker_exec.go` and `src/qrtx-kit/http.go`.

## Acceptance

- With `as: gateway` in `login.yaml` for a host, and the tracker key bound in `credentials.yaml`, one request to the tracker carries the signed-in ID token in `Proxy-Authorization: Bearer …` and the tracker key in `Authorization`; `qrtx tracker check` succeeds after `qrtx tracker login <host>`.
- A host with no `as` behaves exactly as after #150 (the minted token is the bearer credential).
- When the gateway or the tracker refuses the request with 401, core forces one refresh and replays once, for a login gateway and for an `oidc.yaml` gateway; a second refusal returns `auth` with the hint to sign in again and no third attempt.
- A plugin that does not declare `gateway` in `auth_schemes` is refused with the `qrtx plugin update` hint, before any token is minted.
- The gateway token appears in no file, log, stderr, error message or outbox entry written by core, and `logout`, `login`, expiry and refresh behave as for a bearer login.
- `qrtx tracker setup … --login-issuer … --login-client-id … --login-as gateway` writes the binding after asking, and `docs/providers.md` describes it, including the Kaneo example.

## Requirements

- Q1 A `login.yaml` host SHALL accept `as: bearer|gateway`, default `bearer`; any other value SHALL be refused at load naming the file, the host and the allowed values.
- Q2 For `as: gateway`, core SHALL put the minted token in the credential's `gateway` field and leave `token` empty, so the plugin resolves the tracker key itself and sends the gateway token only in `Proxy-Authorization`.
- Q3 Core SHALL refuse an `as: gateway` host when the plugin does not declare `gateway`, and an `as: bearer` host when it does not declare `bearer`, before reading the keychain, with the `qrtx plugin update` hint.
- Q4 The kit SHALL mark a request failure with a 401 as `retry_credential` whenever the credential in the envelope carries a token or a gateway identity, so core refreshes and replays once; the replay cap stays at one.
- Q5 The rejected-credential hint SHALL name the gateway identity minted from the login and `qrtx tracker login <host>` when the gateway slot was minted, and SHALL NOT claim which party refused the request.
- Q6 Reuse in memory, the scope allowlist, audience and `expect` checks, the keychain entry, `logout` and redaction SHALL behave for a gateway login exactly as for a bearer login.
- Q7 `setup` SHALL write `as` only when it is `gateway`, so a default host's entry never gains an `as` key (it is re-marshalled unchanged, as `BindLogin` already rewrites the file) and an older core keeps reading a file with only default hosts.

## Scenarios

- S1 (Q2) WHEN a host is bound `as: gateway`, the plugin declares `gateway`, and the tracker key is in `credentials.yaml` THEN a test tracker server sees `Proxy-Authorization: Bearer <id token>` and `Authorization: Bearer <key>` on one request, and the envelope credential has `gateway` set and `token` empty.
- S2 (Q1) WHEN a host has no `as`, or `as: bearer`, THEN the credential carries the token in `token` as after #150 and the request has no `Proxy-Authorization` from core.
- S3 (Q1) WHEN `login.yaml` has `as: both`, a bare `as:` (null), or `as:` with a list or map, THEN loading fails naming the file, the host and the allowed values `bearer` and `gateway`.
- S4 (Q3) WHEN the plugin declares `bearer` but not `gateway` and the host is `as: gateway` THEN the call fails with an `auth` error naming the plugin and `qrtx plugin update`, and the keychain is not read.
- S5 (Q4) WHEN the gateway answers 401 to a minted gateway token THEN the plugin returns `auth` with `retry_credential`, core forces one refresh and replays once, and a second 401 returns `auth` with no third attempt; the same holds for an `oidc.yaml` host with a `gateway:` and no bearer.
- S6 (Q4) WHEN there is no minted credential in the envelope (a static key only) and the tracker answers 401 THEN the failure is not marked `retry_credential`, as before.
- S7 (Q5) WHEN the replay also fails for an `as: gateway` host THEN the error names the gateway identity minted from the login and `qrtx tracker login <host>`, says the request was refused without saying which party refused it, and the hint does not mention the tracker key (the server's own message text is kept as it is).
- S8 (Q6) WHEN a gateway login token is used for a long `sync` THEN the keychain is read once per plugin operation window and the token is reused in memory until its margin, and a rejected token is dropped from the entry as for a bearer login.
- S9 (Q6) WHEN a plugin echoes the gateway token on stderr or in an error THEN it is replaced with `[redacted]`, and the audience, `expect` and scope checks refuse as for a bearer login.
- S10 (Q7) WHEN `qrtx tracker setup kaneo --login-issuer I --login-client-id C --login-as gateway --yes` runs THEN `login.yaml` has `as: gateway` (also when the host was already bound as bearer: it is reported as changed, not unchanged), and the same command without `--login-as`, or with `--login-as bearer`, leaves no `as` key on that host; `oidc.yaml` and `credentials.yaml` are unchanged and an invalid `--login-as` is refused before anything is written.
- S11 (Q1) WHEN a login host is `as: gateway` and the tracker key is missing from `credentials.yaml` THEN the plugin returns its own no-credential `auth` error before any request is made (it resolves the key itself and `NewClient` fails in `Credentials`), so no gateway token is sent, and no error claims the minted token was refused.
- S12 (Q4) WHEN a host has a gateway slot in the envelope and a static key in `credentials.yaml`, and the tracker answers 401 to the static key THEN the failure is marked `retry_credential`, core forces one refresh and replays once, and a second 401 returns `auth` with no third attempt and a hint that names the gateway identity and the login command without claiming which party refused.

## Decisions

- D1 The gateway identity comes from the same login: `as: gateway` routes the one login token to `Proxy-Authorization`. Rejected: a second, separate login for the gateway, because it doubles refresh tokens and keychain entries; rejected: a helper or CI source gateway beside a login bearer (the user's choice), because it mixes two mint paths in one file and `oidc.yaml` already covers helpers.
- D2 `as` is a single choice, `bearer` or `gateway`, not `both`. Rejected: sending one token in both headers, because a tracker that wants its own key in `Authorization` would receive an identity token it must reject, and one that accepts the identity token needs no gateway.
- D3 `as` is omitted from the file when it is `bearer`, and `setup` writes it only for `gateway` (Q7). Rejected: always writing `as`, because an older core rejects an unknown key for the whole `login.yaml` (`LoadLogin` in `src/qrtx-kit/login.go` refuses unknown host keys), so a default binding must stay byte-identical.
- D4 `mintLoginHost` builds the credential through one helper that fills `Token` or `Gateway` from the minted token by `as`, and `storeCredential`, `redactCredential` and the redaction secret list already cover `Gateway` (`tracker_exec.go:441-443`, `:491`). The conversion covers every return path of `mintLoginHost` (the cache hit and the fresh mint), so a forced refresh stores a gateway slot, never a bearer. Rejected: a second mint path, because the keychain entry, refresh and lock logic are identical.
- D5 `Client.minted` in `src/qrtx-kit/http.go` becomes true when the envelope credential carries a token or a gateway identity, so a 401 sets `retry_credential`. Rejected: leaving it token-only, because a gateway-only credential, including today's `oidc.yaml` `gateway:` without a bearer, never refreshed on a 401; this fixes both.
- D6 A 401 cannot say whether the gateway or the tracker refused it, so for a gateway credential the replay happens once and the hint (Q5) names the gateway identity minted from the login and the login command, and claims nothing about who refused. Rejected: parsing the response to guess the sender, because proxies and trackers differ and a wrong guess misleads.
- D7 `rejectedHint` (`tracker_exec.go:192`) tests `cred.Token != ""`; it also fires for `cred.Gateway != ""`, with its own wording. Rejected: one wording for both slots, because for a gateway login the tracker key is not what was minted.
- D8 The plugin-side check uses the `auth_schemes` already declared (`gateway`); first-party plugins declare it. Rejected: a new auth scheme, because `gateway` already means `Proxy-Authorization`.

## Risks

- A plugin built with a kit older than D5 does not mark a gateway 401 as retryable → the login still works until the token expires; the refresh happens at the next operation by margin. `qrtx plugin update` brings the retry; documented.
- An older core meets `as: gateway` in `login.yaml` and rejects the whole file → `setup` writes `as` only for gateway hosts, so only machines that use this feature are affected; Deploy orders core before the setting.
- A tracker that accepts the login token as its bearer and also sits behind a gateway needs two identities → out of scope (both slots from one login is rejected in D2); the `oidc.yaml` gateway covers a helper.
- Misreading which party refused a 401 → D6 and D7 word the hint without a guess.
- A gateway proxy that wants a different audience than the `client_id` → `audience` in `login.yaml` must appear in the token's `aud`; an IAP-style audience needs the deferred `login-audience-exchange`.

Deploy: ship core and the kit together. `as` is read only by the new core. Update every machine's core before running `setup … --login-as gateway` there; run `qrtx plugin update` for the 401 replay on a gateway-only credential. The plugin side needs no change to carry a gateway token.

Rollback: remove `as: gateway` from the host, or revert the commit; the keychain entry is unaffected and `logout` still removes it. `login.yaml` bytes of a default binding never changed.

## Observed

- `src/qrtx-kit/login.go:21-37` `LoginBinding` has no `as` field; `LoadLogin` (`:149-205`) refuses any host key not in `loginHostKeys` for the whole file, and `Validate` (`:112-140`) checks issuer, secret env name and token kind.
- `src/core/tracker_exec.go:255-345` `mint` falls through to `mintLoginHost`, which requires the plugin to declare `bearer` (`:326`) and returns `mintLogin(...)`'s `AdapterCredential{Token: tok}` (`src/core/login_refresh.go:175-214`); nothing sets `Gateway` for a login host.
- `src/core/tracker_exec.go:285-292` the oidc path requires `gateway` when the binding has a gateway slot; `:441` and `:491` already redact `cred.Gateway`.
- `src/qrtx-kit/http.go:108-110` copies `cur.credential.Gateway` into `creds.Gateway`; `:112` sets `minted: cur.credential != nil && cur.credential.Token != ""`; `:151-153` marks a 401 `retry_credential` only when `c.minted`, so a credential with only a gateway never asks for a refresh (also true today for an `oidc.yaml` binding with only `gateway:`).
- `src/qrtx-kit/http.go:30-35` `GatewayAuth` sets `Proxy-Authorization: Bearer <gateway>` when `Creds.Gateway` is set.
- `src/core/tracker_exec.go:192-198` `rejectedHint` returns "" unless `cred.Token != ""` and `ae.RetryCredential`.
- `src/qrtx-kit/oidc.go:34-41` `OIDCBinding` has `Gateway *Mint`, and `Validate` (`:118-136`) accepts a gateway-only binding.
- `changelog.d/README.md` exists: CHANGELOG entries are fragments now.

## Assumptions

- The first-party plugins that matter (Kaneo, Planka, Jira, GitHub as released after the federated change) declare `gateway` in `auth_schemes`; the check in Q3 covers the rest.
- A gateway that accepts the login ID token in `Proxy-Authorization: Bearer` validates `aud` against the login's `client_id` or the configured `audience`.

## Non-goals

- A second login for the gateway, a helper or CI source gateway beside a login bearer, and sending one token in both headers.
- Audience exchange for an IAP-style audience (`login-audience-exchange`).
- Deciding which party refused a 401.

## Deferred

- `login-audience-exchange`: RFC 8693 exchange so a login can mint a token for an audience other than its `client_id`.

## Tasks

- [x] 1.1 In `src/qrtx-kit/login.go` add `As string` (`yaml:"as,omitempty"`) to `LoginBinding`, `as` to `loginHostKeys`, and `Validate` refusing any value but `""`, `bearer` or `gateway`; add `func (b LoginBinding) Slot() string` returning `bearer` or `gateway`; in the `LoadLogin` key loop add an `as` branch like the `token` one that refuses a null, list, map or any value but `bearer` and `gateway`, naming the file, host and allowed values. verify: `go test ./src/qrtx-kit -run TestLoginAs` covers S2,S3
- [x] 1.2 In `src/core/tracker_exec.go` make `mintLoginHost` require the scheme named by `b.Slot()` (`bearer` or `gateway`) before reading the keychain, and put the minted token in `AdapterCredential.Gateway` (leaving `Token` empty) when the slot is `gateway`; the conversion covers every return path (the cache hit and the fresh mint) and the gateway scheme check sits at the top of the function, above the cache read; cache, scope and redaction paths stay as they are. Tests live in `src/core/login_mint_test.go`. verify: `go test ./src/core -run TestLoginGatewayMint` covers S1,S4,S8,S9,S11
- [x] 1.3 In `src/qrtx-kit/http.go` set `minted` when the envelope credential has a token or a gateway identity, and change `TestCredentialEnvelopeGatewayOnlyNoRetry` in `src/qrtx-kit/credential_test.go`, which asserts the old behaviour, to expect `retry_credential` for a gateway-only envelope. verify: `go test ./src/qrtx-kit -run 'TestGatewayHeader|TestRetryCredentialGateway'` covers S1,S5,S6,S12
- [x] 1.4 In `src/core/tracker_exec.go` extend `rejectedHint` for `cred.Gateway != ""` with gateway wording that claims no refusing party (not "the service refused it"), the login hint for a login host, and separate wording naming the gateway slot in `oidc.yaml` for an oidc gateway-only binding; change the `gateway only` case in `src/core/tracker_oidc_test.go` and add `TestRejectedHintGateway` to `src/core/login_mint_test.go` (which expects an empty hint) to the new text. verify: `go test ./src/core -run TestRejectedHintGateway` covers S5,S7
- [x] 1.5 In `src/core/cli/login.go` add `--login-as bearer|gateway` to the login flags: `loginFromFlags` normalises `bearer` to an empty `As` and refuses any other invalid value through `Validate` before anything is written, and `describeLogin` includes `as` so re-running setup with `--login-as gateway` on a bearer host reports a change; add the flag to the setup usage in `src/core/cli/setup.go`. (Apply note: setup.go has no usage text for login flags; instead it refuses `--login-as` without `--login-issuer`, found by the critic.) verify: `go test ./src/core/cli -run TestSetupLoginAs` covers S10
- [x] 1.6 Document `as` and the Kaneo-behind-an-SSO-proxy example in `docs/providers.md`, and add `changelog.d/login-gateway.md`. verify: `grep -n 'as: gateway' docs/providers.md`

## Validate

- [x] V1.1 `go test ./src/qrtx-kit -run "TestLoginAs|TestGatewayHeader|TestRetryCredentialGateway|TestGatewayWithoutKeyNoRequest"` covers S1,S2,S3,S5,S6,S12
- [x] V1.2 `go test ./src/core -run "TestLoginGatewayMint|TestLoginGatewayEchoRedacted|TestRejectedHintGateway"` covers S1,S4,S5,S7,S8,S9,S11,S12
- [x] V1.3 `go test ./src/core/cli -run TestSetupLoginAs` covers S10

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/login-gateway/change.sdd.md`, passed through `finish-propose` before any code.
- C2 Rule 2 → the plan stays a local commit; nothing is pushed until the code is ready, and the first push carries the plan, the code and the archive together after `finish-apply` exits 0 and `/sdd-archive` has run.
- C3 Rule 3 → V1.1 to V1.3 use `-run` filters or one package.
- C4 Rule 4 → edits use the Edit tool and no edit is chained with a test, commit or push.
- C5 Rule 5 → the targeted tests run in under a minute; anything longer goes in the background.
- C6 Rule 6 → tests fake the keychain and the issuer through the existing seams, close every listener, and the planning worktree is removed after the PR merges.

## Review

- R1 S11 a gateway-only envelope has an empty token, so `NewClient` falls to `Credentials` and fails before any request → S11 now says no request is made and no gateway token is sent.
- R2 Task 1.5,Q7,S10,D3 `describeBinding` is the credentials describer; `bindLogin` compares `describeLogin`, which omitted `as`, so re-running with `--login-as gateway` would report unchanged → task 1.5 targets `cli/login.go` (`describeLogin`, `loginFromFlags`), normalises `bearer` to empty and refuses invalid values before any write; S10 says the change is reported.
- R3 S3,Q1 a bare `as:` is YAML null and loads as the default → task 1.1 adds an `as` branch to the `LoadLogin` key loop refusing null, list, map and unknown values; S3 lists them.
- R4 Q5,S7,D7 the existing hint wording says the service refused the credential, and the oidc hint would fire for a gateway-only binding → task 1.4 writes both gateway texts without a refusing party and gives an oidc gateway-only wording of its own.
- R5 D5,task 1.3,task 1.4 `TestCredentialEnvelopeGatewayOnlyNoRetry` and the `gateway only` case in `tracker_oidc_test.go` assert the behaviour this change reverses → tasks 1.3 and 1.4 change them.
- R6 D5,D6,S5,S6 a static key plus a gateway slot gets `retry_credential` on a tracker 401 and no scenario covered it → S12 added.
- R7 S7 the server's own message can still name a key → S7 narrows the claim to the hint.
- R8 Q7,S10 `BindLogin` rewrites the whole file, so byte identity holds only for the default host's entry → Q7 and S10 say the entry is re-marshalled unchanged.
- R9 S5,S8,D6 the replay needs `auth`, `retry_credential` and `cred != nil` and runs once; `dropCachedCredential(true)` drops the keychain token for a login host in either slot → not a conflict because that is the behaviour the plan describes.
- R10 D4,task 1.2 a conversion on only one return path would cache a bearer slot after a forced refresh → D4 and task 1.2 convert every return path.
- R11 task 1.4 every other `Token` test (`http.go:100`, `tracker_exec.go:164`, redaction at `:442` and `:491`, the keychain entry checks) → not a conflict because only `rejectedHint` treats a gateway-only credential as none, and task 1.4 changes it.
- R12 Q3 `mintLoginHost` checks the scheme before the cache read and the keychain read → not a conflict; task 1.2 keeps the check on top.
- R13 D4 the citation `tracker_exec.go:441` → corrected to `:441-443`.
- R14 hints (`QRTX_TRACKER_DEADLINE`, `mintLoginHost()`, `new execTracker`, `storeCredential`, `redactCredential`) → not a conflict because each is a pass-through, a constructor or an existing path the plan routes through; `:305` already fills `Gateway` for oidc and `:347` is covered by R10.
- R15 A6 the Kaneo example → not a conflict because Kaneo sends its key as `Authorization: Bearer` through `kit.BearerAuth`.
