```change
name: gateway-token-cache
status: complete
packages: []
issues: ["kaneo:hgoqp9cev0ph4y41m93z8hdu"]
```

## Why

A gateway helper such as `gcloud auth print-identity-token` costs 570-700 ms and runs again in every qrtx process. Keeping its token in the OS keychain until the token expires, for hosts that ask for it, lets the next process skip the helper.

## User request

{: id="user-request"}
Tracker commands run the gateway token helper in every process

With an oidc.yaml gateway binding, the minted credential is cached in memory only (src/core/tracker_exec.go storeCredential; tracker_oidc.go:69 mints), so each CLI process runs the helper again. login.yaml hosts already keep a token in the keychain.

Measured on this machine against Kaneo: tracker list takes 1.3 s, of which the gateway helper is 570-700 ms (about 50%), HTTP 500-625 ms. Same helper cost on tracker get and next.

Needs a decision first: keeping the token in memory is deliberate. Option: opt-in cache until the JWT exp in the OS keychain. Part of the time is the helper script itself.

Tracker: `kaneo:hgoqp9cev0ph4y41m93z8hdu` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/hgoqp9cev0ph4y41m93z8hdu)

Decision given by the user on 2026-12-28: asked "may qrtx cache that token in the OS keychain until it expires?", answered "yes it may cache". Keychain until expiry only; no plain file; nothing for a token with no readable expiry.

## Acceptance

- With `cache: keychain` in a host's `gateway:` block, a second qrtx process for the same host and scope sends the same gateway token without running the helper.
- Without that key nothing changes: the helper runs in every process and the keychain is not touched.
- The token is stored only in the OS keychain, never in a file, and a token with no readable `exp` is never stored.
- A missing, locked or refusing keychain does not fail a command: the helper runs as before.

## Requirements

- Q1 An opted-in gateway token SHALL be reused across processes from the OS keychain while it has more than a minute left.
- Q2 A binding without the opt-in SHALL behave as before.
- Q3 The cache SHALL hold only a gateway helper token with a readable `exp`, only in the OS keychain.
- Q4 A cached token SHALL not be served when it is stale: expired, refused by the service, or minted under another scope or binding.
- Q5 A keychain failure SHALL not fail or change the command.
- Q6 oidc.yaml SHALL accept the opt-in only where it applies.

## Scenarios

- S1 (Q1) WHEN a second process lists issues on a host with `cache: keychain` and a token with an hour left THEN the helper has run once in total and the plugin receives the same gateway token.
- S2 (Q2) WHEN the gateway block has no `cache` key THEN the helper runs in each process and the keychain receives no call.
- S3 (Q3) WHEN the helper prints a token with no readable `exp`, or with under a minute left THEN no keychain entry remains and the next process runs the helper again.
- S4 (Q3) WHEN the binding has both a tracker token and a cached gateway token THEN the keychain holds the gateway token only, and no file under the repo or config directory holds it.
- S5 (Q4) WHEN the stored token has expired THEN the next process runs the helper and replaces the entry.
- S6 (Q4) WHEN the service answers 401 to a cached token THEN qrtx mints once with the helper, replays, and the entry holds the new token.
- S7 (Q4) WHEN the service answers any auth error that is not replayed, or still refuses after the replay THEN the entry is deleted.
- S8 (Q4) WHEN the gateway block's audience, helper or expected identity is edited, or the plugin reports another scope THEN the stored token is not sent and the helper runs.
- S9 (Q5) WHEN the keychain is unavailable, hangs or refuses the value as too large THEN the command succeeds with a freshly minted token.
- S10 (Q6) WHEN oidc.yaml has `cache` outside a `gateway:` block, on a `source:` gateway, or with a value other than `keychain` THEN the command fails with an error naming the file and host.
- S11 (Q4) WHEN the tracker key comes from `token_keychain` and the service answers 401 to a gateway token read from the keychain THEN qrtx mints once with the helper, replays, and the command succeeds.
- S12 (Q4) WHEN the fresh mint after a 401 fails THEN no keychain entry remains.
- S13 (Q4) WHEN `HOME` or a `CLOUDSDK_`, `GOOGLE_`, `AWS_` or `AZURE_` variable differs from the one the token was minted under THEN the stored token is not sent and the helper runs.

## Decisions

- D1 Opt-in per host: `cache: keychain` inside the `gateway:` block. Rejected: on by default, because memory-only was deliberate, the card proposes opt-in, and unattended machines would start writing to their keychain.
- D2 Only the gateway slot with a `helper` is cached. Rejected: the inline tracker token and `source:` mints, because the user was asked about the gateway helper's token.
- D3 One entry per host and scope in keychain service `qrtx-gateway`, holding the token and a SHA-256 of the gateway Mint. Rejected: storing the helper argv or `exp` beside it, because argv may carry a secret and `exp` is read from the token itself.
- D4 Any auth error deletes the entry. Rejected: the login rule of keeping it on a plain auth error, because a gateway that refuses one account with no retry flag would then be sent the same token until it expired.
- D5 Keychain failures are silent and fall back to the helper. Rejected: a warning, because it would repeat on every hook and daemon run of a headless machine.
- D6 An expired or near-expired entry is deleted when read. Rejected: a timed cleanup, because no qrtx process is certain to be running at expiry.
- D7 A 401 on a gateway token read from the keychain is replayed even when the tracker key is from `token_keychain`. Rejected: the existing no-replay rule there, because it assumes nothing sent can change, and the gateway token can.
- D8 A fresh mint deletes the entry before any helper runs. Rejected: relying on the later overwrite, because a failed mint or store would leave the refused token.
- D9 The stored hash also covers `HOME` and every `CLOUDSDK_`, `GOOGLE_`, `AWS_` and `AZURE_` variable, so another identity environment does not get this token. Rejected: hashing the whole environment, because session variables would defeat the cache.

