```change
name: wiki-object-store
status: complete
packages: []
issues: ["file:sdd-2gsnkz"]
```

## Why

`qrtx docs` can publish only to a directory on the machine that runs it (the `fs` engine). A team that wants the generated docs and SVGs in a shared bucket has to run `qrtx-wiki-http` in front of one machine's disk. The wiki@v1 contract already says any program can serve it, but qrtx has no client for a wiki program: `OpenDocsWiki` accepts only `fs`. This change adds that client and two plugin binaries, `qrtx-wiki-s3` and `qrtx-wiki-gcs`, with conditional writes done by the object store itself. Plugins keep the cloud SDKs out of the `qrtx` binary.

## User request

{: id="user-request"}
wiki-object-store: gcs and s3 drivers with conditional writes.

`wiki-object-store`: `gcs` and `s3` drivers with conditional writes.

Deferred from qrtx change `docs-gen-wiki-adapter`.

Tracker: `file:sdd-2gsnkz`

Answer from the user: ship them as separate plugins, not built into qrtx. The user also wants plugins (wiki, telemetry and others) to be downloaded as needed, and the source tree reorganised under `src/qrtx`, `src/qrtx-telemetry` and so on, coordinated with the other sessions; those two are planned apart (see Deferred).

## Acceptance

- With `docs.wiki.driver: s3` (or `gcs`) and a bucket in `.sdd.yaml`, `qrtx docs gen` and the publish at archive write the pages and SVGs to the bucket and read them back through the `qrtx-wiki-s3` (or `qrtx-wiki-gcs`) plugin, using the cloud SDK's own credentials; no secret is read from `.sdd.yaml`.
- A write names the version it last read; the object store refuses it when the object changed in between, and a create refuses when the object exists. Two publishers never overwrite each other silently.
- When the plugin is not installed, the publish stays queued and the message names where qrtx looked and how to install it.
- `driver: fs`, the default, behaves exactly as before.

## Requirements

- Q1 For a driver other than `fs`, qrtx SHALL serve the wiki@v1 ops by running `qrtx-wiki-<driver>` once per op, with kind `wiki`, the `docs.wiki.config` block as config and a timeout, and SHALL return its result, or its adapter error itself: same code and message, with no `tracker` wording and no wrapper.
- Q2 A missing plugin SHALL fail the op with an `unavailable` error that names every place searched and ends with the `go install` line for that driver, and the publish SHALL stay queued.
- Q3 The `s3` and `gcs` plugins SHALL make every write conditional in the object store itself (`If-Match` or `If-None-Match` on S3, generation preconditions on GCS), so a create over an existing object and a write on a stale version fail with `conflict`, with no read-then-write window. The current version in the message comes from a metadata read after the failure; when that read fails the message says the current version is unknown.
- Q4 The plugins SHALL apply the same path, media-type and SVG rules as the `fs` engine, and SHALL refuse a page or asset the contract refuses.
- Q5 `list_pages` and `list_assets` SHALL return every object under the prefix, sorted, with paths relative to `pages/` or `assets/`, however many pages the store returns per request, and SHALL skip keys that end in `/` or fail `CleanPath`.
- Q6 The plugins SHALL validate their config before any request: a bucket is required, an unknown key is refused naming it, and no credential key exists.
- Q7 The plugins SHALL map store failures to adapter codes: a missing object on a read is `not_found`; a failed precondition (HTTP 412, S3 409 `ConditionalRequestConflict`) and a write with a base version to an object that is gone are `conflict`; a credential or network failure is `unavailable` or `auth` with the cause.
- Q8 `docs.wiki.mode: pr` SHALL refuse a driver other than `fs`, naming both settings, in every command that would write (`docs gen`, `docs publish --retry`, archive), before any write.
- Q9 `qrtx docs status` and `docs gen` SHALL name the driver and bucket location instead of a directory when the driver is not `fs`, and a plugin failure in `docs status` SHALL print `wiki: unavailable` with the cause instead of aborting the command.

## Scenarios

