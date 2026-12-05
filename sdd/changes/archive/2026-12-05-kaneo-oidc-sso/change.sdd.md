```change
name: kaneo-oidc-sso
status: complete
packages: []
```

## Why

qrtx can sign in to a tracker with OIDC (change `tracker-credentials-federated`), but the Kaneo plugin declares only `api_key` and `gateway`, so `qrtx tracker setup kaneo --oidc-helper …` writes a binding that the plugin then refuses, and the Kaneo bullet in `docs/providers.md` leaves a user with a sentence, not a setup. The user wants Kaneo to work with qrtx's OIDC setup both ways: behind an OIDC-aware gateway (works with today's Kaneo) and with the OIDC token sent to Kaneo itself, ready for when Kaneo accepts one.

The kit already sends a token that core minted as `Authorization: Bearer`, which is how Kaneo takes its API key, so the native route is one declaration plus proof, not a new transport.

## User request

"use the qrtx oidc sso configuration setup for kaneo", then, asked whether to use a gateway or none: "can we implement both ways?". So: make `qrtx tracker setup kaneo` with an OIDC helper work end to end, through a gateway and with a bearer token, and document both with a worked example.

## Acceptance

- `qrtx tracker setup kaneo --url <url> --project <id> --oidc-helper <preset> --audience <aud> --yes` writes the binding to `oidc.yaml`, leaves `credentials.yaml` alone, and its final check no longer fails with the "does not declare" auth scheme message (it may still fail for a host that is not reachable).
- With a host bound by `helper` (or `source`) in `oidc.yaml`, the Kaneo plugin sends the minted token as `Authorization: Bearer` and needs no entry for that host in `credentials.yaml`.
- With a `gateway:` block, the plugin sends the gateway identity in `Proxy-Authorization` and its own key in `Authorization`, as today.
- A Kaneo that rejects the token gives an `auth` error that names the `oidc.yaml` binding and never prints the token; queued writes stay in the outbox and the static key is not tried instead.
- `docs/providers.md` and `examples/kaneo/README.md` explain both routes with a worked example that uses placeholders only.

## Requirements

- Q1 The Kaneo plugin SHALL keep its api-key and gateway behaviour unchanged while it also declares the `bearer` auth scheme.
- Q2 The Kaneo plugin SHALL send a token minted by core as the bearer credential, without a `credentials.yaml` entry for that host.
- Q3 When Kaneo rejects a minted token, qrtx SHALL fail with a clear `auth` error and SHALL NOT fall back to a static key.
- Q4 `qrtx tracker setup kaneo --oidc-helper` SHALL write the binding, and its check SHALL no longer be refused for a missing `bearer` scheme.
- Q5 The docs and the Kaneo example SHALL describe the gateway route and the bearer route, with placeholders for every address, project, audience and helper.

## Scenarios

- S1 (Q1) WHEN the Kaneo plugin answers `capabilities` THEN `auth_schemes` lists `api_key`, `bearer` and `gateway`, and its host and scope are the ones it reported before.
- S2 (Q1) WHEN a host has `token_env` in `credentials.yaml` and no `oidc.yaml` binding THEN a request carries `Authorization: Bearer <key>` and no `Proxy-Authorization`, as before.
- S3 (Q2) WHEN the envelope carries a minted token and `credentials.yaml` has no entry for the host THEN the request carries `Authorization: Bearer <token>` and the call succeeds.
- S4 (Q2) WHEN the envelope carries a minted token and a gateway identity THEN `Authorization` holds the token and `Proxy-Authorization` holds the gateway identity.
- S5 (Q3) WHEN Kaneo answers 401 to the minted token, including after the one replay with a fresh token THEN the call fails with an `auth` error whose message names the host and the `oidc.yaml` binding, the message holds no token, the write stays in the outbox, and every `Authorization` header the fake saw carries the minted token, never the key in `credentials.yaml`.
- S6 (Q4) WHEN `qrtx tracker setup kaneo` runs with `--oidc-helper` and `--audience` THEN `oidc.yaml` holds the host with the helper, audience and project scope, `credentials.yaml` is byte-identical, and the output of the final check does not contain "does not declare".
- S7 (Q5) WHEN a reader opens `docs/providers.md` and `examples/kaneo/README.md` THEN both routes are there with a block to copy, no real host name appears, and the gateway route says the key stays in `token_command`.
- S8 (Q1) WHEN a gateway-only binding is used with the key in `credentials.yaml` THEN the existing `TestKaneoGatewayHeaders` still passes unchanged.

