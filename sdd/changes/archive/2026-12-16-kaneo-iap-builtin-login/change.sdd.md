```change
name: kaneo-iap-builtin-login
status: complete
packages: []
```

## Why

Kaneo behind Google IAP works today only through an external helper (`iap-token.py`) plus a shared OAuth client JSON, both named by absolute path in `oidc.yaml`. That setup cannot be copied to another PC or OS, and on Linux and Windows the helper keeps its refresh token in a plain file. `qrtx tracker login` could replace it, but `docs/providers.md` says an IAP-style audience is not supported and a Google login is unverified. The approach: teach `login.yaml` the Google IAP shape (a login client, a separate IAP audience, a client secret read by reference), add one setup flag that writes the whole binding, and make the OS credential stores, bootstrap flow, tests and docs match.

## User request

Built-in IAP sign-in for `qrtx tracker login`, with cross-platform secure token storage. Six asks: (1) `login.yaml` accepts an IAP audience separate from `client_id`, Google as issuer including a desktop client whose secret is not secret (`client_secret_file` or the OAuth client JSON), and `as: gateway` with that token; (2) a setup flag that writes the whole binding (`--login-google-iap --oauth-client ... --audience ...`); (3) `oidc.yaml` helper arguments accept `~`, `$HOME`, `%USERPROFILE%`, plus a named built-in helper; (4) real credential stores on macOS, Linux and Windows for the refresh token, with no silent plain-file fallback; (5) `qrtx tracker login <host>` bootstraps from a short config (prints the URL when no browser opens, prints the signed-in Google account) and `qrtx tracker check` gets a read-only mode; (6) tests (fake Google issuer, keychain tests per OS in CI) and docs (Kaneo-behind-IAP section for a new PC on each OS, secret sharing and rotation).

## Acceptance

- On a clean machine with only a short `login.yaml` host entry, `qrtx tracker login <host>` signs in with Google, prints the account, and a later `qrtx tracker check` reaches Kaneo through IAP with no helper script and no absolute path.
- The minted token's audience is the IAP client id the binding names (`audience`, which equals the login client id for a desktop client the IAP allowlists), it goes in the gateway slot, and the Kaneo host stays `keyless: true`, so no Kaneo key is stored anywhere.
- `qrtx tracker setup kaneo ... --login-google-iap --oauth-client <ref> --audience <id>` writes that binding in one call.
- The refresh token lives only in the OS store on all three platforms; a machine with none fails with a hint and writes no file.
- `qrtx tracker check --read-only` creates no issue.
- `docs/providers.md` has a per-OS new-PC section and a secret sharing and rotation note.

## Requirements

- Q1 The login binding SHALL read a Google desktop client secret by file reference (`client_secret_file`, the OAuth client JSON or a one-line file) and refuse a binding that also sets `client_secret_env`.
- Q2 `qrtx tracker login` and every refresh SHALL work against a Google-shaped issuer using that secret, and the minted ID token SHALL go in the gateway slot of a `keyless` Kaneo host.
- Q3 Login SHALL print the signed-in account and, when no browser opens, the authorization URL.
- Q4 `setup ... --login-google-iap --oauth-client <file>` SHALL write the whole binding (`login.yaml` and `keyless: true`) in one call, and leave nothing half written when it stops.
- Q5 A helper argument in `oidc.yaml` SHALL expand a leading `~` and `$HOME`, `${HOME}` and `%USERPROFILE%` wherever they stand in the argument (so `--flag=$HOME/x` works) when the helper runs, and nothing else.
- Q6 The refresh token SHALL live only in the OS store on macOS, Linux and Windows; a machine without a usable store SHALL fail with a per-OS hint and write no file.
- Q7 `qrtx tracker check --read-only` SHALL perform no create, transition or other write on any backend.
- Q8 CI SHALL run a real store round trip on Linux, macOS and Windows.
- Q9 Existing logins (`client_secret_env`, `exchange`, other issuers, bearer slot) SHALL behave as before.
- Q10 The client secret value SHALL never appear in output, errors, the keychain entry or `login.yaml`.

## Scenarios

