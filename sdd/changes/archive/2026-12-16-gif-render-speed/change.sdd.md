```change
name: gif-render-speed
status: complete
packages: []
```

## Why

The animated diagram images added in #213 (GIF, APNG, WebP) are slow to draw. `qrtx docs gen` pays that for every animated diagram, and the animation tests alone take about 190 seconds of the roughly 203 second `src/core` run on every pull request; under `-race` they pushed the package past Go's ten minute limit (fixed separately in #219 by running `-race` only where goroutines live). A CPU profile shows where the time goes: about half in `(*gifDraw).rect`, which asks `inRR` (the rounded-corner test) for every pixel of every rectangle, a sixth in `color.Palette.Index` (a nearest-colour search per pixel in the text path), and a seventh in the GIF compressor. Approach: make the drawing cheaper without changing a single output pixel: fill each rectangle by rows (a whole row inside the straight part, a computed span in the corner rows) instead of asking every pixel, and remember palette lookups for the frame being drawn. The pictures and the encoded files stay byte for byte the same, which the plan proves by pinning the frames before touching the code.

## User request

"optimize the GIF renderer". Context from this session: the animated diagram images (GIF, APNG, WebP) added in #213 make `qrtx docs gen` slow, and their tests alone take about 190 seconds of the roughly 203 second `src/core` run on every PR (`TestDocsGenAnimationFormats` 87s, `TestDocsGenHTMLAnimLink` 25s, `TestDocsGenGIFFallback` 24s without `-race`). A CPU profile of `TestDocsGenGIFFallback` (`go test ./src/core -run 'TestDocsGenGIFFallback$' -cpuprofile`) showed 47% of the time in `(*gifDraw).rect` in `src/core/docs_gif_draw.go` (the rounded-corner test `inRR` on every pixel of every rectangle), 16% in `color.Palette.Index`, and 14% in the GIF compressor. The user answered that the output bytes must stay identical to today's.

## Acceptance

- `qrtx docs gen` with animated diagrams takes visibly less time than before, and `BenchmarkFramesFromSVG` (added here, run before and after on the same machine) shows the drawing faster, with a target of 1.5 times; the two numbers are written in the changelog fragment, and when the ratio is under 1.5 the apply stops and asks the user whether to ship it with the measured ratio.
- The images it writes are byte for byte the same as before: the frames of the fixtures (pixels, boxes, delays, palette) equal values pinned before the speedup, and so do the GIF, APNG and WebP encoded from them.
- `rect` draws exactly the same pixels as the old per-pixel loop for any rectangle, radius and stroke width, including degenerate ones and ones that hang off the image.
- The drawing code still starts no goroutine and shares no state between renders, so the `race` job's reach is unchanged.

## Requirements

- Q1 The renderer SHALL produce, for every input, the same frames (pixels, boxes, delays and palette) as before, so the encoded GIF, APNG and WebP bytes do not change.
- Q2 `rect` SHALL set exactly the pixels the per-pixel `inRR` loop sets, for any position, size, radius and stroke width, including zero or negative sizes, a radius larger than half a side, a stroke wider than the rectangle, and a rectangle partly or wholly off the image.
- Q3 Drawing a frame SHALL be measurably faster on the animation fixtures, with the speedup measured and recorded.
- Q4 Anything the renderer remembers between pixels (palette lookups) SHALL live in the per-frame drawing state, never in a package variable, so two renders with different palettes in one process cannot see each other's values and no goroutine is needed.

## Scenarios

- S1 (Q1) WHEN the pinned fixtures (a four step flow, a dash flow of 150 steps, a sequence diagram, each at 100% and 50%) are drawn THEN every frame's rectangle, pixels and delay and the palette equal the values pinned from the code before this change, and the GIF, APNG and WebP encoded from them equal what the old code encoded.
- S2 (Q2) WHEN `rect` is called with a few thousand seeded random rectangles (position, size, radius, fill, stroke, stroke width 0 to 9, some off the image) THEN the image it draws equals the image the old per-pixel loop draws.
- S3 (Q2) WHEN `rect` gets a width or height of zero or less (a zero size rectangle with a stroke of 2 or more still draws its outline), a negative radius (the old loop treats it as the whole box), a radius larger than half a side, a stroke wider than the rectangle (the inner shape is then empty and subtracts nothing), or a rectangle hanging off any edge of the image THEN it writes the same pixels as the old loop and does not panic.
- S4 (Q3) WHEN `go test ./src/core -run '^$' -bench BenchmarkFramesFromSVG` runs before and after the change on one machine THEN the time per drawing drops by the ratio the changelog fragment records, with 1.5 as the target (a lower ratio goes to the user, task 3.1).
- S5 (Q4) WHEN one render with palette A, then one with palette B, then one with palette A again run in one process THEN the third equals the first and the second equals its own pinned frames, so no lookup leaks between renders.

