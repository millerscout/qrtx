```change
name: docs-animate-config
status: complete
packages: []
```

## Why

Animated diagrams have to be asked for with flags on every `docs gen`, and the docs published at archive can never be animated. A project states the choice once in `.sdd.yaml`.

## User request

Set the default diagram type through config. Asked what that means, the user said the animated one, and chose all three animations: local pages, wiki Mermaid and GIF images.

## Acceptance

- With `docs.animate: [local, wiki, gif]` in `.sdd.yaml`, a plain `qrtx docs gen` writes animated local pages, animated Mermaid in the wiki and GIF images.
- The docs published by `change archive` and `docs publish --retry` are animated the same way.
- Without the key, `docs gen` writes what it writes today.
- `docs/config.md` lists `docs.animate` and `docs.default_diagram`.

## Requirements

- Q1 `docs gen` SHALL apply the animations named in `docs.animate` with no flag.
- Q2 A run without the key SHALL write what it writes today.
- Q3 Publishing at archive and on retry SHALL apply the same setting.
- Q4 A flag SHALL add to the setting for one run, and `--no-animate` SHALL leave the setting out.
- Q5 A bad value SHALL be reported by its key and SHALL not break commands that do not generate docs.

## Scenarios

- S1 (Q1) WHEN `docs.animate` is `[local, wiki, gif]` and `docs gen` runs with no flag THEN the local page holds the animation CSS, the wiki flow Mermaid holds `animate: true`, `docs/generated/anim/*.gif` exists and the wiki page embeds it.
- S2 (Q2) WHEN `.sdd.yaml` has no `docs.animate`, or an empty list THEN no `anim` folder is made and the pages hold no animation.
- S3 (Q3) WHEN the key is set and a queued change is published by `docs publish --retry` THEN the wiki gets the same animation, and every "Animated copy" link of a local page names a file that exists.
- S4 (Q4) WHEN the key is `[gif]` and `docs gen --webp` runs THEN both images are written and the wiki page embeds the WebP.
- S5 (Q4) WHEN the key is set and `docs gen --no-animate` runs THEN only the animations named by flags on that run are written.
- S6 (Q4) WHEN the key is `[gif]` and `docs gen --anim-max-kb 1` runs THEN the config image obeys the limit and a warning names it.
- S7 (Q5) WHEN `docs.animate` holds an unknown word, or is not a list THEN `docs gen` fails naming `docs.animate` before writing anything, and `qrtx change list` still works.
- S8 (Q5) WHEN the value is bad at archive time THEN the archive succeeds, the publish stays queued and the message names `docs.animate`.

## Decisions

- D1 One list, `docs.animate`, holding any of `local`, `wiki`, `gif`, `apng`, `webp`. The first image format named is the one the wiki page embeds. Rejected: separate boolean keys because image formats need an order. Rejected: a single `animate: true` because it cannot choose between the three.
- D2 Flags add to the list; image formats named on the command line come first. `--no-animate` leaves the list out. Rejected: flags replacing the list because `--animate-local` would then silently drop the configured GIF.
- D3 `gen` and the publish queue read the setting; `docs preview` does not. Rejected: reading it inside `GenerateDocsWith` because preview would draw images it never shows.
- D4 The key is decoded loosely and checked where docs are generated, like `docs.callgraph.window_days`. Rejected: `[]string` because a wrong type would fail every command that loads `.sdd.yaml`.
- D5 Build on `main`, which holds the GIF code since millerscout/qrtx#213 merged. Rejected: stacking on `docs-gif-animation` because its commits were squashed into `main`.

## Risks

- Images make each archive slower and add files to the wiki → off unless the project lists a format.
- `wiki` needs Mermaid 11.4 → `docs gen` prints its existing warning when the setting turns it on, and `docs/config.md` says so.
- A run with no flag changes output for a project that sets the key → the key is new, so no project has it yet.

PRs: one for the change, based on `main`.

Deploy: n/a (a new optional key; a binary that does not know it ignores it, and nothing stored changes format)

