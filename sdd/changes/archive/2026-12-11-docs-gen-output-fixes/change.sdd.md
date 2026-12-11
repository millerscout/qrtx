```change
name: docs-gen-output-fixes
status: complete
packages: []
issues: ["kaneo:spfvore4eb7es5am9k9stc76"]
```

## Why

`qrtx docs gen --animate-local` writes pages that look broken: the heading reads `%!s(MISSING)`, the pulse keyframes are damaged, the scenario viewers are mis-sized and blank when hidden at load, and the Mermaid of some scenarios does not parse. Beside the defects, `docs gen` decides things the user would want to decide (which diagram a page opens on) and ends with one line, so the user does not know what to open and check. The approach: fix the root causes (a page head run through `fmt.Fprintf` with CSS inside it; a viewer that measures once; Mermaid labels written without escaping), then make `docs gen` ask for the default diagram, report each page it wrote, and offer a local-only run that leaves the wiki alone.

## User request

{: id="user-request"}
A report (`qrtx-docs-issue.md`, found 2026-12-11 with `qrtx docs gen --change <slug> --no-llm --animate-local` and `qrtx docs preview`) lists: (1) the page heading shows `%!s(MISSING)`; (2) the animation keyframes read `30%!{(MISSING)`; (3) scenario viewers are low in a tall canvas, the edge label is clipped, node labels are cut with `...`, and viewers in a page that starts hidden measure 0 by 0; (4) the Mermaid of scenarios with a backtick or parentheses in the text is a syntax error; (5) smaller points: `docs gen` writes the wiki even with `--animate-local`, no `--version`, no example of `terms` in `docs lint --help`, and `docs lint` prints `OK (0 nodes, 0 flows)` for sequence specs.

The user added: the default diagram should be asked to the user, and when it generates, `docs gen` should send the doc so the user can review it, because sometimes it just writes with no further details. On which place to ask, the user chose: when `docs gen` writes a page.

Tracker: `kaneo:spfvore4eb7es5am9k9stc76`.

## Acceptance

- Every page `docs gen` writes has the page title as its heading and no `MISSING` text, with and without `--animate-local`.
- The animation CSS holds `30%{transform:scale(1.6)}`-style keyframes with the percent signs intact, 0 occurrences of `%!`.
- A scenario viewer fits its graph to its box when the page loads and when it becomes visible (a tab or an iframe shown later), draws no label half outside the picture, and does not cut a label that has room.
- The Mermaid of every scenario (markdown pages and `docs preview --diagram`) parses in Mermaid 11, including text with backticks and parentheses; labels without such characters stay byte-identical.
- `qrtx docs gen --local-only` writes `docs/generated` and nothing under the wiki folder; without the flag nothing changes.
- `qrtx version` and `qrtx --version` print the version.
- With several diagrams on a page, `docs gen` on a terminal asks which one the page opens on, saves the answer, and does not ask again; without a terminal it uses the saved answer or today's first diagram.
- After `docs gen`, the user sees each file written (path, size, number of diagrams, and the `file://` address of each HTML page), not one summary line.
- `docs gen --open` opens each written HTML page; without it nothing opens. The propose and apply skills name `docs gen --local-only` for checking diagrams.
- `docs lint --help` shows a `terms` example, and `docs lint` on a sequence spec lists its participants and messages.

## Requirements