- S1 (Q1) WHEN `client_secret_file` names a Google client JSON with `installed.client_secret` THEN core reads that value for code exchange and refresh, and a second binding with `client_secret_env` and `client_secret_file` together is refused at load with the host named.
- S2 (Q1) WHEN the file is missing, empty, unreadable or has no secret THEN login and mint fail with an `auth` error naming the host and the path, never the contents, and the stored refresh token is kept.
- S3 (Q1) WHEN the file is more permissive than 0600 on Unix THEN core warns once on stderr and still works (a desktop secret is shared by design, D4).
- S4 (Q2) WHEN a fake Google issuer (accounts.google.com-shaped discovery, secret required on the token endpoint, id_token `aud` equal to the client id) serves a login THEN login stores the refresh token in the store, and a later mint refreshes with the file secret and returns the ID token as the gateway credential of a `keyless` host, with `Authorization` untouched. MODIFIES the providers.md statement that a Google login is unverified.
- S20 (Q2) WHEN the issuer is `https://accounts.google.com` THEN the authorization URL carries `access_type=offline` and `prompt=consent` (Google issues a refresh token only then) and never the `offline_access` scope, and for another issuer the URL is byte-for-byte what it was; the no-refresh-token error for Google says to sign in again with consent instead of suggesting `offline_access`.
- S21 (Q2) WHEN Google's ID token carries `iss` as `accounts.google.com` or as `https://accounts.google.com` THEN login accepts both, and for any other issuer a different `iss` is still refused.
- S22 (Q2) WHEN a refresh answer from the issuer has no `refresh_token` (Google does not rotate it) THEN the stored refresh token is kept and the next refresh still works.
- S5 (Q2) WHEN the fake issuer returns a token whose `aud` is not the binding `audience` THEN the mint fails with the audience error and nothing is cached.
- S6 (Q3) WHEN login succeeds and the ID token has an `email` claim THEN stdout says `logged in to <host> as <email>`; without the claim it says `logged in to <host>`; the email is never taken from an unverified field other than the checked ID token.
- S7 (Q3) WHEN the browser cannot be launched THEN login prints the full authorization URL and keeps waiting, on a clean machine with no other files than `login.yaml` and the client file.
- S8 (Q4) WHEN `setup kaneo --url U --project P --login-google-iap --oauth-client F` runs on an empty config THEN `login.yaml` has the host with issuer `https://accounts.google.com`, `client_id` from F, `client_secret_file` pointing at F (written as `~/...` when F is under the home directory, so the file copies to another PC and OS), `login_scopes: [email]`, `as: gateway`, `audience` = F's client id (or `--audience`), and `credentials.yaml` has the host `keyless: true`; re-running changes nothing and says `unchanged`.
- S9 (Q4) WHEN `--login-google-iap` is combined with `--login-issuer`, `--oidc-helper`, `--token-env`, `--token-command`, `--token-keychain` or a literal secret flag THEN setup refuses before writing anything; the old `--keyless` with `--login-issuer` refusal is unchanged.
- S23 (Q4) WHEN `oidc.yaml` already binds the host THEN setup refuses before writing, names `oidc.yaml` and says to remove that entry first (setup never deletes a binding).
- S10 (Q4) WHEN the second of the two writes fails (the test makes `credentials.yaml` unwritable, for example a directory in its place) THEN the first is restored to its prior content and setup exits non-zero naming both files.
- S11 (Q5) WHEN a helper is `[python3, ~/x.py, --oauth-client, %USERPROFILE%/c.json, $HOME/d]` THEN each argument expands to the user's home at run time on every OS; `$OTHER`, `${OTHER}` and `%OTHER%` stay literal; and when the home directory cannot be determined the helper does not run and an `auth` error says so.
- S12 (Q5) WHEN `oidc.yaml` is saved or printed THEN the unexpanded text is what is stored and shown.
- S13 (Q6) WHEN no Secret Service answers on Linux THEN login refuses before opening anything, the message names the Secret Service (gnome-keyring, KeePassXC) and a `helper` or `source` binding in `oidc.yaml` as the way on, and no file is created anywhere under the config or home directories.
- S14 (Q6) WHEN the Windows store refuses the entry as too large THEN the entry is stored again without the cached token and login still succeeds (existing guard kept).
- S15 (Q6) WHEN the same login is read by a second qrtx process on the same OS user THEN it finds the entry.
- S16 (Q7) WHEN `qrtx tracker check --read-only` runs against a recording fake plugin THEN the plugin saw only read operations, the output says `read-only`, and `--read-only` with `--allow-writes` is refused; plain `check` without `--allow-writes` also makes no write (pinned by the same recording test).
- S17 (Q8) WHEN the CI keychain job runs THEN each of ubuntu (gnome-keyring under dbus), macos and windows sets, gets, replaces and deletes a uniquely named entry in the real store and removes it even when an assertion fails.
- S18 (Q9) WHEN a binding uses `client_secret_env`, `exchange`, `as: bearer` or a non-Google issuer THEN every existing login test still passes unchanged, and an old core reading a `login.yaml` that has `client_secret_file` refuses the whole file (documented rollback).
- S19 (Q10) WHEN a token endpoint error echoes the client secret THEN the printed error shows `[redacted]`; the keychain entry JSON and `login.yaml` hold only the path.