Rollback: n/a (removing the key restores today's pages on the next `docs gen`; image files already in `docs/generated/anim` and the wiki stay until removed by hand)

## Observed

- `src/core/cli/docs.go` `runDocsGen` turns `--animate-local`, `--animate-wiki`, `--gif`, `--apng`, `--webp` and `--anim-max-kb` into `DocsOption` values; `reportAnimations` writes `docs/generated/anim` only when an image flag was given, and the Mermaid warning is printed only for the flag.
- `src/core/docs_anim.go` `WithAnimation` keeps formats in the order given, drops repeats and takes the size limit from the call that adds a format. `WriteDocsAnimations` writes nothing when there is no image.
- `src/core/docs_queue.go` `publishOne` calls `GenerateDocs` with no option and calls `WriteDocsHTML` but not `WriteDocsAnimations`.
- `src/core/docs_config.go` `DocsConfig` has no animation key; `docs.default_diagram` is there and picks one view id per page.
- `docs/diagrams.md` says of `--animate-wiki`: "It is not remembered".
- `docs/config.md` lists neither `docs.default_diagram` nor any animation key.
- Tests of the `docs gen` flags are in `src/core/cli/docs_gen_flags_test.go`; each change adds a note such as `changelog.d/docs-animate-config.md`; the new field and function go in `src/core/docs_config.go` (`Animate` in `DocsConfig`).
- `gh pr list --head docs-gif-animation` shows millerscout/qrtx#213 `MERGED` as `55ab071` on 2026-12-14; the installed `qrtx` v0.11.42 comes from before it.

## Assumptions

- "All three" means local page animation, wiki Mermaid animation and GIF images. APNG and WebP are accepted too because they are the same switch.

## Non-goals

- No config key for the image size limit; `--anim-max-kb` stays a flag.
- `docs preview` keeps showing the diagrams without the setting.
- No "diagram kind" default for hand-written specs.

## Deferred

- None.

## Tasks

### Phase 1: animation setting
accepted
phases/01-docs-animate.md

## Validate

- [x] V1.1 `go test ./src/core/cli -run TestDocsAnimateConfig` covers S1,S2,S3,S4,S5,S6,S8
- [x] V1.2 `go test ./src/core -run TestDocsAnimateSetting` covers S7

## Constitution

- C1 Rule 1 → planned here before code.
- C2 Rule 2 → plan, code and archive go in one PR.
- C3 Rule 3 → V1.1 is one package with a `-run` filter.
- C4 Rule 4 → edits use the Edit tool; tests run as their own commands.
- C5 Rule 7 → one go-ahead is asked for, naming push and PR, before the phase is accepted.

## Review

- R1 RB published and local images are never deleted → Rollback now says they stay.
- R2 docs/generated/anim is also written by `reportAnimations` → not a conflict because it runs only for a non-empty format list; task 1.2 keeps that gate on the merged list.
- R3 DP → not a conflict because `LoadRepoConfig` ignores unknown keys.
- R4 D4 → not a conflict because the loose type reaches the reporting code, as `window_days` does.
- R5 S7 `docs gen` retries the publish queue before generating → the setting is checked before that retry (task 1.2).
- R6 S8 → not a conflict because archive publishes only with a `docs.wiki` block and the retry prints the error.
- R7 D3 → not a conflict because preview passes only `WithoutLLM`.
- R8 Rules 5, 6, 8 and 9 → not a conflict because the plan has no long run, leaves no empty folder, touches no credential and `pr_sync` is unset.
- R9 S5 `--no-animate` still sent a queued publish, which wrote the listed images → the run leaves the queue unsent.
- R10 S7 `--no-animate` skipped the check of a bad value → the value is always checked.
- R11 Q3 a publish dropped an over-size image without saying so → `publishOne` names it.

## Gaps

- G1 Validate V1.1 claimed S7 but did not run its test → applied: V1.2 covers S7.
- G2 Tasks `docs/diagrams.md` statements would become false → applied: task 1.4 names them.
- G3 Risks the stacked branch would have needed a force push → applied: #213 merged, so D5 builds on `main`.
