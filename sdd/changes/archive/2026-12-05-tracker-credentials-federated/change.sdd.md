```change
name: tracker-credentials-federated
status: complete
packages: []
issues: []
```

## Why

Every tracker plugin authenticates with a token that a person or a CI job holds (`token_env` or `token_command`, `providers/kit/credentials.go`). For Kaneo and Planka that is a long-lived API key on every laptop. Issue #111 asks for company-SSO (OIDC) sign-in and CI workload identity, so no static secret sits on each machine.

Approach: qrtx consumes short-lived tokens and never holds a long-lived one. A new `oidc` binding names a broker the user already trusts (`gcloud`, `gh`) or a CI identity source. Core mints a token scoped to one host and audience, keeps it in memory, and hands it to the plugin for that one operation. Plugins hold no refresh token, no client secret and no ambient CI identity. A native `qrtx tracker login` (PKCE, keychain) is a later change.

## User request

Mitigate secrets across qrtx machines: use OIDC so people sign in with SSO, and automation uses OIDC federation, so there is no static secret on each machine that runs qrtx. qrtx itself should have little or no access to long-lived credentials. (GitHub issue #111, "sign in to a tracker with SSO / OIDC instead of a static API key".)

## Acceptance

- A person with `gcloud` signed in (or another configured helper) runs `qrtx tracker check` against a host bound with an `oidc` helper and no `token_env` or `token_command` set; it succeeds. After the helper's sign-in is revoked or removed, the next call fails with an `auth` error that names the helper.
- In GitHub Actions with `permissions: id-token: write` and no stored secret, `qrtx tracker check` succeeds for a host bound to the `github` OIDC source, with the audience taken from the binding.
- Behind an OIDC-aware gateway, one request carries the gateway identity in `Proxy-Authorization` and the tracker's own key in `Authorization`.
- No token appears in stderr, command output, the outbox, `.sdd.yaml`, `credentials.yaml` or a file qrtx writes; `qrtx tracker outbox` and `sync` keep working across a token expiry.
- A plugin process does not receive ambient CI identity variables or other unrelated secrets in its environment (a host still bound with `token_command` keeps the full environment, and every plugin's first `capabilities` call receives all bound token variables; both are documented limits).
- Existing `token_env` and `token_command` bindings behave as before.
- `docs/providers.md` and `docs/tracker-protocol.md` describe the binding, the gateway slot, `auth_schemes` and the Kaneo limit.

## Requirements

- Q1 Core SHALL start tracker and wiki plugins with an allowlisted environment: a base set (including `XDG_*`, `APPDATA`, `LOCALAPPDATA`), the `QRTX_` variables, the user's `env_allow` list, and the `token_env` and `email_env` variables of the matching host's binding, and no other variables. Until a plugin has reported its host, and for a plugin that declares no `auth_schemes`, the `token_env` and `email_env` variables of every binding are passed (released plugins resolve them before answering `capabilities`).
- Q2 Core SHALL keep existing `token_env` and `token_command` bindings, resolved by released plugins through the kit, working unchanged.
- Q3 Core SHALL mint, for an `oidc` binding, a token for one host and audience through the named helper or CI source, keep it in memory, and pass it to the plugin only for the operation that needs it.
- Q4 Core SHALL fail an `oidc` credential that cannot be minted, or whose audience or expected identity does not match, with an `auth` error that names the cause and never prints a token, and SHALL leave queued writes in the outbox.
- Q5 The kit SHALL send a gateway identity in `Proxy-Authorization` separately from the tracker credential in `Authorization`, and SHALL not forward either to another scheme, host or port.
- Q6 Core SHALL replay an operation once with a freshly minted token when the plugin reports an expired credential, and SHALL not refresh when the credential is valid.
- Q7 Core SHALL run a helper only for a host and scope that the binding lists.
- Q8 Core SHALL accept a GitHub Actions or Google metadata-server identity as the `oidc` source, with nothing written to disk.
- Q9 Core SHALL refuse an `oidc` binding for a plugin that does not declare `auth_schemes`, naming the plugin update that fixes it.
- Q10 Setup SHALL write and describe an `oidc` binding after asking, in `oidc.yaml` beside `credentials.yaml`, and both files SHALL reject a literal token.
- Q11 A plugin that declares `auth_schemes` SHALL answer `capabilities` with `host`, `cred_scope` and `auth_schemes` before it resolves any credential, and `credentials.yaml` SHALL never contain a key that a released plugin refuses.

## Scenarios

- S1 (Q1) WHEN `ACTIONS_ID_TOKEN_REQUEST_TOKEN`, `FOO_SECRET`, `XDG_CONFIG_HOME` and a bound `KANEO_API_KEY` are set in core's environment THEN a tracker plugin (and a wiki plugin) that dumps its environment shows `PATH`, `HOME`, `XDG_CONFIG_HOME`, `KANEO_API_KEY` and its own deadline variable (`QRTX_TRACKER_DEADLINE` or `QRTX_WIKI_DEADLINE`), and shows neither `ACTIONS_ID_TOKEN_REQUEST_TOKEN` nor `FOO_SECRET`; and WHEN a plugin has reported host H THEN a second host's `token_env` variable is absent from later operations.
- S16 (Q1) WHEN `oidc.yaml` lists `env_allow: [CLOUDSDK_CONFIG]` and it is set THEN the plugin sees it.
- S17 (Q11) WHEN a plugin that declares `auth_schemes` is asked `capabilities` for a host with no binding at all THEN it answers with `host`, `cred_scope` and `auth_schemes` and no `auth` error.
- S18 (Q2) WHEN `oidc.yaml` exists with an `oidc` host THEN a released plugin on another host bound in `credentials.yaml` still succeeds.
- S2 (Q2) WHEN a host is bound with `token_env` and a released plugin runs THEN the operation succeeds and the credentials file is unchanged.
- S3 (Q3) WHEN a host is bound with `oidc: {helper: [fake-helper, ...], audience: A, token: id}` THEN core runs the helper with `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE`, the plugin receives the token in the request envelope, and no file under the config dir, the repo or the outbox contains it.
- S4 (Q4) WHEN the helper exits non-zero, prints nothing or exceeds the timeout THEN the operation fails with an `auth` error that names the helper and what to run, exit code is non-zero, and a queued write stays in the outbox.
- S5 (Q4) WHEN the minted token's `aud` differs from the binding or its `email` or `sub` differs from the expected value THEN the call fails with an `auth` error showing expected and got, without the token.
- S6 (Q5) WHEN the binding has a gateway identity and a tracker key THEN a test server sees `Proxy-Authorization: Bearer <gateway>` and `Authorization: Bearer <key>` on one request.
- S7 (Q6) WHEN the plugin reports `auth` with `retry_credential` and a second mint succeeds THEN the operation is replayed once and succeeds, and WHEN the replay also fails THEN the call returns `auth` with no third attempt.
- S8 (Q6) WHEN a valid token is in use for a long `sync` THEN the helper runs once per plugin operation and no refresh is attempted.
- S9 (Q3) WHEN any operation runs with an `oidc` binding THEN the token is absent from stderr, stdout, the outbox, `.sdd.yaml`, `credentials.yaml` and the shell history of a scripted run.
- S10 (Q7) WHEN the scope is not in the binding's `scopes` THEN the helper is not run and the call fails with the existing scope `auth` error.
- S11 (Q8) WHEN `ACTIONS_ID_TOKEN_REQUEST_URL` and its token are set and the binding source is `github` THEN core requests an ID token with the binding's audience, writes no file, and a missing `id-token: write` permission yields an `auth` error that says so.
- S12 (Q8) WHEN the binding source is `google-metadata` THEN core requests an identity token for the audience from the metadata server and passes it the same way.
- S13 (Q9) WHEN an `oidc` host meets a plugin whose `capabilities` lacks `auth_schemes`, or fails `capabilities` with `auth` before reporting any (a released plugin) THEN the call fails with an `auth` error telling the user to run `qrtx plugin update`, and the helper is not run.
- S14 (Q10) WHEN `qrtx tracker setup kaneo ... --oidc-helper gcloud-id-token --audience A --yes` runs THEN `oidc.yaml` gains the binding, `credentials.yaml` is byte-for-byte unchanged, `describeBinding` prints it, and a literal `token:` key is refused in both files.
- S15 (Q5) WHEN a response redirects to another host THEN the redirect is refused and neither header is sent there.

## Decisions

- D1 Plugins (tracker and wiki, both through `runPlugin`) start with an allowlisted environment: `PATH`, `HOME`, `USERPROFILE`, `SystemRoot`, `TMPDIR`/`TEMP`, `XDG_*`, `APPDATA`, `LOCALAPPDATA`, locale, proxy and `SSL_CERT_*` variables, `QRTX_*`, the `env_allow` list from `oidc.yaml`, and the `token_env` and `email_env` names of bindings: only the matching host's once a plugin has reported its host, otherwise every binding's. A host bound with `token_command` keeps the plugin's full environment, because that command runs inside the plugin process and tools such as `gcloud`, `aws` and `op` need their own variables; that host is outside the A5 guarantee until it moves to an `oidc` helper. Rejected: pass `os.Environ()` as today, because a plugin installed by `qrtx plugin install` could read `ACTIONS_ID_TOKEN_REQUEST_TOKEN` and mint tokens for any audience.
- D2 Core resolves `oidc` credentials and sends them in an additive `credential` field of the `sdd.adapter/v1` request envelope, after `capabilities`. Released plugins ignore the field (the kit decodes with `json.Unmarshal`, no `DisallowUnknownFields`) and keep resolving `token_env` and `token_command` through the kit; they cannot use an `oidc` host (S13). Rejected: the kit minting in the plugin process, because a hostile plugin could skip the scope check and keep ambient CI identity; rejected: a broker socket between plugin and core, because it adds a long-lived channel for no gain over one envelope per operation.
- D3 `oidc` is a first-class binding type with required `audience` and `token: id|access`, and one of `helper` (an argv list, never a shell string), `source: github` or `source: google-metadata`. Optional `expect: {email, sub}`. Rejected: defaulting audience or token kind, because the right values differ per gateway and a wrong default fails as a confusing 401.
- D10 The `oidc` bindings and `env_allow` live in `oidc.yaml` beside `credentials.yaml` (`$QRTX_OIDC`, else the same directory), not in `credentials.yaml`. Released kits fail the whole credentials file on an unknown key, so one `oidc` host there would break every host for every released plugin. This departs from issue #111's example, which nests `oidc:` under the host in `credentials.yaml`; say so in the docs and the issue reply. Rejected: a sanitised copy handed to released plugins, because they read the file themselves.
- D11 New plugins report `host` (the URL's host with port, as `kit.Credentials` keys it), `cred_scope` (the string `Binding.Scopes` is checked against: repo or project, not the `host/project` of `scope`) and `auth_schemes` in `capabilities`, and the kit answers `capabilities` before `NewClient`. `TrackerCaps` gains the three fields. Rejected: deriving host and scope from `caps.Scope` or `.sdd.yaml`, because the formats differ per plugin and default ports are dropped.
- D4 The gateway identity gets its own slot, `Creds.Gateway`, sent as `Proxy-Authorization: Bearer`. The tracker credential keeps `Authorization`. Rejected: one token for both, because Kaneo still needs its own key behind IAP.
- D5 A plugin that gets 401 returns `auth` with `retry_credential: true`; core mints once more and replays the operation once. Rejected: refresh logic inside plugins, because plugins would then need the helper and the refresh state.
- D6 Helper argv, never `sh -c`, for presets written by setup; `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE` reach the helper as environment only, the helper runs in core's full environment (the user's own helper, started by core, not by a plugin), and the helper timeout is 60 seconds (10 seconds stays for `token_command`). Rejected: interpolating host or scope into a command string, because a host name is data from a committed file.
- D7 Native `qrtx tracker login` with PKCE and a keychain refresh token is deferred to its own change. Rejected: shipping it first, because it makes qrtx hold a refresh token and Google's token endpoint may still demand a `client_secret` for desktop clients, which is unverified.
- D8 Kaneo: until Kaneo accepts a bearer OIDC token, the supported setup is an OIDC-aware gateway plus the `token_command` Secret Manager key. Rejected: a qrtx-side token exchange service, because it would give qrtx more access, the opposite of the goal.
- D9 A plugin with no `auth_schemes` in `capabilities`, or one that fails `capabilities` with `auth` before reporting any, is treated as `api_key` only and cannot serve an `oidc` host. Rejected: guessing from the plugin name, because third-party plugins exist.

## Risks

- Released plugins resolve credentials before answering `capabilities`, so core cannot learn their host first → they are `api_key` only (D9); new plugins answer `capabilities` first (D11).
- The first `capabilities` call of any plugin, and every call to a released plugin, still receives every binding's `token_env` and `email_env` variables, and a `token_command` host keeps the full environment → residual exposure, narrowed as plugins move to the new kit; documented in `docs/providers.md`, not hidden.
- The allowlist removes a variable a released plugin or helper needs, such as a corporate proxy name or `CLOUDSDK_CONFIG` → the base set includes proxy, certificate and `XDG_*` variables, `env_allow` extends it, and a plugin `auth` message names the allowlist docs.
- `kit` is documented as unstable until v1 and now sits in core's trust path → the new kit API is additive, and old plugins ignore it.
- A helper such as `gcloud` is slow or unsigned-in → the 60 second limit and an error that says what to run.
- `repo-layout-src` moves the source under `src/` and applies only when no other session has unmerged changes to the moved files (its D8) → this change lands first and `repo-layout-src` rebases its paths afterwards; the task lines here use today's paths and stay valid until then.
- The envelope carries a token on stdin of a child process → stdin is a pipe to a process the user already runs, and S9 proves it never reaches logs or disk.

Deploy: ship core with the envelope field and the allowlist first (released plugins ignore the field and still read their own bound variables), then the kit and plugins that read `credential` and declare `auth_schemes`, then document. An old core with a new plugin keeps working because the plugin falls back to its own binding when no `credential` arrives.

Rollback: revert the commit and delete `oidc.yaml`; `credentials.yaml` was never changed, so every released plugin keeps working throughout. No data or format migration is involved.

## Observed

- `providers/kit/credentials.go`: `Binding` has `token_env`, `email_env`, `token_command`, `scopes`. `bindingKeys` rejects other keys and `secretKeys` rejects literal tokens. `BindHost` returns an error when neither `token_env` nor `token_command` is set. `runTokenCommand` uses `sh -c` or `cmd /C`, a 10 second timeout, and sets `QRTX_CRED_HOST`, `QRTX_CRED_SCOPE`.
- `providers/kit/credentials.go`: `Creds` has only `Token` and `Email`.
- `providers/kit/http.go`: `NewClient` calls `Credentials(u.Host, scope)` once per process; `BearerAuth` sets only `Authorization`; `CheckRedirect` refuses a changed scheme or host; there is no retry on 401.
- `tracker_exec.go:171`: `cmd.Env = append(os.Environ(), deadlineEnv+"="+...)`, the full environment reaches every plugin. `runPlugin` sends one JSON `AdapterRequest` on stdin per operation.
- `cli/setup.go`: setup flags are `--token-env`, `--email-env`, `--token-command`; `describeBinding` prints only those three.
- `docs/providers.md` line 150 says built-in federated sources are "planned (`tracker-credentials-federated`)"; no OIDC or login code exists in the repo.
- `docs/tracker-protocol.md`: `capabilities` returns `scope`; the released plugins answer `auth` for a place their credentials do not cover.
- `providers/kit/provider.go:46-67` and `providers/kaneo/kaneo.go:94-124`: `TrackerHandler` calls `Init` before every operation, `capabilities` included, and Kaneo's `Init` calls `kit.NewClient`, which calls `Credentials`; a host with no `token_env` or `token_command` therefore fails `capabilities` with `auth` in released plugins.
- `providers/kit/credentials.go` `LoadBindings`: an unknown key fails the whole file, for every host, so `oidc` cannot live in `credentials.yaml` (D10). `CredentialsPath` reads `XDG_CONFIG_HOME` and `os.UserConfigDir`, so the allowlist must pass them.
- `tracker/envelope.go:21` and `providers/kit/serve.go:46`: the request is decoded with `json.Unmarshal` into `AdapterRequest`, no `DisallowUnknownFields`, so a released plugin ignores a new `credential` field. `docs_wiki_exec.go:50` also uses `runPlugin`.
- `go list -deps ./providers/kit` shows `tracker` and `wiki` only from this module, so core importing `providers/kit` makes no cycle (`cli/setup.go` already does).
- `qrtx tracker list` on this repo shows the file backend only; issue #111 lives on GitHub and is not linked here.
- Research (web, unverified against source): IAP accepts an ID token in `Authorization` or `Proxy-Authorization`; Kaneo takes API keys in `x-api-key` or a Better Auth session and has no machine OIDC; Google's desktop OAuth client may still require `client_secret` at token exchange.

## Assumptions

- The envelope can gain an optional `credential` field without a new protocol version, because plugins ignore unknown fields (checked for the kit's decoder in task 2.1).
- GitHub's and Jira's REST APIs accept neither token, so they stay on `token_env` or `token_command`.
- Kaneo's API will not accept an OIDC token until Kaneo changes; that change is out of scope.

## Non-goals

- SCIM, group sync or role mapping from the identity provider.
- Changes to Kaneo or Planka themselves.
- A qrtx-hosted token exchange service.
- Storing any long-lived credential in qrtx.

## Deferred

- `tracker-login-pkce`: native `qrtx tracker login` with PKCE and an OS keychain refresh token, after the Google `client_secret` behaviour is tested.
- `kaneo-bearer-oidc`: an upstream Kaneo change so its API accepts a verified OIDC bearer token (per-person audit, no key).

## Tasks

### Phase core credential broker
{: id="phase-01" status="accepted" file="phases/01-core-broker.md"}

### Phase kit client and gateway slot
{: id="phase-02" status="accepted" file="phases/02-kit-client.md"}

### Phase CI federation
{: id="phase-03" status="accepted" file="phases/03-ci-federation.md"}

### Phase protocol and docs
{: id="phase-04" status="accepted" file="phases/04-protocol-docs.md"}

## Validate

- [x] V1.1 `go test . -run 'TestPluginEnv|TestOIDCBinding|TestOIDCHelper'` covers S1,S2,S3,S4,S5,S9,S10,S13,S16,S18
- [x] V1.6 `go test ./providers/kit -run TestCapabilitiesBeforeCredentials` covers S17
- [x] V1.2 `go test ./providers/kit -run 'TestGatewayHeader|TestCredentialEnvelope|TestRedirect'` covers S6,S15
- [x] V1.3 `go test . -run 'TestCredentialRetry'` covers S7,S8
- [x] V1.4 `go test . -run 'TestOIDCSource'` covers S11,S12
- [x] V1.5 `go test ./cli -run 'TestSetupOIDC'` covers S14

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/tracker-credentials-federated/` and passes `finish-propose` before any code.
- C2 Rule 2: archive in the implementing PR → the last task of phase 4 archives the change on the implementing branch.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter or one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task line below edits and then runs its check as a separate step.
- C5 Rule 5: Long test runs go in the background → the full-package run after phase 1 and phase 2 goes in the background; the targeted Validate lines are quick.

## Review

- R1 D2,D9,Q3,Q9,A1,A2 released plugins fail `capabilities` with `auth` before reporting `host` or `auth_schemes`, so core cannot learn them → D11 (new plugins answer `capabilities` first, `TrackerCaps` gains the fields), D9 and S13 amended: a released plugin cannot serve an `oidc` host and the message says to update.
- R2 D2,A6,Q2,S2,RB adding `oidc` to `credentials.yaml` makes every released plugin fail the whole file → D10 (`oidc.yaml`), S18, Rollback and Q11 amended.
- R3 D2,Q7,S10 `capabilities.scope` is not the string `Binding.Scopes` matches, and the host keeps its port → D11 adds separate `host` and `cred_scope` fields.
- R4 D1,Q1,S1,A5,D6,K2 the allowlist drops `XDG_CONFIG_HOME`, `APPDATA` and the variables `token_command` tools need → D1 adds `XDG_*`, `APPDATA`, `LOCALAPPDATA`, an `env_allow` list (S16), keeps the full environment for `token_command` hosts and says so; D6 states the helper's environment.
- R5 D1,A5,Q1 passing every host's token variable leaks other hosts' tokens → D1 and S1 narrow to the matching host once reported; the residual first-call and released-plugin exposure is a named Risk and an Acceptance caveat.
- R6 S1,D1,QRTX_TRACKER_DEADLINE `runPlugin` also serves wiki plugins → Q1 and S1 cover tracker and wiki and name each deadline variable; not a conflict for the variable itself because it matches `QRTX_*`.
- R7 M1,Q6,D5 unknown envelope fields → not a conflict because `Serve` decodes with `json.Unmarshal` (Observed); released plugins never send `retry_credential`, which is covered by D9.
- R8 D2,D4,Q5 core importing `providers/kit` and the missing `Creds.Gateway` → not a conflict for imports (Observed `go list`); the gateway slot and `kit` instability are new kit API tasks 2.2 and a Risk.
- R9 C1,C2 `.claude/skills` hint → not a conflict because the plan touches no skill files.
