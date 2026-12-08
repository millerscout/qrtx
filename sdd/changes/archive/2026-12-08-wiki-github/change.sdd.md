```change
name: wiki-github
status: complete
packages: []
```

## Why

`qrtx docs` publishes the generated pages and SVG diagrams through the `wiki@v1` contract, to the `fs` engine or to a plugin (`qrtx-wiki-s3`, `qrtx-wiki-gcs`, `qrtx-wiki-http`). A repository's own GitHub Wiki had no provider, so a team that reads its docs there had to copy files by hand. This change adds `qrtx-wiki-github`, selected with `docs.wiki.driver: github`.

A GitHub Wiki has no REST API: it is a git repository, `<repo>.wiki.git`, that exists only after the first page is made in the web UI. The plugin therefore keeps a cached clone, commits each write and pushes fast-forward only. A rejected push is the compare-and-swap: it means someone else wrote first, which maps to `conflict`.

This is a record written after the fact. The code merged in millerscout/qrtx#176 without a plan; the record is filed so the change has a place in `sdd/changes/archive/` and its promises reach the package contract (constitution Rule 2, fallback).

## User request

{: id="user-request"}
Can we update qrtx to add GitHub Wiki as a provider as well? Check gaps and improvements, and check that the diagrams qrtx makes work on the wiki. Then use the wiki within qrtx: publish to the real qrtx wiki once its first page exists, re-run the diagram generation from current main, and delete the stale pages and orphaned assets.

## Acceptance

- With `docs.wiki.driver: github` and `repo: owner/name` in `.sdd.yaml`, `qrtx docs gen` and the publish at archive write the generated pages and SVGs to that repository's GitHub Wiki and read them back through the `qrtx-wiki-github` plugin, using the user's own git credentials; no token or password is read from `.sdd.yaml`.
- A write names the version it last read; it is refused when the file changed in between, and a create is refused when the file exists. Two publishers never overwrite each other silently.
- On github.com the published pages render: SVG diagrams through `![](assets/...)`, Mermaid blocks, and the links between generated pages.
- Hand-written wiki pages, `Home.md` and `_Sidebar.md` are never changed by a publish. A hand-written `.md` page with a valid path (such as `Home.md`) is listed as a page; a file that is not a valid wiki path (such as `_Sidebar.md`) is skipped.
- `driver: fs`, `s3`, `gcs` and `http` behave exactly as before.

## Requirements

- Q1 The plugin SHALL implement the `wiki@v1` ops get_page, put_page, list_pages, get_asset, put_asset and list_assets over a cached git clone of the wiki, and SHALL pass the shared `objstore` conformance suite.
- Q2 A write SHALL be a commit pushed fast-forward only, with the file's git blob id as its version; a create over an existing file or a write on a stale version SHALL fail with `conflict`, with no window where two writers both succeed.
- Q3 `list_pages` SHALL return only `.md` files outside `assets/` that pass `CleanPath`, and the plugin SHALL never change a page it was not asked to write; a valid hand-written page is listed, a file with an invalid path is not.
- Q4 The plugin SHALL validate its config before any git call: `repo` or `remote` is required, an unknown key is refused naming it, and a `remote` that starts with `-` or carries a password is refused.
- Q5 The plugin SHALL map failures to adapter codes: a wiki that does not exist yet is `unavailable` and says to create the first page in the web UI; a credential failure is `auth`; a rejected push on a changed file is `conflict`.
- Q6 Page links SHALL render on github.com: a link `generated/x.md#a` SHALL be stored as `x#a` and restored to the original when the page is read, so the core's unchanged-detection sees the text it wrote.
- Q7 Two publishers sharing one cached clone SHALL be serialized by a lock that a crashed holder cannot keep forever.
- Q8 The plugin SHALL receive `SSH_AUTH_SOCK` and `GIT_*` from the environment, and SHALL NOT receive tokens.
- Q9 `qrtx plugin install wiki-github` SHALL install it, and `qrtx docs status` and `docs gen` SHALL name the wiki as `github://owner/name`.

## Scenarios

