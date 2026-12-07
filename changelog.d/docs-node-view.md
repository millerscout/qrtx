### Changed

- **The generated architecture pages are a node graph** (change `docs-node-view`): each package is a card with one port per link (inputs on the left, outputs on the right, named by the box at the other end), and each link is a curve from port to port with no words on the line, so the import counts no longer pile up between columns. Cards can be dragged and their links follow. A hand-written diagram can ask for it with `"view": "nodes"`. Run `qrtx docs gen` to rewrite the pages; the wiki SVG, markdown, Mermaid and draw.io output is unchanged.
