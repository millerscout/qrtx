```change
name: docs-gif-html-link
status: complete
packages: []
issues: ["kaneo:cqzjunrug867h3yndqfaqrve"]
```

## Why

`qrtx docs gen --gif` (change `docs-gif-animation`) writes animated images of flows and sequences to `docs/generated/anim/`, but the local HTML page that sits next to them never mentions them, so a reader of the local page has no way to the image the wiki shows. The page loads no image from disk (its policy is `img-src data:`), so the way to it is a link. The approach: when a run writes an image for a flow or sequence, that view of the HTML page gets one "Animated copy" link to it.

## User request

{: id="user-request"}
Docs gif html link: the deferred follow-up of `docs-gif-animation` (decision D13, scenario S24, requirement Q11). On the local HTML page of a flow or sequence, show one "Animated copy" link to the animated image, load nothing from it, and leave the page as it is when there is no image. The user said to do this follow-up before archiving the first change.

## Acceptance

- After `qrtx docs gen --gif` (or `--apng`, `--webp`), the local HTML view of each flow or sequence that got an image has one link "Animated copy" to `anim/<file>`, and following it opens the image.
- The page's policy line is unchanged and the page loads nothing from the image.
- Without a flag, or for a view that got no image, the page is byte for byte what it is today.

## Requirements

- Q1 The local HTML view of a flow or sequence SHALL show one "Animated copy" link to the image written for it in the same run (the first format named on the command line), placed at the end of the view, below the diagram and its panel.
- Q2 The local HTML page SHALL be byte-identical to today's when no animation flag is given, and for any view that got no image (no steps, use case, C4, an image skipped as too big).
- Q3 The page SHALL load nothing from the image: the link is an `<a>`, and the policy meta tag is unchanged.

## Scenarios

- S1 (Q1) WHEN a run with `--gif` writes `anim/<spec>__<flow>.gif` for a flow THEN that flow's view in the HTML has exactly one `Animated copy` link whose href is `anim/<spec>__<flow>.gif`, below the diagram and the step panel, at the end of the view.
- S2 (Q1) WHEN a run with `--webp --gif` writes both files for one flow THEN the view has one link, to the `.webp` (the format named first), the one the wiki page embeds.
- S3 (Q1) WHEN a sequence diagram gets an image THEN its view has the link, to `anim/<spec>.<ext>`.
- S4 (Q2) WHEN `docs gen` runs without `--gif`, `--apng` and `--webp` THEN every HTML page is identical to the one written before this change.
- S5 (Q2) WHEN an image was skipped for size or the diagram has no steps, or the diagram is a use case or C4 THEN its view has no link, and the other views of the page keep theirs.
- S6 (Q3) WHEN the page has links THEN the policy meta tag still reads `img-src data:` and the page has no `<img>` pointing at a file.

## Decisions

- D1 A link is written only for an image written in this run, from `DocsOutput.Animations`. Rejected: also linking an image already found beside the page (the wording of `docs-gif-animation` Q11) because `docs gen` cannot tell a stale file of an older diagram from the current one, and a link to the wrong picture is worse than none.
- D2 The renderer learns the images through a new `animLinks` field on `htmlNav`, keyed by spec and flow, set after the page loop of `addViewWith`, which is when the images exist. Rejected: a new parameter of `renderHTMLNav` because its callers and `docs-page-ux` (which edits that function) would all change; a field leaves the signature as it is.
- D3 The link text is fixed English, `Animated copy`, with no markup but the `<a>`. Rejected: an icon or a button because the page's hint and controls are being rearranged by `docs-page-ux`.

## Risks

- The overlap with `docs-page-ux` (it edits `docs_html.go`, still `planning` with 0 of 14 tasks done) → the edit is two small insertions in `renderHTMLNav` and `writeKindView` plus one field; `qrtx change sync-base` before the PR shows any conflict.
- A link on a view whose page is read from another folder (a copy of the HTML moved away) breaks → the link is relative to the page, as the wiki assets are; the page is written beside `anim/`.

PRs: one for the change

Deploy: n/a (a page gets one link; nothing persists and no other process reads the page)

Rollback: n/a (revert the commit; pages are written again by `docs gen`)

## Observed

