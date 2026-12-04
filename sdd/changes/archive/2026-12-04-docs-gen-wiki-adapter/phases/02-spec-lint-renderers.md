# Phase diagram spec, lint and renderers

- [x] 2.1 Add the spec model in `docs_spec.go`: nodes (`id`, `label`, `role`, `source`, repo-relative, never absolute), flows (`id`, `title`, ordered `steps` of `from`, `to`, `label`), snake_case ids, and a stable JSON form. Files: `docs_spec.go`.

  verify: `go test . -run TestSpecJSON` round-trips a spec and checks key order is stable. covers S8
{: id="phase-02-task-1"}
- [x] 2.2 Add `lintSpec` and `qrtx docs lint <spec file>`: unique ids, steps naming existing nodes, linear flows, at most 12 nodes per diagram and 6 flows per view; exit 1 with the flow and step on failure. Files: `docs_spec.go`, `cli/docs.go`, `cli/cli.go`.

  verify: `go test . -run TestSpecLint` covers a missing node, a duplicate id, a branching flow and an over-limit spec. covers S14
{: id="phase-02-task-2"}
- [x] 2.3 Add chunk handling in `docs_chunk.go`: find, replace and insert a chunk between `<!-- qrtx:begin <id> -->` and `<!-- qrtx:end <id> -->`; refuse a page with an unmatched marker. Files: `docs_chunk.go`.

  verify: `go test . -run TestChunk` checks text outside markers is byte-identical after replacement, and an unmatched begin marker changes nothing. covers S5,S6
{: id="phase-02-task-3"}
- [x] 2.4 Add the SVG renderer in `docs_svg.go`: fixed grid positions (columns at 2/26/52/78%, rows at 8/38/70%), seven fixed colour roles, quadratic-curve wires, one SVG per flow, no script, no external reference. Files: `docs_svg.go`, `docs_render_test.go`.

  verify: `go test . -run TestRenderSVG` compares to a golden file, and puts the output through the wiki SVG check. covers S8,S18
{: id="phase-02-task-4"}
- [x] 2.5 Add the Mermaid and Markdown renderers in `docs_mermaid.go` and `docs_md.go`, with sorted nodes and edges. Files: `docs_mermaid.go`, `docs_md.go`.

  verify: `go test . -run TestRender` compares to golden files and renders twice for identical bytes. covers S8
{: id="phase-02-task-5"}
- [x] 2.6 Add the HTML renderer in `docs_html.go` with an embedded template and CSS written for qrtx (no copy of the skill's files): flow tabs, step through, side panel, light and dark theme, no network request. Files: `docs_html.go`.

  verify: `go test . -run TestRenderHTML` scans the output for `http` URLs outside SOURCE text, and `manual:` open one file with the network off and step through a flow. covers S17
{: id="phase-02-task-6"}
