# Phase measure-and-ship

- [x] 3.1 Run `BenchmarkFramesFromSVG` with `-count 5` on this branch, in the background, and write the median before and after, the ratio and the machine under **Observed** in `sdd/changes/gif-render-speed/change.sdd.md`; also time `TestDocsGenAnimationFormats`, `TestDocsGenGIFFallback` and `TestDocsGenHTMLAnimLink` once each, before and after. The ratio must be 1.5 or more; if it is not, say so and stop to ask. verify: the **Observed** section holds the two medians and the ratio, covers S4
- [x] 3.2 Add `changelog.d/gif-render-speed.md` with a `### Changed` heading and one bullet: the animated diagram images draw faster (the numbers from 3.1), and the files written are byte for byte the same. verify: `scripts/changelog-collect.sh --check` exits 0, covers S4
- [x] 3.3 Run the animation tests whole, in the background, as the last check that nothing else in them depended on a slow path. verify: `go test ./src/core -run 'TestRenderFlowGIF|TestEncodeAPNG|TestEncodeWebP|TestDocsGenGIFPage|TestDocsGenAnimationFormats' -count=1` passes, covers S1
- [x] 3.4 Run `qrtx change finish-apply --change gif-render-speed` until it exits 0, then `/sdd-archive`, then `qrtx change sync-base` when `pr_sync` is set. verify: `qrtx change finish-apply --change gif-render-speed` exits 0
  {: nodiff}