## Decisions

- D1 The Kaneo plugin sets `AuthSchemes` itself in its `Capabilities` (`api_key`, `bearer`, `gateway`) and sends the minted token through `kit.BearerAuth`, the function it already uses for its key. The default in `providers/kit/provider.go` stays as it is, so GitHub, Jira and Planka are unchanged. Rejected: changing the kit default, because the other three accept no OIDC token; and a new header such as `x-api-key` for the token, because Kaneo's own key already travels as `Authorization: Bearer`.
- D2 A rejected token is an `auth` error with no retry using the static key. Rejected: replay with the `credentials.yaml` key on 401, because a silent downgrade defeats the point of having no long-lived key on the machine and hides a wrong binding.
- D6 Core, in `tracker_exec.go`, appends the host and the `oidc.yaml` binding to an `auth` error that remains after the one replay of a call that carried a minted credential; the redaction that already scrubs the token stays in front of it. Rejected: putting the text in the Kaneo plugin, because the kit sees only `HTTP 401: <body>` and every plugin with an `oidc` host needs the same hint. A 403 gets no replay and no hint (Non-goals).
- D3 The gateway route needs no code. This change adds docs, an example and the unchanged `TestKaneoGatewayHeaders` as its proof. Rejected: a gateway preset in `kit.OIDCPresets`, because the gateway, its audience and its helper are the user's own and unknown to qrtx.
- D4 Docs and tests use placeholders (`kaneo.example.com`, `<project id>`, `<audience>`) and the fake Kaneo in `providers/kaneo/fakeapi`. Rejected: using the user's real Kaneo address or project, because the user has not given them and qrtx must not guess.
- D5 A host may bind both a token and a `gateway:` block, the case `tracker_exec.go` already allows, and the plugin sends both headers. Rejected: making the two routes exclusive, because an identity-aware proxy in front of a Kaneo that takes OIDC is a normal setup.

## Risks

- Declaring `bearer` lets a user bind a helper to a Kaneo that does not accept OIDC tokens yet → the 401 error names the binding and the docs say that stock Kaneo needs the gateway route until upstream accepts a token (`kaneo-bearer-oidc`).
- A helper prints a token for the wrong audience → core already checks `aud` before sending; S5 covers the rejection path.

Deploy: release the plugin first (`qrtx plugin update` on each machine), then add the `helper` or `source` binding. An older plugin refuses a bound host with a message to run `qrtx plugin update`, so ordering is safe in both directions.

Rollback: remove the host from `oidc.yaml` (or its `helper` line) and the plugin goes back to the key in `credentials.yaml`; nothing else is written.

## Observed

