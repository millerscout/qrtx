```change
name: repo-layout-src
status: complete
packages: []
issues: ["file:sdd-lqpfnz"]
```

## Why

The repository root holds about 250 Go files of the core package beside `cli/`, `cmd/`, `providers/`, `tracker/`, `telemetry/`, `wiki/` and the docs, plans and scripts. Where a plugin's code lives (a `cmd/qrtx-wiki-s3` main, but `providers/github` for its provider and `wiki/objstore` for the object-store engine) is not predictable, and it is hard to see which code belongs to the qrtx binary and which to one plugin. The requester wants the project properly organised: the core under `src/core` and everything else under `src/qrtx-<name>`. This change does that as one mechanical move, with no behaviour change except the paths a user types to `go install` or import.

## User request

{: id="user-request"}
repo-layout-src: move the source under src/qrtx, src/qrtx-telemetry and so on, sequenced with the other sessions that are changing files at the same time.

`repo-layout-src`: move the source under `src/qrtx`, `src/qrtx-telemetry` and so on, sequenced with the other sessions that are changing files at the same time.

Deferred from qrtx change `wiki-object-store`.

Tracker: `file:sdd-lqpfnz`

Answer from the requester: "i would like to properly organize the project so qrtx/src/core and the rest qrtx/src/qrtx-<name>".

## Acceptance