- Q1 The HTML page head SHALL be written without treating its CSS or script as a format string, so the title, heading and every `%` of the CSS come out as written.
- Q2 The animation keyframes SHALL be valid CSS in every page written with `--animate-local`.
- Q3 A scenario viewer SHALL fit its graph to its box on load and each time it becomes visible or its box changes size, and SHALL keep each label inside the picture.
- Q4 The Mermaid of a flow SHALL be valid for labels holding backticks, parentheses, quotes, pipes or brackets, and SHALL cut a long label at a word boundary after escaping, never inside an escape.
- Q5 `docs gen --local-only` SHALL write no file under the wiki folder, and a run without it SHALL write what it writes today.
- Q6 `qrtx` SHALL print its version for `version` and `--version`.
- Q7 `docs gen` SHALL ask which diagram a page opens on when it has several, on a terminal only, and SHALL keep the answer for the next run.
- Q8 `docs gen` SHALL report each file it wrote with enough detail to review it.
- Q9 `docs lint` and its help SHALL show what a spec holds and where `terms` goes.
- Q10 `docs gen --open` SHALL open each HTML page it wrote in the default browser, on a machine that has one, and a run without the flag SHALL open nothing.
- Q11 The sdd skills SHALL tell an agent that checks diagrams to run `docs gen --local-only`, and to show the user the files `docs gen` reports.

## Scenarios

- S1 (Q1) WHEN a page is rendered with the title My Title and animation off THEN the heading is `My Title` and the text `MISSING` does not occur.
- S2 (Q1) WHEN a page is rendered with animation on THEN the heading is the title, the title occurs once in the head and once in the heading, and `MISSING` does not occur.
- S3 (Q2) WHEN a page is written with `--animate-local` THEN every `@keyframes` rule is balanced braces with `%` selectors, and the page holds no `%!`.
- S4 (Q3) WHEN a viewer is inside a container that is hidden at load and shown later THEN its graph is fitted to the box once it is shown, not 0 by 0.
- S5 (Q3) WHEN the window or the box is resized THEN a viewer the reader has not zoomed or dragged is fitted again, and one the reader has moved keeps its zoom.
- S6 (Q3) WHEN a scenario has an edge label longer than the node row is wide THEN the label lies inside the svg bounds and no line of it is clipped at the top.
- S7 (Q3) WHEN a node label is longer than one line but fits in two THEN it is wrapped, not cut with an ellipsis.
- S8 (Q4) WHEN a scenario text holds a backtick, a pair of parentheses, a double quote and a pipe THEN the Mermaid text parses and each such character shows in the label or is replaced by a plain one.
- S9 (Q4) WHEN a label is longer than 120 characters and the 120th is inside a word or after an opening backtick THEN it is cut at the previous word boundary and no half escape is left.
- S10 (Q4) WHEN a label holds none of those characters and is under 60 characters THEN the Mermaid output is byte-identical to before; WHEN a scenario clause is 61 to 120 characters THEN the viewer shows it whole, wrapped, with no ellipsis.
- S11 (Q5) WHEN `docs gen --local-only` runs with `docs.wiki.mode: direct` THEN `git status` shows no change under `docs/wiki` and the HTML pages are written.
- S12 (Q5) WHEN `docs gen` runs without `--local-only` THEN the wiki files are written as before.
- S13 (Q6) WHEN `qrtx --version` or `qrtx version` runs THEN stdout is the version on one line and the exit code is 0.
- S14 (Q7) WHEN `docs gen` runs on a terminal and a page has several diagrams and no saved default THEN it asks which diagram the page opens on, lists their titles, and the HTML page opens on the chosen one.
- S15 (Q7) WHEN the answer is saved and `docs gen` runs again THEN it does not ask and the page opens on the same diagram.
- S16 (Q7) WHEN `docs gen` runs with no terminal, as in CI or a pipe THEN it does not wait for input and opens on the saved diagram, or on the first one when none is saved.
- S17 (Q7) WHEN the saved diagram no longer exists in the page THEN `docs gen` falls back to the first diagram, says so, and asks again on a terminal.
- S18 (Q8) WHEN `docs gen` finishes THEN it prints one line per file with its path, size and diagram count, and the `file://` address of each HTML page, and a run that wrote nothing says so.
- S19 (Q9) WHEN `docs lint` runs on a sequence spec THEN it lists the participants and the messages as well as the counts.
- S21 (Q4) WHEN the sequence, components and architecture Mermaid are written for text with a backtick or a quote THEN each parses, and for text with neither the output is byte-identical to before.
- S22 (Q7) WHEN a page has more than 12 top-level views or is the architecture drill-down THEN the prompt lists at most 12 titles or is not shown, and Enter keeps the current choice.
- S23 (Q7) WHEN `docs gen` saves an answer THEN no tracked file changes, and `.sdd.yaml` with `docs.default_diagram` wins over the saved one.
- S24 (Q10) WHEN `docs gen --open` writes two HTML pages THEN each is opened once by the system opener, and WHEN the opener is missing or fails THEN the run still exits 0 and prints the `file://` address.
- S25 (Q10) WHEN `docs gen` runs without `--open`, or with no terminal and no display THEN no browser is started.
- S26 (Q11) WHEN the propose and apply skills are read THEN they name `docs gen --local-only` for checking diagrams and tell the agent to show the user the written files, and the plan-mode test still passes.
- S20 (Q9) WHEN `docs lint --help` runs THEN it shows a hand spec holding `terms`.

