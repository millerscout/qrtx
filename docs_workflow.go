package qrtx

// The workflow view: the lifecycle of a change as one diagram, with one flow
// each for propose, apply, archive and sync. It is a fixed table; a test checks
// that every source it names exists, so it cannot drift to a file that is gone.

// WorkflowSpec is the change lifecycle diagram.
func WorkflowSpec() DocSpec {
	return DocSpec{
		ID:    "workflow",
		Title: "Change workflow",
		Nodes: []DocNode{
			{ID: "planner", Label: "Planner", Role: "user"},
			{ID: "propose", Label: "/sdd-propose", Role: "orch", Source: "skills/sdd-propose/SKILL.md"},
			{ID: "context", Label: "propose-context", Role: "compute", Source: "propose_context.go"},
			{ID: "plan", Label: "change.sdd.md", Role: "compute", Source: "change.go"},
			{ID: "apply", Label: "/sdd-apply", Role: "orch", Source: "skills/sdd-apply/SKILL.md"},
			{ID: "finish", Label: "finish-apply", Role: "compute", Source: "finish.go"},
			{ID: "archive", Label: "/sdd-archive", Role: "orch", Source: "skills/sdd-archive/SKILL.md"},
			{ID: "contracts", Label: "contract.sdd.md", Role: "vector", Source: "living.go"},
			{ID: "tracker", Label: "Issue tracker", Role: "ext", Source: "tracker_lifecycle.go"},
			{ID: "sync", Label: "Sync daemon", Role: "seed", Source: "sync_daemon.go"},
			{ID: "wiki", Label: "Wiki", Role: "ext", Source: "wiki/wiki.go"},
		},
		Flows: []DocFlow{
			{ID: "propose", Title: "Propose a change", Steps: []DocStep{
				{From: "planner", To: "propose", Label: "asks for a change"},
				{From: "propose", To: "context", Label: "reads packages, overlap, past promises"},
				{From: "context", To: "plan", Label: "writes the plan and its phases"},
				{From: "plan", To: "tracker", Label: "links or opens the issue"},
			}},
			{ID: "apply", Title: "Apply the accepted phases", Steps: []DocStep{
				{From: "plan", To: "apply", Label: "a phase is accepted"},
				{From: "apply", To: "finish", Label: "implements, runs each task's check"},
				{From: "finish", To: "archive", Label: "exits 0: verify, coverage, diff check"},
			}},
			{ID: "archive", Title: "Archive and publish", Steps: []DocStep{
				{From: "archive", To: "contracts", Label: "appends requirements and scenarios"},
				{From: "contracts", To: "wiki", Label: "docs are regenerated and published"},
				{From: "wiki", To: "tracker", Label: "the issue is closed and commented"},
			}},
			{ID: "sync", Title: "Coordinate sessions", Steps: []DocStep{
				{From: "planner", To: "sync", Label: "claims a task"},
				{From: "sync", To: "plan", Label: "keeps the lease, reports progress"},
				{From: "plan", To: "tracker", Label: "mirrors status"},
			}},
		},
	}
}