- S1 (Q1) WHEN the conformance suite runs against an empty bare remote THEN every case passes, including 25 pages and paged listing.
- S2 (Q2) WHEN two clones read version V and one writes first THEN the writer holding the stale base V gets `conflict` at the push.
- S3 (Q2) WHEN a page is created with base version "" and the file exists THEN the plugin returns `conflict` naming the current version and the file is unchanged (the conformance case).
- S4 (Q3) WHEN the wiki holds a hand-written `Home.md` and the plugin publishes `generated/architecture.md` THEN `Home.md` is byte-identical afterwards and `list_pages` returns both pages; a file whose name fails `CleanPath`, such as `_Sidebar.md`, is not returned.
- S5 (Q3) WHEN a page path starts with `assets/` THEN the plugin refuses it and writes nothing.
- S6 (Q4) WHEN the config has no `repo` or `remote`, or has a key `token` or `dir`, or a `remote` that starts with `-` or carries a password THEN `ParseConfig` returns an `invalid` error that names the problem, so no git call is made.
- S7 (Q5) WHEN the remote does not exist THEN the error is `unavailable` and names the first-page step. The `auth` mapping in `classify` is not exercised by a test (see Non-goals).
- S8 (Q6) WHEN a page body links `generated/architecture.md#flow` THEN the file on the wiki holds `architecture#flow`, and `get_page` returns the original text.
- S9 (Q7) WHEN 4 writers write the same file at once with one base version THEN exactly one succeeds; WHEN the lock holder crashed and its deadline passed THEN the next writer takes the lock over.
- S10 (Q8) WHEN a wiki plugin is started THEN its environment holds `SSH_AUTH_SOCK` and `GIT_SSH_COMMAND` and holds no `GITHUB_TOKEN`.
- S11 (Q9) WHEN `qrtx plugin list` runs THEN `wiki-github` is in the catalog (8 rows); WHEN `pluginLocation` gets driver `github` and config `repo: owner/name` THEN it returns `github://owner/name`, the label `docs status` and `docs gen` print.

## Decisions

- D1 Shell out to `git` with `exec.CommandContext`, hooks disabled, `core.autocrlf=false` and `GIT_TERMINAL_PROMPT=0`. Rejected: a Go git library or the GitHub API, because a wiki has no REST API and the library adds a dependency for what `git` already does.
- D2 Implement `objstore.Bucket` and let `objstore.Store` keep the path, media-type, SVG and conflict rules, so the conformance suite runs unchanged. Rejected: a second `wiki.Store`, because the rules would be written twice.
- D3 The version is the git blob id, and the push is the compare-and-swap; on a rejected push the plugin re-reads the remote and retries up to 3 times if the file is unchanged. Rejected: a content hash or a lock file in the repository, because the push already refuses a stale writer.
- D4 One cached clone per remote under `QRTX_WIKI_GITHUB_CACHE` or the user cache dir, refreshed by fetch and reset with a 5 second freshness window. Rejected: a fresh clone per op, because a publish of N files would clone N times.
- D5 Default remote is SSH, `git@github.com:<repo>.wiki.git`; `remote` overrides it for HTTPS, GHES and tests. Rejected: HTTPS by default, because it needs a token the plugin must not read.
- D6 A lock directory with a holder-deadline file, taken over when the deadline has passed. Rejected: a plain lock file, because a crashed publisher would block every later one.
- D7 Rewrite page links with a reversible `linkStore` (`generated/x.md#a` to `x#a`), because GitHub flattens page URLs. Rejected: leaving `generated/` links, which break on the real wiki, and a `dir` prefix, which broke root-relative links and was removed.
- D8 A new `wikiGitEnv` in `pluginEnviron` lets `SSH_AUTH_SOCK` and `GIT_*` through for the wiki kind. Rejected: passing `GH_*` or `GITHUB_TOKEN`, because tokens are not passed to plugins.
- D9 Page names must be unique across folders, because GitHub finds a page by file name. Rejected: mapping `generated/x.md` to a prefixed flat name such as `generated-x.md`, because generated basenames are already unique per view and the rewrite would also have to change every link. Accepted as a limit.
- D10 One commit per written file, not one per publish. Rejected: squashing to one commit per publish for v1, because the plugin runs one process per op; a first publish of the qrtx docs is about 90 commits and 3 minutes.

## Risks

- The wiki repository does not exist until its first page is made → `unavailable` names the step (S7); the user creates one page once.
- GitHub flattens page URLs and may change how it renders wiki links or SVG → checked on the real qrtx wiki; the link rewrite is covered by a round-trip test (S8).
- One commit per file makes a first publish slow and noisy → documented in `docs/wiki-protocol.md`; squashing is deferred.
- The active git identity may be read-only → the plugin returns `auth`; the user pushes with an identity that can write.