## Decisions

- D1 Write the page head with `strings.Replace` on `{{title}}` placeholders, not `fmt.Fprintf`. Rejected: escaping every `%` in the CSS as `%%` because the next CSS added would break it again, and a test that counts the `%` is not a guard.
- D2 Fit a viewer from a `ResizeObserver` on `.vp`, skipping a viewer the reader has moved (`vp._z` set). Rejected: only fitting on `show()` because an iframe or a tab shown later never calls it.
- D3 Escape Mermaid labels by a single function used for nodes and edges: backticks become `'`, double quotes become `'`, `|` becomes `/`, and an edge label that holds `(`, `)`, `[`, `]`, `{`, `}` or `<` is written quoted as `|"..."|`, any other label stays as it is. Rejected: quoting every edge label because it would change the text of every scenario that needs no change, and dropping `(` from the text because the reader needs it. Rejected: dropping the markdown-string form of Mermaid because a plain quoted label already covers it.
- D4 Cut a scenario label at a word boundary (`truncWords`), and raise the cut from 60 to 120 characters (`bddClauseMax`), which the viewer wraps in at most 5 lines of 26. Changed during apply, with the user's answer: the first version of D4 kept 60 and blamed a missing SVG wrap, but `wrapBreak` in `src/core/docs_layered.go` already wraps node labels to 5 lines, so the `…` of the report was the 60-character cut. Rejected: keeping 60 because the viewer has room, and wrapping in the SVG because it already wraps.
- D5 `--local-only` is a flag of `docs gen` that skips the wiki write and the publish step, and implies nothing else. Rejected: reading `--animate-local` as local only because the wiki flag `--animate-wiki` exists beside it and the two are independent.
- D6 The version is `core.CurrentVersion()` (`src/core/plugin_install.go:61`), behind `version` and `--version`. Rejected: a new constant because a second copy drifts.
- D7 The answer is saved in the untracked docs state (`docs-state.json` in `trackerStateDir`, field `default_diagram`, a map from page name to diagram id), and `docs gen --default-diagram <page>=<id>` sets it without a terminal; `.sdd.yaml` may hold `docs.default_diagram` as a hand-written, tracked choice that `docs gen` reads and never writes, and wins over the saved one. Rejected: saving in `.sdd.yaml` because `docs gen` would then rewrite a tracked file, the very complaint of item 5. Rejected: asking on every run because a generated page is rebuilt often, and asking in `docs preview` because the user chose `docs gen`.
- D11 `--open` reuses the opener of `src/core/login_flow.go:44` (`open`, `xdg-open`, `rundll32`) through the exported `OpenInBrowser`, and is off by default. Rejected: opening by default because CI and agents have no display and a surprise window is worse than a printed address.
- D12 The skills change is two sentences in `sdd-propose` and `sdd-apply` (use `--local-only` to check, show the report), and `docs gen` stays listed as a writer. Rejected: calling `docs gen` safe in plan mode because `--local-only` still writes `docs/generated` and the docs state.
- D10 `docs gen` asks only for a page that has two or more top-level views (a spec with several flows or several specs on one page), lists at most 12 titles with the current one marked and Enter keeping it, and never asks for the architecture drill-down views, which open from the overview. Rejected: asking for every diagram because the architecture page of this repo holds 44 and a prompt of 44 lines is not a question.
- D8 The terminal check is the existing `isTerminal` and `ask` of `src/core/cli/setup.go`, and `--no-input` is not added. Rejected: a second terminal check because two drift, and an env variable because CI would need setting it.
- D9 The report after `docs gen` is plain lines on stdout. Rejected: opening the browser because a headless run has none; the `file://` address is what a user clicks.