## Risks

- The helper's account changes (another `gcloud auth login`) while a token is cached → the old token is used until it expires or the service refuses it; `expect:` pins the identity and editing it drops the reuse. Documented.
- An entry that is never read again stays in the keychain after it expired → it is useless by then; the docs give the service name to delete it by.
- An older qrtx refuses an oidc.yaml with the unknown key `cache` → update every qrtx binary before adding it; documented.
- A helper that picks its identity from something else (a config file, another variable) keeps the old token until expiry → documented; `cache:` is left off for such a helper.
- A gateway that refuses with a redirect to a sign-in page instead of an auth error evicts nothing, so the token is sent until it expires → documented with the service name to delete the entry by.
- A locked keychain costs up to 5 s once per process before the helper runs → opt-in only, and the existing keychain timeout bounds it.

Deploy: release the reader first: update every qrtx binary on the machine (restart a running sync daemon), then add `cache: keychain` to oidc.yaml.

Rollback: remove the `cache: keychain` line, then go back to the older qrtx; leftover entries in service `qrtx-gateway` expire with their tokens and can be deleted in the OS keychain.

PRs: one for the change

## Observed

- `src/core/tracker_exec.go` `mintBinding` asks `cachedCredential` (memory) and then `mintCredentialExp`; `storeCredential` keeps a credential only with a non-zero `exp`; `run` replays once with `mint(true)` and calls `dropCachedCredential` on an auth error.
- `src/core/tracker_oidc.go` `mintCredentialExp` mints `b.Mint` and `b.Gateway` separately with `mintTokenExp`, which returns a zero time for a token with no readable `exp` and refuses an expired one.
- `src/core/login_store.go` has `secretStore`, `loginStore` and `keychainCall` (5 s timeout, remembered per host); `Set` reports `errTooBig`.
- `src/qrtx-kit/oidc.go` `LoadOIDC` refuses unknown keys; `mintKeys` lists the keys of a `gateway:` block; `BindOIDC` rewrites the file from the struct, so a new field survives a rewrite.
- `src/core/login_store_test.go` `useFakeStore` and `src/core/tracker_oidc_test.go` `oidcRepo` give a fake keychain and a fake helper.
- `docs/providers.md:163` says a reused token is never written to disk.
- The timings are the card's (`qrtx tracker list` 1.3 s); they were not re-measured here.

## Assumptions

- "it may cache" approves caching; opt-in (the card's option) is how it is offered.

## Non-goals

- No file cache and no fallback file.
- No caching of the inline tracker token, of `source:` mints, or of a token with no readable `exp`.
- No change to login.yaml hosts.
- No edit of the user's own oidc.yaml.
- No faster helper script.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/qrtx-kit/oidc.go`: add `Mint.Cache`, accept it only in a `gateway:` block with a `helper`, value `keychain`; test in `src/qrtx-kit/oidc_test.go` (verify: `go test ./src/qrtx-kit -run OIDCCache`; covers S10)
- [x] 1.2 `src/core/gateway_cache.go`: read, store and delete the keychain entry; use it from `src/core/tracker_oidc.go` (with `fresh`) and `src/core/tracker_exec.go`; show the key in `src/core/cli/setup.go`; tests in `src/core/gateway_cache_test.go` (verify: `go test ./src/core -run GatewayCache`; covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S11,S12,S13)
- [x] 1.3 Docs: `docs/providers.md`, `docs/tracker-protocol.md` and `changelog.d/gateway-token-cache.md` (verify: the changelog collect check passes)

## Validate

- [x] V1.1 go test ./src/core -run 'GatewayCache|TestOIDC|TestCredentialRetry' covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S11,S12,S13
- [x] V1.2 go test ./src/qrtx-kit -run 'OIDC' covers S10

## Constitution

- C1 Rule 1 → this plan precedes the code.
- C2 Rule 2 → plan, code and archive go on this branch in one PR; nothing is pushed without the go-ahead.
- C3 Rule 3 → V1.1 and V1.2 use `-run` filters on one package each.
- C4 Rule 4 → edits use the Edit and Write tools, apart from test runs and commits.
- C5 Rule 5 → only targeted tests run; a slow one runs in the background.
- C7 Rule 7 → push and PR are asked for once, naming the PR account.
- C8 Rule 8 → the minted gateway token lives only in the OS keychain (service `qrtx-gateway`), approved by the user on 2026-12-28; oidc.yaml holds the helper argv and `cache: keychain`, never a token; tests use fake tokens and a fake store.
- C9 Rule 9 → `.sdd.yaml` sets no `pr_sync`, so the rule does not apply.

## Review

- R1 S6 Q4 A4 a `token_keychain` tracker key suppresses the replay, so a stale cached gateway token fails the command → D7, S11.
- R2 Q4 S7 D6 a failed replay mint leaves the refused entry → D8, S12.
- R3 Q4 D3 K1 the same Mint gives other identities in other environments → D9, S13, and a risk line for what the variables do not cover.
- R4 Q4 D4 K1 a redirecting gateway never evicts → a risk line and docs.
- R5 QRTX_OIDC src/core/cli/setup_places.go:187 setup places redirect files but not the keychain → not a conflict because the entry is keyed to the same gateway Mint hash and real runs check scopes before reading it.

## Gaps

- G1 Tasks `qrtx tracker setup` rewrites a binding and could drop `cache` when rerun with `--oidc-helper` → none: that replaces the whole host binding, gateway included, as today.
- G2 Tasks the user's measured command stays slow until they opt in → none: D1; the summary tells them the line to add.
- G3 Tasks no real-keychain round trip is tested → none: tests never touch a real keychain; the login code already uses the same store.