Deploy: ship `qrtx` with the `wikiGitEnv` filter and the catalog entry first, then the plugin binary; an older `qrtx` never starts the plugin, and the plugin needs no older client.

Rollback: n/a (nothing persists except commits in the user's wiki repository, which stay readable; `git revert` removes the plugin and the catalog entry).

## Observed

Paths read, all present in the repository: `src/qrtx-wiki-github/main.go` (610 lines: `Config`, `ParseConfig`, `RemoteURL`, `Bucket`, `classify`, `lockExpired`, `linkStore` with `linkOut` and `linkIn`, `syncWithin` of 5 seconds, `maxRetries` of 3) and `src/qrtx-wiki-github/main_test.go`. `src/core/tracker_exec.go` has `wikiCloudEnv` and `wikiGitEnv`, and `pluginEnviron` allows a name when `wikiKind && (wikiCloudEnv(name) || wikiGitEnv(name))`. `src/core/plugin_install.go` lists `wiki-github` in the catalog beside `wiki-gcs`, `wiki-http` and `wiki-s3`; `src/core/cli/plugin_test.go` expects 8 rows. `src/core/docs_config.go` `pluginLocation` returns `driver://owner/name` when the config has `repo`. `src/core/wiki/objstore/objstoretest/conformance.go` has `Options{Pages, NoForeignKeys}` and `RunWith`; `Run` delegates to it. `docs/wiki-protocol.md` has a "GitHub Wiki plugin" section; `docs/plugins.md` and `CHANGELOG.md` mention it.

Checked on the real wiki, https://github.com/millerscout/qrtx/wiki: SVG through `![](assets/...)` and Mermaid blocks render, and 40 images load on the `architecture` page (all `naturalWidth` 1110). A page `generated/architecture.md` is served at `/wiki/architecture`, which is the flattening D7 handles. An earlier run that left `generated/` links broke them, which is why the rewrite exists.

Already merged: millerscout/qrtx#176. Every task below is therefore checked; its `verify:` line was run before the merge (conformance, `-race`, an end-to-end publish against a local bare repo, and a publish to the real wiki).

## Assumptions

- The user has a git identity with write access to the wiki, by ssh agent or a credential helper.
- The wiki's first page already exists.

## Non-goals

- Creating the wiki repository or its first page.
- A long-lived plugin process, squashing commits, or a generated index linked from `Home`.
- Pull requests for the wiki (`docs.wiki.mode: pr` stays `fs` only).
- Windows lock semantics beyond `os` and `exec`.
- A test of the `auth` mapping in `classify`, and of eight writers on distinct files.

## Deferred

- Squashing a publish into one commit; a long-lived plugin process.
- A test of `pluginLocation("github", {"repo":"owner/name"})` returning `github://owner/name`, tests for the `auth` mapping and for distinct-file concurrency, and correcting "never touched or listed" in `CHANGELOG.md` and `docs/wiki-protocol.md` to "never changed".

## Tasks

### Phase 1 Plugin and shared conformance accepted

- [x] 1.1 In `src/core/wiki/objstore/objstoretest/conformance.go` add `Options` and `RunWith`, and make `Run` call it; verify: `go test ./src/core/wiki/objstore/... -run Conformance`; covers S1
- [x] 1.2 Add `src/qrtx-wiki-github/main.go`: `Config` and `ParseConfig`, the git `Bucket` with lock, clone, fetch and push, and `Handler`; verify: `go test ./src/qrtx-wiki-github -run 'Conformance|ParseConfig|MissingRemote|BlobID'`; covers S1,S6,S7
- [x] 1.3 Make the push the compare-and-swap with up to 3 retries and add the stale-lock takeover; verify: `go test ./src/qrtx-wiki-github -run 'PushIsTheCompareAndSwap|ConcurrentWritersOneWins|StaleLockTakenOver'`; covers S2,S3,S9
- [x] 1.4 Keep hand-written pages out of reach and refuse `assets/` page paths; verify: `go test ./src/qrtx-wiki-github -run 'HandWrittenPageUntouched|PageUnderAssetsRefused|BinaryEnvelope'`; covers S4,S5

### Phase 2 Links, environment and catalog accepted

- [x] 2.1 Add `linkStore` with the reversible `generated/x.md#a` to `x#a` rewrite; verify: `go test ./src/qrtx-wiki-github -run GeneratedLinksRoundTrip`; covers S8
- [x] 2.2 Add `wikiGitEnv` in `src/core/tracker_exec.go`; verify: `go test ./src/core -run PluginEnvWiki`; covers S10
- [x] 2.3 Add `wiki-github` to the catalog in `src/core/plugin_install.go`, the help text in `src/core/cli/plugin.go` and `pluginLocation` in `src/core/docs_config.go`; verify: `go test ./src/core/cli -run PluginCommand`; covers S11
- [x] 2.4 Document it in `docs/wiki-protocol.md`, `docs/plugins.md` and `CHANGELOG.md`; verify: `qrtx change finish-apply --change wiki-github`; covers S11

## Validate

- [x] V1.1 `go test ./src/qrtx-wiki-github -run 'Conformance|PushIsTheCompareAndSwap|HandWrittenPageUntouched'`; covers S1,S2,S3,S4
- [x] V1.2 `go test ./src/qrtx-wiki-github -run 'ParseConfig|MissingRemote|PageUnderAssetsRefused'`; covers S5,S6,S7
- [x] V1.3 `go test ./src/qrtx-wiki-github -run 'GeneratedLinksRoundTrip|ConcurrentWritersOneWins|StaleLockTakenOver'`; covers S8,S9
- [x] V1.4 `go test ./src/core -run PluginEnvWikiGit`; covers S10
- [x] V1.5 `go test ./src/core/cli -run PluginCommandInstallListUpdate` (the catalog half; the `pluginLocation` half is Deferred); covers S11

## Constitution

- C1 Rule 1 sdd plans with sdd → this record is the plan, written after the code merged in #176; it passes `finish-propose` before archive.
- C2 Rule 2 plan, code and archive in one PR → the code already merged unarchived, so the plan and archive land in their own follow-up PR whose title says so (the rule's fallback).
- C3 Rule 3 Validate lines are targeted → every V line names a `-run` filter in one package.
- C4 Rule 6 leave no empty or useless folders → the scratch worktree for this change was removed with `git worktree remove` before this record was written.

## Review

- R1 A4,Q3,S4 `TestHandWrittenPageUntouched` seeds only `Home.md` and expects it listed, so "never listed" was false; `_Sidebar.md` is skipped only because a leading `_` fails `CleanPath` → changed A4, Q3 and S4 to "never changed", valid hand-written pages are listed, invalid paths are skipped. The `CHANGELOG.md` and `docs/wiki-protocol.md` sentence "never touched or listed" overstates this and is fixed with the archive (Deferred).
- R2 S9,V1.3 the tests run 4 writers on one file, not 8 on different files → rewrote S9 to the tested behaviour; distinct-file concurrency is a Non-goal.
- R3 S6,V1.2 `TestParseConfig` uses `--upload-pack=x` and a password remote, and checks the error text, not that no git call ran → reworded S6 to `ParseConfig` returning `invalid` naming the problem, and added the `dir` key it also refuses.
- R4 S11,V1.5 only the 8-row catalog check is tested; no test prints `github://owner/name` → kept S11, narrowed V1.5 to the catalog half, and put a `pluginLocation` test in Deferred.
- R5 S10,V1.4 the environment claim → not a conflict because `TestPluginEnvWikiGit` sets `SSH_AUTH_SOCK`, `GIT_SSH_COMMAND`, `GIT_ASKPASS` and `GITHUB_TOKEN`, and asserts the first three reach a wiki plugin, `GITHUB_TOKEN` does not, and a tracker plugin gets none of the `GIT_` variables.
- R6 S1,S2,S3,S5,S7,S8 the remaining scenarios → not a conflict because each matches its test; S3 and the version in the message are the conformance case; the `auth` half of S7 has no test and is a Non-goal.
- R7 omitempty-vs-presence (`src/core/plugin_install.go:438`) → not a conflict because that struct is `PluginInfo`, a row of `qrtx plugin list`, and is not marshalled in any wiki op; S2 and S3 read `wiki.Page.Version` directly.
- R8 `src/core/docs_wiki_exec.go:50` (`QRTX_WIKI_DEADLINE`) → not a conflict because it only names the deadline variable and passes the op, config and timeout; the environment filter is `pluginEnviron` (D8, S10), and D6's holder-deadline file is a separate lock concept.
