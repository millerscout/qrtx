```change
name: wiki-evidence-links
status: complete
packages: []
issues: ["kaneo:focpm8o56lgi8wbkhi65vplr"]
```

## Why

`qrtx evidence` (change `test-evidence`) now commits each scenario's result as a small file beside its change, and `qrtx evidence list --json` reads it. Nothing shows that result where people look: the exported `features/<slug>.feature` and the wiki page `generated/bdd-<slug>.md` list the same scenarios with no sign of whether their check passed. A reader cannot go from a scenario to its result without running a second command. This change shows the result in both places. It stays small: the result and whether the scenario text changed since, with no images, because the requester chose results only.

## User request

{: id="user-request"}
wiki-evidence-links: join evidence list --json to features/<slug>.feature and the wiki

Deferred from test-evidence (PR #206). Read qrtx.evidence.list v1 (keys <slug>/S<n>) and link each scenario's result, stale flag and screenshots from the exported feature file and the wiki.

Tracker: `kaneo:focpm8o56lgi8wbkhi65vplr` (http://localhost:5173/dashboard/workspace/cCwA2zUnh7xwkbq38mY7aX854quHWXse/project/ntirw5678bfjp7za5rq4577o/task/focpm8o56lgi8wbkhi65vplr)

Answer given for scope: feature tags and the wiki page, results only. Screenshots are not copied into the wiki in this change.

## Acceptance

- After `qrtx evidence record` for a scenario and `qrtx docs features`, that scenario in `features/<slug>.feature` carries a tag for its result (`@evidence-pass` or `@evidence-fail`), and `@evidence-stale` when its text changed since the recording.
- After `qrtx docs gen`, the wiki page `generated/bdd-<slug>.md` shows an `Evidence:` line under each scenario with the same result, and says `stale` when it is.
- A scenario with no evidence keeps exactly the tags it had before, so a `.feature` file exported before this change is still current under `docs features --check`.
- A broken evidence file is named in the output and in the file or page; it never stops an export or a generation.
- Reading evidence changes nothing under `sdd/changes/`.

## Requirements

- Q1 The feature export SHALL tag each scenario that has evidence with its result, and with `@evidence-stale` when the scenario text changed since the recording.
- Q2 The wiki scenario page SHALL show each scenario's evidence result and stale flag under its heading.
- Q3 The export and the page SHALL read the evidence only, and SHALL carry on when one evidence file is unreadable, saying so.
- Q4 The output of a change with no evidence, and every wiki page other than a scenario page, SHALL stay as it is today.

## Scenarios

- S1 (Q1) WHEN a scenario's evidence file records pass and the scenario text is unchanged THEN its tags in `features/<slug>.feature` are `@S<n>`, its `@Q<n>` tags and `@evidence-pass`, and no `@evidence-stale`
- S2 (Q1) WHEN a scenario's evidence file records fail THEN its tags include `@evidence-fail` and not `@evidence-pass`
- S3 (Q1) WHEN the scenario's WHEN or THEN text was edited after the recording THEN its tags include the recorded result and `@evidence-stale`
- S4 (Q4) WHEN a scenario has no evidence file THEN its tags are exactly `@S<n>` and its `@Q<n>` tags, so a feature file exported before this change reads as current under `docs features --check`
- S5 (Q3) WHEN one scenario's evidence file is unreadable THEN the export still writes the file, that scenario carries `@evidence-unreadable`, the output names it, and the other scenarios keep their own tags
- S6 (Q1) WHEN evidence is recorded after a feature file was exported THEN `docs features --check` fails with "differs from the scenarios", running `docs features` brings it current, and a second run prints "unchanged"
- S7 (Q2) WHEN `docs gen` draws the scenario page of a change THEN each scenario's section has an `Evidence:` line with pass, fail or none, followed by `stale` when its text changed since, in the wiki markdown and in the HTML page
- S8 (Q2) WHEN a scenario has screenshots THEN its `Evidence:` line gives their count and the page and the assets hold no image of them
- S9 (Q3) WHEN one scenario's evidence file is unreadable THEN its `Evidence:` line says unreadable and `docs gen` still succeeds for the rest
- S10 (Q4) WHEN a change has no `evidence/` folder THEN `docs features` and `docs gen` succeed for it with no error and no warning about evidence
- S11 (Q1) WHEN the change is archived and named with `--change` THEN both commands read its evidence from the archived folder
- S12 (Q3) WHEN either command runs THEN no file under `sdd/changes/` is created, changed or removed
- S13 (Q4) WHEN `docs gen` draws the architecture and workflow pages THEN their text is the same as before this change
- S14 (Q3) WHEN a change has a name the evidence reader refuses (for example capital letters or an underscore, which the export and `docs gen` accept) THEN both commands still succeed, the export gives its scenarios no evidence tags, the page shows `Evidence: none`, and each command names the change and the reason once

## Decisions

- D1 A scenario with no evidence gets no tag, and a scenario with evidence gets `@evidence-pass` or `@evidence-fail` plus `@evidence-stale` when it is. Rejected: always writing `@evidence-none` because it would make every committed feature file stale under `docs features --check` the day this ships, with nothing recorded.
- D2 `@evidence-unreadable` is a fourth tag rather than hiding the problem as none. Rejected: treating an unreadable file as none because a broken file would look the same as a scenario never run.
- D3 The wiki page always shows an `Evidence:` line, with `none` when nothing is recorded. Rejected: leaving the line out for none because a generated page is rewritten on every run and a reader of the page wants to see that nothing was recorded; the line is not part of a diff-checked file.
- D4 The line is carried by a new `Evidence` field on the page section, not by `Note`. Rejected: reusing `Note` because the wiki markdown does not print it, and the architecture page already prints its finder note by hand, so printing it for every page would change that page (S13). The field is kept out of the JSON that goes to the language-model command so evidence cannot change what it writes.
- D5 Both commands read through the existing `ListEvidence`, the reader behind `evidence list`. Rejected: a second reader for the page because the list, the tags and the page could then disagree about the same file.
- D6 The tag and the line carry the result and the stale flag only, with no command, base commit or time. Rejected: printing the command because it can be long, is already in the evidence file, and a time would break the byte-identical rerun.
- D8 An error from `ListEvidence` (a name it refuses, a read failure) never fails the export or the generation: the change is treated as having no evidence and the command names the change and the reason once. Rejected: passing the error up because `ListEvidence` checks the slug with `ValidChangeSlug`, which is stricter than the export and `docs gen`, so a change they handle today would start to fail (S14). This is separate from an unreadable single file (D2), which `ListEvidence` reports per scenario.
- D7 Recording evidence makes an exported feature file differ, so `docs features --check` fails until it is run again. Rejected: leaving it unchecked because the tag would then drift silently; the check is the guard, and the docs say to export after recording.

## Risks

- A project that runs `docs features --check` in CI sees it fail after a plain `qrtx evidence record` → D7: the docs and the changelog say to run `docs features` after recording; a scenario with no evidence is unaffected (S4).
- A duplicate scenario id appears twice on the page but once in the evidence list → both sections show the result and stale flag of the first occurrence, because the evidence file belongs to the id and its hash is taken from the first scenario with it; the export already writes only the first.
- The line wording on the page is read by people and by the language-model command is not → D4 keeps it out of that command's input.

Deploy: n/a (nothing persists beyond files the commands regenerate; no process depends on another).
Rollback: n/a (revert the change and run `qrtx docs features` and `qrtx docs gen` again; the evidence files are never written by this change).

## Observed

- `src/core/docs_features.go:22` `BuildFeature` builds the tags `@S<n>` and one `@Q<n>` per requirement in the loop at lines 42-50 and nothing else; there is no `features/` folder in this repository and no workflow runs `docs features` (`git grep -n 'docs features' .github` finds nothing), so no committed file moves when the tags change.
- `src/core/evidence.go:524` `ListEvidence(repoRoot, slug)` returns one `EvidenceStatus` per distinct scenario id with `Result` (pass, fail or none), `Stale`, `Attachments` and `Unreadable`, finds an archived change through `findChangeDir`, and only reads files.
- `src/core/docs_bdd.go:152` `bddViewOf` builds one `DocSpec` per scenario with the id `bdd_<slug>_<sid lower>` and the title `S<n> (Q<n>)`; a duplicate scenario id makes a second spec.
- `src/core/docs_md.go:10` `RenderSpecMarkdown` prints the title, the node table and the flows; it never prints `DocSpec.Note`. `Note` is printed only by `src/core/docs_html.go:364`, and `src/core/docs_gen.go` writes the architecture finder line by hand above that page.
- `src/core/docs_gen.go:125` loops the slugs given to `GenerateDocsWith` and calls `BuildBDDView` for each; `src/core/cli/docs.go:286` fills the slugs from `ListChanges` (active changes) when none is named, and `docs features` does the same at line 521. `--change` with an archived name reaches the archive through `readChangeText`.
- Neither the tests nor the golden for the feature file (`TestFeatureBuildGolden` in `src/core/docs_features_test.go`) write an evidence folder, so they pin S4.

## Assumptions

- The result tags are `@evidence-pass`, `@evidence-fail`, `@evidence-stale` and `@evidence-unreadable`; the user chose results only and did not name tags.
- Screenshots are counted on the wiki page but not copied there, as the user chose.
- An archived change is read when named, as `evidence list` already does; the default run still covers active changes only.
- `docs preview` builds its pages through `GenerateDocsWith`, so it shows the `Evidence:` line too; it writes nothing.

## Non-goals

- Copying screenshots into the wiki or the feature file.
- Writing `@sdd:`, `@req:`, `@issue:` or `@project:` tags (still planned, unrelated).
- A new command, flag or file format; only the existing two commands change.
- Exporting archived changes by default.

## Deferred

- `wiki-evidence-screenshots` owns showing the screenshots on the wiki page, which needs the wiki store's asset write and a size decision for committed images.

## Tasks

### Phase feature tags
{: id="phase-01" status="accepted" file="phases/01-feature-tags.md"}

### Phase wiki page line
{: id="phase-02" status="accepted" file="phases/02-wiki-line.md"}

### Phase docs and changelog
{: id="phase-03" status="accepted" file="phases/03-docs.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestFeatureEvidenceTags|TestFeatureEvidenceBadName|TestFeatureBuildGolden' -count=1` covers S1,S2,S3,S4,S5,S11,S12,S14
- [x] V1.2 `go test ./src/core ./src/core/cli -run 'TestFeatureEvidenceCheck|TestDocsFeaturesCLI' -count=1` covers S6,S10
- [x] V2.1 `go test ./src/core -run 'TestSpecEvidenceRender' -count=1` covers S7
- [x] V2.2 `go test ./src/core -run 'TestBDDEvidence' -count=1` covers S7,S8,S9,S10,S11,S12,S13,S14

## Constitution

- C1 Rule 1 → this is the change plan, written with `qrtx change` and `finish-propose`.
- C2 Rule 2 → plan, code and archive go in one pull request; the plan stays uncommitted until its code is ready.
- C3 Rule 3 → every Validate line is a targeted `-run` filter; none runs `go test ./...`.
- C4 Rule 4 → the plan and the code are edited with the Edit and Write tools, never chained with a test, commit or push.
- C5 Rule 5 → the filters are short; a longer run goes in the background.
- C6 Rule 6 → the change adds no folder of its own, and the worktree `qrtx-wiki-evidence-links` is removed after the merge, after changing directory out of it, with `git worktree list` checked.
- C7 Rule 7 → one go-ahead covers the implementation session, push, the pull request and accepting every phase; it has not been given yet.
- C8 Rule 8 → the tag and the line carry a result and a flag only, so no credential and no command value reaches a committed feature file or the wiki (D6).
- C9 Rule 9 → the base is synced before the PR: `origin/main` had not moved since this branch was made, and if it moves again the branch takes it by merge, not rebase, so the `base` commit in the evidence files stays reachable.

## Review

- R1 D5, S10, Q3 `ListEvidence` refuses names the export and `docs gen` accept → fixed: D8 and S14 say an error from it never fails either command and is named once.
- R2 S4, D1 a change with no `evidence/` folder → not a conflict because `ListEvidence` returns result none with nothing unreadable, which gets no tag; the evidence read comes after `readChangeText`, so a change with no manifest never reaches it.
- R3 S11 archived changes → not a conflict because `readChangeText` and `ListEvidence` both resolve the folder through `findChangeDir`.
- R4 duplicate scenario ids, D5 → fixed: the Risks line says both page sections show the first occurrence's result and stale flag.
- R5 D4, S13 `Note` is not printed by the wiki markdown and the architecture page sets it → not a conflict because D4 already uses a separate `Evidence` field, rendered only when set, with `json:"-"`.
- R6 S12 read-only → not a conflict because `ListEvidence`, `ReadEvidenceFile` and `findChangeDir` only read.
- R7 hint on `src/core/cli/docs.go:124`, the `docs preview` comment → not a conflict because preview builds through `GenerateDocsWith` and writes nothing; the Assumptions now say it shows the line.
- R8 test names → not a conflict because none of the plan's names exists: `TestFeatureEvidenceTags`, `TestFeatureEvidenceCheck`, `TestSpecEvidenceRender` and `TestBDDEvidence` are new.
- R9 C6 → fixed: it now says the change adds no folder.
- R10 C8 → fixed: it names credentials and command values.