## Risks

- The optional `docs.default_diagram` key of `.sdd.yaml` is read by older qrtx versions that may reject unknown keys → check the loader of `src/core/repoconfig.go` and add a test; the saved answer lives in the untracked state, so it has no such risk.
- `mermaidText` is shared by the flow, sequence, components and architecture Mermaid → one test per caller (S21), so a fix for flows does not change the other three for text that needs no escape.
- A `fit` on a hidden viewer divides by zero → `fit` returns when the box has no size (task 2.1).
- The page head is also used by `docs-page-ux`, which edits `docs_html.go` and `.vp` rules in the same function → land this change first or rebase; the tasks name the lines they touch and share no test names.
- Fitting on resize could undo a zoom the reader chose → skip a viewer with `vp._z` set by the reader, and test S5.
- Quoted edge labels change the Mermaid of every scenario with a label → S10 keeps labels without special characters byte-identical, and the quoting is written only when the label holds a character that needs it.

PRs: one for the change

Deploy: n/a (`docs gen` regenerates the pages; the only data kept is the saved default in the untracked docs state, which older versions ignore).

Rollback: n/a (revert the commit; pages are regenerated on the next `docs gen`, and an unused saved default is harmless).

## Observed

- Reproduced with a throwaway test in `src/core` calling `RenderHTMLWith("My Title", ..., true)`: the output held `MISSING=5`, the heading `<h1>%!s(MISSING)</h1>` and `@keyframes qbounce{0%!{(string=My Title)transform:scale(1)}30%!{(MISSING)transform:scale(1.6)}`. Cause read in `src/core/docs_html.go:419`: `fmt.Fprintf(&b, head, t, t)` with `head` holding `htmlMotion` (line 180, with `%` selectors) when animation is on; the throwaway test was removed.
- `docs_html.go:32` gives `.vp` a fixed `height:560px`; `fit` (line 97) divides by `vp.clientWidth` and `clientHeight` once from `show` (line 81); no `ResizeObserver` exists. So a hidden viewer is 0 by 0 when first measured. The clipped edge label and the cut node labels were not reproduced here (no browser run yet); task 1.4 reproduces them first.
- `qrtx docs preview --change docs-page-ux --diagram bdd_docs_page_ux_s2` printed `when["the reader loads `architecture.html#<code view>` from a link"]` and an edge `-->|1 WHEN the reader loads `architecture.html#<code view>` from a link| src_core`: a backtick after `["` in a node, and the text is cut at 60 by `truncRunes` in `src/core/docs_bdd.go:175,187,192,195` before `mermaidText` (`src/core/docs_mermaid.go:8`) escapes it. `mermaidText` replaces only `"`, newline and `|`.
- `qrtx --version` printed `Usage: qrtx verify-ast|graph|...` (the usage line), not a version; `src/core/cli/plugin.go:164` lists `help`, `-h`, `--help` as the only flag-like commands.
- `src/core/cli/docs.go:16` is the usage of `docs gen` (flags `--change --callgraph --emit-specs --no-llm --animate-local --animate-wiki`, no `--local-only`); line 332 prints `docs/generated: %d html page(s) written (local only, not published)`; lines 110 and 180 print `spec %s: OK (%d nodes, %d flows)`.
- `qrtx change list` shows one active change touching `docs_html.go`: `docs-page-ux` (14 tasks, status planning). Its scenario S13 and Q9 care about the same pages.