- `src/core/docs_html.go:414-473` `renderHTMLNav` writes one `<section class="view">` per flow with `b.WriteString("</div></div>" + altBlock(flowAlt(s, f)))` after the diagram, then the card and the step panel; `writeKindView` (`:318-358`) does the same for a sequence and use case. Neither knows about images.
- `src/core/docs_gen.go:205-282` `addViewWith` builds `nav` only when `lim.targets != nil`, writes the Markdown loop (which calls `o.animate` and `o.animateSequence`, filling `o.Animations[path]`), and then renders `o.HTML[view+".html"]` with `renderHTMLNav(..., nav)`. So the images of the view exist when the HTML is rendered.
- `src/core/docs_anim.go` `animateWith` stores each image under `o.Animations[base+"."+format]` with `base` the asset path of the SVG (`generated/<prefix><id>__<flow>` for a flow, `generated/<prefix><id>` for a sequence), and `WriteDocsAnimations` writes them to `docs/generated/anim/<file name>`. The page `docs/generated/<view>.html` is in the folder above `anim/`, so the href is `anim/<file name>`.
- `src/core/docs_html.go:19` the policy is `default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:`; a link is not an image load, so it needs no change.
- `src/core/docs_links.go:278-282` `htmlNav` has `self`, `page` and `targets`; its methods start with a nil check (`find`), so a nil `nav` is allowed everywhere.
- `docs-page-ux`: `qrtx change status --change docs-page-ux` prints `planning`, `tasks_done: 0`, `tasks_total: 14` (run in this session), so nothing of it is merged or started.

## Assumptions

- The image a link points at is the first one named on the command line that was written for the view, as in the wiki page.
- A sequence view's image is written by the same run as its page, because both come from the same `docs gen` call.

## Non-goals

- Embedding an image in the page (the policy stays), a link on the architecture page, links to images found on disk (D1), and a link for use-case or C4 diagrams.

## Deferred

- None.

## Tasks

### Phase 1 The link accepted

- [x] 1.1 In `src/core/docs_links.go` Add the field `animLinks` to `htmlNav` (a map from the spec id and flow id joined by a slash, or the spec id alone for a sequence, to a file name) and a nil-safe method that returns the link markup or an empty string; in `src/core/docs_html.go` (Add `TestRenderHTMLAnimatedLink` in `src/core/docs_html_test.go`) write it at the end of a flow view and of a sequence view in `renderHTMLNav` and `writeKindView`; verify: `go test -run TestRenderHTMLAnimatedLink ./src/core`; covers S1,S3,S5,S6
- [x] 1.2 In `src/core/docs_gen.go` (Add `TestDocsGenHTMLAnimLink` in `src/core/docs_gen_test.go`) after the Markdown loop of `addViewWith` fill `animLinks` from `o.Animations` for the specs of the view (the first format of `o.animFormats` that was written), build the `htmlNav` when there are links and `lim.targets` is nil, and pass it to `renderHTMLNav`; verify: `go test -run TestDocsGenHTMLAnimLink ./src/core`; covers S2,S4,S5
- [x] 1.3 In `docs/diagrams.md` add one line on the link and Add the line to `changelog.d/docs-gif-html-link.md`; verify: `scripts/changelog-collect.sh --check`; covers S1

## Validate

- [x] V1.1 go test -run TestDocsGenHTMLAnimLink ./src/core and go test -run TestRenderHTMLAnimatedLink ./src/core and go test -run TestDocsGenNoGIFUnchanged ./src/core, covers S1,S2,S3,S4,S5,S6
- [x] V1.2 manual: run `qrtx docs gen --local-only --no-llm --gif` here, open one `docs/generated/*.html` in a browser, follow "Animated copy" and see the image open  (run: link rendered below the diagram, clicking it opened the 2220x1232 GIF over http)

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/docs-gif-html-link`, written with `/sdd-propose` and passed through `finish-propose` before any code.
- C2 Rule 2 → code, plan and archive land together; task 1.3 and `/sdd-archive` run on the same branch as `docs-gif-animation`.
- C3 Rule 3 → every Validate line and `verify:` names a `-run` filter and a package; none runs `go test ./...`.
- C4 Rule 4 → edits use the Edit tool and no task chains an edit with a test, commit or push.
- C5 Rule 5 → the golden test `TestDocsGenNoGIFUnchanged` may run long and goes in the background.
- C6 Rule 7 → the user asked for this follow-up and said not to open the PR yet; no push or PR is made.
- C7 Rule 9 → run `qrtx change sync-base` before any PR, since `docs-page-ux` edits `docs_html.go`.

## Review

- R1 Q1,Observed `docs/generated` `src/core/docs_report.go` and `src/core/docs_default.go` also read the HTML pages (the report lists them, the default-diagram step rewrites the `<body>` tag of `out.HTML`) → not a conflict because the link is inside a view's section and neither reads or rewrites section content; `WriteDocsHTMLNames` writes every page to `docs/generated`, the folder above `anim/`, so the relative href holds.
- R2 Q2,D1 `src/core/cli/docs.go` `reportAnimations` lists written images only → not a conflict because the link also uses only images of `o.Animations`, the same set the report lists.
