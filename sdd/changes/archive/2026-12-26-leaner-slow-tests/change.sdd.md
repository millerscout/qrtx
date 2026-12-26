```change
name: leaner-slow-tests
status: complete
packages: []
issues: ["kaneo:slpc2cl1f6i90qm7noluc35g"]
```

## Why

The user asked whether the slow tests have a purpose or only spend time on something another tool already tests. The audit found that every slow group guards qrtx behaviour, but some of them pay for work that adds nothing: a page test encodes real WebP and APNG images to look at a file name, thirteen setups build the same plugin again, and every test run leaves its built binaries in the temp folder (10 GB on this machine). This change removes that waste and keeps every behaviour tested.

## User request

{: id="user-request"}
"does all tests have purpose? or they spent time on something that a tool should be tested?" The user then asked for the audit of `src/core` and `src/core/cli` to be finished and for a cleanup to be planned: for example a fake encoder where animation tests only check page wiring, shared git and plugin-build fixtures, and `-short` skips for the release-script tests. No behaviour may lose its only test, and CI keeps running everything with `go test ./...`.

Tracker: `kaneo:slpc2cl1f6i90qm7noluc35g`

## Acceptance

- The audit answers the question for each slow group (table under Observed): guards qrtx behaviour, repeats another test, or only re-tests a tool.
- In a full serial run, `TestDocsAnimateConfigPublish` takes under 15s (36s today) and `TestDocsGenAnimationFormats`, `TestDocsGenHTMLAnimLink` and the new `TestAnimLimitPerFormat` together under 6s (14s today for the same checks), on this machine.
- After `go test` of `src/core` or `src/core/cli` ends with a pass or an ordinary test failure, no `qrtx-bin-*`, `qrtx-plugin-test-*` or `qrtx-telemetry-test-*` folder of that run is left in the temp folder; folders left by a killed or panicked run go at the next run a day later.
- `go test ./...` still runs every test, and each check that moves off real work is still made by a test named under Observed.

## Requirements

- Q1 The page-wiring checks SHALL run without a real WebP or APNG encoder, while each real encoder keeps a test that runs it through page generation.
- Q2 The size limit SHALL still be proven with real images, both for one format against another and for a queued publish.
- Q3 A test process SHALL build each plugin at most once and SHALL remove what it built when it ends.
- Q4 The tests of the release scripts SHALL be skipped with `-short` and SHALL run in `go test ./...`.
- Q5 Tests that share a prepared repository SHALL each get their own copy, so no test sees another's changes.

## Scenarios

- S1 (Q1) WHEN three formats are asked for and the encoders are the fakes THEN the page embeds the first format asked for that was written, the other formats are written beside it, and a failing encoder is named in a warning.
- S2 (Q1) WHEN `TestDocsGenGIFFlagsFormats` runs, also with `-short`, THEN real GIF, APNG and WebP files are written by `docs gen`.
- S3 (Q2) WHEN a limit equals the real WebP size of a flow THEN the WebP is kept at full size and the real GIF of the same flow is not.
- S4 (Q2) WHEN a queued publish holds a sequence diagram whose real GIF is over the default limit at every size THEN the output holds `demo__big.gif skipped:`, and a publish with `apng` in `docs.animate` writes an `.apng` file.
- S5 (Q3) WHEN a `cli` or `core` test run ends, with a pass or an ordinary test failure, THEN its temporary folders are gone; WHEN a run starts THEN `qrtx-bin-*`, `qrtx-plugin-test-*` and `qrtx-telemetry-test-*` folders that are over a day old are removed and newer ones are left alone.
- S6 (Q4) WHEN the release-script tests run with `-short` THEN all 23 top-level tests report a skip that names the command to run, and without `-short` all 23 run.
- S7 (Q5) WHEN one `TestSyncBase` or `TestSyncBaseConflict` case rebases, pushes or edits its copy, from the clone or from the seed, THEN the push goes to that copy's own origin and the template's `main` has not moved.

## Decisions

