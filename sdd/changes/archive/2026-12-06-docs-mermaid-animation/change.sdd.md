```change
name: docs-mermaid-animation
status: complete
packages: []
```

## Why

`docs gen --animate-local` makes the arrows run on the local page. The Mermaid flowchart that the wiki page holds under each flow is static, so the wiki reader sees a still graph while the local reader sees the data move. Mermaid 11 can animate an edge when it has an id and an `animate` property; the wiki can show the same motion without a second picture.

## User request

"Mermaid arrow animation" from the list of next steps; asked "Wiki too" when the plan asked where it should run, so the local page and the wiki both move.

## Acceptance

- With the animation flag on, the Mermaid flowchart of a flow in the wiki page animates its edges.
- With the flag off, the Mermaid text is byte-identical to today, and the existing goldens do not change, except for a node whose id is a Mermaid reserved word, which draws nothing today and is fixed here.
- Without the flag, the flowchart renders on any Mermaid version, as today; the flag is documented as checked on Mermaid 11.4, with older 11.x untested.
- The local page keeps its own animation and its reduced-motion rule.

## Requirements

- Q1 `RenderFlowMermaid` SHALL give each edge an uppercase id (`E1`, `E2`), which no spec id can equal, and an `animate` property when the animation is requested, and SHALL otherwise write today's text.
- Q2 `docs gen --animate-local` SHALL stay local; a new `--animate-wiki` SHALL turn the Mermaid animation on.
- Q3 `docs gen --animate-wiki` SHALL print a warning that the animation was checked on Mermaid 11.4 and that older 11.x is untested, and the text without the flag SHALL stay valid for any version.
- Q4 Sequence diagrams, the component diagram of `propose-context` and the other kinds SHALL be unchanged, since their Mermaid syntax has no edge animation or is written elsewhere; every flow of the architecture, workflow and hand-written pages SHALL change together under the flag.
- Q5 The flag SHALL be remembered nowhere: `docs gen` without it SHALL rewrite the pages without animation.
- Q6 A node id that is a Mermaid reserved word (`end`) SHALL be written with a prefix in the node line and in every edge, whether or not the flag is on, so the graph is drawn.

## Scenarios

- S1 (Q1) WHEN `docs gen --animate-wiki` runs on a flow of three steps THEN each step line reads `a E1@-->|1 label| b` with ids `E1` to `E3`, and each has a line `E1@{ animate: true }`; a spec with a node named `e1` has no collision.
- S7 (Q6) WHEN a spec has a node with id `end` THEN the Mermaid block names it with a prefix in its node line and in every edge, with the flag off and on, and the label still reads as written.
- S8 (Q4) WHEN the architecture and workflow pages are generated with `--animate-wiki` THEN their flow Mermaid blocks animate and their goldens are the only ones that change under the flag.
- S2 (Q1) WHEN `docs gen` runs without the flag THEN the Mermaid block is the same bytes as in the existing golden.
- S3 (Q2) WHEN `docs gen --animate-local` runs THEN the Mermaid block has no animation lines and the local page animates.
- S4 (Q3) WHEN `docs gen --animate-wiki` runs THEN its output has the Mermaid 11 warning, and every Mermaid line of the block matches the edge-id grammar of the tests with one edge per step.
- S5 (Q4) WHEN a sequence spec is generated with `--animate-wiki` THEN its Mermaid block is unchanged.
- S6 (Q5) WHEN `docs gen --animate-wiki` runs and then `docs gen` runs THEN the second run's wiki page has no animation lines.

## Decisions