## Decisions

- D1 Reuse the existing `audience` field for the IAP client id and add no new audience key and no refresh-time `audience` parameter. Rejected: a new `iap_audience` key sent on refresh, because the working helper does not need it, nothing here has run it against Google, and it would MODIFY the promise that `exchange` and a top-level `audience` stay apart without a user. Because no new field exists, the cached-token-by-audience guard of the exchange code is not needed; the existing check that a cached token's aud matches the binding stays.
- D2 Add `client_secret_file` to `login.yaml`: a path to a 0600 file that is either the Google OAuth client JSON (read `installed.client_secret`, also `web`) or a one-line secret, with `~`, `$HOME` and `%USERPROFILE%` expanded; setting both it and `client_secret_env` is refused. Rejected: a literal `client_secret` key, because Rule 8 forbids values in files.
- D3 `--login-google-iap --oauth-client <file> [--audience <id>]` writes `login.yaml` (issuer `https://accounts.google.com`, `client_id` and the secret file path taken from the JSON, `as: gateway`, `login_scopes: [email]` (`openid` is added by core), `audience` defaulting to the JSON's `client_id`) and the host's `keyless: true` in `credentials.yaml` in one call. Rejected: keeping the separate-call refusal at `src/core/cli/setup.go:146` for this flag, because the user asked for one command; the refusal stays for every other flag combination.
- D4 (the user's answer: the owner of this secret is the end user who needs the feature, so no owner, expiry or rotation keys are required and a looser file mode warns) A Desktop client secret is named by file reference, with the owner and rotation note carried in `docs/providers.md` (`owner`, `expires`, `rotated` keys are not added: it is not confidential, per Google, and the file is shared by design). Rejected: forcing `owner`/`expires` keys on this one reference, because a shared non-confidential client secret has no per-person owner. A file looser than 0600 on Unix warns and works instead of refusing, because a copied shared file often arrives with a wider mode and a refusal would break the new-PC path; rejected: refusing, for that reason.
- D5 Real-store CI is one new job `keychain` in `.github/workflows/ci.yml` on ubuntu, macos and windows that runs only the real-store round trip test (`TestRealKeychainRoundTrip`, skipped unless `QRTX_REAL_KEYCHAIN=1`), not the full suite; the Windows job does not restore `disable-windows-ci`. Per the user's answer. Rejected: restoring the full Windows matrix, because Windows releases are still deferred and that change owns it.
- D6 The oidc helper route gets path expansion only; the named built-in for IAP is the login route itself, and docs retire `iap-token.py` in favour of it. Rejected: a new `oidc.yaml` preset that launches a bundled script, because login already mints the same token with the OS store and would leave two ways to do one thing.
- D7 `check --read-only` is an explicit flag that refuses `--allow-writes`; plain `check` already writes nothing on a hosted backend without `--allow-writes` (Observed), so the work there is a test that proves it, not new behaviour. Rejected: changing the default, because the file backend check uses a temp copy and must keep running its writes there. The file backend under `--read-only` skips its temp-copy writes.
- D9 Google-only behaviour (auth URL parameters, the two `iss` forms) is keyed on the binding issuer equalling the package variable `googleIssuer` (`https://accounts.google.com`), which tests point at the loopback fake. Rejected: a `provider: google` key in `login.yaml`, because it adds a field every older core refuses and the issuer URL already says it.
- D8 The signed-in account comes from the `email` claim of the ID token that `checkIDToken` already verified, printed only to stdout. Rejected: calling the userinfo endpoint, because it adds a network call and a second source of identity.

## Risks

- Google's real token endpoint behaves differently from the fake (extra consent, secret rules, 7-day refresh expiry for apps in testing mode) → the docs say CI proves the flow against a fake only, and give the one manual check (`qrtx tracker login`, then `qrtx tracker check`) plus the re-login hint on `invalid_grant`.
- The shared client secret is copied between PCs → the docs name where to keep it (0600, outside any repo), who can rotate it (whoever owns the OAuth client in the Google project) and the rotation steps (new secret in the client, replace the file everywhere; a person re-logs in only if Google rejects the old refresh token, which this plan does not verify); core warns on a looser mode (S3).
- `client_secret_file` reads a file at refresh time, so a moved file breaks a working login → the error names host and path (S2) and keeps the refresh token.
- Expanding `$HOME` could leak or surprise → only `~`, `$HOME`, `${HOME}`, `%USERPROFILE%` expand, other variables stay literal, nothing is rewritten on disk (S11, S12).
- The real-store CI job may be flaky on Linux (D-Bus and keyring unlock) → it runs one test, uses a unique entry name, cleans up in `t.Cleanup`, and the maintainer decides in the branch rules whether it is a required check, which this change does not set.
- Windows CI cost and the old reason for turning it off → one small job, keychain test only (D5).
- PRs: one for the change.

Deploy: ship core and kit together (one binary); `login.yaml` with `client_secret_file` is read only by this version, so update every machine's qrtx before editing its `login.yaml`, and keep the old `oidc.yaml` helper binding until the machine is ready to switch, then remove that host's `oidc.yaml` entry and write the login binding in the same step, because a host bound in both files is refused (`checkLoginOIDCOverlap`).

Rollback: remove `client_secret_file` from `login.yaml` (`as` and `audience` already exist and stay), run `qrtx tracker logout <host>`, put the helper binding back in `oidc.yaml` by hand, then downgrade; an older core refuses a `login.yaml` that holds the new key.

## Observed

- `src/core/login_store.go` stores the refresh token through `github.com/zalando/go-keyring` (`keyringStore`), which already targets macOS Keychain, Windows Credential Manager and the Linux Secret Service; `vaultProbe` refuses login before any browser opens when none answers, and `docs/providers.md` ("Headless machines") says nothing is written to disk. So the plain-file fallback is in the external helper, not in core.
- `src/qrtx-kit/login.go`: `LoginBinding` has `client_secret_env` (no file form), `audience` (the aud the minted token must carry, default `client_id`), `as: gateway` and an RFC 8693 `exchange` block. `docs/providers.md` says Google does not support RFC 8693 for IAP.
- `src/core/login_refresh.go` `refreshLogin` posts `grant_type=refresh_token`, `client_id` and an optional `client_secret`; it sends no `audience` parameter.
- `src/core/login_flow.go` `clientSecret` reads only `client_secret_env`; `src/core/cli/login.go` `loginFromFlags` and `src/core/cli/setup.go` build the binding from `--login-*` flags.
- `src/qrtx-kit/oidc.go` `OIDCPresets` holds one preset, `gcloud-id-token`; `Helper` is an argv with no path expansion.
- `.github/workflows/ci.yml` runs Linux and one macOS job; Windows is off on purpose (sdd change disable-windows-ci, the comment names how to restore it).
- `src/core/tracker_review.go` `checkReviewStatus` creates and cancels a throwaway issue when `allowWrites` is set; `CheckTracker` in `src/core/tracker_open.go` takes `allowWrites`.
- The helper that works today, `~/.config/qrtx/iap-token.py` (read, not run): signs in with a Desktop OAuth client (loopback, PKCE, scope `openid email`, `access_type=offline`), then mints with a plain `grant_type=refresh_token` post carrying `client_id` and `client_secret` and no `audience`, and uses the returned `id_token`. It reads the client from `installed.client_id`, `installed.client_secret`, `auth_uri`, `token_uri` in `~/.config/qrtx/kaneo-iap-client.json` (mode 0600).
- `~/.config/qrtx/oidc.yaml` binds the Kaneo host with `gateway: helper: [python3, /Users/aurora/.config/qrtx/iap-token.py, ...]` and `audience:` equal to that JSON's `client_id`; `credentials.yaml` binds the host `keyless: true`. So today the IAP audience IS the desktop client id (the IAP allowlists it under `iap.programmatic_clients`), and no refresh-time audience is needed.
- `src/core/cli/setup.go:146` refuses `--keyless` together with `--oidc-helper` or `--login-issuer` ("run the login or oidc setup in a separate call").
- `docs/providers.md` ("Issuer requirements and caveats") says Google does not make an RFC 8693 exchange work for IAP, and the `exchange` block cannot be combined with a top-level `audience`.
- `src/core/tracker/conformance.go:45` and `src/core/tracker_review.go:371` skip every create and transition unless `allowWrites`; `src/core/cli/tracker.go:613` passes `--allow-writes` only. So a plain `qrtx tracker check` on a hosted backend already writes nothing (the throwaway issue needs `--allow-writes`, per `docs/providers.md:473`); only the file backend runs its writes on a temp copy.
- `src/core/login_flow.go:464-467` already prints the authorization URL when `openBrowser` fails and keeps waiting; `login_flow.go:539` prints only `logged in to <host>`.
- Run on this machine: `qrtx change propose-context --change kaneo-iap-builtin-login` printed `score: context` and warned the Kaneo tracker at `localhost:5173` is unreachable, so no card was made for this change (`qrtx tracker card kaneo-iap-builtin-login` later).

## Assumptions

- The IAP in front of Kaneo allowlists the Desktop client itself, so the minted ID token's `aud` is the login `client_id` and the existing `audience` field (default `client_id`) is enough: no new audience key and no refresh-time `audience` parameter. This is the shape the working helper uses (see Observed). A resource whose IAP client differs from the login client would need Google's refresh-time `audience` parameter, which nothing here has run; it is Deferred.
- Google's token endpoint wants the desktop client's `client_secret` on code exchange and refresh (the helper sends it). Tests use a fake issuer; nothing here runs against real Google, so the docs keep a "not verified against real Google by CI" line.
- The helper route in `oidc.yaml` stays supported (ask 3 says "if the helper route stays supported").
- A Google desktop client secret is not confidential, so a file reference is acceptable under constitution Rule 8 when the file is outside any repo and mode 0600.

## Non-goals

- Service-account or workload-identity IAP tokens (already `gcloud-id-token`).
- Non-Google issuers and non-IAP gateways.
- Any plain-file token store, even as a fallback.

## Deferred

- A login client different from the IAP client (Google's refresh-time `audience` parameter): unverified, no use today; plan it in its own slug if a deployment needs it. Until then `audience` must equal what the issuer puts in `aud`.

## Tasks

### Phase google-iap-login
{: id="phase-01" status="accepted" file="phases/01-google-iap-login.md"}

### Phase setup-and-portable-paths
{: id="phase-02" status="accepted" file="phases/02-setup-and-portable-paths.md"}

### Phase credential-stores-and-ci
{: id="phase-03" status="accepted" file="phases/03-credential-stores-and-ci.md"}

### Phase bootstrap-and-check
{: id="phase-04" status="accepted" file="phases/04-bootstrap-and-check.md"}

### Phase docs
{: id="phase-05" status="accepted" file="phases/05-docs.md"}


## Validate

- [ ] V1.1 `go test ./src/qrtx-kit -run 'TestLoginClientSecretFile'` covers S1,S2,S18
- [ ] V1.2 `go test ./src/core -run 'TestGoogleAuthURL|TestGoogleIAPLogin|TestClientSecretFile|TestLoginAccountPrinted|TestLoginPrintsURL'` covers S2,S3,S4,S5,S6,S7,S19
- [ ] V1.2b `go test ./src/core -run 'TestGoogleIssForms|TestGoogleRefreshNoRotation'` covers S21,S22
- [ ] V1.3 `go test ./src/core/cli -run 'TestSetupLoginGoogleIAP'` covers S8,S9,S10
- [ ] V1.4 `go test ./src/core -run 'TestOIDCHelperPathExpansion'` covers S11,S12
- [ ] V1.5 `go test ./src/core -run 'TestLoginStoreHeadless|TestLoginFlowTooBigStillLogsIn|TestLoginStoreNoFile'` covers S13,S14,S15
- [ ] V1.6 `go test ./src/core/cli -run 'TestTrackerCheckReadOnly'` covers S16
- [ ] V1.7 `QRTX_REAL_KEYCHAIN=1 go test ./src/core -run TestRealKeychainRoundTrip` on each OS in the CI `keychain` job covers S17, with `TestCIKeychainJob` (a shape check of the workflow) and a green run of the `keychain` job on the PR as the evidence
- [ ] V1.8 `go test ./src/core -run 'TestLogin|TestOIDC' -count=1` in the targeted login files covers S18
- [ ] V1.9 `go test ./src/core -run TestDocsIAPLogin` covers the docs acceptance bullets

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan, written with `/sdd-propose` before any code.
- C2 Rule 2 (plan, code and archive in one PR) → one PR for the change (Risks `PRs:` line); task 5.4 archives on the same branch.
- C3 Rule 3 (Validate lines are targeted) → every Validate line names a `-run` filter and package; V1.8 is a filtered run, not `./...`.
- C4 Rule 4 (Edit tool, no chained edit and test) → apply edits with the Edit tool and runs tests as separate commands.
- C5 Rule 5 (long runs in the background) → the CI keychain job and any run over a minute go in the background.
- C6 Rule 6 (no useless folders) → tests use `t.TempDir()`; the real-store test removes its entry in `t.Cleanup`; task 5.4 checks `git worktree list`.
- C7 Rule 7 (one go-ahead) → the user's answer to the Windows question plus plan acceptance; the go-ahead for push and PR is asked once at apply.
- C8 Rule 8 (credentials by reference) → `client_secret_file` and `--oauth-client` store a path, never the value (S19); the refresh token stays only in the OS store (S13); the secret is a shared non-confidential desktop secret whose owner and rotation note live in `docs/providers.md`, with the exemption argued in D4; no flag takes a secret value (S9).
- C9 Rule 9 (sync the base) → task 5.4 runs `qrtx change sync-base` when `pr_sync` is set.

## Review

- R1 S20 D1 The login flow never asked Google for a refresh token (`buildAuthURL` sends neither `access_type=offline` nor `prompt=consent`, and the error suggests `offline_access`, which Google refuses), so S4 would fail on real Google while passing on the fake → added S20 and task 1.4a, and `login_scopes: [email]` in S8/D3 so the ID token carries the account for S6.
- R2 A1 S8 `client_secret_file` written as the absolute path the user typed contradicts "no absolute path" and the copy-to-another-PC goal → setup writes `~/...` for a file under the home directory (S8, task 2.2).
- R3 S15 "under a different OS user it finds none" cannot be tested in CI and the store, not qrtx, enforces it → dropped from S15.
- R4 D4 a "comment the setup writes" in `login.yaml` is not possible, because the writer rewrites the file without comments → the owner and rotation note live in `docs/providers.md` only.
- R5 Q7 D7 "any backend" against the file backend's temp-copy writes → D7 says `--read-only` skips them; S16 covers a recording plugin, and task 4.3 covers the file backend.
- R6 uncited hint `.claude/skills` (skills paths) is unrelated to credentials or login → not a conflict because the change touches no skill file.
- R8 task 1.4 task 1.4b S21 The fake could not reach the Google-only code because the issuer is a loopback URL → D9 and a `googleIssuer` test hook created before the fake (tasks 1.4, 1.6), and S21 is tested by calling `checkIDToken` directly with the real constant.
- R9 task 1.2 task 2.1 The `ExpandHome` helper was created in phase 2 but used in phase 1 → created in task 1.2; 2.1 only calls it.
- R10 S5 `checkIDToken` checks `aud` against `client_id` before `pickToken` checks `audience`, so with equal values S5's "audience error" never fires → task 1.6 uses an `audience` different from `client_id`.
- R11 D3 task 2.2 "scopes `openid email`" would set the repo/project scope list → removed; `login_scopes: [email]` only.
- R12 Deploy S8 A host bound in both `oidc.yaml` and `login.yaml` is refused → Deploy says to switch in one step, and S23 and task 2.2 refuse setup while `oidc.yaml` binds the host.
- R13 S13 D6 The headless hint named a helper the docs retire → it names any `helper` or `source` binding, for example `gcloud-id-token`.
- R14 Rollback `as` and `audience` already exist in `loginHostKeys` → rollback removes only `client_secret_file`.
- R15 task 1.3 Lines 64-78 are `withoutLoginSecrets`, not a secret reader; the one reader is `clientSecret` → task 1.3 rewritten to scrub the file's value, 1.2 owns the reader.
- R16 tasks 3.1, 5.1 Verify lines named tests no task created → the tasks now create `TestLoginStoreHeadless` and `TestDocsIAPLogin`.
- R17 S17 A YAML shape test cannot prove a real round trip → V1.7 names a green `keychain` run on the PR as the evidence.
- R18 S10 No fault hook named → the test makes `credentials.yaml` unwritable by putting a directory in its place.
- R19 D4 M4 S3 vs Rule 8 owner, expiry and 0600 → the user decided this is acceptable: the owner is each end user, so D4 records the exemption.
- R20 S22 `refreshLogin` already keeps the stored token when the answer omits one (`login_refresh.go:260`) → not a conflict; task 1.6 pins it with a test.
- R7 C4 "noted in each phase's first task" is a claim no phase file makes → the constitution line now says agents use the Edit tool and run tests as separate commands.