- Task 1.4 (browser pane, `file://` page `bdd-docs-gen-output-fixes.html` built by the current tree): each scenario viewer is `.vp` 465 by 560 holding an svg 940 by 202, drawn at scale 0.49 with `translate(0, 230px)`, so the picture is a third of the canvas and sits low; the edge label boxes sit on the top edge of the node band with their first line cut; node labels end in `…` ("the heading is 'My Title' and the text 'MISSING does not…"). The head and keyframes are intact (`grep -c '%!'` is 0 on all four pages written).

## Assumptions

- "Send the doc" means print enough in the terminal to open and check each page, not to open a browser by default or mail a file. Opening is the opt-in `--open` (Q10).
- "Default diagram" is the diagram a generated HTML page opens on (its first view), per page.
- The clipped label and the truncated labels of item 3 come from the `.vp` size and the SVG label wrap; task 1.4 confirms in the browser pane before changing code.
- The `terms` key goes in the hand spec top level, as the warning of the report says it is missing; task 3.3 reads the loader to confirm the shape before writing the example.

## Non-goals

- Redesigning the viewer chrome, breadcrumb or step panel (owned by `docs-page-ux`).
- A new diagram kind or a new Mermaid version requirement.
- Changing `docs.wiki.mode` behaviour other than the `--local-only` skip.

## Deferred

- Nothing: the two follow-ups the gap check found (opening a page, the skills sentences) are in this change as Q10 and Q11.

## Tasks

### Phase 1 Pages render right: heading, keyframes, Mermaid accepted

- [x] 1.1 In `src/core/docs_html.go` replace `fmt.Fprintf(&b, head, t, t)` with `strings.Replace` of `{{title}}` placeholders put in `htmlHead` for `<title>` and `<h1>`, and add `TestRenderHTMLHeadNoFormat` in a new file `src/core/docs_html_head_test.go` for animation on and off; verify: `go test -run TestRenderHTMLHeadNoFormat ./src/core`; covers S1,S2
- [x] 1.2 In the same test file add `TestRenderHTMLKeyframesValid` that renders with animation, checks no `%!` and balanced braces in the style block, and that the `@keyframes` bodies hold `%{` selectors; verify: `go test -run TestRenderHTMLKeyframesValid ./src/core`; covers S3
- [x] 1.3 In `src/core/docs_mermaid.go` make `mermaidText` replace backticks and quotes and write an edge label quoted when it holds a character needing it; in `src/core/docs_bdd.go` cut clauses at a word boundary after escaping (`truncWords`); add `TestMermaidLabelEscapes`, `TestMermaidPlainLabelsUnchanged` and `TestMermaidSharedCallers` (sequence, components, architecture) in `src/core/docs_mermaid_test.go`; verify: `go test -run 'TestMermaidLabelEscapes|TestMermaidPlainLabelsUnchanged|TestMermaidSharedCallers|TestBDD' ./src/core`; covers S8,S9,S10,S21
- [x] 1.4 Run `qrtx docs gen --change docs-page-ux --no-llm --animate-local` into a scratch checkout, open `docs/generated/bdd-docs-page-ux.html` in the browser pane, and record the viewer's height, the label position and the cut labels in Observed; verify: manual: the three symptoms of the report are listed with a measure each

### Phase 2 Scenario viewer fits accepted