- D1 The animation uses Mermaid's own edge `animate` property. Rejected: an animated SVG next to the Mermaid block because the wiki already holds a static SVG, and a second picture would double the page.
- D2 The animation is a separate flag, `--animate-wiki`, off by default. Rejected: reusing `--animate-local` because a moving graph in the wiki is a choice for the publisher, and a reader of the wiki cannot ask for reduced motion.
- D3 The first task is a spike that records which Mermaid version the wiki host renders and the first 11.x minor that accepts `E1@{ animate: true }` together with `|label|` on the same edge; nothing in this repository can answer it (no renderer config, nothing validates a `mermaid` block), so the spike asks the wiki's owner or tries a page, and writes the source. If the version is too old the implementation stops and asks, because the flag would break the graph. Rejected: promising the motion before knowing the renderer.
- D5 Reserved-word ids are fixed in the same change, since the same function writes the ids and the edges, and a graph that does not draw cannot be animated. Rejected: a separate change because it is a three-line prefix.
- D4 The tests check the edge-id lines by a pattern for the Mermaid 11 grammar, with no Node dependency. Rejected: a pinned `mermaid` package in the tests because the repository is Go only and a bad line breaks the whole graph, so the pattern and the spike's real render check it.

## Risks

- The wiki renderer stops drawing the graph on an unknown line → D3 checks the version first, S4 warns, and the flag is off by default.

Deploy: n/a (generated text; a flag).

Rollback: n/a (do not pass the flag; revert the commit).

## Observed

- `src/core/docs_mermaid.go` `RenderFlowMermaid` writes `flowchart LR`, one node line per used node and `from -->|label| to` per step, with no edge ids.
- `RenderFlowMermaid` writes spec ids raw, and `specIDRE` in `src/core/docs_spec.go` allows `e1` and `end`, so an edge id `e1` could collide with a node and `end` breaks a Mermaid flowchart today.
- `src/core/docs_gen.go` feeds every flow of every page through `RenderFlowMermaid`, including the architecture and workflow pages whose goldens are `src/core/testdata/docs/arch-small.md` and `workflow.md`; `src/core/docs_components.go` is a second flowchart writer for `propose-context`, and `src/core/docs_sequence.go` writes the sequence Mermaid.
- `src/core/docs_gen.go` writes the Mermaid block under each flow image, and `docs/diagrams.md` says `--animate-local` makes the arrows run on the local page.
- `src/core/cli/docs.go` usage lists `--animate-local` and no wiki flag.
- Existing tests and docs the tasks use: `TestHTMLPageUnchangedByAnimation` in `src/core/docs_render_test.go`, `docs/diagrams.md` and `CHANGELOG.md`.
- Names this change adds, not yet in the repository: `TestRenderFlowMermaid`, `TestDocsAnimateWiki`.
- Spike (task 1.1, 2026-12-06): the wiki's owner pasted a block `flowchart LR` with `a E1@-->|1 label| b` and `E1@{ animate: true }` into the wiki page and reported that Mermaid 11.4 drew the graph and animated the edge, so the edge id, the label on the same edge and `animate` work together on 11.4. Source: the owner's test on the wiki host, not this repository. Minors before 11.4 were not tested, so 11.4 is the lowest version the plan claims. The Mermaid flowchart docs at mermaid.js.org state no version for `animate`, and the changelog file in the repository's `develop` branch has no 11.x entries, so neither could confirm it.
- Built: `docs_arch.go` has its own `flowchart LR` writer for the dependency graph of the architecture (line 547); it is not a flow and keeps its text, as do `docs_components.go` and `docs_sequence.go`.

## Assumptions

- The wiki is rendered by Mermaid 11.4 or later; D3 depends on it, and the spike of task 1.1 confirmed 11.4 on the wiki host.

## Non-goals

- Animating sequence diagrams.
- Choosing the animation speed per flow.

## Deferred

- None.

## Tasks

### Phase 1 Mermaid edge animation accepted