- The root package and its tests live in `src/core`; the qrtx binary's `main` is `src/qrtx`; each plugin binary is `src/qrtx-<kind>-<name>` (for example `src/qrtx-wiki-s3`, `src/qrtx-tracker-github`) with its provider or engine code beside it; the telemetry package is `src/qrtx-telemetry`. `docs/`, `sdd/`, `scripts/`, `examples/`, `.github/` and the root files stay.
- It is still one Go module, `github.com/millerscout/qrtx`, with one `go.mod` at the root and no release tag change: `go build ./...`, `go vet ./...` and the test suites pass from the root with tests edited only for a moved or imported path, for the repository-root helper of D7, and for the plugin install tests of Q4 (named in the tasks), and the built binaries behave as before; `docs gen` output differs only in repository paths (task 2.5).
- `go install github.com/millerscout/qrtx/src/qrtx@latest` and `go install github.com/millerscout/qrtx/src/qrtx-wiki-s3@latest` install the binaries with the same names as today; every install line in the README, docs, CONTRIBUTING and the error hints names the new path.
- `qrtx plugin install` installs a plugin at a tag from before the move as well as after it, and CI and the nightly job build from the new paths.
- The move is one pull request, a commit of pure `git mv` renames and then a commit of edits, with history kept (git's rename detection follows a file through a squash merge as long as it is at least half unchanged), merged at a moment the requester picks; other sessions merge main afterwards and a `go build ./...` on main right after the merge finds any file still at an old path or old import.

## Requirements

- Q1 Every Go file of the core package, its tests, its `testdata` (except `testdata/telemetry`, which moves to `src/qrtx-telemetry/testdata`), `cli/` and the shared packages `tracker`, `wiki`, `skills`, `tasksmd` and the end-to-end tests SHALL move under `src/core` (the root package's files directly, the rest in subdirectories of the same names), and `cmd/qrtx/main.go` SHALL move to `src/qrtx/main.go`.
- Q2 Each plugin SHALL live in `src/qrtx-<kind>-<name>`: its `main.go` and test there, its provider package (`providers/<name>`) in `provider/` below it, and the plugin kit (`providers/kit`) in `src/qrtx-kit`; the telemetry package SHALL move to `src/qrtx-telemetry`, and the object-store engine and its conformance suite SHALL stay with the wiki contract under `src/core/wiki`.
- Q3 Every import path in Go code, every test that reads a fixture, golden or document by a relative path, and every script, workflow and document that names a moved directory SHALL be updated, and `go list ./...` SHALL show no package under the old paths.
- Q4 The path `go install` uses for each binary SHALL come from one function that the two hint functions and the install call all use, and `qrtx plugin install` SHALL try the new path and, only when its output contains `does not contain package`, the old `cmd/` path, each attempt with its own time limit, both attempts named in the final error.
- Q5 The moved packages' exported names, behaviour, golden files and the output of every command SHALL be byte-identical to before, apart from the paths in install hints.
- Q6 The move SHALL be a first commit of pure `git mv` renames and a second commit of the edits Q3 and Q4 need, `git diff -M --stat` on the first SHALL show every file as a rename (no delete and add pair) so `git log --follow` keeps history in a branch that is merged with a merge commit or rebased, and the plan's `Deploy:` line SHALL say how other sessions catch up; a squash merge (this repository's default) keeps history only by git's 50 percent rename rule, which a very small file such as a plugin `main.go` may miss, and that loss is accepted.

## Scenarios

- S1 (Q1,Q2) WHEN the move is applied THEN `go list ./...` lists packages only under `src/`, `scripts/telemetrybench` and `examples`, the root has no `.go` file, `src/core` has the files the root had, and `src/qrtx-wiki-s3` holds `main.go`, `main_test.go` and no provider package other than the engine it imports from `src/core/wiki/objstore`.
- S2 (Q3,Q5) WHEN `go build ./...`, `go vet ./...` and `go test ./... ` run from the root THEN they pass; `go vet -tags e2e ./...` and `CGO_ENABLED=0 go vet ./...` pass too; and a test file changed only for a relative path, an import path, a package path inside a string, the repository-root helper (D7) or the plugin install tests of S4 and S5.
- S3 (Q3,Q5) WHEN each fixture, golden and document the tests read by relative path (`testdata`, `testdata/telemetry`, `docs/schema` from `tracker_test.go` and from the kit's `wiki_test.go`, `examples/tic-tac-toe`, `scripts/release-cut.sh` and `scripts/release-tag.sh` from the release tests, the e2e harness's `../cmd` builds and the `cli/tracker_test.go` build, the skills directories embedded with `go:embed`) is read from its new location THEN the file content is unchanged and the test result is the same.
- S4 (Q4) WHEN `qrtx plugin install wiki-s3` runs for a tag after the move THEN the stub `go` is called with `.../src/qrtx-wiki-s3@<tag>`; WHEN that call reports the module does not contain the package THEN it is retried once with `.../cmd/qrtx-wiki-s3@<tag>`; WHEN both fail THEN the error names both lines and nothing is installed.
- S5 (Q3,Q4) WHEN the catalog test runs THEN `PluginCatalog` equals the `src/qrtx-tracker-*` and `src/qrtx-wiki-*` directories, and the README, `docs/providers.md`, `docs/wiki-protocol.md`, `docs/plugins.md`, `CONTRIBUTING.md` and the error hints name `src/qrtx-<name>` and no `cmd/` path.
- S6 (Q3) WHEN `.github/workflows/ci.yml`, `.github/workflows/nightly.yml`, `scripts/release-cut.sh` and `scripts/release-tag.sh` are read THEN no step names `./cmd/` or a path that no longer exists: `go run ./src/qrtx`, the `-fuzz` steps name `./src/core/`, `./src/core/tracker/` and `./src/qrtx-tracker-jira/provider/`, the e2e steps name `./src/core/e2e/`, and the nightly builds name `./src/qrtx` and `./src/qrtx-tracker-github`; and `CONTRIBUTING.md` names `./src/core/cli/` and `./src/core -run 'ReleaseCut|ReleaseTag'`.
- S7 (Q5) WHEN the built `qrtx` runs `change verify`, `plugin list` and `tracker list` on the repository THEN the output equals the output of the build before the move.
- S9 (Q3) WHEN `docs gen` runs on the moved repository THEN `archRole` and the entry-point detection in `docs_arch.go` give `src/qrtx` and `src/qrtx-*` the roles `cmd/` had, `src/core/...` the roles the root package and `cli/` had and `src/qrtx-<kind>-<name>/provider` the role `providers/` had, the workflow Sources in `docs_workflow.go` name the new paths, and the goldens under `testdata/docs` that name repository paths are updated with that and nothing else.
- S8 (Q6) WHEN `git log --follow` is run on `src/core/plugin_install.go` on the branch before it is merged THEN it shows the history from before the move, `git diff -M --stat` on the rename commit shows no delete and add pair, and the edit commit adds only the files the tasks list (`src/core/testroot`, `docs/plugins.md` edits and the like).

## Decisions

- D1 It stays one Go module with `go.mod` at the root and import paths `github.com/millerscout/qrtx/src/<dir>`. Rejected: a module per plugin, because it needs prefixed release tags (`src/qrtx-wiki-s3/vX.Y.Z`), a `go.work`, and changes to the release scripts and the plugin install, which the requester did not ask for; and the change would no longer be a pure move. A later slug can split modules.
- D2 The core package's import path changes to `github.com/millerscout/qrtx/src/core`, which breaks other programs that import `github.com/millerscout/qrtx`; the CHANGELOG entry says so and names the new path. Rejected: leaving a root-level package that re-exports the core, because it would keep about 250 files' exports under two names and defeat the point of the move.
- D3 The binaries keep their names and are installed from `src/<name>`. Rejected: keeping thin `cmd/` mains for the old install lines, because the plugin binaries' `main` packages cannot be imported and a forwarding `main` would be a second copy to maintain; the plugin install covers the old path for older tags (Q4).
- D4 The plugin install derives the package path from the plugin name in one function and falls back to the old `cmd/` path only when the output contains `does not contain package` (the wording Go gives for a tag that lacks the path); a network error or a timeout never triggers the retry, and each attempt has its own 15 minute limit. Rejected: a constant for the version of the move, because tags are cut by merge and the number is not known when the plan is written.
- D5 `telemetry` becomes `src/qrtx-telemetry` as a package only. Rejected: extracting it as a plugin binary now, because that is a code split (the receiver and the hooks call it in process) and `plugin-download` deferred it for the same reason; it stays a library package of this module.
- D6 `scripts/`, `examples/`, `docs/`, `sdd/` and `.github/` stay at the root. Rejected: moving `scripts/telemetrybench` under `src/qrtx-telemetry`, because it is benchmark tooling and embeds its own testdata, so moving it adds paths to fix and no clarity.
- D7 Tests keep their fixtures beside them (`src/core/testdata`, and `testdata/telemetry` moves to `src/qrtx-telemetry/testdata`) and reach the root-level `docs`, `examples` and `scripts` through one small package `src/core/testroot` whose `Dir(t)` walks up to `go.mod`, so the core, kit and telemetry tests and `review_snapshot_test.go` (which uses `filepath.Abs("../..")`) all use it instead of a `../..` count. Rejected: leaving `testdata` at the root, because a test would then read outside its own package; and a helper inside the core package, because `src/qrtx-kit` and `src/qrtx-telemetry` tests cannot import a test helper from the core's `_test` files.
- D8 The move is one pull request, applied at a moment the requester picks and merged quickly; git's rename detection carries other branches' edits to the moved files across the rename, so the sessions merge main afterwards and the real hazards are only new files at old paths and old import paths, which `go build ./...` on main after the merge reports. Rejected: waiting until no other session has open changes, because with several sessions working it never happens; and moving a package at a time, because every step would break the import paths of every package that was not moved yet and leave the build red between pull requests. Rejected: moving a package at a time, because every step would break the import paths of every package that was not moved yet and leave the build red between pull requests.

- D9 The requester answered "Allow one bulk rewrite" to a question in this session about one standalone `sed` or `perl` command for the import paths, run alone and its diff read before any test or commit; the command touches only `*.go` files outside every `testdata` directory and only the exact import-path prefixes (`github.com/millerscout/qrtx` followed by the old directory), never a bare `cmd/` or `providers/`; every other edit, including install hints in strings and documents, uses the Edit tool. Rejected: editing about 250 files by hand with the Edit tool, because it is hundreds of tool calls for a mechanical change that `go build` verifies completely.

## Risks

- Every open branch and every other session's working tree touches the files this moves → git carries their edits across the renames; the owners are told with `SendMessage` before the move is merged, merge main afterwards, and a `go build ./...` on main reports a file or import left at an old path (D8, `Deploy:`).
- Binaries and embedded skill text built before the move tell users to install `…/cmd/qrtx@latest`, which fails for tags after the move → the move's own release carries the new hints, `qrtx plugin install` handles older tags (S4), and the CHANGELOG entry names both paths.
- The fixture `testdata/fixtures/rank_bench/rows.jsonl` and the archived plans under `sdd/changes/archive/` cite old paths → they are history (the bench unpacks its base commit) and are left as they are.
- Programs that import the core package by its old path stop compiling → the CHANGELOG entry says so with the new path (D2); there is no old path to keep.
- A relative path in a test or a `go:embed` pattern is missed and a test reads nothing → S2 and S3 run the whole suite, and a missing fixture fails the test that reads it.
- The released history has tags with the old layout → `qrtx plugin install` tries both paths (S4), and `git log --follow` keeps history (S8).
- A Windows or Unix detach file or a build-tagged file is missed by the move → `go vet ./...` and a `GOOS=windows go vet ./...` run name both (task 1.5).

Deploy: the requester picks the moment; the owners of the live sessions are told first; then one pull request with the whole move, merged at once, after which every other session runs `git merge main` (git carries their edits across the renames), moves any file it created at an old path, and runs `go build ./...`. The module path does not change, only the package path in the install lines, and `qrtx plugin install` keeps installing plugins at older tags through the fallback (Q4). The open plans under `sdd/changes/` that cite moved paths are listed by task 2.6 and updated in the same pull request or named here when their owner must do it. Task 2.6 found three, all owned by other sessions and left alone here: `docs-c4-diagrams`, `docs-diagram-drilldown` and `docs-gen-flow-layout`; their owners update the cited paths after `git merge main`.

Rollback: `git revert` of the move commit restores the old layout; plugins installed from the new path stay valid because the binaries do not change.

## Observed

The root of the repository holds the core package: `go list ./...` lists `.`, `./cli`, `./cmd/qrtx`, `./cmd/qrtx-tracker-github`, `./cmd/qrtx-tracker-jira`, `./cmd/qrtx-tracker-kaneo`, `./cmd/qrtx-tracker-planka`, `./cmd/qrtx-wiki-gcs`, `./cmd/qrtx-wiki-http`, `./cmd/qrtx-wiki-s3`, `./e2e/fakeplugin`, `./providers/github`, `./providers/github/fakeapi`, `./providers/jira`, `./providers/kaneo`, `./providers/kit`, `./providers/kit/kittest`, `./providers/planka`, `./scripts/telemetrybench`, `./skills`, `./tasksmd`, `./telemetry`, `./tracker`, `./wiki`, `./wiki/fs`, `./wiki/objstore` and `./wiki/objstore/objstoretest`. `go.mod` declares `module github.com/millerscout/qrtx` with `go 1.24.0`. Files that name a moved path: `skills/skills.go` (`//go:embed sdd-*/SKILL.md`), `scripts/telemetrybench/task.go` (`//go:embed testdata/task`), `.github/workflows/ci.yml` (`go run ./cmd/qrtx change verify`, the `-fuzz` lines for `.`, `./tracker/` and `./providers/jira/`, `go test -tags e2e ./e2e/`), `.github/workflows/nightly.yml` (`go build -o "$bin/qrtx" ./cmd/qrtx`, `./cmd/qrtx-tracker-github`, `./e2e/`), `plugin_install.go` (`PluginModule + "/cmd/qrtx-" + short` in `manualInstall` and in `InstallPlugin`) and `plugin_install_test.go` (`TestPluginCatalogMatchesCmd` reads `cmd`). Tests read fixtures by relative path: `testdata/fixtures`, `testdata/docs`, `testdata/contracts`, `docs/schema/tracker/v1` (in `tracker_test.go`), `examples/tic-tac-toe` (in `example_test.go` and `constitution_test.go`), and `review_snapshot_test.go` uses `filepath.Abs("../..")`. The release scripts `scripts/release-cut.sh` and `scripts/release-tag.sh` cut a plain `vX.Y.Z` tag for the one module. The sessions listed by `qrtx sync status` include live work on `docs-gen-hand-specs` (`sdd-diagrams-106`), `wiki-llm-enrich` and `feat/constitution-agent-rules`, and `origin` has open branches such as `docs-gen-animated` and `stored-index-wal-bound`.

New names this plan adds, absent from the repository today: `src/core`, `src/qrtx`, `src/qrtx-kit`, `src/qrtx-telemetry`, `src/qrtx-tracker-github`, `src/qrtx-tracker-jira`, `src/qrtx-tracker-kaneo`, `src/qrtx-tracker-planka`, `src/qrtx-wiki-gcs`, `src/qrtx-wiki-http`, `src/qrtx-wiki-s3`, `provider`, `pluginPackage`, `testroot`, `Dir`, `src/core/testdata`, `src/qrtx-telemetry/testdata`, `testdata/telemetry`, `docs_arch.go`, `archRole`, `sourceRoots`, `docs_workflow.go`. Also read for this plan: `telemetry/telemetry_test.go` (reads `../testdata/telemetry`), `providers/kit/wiki_test.go` (reads `../../docs/schema`), `release_cut_test.go` and `release_tag_test.go` (read `scripts/`), the e2e harness and `cli/tracker_test.go` (build `../cmd` binaries), and `docs_arch.go` and `docs_workflow.go`, which key roles and Sources on `cmd/`, `providers/` and `wiki` prefixes.

## Assumptions

- No program other than the qrtx binaries imports the core package from this repository's module path in a way the project must keep (Rule 1 says other projects `go get` qrtx for a flag or fixture; they pick up the new path with the release).
- The module path and `go.mod` stay as they are, so tags, the proxy and the release workflow need no change.

## Non-goals

- Splitting the plugins or telemetry into their own Go modules or release tags.
- Extracting telemetry as a plugin binary.
- Keeping the old import path or the old `cmd/` install lines working for the newest tag.
- Renaming packages, changing any exported name, or changing any behaviour.
- Moving `docs/`, `sdd/`, `scripts/`, `examples/` or `.github/`.

## Deferred

- Per-plugin Go modules with prefixed tags and a `go.work`.
- Extracting telemetry as a plugin.

## Tasks

### Phase 1 Move the source accepted

- [x] 1.1 With `git mv`, move the root `.go` files, `testdata`, `cli`, `tracker`, `wiki`, `skills`, `tasksmd` and `e2e` under `src/core`, `cmd/qrtx/main.go` to `src/qrtx/main.go`, `telemetry` to `src/qrtx-telemetry`, `providers/kit` to `src/qrtx-kit`, each `cmd/qrtx-<kind>-<name>` to `src/qrtx-<kind>-<name>`, and each `providers/<name>` to `src/qrtx-tracker-<name>/provider`; commit this as the first commit, with nothing else in it; verify: `git diff -M --stat HEAD~1` shows only renames (no file listed as deleted or added) and `git ls-files '*.go' | grep -v '^src/\|^scripts/\|^examples/'` prints nothing; covers S1,S8
- [x] 1.2 Rewrite every import path to `github.com/millerscout/qrtx/src/<dir>` in the moved `*.go` files outside `testdata` and in `scripts/telemetrybench` with the one bulk command of D9, run alone, then read its diff, and fix doc comments that name old paths with the Edit tool; verify: `go build ./...` and `go vet ./...`; covers S1,S2
- [x] 1.3 Add the package `src/core/testroot` with `Dir(t)` (walks up to `go.mod`) and use it in the tests that read `docs/schema`, `examples/tic-tac-toe`, `scripts/` or `filepath.Abs("../..")`: `tracker_test.go`, `example_test.go`, `constitution_test.go`, `review_snapshot_test.go`, `release_cut_test.go`, `release_tag_test.go`, the kit's `wiki_test.go`, the e2e `harness_test.go` and `cli/tracker_test.go`; move `testdata/telemetry` beside the telemetry tests (`telemetry_test.go`); verify: `go test ./src/core -run 'Tracker|Example|Constitution|Review|ReleaseCut|ReleaseTag'` and `go test ./src/qrtx-telemetry ./src/qrtx-kit`; covers S2,S3
- [x] 1.4 Run the whole suite and fix any other relative path a test reads; verify: `go test ./... ` in the background with the result read when it finishes; covers S2,S3,S7
- [x] 1.5 Run `GOOS=windows go vet ./...`, `GOOS=linux go vet ./...`, `go vet -tags e2e ./...` and `CGO_ENABLED=0 go vet ./...` so build-tagged files (`detach_unix.go`, `detach_windows.go`, `lock_unix.go`, `lock_windows.go`, `codeindex_treesitter.go`, `codeindex_notreesitter.go` and the e2e files) are checked; verify: the four commands exit 0; covers S1,S2

### Phase 2 Install paths, CI and docs accepted

- [x] 2.1 In `src/core/plugin_install.go` add `pluginPackage(short string, old bool)` returning the new (or old `cmd/`) package path, use it in `manualInstall`, in the other hint function and in `InstallPlugin`, and retry with the old path only when the first call's output contains `does not contain package`, each attempt with its own limit and the final error naming both; change `TestPluginCatalogMatchesCmd` to read `src` and keep only `qrtx-tracker-*` and `qrtx-wiki-*`, and add a stub `go` mode that prints `does not contain package` for the new path and installs for the old one, plus a network-failure case that must not retry; verify: `go test ./src/core -run 'PluginInstall|PluginCatalog'`; covers S4,S5
- [x] 2.2 Update `.github/workflows/ci.yml` (`go run ./src/qrtx`, the `-fuzz` package paths, `./src/core/e2e/`) and `.github/workflows/nightly.yml` (the `go build` paths and `./src/core/e2e/`), and check `scripts/release-cut.sh` and `scripts/release-tag.sh` for paths; verify: `grep -rn 'cmd/' .github scripts` prints no moved path; covers S6
- [x] 2.3 Update every install line and path in `README.md`, `CONTRIBUTING.md`, `docs/providers.md`, `docs/wiki-protocol.md`, `docs/plugins.md` the `go install` hint in `src/core/cli/cli.go` (`skills install --global`), the install text in the embedded `src/core/skills/sdd-propose/SKILL.md`, `sdd-apply/SKILL.md` and `sdd-archive/SKILL.md`, and the `providers/kit` mention in the package comment of `doc.go`, and add the Unreleased entry to `CHANGELOG.md` saying the import path changed; verify: `grep -rn 'cmd/qrtx' README.md CONTRIBUTING.md docs CHANGELOG.md` shows only the old path in the CHANGELOG note; covers S5
- [x] 2.4 Build `qrtx` from `src/qrtx` and compare `change verify`, `plugin list` and `tracker list` output on the repository with the output of the binary built before the move; verify: manual: the outputs are identical; covers S7
- [x] 2.5 In `docs_arch.go` update `archRole` and the entry-point detection (and check `sourceRoots` in `propose_score.go`, which already lists `src`) for `src/qrtx`, `src/qrtx-*`, `src/core/...` and `provider/`, update the Sources in `docs_workflow.go`, and refresh the goldens in `testdata/docs` that name repository paths; verify: `go test ./src/core -run 'DocsGen|DocsRender|DocsWorkflow'`; covers S9
- [x] 2.6 List the open plans under `sdd/changes/` (not the archive) whose manifests name moved paths, update them in this pull request or name them in `Deploy:`; verify: `grep -rln 'cmd/qrtx\|providers/' sdd/changes --include=change.sdd.md --exclude-dir=archive`; covers S8

## Validate

- [x] V1.1 `go build ./...` covers S1,S2
- [x] V1.2 `go test ./src/core -run 'PluginInstall|PluginCatalog'` covers S4,S5
- [x] V1.3 `go test ./src/core -run 'Tracker|Example|Constitution|Review'` covers S2,S3
- [x] V1.4 `go vet ./...` covers S1,S2
- [x] V1.5 `git log --follow --oneline -1 -- src/core/plugin_install.go` covers S8
- [x] V1.6 `go test ./src/core -run 'DocsGen|DocsRender|DocsWorkflow'` covers S9
- [x] V1.7 `go test ./src/qrtx-telemetry ./src/qrtx-kit` covers S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `repo-layout-src`, planned before any file moves.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same pull request as the move, after task 2.4.
- C3 Rule 3: Validate lines are targeted → V1.2 and V1.3 use `-run` filters; the whole-suite run in task 1.4 is a task, not a Validate line, because a move must prove every package builds and passes.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → D9 records the requester's allowance of one bulk import rewrite, run alone and never chained with a test, commit or push; every other change in tasks 1.3 to 2.3 uses the Edit tool.
- C5 Rule 5: Long test runs go in the background → task 1.4 runs the whole suite in the background.

## Review

- R1 Q2,Q3,D7,S3 the telemetry and kit tests read fixtures and docs by `../` paths that break → D7 moves `testdata/telemetry` beside its tests and adds the importable `src/core/testroot`; task 1.3 and S3 name them and V1.7 runs them.
- R2 D7,S3 the release tests read `scripts/`, which D7 and S3 omitted → D7, S3 and task 1.3 now name `release_cut_test.go` and `release_tag_test.go`, and `review_snapshot_test.go` uses the helper.
- R3 A2,S2,S4,S5 acceptance said no test changed but S4, S5 and D7 edit tests → A2 and S2 now allow path edits, the D7 helper and the named plugin install tests.
- R4 S7,Q5 `docs gen` keys roles, entries and Sources on old directory prefixes → S7 compares only `change verify`, `plugin list` and `tracker list`; S9 and task 2.5 update `archRole`, the entry check, the workflow Sources and the goldens, and name `sourceRoots`.
- R5 S1,S2 `go vet ./...` skips the `e2e` tag and the no-cgo build → S2 and task 1.5 add `go vet -tags e2e` and `CGO_ENABLED=0`, and task 1.3 and S3 name the e2e harness and `cli/tracker_test.go`.
- R6 S6 the CI list was incomplete → S6 names every step of `ci.yml`, `nightly.yml` and the two `CONTRIBUTING.md` lines.
- R7 D9 a bulk rewrite would hit testdata, embedded skills, CHANGELOG and sample strings → D9 limits the command to `*.go` outside `testdata` and to exact import prefixes, and task 1.2 says so.
- R8 Q6,S8 rename similarity of tiny plugin mains may fall under 90 percent → Q6 and S8 use a pure-rename first commit and test that git shows no delete and add pair; task 1.1 commits it alone.
- R9 Deploy and D1 the Deploy line said the module path changes → Deploy now says only the package path changes and the fallback keeps older tags installing.
- R10 Q4,D4,S4 the fallback needs an exact trigger and a new stub mode → D4 and Q4 name `does not contain package`, no retry on network errors, a limit per attempt, and task 2.1 adds the stub mode and the no-retry case.
- R11 Q2,A1 a `provider/` directory holding package `github` and unaliased imports → not a conflict because Go uses the package clause; no alias is required.
- R12 Q2,wiki/objstore,kit placements → not a conflict because `go list` shows no import cycle between `src/qrtx-kit`, `src/core/{tracker,wiki,cli}` and `src/qrtx-telemetry`, and the s3 and gcs plugins may import `src/core/wiki/objstore`.
- R13 Q1,S1 Q1 did not list `testdata` → Q1 now lists it, with `testdata/telemetry` going to the telemetry package.
- R14 [XDG_CONFIG_HOME] `providers/kit/credentials.go` → not a conflict because the file moves unchanged and the credentials location is independent of the package path.
- R15 [XDG_CONFIG_HOME] `telemetry/store.go` → not a conflict because the store directory is under the user config directory, not tied to the source path.
- R16 [XDG_CONFIG_HOME] `tracker_identity.go` → not a conflict because the identity path is not tied to a source path.
- R17 C3,C4 the Validate lines need the new paths and the D9 allowance needs the requester's own words → every V line names `./src/...` with a `-run` filter or a package, and D9 quotes the requester's answer given in this session.
- R19 Q6,S8 squash merges collapse the two commits → Q6, S8 and Acceptance now say history follows through git's rename detection, check it on the branch, and accept the loss for tiny files.
- R20 A3,2.3 install hints in `cli/cli.go`, the embedded skills and `doc.go` were missing → task 2.3 names them, and the tracker_exec.go mention was dropped because it has no such hint.
- R21 D8,Deploy waiting for no open branch never ends → D8 and Deploy now use rename detection plus a post-merge `go build ./...`.
- R22 Risks old binaries print the old install path → the new risk line names it and the fallback.
- R23 Non-goals `testdata/fixtures/rank_bench/rows.jsonl` cites old paths → left as history, in Risks.
- R18 Deploy other open plans cite moved paths → task 2.6 lists them and Deploy says they are updated in the pull request or left to their owners.