- D1 Swap only the WebP and APNG encoders, and only in `TestDocsGenAnimationFormats` (its page part) and `TestDocsGenHTMLAnimLink`. Rejected: a fake in every page test, because GIF encoding is cheap (0.3s of a 36s test) and the other page tests run real GIFs at little cost.
- D2 The size-limit part of `TestDocsGenAnimationFormats` becomes its own test with the real encoders. Rejected: a fake there, because it compares real sizes. It fails, instead of skipping as today, when the WebP is not smaller than the GIF, because a skip would leave the check with no test.
- D3 `TestDocsAnimateConfigPublish` proves the oversize publish with a 48 message GIF instead of a 64 message APNG, and its small animated publish adds `apng` to the list. Rejected: an exported hook that lets `package cli` swap encoders, because it adds production API for a gain the format change already gives (6.9s against 32.7s measured).
- D4 `login_test.go`, `setup_google_test.go`, `setup_keyless_test.go` and `setup_oidc_test.go` use the existing `pluginPath` helper. Rejected: a new shared fixture, because `buildBin` already builds once per process.
- D5 `buildBin` puts its folder inside the folder that `TestMain` of `cli` already makes and removes, and `TestMain` of `core` removes its plugin folder. Both also remove `qrtx-bin-*`, `qrtx-plugin-test-*` and `qrtx-telemetry-test-*` folders that are over a day old when they start (the last is the folder of `cli`, which now holds the binaries), as `testgit` does, because a panic, a timeout or a kill ends a run before its cleanup. Rejected: cleanup at the end only, because 10 GB came from many runs and some of them were stopped. Rejected: removing newer ones too, because a concurrent run may use them.
- D6 `syncFixture` builds its three repositories once per process, points the origin of both clones (`work` and `seed`) at the relative path `../origin.git` and copies the folder for each case. Rejected: the same for the docs PR and release repositories, because their setup is under 0.1s per test with the real git and most of their time is the code under test.
- D7 The release-script tests skip with `-short` through one check in `newRelRepo` and `cutRepo`, which all 23 use, and the same check at the top of `TestReleaseTagBadHeading`, whose helper calls sit only in its subtests. Rejected: moving them to their own package, because a skip does the same with far fewer moved lines.
- D8 The deliberate waits stay: the 28s wait of `TestTrackerKaneoMigrateFromPlanka` proves that a wait close to the 30s default works, the 6s one of `TestTrackerRelink` proves a wait past the plugin deadline, and the daemon tests need real leases to run out. Rejected: shorter waits, because each length is the claim. All of them already skip with `-short`.
- D9 No test is deleted. Rejected: deleting small tests, because 617 of the 926 `src/core` tests take under 0.05s each.

## Risks

- A fake encoder hides a real failure → S2 and the encoders' own tests (`TestEncodeWebP`, `TestEncodeWebPMatchesReference`, `TestEncodeAPNG`, `TestRenderFlowGIF`) keep the real ones covered.
- A release-script edit passes the local short run → CI runs the tests on every pull request, and CONTRIBUTING names the command to run when a script changes.
- The shared plugin folder holds more plugins than one test expects → the four files name kaneo only, and task 1.3 runs them with `-count=2`, so the second pass finds every plugin in the folder.

PRs: one for the change

Deploy: n/a (test code and one contributor page only; nothing persists)

Rollback: n/a (nothing persists; revert the commit)

## Observed

Measured on 2026-12-26 at `3c9baa2`, macOS, 10 CPUs, the tests using the real git. Full and serial: `src/core` 133s for 926 tests, `src/core/cli` 201s for 323 tests. `go run ./scripts/shorttest`: 70s wall, 144s and 174s of test time.

The audit's answer: no slow group only re-tests a tool. Two groups do a tool's work without checking anything about it (the first two rows), and the rest guard qrtx behaviour. The verdicts come from the tests' own scenario comments, their code and their times. Whether two tests cover the same lines was not measured for the whole suite, so the audit does not claim that no small test is redundant.