- `providers/kaneo/kaneo.go:113` builds the client with `kit.BearerAuth`, so Kaneo's key is sent as `Authorization: Bearer <key>`; `providers/kit/http.go:25` defines it.
- `providers/kaneo/kaneo.go:124` `Capabilities` returns no `AuthSchemes`, so `providers/kit/provider.go:81` fills `api_key` and `gateway`. `tracker_exec.go:227-236` refuses a host bound with a helper when the plugin lacks `bearer`: this is why `--oidc-helper` fails its check today.
- `providers/kit/http.go:98-102` uses `cur.credential.Token` as the token when core minted one, and skips `credentials.yaml`; `:108-110` copies the gateway identity beside it; `:151-152` flags a 401 on a minted credential for one replay.
- `providers/kaneo/gateway_test.go` `TestKaneoGatewayHeaders` already proves the gateway headers through the real plugin and the fake in `providers/kaneo/fakeapi`.
- `cli/setup_oidc_test.go:26-35` runs `tracker setup kaneo --oidc-helper` and tolerates a failed final check "when a released kaneo plugin is on PATH"; the binding itself is already written (`cli/setup.go:224-232`).
- `docs/providers.md:181` says Kaneo takes only its own API key and points to a gateway until `kaneo-bearer-oidc`; `examples/kaneo/README.md` has no OIDC section.
- Not checked: whether any released Kaneo accepts an OIDC token. The plan does not depend on it.
- Names the tasks use, existing: `Capabilities`, `AuthSchemes`, `kit.BearerAuth`, `providers/kaneo/kaneo.go`, `providers/kaneo/gateway_test.go`, `providers/kaneo/fakeapi`, `providers/kit/http.go`, `tracker_exec.go`, `cli/setup_oidc_test.go`, `docs/providers.md`, `examples/kaneo/README.md`, `CHANGELOG.md`, `oidc.yaml`, `credentials.yaml`. Config words and names the docs tasks use: `token_command`, `helper`, `source`, `kaneo-oidc-sso`, `Unreleased`. Existing tests: `TestSetupOIDC`, `TestKaneoGatewayHeaders`. New, added by this change: `providers/kaneo/bearer_test.go`, `TestKaneoCapabilitiesSchemes`, `TestKaneoMintedToken`, `TestKaneoRejectedToken`, `TestOIDCRejectedAfterReplay`.

## Assumptions

- The fake Kaneo can stand in for a Kaneo that accepts the token: it checks the bearer against one configured key, so a test sets that key to the minted token.
- `qrtx plugin update` is how a user gets the new plugin, as the existing refusal message says.

## Non-goals

- Changing Kaneo upstream, or confirming that a released Kaneo accepts an OIDC token.
- OIDC for GitHub, Jira or Planka, which stay as `docs/providers.md` says.
- Deploying a gateway, or writing the user's real Kaneo address, project, audience or helper anywhere.
- Falling back to the static key when the token is rejected (D2).
- A hint for a 403, which is not replayed. And keeping the static key out of the plugin's environment: core allowlists `token_env` into it today, and this change only promises the key is never sent after a token is rejected.
- A passing final check of setup against a real or loopback Kaneo: `TestSetupOIDC` uses an unreachable address, so it proves only that the scheme refusal is gone.

## Deferred

- `kaneo-bearer-oidc`: the upstream Kaneo change that accepts a verified OIDC token, already named in `tracker-credentials-federated`.

## Tasks

### Phase 1 Native bearer in the Kaneo plugin accepted

- [x] 1.1 In `providers/kaneo/kaneo.go` make `Capabilities` return `AuthSchemes` of `api_key`, `bearer` and `gateway`; verify: `go test -run TestKaneoCapabilitiesSchemes ./providers/kaneo`; covers S1
- [x] 1.2 Add `providers/kaneo/bearer_test.go` with a test of the key path (`token_env`, no binding), the minted-token path with no `credentials.yaml` entry, and the token plus gateway path, against `providers/kaneo/fakeapi`; verify: `go test -run TestKaneoMintedToken ./providers/kaneo`; covers S2,S3,S4
- [x] 1.3 Check that `TestKaneoGatewayHeaders` in `providers/kaneo/gateway_test.go` still passes unchanged; verify: `go test -run TestKaneoGatewayHeaders ./providers/kaneo`; covers S8

### Phase 2 Rejected token and setup accepted

