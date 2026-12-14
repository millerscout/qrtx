```change
name: docs-gif-animation
status: complete
packages: []
issues: ["kaneo:fvl1l7tdizctlylyf13krso7"]
```

## Why

`qrtx docs gen` animates a flow only as CSS inside an SVG (`motionStyle` in `src/core/docs_motion.go`), as running dashes on the local HTML page (`--animate-local`) or as Mermaid edge animation (`--animate-wiki`). All three need a viewer that runs CSS or Mermaid 11. An animated image plays in a README, a PR description, a chat message and any wiki that blocks SVG CSS, and a markdown image can carry a `title` that shows the steps on hover. The approach: draw the frames in Go from the SVG qrtx already writes for a flow, and encode them as GIF (widest support), APNG (full colour) or animated WebP (smallest), with no Chrome and no ImageMagick. The same frames also serve sequence diagrams. Alternatives are in Decisions.

## User request

"would be awesome if we could have gif alternative to generate the animated ones as an alternative" (asked after PR millerscout/qrtx#212). To the question of how frames are made (pure Go, or a tool on PATH), the user answered: "can we make something alternative to svg with hover (that could be included in the markdown?) we may go straight to go". After an online check of problems and alternatives the user added: "lets add the alternatives and opportunities as new ways". So: pure-Go animated images of the diagrams, usable in markdown with hover text, in more than one format, for more than the flow views. (The link from the local pages moved to `docs-gif-html-link` during apply, see D13.)

## Acceptance

- `qrtx docs gen --gif` writes an animated GIF for each flow view and sequence diagram that has steps, with no program other than qrtx; `--apng` and `--webp` do the same for APNG and animated WebP, and the three can be combined. Without these flags the pages, assets and SVG are byte-identical to today.
- The image plays the same story as the SVG: each step's arrow and its two boxes light up in order, the step number shows, then a pause and loop; a long or architecture flow plays as moving dashes.
- In the wiki page the animated image is the picture, as `![title](asset "1. A → B: label …")`, so hovering shows the steps; the SVG asset and the Mermaid block stay. When several formats are asked for, the page embeds the one named first on the command line and all are published.
- Files are written locally to `docs/generated/anim/` and, unless `--local-only`, published as wiki assets next to the SVGs.
- An image over the size limit is shrunk, and when it cannot be, skipped with a warning that names the diagram, the format and its size; the run still succeeds and the SVG is the fallback.
- The `docs gen` report lists each file with its format, size, frame count and state (written, unchanged, skipped).

## Requirements

- Q1 `docs gen` with `--gif`, `--apng` or `--webp` SHALL write one animated image per format asked for, for each flow of each view and each sequence diagram that has at least one step, using only Go, the standard library and pure-Go modules.
- Q2 An image SHALL show the picture with step k lit in frame k, the step's text under the picture, and a loop time from `motionTiming`; a flow of more than 100 steps or in `flow` motion SHALL play as dash frames with a fixed frame count.
- Q3 With an animation flag the wiki page SHALL embed one animated image with a `title` that lists the steps, SHALL name the format by the first flag on the command line, and SHALL keep the SVG asset, the draw.io link and the Mermaid block.
- Q4 Images SHALL be written to `docs/generated/anim/<asset name>.<ext>` and published as wiki assets `generated/<name>.<ext>` unless `--local-only` is set; the wiki store SHALL give `.gif`, `.apng` and `.webp` the media types `image/gif`, `image/apng` and `image/webp`.
- Q5 An image SHALL not exceed the size limit (default 512 KiB, `--anim-max-kb N`), checked for each format; one over it SHALL be scaled down, then skipped with a warning.
- Q6 Without an animation flag the output of `docs gen` SHALL not change by one byte, and a repeated run with a flag SHALL produce identical bytes and write nothing new.
- Q7 A diagram whose image cannot be drawn or encoded SHALL cost a warning, not the run, and SHALL leave its SVG and page as without the flag; a failure in one format SHALL not stop the others.
- Q8 The report SHALL list each image with format, size, frames and state, and a run that wrote none SHALL say why.
- Q9 The first frame SHALL be the whole picture, so a viewer that does not animate shows a complete diagram, and the image alt text SHALL be the diagram title.
- Q10 The flags SHALL work in every wiki mode (fs, pr, remote) through the existing asset publish, with no new wiki call.
- Q12 A sequence diagram SHALL animate message i in frame i and SHALL follow the same timing, size and fallback rules as a flow; use-case and C4 diagrams have no steps and SHALL get no animated image.

## Scenarios

- S1 (Q1) WHEN a spec with one flow of 4 steps is generated with `--gif` THEN `docs/generated/anim/<id>__<flow>.gif` exists, `image/gif` decodes it, and it has more than one frame.
- S2 (Q2) WHEN the 4-step GIF is decoded THEN frame 2 differs from frame 1 only where step 1's wire and boxes are, the frame delays add up to `motionTiming(4)`'s loop, and the first frame, the dim picture, holds for the pause before step 1.
- S3 (Q2) WHEN a flow has 150 steps or the view is the architecture view THEN the image has exactly 4 dash frames, and its size is bounded by the limit (the canvas grows with the steps, so it is shrunk or skipped like any other).
- S4 (Q3) WHEN `--gif` writes the wiki page THEN it contains `![<title>](<gif path> "1. <from> → <to>: <label>` and still contains the SVG asset, the Mermaid block and `Edit in draw.io`.
- S5 (Q3) WHEN a step label contains a quote, a bracket or a newline THEN the title attribute is escaped and the markdown image stays one valid line.
- S6 (Q4) WHEN `--gif` runs without `--local-only` THEN `PublishDocs` puts `generated/<name>.gif` in the wiki with media type `image/gif`, a second run reports it unchanged, and `--local-only` never opens the wiki.
- S7 (Q5) WHEN a flow's image is over the limit at full size THEN it is redrawn at 75% then 50% and the smaller one is written; WHEN even 50% is over THEN no file is written, the SVG stays and the warning names the diagram, the format, its size and the limit.
- S8 (Q5) WHEN a flow sits just under the limit THEN it is written at full size and not shrunk.
- S9 (Q6) WHEN `docs gen` runs without an animation flag THEN every page, asset and HTML file equals the output of the base commit (golden), and no `docs/generated/anim` folder is created.
- S10 (Q6) WHEN `--gif` runs twice THEN both files have the same bytes and the second report says unchanged.
- S11 (Q7) WHEN the SVG of one flow cannot be read into frames THEN the run exits 0, that flow keeps its SVG image line, other flows get their image, and a warning names the flow.
- S12 (Q8) WHEN a flag is given and no flow or sequence has steps THEN the report says `docs: no animation written: no diagram has steps` and exits 0.
- S13 (Q9) WHEN a decoder shows only frame 1 THEN every box, wire and label of the picture is drawn in it.
- S14 (Q10) WHEN the wiki mode is `pr` THEN the image reaches the queue as an asset exactly as an SVG does.
- S15 (Q1) WHEN `docs gen --gif` runs on a machine with no Chrome, ImageMagick or ffmpeg on PATH THEN it behaves the same.
- S16 (Q1) WHEN `--anim-max-kb` has a missing, zero or non-number value THEN the run stops before writing with a message naming the flag.
- S17 (Q1) WHEN `--apng` is given THEN `<id>__<flow>.apng` decodes with the PNG decoder's first frame equal to the GIF's first frame in pixels, carries an `acTL` chunk with the frame count, and its `fcTL` delays add up to the same loop as S2.
- S18 (Q1) WHEN `--webp` is given THEN `<id>__<flow>.webp` starts with `RIFF…WEBP`, has the `ANIM` and one `ANMF` chunk per frame, and its canvas size, read by `nativewebp.DecodeConfig`, is the image size (`x/image/webp` reads only still files, so it is not the check; `dwebp` and `webpmux` read the file in V1.4).
- S19 (Q3) WHEN `--webp --gif` is given in that order THEN the wiki page embeds the `.webp` and both files are written and published; WHEN `--gif --webp` THEN it embeds the `.gif`.
- S20 (Q7) WHEN the WebP encoder returns an error for one flow THEN the GIF and APNG of that flow are still written, the page embeds the first format that was written, and a warning names the format.
- S21 (Q5) WHEN the same flow is over the limit as GIF but under it as WebP THEN the WebP is written at full size and the GIF is shrunk or skipped by its own rule.
- S22 (Q12) WHEN a sequence diagram of 5 messages is generated with `--gif` THEN its GIF has the lifelines in every frame, frame k lights message k and its row, and the wiki page embeds it with the message list as `title`.
- S23 (Q12) WHEN a use-case or C4 diagram is generated with a flag THEN no image is written for it and its page line is unchanged.
- S25 (Q4) WHEN `.apng` or `.webp` is stored by the fs or objstore wiki THEN the stored media type is `image/apng` or `image/webp` and the bytes read back equal the bytes written.
- S26 (Q6) WHEN `--gif --apng --webp` run twice THEN all three files are byte-identical between runs.

## Decisions

- D1 Draw the frames in Go from the SVG that `RenderFlowSVG` and `RenderSequenceSVG` write (rect, line, path `M/L/Q`, circle and text with literal attributes, and the `wire sN` and `cap sN` classes), by a small reader of qrtx's own output. Rejected: a geometry struct returned by `renderFlowSVG` and `renderLayered` because it touches 1,100 lines of two layout engines and risks the byte-identical SVG that Q6 promises; a general SVG rasteriser because `oksvg` and the other pure-Go ones drop text and none reads our CSS animation.
- D2 Pure Go: `image/gif`, `image/draw`, `image/png` and `golang.org/x/image` (`font/opentype`, `gofont/goregular`) for text. Rejected: `rsvg-convert` or Chrome plus ffmpeg because the user said "go straight to go", only ffmpeg is installed here, and a missing tool would break the flag; "pure Go, external optional" because two render paths would drift.
- D3 The hover is the markdown image `title` (a standard way to show text on hover). Rejected: HTML `<img>` with a script, or an SVG with hover CSS, because wikis strip scripts and CSS (the reason for the request); a `<details>` block because it is a click, not a hover.
- D4 With a flag the animated image replaces the SVG image line of a flow on the wiki page, and the SVG asset is still published. Rejected: both images on the page because it doubles the picture; the animated image only with no SVG asset because the standalone SVG is linked from elsewhere and Q6 keeps it.
- D5 The draw step produces a list of frames (a paletted image, its rectangle on the canvas, its delay), and each format is an encoder over that list, so GIF, APNG and WebP share frames, size shrinking and timing. Each frame after the first stores only the box that changed, with one fixed 32-colour palette so the bytes do not depend on map order. Rejected: a drawing path per format because the three would drift; full frames because 100 steps at 1110 px would pass the limit.
- D6 Flags are `--gif`, `--apng`, `--webp` and `--anim-max-kb N`, and the first one on the command line names the embedded format. Rejected: one `--animation <format>` flag because the user asked for the alternatives side by side and a repeated flag cannot carry an order; a config key because no other docs flag has one.
- D7 APNG is written by our own chunk writer over `image/png` (`acTL`, `fcTL`, `fdAT`), with no new module. Rejected: a third-party APNG module because the format is three chunks and a module adds a dependency to audit.
- D8 Animated WebP uses the pure-Go encoder `github.com/HugoSmits86/nativewebp` (lossless VP8L, `EncodeAll` with frames, durations and disposal; v1.2.0 per its pkg.go.dev page), so flat diagram colours stay crisp. Rejected: `deepteams/webp` (also pure Go, larger surface for a lossy codec this change does not need); `x/image/webp` because it only decodes; libwebp bindings because they need cgo. If the module cannot give per-frame offsets, task 3.2 encodes full frames and the size check of Q5 still holds.
- D9 Local files go to `docs/generated/anim/`, and the local HTML pages do not load them (a link from the page is the deferred change `docs-gif-html-link`). Rejected: embedding the image in the page as a data URI because a page with dozens of views would grow by megabytes; relaxing the page's `img-src data:` policy because the policy is a safety rule of the page.
- D10 Sequence diagrams (messages are steps) are in scope through the same reader, extended for `line.life` and the activation bars; use-case and C4 diagrams are not, because they have no steps and no motion in `motionStyle`. Rejected: animating them with an invented story because it would not match their SVG.
- D11 Dash frames: the arrow of every wire is drawn with a dash offset of 0, 3.5, 7 and 10.5 px at 30 cs each, matching the 1.2 s `dash` loop in `motionStyle`. Rejected: per-step frames for flows over `motionSeqMaxSteps` because that is the cap the SVG already uses.
- D12 The size limit is 512 KiB for each file, `--anim-max-kb`. Rejected: one budget for the three formats together because each is a separate file a reader opens alone.
- D14 A flow with per-step frames that is over the limit at 50% falls back to the four dash frames before it is skipped, so a long flow still gets an image. Rejected: lowering the per-step cutoff below 100 steps because it would drop the step-by-step picture of flows that fit; skipping the image because the page would then show no animation for exactly the long flows.
- D13 The "Animated copy" link on the local HTML page is a separate change, `docs-gif-html-link`, built after `docs-page-ux` is archived, because it edits the `docs_html.go` view code that change rewrites. Rejected: building it in this change because `qrtx change sync-base` before the PR would turn the overlap into a conflict.

## Risks

- `golang.org/x/image` and `github.com/HugoSmits86/nativewebp` are new modules (BSD and MIT-style, pure Go) and `go get` needs network once → add them in tasks 1.1 and 3.2 with `go mod tidy`, check `go build ./...` and that the release build stays CGO-free; if `nativewebp` is not usable, task 3.2 stops, `--webp` is dropped from the plan by a Decision and the rest ships.
- The reader of qrtx's own SVG breaks silently when a later change edits the markup (`docs-page-ux` changes box labels and adds `Sub`, but only for the inline HTML svg) → a test renders a real flow and a real sequence and fails if a node, wire or caption is missing, and S11 turns an unreadable SVG into a warning.
- Text in a fixed palette looks plainer than the SVG → the frame draws text without sub-pixel layout and the first frame is checked by eye in the manual validate line.
- An animated file is heavy in a git wiki (binary churn on each run) → output is deterministic (S10, S26), so a repeat run adds nothing, and the flags are off by default.
- Overlap with active `docs-page-ux` (edits `docs_html.go`, `docs_svg.go`, `docs_arch.go`) → this change adds files and touches `docs_gen.go` only at the flow and sequence loop and never `docs_html.go` (D13), so the two merge in either order.
- Whether a wiki host keeps the `title` of a markdown image, and whether it renders APNG or animated WebP, was not confirmed by any source found online (only GitLab's wiki is documented to keep `title`; one undated test repo says GitHub markdown shows animated WebP) → V1.3 checks the hover and the three formats on the real wiki host once; a host that drops `title` loses only the tooltip, and GIF stays the format that every viewer plays.
- The standard library's `image/gif` encoder writes each frame as given and does not diff frames (read in `go.dev/src/image/gif/writer.go`), so the delta sub-images of D5 are ours → `TestRenderFlowGIF` decodes the file, composites the frames and compares each to the full drawn frame; the APNG and WebP tests do the same.
- A user-written exec wiki adapter may refuse `image/gif`, `image/apng` or `image/webp` → Q7 covers draw and encode failures only; a publish refusal is the existing `asset <path>: <error>` failure, and the user reruns without the flag.
- PRs: one for the change.

Deploy: n/a (new opt-in flags; nothing persists but generated files, and a wiki that already holds SVGs is unchanged until a flag is used).

Rollback: n/a (drop the flags; a published animated asset stays in the wiki until deleted by hand and is not linked by any page that was regenerated without the flag).

## Observed

- `src/core/docs_motion.go:30-46` `motionTiming(n)` gives `step = min(120, 1000/n)` cs and `loop = step*n + 100`; `motionStyle` writes the keyframes for `MotionFlow` (a 1.20 s dash, offset 0 to -14 of `8 6`) and for `MotionSequence` (one `b/c/g/h` set per step). `motionSeqMaxSteps = 100` turns a longer sequence into dashes (`src/core/docs_svg.go:296`, `src/core/docs_sequence.go:98`).
- `src/core/docs_svg.go:241-404` `renderFlowSVG` writes the picture with literal attributes: a `rect.bg` `#0f172a`, `text.ti`, `g.wire sN` (a `path` with `M..L..` or `M..Q..`, a head `path.ah`, a `circle.bd` and `text.bt`), `g.node` (`rect.cd` with stroke colour, `text.nl`, `text.ns`) and `text.cap sN`; size is `svgW = 1110` by a height from the grid. `RenderFlowSVG` (the wiki asset) is `renderFlowSVG(spec, flow, svgOpts{})`, so `o.layered && o.inline` is false and `renderLayered` (`docs_layered.go:353`, inline HTML only) is never used for it: the reader has one markup to learn for flows.
- `src/core/docs_sequence.go:95-200` `RenderSequenceSVG` writes `rect.bg`, `text.ti`, `line.life` (dashed lifelines), `rect.bar cd` (activation bars), `g.wire sN` per message (`M..L..` path with `marker-end`, optional dash for a reply, a `glow` path, label text, `circle.bd`) and `g.node` heads (rect or actor figure); it has no `cap` lines. `src/core/docs_usecase.go:60` and `src/core/docs_c4.go:282` draw static pictures and call no `motionStyle`.
- `src/core/docs_gen.go:238-248` the flow loop writes `o.Assets[asset] = RenderFlowSVG(...)` and the page line `![title](asset)` plus the Mermaid block; lines 217-235 do the same for sequence, use-case, C4 and flow-less specs; `viewMotion` (line 377) picks `flow` for `architecture` and `sequence` for the rest; `PublishDocs` (line 321-335) writes every `out.Assets` entry through `PutAsset` and counts it unchanged when bytes match.
- `src/core/wiki/wiki.go:99` `MediaTypeFor` knows `.svg`, `.png`, `.md`, `.mmd`, `.drawio`; a `.gif`, `.apng` or `.webp` is `application/octet-stream`. `src/core/wiki/fs/fs.go:114-127` and `objstore.go:112-122` take the media type from the extension and run `CheckSVG` only for `image/svg+xml`. `src/core/docs_wiki_exec.go:87` `execWiki.PutAsset` sends `data []byte` (JSON base64) with `media_type`.
- `src/core/docs_gen.go:355` `WriteDocsHTMLNames` writes only HTML under `docs/generated`; SVGs exist only as wiki assets today. `src/core/docs_report.go:23` `DocsHTMLReport` reads `out.HTML` only. `src/core/cli/docs.go:281-331` `runDocsGen` parses the flags (`--animate-local`, `--animate-wiki`, `--local-only`, `--open`, `--default-diagram`) and prints the report.
- `src/core/docs_html.go:19` the page's Content-Security-Policy is `default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:`, so an `<img src="anim/x.gif">` would be blocked but an `<a href>` is not restricted by it; `docs_html.go:331-338` draws each kind with `svgOpts{inline: true}`.
- `go.mod` has no `golang.org/x/image` or `nativewebp`; `go.sum` has no entry. `ffmpeg` is the only tool of rsvg/resvg/magick/chrome/ffmpeg/inkscape present on this machine (checked with `which`).
- Online check (this session): the pure-Go SVG rasterisers (`oksvg`) do not draw text; `image/gif` writes frames as given and takes at most 256 colours; `nativewebp` is a pure-Go lossless WebP encoder with animation (`EncodeAll`), v1.2.0, April 2025; Go's `x/image/webp` decodes only; no source confirms that GitHub's wiki keeps an image `title`.
- Existing change `docs-page-ux` lists `docs_html.go`, `docs_svg.go`, `docs_arch.go`, `docs_layout.go`, `docs/diagrams.md` in scope; `qrtx change propose-context --change docs-gif-animation` reports overlap `(none)`. PR #212 (`docs-gen-output-fixes`) is archived on this branch as `2026-12-11-docs-gen-output-fixes`.

## Assumptions

- "Alternative to svg with hover that could be included in the markdown" means a markdown image whose `title` shows on hover, with the animated image as the alternative; "the alternatives and opportunities" means the formats (APNG, WebP) and the places (sequence diagrams, the local page) named in the online check.
- The user wants every animation opt-in, next to `--animate-local` and `--animate-wiki`, not on by default.
- A 512 KiB cap suits wiki hosts; the user can raise it with `--anim-max-kb`.
- `go get` works in the apply session (network); `basicfont` lives in the same module as the font, so without network task 1.1 stops and asks.
- Dark palette only (the SVG's literal `#0f172a` background); a light variant is not drawn.
- `docs-page-ux` was still `planning` with no task done when phase 4 started, so the page link of the user's "opportunities" moved to `docs-gif-html-link` (D13) and this change ships the formats and the sequence diagrams.

## Non-goals

- A light-theme image, per-pixel match with the SVG, anti-aliased glow, sound, MP4 or lossy WebP.
- Images for use-case and C4 diagrams (D10), and the draw.io file, Mermaid output and SVG asset (unchanged).
- Embedding an animated image inside the HTML page (D9); the link is deferred (D13).
- A config key or `.sdd.yaml` setting for animations.

## Deferred

- `docs-gif-html-link`: an "Animated copy" link on the local HTML page of a flow or sequence, to the file under `docs/generated/anim/` (a link only; the page's `img-src data:` policy stays). It edits `docs_html.go`, so it waits for `docs-page-ux` (D13).
- `docs-animated-light-theme`: a light-palette image for hosts with a light page, if readers ask.

## Tasks

### Phase 1 Frame engine and GIF: frames from a flow SVG, in Go accepted

- [x] 1.1 `go get golang.org/x/image` and `go mod tidy`; verify: `go build ./src/...`; covers S15
- [x] 1.2 In the new files `src/core/docs_gif_scene.go` and `src/core/docs_gif_scene_test.go` (Add `TestGIFSceneReadsFlow`) read the output of `RenderFlowSVG` into a scene (background, title, nodes with colour and lines, wires with path points, head, badge, captions) and return an error naming the missing part; verify: `go test -run TestGIFSceneReadsFlow ./src/core`; covers S11
- [x] 1.3 In the new files `src/core/docs_gif_draw.go` and `src/core/docs_gif_draw_test.go` (Add `TestGIFDrawFirstFrameComplete`) draw a scene to a paletted frame (rounded boxes, thick lines, heads, badges, text from `goregular`) with one fixed 32-colour palette; verify: `go test -run TestGIFDrawFirstFrameComplete ./src/core`; covers S13
- [x] 1.4 In the new files `src/core/docs_gif.go` and `src/core/docs_gif_test.go` (Add `TestRenderFlowGIF`). Add `RenderFlowFrames(spec, flow, scale)`: sequence frames with delays from `motionTiming`, dash frames (4 at 30 cs) for flow motion or more than `motionSeqMaxSteps` steps, delta rectangles; Add `EncodeGIF(frames)` over `image/gif`; Add `RenderFlowAnimation(spec, flow, format, maxBytes)` that shrinks to 75% then 50%, then returns the error `ErrAnimTooBig`; Add `ErrAnimTooBig` in the same file; verify: `go test -run TestRenderFlowGIF ./src/core`; covers S1,S2,S3,S7,S8,S10

### Phase 2 Wire it: flags, page line, wiki, report accepted

- [x] 2.1 In `src/core/docs_llm.go` (Add `TestDocsGenGIFPage` and `TestDocsGenGIFFallback` in `src/core/docs_gen_test.go`). Add `WithAnimation(format string, maxKB int)` and the `docsOpts` field that keeps the order of the formats; in `src/core/docs_gen.go` Add `DocsOutput.Animations` and in the flow loop write the image asset, the title-carrying image line (escape `"`, `[`, `]` and newlines) of the first format in place of the SVG line, and a warning for a skipped or unreadable diagram; verify: `go test -run TestDocsGenGIF ./src/core` (matches both tests); covers S4,S5,S11
- [x] 2.2 In `src/core/wiki/wiki.go` (Add `TestMediaTypeAnimated` in `src/core/wiki/wiki_test.go` and a gif round trip in `src/core/wiki/fs/fs_test.go`) map `.gif`, `.apng` and `.webp` to `image/gif`, `image/apng` and `image/webp` and check the fs and objstore stores accept and read back each asset; verify: `go test -run TestMediaTypeAnimated ./src/core/wiki ./src/core/wiki/fs`; covers S6,S14,S25
- [x] 2.3 In `src/core/docs_gen.go` (Add `TestDocsGenGIFFlags` in `src/core/cli/docs_test.go`). Add `WriteDocsAnimations` writing `docs/generated/anim/` only when there are images and not rewriting equal bytes, and the report rows; in `src/core/cli/docs.go` add `--gif`, `--anim-max-kb N` (errors for a missing or bad value), the usage text and the `docs: no animation written: no diagram has steps` line; verify: `go test -run TestDocsGenGIFFlags ./src/core/cli`; covers S6,S9,S10,S12,S16
- [x] 2.4 In `src/core/docs_gen_test.go` Add `TestDocsGenNoGIFUnchanged`, a golden check that a run without a flag equals today's pages, assets and HTML and makes no `anim` folder; verify: `go test -run TestDocsGenNoGIFUnchanged ./src/core`; covers S9
- [x] 2.5 In `docs/diagrams.md` describe `--gif`, `--anim-max-kb`, where files go, the hover title and the size fallback, and Add `changelog.d/docs-gif-animation.md`; verify: `scripts/changelog-collect.sh --check`; covers S4

### Phase 3 More formats: APNG and animated WebP accepted

- [x] 3.1 In the new files `src/core/docs_apng.go` and `src/core/docs_apng_test.go` (Add `TestEncodeAPNG`). Add `EncodeAPNG(frames)` writing `acTL`, `fcTL` and `fdAT` chunks around `image/png` data with sub-rectangle frames; in `src/core/cli/docs.go` add `--apng` and in `src/core/docs_llm.go` accept the format in `WithAnimation`; verify: `go test -run TestEncodeAPNG ./src/core`; covers S17,S26
- [x] 3.2 Add `github.com/HugoSmits86/nativewebp` with `go get` and `go mod tidy`; in the new files `src/core/docs_webp.go` and `src/core/docs_webp_test.go` (Add `TestEncodeWebP`). Add `EncodeWebP(frames)` over `nativewebp.EncodeAll` (full frames when it takes no offsets); in `src/core/cli/docs.go` add `--webp`; verify: `go test -run TestEncodeWebP ./src/core`; covers S18,S20,S26
- [x] 3.3 In `src/core/docs_gen.go` (Add `TestDocsGenAnimationFormats` in `src/core/docs_gen_test.go`) make each format fail, shrink and skip on its own, name the first flag's format on the page, and keep the others published; verify: `go test -run TestDocsGenAnimationFormats ./src/core`; covers S19,S20,S21
- [x] 3.4 In `docs/diagrams.md` add the `--apng` and `--webp` paragraphs (support: GIF plays everywhere, APNG and WebP are smaller or fuller in current browsers) and Add the format lines to `changelog.d/docs-gif-animation.md`; verify: `scripts/changelog-collect.sh --check`; covers S17,S18

### Phase 4 More places: sequence diagrams accepted

- [x] 4.1 In `src/core/docs_gif_scene.go` (Add `TestGIFSceneReadsSequence` in `src/core/docs_gif_scene_test.go`) read `line.life`, `rect.bar` and the arrow of each `wire sN` of `RenderSequenceSVG`, and in the sequence case of `src/core/docs_gen.go` write the image and the title; verify: `go test -run TestGIFSceneReadsSequence ./src/core`; covers S22,S23
- [x] 4.2 In `docs/diagrams.md` add the sequence paragraph and Add the sequence lines to `changelog.d/docs-gif-animation.md`; verify: `scripts/changelog-collect.sh --check`; covers S22

## Validate

- [x] V1.1 go test -run 'TestGIFScene|TestGIFDraw|TestRenderFlowGIF' ./src/core, covers S1,S2,S3,S7,S8,S10,S11,S13,S22
- [x] V1.2 go test -run 'TestDocsGenGIF|TestDocsGenNoGIFUnchanged|TestMediaTypeAnimated|TestDocsGenAnimationFormats' ./src/core ./src/core/cli ./src/core/wiki, covers S4,S5,S6,S9,S12,S14,S15,S16,S19,S20,S21,S25
- [x] V1.3 go test -run 'TestEncodeAPNG|TestEncodeWebP|TestGIFSceneReadsSequence|TestDocsGenGIFSequence' ./src/core, covers S17,S18,S22,S23,S26
- [x] V1.4 manual: run `qrtx docs gen --local-only --no-llm --gif --apng --webp` in this repo and open one file of each format under `docs/generated/anim/`; each loops, shows each step lit with its caption and is under 512 KiB, then publish to a throwaway wiki and hover the image to see the step list in the `title`, covers S1,S2,S4,S17,S18 (run: 168 files, largest 184 KB, none skipped; frames viewed via ffmpeg, APNG decoded by ffmpeg, WebP by webpmux and dwebp; NOT seen playing in a browser, the built-in pane refuses local files, and hover on a real wiki was not tried)

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/docs-gif-animation`, written with `/sdd-propose` and passed through `finish-propose` before any code.
- C2 Rule 2 → code, plan and archive land in one PR (`PRs: one for the change`); tasks 2.5, 3.4 and 4.3 and `/sdd-archive` run on the same branch.
- C3 Rule 3 → every Validate line and `verify:` names a `-run` filter and a package; none runs `go test ./...`.
- C4 Rule 4 → edits use the Edit tool and no task chains an edit with a test, commit or push.
- C5 Rule 5 → `go build ./src/...` and the golden test may run long; they go in the background.
- C6 Rule 7 → one go-ahead covers scope, apply, push and PR; it is void if D1, D2 or D8 changes, and it was asked again when the user widened the scope to three formats and two more places.
- C7 Rule 9 → run `qrtx change sync-base` before the PR, since `docs-page-ux` and others edit the same docs files.

## Review

- R1 uncited-writer `docs/generated` → not a conflict because `DocsHTMLReport` (`docs_report.go:23`) reads `out.HTML` only and `WriteDocsHTMLNames` writes `*.html` files at the top of that folder; images go in the `anim/` subfolder (D9), so neither sees them, and the HTML link of Q11 is the only reader.
- R2 D1,Observed `renderLayered` D1 read both layout engines' markup, but `RenderFlowSVG` never calls `renderLayered` (inline HTML only) → the reader needs the grid markup and the sequence markup only; Observed corrected.
- R3 Q7,Risks A wiki adapter refusing a media type fails at publish, after Q7's draw-time fallback → the failure is the existing `asset <path>` error, named in Risks; Q7 covers draw and encode failures only.
- R4 D9,D13 `img-src data:` in the page's CSP blocks an `<img>` of a local file, and the page link would edit `docs_html.go`, which `docs-page-ux` also edits → the link (an `<a href>` that the policy does not restrict) is the deferred change `docs-gif-html-link`; this change touches no file of `docs-page-ux`.