- S1 (Q1) WHEN `docs.wiki.driver` is `memfake` and a `qrtx-wiki-memfake` plugin is on PATH THEN `PutPage` then `GetPage` through qrtx return what the plugin stored, and the plugin received kind `wiki`, the op name and the `docs.wiki.config` block, with no capabilities request first.
- S2 (Q1) WHEN the plugin answers with a `conflict` error THEN the caller gets that `*AdapterError` itself (same code and message, no `tracker` text) and `PublishDocs` reports the page as failed.
- S3 (Q2) WHEN no `qrtx-wiki-s3` exists in the plugin directories or on PATH THEN a publish fails with `unavailable` naming the places and `go install github.com/millerscout/qrtx/cmd/qrtx-wiki-s3@latest`, and the queue entry stays.
- S4 (Q3) WHEN a page is created with base version "" and the object exists THEN the plugin returns `conflict` naming the current version and the object is unchanged.
- S5 (Q3) WHEN two writers read version V and both write with base V THEN exactly one succeeds and the other gets `conflict`.
- S6 (Q4) WHEN an SVG with a `<script>` element is put as an asset THEN the plugin refuses it naming the construct and stores nothing.
- S7 (Q5) WHEN the store holds 2,500 pages under `generated/`, the store returns at most 1,000 per request, and `pages/` also has a key `generated/` and a key `generated/.bad` THEN `list_pages` returns the 2,500 pages sorted and neither foreign key.
- S8 (Q6) WHEN the config has no bucket, or has a key `secret` THEN the plugin fails before any request, naming the missing or unknown key.
- S9 (Q7) WHEN the object does not exist THEN `get_page` is `not_found`; WHEN a put names a base version and the object is gone THEN it is `conflict`; WHEN the store rejects the credentials THEN the error is `auth` and names the cause.
- S10 (Q8) WHEN mode is `pr` and the driver is `s3` THEN `docs gen` and `docs publish --retry` both fail naming `docs.wiki.mode` and `docs.wiki.driver` and write nothing, to the bucket or the checkout.
- S11 (Q9) WHEN `qrtx docs status` runs with driver `s3` THEN it prints `wiki s3://<bucket>/<prefix>` and lists the generated pages from the plugin; WHEN the plugin is missing THEN it prints `wiki: unavailable` with the cause and still prints the rest of the status.
- S12 (Q1) WHEN the driver is `fs` or unset THEN no plugin process starts and the existing tests pass unchanged, except `TestDocsConfig`, which no longer expects `driver: s3` to be refused as unsupported.

## Decisions

- D1 Two plugin binaries `cmd/qrtx-wiki-s3` and `cmd/qrtx-wiki-gcs`, one process per op, found through `pluginPath`. Rejected: building the drivers into `qrtx`, because the user chose plugins and the SDKs would grow the main binary for everyone.
- D2 A shared package `wiki/objstore` holds a `Store` over a small `Bucket` interface (get, conditional put, list); each plugin wraps `kit.WikiHandler` in a handler that parses and validates the config, builds its `Bucket` and delegates, and only implements `Bucket`. Rejected: two full stores, because path, media-type and SVG rules and listing order would be written twice and drift.
- D3 The object's native version is the contract version: the S3 ETag (quotes stripped; no multipart upload is used) and the GCS generation. Rejected: a content hash like `fs`, because a hash cannot be used in `If-Match` or a generation precondition, and the contract only needs a version that changes with content.
- D4 Credentials come from each SDK's default chain (AWS shared config and environment, Google application default credentials). Rejected: a key in `.sdd.yaml` or in the plugin config, because the repo file is committed.
- D5 Plugins live in the same Go module under `cmd/`, so the root `go.mod` gains the SDK requirements but the `qrtx` binary imports none of them. Rejected: nested modules with their own `go.mod`, because `go install` of a nested module needs its own tags and no `replace`, which this repository does not release today.
- D6 Object keys are `<prefix>pages/<path>` and `<prefix>assets/<path>`, the same split as the `fs` root. Rejected: one flat namespace, because a page and an asset may share a name.
- D7 `docs.wiki.mode: pr` works only with `fs`. Rejected: opening a pull request for a remote store, because a pull request needs files in git.
- D8 The tests run against in-process fakes of the exact calls each adapter makes (an `httptest` server for S3 and for the GCS JSON API, and an in-memory `Bucket` for `wiki/objstore`); live tests are gated by an environment variable and are not part of CI. Rejected: requiring a real bucket or an emulator in CI, because it needs credentials or an extra binary.

