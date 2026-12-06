```change
name: tracker-login-pkce
status: complete
packages: []
```

## Why

`tracker-credentials-federated` (#114) lets qrtx mint a short-lived token through a helper (`gcloud`, `gh`) or a CI identity, so no static key sits on a machine. It left one gap: a person whose company runs SSO but has no helper for it (Okta, Entra, Keycloak, Auth0, a self-hosted issuer) still has no way to sign in. This change adds `qrtx tracker login <host>`: an OIDC authorization-code flow with PKCE on a loopback listener, so the person signs in through the browser once. Core keeps the refresh token in the OS keychain and mints short-lived tokens from it, and hands plugins only that short-lived token through the existing `credential` envelope field.

The user decided (this session) that qrtx may hold a refresh token in the OS keychain, read only by core, and that the login covers any OIDC issuer through discovery rather than Google alone. This reverses the earlier Non-goal "Storing any long-lived credential in qrtx" for the login path only; `helper` and `source` bindings are unchanged and still hold nothing.

## User request

Plan `tracker-login-pkce`, deferred from `tracker-credentials-federated`: a native `qrtx tracker login` with PKCE and an OS keychain refresh token, for any OIDC issuer. The change is in `src/core/tracker_exec.go` (the mint path), new `src/core/login_*.go` files, `src/qrtx-kit/login.go` and `src/core/cli/tracker.go`.

## Acceptance

- `qrtx tracker login <host>` opens the browser (or prints the URL), the person signs in, and the command ends with `logged in to <host>` and exit 0. No token is printed.
- After login, `qrtx tracker check` against that host succeeds with no `token_env`, `token_command` or `oidc.yaml` entry. When the short-lived token has expired it refreshes silently, with no browser.
- Only `qrtx tracker login` ever opens a browser or a listener. The sync daemon, hooks, `check`, outbox drain and plugins never do. When the refresh token is revoked or expired they fail with an `auth` error that names `qrtx tracker login <host>`, and queued writes stay in the outbox.
- The refresh token appears nowhere outside the OS keychain and core's memory: no file, environment, plugin request, log, stderr, stdout or outbox. A short-lived token appears only in the `credential` field of the plugin requests that need it (every operation except `capabilities`), and core writes it into no file, log, stderr, error message or outbox entry. A plugin that returns the token inside a successful result is outside what core scrubs (Non-goals).
- `qrtx tracker logout <host>` removes the stored entry, and the next call fails with the login hint.
- On a machine with no keychain (headless Linux without a Secret Service session) login refuses before opening anything and points to `helper` or `source`. Nothing is written to disk as a fallback.
- Existing `oidc.yaml`, `token_env` and `token_command` bindings behave as before, and `oidc.yaml` is not modified.
- `docs/providers.md` describes the `login.yaml` binding, the commands, the keychain, and which IdP behaviours are unverified.

## Requirements

- Q1 `qrtx tracker login <host>` SHALL run an OIDC authorization-code flow with PKCE (S256) on a loopback listener bound to `127.0.0.1` on an ephemeral port, accept one callback, close the listener, and check `state`, and in the returned ID token `nonce`, `iss` and `aud`, before storing anything.
- Q2 Only `login` SHALL open a browser or a listener. Every other path (check, sync, daemon, outbox drain, hooks, plugins) SHALL refresh silently or fail with an `auth` error naming `qrtx tracker login <host>`.
- Q3 The refresh token SHALL be stored only in the OS keychain and read only by core; it SHALL never reach a plugin, an environment, an envelope, a file, a log or the outbox, and core's redaction SHALL cover it and the short-lived tokens.
- Q4 Refreshing SHALL run under a user-level lock and SHALL re-read the stored entry after taking it, so two processes never present the same rotated-out refresh token.
- Q5 `qrtx tracker logout <host>` SHALL delete the stored entry and revoke it at the issuer's revocation endpoint when one is advertised; a revoked or invalid refresh token SHALL give an `auth` error naming login, never a raw issuer message with a token.
- Q6 A host bound in `login.yaml` SHALL be minted through the same `bearer` envelope path as an `oidc` binding: scope allowlist, audience and `expect` checks, in-memory reuse, and one capped replay that forces a refresh.
- Q7 Login SHALL refuse, before opening a browser or listener, when no keychain is available, naming `helper` and `source`, and SHALL write no fallback file.
- Q8 Login bindings SHALL live in `login.yaml` beside `oidc.yaml` (`$QRTX_LOGIN`), SHALL be refused in a literal-secret form, and a host present in both `login.yaml` and `oidc.yaml` SHALL be a load error naming both files.
- Q9 Discovery SHALL use HTTPS only (plain HTTP is allowed only when the issuer host is a loopback address, as in tests, and then for its endpoints too), SHALL require the discovered `issuer` to equal the configured one, and SHALL require every endpoint it uses to be HTTPS or the same loopback host.
- Q10 Every network call and keychain call login and refresh make SHALL be time-bounded, and a wait for `login.lock` SHALL be bounded and, on timeout, SHALL re-read the stored entry and use it when it is valid, else fail with an `auth` error naming `qrtx tracker login <host>`. `login` SHALL NOT hold `login.lock` while it waits for the browser.
- Q11 A login binding SHALL mint an ID token by default; an access token SHALL be accepted only when it is a JWT, because an opaque one cannot be checked against the audience.

## Scenarios

- S1 (Q1) WHEN login runs against a fake issuer THEN the authorization URL carries `code_challenge_method=S256`, a `state`, a `nonce` and a `redirect_uri` of `http://127.0.0.1:<port>/…`, the token request carries the matching `code_verifier`, the keychain holds the entry, stdout names the host and no token, and exit is 0.
- S2 (Q1) WHEN the callback carries a different `state` THEN login exits non-zero, the listener is closed, nothing is stored.
- S3 (Q1) WHEN the returned ID token has the wrong `nonce`, `iss` or `aud` THEN login exits non-zero and nothing is stored.
- S4 (Q1) WHEN no callback arrives within the timeout THEN login exits non-zero, the port is free again and nothing is stored.
- S5 (Q1) WHEN a second request reaches the callback after the first THEN it is refused because the listener is closed after one callback.
- S6 (Q9) WHEN the discovery document names a different `issuer`, or an `http://` endpoint on a non-loopback host, THEN login is refused before opening a browser; and WHEN the issuer is a loopback test server THEN its `http://` endpoints are accepted.
- S7 (Q2) WHEN the stored short-lived token has expired and the refresh token is valid THEN `tracker check` refreshes without a browser or listener and succeeds, and the entry holds the rotated refresh token.
- S8 (Q2) WHEN the issuer answers the refresh with `invalid_grant` THEN check, the sync daemon's outbox drain and a hook each fail with an `auth` error naming `qrtx tracker login <host>`, queued writes stay in the outbox, and no browser or listener starts; the entry is deleted, so the next call fails locally with the same hint and the issuer sees no further request.
- S9 (Q3) WHEN login and an operation have run THEN the refresh token appears in no plugin environment dump, no request envelope, no stdout or stderr, no outbox entry, and no file (`.sdd.yaml`, `login.yaml`, `credentials.yaml`, anything under the config and repo directories); the short-lived token appears only in the `credential` field of non-capabilities requests; and a plugin that echoes either token on stderr or in an error message, or an issuer error text that contains one, has it replaced with `[redacted]` before it reaches `e.fail`, stdout or an outbox `LastError`.
- S10 (Q4) WHEN two processes find the token expired at once and the issuer rotates refresh tokens THEN only one refresh request is in flight at a time, the second re-reads the stored entry after the lock and uses it without refreshing, and both operations succeed.
- S11 (Q5) WHEN `qrtx tracker logout <host>` runs THEN the entry is removed, the revocation endpoint is called when advertised, and the next call fails with the login hint; for a host with nothing stored it exits 0 and says so.
- S12 (Q7) WHEN the keychain is unavailable THEN `login` exits non-zero before any browser or listener, the message names `helper` and `source`, and no file is written.
- S13 (Q6) WHEN the plugin gets the minted token THEN it arrives as the bearer; a wrong audience, an `expect` email mismatch or a scope outside `scopes` gives an `auth` error naming the cause and never the token.
- S14 (Q6) WHEN the plugin answers `auth` with `retry_credential` THEN core drops the cached short-lived token in memory and in the keychain entry (the refresh token stays), forces one refresh and replays once; when the replay also fails the call returns `auth` with no third attempt, and a later process does not reload the rejected token.
- S19 (Q11) WHEN a binding says `token: access` and the issuer returns an opaque access token THEN login or refresh fails with an `auth` error saying the audience cannot be checked, and nothing is stored as usable.
- S20 (Q10) WHEN the issuer or the keychain hangs THEN the call ends within its timeout with an `auth` error naming `qrtx tracker login <host>`; and WHEN another process holds `login.lock` past the wait THEN the caller re-reads the entry, uses a valid token if one is there, and otherwise fails with that error; a valid token is used only if the keychain answers, since a process that already saw a keychain timeout skips the re-read and fails at once (D14).
- S23 (Q10) WHEN the keychain is locked and a daemon drains the outbox five times THEN at most one keychain call is outstanding and the later drains fail at once with the login hint.
- S21 (Q10) WHEN `login` is waiting for the browser THEN `login.lock` is free, and a concurrent refresh for another host or the same host is not blocked.
- S22 (Q2) WHEN `qrtx tracker login` or `logout` runs outside a repository THEN it works, because it needs no repository root.
- S15 (Q8) WHEN a host is in both `login.yaml` and `oidc.yaml` THEN loading fails naming both files; a literal `client_secret:` key is refused; `client_secret_env: NAME` is accepted; and `setup` or `login` leave `oidc.yaml` byte-for-byte unchanged.
- S16 (Q3) WHEN the keychain refuses a value as too large THEN the entry is stored with the refresh token only, login still succeeds, and the next operation refreshes.
- S17 (Q1) WHEN the browser cannot be launched THEN login prints the authorization URL and keeps waiting on the loopback listener.
- S18 (Q8) WHEN `qrtx tracker setup <kind> --login-issuer I --login-client-id C --yes` runs THEN `login.yaml` gains the host entry, `credentials.yaml` and `oidc.yaml` are unchanged, and a literal secret flag is refused.

## Decisions

- D1 The refresh token is stored in the OS keychain and read only by core. Rejected: a file under the config directory, because it would put a long-lived secret on disk; rejected: a plugin holding it, because a plugin process must hold nothing beyond one short-lived token.
- D2 Login bindings live in a new `login.yaml`, not in `oidc.yaml` or `credentials.yaml`. Rejected: new keys or a `source: login` in `oidc.yaml`, because an older core rejects the whole file on a key or value it does not know (`oidcHostKeys` in `src/qrtx-kit/oidc.go`), which is the trap D10 of `tracker-credentials-federated` avoided; an older core simply ignores `login.yaml`.
- D3 Generic OIDC through discovery with a public `client_id`; a `client_secret_env` names an environment variable for IdPs that insist on a secret at token exchange, and the secret is never written to a file. The login loader has its own refusal list (`client_secret`, `token`, `password`, `refresh_token`, `api_key`), because the shared `secretKeys` does not contain `client_secret`; a `client_secret_env` that starts with `QRTX_` is refused (the `QRTX_` prefix reaches plugins), and the name is never added to the plugin environment allowlist, so core alone reads it. Rejected: Google-only with hard-coded endpoints, because the user chose generic OIDC; rejected: relying on `secretKeys`, because it would let a literal `client_secret` through.
- D4 Authorization code with PKCE S256 on a loopback listener (RFC 8252), one callback, then close. Rejected: the device grant, because RFC 10027 describes cross-device phishing against it and the decision to refuse headless machines makes it unnecessary; rejected: a custom URL scheme, because loopback needs no OS registration.
- D5 The keychain library is `github.com/zalando/go-keyring` v0.2.8. In that module `keyring_darwin.go` hands the secret to `/usr/bin/security -i` on stdin, not in argv, `keyring_unix.go` is pure Go over D-Bus with no cgo, and Windows uses the Credential Manager. Rejected: calling `security` and `secret-tool` ourselves, because that re-implements what the library already does for three platforms; rejected: `99designs/keyring`, because it adds native bindings and file backends we do not want.
- D6 The ID token's signature is not verified; `iss`, `aud`, `nonce` and `exp` are. It arrives directly from the token endpoint over TLS, which OIDC Core allows to stand in for the signature check. Rejected: fetching and caching JWKS, because it adds a network fetch and key cache with no gain over the authenticated channel.
- D7 Tokens minted by login carry the client's `aud` (`client_id`). The binding's `audience` defaults to `client_id`, and must appear in the token's `aud`. The token kind defaults to `id`; `token: access` is accepted only for a JWT, because `checkClaims` skips the audience check for an opaque token (S19), and then `audience` is required, because an access token usually carries the API's audience, not the `client_id`. Rejected: an RFC 8693 token exchange for a different audience (IAP-style) now, because it is issuer-specific; deferred as `login-audience-exchange`.
- D8 Refresh runs under a lock file `login.lock` beside `login.yaml`, taken with `lockWithin(path, 40s)` (a non-blocking retry loop, so Windows' own 10 second give-up in `lockFile` does not apply), and re-reads the keychain entry after taking it; the fast path reads the entry before the lock. A refresh takes at most 35 seconds (D14), under both the 40 second wait and Windows' 60 second stale-lock takeover, so a waiter outlasts a legitimate holder. A wait that still times out re-reads the entry (Q10), and the lock errors are wrapped in an `auth` error naming `qrtx tracker login <host>`, not the sync text. Rejected: the per-repository state lock (`trackerStateDir`), because a login token belongs to the person and host, not to one repository; rejected: an unbounded `lockFile`, because a hung issuer would block every command and hook.
- D9 Only `login` is interactive. A refresh failure in any other path returns `auth` naming `qrtx tracker login <host>`. Rejected: opening the browser from a failed call, because the daemon and hooks run unattended.
- D10 Login hosts go through `execTracker.mint` after the `oidc.yaml` lookup and need the plugin to declare `bearer`, with the same `qrtx plugin update` refusal. The empty-host guard (`mint` returns nil when no host was reported) counts the hosts of `login.yaml` as well as `oidc.yaml`, so a login-only machine does not run its plugin unauthenticated; an `oidc.yaml` load error still aborts first. The scope error, `rejectedHint` and `oidcHint` texts for a login host name `login.yaml` and `qrtx tracker login <host>`, not `oidc.yaml`; `oidcHint` (which has no host argument and runs from `Capabilities`) also names `login.yaml` when that file has hosts, and its empty-bindings check counts login hosts. Rejected: a new auth scheme, because the envelope `credential` field already carries a bearer.
- D13 Login has its own mint path, `mintLogin`, not `mintCredentialExp`, which takes a `kit.OIDCBinding` and reads expiry only from a JWT `exp`. `mintLogin` returns the credential and an expiry taken from the stored entry or `expires_in`, and the result goes through `storeCredential` for in-memory reuse. Rejected: faking an `OIDCBinding`, because an opaque or non-JWT expiry would be zero and `storeCredential` drops a zero expiry.
- D14 Every HTTP request login and refresh make has a 15 second timeout, and every keychain call runs under a 5 second timeout (the library has none and takes no context: `security -i` and D-Bus calls can block on a locked keychain, so a timeout abandons a goroutine). A timed-out keychain call is an `auth` error naming login, and the process remembers that failure for the host for the rest of its life and fails at once on later calls, so a daemon draining the outbox with a locked keychain leaves at most one hung keychain call. The entry stores the `token_endpoint` and `revocation_endpoint` found at login, so a refresh needs one HTTP request, never discovery: its worst case is 15 seconds plus four keychain calls of 5 seconds (read before the lock, read after it, store, and the store without the cached token), 35 seconds (D8). After a remembered keychain timeout the re-read of D8 is skipped and the error names login. Rejected: relying on the library's own blocking, because a locked keychain could block a daemon that holds `login.lock`; rejected: retrying the keychain on every drain, because each retry would leak another hung call.
- D15 An `invalid_grant` answer to a refresh deletes the stored entry, keeping the binding in `login.yaml`, so every later call, including each daemon drain, fails locally with the login hint and makes no network request. Rejected: keeping the dead entry, because every later command would post the revoked refresh token to the issuer again.
- D11 The keychain entry stores the refresh token and, when it fits, the last short-lived token and its expiry; a value the store refuses as too large is stored without the cached token (S16). A forced refresh or a rejected credential drops the cached token from the entry as well as from memory, keeping the refresh token (S14). Rejected: refreshing in every process, because it costs a round trip per command and multiplies rotation races.
- D12 No gateway slot for login hosts in this change. Rejected: copying the `oidc` gateway fields now, because it doubles the surface; deferred as `login-gateway`.

## Risks

- Google's token endpoint may demand a `client_secret` for desktop clients even with PKCE (forum reports, no official statement) → `client_secret_env` covers it; the docs say Google is unverified and give no promise.
- The refresh token is a long-lived credential on the machine → it lives only in the OS keychain, behind the user's OS login, read only by core; `logout` and the revocation call remove it; documented as the one place qrtx holds a long-lived credential.
- A background daemon reading the keychain may hit an OS prompt or lock (a locked macOS keychain, a missing Secret Service session) → the read fails with an `auth` error naming login rather than blocking; not verified on a locked keychain.
- An IdP that requires an exactly pre-registered redirect URI (port included) rejects the ephemeral port → the docs say to register `http://127.0.0.1` as a loopback redirect, which RFC 8252 section 7.3 requires issuers to match on any port; an issuer that does not is out of scope.
- A refresh token rotated by a failed write could be lost → the entry is replaced only after the new token is stored, and a lost token forces one new login.
- A hostile process on the machine could bind the loopback port first or race the callback → ephemeral port, one callback, a `state` check, and PKCE make a stolen code useless without the verifier.
- A plugin that returns the minted token inside a successful result reaches stdout and the outbox, because redaction covers error messages and stderr, not result payloads → same limit as `oidc` bindings; documented, not hidden.
- A new dependency (`go-keyring`, `godbus/dbus`, `x/sys`) → task 1.2 builds with `CGO_ENABLED=0` for linux, darwin and windows before it is kept.

Deploy: ship the kit file loader and core together; `login.yaml` is written only by the new `setup` and `login`, and an older core ignores it, so a machine on an older core sees the host as unbound and gets its existing no-credential error. Plugins need `bearer` in `auth_schemes` (already true for Kaneo).

Rollback: run `qrtx tracker logout <host>` for each logged-in host first (it removes the keychain entry and revokes the token), then revert; `login.yaml` is harmless without the code. Reverting without logging out leaves refresh tokens in the keychain that nothing uses.

## Observed

- `src/core/tracker_exec.go:209-262` `execTracker.mint` loads `oidc.yaml`, looks up `f.Hosts[e.host]`, returns nil when the host is not bound, checks that the plugin declares `bearer` and `gateway`, then calls `mintCredentialExp` and caches by `tokenKey(host, scope)`.
- `src/core/tracker_oidc.go:178-205` `checkClaims` compares `aud` with the binding's audience and `email`/`sub` with `expect`; `jwtClaims` reads claims without verifying a signature.
- `src/qrtx-kit/oidc.go:63` `oidcHostKeys` lists the allowed keys, and `LoadOIDC` refuses any other key for the whole file; `src/qrtx-kit/credentials.go:66` `secretKeys` includes `secret`, `token` and `api_key`.
- `src/core/tracker_exec.go:407-492` `redactCredential` and `redactWriter` replace the minted token and gateway identity; they have no field for a refresh token.
- `src/core/lock_unix.go:11` `lockFile(path)` takes a blocking file lock; `src/core/tracker_state.go:15` computes the per-repository state directory.
- `src/core/cli/tracker.go` dispatches `setup`, `check`, `outbox` and the other subcommands by name; `trackerUsage` lists them.
- `go.mod` has no keyring or D-Bus dependency.
- Read in `go-keyring@v0.2.8` (downloaded to a temporary module and removed): `keyring_darwin.go` runs `exec.Command("/usr/bin/security", "-i")` and writes the command to its stdin pipe; `keyring_unix.go` has the build tag `linux` (no cgo) and imports `godbus/dbus/v5`.
- Web research, not verified against a real issuer: Google's published guidance says desktop apps are public clients and to use PKCE, while forum reports show its token endpoint answering `client_secret is missing`; RFC 8252 prefers loopback plus PKCE for a CLI with a browser; RFC 10027 (August 2026) names cross-device phishing against the device grant.
- `docs/providers.md:157` documents `oidc.yaml` and says neither file accepts a literal token; `docs/providers.md:182` documents the Kaneo routes.

## Assumptions

- A Kaneo, Planka or other plugin that declares `bearer` accepts an ID or access token from the user's IdP; whether a given tracker honours it is the gateway or tracker's concern, as for `oidc`.
- The OS keychain is unlocked while the person is logged in; this is not verified for a background daemon.
- Setting `QRTX_LOGIN` follows `QRTX_OIDC`: else `login.yaml` beside `credentials.yaml`.

## Non-goals

- Scrubbing a plugin's successful result payload: a plugin that returns the minted token there reaches stdout and the outbox, as with `oidc` bindings.
- Verifying or promising Google behaviour; no real issuer is available to test.
- The device grant, a custom URL scheme, or any file fallback for the refresh token.
- A gateway identity for login hosts, and token exchange for another audience.
- Group or role mapping, SCIM, Kaneo or Planka changes, or a qrtx-hosted exchange service.

## Deferred

- `login-gateway`: a gateway identity (`Proxy-Authorization`) minted from a login, like the `oidc` gateway slot.
- `login-audience-exchange`: RFC 8693 token exchange so a login can mint a token for an audience other than `client_id` (for example IAP).

## Tasks

- [x] 1.1 Add `src/qrtx-kit/login.go` (tests in `src/qrtx-kit/login_test.go`): `LoginBinding` (`issuer`, `client_id`, `client_secret_env`, `login_scopes`, `audience` (default `client_id`, required for `token: access`), `token: id|access` (default `id`), `expect`, `scopes`), `LoginPath` (`$QRTX_LOGIN`, else beside `credentials.yaml`), `LoadLogin`, `BindLogin`; refuse a literal secret and unknown keys; error when a host is also in `oidc.yaml`. verify: `go test ./src/qrtx-kit -run TestLoginFile` covers S15
- [x] 1.2 Add `src/core/login_store.go` (tests in `src/core/login_store_test.go`, dependency in `go.mod` and `go.sum`): a `secretStore` interface, the `go-keyring` implementation, `errKeychainUnavailable`, and the entry JSON (refresh token, optional token and expiry, issuer, client id); store without the cached token when the value is too large; wrap every keyring call in a 5 second timeout and remember a timeout per host for the process (D14), and store the `token_endpoint` and `revocation_endpoint` in the entry. verify: `go test ./src/core -run TestLoginStore` and `CGO_ENABLED=0 GOOS=linux go build ./src/... && CGO_ENABLED=0 GOOS=darwin go build ./src/... && CGO_ENABLED=0 GOOS=windows go build ./src/...` covers S12,S16,S20,S23
- [x] 1.3 Add `src/core/login_flow.go` (tests in `src/core/login_flow_test.go` and `src/core/login_logout_test.go`): discovery with the issuer and HTTPS-or-loopback checks, 15 second HTTP timeouts, PKCE, the loopback listener (one callback, timeout, close), the code exchange, `state`, `nonce`, `iss` and `aud` checks, browser launch with the print-URL fallback, and the revocation call. verify: `go test ./src/core -run TestLoginFlow` covers S1,S2,S3,S4,S5,S6,S17,S19
- [x] 1.4 Add `src/core/login_refresh.go` (tests in `src/core/login_refresh_test.go`) with `mintLogin` (D13): return the stored token when it has margin, otherwise refresh under `login.lock` with a bounded wait using `lockWithin` from `src/core/sync.go` (read before the lock, again after it, and again when the wait times out), store the rotated token, drop the cached token on a forced refresh, map `invalid_grant` to an `auth` error naming `qrtx tracker login <host>` after deleting the entry (D15), map timeouts and lock errors the same way, and refuse a non-JWT access token itself (`checkClaims` returns nil for one, S19). `login` itself takes the lock only to store. verify: `go test ./src/core -run TestLoginRefresh` covers S7,S8,S10,S14,S20,S21
- [x] 1.5 In `src/core/tracker_exec.go` (tests in `src/core/login_mint_test.go` and `src/core/login_extra_test.go`, and `src/core/login_refresh.go` for `withoutLoginSecrets`) make `execTracker.mint` fall through to `login.yaml` when `oidc.yaml` has no entry for the host (same `bearer` and scope checks, `fresh` forces a refresh, expiry from `mintLogin` into `storeCredential`), make the empty-host guard count `login.yaml` hosts, give login-specific scope, `rejectedHint` and `oidcHint` texts, and scrub the refresh token and minted tokens from mint and refresh errors and the redaction secrets before `e.fail` and before an outbox `LastError` is written. verify: `go test ./src/core -run TestLoginMint` covers S9,S13,S14
- [x] 1.6 In `src/core/cli/tracker.go` (with the new `src/core/cli/login.go`, the setup flags in `src/core/cli/setup.go` and tests in `src/core/cli/login_test.go`) dispatch `login <host>` and `logout <host>` before `RepoRoot` (like `merge-driver`), extend `trackerUsage`, and add `--login-issuer`, `--login-client-id`, `--login-scope`, `--login-client-secret-env` and `--audience` to `setup` (written after asking). verify: `go test ./src/core/cli -run TestTrackerLogin` covers S11,S12,S18,S22
- [x] 1.7 Document the section in `docs/providers.md` (what is stored where, the loopback redirect to register, Google unverified, headless refusal, logout before downgrade) and add the changelog entry as the fragment `changelog.d/tracker-login-pkce.md` (the repo collects fragments now, so `CHANGELOG.md` is not edited). verify: `grep -n 'tracker login' docs/providers.md CHANGELOG.md`

## Validate

- [x] V1.1 go test ./src/qrtx-kit -run TestLoginFile covers S15
- [x] V1.2 go test ./src/core -run 'TestLoginStore|TestLoginFlow|TestLoginRefresh|TestLoginMint' covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S12,S13,S14,S16,S17,S19,S20,S21,S23
- [x] V1.3 go test ./src/core/cli -run TestTrackerLogin covers S11,S12,S18,S22

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/tracker-login-pkce/change.sdd.md`, passed through `finish-propose` before any code.
- C2 Rule 2 → the plan stays a local commit; nothing is pushed until the code is ready, and the first push carries the plan, the code and the archive together after `finish-apply` exits 0 and `/sdd-archive` has run.
- C3 Rule 3 → V1.1 to V1.3 use `-run` filters or one package.
- C4 Rule 4 → edits use the Edit tool and no edit is chained with a test, commit or push.
- C5 Rule 5 → the cross-compile builds in task 1.2 and any run over a minute go in the background.
- C6 Rule 6 → tests that start a loopback listener close it, tests fake the keychain through the store interface and never touch the developer's real keychain, and this planning worktree is removed after the plan merges.

## Review

- R1 A4,S9,D10 the design sends the short-lived token in every non-capabilities request, so "in no plugin request" was false → A4 and S9 now allow it only in the `credential` field and require the refresh token nowhere.
- R2 S9 redaction covers error messages and stderr, not successful results, and mint errors reach `e.fail` and an outbox `LastError` unredacted → S9 and task 1.5 scrub both token kinds from mint and refresh errors and the outbox write; the result-payload limit is a named Risk.
- R3 D3 `secretKeys` does not contain `client_secret`, and a `QRTX_`-prefixed `client_secret_env` would reach plugins → D3 gives the login loader its own refusal list, refuses a `QRTX_` name and keeps the name off the plugin allowlist.
- R4 D10,Q2 the empty-host guard fires only when `oidc.yaml` has hosts, so a login-only machine would run its plugin unauthenticated → D10 counts `login.yaml` hosts and states that an `oidc.yaml` load error aborts first.
- R5 D10,Q6 `mintCredentialExp` takes a `kit.OIDCBinding` and zero expiry is dropped → new D13, `mintLogin` with expiry from the entry.
- R6 D11,S14 a rejected token survived in the keychain and was reloaded by the next process → D11 and S14 drop the cached token from the entry too.
- R7 D9,D10 messages for a login host named `oidc.yaml` → D10 gives login-specific hint texts.
- R8 D7,Q6,S13 `checkClaims` skips the audience for an opaque access token → Q11, D7 and S19: id token by default, access token only when a JWT.
- R9 Q9,S1,S6 the loopback fake issuer needs `http` endpoints → Q9 and S6 allow `http` only for a loopback issuer.
- R10 D8,Q4 `lockFile` is unbounded and Windows takes over a lock after 60 seconds → D8, D14, Q10, S20, S21 bound the wait, the HTTP calls and the keychain calls, re-read the entry on a timeout, and keep `login` off the lock during the browser wait.
- R11 D9,A3 go-keyring has no timeout, so a locked keychain could block a daemon → D14 and task 1.2 wrap every keyring call in a timeout.
- R12 A1,D12 `RepoRoot` runs before subcommand dispatch → task 1.6 and S22 dispatch `login` and `logout` before it.
- R13 D2 an older core meets `login.yaml` → not a conflict because it has no reader for the file, so `mint` returns nil and the plugin gives its no-credential error.
- R14 S15 `setup` could rewrite `oidc.yaml` → not a conflict because the login path never calls `BindOIDC`.
- R15 S16,D11 the too-large error → not a conflict for macOS and Windows (4096-byte and credential-blob limits in the module source); the Linux build has no such limit and stores the full entry.
- R16 D5 → not a conflict because it matches the downloaded module source.
- R17 A3,S8 → not a conflict because `auth` errors are retryable and the outbox keeps the entry.
- R18 C1-C6 → not a conflict because they match Rules 1 to 6 in order.
- R19 hint uncited-callers (`lockFile`, D8) → not a conflict because `login.lock` is a different path from the sync and daemon locks.
- R20 hint uncited-callers (`trackerStateDir`, D8) → not a conflict because D8 rejects the per-repository state directory.
- R22 D14,D8,Q10,S20 a keychain timeout remembered per host contradicts the re-read after a lock timeout → D14 and S20: after a remembered timeout the re-read is skipped and the error names login; a valid token is used only if the keychain answers.
- R23 D14,D8,S10 the 35 second bound counted three keychain calls but task 1.4 makes four, and a Windows waiter gave up at 10 seconds while a holder could run 35 → D14 counts four (35 seconds); D8 waits with `lockWithin(path, 40s)`, a retry loop that bypasses `lockFile`'s 10 second give-up, longer than any refresh and shorter than the 60 second takeover.
- R24 D8,Q10 `lockWithin` errors name sync and `wait <= 0` falls back to the blocking lock → D8 fixes the wait at 40 seconds and wraps lock errors in the login `auth` error; task 1.4 does the wrapping.
- R25 D7,Q11,task 1.1 task 1.1 had no defaults for `audience` and `token`, and `checkClaims` skips an opaque access token → task 1.1 states the defaults and the access-token requirement; task 1.4 refuses a non-JWT access token itself.
- R26 D10,task 1.5 `oidcHint` takes no host and runs from `Capabilities`, so a login-only machine got no hint → D10 and task 1.5: it names `login.yaml` when that file has hosts and counts login hosts.
- R27 D15,S8,S10 a losing process could delete the winner's rotated entry on `invalid_grant` → not a conflict because the refresh token comes from the re-read made after the lock and the winner stores before it unlocks.
- R28 hints uncited-writer `XDG_CONFIG_HOME` and uncited-callers `trackerStateDir`, `lockFile` (second pass) → not a conflict because those use other files or per-repository state; the plan changes none of them.
- R29 apply, critic F1 F3 F4 F7 logout ran without `login.lock`, was blocked by an unreadable `login.yaml`, left a corrupt entry, and closing the listener could cut the browser's answer → fixed: logout runs under `login.lock`, a `login.yaml` error only warns, a corrupt entry is deleted, and the listener shuts down gracefully (2 seconds).
- R30 apply, critic F5 F6 a plain plugin `auth` error rewrote the keychain entry, and `client_secret_env` could reach a plugin through the allowlist or the full-environment case → fixed: the keychain token is dropped only on a `retry_credential` rejection, and `withoutLoginSecrets` filters both environment paths.
- R31 apply, critic F2 a remembered keychain timeout is never cleared in a long-lived process → set aside: D14 decides it on purpose (at most one hung call, a restart clears it).
- R32 apply, task 1.7 and new API → not a conflict, recorded: the changelog entry is the fragment `changelog.d/tracker-login-pkce.md`; core gained `RunLogin`, `RunLogout`, `SetLoginHooks`, `ErrLoginNoEntry` and `ErrLoginKeychainUnavailable` as the test seam for the CLI package. S10 is proven with two goroutines holding separate lock descriptors, not two OS processes.
- R21 hint `XDG_CONFIG_HOME` (`plugin_install.go`, `tracker_identity.go`, `telemetry/store.go`) → not a conflict because those use other subdirectories of the same base; `login.yaml` sits beside `credentials.yaml`.
