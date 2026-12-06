### Added

- **`docs gen --animate-wiki` animates the Mermaid graph of each flow** (change `docs-mermaid-animation`): each edge of the flowchart under a flow image gets an id (`E1`, `E2`, …) and `animate: true`, so the edges move in the wiki. It needs a wiki that renders Mermaid 11.4 or later (the version it was checked on; older 11.x is untested), and `docs gen` warns about that. The flag is off by default, is not remembered by the next run, and changes only the flow Mermaid; sequence diagrams are unchanged. Regenerate with `qrtx docs gen --animate-wiki`.

### Fixed

- **A node named `end` no longer breaks the Mermaid graph of a flow** (change `docs-mermaid-animation`): `end` is a reserved word in a Mermaid flowchart, so a spec with that node id drew nothing in the wiki. Such an id (and `graph`, `class`, `style` and the other keywords) is now written with an `n_` prefix in the node line and in every edge; the label is unchanged.