- D9 `execTracker.run` is split so a kind-parametrised `runPlugin` does the process work (binary lookup, envelope, deadline, exit code and response decoding) without the `capabilities` handshake or the tracker deadline variable, and `execWiki` and `execTracker` both call it. Rejected: reusing `execTracker` for the `wiki` kind, because it hardcodes kind `tracker`, asks the plugin for `capabilities` first, which a wiki plugin answers with `invalid`, and wraps errors with tracker wording.
- D10 A driver name is any name `checkBackendName` accepts; whether the plugin exists is found at the first op. `OpenDocsWiki` therefore no longer refuses an unknown driver. Rejected: a fixed list of drivers in qrtx, because that would stop a third party's `qrtx-wiki-<name>` plugin.
- D11 One shared function `checkWikiModeDriver` refuses `mode: pr` with a non-`fs` driver and is called by `OpenDocsWiki`, `WikiMode` and `PublishDocsPR`. Rejected: checking only in the queue path, because `docs gen` writes to the store directly.
- D12 `OpenDocsWiki` returns a location label (a path for `fs`, `s3://bucket/prefix` otherwise) in place of the absolute root, and its two callers print it. Rejected: leaving the path and adding a second return value, because both callers only print it.
- D13 Assets are written with a single `PutObject` call, never the multipart upload manager, so the S3 ETag stays a change token usable in `If-Match`. Rejected: the upload manager, because it may split a large object into parts whose ETag is not a content token.

## Risks

- A fake can drift from the real service → each adapter is a thin call layer (get, put with precondition, list), and a gated live test runs the same conformance cases against a real bucket.
- One process per op is slow for a large publish: `PublishDocs` makes one read per page or asset and one write per changed one, each starting a process that builds the SDK client → the default timeout is 30 seconds per op and `docs.wiki.timeout` raises it; a long-lived plugin mode is deferred.
- An S3-compatible store that ignores `If-None-Match` would allow silent overwrite → the plugin sends the header and, on a store that ignores it, the conformance case S4 fails on the live test; the docs name stores known to honour it.

Deploy: ship `qrtx` with the plugin client first, then the plugin binaries; a `qrtx` without the client ignores `docs.wiki.config`, and a plugin without the client is never started.

