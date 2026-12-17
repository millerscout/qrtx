```change
name: webp-frame-prep
status: complete
packages: []
```

## Why

After `gif-render-speed` (#220) drew the frames about four times faster, the encoders are most of what is left of an animated diagram's cost. A CPU profile of `TestDocsGenAnimationFormats` (40 s of CPU) puts 55% in `EncodeWebP`, and about a third of that, 13.7 s, in `draw.Draw` calls inside `EncodeWebP` itself (`src/core/docs_webp.go`): for every frame it copies the frame onto a canvas and then copies a box of the canvas into a new image, both times with `draw.Draw` between two paletted images, which converts every pixel to a colour and searches the palette for it again (`image/draw.drawPaletted`, 10.4 s). Approach: when the palette has no duplicate colours (so every pixel's index maps to itself), copy the index bytes row by row with `copy`, which gives exactly the same bytes; keep the old call for any palette that does have duplicates.

## User request

"do the webp-frame-prep": the follow-up named at the end of `gif-render-speed`: speed up the WebP frame preparation with a straight row copy that is exact when the palette has no duplicate colours (checked in code), keeping the WebP bytes identical. The WebP bytes are already pinned in `TestGIFFramesPinned`.

## Acceptance

- The WebP written for every animation is byte for byte the same as before, including a frame box that starts on an odd pixel (the box is widened to an even start) and a palette that has a duplicate colour (it keeps the old path).
- `EncodeWebP` takes visibly less CPU: `BenchmarkEncodeWebP` (added here, run before and after on one machine) shows it faster, with the two numbers in the changelog fragment.
- `EncodeWebP` still starts no goroutine and shares no state between calls.

## Requirements

- Q1 `EncodeWebP` SHALL return, for every animation, the same bytes it returned before this change.
- Q2 The frame copies SHALL be done as row copies only when every palette colour is its own nearest colour (`Palette.Index(pal[k]) == k` for all k); for any other palette they SHALL keep the old `draw.Draw` path.
- Q3 `EncodeWebP` SHALL use measurably less CPU on the animation fixtures, and the measurement SHALL be recorded.
- Q4 The frames SHALL be copied, never shared: the canvas keeps changing as later frames are drawn onto it while earlier boxes are still waiting for the encoder.

## Scenarios

- S1 (Q1) WHEN the four step flow, the 150 step dash flow and the sequence diagram are drawn at 100% and 50% and encoded THEN `EncodeWebP` equals the byte slice the old implementation (kept in the test as a reference) returns, and the pinned WebP hash in `TestGIFFramesPinned` still passes.
- S2 (Q1) WHEN a hand built animation has frame boxes that start on odd pixels in x, in y and in both (the widened box then starts one pixel earlier, at a negative origin when the frame starts at -1), a box at the right and bottom edge of the canvas, and a frame whose own palette is not the animation's palette THEN `EncodeWebP` equals the reference, the pixels of the widened box that lie outside the canvas staying as they were.
- S3 (Q2) WHEN the palette holds the same colour twice THEN `EncodeWebP` equals the reference, whose old path maps a pixel of the second copy to the first, and the row copy is not taken.
- S4 (Q4) WHEN two frames overlap and the second changes pixels the first box contains THEN the first box in the encoded WebP still shows the first frame's pixels (equal to the reference).
- S5 (Q3) WHEN `go test ./src/core -run '^$' -bench BenchmarkEncodeWebP -count 5` runs on the old and the new code THEN the new code takes less CPU per call, and the ratio is in the changelog fragment.

## Decisions

- D1 Decide at run time, once per `EncodeWebP` call, whether the row copy is exact: the animation palette is identity (`Palette.Index(pal[k]) == k` for all k, a few thousand operations for a 256 colour palette) and each frame's own palette holds the same colours, by `RGBA()`, in the same order as the animation palette (the old path maps through the frame's colours, so a frame with another palette keeps the old path). Rejected: assuming a palette never has duplicates, because `newGIFPalette` could change and a wrong assumption would change pixels silently.
- D2 Keep the old implementation as `refEncodeWebP` in the test file and compare bytes with it. Rejected: relying on the pinned hash alone, because it covers one animation and no odd boxes or duplicate palettes.
- D3 Copy each box into its own new image with `copy` per row. Rejected: handing the encoder a view of the canvas pixels (`SubImage`), because the canvas is drawn on again by later frames before `nativewebp.EncodeAll` runs (Q4).
- D4 Leave `EncodeAPNG`, the compressors and `nativewebp` alone. Rejected: changing the deflate level or the WebP options, because the bytes would change.

## Risks

- The identity test passes for a palette whose `Index` has ties that the check does not reach → the check is exact: it asks `Palette.Index` itself for every entry, and the old path asks the same function, so equal answers for all entries mean the old path maps every pixel to its own index.
- A frame whose rectangle sits partly outside the canvas → the old `draw.Draw` clipped to the canvas; the new copy clips the same way, and S2 covers the right and bottom edges.
- Benchmark noise on a busy machine → compare CPU time, as in #220, not wall time.

PRs: one for the change

Deploy: n/a (nothing persists and the output is unchanged).

Rollback: n/a (nothing persists; revert the commit and the files are the same as before).

## Observed