- [x] 1.1 Find the Mermaid version the wiki renders and the first 11.x minor that takes `animate` with a labelled edge, and write both and their source in the Observed section; verify: the versions and where they came from are written in the manifest; covers S4
{: nodiff}
- [x] 1.2 In `src/core/docs_mermaid.go` add `RenderFlowMermaidWith` with uppercase edge ids and the `animate` lines behind an option, and prefix a reserved-word node id; in the new file `src/core/docs_mermaid_test.go` add `TestRenderFlowMermaid`, `TestRenderFlowMermaidKeywordID` and `TestDocsAnimateWikiPages`; verify: `go test -run 'TestRenderFlowMermaid|TestDocsAnimateWikiPages' ./src/core`; covers S1,S2,S5,S7,S8
- [x] 1.3 In `src/core/cli/docs.go`, `src/core/docs_llm.go` and `src/core/docs_gen.go` add `--animate-wiki` with its Mermaid 11 warning and pass it to the Mermaid blocks, and add `TestDocsAnimateWiki` to `src/core/cli/docs_test.go`; verify: `go test -run TestDocsAnimateWiki ./src/core/cli`; covers S3,S4,S6
- [x] 1.4 Update `docs/diagrams.md` and add the fragment `changelog.d/docs-mermaid-animation.md`; verify: `go test -run 'TestHTMLPageUnchangedByAnimation|TestRender$' ./src/core`; covers S3

## Validate

- [x] V1.1 `go test -run 'TestRenderFlowMermaid|TestDocsGen|TestRender$|TestDocsAnimateWikiPages' ./src/core` covers S1,S2,S5,S7,S8
- [x] V1.2 `go test -run TestDocsAnimateWiki ./src/core/cli` covers S3,S4,S6

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/docs-mermaid-animation`.
- C2 Rule 2 → the implementing PR archives the change.
- C3 Rule 3 → Validate names the tests of this change.
- C4 Rule 4 → the Edit tool, nothing chained with a test or commit.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the change adds no folder.

## Review

- R1 A3,Q3 the first draft said an old renderer ignores the animation lines, while an old Mermaid fails on `e1@-->` → A3 and Q3 now say only the unflagged text is valid everywhere and the flag warns.
- R2 D4,K2 D4 named a pinned Mermaid package and the risk made it conditional on Node → D4 uses a pattern test and the spike's real render, no Node.
- R3 Q2,S3 `--animate-local` could be read to animate the wiki too → S3 proves it leaves the Mermaid block alone.
- R4 S4,tasks 1.2,1.3 nothing tested the Mermaid 11 warning → task 1.3 and V1.2 now cover S4 through `TestDocsAnimateWiki`.
- R5 M1,D3 the assumption said the plan did not rely on Mermaid 11 while D3 stops without it → the assumption now says D3 depends on it.
- R7 S1,Q1 `e1@-->` had no source node and its id `e1` could equal a spec id → uppercase `E1` and the form `a E1@-->|1 label| b`, whose combination with a label is checked by the spike (D3).
- R8 Q4,S8 the Mermaid of every flow, including the architecture and workflow pages, goes through `RenderFlowMermaid`, so the flag changes their goldens while components and sequence do not → Q4 and S8 say so.
- R9 Q6,A2 the reserved word `end` draws nothing today, so an unchanged-bytes promise would keep a bug → A2 excepts it, D5 and S7 fix it.
- R10 D3,Assumptions the version cannot be read from this repository → D3 names the wiki host as the source and the spike writes it down.
- R11 Q4,S8 built: the dependency graph of the architecture (`docs_arch.go`) is a second `flowchart LR` writer that is not a flow, so it keeps its text under the flag → named in Observed, and `TestDocsAnimateWikiPages` checks the Mermaid block count does not change.
- R12 Q1,S2 built: the critic noted an edge end that no node declares was written empty → an undeclared id is kept as it is, so the off text stays byte-identical. It also asked for case-insensitive keyword matching; set aside, because `specIDRE` allows lowercase ids only, so `End` cannot be a spec id.
- R6 S2,task 1.4 S2 is about Mermaid bytes, not the local page test → S2 moved to task 1.2's `TestRenderFlowMermaid`, and task 1.4 covers S3.
