### Changed

- **C4 container text and decorative strokes** (change `docs-a11y-batch`): the text in a C4 container box is now dark (5.11 to 1 on its blue, was 3.49 with white), the fills are unchanged. Sequence lifelines and the use case boundary read 3.75 to 1 on the dark background (was 2.36) through a new `deco` theme colour, and stay the same on light. Run `qrtx docs gen` to regenerate.

### Added

- **Names on diagram nodes** (change `docs-a11y-batch`): on the local docs page every node of a flow, sequence, use case and C4 diagram has an accessible name equal to its full label (a C4 node adds its type line); a node that opens a diagram is still named `Open <title>`. The wiki and standalone SVG are unchanged.