- `src/core/docs_webp.go:18` `EncodeWebP`: `canvas := image.NewPaletted(...)`; per frame `draw.Draw(canvas, f.img.Rect, f.img, f.img.Rect.Min, draw.Src)`, then the box is widened (`box.Min.X -= box.Min.X % 2`, same for Y), `sub := image.NewPaletted(box, a.pal)`, `draw.Draw(sub, box, canvas, box.Min, draw.Src)`, and `sub` is appended to the animation that `nativewebp.EncodeAll` writes after the loop.
- Profile, `go test ./src/core -run 'TestDocsGenAnimationFormats$' -cpuprofile`, 40 s of CPU: `EncodeWebP` 24.5 s cumulative, `nativewebp.EncodeAll` 14.1 s, `image/draw.Draw` 13.75 s, `image/draw.drawPaletted` 10.4 s (5.0 s flat), `EncodeAPNG` 8.7 s.
- The Go standard library, `image/draw.DrawMask` for a `*image.Paletted` destination with `Src` and no mask and a non-uniform source (`GOROOT/src/image/draw/draw.go`, the `case *image.Paletted` branch) calls `drawPaletted`, which converts each source pixel to a colour and calls `Palette.Index`.
- Palettes the renderer builds, checked with a throwaway test (deleted): the four step flow has 53 colours and the sequence diagram 36, and for every entry `Palette.Index(pal[k]) == k`, so the fast path applies to real animations.
- `TestGIFFramesPinned` (`src/core/docs_gif_pin_test.go`) pins the WebP of the four step flow at 100% (`pinnedEncoded["webp"]`). `nativewebp` is the only consumer of the boxes.

- Baseline on `origin/main` (`BenchmarkEncodeWebP`, 20 encodes, three runs, a loaded machine): 538, 927 and 359 ms per encode; 5.9 to 6.1 s of user CPU for the whole process (the frames are drawn once inside it); 117 MB and 4,054 allocations per encode.
- After the row copy, the old and the new test binary alternated four times: wall per encode old 275, 310, 283, 338 ms (median 296) and new 163, 212, 189, 196 ms (median 192, 1.5 times faster); user CPU of the process old 5.4, 5.2, 5.9, 5.9 s and new 3.2, 3.7, 3.7, 3.7 s (about 1.5 times). `TestEncodeWebPMatchesReference` also found that `nativewebp` panics ("too many bits for the given value") on a frame offset below zero, which the renderer never produces; the old and the new code both do, and the test accepts equal panics.

## Assumptions

- `Palette.Index(c)` is a pure function of the palette and `c`, so asking it per entry gives what the old path would give per pixel.
- Both images share one palette slice (`a.pal`), so a pixel index in the source is an index in the destination.

## Non-goals

- `EncodeAPNG` (20% of the same profile), `nativewebp`, the compressor settings, and anything that changes the bytes.

## Deferred

- None.

## Tasks

### Phase faster-webp-frames
{: id="phase-01" status="accepted" file="phases/01-faster-webp-frames.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestEncodeWebPMatchesReference|TestGIFFramesPinned|TestEncodeWebP' -count=1` covers S1,S2,S3,S4
- [x] V1.2 manual: `go test ./src/core -run '^$' -bench BenchmarkEncodeWebP -count 5` on `origin/main` and on the change, the CPU ratio is in the changelog fragment, covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → planned, applied and archived with `/sdd-propose`, `/sdd-apply` and `/sdd-archive` under `sdd/changes/webp-frame-prep`.
- C2 Rule 2: plan, code and archive in one PR → one PR carries the plan, the code, the tests and the archive move.
- C3 Rule 3: Validate lines are targeted → V1.1 names three tests by `-run`; V1.2 is a benchmark of one function.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → the benchmark and any whole-package run are started in the background.
- C6 Rule 6: Leave no empty or useless folders → no new directory; the worktree `wt-webp-prep` is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the accepted plan covers push and PR; it is void if a Decision changes or the scope grows.
- C8 Rule 9: Sync the base before the PR → task 1.5 runs `qrtx change sync-base` before the PR when `.sdd.yaml` sets `pr_sync` (it does not today, so it is a no-op); the branch is cut from the current `origin/main`.

## Review

- R1 Q2,Observed the standard library routes `draw.Draw` between two `*image.Paletted` with `Src` and no mask through `drawPaletted`, and for a palette with no duplicate entries that equals copying the source index → not a conflict because the reader ran `drawPaletted` against `Index(pal[src])` for every pixel with alpha, duplicate-RGBA and exact-duplicate palettes and the results matched.
- R2 Q1,S2,D3 the widened box can start at a negative origin (`Min.X` of -1 becomes -2) and `draw.Draw` clips the copy to the canvas, so outside pixels stay zero, which S2 named only for the right and bottom edges → applied: S2 names the negative origin, and task 1.1 includes such a frame; `copyPaletted` clips to both rectangles.
- R3 Q2,D1 a frame whose own palette differs from the animation palette maps through its own colours in the old path, and the identity check covered only the animation palette → applied: D1 also requires each frame's palette to hold the same colours in the same order, else the old path; S2 and task 1.1 include a frame with another palette.
- R4 Q4,D3 each box is allocated by `image.NewPaletted` inside the loop and copied, so later canvas drawing cannot change it → not a conflict because the copy is the plan's design and a `SubImage` view is rejected in D3.
- R5 C2 the plan opens a PR and the Constitution's Rule 9 (sync the base) was not named → applied: C8.

## Gaps

- G1 Tasks the reference test (task 1.1) passes against the unmodified code before `docs_webp.go` changes, so a difference after task 1.3 is the change's → none: the order already holds.
- G2 Risks `EncodeAPNG` (20% of the same profile) stays as it is; it deflates through `image/png`, so only a change in bytes could speed it up → deferred: Non-goals (D4).