- [x] 2.1 In the `htmlTail` script of `src/core/docs_html.go` add a `ResizeObserver` on each `.vp` that calls `fit` when the box has a size and the reader has not moved the view, make `fit` return when `clientWidth` or `clientHeight` is 0, and call it from `show`, refresh the golden page `src/core/testdata/docs/page.html` (its diff is the script and the `.vp` rule only), and add `TestRenderHTMLViewerObserver` and `TestRenderHTMLViewerHeight` in `src/core/docs_viewer_test.go`; verify: `go test -run 'TestRenderHTMLViewerObserver|TestHTMLPageUnchangedByAnimation' ./src/core`; covers S4,S5
- [x] 2.2 In `src/core/docs_layered.go` (the renderer the page uses; the plan named `docs_svg.go`, which draws the wiki SVG) try a label spot inside the picture before one outside it, raise `bddClauseMax` in `src/core/docs_bdd.go` to 120 so the node labels the viewer already wraps are not cut (D4), and add the tests in the new file `src/core/docs_viewer_test.go`; verify: `go test -run 'TestSVGLabelInside|TestSVGWrapNodeLabel' ./src/core`; covers S6,S7
- [x] 2.3 Size the scenario viewer to its graph in `src/core/docs_html.go` (the `.vp` height follows the svg ratio, capped at 560px) so a short graph does not sit in a tall canvas; verify: `go test -run TestRenderHTMLViewerHeight ./src/core`; covers S6

### Phase 3 Gen flow and CLI: local only, version, default diagram, report, lint accepted

- [x] 3.1 In `src/core/cli/docs.go` add `--local-only` to `docs gen` and the usage line: the wiki is not opened, published or read (the plan also named `docs_llm.go` and `docs_gen.go`, which needed no option), and add `TestDocsGenLocalOnly` and `TestDocsGenWritesWiki` in the new file `src/core/cli/docs_gen_flags_test.go`; verify: `go test -run 'TestDocsGenLocalOnly|TestDocsGenWritesWiki' ./src/core/cli`; covers S11,S12
- [x] 3.2 In `src/core/cli/cli.go` accept `version` and `--version` and print `core.CurrentVersion()`, skip them in `skipMaintenance` of `src/core/cli/plugin.go`, and add `TestVersionCommand` in the new file `src/core/cli/version_test.go`; verify: `go test -run TestVersionCommand ./src/core/cli`; covers S13
- [x] 3.3 In `src/core/cli/docs.go` print the participants and messages for a sequence spec in `docs lint` and `docs preview --spec`, add a `terms` example to the help (read the loader in `src/core/docs_spec.go` first: `terms` is a top-level key, and a node needs a `role`), and add the tests in the new file `src/core/cli/docs_lint_summary_test.go`; verify: `go test -run 'TestDocsLintSequenceLists|TestDocsLintHelpTerms' ./src/core/cli`; covers S19,S20
- [x] 3.4 In the new file `src/core/docs_default.go` list the diagrams a page can open on and apply a choice (`body data-first`), in `src/core/docs_state.go` save `default_diagram` in the docs state, in `src/core/docs_config.go` read the optional `docs.default_diagram`, in `src/core/docs_html.go` open on `data-first`, and in the new file `src/core/cli/docs_default.go` ask with `isTerminal` and `ask` of `src/core/cli/setup.go`, with the `--default-diagram <page>=<id>` flag in `src/core/cli/docs.go`; verify: `go test -run 'TestDocsGenAsksDefault|TestDocsGenSavedDefault|TestDocsGenNoTTYDefault|TestDocsGenStaleDefault|TestRepoConfigUnknownDocsKey|TestDocsGenPromptScope' ./src/core/cli`; covers S14,S15,S16,S17,S22,S23
- [x] 3.5 In `src/core/cli/docs.go` print one line per page after the summary line (path, size, diagram count, written or unchanged, `file://` address), with `DocsHTMLReport` in the new file `src/core/docs_report.go` and `WriteDocsHTMLNames` in `src/core/docs_gen.go`; verify: `go test -run TestDocsGenReportsFiles ./src/core/cli`; covers S18
- [x] 3.6 In `src/core/cli/docs.go` add `--open`, opening each page through `OpenInBrowser` (in `src/core/docs_report.go`, over the existing launcher of `src/core/login_flow.go`, which stays where it is, D11) with `canOpenBrowser` in `src/core/cli/docs_default.go`; verify: `go test -run TestDocsGenOpen ./src/core/cli`; covers S24,S25
- [x] 3.7 In `src/core/skills/sdd-propose/SKILL.md` and `src/core/skills/sdd-apply/SKILL.md` add the `--local-only` and show-the-report sentences, and add `TestSkillDocsGenLocalOnly` in `src/core/skills/skills_test.go` keeping `TestSkillProposePlanMode` unchanged; verify: `go test -run 'TestSkillDocsGenLocalOnly|TestSkillProposePlanMode' ./src/core/skills`; covers S26
- [x] 3.8 Update `docs/diagrams.md` (the flags, the saved default, the report, `--open`) and add `changelog.d/docs-gen-output-fixes.md`; verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `go test -run 'TestRenderHTMLHeadNoFormat|TestRenderHTMLKeyframesValid' ./src/core`, covers S1,S2,S3
- [x] V1.2 `go test -run 'TestMermaid|TestBDD' ./src/core`, covers S8,S9,S10,S21
- [x] V1.3 manual: open the scenario page of `docs-page-ux` in the browser pane inside a hidden tab shown later, and see the graph fitted and no label clipped, covers S4,S5,S6,S7
- [x] V1.4 `go test -run 'TestDocsGen|TestVersionCommand|TestDocsLint' ./src/core/cli`, covers S11,S12,S13,S14,S15,S16,S17,S18,S19,S20,S22,S23,S24,S25
- [x] V1.6 `go test -run 'TestSkill' ./src/core/skills`, covers S26
- [x] V1.7 `go test -run 'TestSVGLabelInside|TestSVGWrapNodeLabel|TestRenderHTMLViewer|TestLabelsNeverOverlap' ./src/core`, covers S4,S5,S6,S7
- [x] V1.5 `go test -short ./src/core/...` in the background, covers S1,S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/docs-gen-output-fixes/` and built through `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → one PR carries the plan, the code and the archive (`PRs: one for the change`).
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 name test patterns, V1.3 is the one manual layout check, V1.5 is the full run.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task is edited with the Edit tool and run alone.
- C5 Rule 5: Long test runs go in the background → V1.5 runs in the background.
- C6 Rule 6: Leave no empty or useless folders → new tests go in new files of `src/core` and `src/core/cli`, no folder is added.
- C7 Rule 7: One go-ahead per change between plan and PR → the go-ahead is the user's acceptance of this plan; the phases are `review` until then.
- C8 Rule 9: Sync the base before the PR → the base was fast-forwarded to `origin/main` at propose time and is synced again before the PR.