| Group | Time, full serial | Verdict |
| --- | --- | --- |
| Page tests of animated images (`src/core/docs_gen_test.go`, 17 tests, 19s) | `TestDocsGenAnimationFormats` 11.1s, `TestDocsGenHTMLAnimLink` 3.0s | Guards page wiring, but spends its time in real WebP and APNG encoders that have their own tests. Change (1.1) |
| Animated images from the command line (`src/core/cli/docs_animate_config_test.go`, `src/core/cli/docs_test.go`) | `TestDocsAnimateConfigPublish` 35.9s, `TestDocsAnimateConfigGen` 10.6s, `TestDocsGenGIFFlagsFormats` 5.2s, `TestDocsGenGIFFlags` 4.2s | Guards config, flags and publish. 77% of the first is APNG encoding. Change that one (1.2); keep the others as the real end-to-end runs |
| Kaneo plugin builds in setup and login tests | 13 `go build` runs, 0.3 to 0.5s each | The behaviour is real, the repeated build is waste. Change (1.3) |
| Release scripts (`src/core/release_cut_test.go`, `src/core/release_cut_fragments_test.go`, `src/core/release_tag_test.go`, 23 tests) | 8.3s | Guards qrtx's own scripts; matters only when they change. Skip with `-short` (1.5) |
| Base sync (`src/core/prsync_test.go`) | 5.3s | Guards rebase and merge rules; 12 uses build the same three repositories. Share them (1.4) |
| Self update (`src/core/self_update_test.go`, 20 tests) | 10.7s | Guards replace, staging and failure handling with a stub `go`. Keep |
| Migration, plugin protocol, scopes, docs PR, LLM runner | 3 to 5s each | Guards qrtx behaviour; the time is real plugin processes, timeouts and locks. Keep |
| Session hooks and handoff (`src/core/cli/rotation_test.go` 8.1s, `src/core/cli/handoff_test.go` 4.6s, `src/core/sync_test.go` 4.5s) | many small cases | Guards the text and timing of qrtx's own hook lines, claims and inbox; the time is git calls, which `fewer-git-lookups` cuts. Keep |
| Tracker mirror (`src/core/cli/tracker_mirror_test.go`) | 7.3s | Guards what qrtx writes to a tracker and how it recovers when the tracker is down. Keep |
| Plugin install (`src/core/plugin_install_test.go`) 3.9s, first-party plugin capabilities (`src/core/tracker_capsfirst_test.go`) 3.7s | stub `go`; four real plugin builds | Guards qrtx's install records and the environment it gives plugins; the second already skips with `-short`. Keep |
| Code index (`src/core/storedindex_test.go`) | 3.6s, `TestStoredIndexWALBounded` 2.3s | The closest to testing a tool: it watches the size of a SQLite log. It guards the limit and checkpoint that qrtx sets, and no other test does. Keep |
| `TestTrackerKaneoMigrateFromPlanka` 37.3s, `TestTrackerRelink` 8.4s, `TestProviderBinaries` 12.4s, `TestDaemonExitRace` 6.5s, `TestDaemonLifecycle` 5.2s | CI only | Guards qrtx behaviour; mostly deliberate waits (D8). Keep |

Where each check that moves is still made with real work:

| Check | Real test that keeps it |
| --- | --- |
| WebP and APNG files come out of `docs gen` | `TestDocsGenGIFFlagsFormats` |
| The bytes of a WebP and an APNG are right and repeatable | `TestEncodeWebP`, `TestEncodeWebPMatchesReference`, `TestEncodeAPNG` |
| A limit one format fits and another does not | the new real-encoder test split from `TestDocsGenAnimationFormats` |
| A publish names an image over the limit | `TestDocsAnimateConfigPublish`, with a GIF |
| `apng` is accepted in `docs.animate` (`src/core/docs_config.go`) | `TestDocsAnimateConfigPublish`, its small animated publish |

Other facts:

