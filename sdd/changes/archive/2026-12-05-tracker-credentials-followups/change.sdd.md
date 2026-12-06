```change
name: tracker-credentials-followups
status: complete
packages: []
```

## Why

`tracker-credentials-federated` and `tracker-credentials-hardening` (both archived, issue #111) left four items out on purpose, each because it changes a settled scenario or needs a check first: a minted token is used even when it is already expired, core mints again for every plugin call, a plugin's stderr is passed on unscrubbed, and the tracker `capabilities` call still gets the whole environment while any host uses `token_command`. This change plans them as four small phases so each can be accepted or dropped on its own.

Approach: all four live in core (`tracker_exec.go`, `tracker_oidc.go`). No envelope, `auth_schemes` or `oidc.yaml` format change. Phases are ordered so expiry (which parses `exp`) lands before reuse (which keys on it). Every phase stays `review` until accepted.

## User request

Add the remaining deferred tasks of the credentials work to the plan so the fixes can be planned: narrow the tracker `capabilities` environment (`tracker_exec.go`), scrub a minted token from plugin stderr (`tracker_exec.go`, `docs_wiki_exec.go`), refuse an expired token (`tracker_oidc.go`), and reuse a token across operations (`tracker_exec.go`, `tracker_oidc.go`).

## Acceptance

- A helper that prints a JWT whose `exp` is in the past makes the operation fail with an `auth` error naming the host, with zero plugin runs; a token with no `exp`, or with a future `exp`, is used as before.
- Two operations on one host and scope in one qrtx process run the helper once while the token has more than 60 seconds left, send the same token to the plugin, and write it nowhere; a token with no `exp` is never reused, and a `retry_credential` replay always mints a fresh token.
- A plugin that writes the minted token or gateway identity to stderr, in one write or split across two, shows `[redacted]` on the user's stderr and keeps every other line; a run with no credential streams stderr as before.
- While a host is bound with `token_command`, the `capabilities` call of a plugin that answers without a credential does not see `FOO_SECRET`; a released plugin that needs the full environment there still works through one retry; operations of the `token_command` host are unchanged.
- `docs/providers.md` and `docs/tracker-protocol.md` describe the expiry check, reuse, stderr scrubbing and the narrowed `capabilities` call.

## Requirements

- Q1 Core SHALL refuse a minted token whose JWT `exp` claim is not in the future with an `auth` error naming the host, and SHALL accept a token with no `exp` claim.
- Q2 Core SHALL reuse a minted token in memory for the same host and scope within one process while its `exp` is more than 60 seconds ahead, and SHALL NOT reuse a token with no `exp`, write it to disk, or reuse it across hosts or scopes.
- Q3 Core SHALL replace the minted token and gateway identity with `[redacted]` in a plugin's stderr when a credential was sent, line by line, and SHALL pass stderr through unchanged when none was sent.
- Q4 Core SHALL run a tracker plugin's `capabilities` call with the allowlisted environment while a host is unknown, and SHALL retry it once with the full environment only when that call fails with an `auth` error and a `token_command` binding exists.
- Q5 A `retry_credential` replay SHALL mint a fresh token and replace the reused one.
- Q6 The docs SHALL describe the expiry check, token reuse, the stderr scrubbing and its line limit, and the narrowed `capabilities` call.

## Scenarios

- S1 (Q1) WHEN a helper prints a JWT with `exp` ten seconds in the past THEN the operation fails with an `auth` error naming the host and saying the token has expired, and the fake plugin ran zero times.
- S2 (Q1) WHEN the helper prints a JWT with `exp` one hour ahead, a JWT with no `exp`, or an opaque access token THEN the operation succeeds as before.
- S3 (Q2) WHEN two operations run in one process on one host and scope with a token that expires in one hour THEN the helper ran once, both plugin runs received the same token, and no file under the config or temp directory contains it.
- S4 (Q2) WHEN the cached token has 30 seconds left, or no `exp` THEN the next operation runs the helper again.
- S5 (Q2) WHEN two hosts, or one host with two scopes, are used in one process THEN each runs its own helper once.
- S6 (Q5) WHEN a plugin answers 401 with `retry_credential` while the cached token still has an hour left THEN the helper runs again, the replay carries the new token, and the next operation reuses the new one.
- S7 (Q3) WHEN a plugin writes the token in one stderr write, or splits it across two writes inside one line, THEN the user's stderr shows `[redacted]` in its place and the other lines of that output are unchanged.
- S8 (Q3) WHEN a plugin writes text with no final newline and exits THEN that text appears, redacted, before the call returns.
- S9 (Q3) WHEN no credential was sent THEN stderr bytes reach the user's stderr as the plugin writes them, without waiting for a newline.
- S10 (Q4) WHEN a `token_command` binding exists, the host is unknown and the plugin answers `capabilities` without resolving a credential THEN its dumped environment shows no `FOO_SECRET` and no `ACTIONS_ID_TOKEN_REQUEST_TOKEN`.
- S11 (Q4) WHEN the narrowed `capabilities` call fails with an `auth` error and a `token_command` binding exists THEN core runs `capabilities` once more with the full environment, and a plugin that needs it succeeds.
- S12 (Q4) WHEN the narrowed call fails with any other error, or no `token_command` binding exists THEN core does not retry.
- S13 (Q4) WHEN an operation runs for a host bound with `token_command` THEN the plugin still gets the full environment, and a host bound with `token_env` does not.
- S15 (Q2) WHEN a plugin answers an operation that carried a cached credential with an `auth` error and no `retry_credential` THEN the next operation runs the helper again.
- S14 (Q6) WHEN a reader opens `docs/providers.md` and `docs/tracker-protocol.md` THEN they describe the expiry check, reuse, stderr scrubbing with its line limit and the narrowed `capabilities` call.

## Decisions

- D1 A token is refused when `exp` is at or before now, with no skew. Rejected: a skew window, because core cannot know how long the plugin call takes and a window would refuse tokens a short call would have finished with; reuse (D2) has its own 60 second margin.
- D2 Reuse is a mutex-guarded package-level in-memory map, held in `execTracker.mint` around the `mintCredential` call (not inside `mintCredential`), keyed by host and scope, valid while the earlier `exp` of the token and the gateway identity is more than 60 seconds ahead, lost when the process ends, with a `resetTokenCache` helper for tests. It is package-level because `newExecTracker` builds a fresh instance per call (`tracker_open.go:72`, `tracker_open.go:104`, `tracker_scope.go:116`). Any `auth` error from a run that carried a cached credential drops that entry, so a revoked token is not reused by the rest of a long sync. Rejected: a field on `execTracker`, because instances do not live across operations; and a map inside `mintCredential`, because its existing tests call it repeatedly with the same host and scope and different bindings. Rejected: an on-disk cache, because the token would outlive the process and need file permissions and cleanup, which the archived change set out to avoid.
- D3 `exp` is checked in `mintToken` for the token and, when the binding has one, for the gateway identity. A token with no `exp`, or a non-numeric `exp`, is accepted and never reused; a pair is cached only when both have a numeric `exp`. Rejected: refusing a non-numeric `exp`, because the claim is not verified and core should not refuse what it cannot read. Rejected: reusing for a fixed time, because core cannot tell when the provider revokes it.
- D4 A `retry_credential` replay calls a fresh-mint path of `mint` (a `fresh bool`) that skips the lookup and overwrites the map entry; the replay call is in `run` (`tracker_exec.go:160`). Rejected: dropping the entry and letting the next call mint, because the replay token would then be minted twice.
- D5 Stderr scrubbing buffers by line, up to 1 MiB per line, and flushes at exit; with a credential sent, a line over the limit is replaced by `[line too long, withheld]`. Rejected: passing the overlong text on, because a token could then straddle the cut; and scrubbing per write, because a token can span two writes (the reason D7 of the hardening change left stderr alone); the line buffer is what closes that. Tokens are single line, so a line buffer is enough. The writer takes a mutex, is flushed in a `defer` after the plugin exits, and ignores writes after close, because `Run` can return early on a timeout while the copy goroutine still writes. Core wraps stderr only when a credential was sent; with none, `os.Stderr` (or a test buffer) is passed unwrapped, so the child keeps the real file.
- D6 The narrowing is keyed on the operation: `run` passes `pluginEnviron` a `narrow` flag set for `capabilities`, because `e.host` is also empty for a host-less api_key plugin. The retry sits in `Capabilities` before `oidcHint`, once, with the full environment, only on an `auth` error while a `token_command` binding exists; a failure that surfaces as `unavailable` is not retried (S12). Rejected: retrying on `unavailable` too, because it would hide a real plugin crash behind a second full-environment run. Rejected: keeping the full environment for every unknown host, which is the gap; and narrowing without a retry, because released plugins run `token_command` inside `capabilities` before they report a host and would break.
- D7 Operations on a host bound with `token_command`, and operations of a plugin that reported no host while a `token_command` binding exists, keep the full environment (today's behaviour; the command runs inside the plugin). Rejected: narrowing them too, because the command's own needs (`AWS_*`, `CLOUDSDK_*`, `KUBECONFIG`) are unknown to core.
- D8 The check of released plugins is a test that runs `capabilities` of each first-party plugin binary built from the tree under the narrowed environment, plus the retry as the safety net for plugins outside the tree. Rejected: a live check against released binaries, because it needs network and the retry already covers them.

## Risks

- A cached token is revoked while it still has time left → the plugin answers 401 with `retry_credential` and the replay mints fresh (S6); any `auth` error drops the entry (S15), so a plugin that does not send `retry_credential` fails once and the next operation mints again.
- A released plugin fails `capabilities` under the narrowed environment as `unavailable` rather than `auth` → it gets no retry and the user sees the failure; accepted in D6, and 4.1 checks the first-party plugins.
- Redaction misses a token the provider returns re-encoded (URL or base64 form) → the promise is for the exact strings core sent (Non-goals); the docs keep "a plugin MUST NOT print a credential".
- The line buffer delays stderr of a credentialed run until a newline or exit → progress lines normally end in a newline; S9 keeps the uncredentialed path streaming.
- The retry reruns a plugin's `capabilities`, which can run a `token_command` twice → it happens only after an `auth` failure, once, and only with a `token_command` binding.

Deploy: n/a (core only, nothing persists, no other process depends on the order).

Rollback: n/a (nothing persists; reverting the commits restores the old behaviour).

## Observed

- `tracker_exec.go` `mint` calls `mintCredential` on every `run` and keeps nothing between calls; `run` replays once on `retry_credential` (lines 140-165).
- `tracker_oidc.go` `mintToken` ends with `checkClaims`, which compares `aud`, `email` and `sub` and does not read `exp`; `jwtClaims` already decodes the payload (lines 56-130).
- `tracker_exec.go` `runPlugin` sets `cmd.Stderr = stderr` directly; a comment states the stderr is not scrubbed (lines 237-300). The wiki caller passes `os.Stderr` (`docs_wiki_exec.go:50`), the tracker caller `e.stderr`.
- `tracker_exec.go` `pluginEnviron` returns the full environment for tracker plugins whose host is unknown while any `token_command` binding exists; `Capabilities` runs before the host is known.
- The kit answers `capabilities` for an unbound host before resolving a credential (archived `tracker-credentials-federated`, `providers/kit/credentials.go` `unboundError`); plugins released before it resolve the credential first.
- The archived notes list these four as deferred: `sdd/changes/archive/2026-12-05-tracker-credentials-hardening/change.sdd.md` (Non-goals and Deferred).

## Assumptions

- All first-party plugins in the tree answer `capabilities` under the narrowed environment; task 4.1 proves it before the narrowing lands.
- One qrtx process runs many plugin operations (sync, outbox flush), which is where reuse saves helper runs.
- No real-bucket check of the wiki S3 and GCS plugins is possible in tests.

## Non-goals

- Redacting re-encoded forms of the token, or a plugin's own copies of it.
- Verifying a token's signature, or any claim beyond `exp`.
- An on-disk token cache, or reuse across qrtx processes.
- Any change to the envelope, `auth_schemes` values or `oidc.yaml` format.
- The real-bucket run of the wiki S3 and GCS plugins (needs the user's cloud credentials); see Deferred.

## Deferred

- `wiki-real-bucket-check`: run the S3 and GCS wiki plugins against a real bucket with the allowlisted environment, to confirm the `AWS_*`, `GOOGLE_*`, `CLOUDSDK_*` and `AZURE_*` defaults are enough. Needs the user's credentials, so it is manual.

## Tasks

### Phase expiry
{: id="phase-01" status="accepted" file="phases/01-expiry.md"}

### Phase reuse
{: id="phase-02" status="accepted" file="phases/02-reuse.md"}

### Phase stderr
{: id="phase-03" status="accepted" file="phases/03-stderr.md"}

### Phase env-narrow
{: id="phase-04" status="accepted" file="phases/04-env-narrow.md"}

## Validate

- [x] V1.1 `go test . -run 'TestOIDCExpired|TestOIDCNoExp'` covers S1,S2
- [x] V1.2 `go test . -run 'TestOIDCReuse|TestOIDCReuseRetry'` covers S3,S4,S5,S6,S15
- [x] V1.3 `go test . -run 'TestPluginStderrRedact'` covers S7,S8,S9
- [x] V1.4 `go test . -run 'TestCapsNarrowEnv|TestPluginEnvTokenCommand'` covers S10,S11,S12,S13
- [x] V1.5 `go test . -run TestDocsCredentialFollowups` covers S14

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/tracker-credentials-followups/` and passes `finish-propose` before any code.
- C2 Rule 2: archive in the implementing PR → the last task of the last accepted phase archives the change on the implementing branch.
- C3 Rule 3: Validate lines are targeted → every Validate line uses a `-run` filter on the root package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task edits, then runs its check as a separate step.
- C5 Rule 5: Long test runs go in the background → no phase needs a run over about a minute; a `./cli` run, if added, goes in the background.

## Review

- R1 Q5,D4,S6 the replay calls the same `mint` as the first attempt, so a cache in `mint` would return the revoked token → D4 gives `mint` a `fresh` flag that skips the lookup and overwrites the entry; task 2.2 changes the call in `run`.
- R2 Q2,D2 `mintCredential` tests call it repeatedly with one host and scope and different bindings, so a map inside it would serve stale tokens → D2 puts the map in `execTracker.mint`; task 2.1 and 2.3 (`resetTokenCache`).
- R3 Q1,D3 the claims did not say which token's `exp` applies when a gateway identity is minted too → D3 checks both in `mintToken`, caches the earlier `exp`, and treats a non-numeric `exp` as absent; task 1.1 and 2.1.
- R4 Q2,D2 a revoked token whose plugin sends no `retry_credential` would be reused by a long sync → D2 drops the entry on any `auth` error; S15, task 2.2.
- R5 Q3,D5 `cmd.Stderr` is an `*os.File` today, and a writer adds a copy goroutine that can race a timeout → D5 adds a mutex, a deferred flush and ignored writes after close, and wraps only when a credential was sent; tasks 3.1, 3.2.
- R6 Q4,D6 `pluginEnviron` cannot tell `capabilities` from an operation of a host-less plugin → D6 keys the narrowing on the operation with a `narrow` flag; D7 states the host-less case keeps today's environment; task 4.2.
- R7 Q4,S12,D6 a released plugin that fails `capabilities` as `unavailable` gets no retry → accepted in D6 and Risks.
- R8 Q4,D6 `oidcHint` wraps `run` in `Capabilities` → D6 puts the retry before the hint; task 4.2.
- R9 Q2,D2 reuse matters only across instances, since `newExecTracker` runs per call (`tracker_open.go:72`, `tracker_open.go:104`, `tracker_scope.go:116`) → D2 cites them as the reason for a package-level map.
- R10 D8,C5 task 4.1 builds several plugin binaries → task 4.1 builds them once in a shared step; the run is a single `-run` filter on the root package.
- R11 XDG_CONFIG_HOME `plugin_install.go:80` → not a conflict because it is only the plugin install path, and `XDG_` stays in the base set.
- R12 XDG_CONFIG_HOME `telemetry/store.go:65` → not a conflict because the telemetry store is unrelated to the token map and stderr scrubbing.
- R13 XDG_CONFIG_HOME `tracker_identity.go:19` → not a conflict because it is a comment on the identity path, and S3 asserts no file under the config or temp directory holds the token.
- R14 Q3,D5 `runPlugin` has other callers (`docs_wiki_exec.go:50`, `tracker_pluginenv_test.go:27`) → they send no credential, so scrubbing does not apply; task 4.2 lists both for the `narrow` parameter.