Rollback: n/a (nothing persists beyond objects in the user's bucket, which stay readable; `git revert` removes the client and the plugins).

## Observed

New names this plan adds, absent from the repository today: `execWiki`, `runPlugin`, `checkWikiModeDriver`, `docs_wiki_exec.go`, `wiki/objstore`, `Bucket`, `cmd/qrtx-wiki-s3`, `cmd/qrtx-wiki-gcs`, `docs.wiki.config`, `docs.wiki.timeout`, `memfake`, `go install`, `ConditionalRequestConflict`. `tracker_exec.go` `execTracker.run` hardcodes kind `tracker`, sets a tracker deadline variable, and its `call` asks for `capabilities` first, which `kit.WikiHandler` answers with `invalid` for any op outside wiki@v1; `execTracker.fail` wraps errors as `TrackerCallError`; `pluginPath` says `<name> not found in <dirs>, PATH` and has no install line. `docs_config_test.go` `TestDocsConfig` expects `driver: s3` to fail as unsupported. `docs_gen.go` and `cli/docs.go` `runDocsGen` call `PublishDocs` on the store directly even in pr mode, and `docs status` returns on a `ListPages` error. `kit.WikiHandler` ignores its config argument. Asset `Data` is `[]byte`, base64 in the JSON envelope on both ends. `docs_config.go` has `OpenDocsWiki`, which accepts only `fs` and `""` and returns an error `docs.wiki.driver ... is not supported (use fs)` for anything else, and returns the store with the absolute root; `DocsWikiConfig` has `Driver`, `Root`, `Mode` and `Base`. `wiki/wiki.go` defines `Store`, `CleanPath`, `Conflictf`, `NotFoundf`, `MediaTypeFor` and the op names; `wiki/svg.go` has `CheckSVG`; `wiki/fs/fs.go` is the one engine and holds the version, create-versus-base and SVG rules. `providers/kit/wiki.go` has `WikiHandler` and `kit.Serve` already serves a `wiki` kind to a plugin. `tracker_exec.go` has `execTracker`, `pluginPath`, `pluginDirs` and `SetPluginDirs`, which find `qrtx-tracker-<name>` in the executable's directory and on PATH and run it once per op; no Go file runs a `qrtx-wiki-*` program (`cmd/qrtx-wiki-http` is a server, not a plugin). `docs_gen.go` has `PublishDocs`, which calls `GetPage`, `PutPage`, `GetAsset` and `PutAsset`. `cli/docs.go` prints the wiki root path in `docs status` and `docs gen`. `docs_pr.go` reads `DocsWikiConfig` for pr mode. `go.mod` has no `cloud.google.com/go/storage` and no AWS SDK.

## Assumptions

- The user has S3 or GCS credentials in the SDK's usual places and a bucket; creating buckets is out of scope.
- S3-compatible stores such as MinIO honour `If-Match` and `If-None-Match`; the docs say so.

## Non-goals

- Downloading plugins on demand, and moving the source under `src/` (both in Deferred).
- Telemetry or tracker plugins.
- Creating or configuring buckets, lifecycle rules or public access.
- A long-lived plugin process, caching, or listing beyond the prefix.
- Pull requests for a remote store (D7).

## Deferred

- `plugin-download`: fetch a plugin (wiki, telemetry and others) when it is first needed, instead of `go install` by hand.
- `repo-layout-src`: move the source under `src/qrtx`, `src/qrtx-telemetry` and so on, sequenced with the other sessions that are changing files at the same time.

## Tasks

### Phase 1 Plugin client and shared store accepted

- [x] 1.0 In `tracker_exec.go` split `runPlugin` out of `execTracker.run` (D9) and keep every tracker test passing; verify: `go test . -run Plugin`; covers S12
- [x] 1.1 Add `docs_wiki_exec.go` with `execWiki`, a `wiki.Store` that calls `runPlugin` for `qrtx-wiki-<driver>` once per op with kind `wiki`, the config block and a timeout, returns the plugin's `*AdapterError` itself, and appends the `go install` line to a missing-plugin error; verify: `go test . -run WikiExec`; covers S1,S2,S3
- [x] 1.2 In `docs_config.go` add `Config map[string]any` and `Timeout` to `DocsWikiConfig`, make `OpenDocsWiki` return an `execWiki` and a location label for any driver other than `fs`, add `checkWikiModeDriver` and call it from `OpenDocsWiki`, `WikiMode` and `PublishDocsPR`, and update `TestDocsConfig` Files: `docs_pr.go`, `go.mod`. verify: `go test . -run DocsConfig`; covers S3,S10,S12
- [x] 1.3 Add package `wiki/objstore` with `Bucket` and a `Store` that applies the path, media-type and SVG rules, the key layout, paged listing and the version rules over any `Bucket` Files: `wiki/objstore/objstore.go`, `wiki/objstore/mem.go`. verify: `go test ./wiki/objstore`; covers S4,S5,S6,S7,S9
- [x] 1.4 Add an in-memory `Bucket` and a conformance suite in `wiki/objstore` that every adapter test also runs Files: `wiki/objstore/objstoretest/conformance.go`, `wiki/objstore/objstore_test.go`. verify: `go test ./wiki/objstore`; covers S4,S5,S6,S7
- [x] 1.5 In `cli/docs.go` print the location label in `docs status` and `docs gen`, print `wiki: unavailable` when `ListPages` fails instead of returning, and add tests for a stub plugin and for `mode: pr` with a non-`fs` driver; verify: `go test ./cli -run Docs`; covers S10,S11

### Phase 2 S3 plugin accepted

- [x] 2.1 Add `cmd/qrtx-wiki-s3` with a `Bucket` over the AWS SDK v2 (single `PutObject`, `If-None-Match: *` on create, `If-Match` on update, paged `ListObjectsV2`), a handler that validates config and delegates to `kit.WikiHandler`, and the error mapping of Q7, served by `kit.Main` Files: `cmd/qrtx-wiki-s3/main.go`. verify: `go test ./cmd/qrtx-wiki-s3`; covers S4,S5,S7,S8,S9
- [x] 2.2 Add an `httptest` fake S3 and run the conformance suite against it Files: `cmd/qrtx-wiki-s3/main_test.go`. verify: `go test ./cmd/qrtx-wiki-s3`; covers S4,S5,S7,S9

### Phase 3 GCS plugin accepted

- [x] 3.1 Add `cmd/qrtx-wiki-gcs` with a `Bucket` over `cloud.google.com/go/storage` (`DoesNotExist` and `GenerationMatch` conditions, paged listing), config validation and error mapping Files: `cmd/qrtx-wiki-gcs/main.go`. verify: `go test ./cmd/qrtx-wiki-gcs`; covers S4,S5,S7,S8,S9
- [x] 3.2 Add an `httptest` fake of the GCS JSON API and run the conformance suite against it Files: `cmd/qrtx-wiki-gcs/main_test.go`. verify: `go test ./cmd/qrtx-wiki-gcs`; covers S4,S5,S7,S9
- [x] 3.3 Document the drivers in `docs/config.md` and `docs/wiki-protocol.md` (config keys, credentials, install line, stores known to honour conditional writes) and add the Unreleased entry to `CHANGELOG.md`; verify: manual: the entry names `qrtx-wiki-s3` and `qrtx-wiki-gcs`; covers S3

## Validate

- [x] V1.1 `go test . -run WikiExec` covers S1,S2,S3
- [x] V1.6 `go test . -run Plugin` covers S12
- [x] V1.7 `go test . -run DocsConfig` covers S10,S12
- [x] V1.2 `go test ./wiki/objstore` covers S4,S5,S6,S7,S9
- [x] V1.3 `go test ./cmd/qrtx-wiki-s3` covers S4,S5,S7,S8,S9
- [x] V1.4 `go test ./cmd/qrtx-wiki-gcs` covers S4,S5,S7,S8,S9
- [x] V1.5 `go test ./cli -run Docs` covers S10,S11

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `wiki-object-store`, planned before any code; the layout move and the download mechanism are named as deferred slugs, not smuggled in.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 3.3 and V1.7.
- C3 Rule 3: Validate lines are targeted → every Validate line is one package or a `-run` filter.

## Review

- R1 Q1,S1,D1 `execTracker` hardcodes kind `tracker` and asks for `capabilities` first → D9 splits `runPlugin`; task 1.0 added; S1 says no capabilities request.
- R2 Q1,S2 `TrackerCallError` wraps every error → Q1 and S2 now say the `*AdapterError` itself, with no tracker wording.
- R3 Q2,S3 `pluginPath` has no install line → Q2 and task 1.1 add it.
- R4 S12 `TestDocsConfig` expects `driver: s3` to be refused → S12, D10 and task 1.2 update that test.
- R5 Q8,S10,D7 `docs gen` writes through the store even in pr mode → D11 shares `checkWikiModeDriver`; Q8 and S10 cover `docs gen` and publish.
- R6 Q9,S11 `OpenDocsWiki` returns a path and `docs status` aborts on a list error → D12 returns a label; Q9, S11 and task 1.5 cover both.
- R7 D2,Q6 `kit.WikiHandler` ignores config → D2 names a wrapping handler; task 2.1 builds it.
- R8 `[]byte` over the envelope → not a conflict because both ends use base64 through `encoding/json`.
- R9 Q3,Q7,S9 a 409, a 404 on a conditional write and a 412 without the current version → Q3 and Q7 name the mappings and the post-failure read; S9 covers the vanished object.
- R10 Q5,S7 foreign keys under `pages/` → Q5 and S7 skip them.
- R11 D3 the ETag as version needs single-part uploads → D13 fixes `PutObject`; the ETag and generation stay opaque tokens.
- R12 K2,D1 process starts per publish → the risk now states one read and one write per item, a 30 second default and `docs.wiki.timeout`; I accept it as the tracker plugins do.
- R13 C1,C2,C3 → not a conflict because each names a check the plan meets.
- R14 DP `docs.wiki.config` is a new field → task 1.2 adds `Config map[string]any` with the client; older qrtx ignores an unknown key.
- R15 Q3,Q7,Q9 the critic found a mistyped bucket reported as a stale-version conflict, a prefix without a trailing slash naming a different wiki, a checksum warning on every S3 op, a negative or huge timeout accepted, and a markers hint on a plugin failure → plugins map a missing bucket to `unavailable` and treat a missing object as a conflict only on update, the prefix always ends in a slash, S3 response checksum validation is off, `docs.wiki.timeout` is bounded to 0 to 3600, and the markers hint is dropped for adapter errors; tests added.
