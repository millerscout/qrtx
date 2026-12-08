```change
name: wiki-github-tests
status: complete
packages: []
```

## Why

The `wiki-github` record (archived in #183) deferred three missing tests and one docs correction. The `auth` mapping in the GitHub wiki plugin, the `github://owner/name` label that `docs status` prints, and writers on distinct files have no test, and `CHANGELOG.md` and `docs/wiki-protocol.md` say hand-written pages are "never touched or listed", which is wrong for a valid page such as `Home.md`.

## User request

{: id="user-request"}
Do the follow-up PR for the deferred tests and docs fix of the wiki-github change.

## Acceptance

- A test shows git credential failures map to `auth`, a missing wiki repository maps to `unavailable` naming the first-page step, and any other git failure maps to `unavailable`.
- A test shows `pluginLocation` returns `github://owner/name` for a github config and keeps the bucket form for a bucket config.
- A test shows 8 writers on 8 different files all land on the remote.
- `CHANGELOG.md` and `docs/wiki-protocol.md` say hand-written pages are never changed, that a valid one such as `Home.md` is listed, and that `_Sidebar.md` and `_Footer.md` are skipped.

## Requirements

- Q1 `classify` SHALL return `auth` for a permission, publickey or credential failure, `unavailable` naming the first-page step for a missing wiki repository, and `unavailable` for any other failure.
- Q2 `pluginLocation` SHALL return `<driver>://<owner>/<name>` when the config has `repo`, and `<driver>://<bucket>/<prefix>` otherwise.
- Q3 Writers on different files at one time SHALL all succeed, and every file SHALL be on the remote afterwards.
- Q4 The docs SHALL describe what `list_pages` returns for hand-written pages as the code does.

## Scenarios

- S1 (Q1) WHEN git output says `Permission denied (publickey)`, `Authentication failed` or `could not read Username` THEN the error code is `auth`; WHEN it says `Repository not found` THEN the code is `unavailable` and the message names the first-page step; WHEN it says anything else THEN the code is `unavailable`.
- S2 (Q2) WHEN `pluginLocation` gets driver `github` and `repo: acme/shop` THEN it returns `github://acme/shop`; WHEN it gets `bucket: b` and `prefix: p` THEN it returns `s3://b/p/` for driver `s3`.
- S3 (Q3) WHEN 8 writers each create a different page at once THEN none returns an error and a fresh clone of the remote holds all 8 files.
- S4 (Q4) WHEN `CHANGELOG.md` and `docs/wiki-protocol.md` are read THEN neither says hand-written pages are "never touched or listed", and both say `Home.md` is listed and `_Sidebar.md` is skipped.

## Decisions

- D1 Test `classify` directly with table inputs. Rejected: a test that provokes a real auth failure, because it needs network and a credential setup.
- D2 Put `TestPluginLocation` in `src/core/docs_config_test.go` beside the config tests. Rejected: a new test file, because the function lives in `docs_config.go`.
- D3 Edit the existing `CHANGELOG.md` entry in place. Rejected: a new entry, because the wording was wrong from the start and the entry describes the same feature.

## Risks

- Eight concurrent pushes against one remote could make the new test slow or flaky → it uses a local bare remote, one clone and the existing lock, like `TestConcurrentWritersOneWins`; a failure is rerun quietly before it is waived.

Deploy: n/a (tests and docs only).

Rollback: n/a (tests and docs only; `git revert`).

## Observed

`src/qrtx-wiki-github/main.go` `classify` maps `permission denied`, `authentication failed`, `could not read username`, `invalid credentials`, `publickey` and `returned error: 403` to `auth`, maps `repository not found`, `does not appear to be a git repository` and `does not exist` to `unavailable` with the first-page text, and returns `unavailable` otherwise. `src/core/docs_config.go` `pluginLocation` returns `driver://repo` when the config has `repo`. `src/qrtx-wiki-github/main_test.go` has `TestConcurrentWritersOneWins` (4 writers, one file) and the helpers `bareRemote`, `newBucket` and `code`; no test calls `classify` or writes distinct files concurrently. No test calls `pluginLocation` (`grep -rn pluginLocation src --include=*_test.go` finds none). `docs/wiki-protocol.md` line 55 says `Home.md`, `_Sidebar.md` and `_Footer.md` "are never touched; only `.md` files are listed as pages", and the `CHANGELOG.md` GitHub Wiki entry says hand-written pages and `_Sidebar.md` "are never touched or listed". `TestHandWrittenPageUntouched` shows `Home.md` is listed; `CleanPath` rejects a leading `_`.

## Assumptions

- A leading `_` is not a valid path segment, so `_Sidebar.md` and `_Footer.md` stay skipped.

## Non-goals

- Changing plugin behaviour: `classify`, `pluginLocation` and listing stay as they are.

## Deferred

(none)

## Tasks

### Phase 1 Tests and docs wording accepted

- [x] 1.1 Add `TestClassify` to `src/qrtx-wiki-github/main_test.go`; verify: `go test ./src/qrtx-wiki-github -run TestClassify`; covers S1
- [x] 1.2 Add `TestWritersOnDistinctFiles` to `src/qrtx-wiki-github/main_test.go`; verify: `go test ./src/qrtx-wiki-github -run TestWritersOnDistinctFiles`; covers S3
- [x] 1.3 Add `TestPluginLocation` to `src/core/docs_config_test.go`; verify: `go test ./src/core -run TestPluginLocation`; covers S2
- [x] 1.4 Correct the wording in `docs/wiki-protocol.md` and `CHANGELOG.md`; verify: `grep -c "never touched or listed" CHANGELOG.md docs/wiki-protocol.md` prints 0 for both; covers S4

## Validate

- [x] V1.1 `go test ./src/qrtx-wiki-github -run 'TestClassify|TestWritersOnDistinctFiles'`; covers S1,S3
- [x] V1.2 `go test ./src/core -run TestPluginLocation`; covers S2
- [x] V1.3 `grep -c "never touched or listed" CHANGELOG.md docs/wiki-protocol.md` prints 0 for both; covers S4

## Constitution

- C1 Rule 1 sdd plans with sdd → this is the plan, passed through `finish-propose` before any edit.
- C2 Rule 2 plan, code and archive in one PR → plan, tests, docs and archive go on one branch and in one PR.
- C3 Rule 3 Validate lines are targeted → each V line names a `-run` filter or a `grep`, in one package.
- C4 Rule 4 Edit tool, no chained commands → edits use the Edit tool, and tests, commit and push run as separate commands.

## Review

- R1 S1,Q1 `classify` also maps `returned error: 403` and `invalid credentials` to `auth` → covered by adding both strings to the S1 table, not a conflict with Q1.
- R2 S4,Q4 `docs/wiki-protocol.md` already says `_Sidebar.md` and `_Footer.md` are never touched → the fix changes "touched" to "changed" and adds the listing rule; not a contradiction of the code.