## Review

- R1 D3,K4,S10 D3 quoted every edge label while K4 and S10 keep labels without special characters byte-identical → D3 changed: quote only an edge label holding a bracket, brace, parenthesis or `<`.
- R2 S3,Q2 S3 asked for a CSS parser, which the test suite does not have → S3 narrowed to balanced braces, `%` selectors and no `%!`.
- R4 D7,D8,S14 saving the answer in `.sdd.yaml` made `docs gen` write a tracked file, against item 5 → D7 changed to untracked docs state, `.sdd.yaml` read-only; D8 reuses `isTerminal`.
- R5 D7,Q7 a prompt for every diagram is 44 lines on this repo's architecture page → D10 and S22.
- R6 M1,Q10,D9 the assumption said opening a browser is a follow-up, and D9 rejected it → M1 and D9 stand for the default: `--open` is opt-in (D11), so a headless run still opens nothing.
- R3 packet no hints printed (no `setting-unwired`, `all-callers`, `used-before-created`, `unknown-ref`, `existing-siblings`, `uncovered-sites`, `soft-mitigation-vs-promise`) → not a conflict because the packet listed none; checked by hand that `docs.default_diagram` (task 3.4) is read by the same `renderHTMLNav` that `docs gen` calls (`src/core/docs_gen.go:261`) and that task 3.1's `docsOpts` is built in `src/core/docs_llm.go:77` for the CLI path.