- [x] 2.1 In `providers/kaneo/bearer_test.go` add a test where the fake answers 401 to the minted token and records every `Authorization` header, asserting none is the `credentials.yaml` key; verify: `go test -run TestKaneoRejectedToken ./providers/kaneo`; covers S5
- [x] 2.2 In `tracker_exec.go` (and `tracker_oidc_test.go` for its test) append the host and `oidc.yaml` binding to an `auth` error left after the one replay of a minted credential, and test it with a fake plugin that always answers 401 (message names the binding, holds no token); verify: `go test -run TestOIDCRejectedAfterReplay .`; covers S5
- [x] 2.3 In `cli/setup_oidc_test.go` build the kaneo plugin from this tree onto PATH and assert that the output of the final check does not contain "does not declare", keeping the "check(s) failed" allowance for an unreachable host; verify: `go test -run TestSetupOIDC ./cli`; covers S6

### Phase 3 Docs and worked example accepted

- [x] 3.1 In `docs/providers.md` (and the sentence it pins in `tracker_docs_test.go`) replace the Kaneo bullet with both routes (gateway with the key in `token_command`, and bearer with a `helper` binding), each with a copy block and placeholders; verify: `grep -c 'bearer' docs/providers.md` is more than before and `grep -n 'example.com' docs/providers.md` shows only placeholders; covers S7
- [x] 3.2 In `examples/kaneo/README.md` add a section for both routes that uses placeholders and says stock Kaneo needs the gateway route; verify: `grep -n 'oidc.yaml' examples/kaneo/README.md`; covers S7
- [x] 3.3 Add an entry under Unreleased in `CHANGELOG.md`; verify: `grep -n 'kaneo-oidc-sso' CHANGELOG.md`; covers S7

## Validate

- [x] V1.1 `go test -run TestKaneoMintedToken ./providers/kaneo` covers S2,S3,S4
- [x] V1.2 `go test -run TestKaneoRejectedToken ./providers/kaneo` covers S5
- [x] V1.6 `go test -run TestOIDCRejectedAfterReplay .` covers S5
- [x] V1.3 `go test -run TestKaneoCapabilitiesSchemes ./providers/kaneo` covers S1
- [x] V1.4 `go test -run TestSetupOIDC ./cli` covers S6
- [x] V1.5 `go test -run TestKaneoGatewayHeaders ./providers/kaneo` covers S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/kaneo-oidc-sso/` and built by `/sdd-apply`.
- C2 Rule 2: archive in the implementing PR → archive runs in the same branch before the PR is opened, after Phase 3.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.5 each name one test.
- C4 Rule 5: Long test runs go in the background → the `./cli` test in V1.4 runs in the background when it takes longer than two minutes.
- C5 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → apply edits with Edit and runs each V1.x in its own call.

## Review

- R1 Q3,S5,D2 The kit's 401 message is only `HTTP 401: <body>` and nothing names the binding, so "plain error" and S5 disagreed → D2 reworded, D6 and task 2.2 add the hint in `tracker_exec.go`, and 403 goes to Non-goals.
- R2 Q1,S1,D1 The kit default gives `api_key` and `gateway`, so "adds bearer" had to say where → D1 pins it to the Kaneo `Capabilities` and leaves the kit default alone; S1 asserts the exact list.
- R3 Q3,S5 Nothing in the code sends the `credentials.yaml` key after a minted token is rejected, but core allowlists `token_env` into the plugin environment → not a conflict for the promise; S5 now checks every recorded header, and Non-goals says the key stays in the environment.
- R4 Q4,S6 `TestSetupOIDC` uses an unreachable address, so a full pass was overstated → Acceptance, Q4 and S6 now promise only that the scheme refusal is gone; the full pass is in Non-goals.
- R5 V1.x The names V1.1 to V1.6 are new tests except `TestSetupOIDC` and `TestKaneoGatewayHeaders`, which exist → each is created by a task in an earlier line of its own phase, and V1.4 keeps the allowance, so it does not depend on PATH.
- R6 QRTX_TRACKER_DEADLINE `tracker_exec.go` gives each call, and the replay, its own deadline → not a conflict because the plan changes neither the deadline nor the replay.
- R7 .claude/skills `cli/cli.go` help text for skills install → not a conflict because it does not touch auth or the Kaneo plugin.
- R8 Constitution Rule 4 had no line → C5 added.