- `src/core/docs_gif.go` `animEncoders` maps a format to its encoder and is already swapped in `TestDocsGenAnimationFormats`; it is not exported.
- A sequence with 48 messages gives a 708 KB GIF at the smallest size in 6.9s; 40 messages fit the 512 KiB limit; 64 messages as APNG take 32.7s and are only 5% over it.
- `buildBin` in `src/core/cli/tracker_test.go` makes `qrtx-bin-*` and nothing removes it; `src/core/propose_score_test.go` does the same with `qrtx-plugin-test-*`. This machine held 271 and 785 of them, the first 10 GB.
- `googleSetupEnv` in `src/core/cli/setup_google_test.go` must build before it moves HOME, because go keeps its caches there.
- `.github/workflows/ci.yml` runs `go test ./...` with no `-short`, in a job that runs on pull requests only; `CONTRIBUTING.md` says "on every push".
- `CONTRIBUTING.md` names `-run 'ReleaseCut|ReleaseTag'` for the release scripts, which misses `TestReleaseHandDatedWithFragments`.
- `TestSyncBaseConflict` in `src/core/prsync_test.go` pulls and pushes from `seed`, not only from the clone.

## Assumptions

- The gain in the short suite is small in wall time (about 28s of 318s of test time, some 5s of the 70s), because it already runs in parallel. The full run gains an estimated 40 to 45s of 333s serial on this machine; CI was not measured.
- The other planned change, `fewer-git-lookups`, is not needed for these numbers.

## Non-goals

- Changing production code.
- Removing a test or a deliberate wait (D8).
- Cleaning up after a panicked, timed-out or killed run at once; its folders go a day later (D5).

## Deferred

(None.)

## Tasks

- [x] 1.1 `src/core/docs_gen_test.go`: a helper swaps the WebP and APNG encoders for small fakes and restores them; the page part of `TestDocsGenAnimationFormats` and `TestDocsGenHTMLAnimLink` use it; the size part becomes `TestAnimLimitPerFormat` with the real encoders. covers S1,S3. verify: `go test ./src/core -run '^(TestDocsGenAnimationFormats|TestDocsGenHTMLAnimLink|TestAnimLimitPerFormat)$' -count=1 -v` prints three `--- PASS` lines, together under 6s
- [x] 1.2 `src/core/cli/docs_animate_config_test.go`: the oversize publish uses `gif` with 48 messages and expects `demo__big.gif skipped:`; the small animated publish lists `apng` too and checks that an `.apng` file is written. covers S2,S4. verify: `go test ./src/core/cli -run '^(TestDocsAnimateConfigPublish|TestDocsGenGIFFlagsFormats)$' -count=1 -v` passes, the first under 15s
- [x] 1.3 `src/core/cli/login_test.go`, `src/core/cli/setup_google_test.go`, `src/core/cli/setup_keyless_test.go`, `src/core/cli/setup_oidc_test.go`: `pluginPath(t, "qrtx-tracker-kaneo")` replaces the four own builds, before HOME moves. verify: `go test ./src/core/cli -run '^(TestProviderBinaries|TestTrackerLogin|TestSetup.*)$' -count=2` passes, and `grep -rn '"go", "build"' src/core/cli` finds only `tracker_test.go`
- [x] 1.4 `src/core/cli/main_test.go`, `src/core/cli/tracker_test.go`, `src/core/propose_score_test.go`: the folders for built plugins and for the plugin directory are removed by `TestMain` before it exits, also when a test failed, and day-old ones when it starts; the `src/core` folder becomes a package variable that a fixture can use. covers S5. verify: V1.4
- [x] 1.5 `src/core/prsync_test.go`: `syncFixture` copies a template made once per process inside the folder of 1.4, with `../origin.git` as the origin of `work` and `seed`; a case pushes from a copied `seed` and checks that the template's `main` has not moved. covers S7. verify: `go test ./src/core -run '^TestSyncBase' -count=1` passes, also with `-shuffle=on`
- [x] 1.6 `src/core/release_tag_test.go` and `src/core/release_cut_test.go`: `newRelRepo`, `cutRepo` and the top of `TestReleaseTagBadHeading` skip with `-short`, naming the command. covers S6. verify: `go test ./src/core -run '^TestRelease(Cut|Tag|Hand)' -count=1 -v -short` prints 23 top-level `--- SKIP` lines, and without `-short` 23 top-level `--- PASS` lines
- [x] 1.7 `CONTRIBUTING.md`: the local test loop adds the release-script tests to what `-short` skips, says to run them when a release script changes, and says that CI runs on every pull request; the release section uses `-run '^TestRelease(Cut|Tag|Hand)'`; `changelog.d/leaner-slow-tests.md`. verify: `scripts/changelog-collect.sh --check` exits 0

