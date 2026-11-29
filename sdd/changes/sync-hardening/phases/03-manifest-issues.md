# Phase manifest issues editing

- [x] 3.1 Rewrite `setManifestIssues` (`tracker_lifecycle.go`):
  - a helper shared with `extractFencedBlock` returns the body's raw start offset (right after "```change") and its end, plus the leading trim;
  - it decodes the same trimmed text into a `yaml.Node`;
  - the span runs from the `issues` key's line to the line before the next top-level key's line (or the body's end), and it errors when `issues` shares a line with another key;
  - it maps the span back to raw offsets, keeps the fence prefix when the span starts on the fence line, and replaces the span (or appends a line when the key is absent);
  - every other line stays as it was.

  Remove both narrowing guards in `FuzzSetManifestIssues`, and commit the multi-line seed (`issues: [00\n00000]`) with this fix. verify: `go test . -run 'TestSetManifestIssues|FuzzSetManifestIssues'` covers a block list, a flow list wrapped with `]` on its own line, a single line, an absent key, "```changename: x", leading blank lines, and the shared-line error, and `go test -run '^$' -fuzz FuzzSetManifestIssues -fuzztime 20s .` finds no crasher. covers S5
{: id="phase-03-task-1"}