## Decisions

- D1 The output stays byte for byte identical (the user's answer). Rejected: drawing frames in parallel goroutines and picking the size scale instead of trying 200%, 150%, 100% in turn, because those change what is written or add concurrency the user did not choose, and the images committed in people's repositories would change on the next docs gen.
- D2 Pin the frames the renderer produces (pixels, boxes, delays, palette), plus one encoded hash per encoder (GIF, APNG, WebP) of the four step flow, taken the same way, so S1 can be checked for all three. Rejected: pinning only the encoded files, because a Go or `nativewebp` upgrade can change codec bytes with no change to the renderer, and the pin would fail for the wrong reason.
- D3 Keep the old per-pixel `rect` as a reference inside the test file and compare it with the new one over seeded random inputs. Rejected: relying on the golden fixtures alone, because they hit only a handful of radius and stroke combinations.
- D4 `rect` finds the row spans with the same integer inequality `inRR` uses, so corners stay exactly the same pixels. Rejected: a different circle algorithm or anti-aliased corners, because every corner pixel would change.
- D5 The palette lookup memo is a `draw.Image` wrapper around `d.img` that `text` passes to `font.Drawer` as `Dst` (`At`, `Bounds` and `ColorModel` delegate to the image; `Set` looks the colour up in a map keyed on its `RGBA()` four values, filled by the same `Palette.Index` call), with the map created in `newGIFDraw` so it is per frame; it is kept only if the benchmark shows it pays and the pinned frames still match. The memo in `col` is not the target: `col` only falls back to `Palette.Index` for colours missing from `pal.idx`, and text pixels never reach it (the Go standard library takes the generic `At`/`Set` loop for `Over` with an alpha mask, and `Paletted.Set` calls `Palette.Index` per pixel). Rejected: a package-level cache, because it would be shared between renders and goroutines (Q4) and could return a lookup made for another palette.
- D6 Reusing the unchanged layer across frames (draw the picture once, copy it and add only the lit parts) is not done here. Rejected: doing it in this change because `frame` draws elements in z-order interleaved with the state-dependent ones, so it needs its own analysis and its own pin.

## Risks

- Drawing order matters (a later element overwrites an earlier one) → `rect` keeps painting fill before stroke, in the same row-major order within a call, and the pinned frames catch any change.
- The pinned values could be taken from already-changed code → task 1.1 pins them in a commit before any change to `docs_gif_draw.go`, and its verify line names that commit's state.
- Benchmark numbers are noisy on a loaded machine → record the median of five runs (`-count 5`) and say the machine in the fragment; a test never asserts a time.
- A speedup that hides a different result for r larger than the rectangle → S2 and S3 test exactly that against the reference.
- Go or library upgrades change how the text path rasterizes → the pin is of today's output with today's `go.mod`; a pin that fails after an upgrade is a signal to look, and the fixtures and pins live in one test file.

PRs: one for the change

Deploy: n/a (nothing persists and the output is unchanged; the new code is drawing code only).

Rollback: n/a (nothing persists; revert the commit and the pictures are the same as before).

## Observed

- `src/core/docs_gif_draw.go:321` `(*gifDraw).rect` fills with `for py … for px … if inRR(px, py, x, y, w, h, r) { d.set(...) }` over the whole rectangle, then the stroke ring with two `inRR` calls per pixel over the outer box (lines 321 to 341). `inRR` (line 300) clips `r` to half the shorter side, moves the point to the nearest corner centre and compares squared distances.
- `src/core/docs_gif_draw.go:210` `set` tests `image.Pt(x, y).In(d.img.Rect)` before every `SetColorIndex`; `disc` (line 216) and `polyline` call it per pixel; `col` (line 200) falls back to `d.pal.pal.Index(c)` when the hex is not in `d.pal.idx`; `text` (line 393) draws with `font.Drawer` onto the paletted image, which calls `Palette.Index` per covered pixel.
- `src/core/docs_gif.go:76` `framesFromSVG` makes a new `gifDraw` per frame and redraws the whole scene (`frame`, line 448), then `diffBox` cuts the box that differs from the frame before. `renderAnimation` (line 233) tries `animScales` 200, 150, 100, 75, 50 in turn when a size limit is set.
- Profile, `go test ./src/core -run 'TestDocsGenGIFFallback$' -count=1 -cpuprofile gif.prof -v`, 31.8 s: `inRR` 3.70 s flat, `(*gifDraw).rect` 7.51 s cumulative (47%), `color.Palette.Index` 2.27 s flat, `compress/lzw.(*Writer).Write` 2.04 s, `image/draw.DrawMask` 3.14 s cumulative.
- Test times without `-race` (`core.test -test.v`, whole `src/core` package): `TestDocsGenAnimationFormats` 87.3 s, `TestDocsGenHTMLAnimLink` 24.8 s, `TestDocsGenGIFFallback` 24.4 s, `TestRenderFlowGIFShrink` 11.1 s, `TestDocsGenGIFSequence` 9.7 s, `TestDocsGenGIFWriteTwice` 9.4 s, `TestDocsGenGIFPage` 8.1 s.
- The fixtures exist: `gifTestSpec(n)` in `src/core/docs_gif_scene_test.go:12`; `TestRenderFlowGIFDeterministic` (`src/core/docs_gif_test.go:91`) only compares two runs with each other, so nothing today pins the pixels.
- The renderer uses no goroutine; the only shared state is `gifFonts` behind a `sync.Once` (`src/core/docs_gif_draw.go:173`).
- Baseline of `BenchmarkFramesFromSVG` (unmodified code, Apple M1 Max, the machine busy with other work, load average 7 to 12): 169, 181, 183, 194 and 240 ms/op, median 183 ms/op, 11.7 MB/op, 89 806 allocs/op.
- After the row based `rect` (tasks 2.1 and 2.2) the CPU profile of the benchmark showed `rect` at 4.5% (from 47%) and the text path at 72%, of which `color.Palette.Index` through `Paletted.SetRGBA64` was 50%. So task 2.3 is skipped: `set` and its callers (`disc`, `polyline`, `fillPoly`) do not appear among the top 20 entries of the profile, under the plan's 5% line.
- After the palette memo (task 2.4, `memoPaletted` and `palMemo` in `src/core/docs_gif_draw.go`): 90.7 ms/op, 11.3 MB/op, 20 991 allocs/op in a quiet run. The pinned frames and the encoded hashes did not change at any step.
- A/B on one machine, the unmodified test binary and the new one alternated six times each (`-test.bench BenchmarkFramesFromSVG -test.benchtime 10x`): wall time per drawing median 373 ms before and 74 ms after (about 5 times, noisy because the machine was loaded), CPU time of the whole run 2.12 s before and 0.56 s after (3.8 times, steady: 2.11 to 2.16 against 0.55 to 0.58). The target of 1.5 is met either way.
- The same A/B on five docs gen tests (`TestDocsGenGIFFallback`, `TestDocsGenGIFPage`, `TestDocsGenGIFSequence`, `TestDocsGenGIFWriteTwice`, `TestRenderFlowGIFShrink`): CPU time 45.6 s before and 16.1 s after (2.8 times); the encoders, which this change leaves alone, are what is left. Wall time of the whole animation set (about 230 s while the machine was busy) is not a fair measure: `TestDocsGenAnimationFormats` used 44 s of CPU in 197 s of wall time, and 55% of that CPU is `EncodeWebP` and 20% `EncodeAPNG` (deferred as `webp-frame-prep`).
- Found by CI after the PR opened: the encoded APNG differs between the Go 1.24 jobs and the latest Go (`image/png` deflates through `compress/flate`, whose output changed between versions), though the frames, the GIF and the WebP are identical on both. So S1 and D2 pin the encoded GIF and WebP only, and the APNG is covered by the pinned frames it is given and by `TestEncodeAPNG`; the APNG hash was removed from `TestGIFFramesPinned`.

## Assumptions

- Drawing is deterministic for a given SVG and percent (the existing determinism test relies on it), so frames pinned today can be compared exactly after.
- The `rect` calls dominate because the scene has a few large rectangles (the background and the groups), so a row fill removes most of the 47% (assumption; the benchmark confirms or refutes it, and the plan's target is 1.5 times, not a promise).
- `Palette.Index` is deterministic, so remembering its answer for one colour returns what the call would.

## Non-goals

- Drawing frames in parallel, predicting the size scale, changing the encoders or the compressor (`compress/lzw` stays), changing the SVG reader or the scene, and any change to what the images look like.
- Speeding up anything outside the animation drawing.

## Deferred

- `gif-static-layer`: draw the part of the picture that does not change once and copy it into each frame (D6).
- `webp-frame-prep`: found while measuring (profile of `TestDocsGenAnimationFormats`, 40 s of CPU: `EncodeWebP` 55%, of which about a third is `draw.Draw` between two paletted images in `src/core/docs_webp.go`, which converts every pixel through the palette search; `EncodeAPNG` 20%). A straight row copy is exact when the palette has no duplicate colours, which the code can check; it is out of this change because the Non-goals leave the encoders alone.
- `gif-size-ladder`: avoid drawing the 200% and 150% sizes in full when the size limit is certain to reject them.

## Tasks

### Phase pin-output
{: id="phase-01" status="accepted" file="phases/01-pin-output.md"}

### Phase faster-drawing
{: id="phase-02" status="accepted" file="phases/02-faster-drawing.md"}

### Phase measure-and-ship
{: id="phase-03" status="accepted" file="phases/03-measure-and-ship.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestGIFFramesPinned' -count=1` covers S1,S5
- [x] V1.2 `go test ./src/core -run 'TestGIFRectMatchesReference' -count=1` covers S2,S3
- [x] V1.3 `go test ./src/core -run 'TestRenderFlowGIF|TestEncodeAPNG|TestEncodeWebP|TestDocsGenGIFPage|TestDocsGenAnimationFormats' -count=1` covers S1
- [x] V1.4 manual: `go test ./src/core -run '^$' -bench BenchmarkFramesFromSVG -count 5` before (on `origin/main`) and after, the median ratio is written in the changelog fragment and is 1.5 or more, or the user said to ship it lower, covers S4

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned, applied and archived with `/sdd-propose`, `/sdd-apply` and `/sdd-archive` under `sdd/changes/gif-render-speed`.
- C2 Rule 2: plan, code and archive in one PR → one PR (`PRs: one for the change`) carries the plan, the code, the tests and the archive move; phase 3 archives.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 name one test each by `-run`; V1.4 is a benchmark on the one function, not the suite.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → the benchmark and any whole-package run in tasks 3.1 and 3.2 are started in the background.
- C6 Rule 6: Leave no empty or useless folders → no new directory; the new tests go in existing `src/core`, and the worktree `wt-gif-speed` is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the accepted plan covers push and PR; it is void if a Decision changes or the scope grows.
- C8 Rule 9: Sync the base before the PR → task 3.4 runs `qrtx change sync-base` when `pr_sync` is set.

## Review

- R1 D4,Q2,S2 the row-span form of the `inRR` inequality is exact for odd and even sizes, but a negative radius is treated by `inRR` as the whole box and S2 and S3 did not name it → applied: S3 names a negative radius, task 2.1 takes `r < 0` as 0 and gives the corner span formula, task 1.3 draws radii from -3.
- R2 D4,Q2,S3 when the stroke is wider than the rectangle the inner shape is empty and the ring is the whole outer shape, and a zero size rectangle with a stroke of 2 or more still draws → applied: S3 and task 2.2 say each shape is clipped against its own size and an empty inner subtracts nothing.
- R3 D4,Q2 other callers of `rect` (the background rectangle at line 467, fill and stroke in one call at 474, a stroke at 476 that overwrites a shape) and shapes hanging off the image → not a conflict because the span fill keeps the call order, writes each pixel at most once per pass, and task 2.1 clips to the image once per row as `set` does.
- R4 D5 the memo in `col` is not on the text path: text pixels reach `Palette.Index` through `font.Drawer` (the generic `At`/`Set` loop for `Over` with an alpha mask), not through `col` → applied: D5 and task 2.4 make the memo a `draw.Image` wrapper passed as `Dst` in `text`, keyed on `RGBA()`.
- R5 D5,Q4 `new gifDraw` (hint, `src/core/docs_gif_draw.go:169`): the memo map must exist before the first write, and a render needs its own → applied: it is created in `newGIFDraw`, one `gifDraw` per frame (`docs_gif.go:157`), so S5 holds and no goroutine or package state is added; not a conflict once initialised there.
- R6 S1,D2,Q1 S1 promises the GIF, APNG and WebP bytes equal the old ones, but D2 pinned one encoded hash only → applied: D2 pins one encoded hash per encoder, and task 1.2 hashes all three.
- R7 Acceptance,S4,Q3 the acceptance said at least 1.5 times while an assumption said it was not a promise → applied: the acceptance, S4 and V1.4 make 1.5 the target and say a lower ratio goes to the user (task 3.1 already stops to ask).
- R8 S1,D3 inputs the fixtures do not reach (radius and stroke combinations) are covered only by the seeded reference test → not a conflict because S2 and S3 test exactly those against the reference.
- R9 C1 to C8 Rule 8 (credentials) is not touched by drawing code → not a conflict because no secret, token or credential is read or written.

## Gaps

- G1 Tasks the baseline benchmark in task 1.1 runs before any change to `docs_gif_draw.go`, and the pins in 1.2 are taken from the unmodified file (its verify line checks `git diff --stat` is empty) → none: the ordering already holds.
- G2 Risks no concurrency is added (the memo wrapper is per frame, D5 and Q4), so the `race` job set from #219 (tests named Sync, Daemon, Login and the like) needs no new prefix → none: nothing new to race.
- G3 Deferred the larger lever, reusing the unchanged layer across frames (D6), and the size ladder stay as `gif-static-layer` and `gif-size-ladder` → deferred: Deferred section; offer `qrtx tracker from-deferred --change gif-render-speed` once the tracker is up.