## Validate

- [x] V1.1 `go test ./src/core -run '^(TestDocsGenAnimationFormats|TestDocsGenHTMLAnimLink|TestAnimLimitPerFormat|TestEncode.*|TestSyncBase.*)$' -count=1` covers S1,S3,S7
- [x] V1.2 `go test ./src/core/cli -run '^(TestDocsAnimateConfigPublish|TestDocsGenGIFFlagsFormats|TestTrackerLogin|TestSetup.*)$' -count=1` covers S2,S4
- [x] V1.3 `go test ./src/core -run '^TestRelease(Cut|Tag|Hand)' -count=1` covers S6
- [x] V1.4 manual: with TMPDIR set to a new empty folder, run one passing and one deliberately failing test of each package that build or use plugins; no `qrtx-bin-*`, `qrtx-plugin-test-*` or `qrtx-telemetry-test-*` folder is left after any of the four runs, and a day-old one of each name put there before is gone while a new one stays covers S5
- [x] V1.5 manual: `go test -coverpkg=./src/core,./src/core/cli -coverprofile` of `src/core` and of `src/core/cli`, before and after, in the background: no production function covered before is uncovered after; and each row of the second table under Observed is checked by reading the assertion covers S1,S2,S3,S4
- [x] V1.6 manual: the two runs of task 1.6 print 23 skips and 23 passes covers S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use anchored `-run` filters; the wide runs are manual and run once.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → Edit and Write, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → V1.5.
- C6 Rule 6: Leave no empty or useless folders → Q3 and S5; the worktree is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → asked once, naming build, push and PR.

## Review

- R1 D6,Q5,S7 a push from the copied `seed` would land in the template → D6, S7 and task 1.5 cover both clones and check the template.
- R2 S6,D7 a parent whose subtests all skip reports PASS, so 22 skips → D7 and task 1.6 add the check at the top of `TestReleaseTagBadHeading`.
- R3 S6 V1.3 passes even with no skip added → V1.6.
- R4 D4 the filter of task 1.3 runs the test that builds all plugins last → `-count=2`.
- R5 S3,Q2,D2 the size test could skip itself and stay green → D2 makes it fail, and task 1.1 asks for three `--- PASS` lines.
- R6 S6 CI runs the tests on pull requests, not on every push → Risks, Observed and task 1.7 corrected.
- R7 D7,S6 the command in CONTRIBUTING misses one release test → task 1.7.
- R8 Q1 coverage of `cli` alone does not see `src/core` → V1.5 uses `-coverpkg` and a reading of the assertions.
- R9 D5,S5 a panic or timeout skips the cleanup in `TestMain` → D5, S5 and the Acceptance bullet narrowed, with day-old folders removed at start.
- R10 D6 the template needs the removed folder before it exists → cleanup is now task 1.4, before the template.
- R11 C3 the filter of V1.3 was not anchored → anchored.

## Gaps

- G1 Requirements no scenario said what happens to folders from stopped runs → applied: S5 and D5 (from R9).
- G2 Acceptance the wall-time gain of the short suite is small → none: stated under Assumptions, and the leak and the CI time are the larger gains.
- G3 Scope `TestDocsGenGIFFlags` draws the same GIFs three times (4.2s) → none: each run checks another state (new, unchanged, published), and it is a real end-to-end run.
- G4 Scope setups of the docs PR tests could share a template too → none: measured under 0.1s per test (D6).
