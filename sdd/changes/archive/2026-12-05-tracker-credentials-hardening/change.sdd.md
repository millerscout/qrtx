```change
name: tracker-credentials-hardening
status: complete
packages: []
```

## Why

`tracker-credentials-federated` (archived, issue #111) gave plugins an allowlisted environment and OIDC credentials in the request envelope. An independent review of it found three gaps that were set aside and two missing proofs. A wiki plugin still gets the whole environment, including an ambient CI identity such as `ACTIONS_ID_TOKEN_REQUEST_TOKEN`, as soon as any tracker host is bound with `token_command`. A plugin that declares `bearer` or `gateway` but reports no `host` has its `oidc.yaml` binding skipped without a word. A scope error can print an empty name. And nothing proves, through the real first-party plugin, that the gateway identity and the tracker key travel in separate headers, or tells a reader that no first-party plugin accepts a bearer token yet.

Approach: four small, local fixes in core, one test through the real Kaneo plugin, and one docs sentence. No protocol change.

## User request

Plan the fixes for the review of `tracker-credentials-federated`: keep wiki plugins out of the full environment (`tracker_exec.go`, `docs_wiki_exec.go`), refuse a plugin that declares `bearer` or `gateway` without reporting a host (`tracker_exec.go`), name an unreported scope clearly (`tracker_oidc.go`), prove the gateway headers through the real Kaneo plugin (`providers/kaneo/gateway_test.go`), and say plainly in `docs/providers.md` that no first-party plugin declares `bearer`.

## Acceptance

- With a tracker host bound with `token_command`, a wiki plugin does not see `FOO_SECRET` or `ACTIONS_ID_TOKEN_REQUEST_TOKEN`; the tracker environment for that host is unchanged.
- With a host in `oidc.yaml`, a tracker plugin that declares `bearer` or `gateway` and reports no `host` fails the call with an `auth` error that names the missing host and `qrtx plugin update`, and no helper runs; a plugin that declares neither, or an `oidc.yaml` with no hosts, is unaffected.
- A scope error for a plugin that reported no scope reads `(none reported)` instead of an empty name.
- Driving the first-party Kaneo plugin with an envelope that carries only a gateway identity, a test server sees `Proxy-Authorization: Bearer <gateway>` and `Authorization: Bearer <key>` on one request.
- `docs/providers.md` says that no first-party plugin declares `bearer` today and that OIDC reaches them through `gateway`.

## Requirements

- Q1 Core SHALL start a wiki plugin with the allowlisted environment without the full-environment exception for hosts bound with `token_command`.
- Q2 Core SHALL keep the full environment for a tracker plugin of a host bound with `token_command`, and for a tracker plugin whose host is not yet known while any binding uses `token_command`.
- Q3 Core SHALL fail a tracker call with an `auth` error naming the missing host and `qrtx plugin update` when `oidc.yaml` binds any host and the plugin declares `bearer` or `gateway` but reported no `host`, and SHALL NOT run a helper then.
- Q4 Core SHALL leave a plugin that declares neither `bearer` nor `gateway`, and any run with no host in `oidc.yaml`, as before.
- Q5 Core SHALL name an unreported scope as `(none reported)` in the scope error.
- Q6 The first-party Kaneo plugin SHALL send a gateway identity from the envelope in `Proxy-Authorization` and its own key in `Authorization` on the same request.
- Q7 `docs/providers.md` SHALL state that no first-party plugin declares `bearer`.
- Q8 Core SHALL pass a wiki plugin the cloud SDK credential variables its object-store drivers read (`AWS_*`, `GOOGLE_*`, `CLOUDSDK_*`, `AZURE_*`), beside the base set, and no other ambient variable.
- Q9 Core SHALL remove the minted token and gateway identity from an error message a plugin returns before core reports or logs it.
- Q10 The docs SHALL say that `env_allow` lives in `oidc.yaml`, that a plugin of any kind needs it for a variable outside the allowlist, and that the wiki cloud variables are passed by default.

## Scenarios

- S1 (Q1) WHEN credentials.yaml binds one host with `token_env` and another with `token_command`, and `FOO_SECRET` is set THEN a wiki plugin that dumps its environment shows neither `FOO_SECRET` nor `ACTIONS_ID_TOKEN_REQUEST_TOKEN`, and still shows `PATH`, `XDG_CONFIG_HOME` and `QRTX_WIKI_DEADLINE`.
- S2 (Q2) WHEN the same files are used for a tracker plugin of the `token_command` host, or of an unknown host THEN it still sees `FOO_SECRET`, and a tracker plugin of the `token_env` host does not.
- S3 (Q3) WHEN `oidc.yaml` binds `kaneo.example.com`, a fake plugin declares `auth_schemes: [api_key, gateway]` and reports no `host` THEN the operation fails with an `auth` error naming the missing host and `qrtx plugin update`, and the fake helper ran zero times.
- S4 (Q4) WHEN the plugin declares only `api_key` and reports no host, or `oidc.yaml` has no hosts, or the host is reported THEN the operation succeeds as before.
- S5 (Q5) WHEN a plugin reports a host but neither `cred_scope` nor `scope` and the binding lists scope `p` THEN the `auth` error says `(none reported)` is not in the scopes bound to the host, with no empty name and the helper not run.
- S6 (Q6) WHEN the Kaneo plugin serves `list_issues` with `credential: {"gateway": "G"}` and its key bound by `token_env` THEN the server behind a recording wrapper sees `Proxy-Authorization: Bearer G` and `Authorization: Bearer <key>` on one request and the call succeeds.
- S7 (Q7) WHEN a reader opens `docs/providers.md` THEN the OIDC section says no first-party plugin declares `bearer` and that they use `gateway`.
- S8 (Q8) WHEN `AWS_ACCESS_KEY_ID`, `AWS_REGION`, `GOOGLE_APPLICATION_CREDENTIALS` and `FOO_SECRET` are set THEN a wiki plugin that dumps its environment shows the first three and not `FOO_SECRET`, and a tracker plugin shows none of the four.
- S9 (Q9) WHEN a plugin answers an operation that carried a minted credential with an error whose message contains the token and the gateway identity THEN the error core returns contains neither, and the rest of the message is kept.
- S10 (Q10) WHEN a reader opens `docs/providers.md` and `docs/tracker-protocol.md` THEN they say `env_allow` is read from `oidc.yaml` and name the wiki cloud variables passed by default.

## Decisions

- D1 Wiki plugins skip the `token_command` full-environment rule: `pluginEnviron` takes the plugin kind. Rejected: dropping the rule for tracker plugins whose host is unknown, because released tracker plugins run `token_command` inside the plugin before they report a host, so narrowing it needs a separate check of released plugins under a reduced environment (Non-goals).
- D2 The no-host failure applies only when the plugin declares `bearer` or `gateway`, and only when `oidc.yaml` has hosts. Rejected: failing every plugin that reports no host, because first-party and released plugins that never use `oidc.yaml` would break for a user who has it for another host; a plugin that declares those schemes already promised (Q11 of the archived change) to report its host.
- D3 The Kaneo proof is a test in `providers/kaneo` that calls `kit.Serve` with an envelope, against the fake API behind a recording wrapper. Rejected: another `./cli` test through built binaries, because that package already takes about 150 seconds and the kit path is what is under test.
- D5 An api_key-only plugin that reports no host keeps working even when `oidc.yaml` has hosts, and `docs/tracker-protocol.md` says the refusal applies once the plugin reports its host. Rejected: failing it too, because core cannot tell whether that plugin was meant for an oidc host.
- D6 The wiki plugin default list is by prefix (`AWS_`, `GOOGLE_`, `CLOUDSDK_`, `AZURE_`), for the wiki kind only, because the S3 and GCS plugins build their clients from the SDK default chains (`cmd/qrtx-wiki-s3/main.go`, `cmd/qrtx-wiki-gcs/main.go`) and cannot say beforehand which variable they need. Rejected: leaving it to `env_allow`, because a user with no OIDC would have to create `oidc.yaml` to publish a wiki; rejected: passing the full environment to wiki plugins, which is the exposure the archived change removed.
- D7 Redaction covers the error message of the plugin's response, not its stderr. Rejected: scrubbing the stderr stream, because a token can span two writes and a partial scrub gives a false promise; stderr stays the plugin's own output, and the docs say a plugin MUST NOT print credentials.
- D4 The unreported scope is named in the message only; matching of `*` bindings is unchanged. Rejected: refusing at capabilities, because it would reject plugins the archived change allows.

## Risks

- A third-party plugin that declares `gateway` or `bearer` but omits `host` now fails when `oidc.yaml` has any host → the error names the missing host and `qrtx plugin update`, and that plugin already broke the documented rule that it MUST report `host`.
- Wiki plugins that relied on a variable only because a tracker host used `token_command` now lose it → `env_allow` in `oidc.yaml` adds any variable back, as documented.
- The wiki prefixes pass more than the SDK needs (every `AWS_*`) → they are limited to the wiki kind and named in the docs; a user can see exactly which variables reach a wiki plugin.
- The CHANGELOG bullet under `## Unreleased` makes the merge cut a release (the `release-tag` workflow, CONTRIBUTING, Releasing), as it did for the archived change → the task states it, and the merger decides whether to hold the bullet until a release is wanted.
- The test wrapper hides a real header difference between the fake and Kaneo → it asserts only the two headers the plugin sets itself.

Deploy: n/a (core and test changes only; no data format or protocol change).

Rollback: n/a (revert the commits; nothing persists).

## Observed

- `tracker_exec.go:306` `pluginEnviron(host string)` takes no plugin kind, and `runPlugin` already receives `kind`; `docs_wiki_exec.go:50` passes host "" for every wiki call, so a `token_command` binding anywhere returns the full `os.Environ()` for wiki plugins too.
- `go test . -run TestPluginEnvTokenCommandHost -count=1 -v` → PASS: the existing test covers a tracker host, not a wiki plugin, with `token_command` bound.
- `tracker_exec.go:184` `mint` returns `nil, nil` when `e.host == ""`, so a plugin with `AuthSchemes` containing `gateway` but no `host` is skipped silently (the review reproduced it with err=nil and zero helper runs).
- `providers/kit/provider.go` fills `caps.Host` from the last `NewClient` call and declares `["api_key","gateway"]` for every first-party plugin; none declares `bearer`.
- `tracker_oidc.go` `mintCredential` prints the scope verbatim, so an empty scope gives "  is not in the scopes bound to host X".
- `providers/kaneo/fakeapi/fakeapi.go:49,285` the fake embeds `*httptest.Server`, so `fake.Config.Handler` can sit behind a recording handler, and it requires `Authorization: Bearer <APIKey>`.
- `providers/kit/credential_test.go` `TestGatewayHeader` already proves both headers with a generic provider; it does not drive the Kaneo plugin.
- `docs/providers.md` (OIDC section) says "The first-party plugins declare `api_key` and `gateway`" but does not say that none declares `bearer`.

## Assumptions

- The review's findings F1 (wiki half), F2, F3 and the two missing proofs are the whole scope; F1's tracker half is later.
- A plugin that declares `bearer` or `gateway` is a plugin built after the archived change, so requiring it to report `host` is not a new burden.

## Non-goals

- Narrowing the tracker plugin's full environment for a `token_command` host, or while the host is unknown (needs a check of released plugins under a reduced environment).
- Any change to the envelope, `auth_schemes` values or `oidc.yaml` format.
- Making any first-party plugin declare `bearer`.
- Scrubbing plugin stderr (D7), checking the token's `exp` claim, and reusing a token across operations; each changes a settled scenario or needs its own decision.

## Deferred

- `tracker-env-narrow`: narrow the tracker `capabilities` and `token_command` environment once released plugins are shown to work under `PATH`, `HOME` and `XDG_*` alone.

## Tasks

### Phase hardening
{: id="phase-01" status="accepted" file="phases/01-hardening.md"}

## Validate

- [x] V1.1 `go test . -run 'TestPluginEnvWiki|TestOIDCBindingNoHost|TestOIDCHelperUnreportedScope|TestOIDCHelperRedacts'` covers S1,S2,S3,S4,S5,S8,S9
- [x] V1.2 `go test ./providers/kaneo -run TestKaneoGatewayHeaders` covers S6
- [x] V1.3 `go test . -run TestDocsCredentialHardening` covers S7,S10

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/tracker-credentials-hardening/` and passes `finish-propose` before any code.
- C2 Rule 2: archive in the implementing PR → task 1.9 archives the change on the implementing branch.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter, one package or one file.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task edits, then runs its check as a separate step.
- C5 Rule 5: Long test runs go in the background → no phase needs a long run; if a full-package run is added it goes in the background.

## Review

- R1 Q4,S4,D2,Q7 `docs/tracker-protocol.md` says a plugin without `auth_schemes` "cannot serve a host bound in oidc.yaml" and fails the call, but an api_key-only plugin that reports no host cannot be tied to an oidc host and succeeds → D5: the doc sentence is amended to say the refusal applies once the plugin reports its host; task 1.5 edits `docs/tracker-protocol.md` too.
- R2 Q6,S6,D3 the kit already sets `Proxy-Authorization` beside the plugin's `AuthFunc` on every request, so Kaneo already sends both headers → not a conflict because the test (D3) is the missing proof, not a code change.
- R3 Q7,S7 `docs/providers.md` already says first-party plugins declare `api_key` and `gateway` → not a conflict because the explicit "no first-party plugin declares `bearer`" sentence is the change.
- R4 Q3,D2 the kit defaults `AuthSchemes` to `api_key`,`gateway` and fills `host` from `NewClient`, which all four first-party plugins call in `Init` → not a conflict because every first-party plugin reports a host before the new check applies.
- R5 Q3,S3,D2 the early `return nil, nil` in `mint` when no host is reported is the silent skip → not a conflict because task 1.2 puts the new check before that return.
- R6 Q1,S1,D1 `runPlugin` takes only a host, so the kind must reach `pluginEnviron` → not a conflict because task 1.1 changes the `runPlugin` signature and both callers.
- R7 Q2,S2 the known-host loop and the unknown-host full-environment rule stay as Q2 requires → not a conflict because only the wiki kind changes.
- R8 Q5,S5,D4 an empty scope yields an empty name; `ScopeAllowed` still matches `*` → not a conflict because D4 changes only the message.
- R9 cited line ranges in the packet were stale (`pluginEnviron` is at 298-343) → not a conflict because Observed cites symbols, and the packet's excerpts match the tree.
- R10 K3 the fake Kaneo API holds types only and no header assertions → not a conflict because the recording wrapper in task 1.4 asserts the two headers.
- R12 Q8,S8,D6 the S3 and GCS wiki plugins read the SDK default credential chains, which the archived allowlist dropped (found in a later review, not by the cold reader) → D6 and task 1.6 add the prefixes for the wiki kind.
- R13 Q9,S9,D7 a hostile or careless plugin can echo the token in an error message or on stderr → D7 redacts the message and says why stderr is excluded; not a conflict with the archived promise, which covers core's own output.
- R14 V1.3,V1.4 grep-only Validate lines may not be runnable by `run-validate` → task 1.9 runs `qrtx change run-validate` before archive and, if a grep line is refused, swaps in a `go test` docs check. Outcome: the grep lines were refused (not allowlisted) and replaced by V1.3 (`TestDocsCredentialHardening`, covers S7,S10); the old V1.4 was dropped.
- R11 C1-C5 the reader could not open `sdd/` → not a conflict because the Constitution lines cite a task or Validate line each.
