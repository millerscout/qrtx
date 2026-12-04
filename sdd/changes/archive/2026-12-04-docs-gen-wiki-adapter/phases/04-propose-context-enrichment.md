# Phase propose-context enrichment

- [x] 4.1 Add a `components` field to `ProposeContextReport` in `propose_context.go`: for each package in the change, its callers and callees as separate lists (built from the all-package graph of task 3.1) and a Mermaid component diagram, printed in the text report and `--json` after the existing fields, under its own limit of 20 lines. It does not touch `graph_neighbors` or its `maxGraphNeighborLines` cap. Files: `propose_context.go`, `docs_components.go`.

  verify: `go test . -run TestProposeContextComponents` checks the field for a change with neighbours, and that `code_hits`, `overlap` and `existing_behaviour` are unchanged against the current golden output. covers S10
{: id="phase-04-task-1"}
- [x] 4.2 Update the embedded `sdd-propose` skill text in `skills/sdd-propose/SKILL.md` so a planner reads `components` before writing Observed. Files: `skills/sdd-propose/SKILL.md`, `skills/skills_test.go`.

  verify: `go test ./skills/ -run TestSkillProposeReadsComponents` and `qrtx change propose-context --change docs-gen-wiki-adapter` shows the field. covers S10
{: id="phase-04-task-2"}
