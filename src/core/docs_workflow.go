package qrtx

import (
	"os"
	"path/filepath"
	"strings"
)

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
			{ID: "propose", Label: "/sdd-propose", Role: "orch", Source: "src/core/skills/sdd-propose/SKILL.md", Opens: "propose_steps"},
			{ID: "context", Label: "propose-context", Role: "compute", Source: "src/core/propose_context.go"},
			{ID: "plan", Label: "change.sdd.md", Role: "compute", Source: "src/core/change.go"},
			{ID: "apply", Label: "/sdd-apply", Role: "orch", Source: "src/core/skills/sdd-apply/SKILL.md", Opens: "apply_steps"},
			{ID: "finish", Label: "finish-apply", Role: "compute", Source: "src/core/finish.go"},
			{ID: "archive", Label: "/sdd-archive", Role: "orch", Source: "src/core/skills/sdd-archive/SKILL.md", Opens: "archive_steps"},
			{ID: "contracts", Label: "contract.sdd.md", Role: "vector", Source: "src/core/living.go"},
			{ID: "tracker", Label: "Issue tracker", Role: "ext", Source: "src/core/tracker_lifecycle.go"},
			{ID: "land", Label: "qrtx tracker land", Role: "compute", Source: "src/core/cli/tracker.go"},
			{ID: "sync", Label: "Sync daemon", Role: "seed", Source: "src/core/sync_daemon.go"},
			{ID: "wiki", Label: "Wiki", Role: "ext", Source: "src/core/wiki/wiki.go"},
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
			}},
			{ID: "close", Title: "Close the issue", Steps: []DocStep{
				{From: "archive", To: "tracker", Label: "comments on the issue; closes it, or moves it to In Review when tracker.review_status is set"},
				{From: "tracker", To: "land", Label: "after the merge, completes the card"},
			}},
			{ID: "sync", Title: "Coordinate sessions", Steps: []DocStep{
				{From: "planner", To: "sync", Label: "claims a task"},
				{From: "sync", To: "plan", Label: "keeps the lease, reports progress"},
				{From: "plan", To: "tracker", Label: "mirrors status"},
			}},
		},
	}
}

// WorkflowSpecs is the workflow diagram and the three diagrams its skill boxes
// open: the commands each step runs, in order. A test checks that every
// `qrtx change` and `qrtx sync` command they name is in the usage of the CLI.
func WorkflowSpecs() []DocSpec {
	cmd := func(id, label, src string) DocNode {
		return DocNode{ID: id, Label: label, Role: "compute", Source: src}
	}
	skill := func(id, label, name string) DocNode {
		return DocNode{ID: id, Label: label, Role: "orch", Source: "src/core/skills/" + name + "/SKILL.md"}
	}
	propose := DocSpec{
		ID: "propose_steps", Title: "Propose: the commands",
		Nodes: []DocNode{
			skill("skill", "/sdd-propose", "sdd-propose"),
			cmd("new", "qrtx change new", "src/core/change.go"),
			cmd("context", "qrtx change propose-context", "src/core/propose_context.go"),
			cmd("preview", "qrtx docs preview", "src/core/cli/docs.go"),
			cmd("review", "qrtx change review-packet", "src/core/review.go"),
			cmd("finish", "qrtx change finish-propose", "src/core/finish.go"),
		},
		Flows: []DocFlow{{ID: "propose", Title: "Propose, command by command", Steps: []DocStep{
			{From: "skill", To: "new", Label: "scaffolds the plan"},
			{From: "new", To: "context", Label: "reads overlap and past promises"},
			{From: "context", To: "preview", Label: "reads the diagrams, writing nothing"},
			{From: "preview", To: "review", Label: "plan written, a second reader checks it"},
			{From: "review", To: "finish", Label: "findings applied; exits 0 when coherent"},
		}}},
	}
	apply := DocSpec{
		ID: "apply_steps", Title: "Apply: the commands",
		Nodes: []DocNode{
			skill("skill", "/sdd-apply", "sdd-apply"),
			cmd("claim", "qrtx sync claim", "src/core/sync.go"),
			cmd("status", "qrtx change status", "src/core/change.go"),
			cmd("critic", "qrtx change critic-packet", "src/core/critic.go"),
			cmd("finish", "qrtx change finish-apply", "src/core/finish.go"),
		},
		Flows: []DocFlow{{ID: "apply", Title: "Apply, command by command", Steps: []DocStep{
			{From: "skill", To: "claim", Label: "takes the task"},
			{From: "claim", To: "status", Label: "finds the open phase"},
			{From: "status", To: "critic", Label: "implements; a large diff gets an independent reader"},
			{From: "critic", To: "finish", Label: "findings fixed; exits 0 when done"},
		}}},
	}
	archive := DocSpec{
		ID: "archive_steps", Title: "Archive: the commands",
		Nodes: []DocNode{
			skill("skill", "/sdd-archive", "sdd-archive"),
			cmd("status", "qrtx change status", "src/core/change.go"),
			cmd("validate", "qrtx change run-validate", "src/core/change_validation.go"),
			cmd("constitution", "qrtx constitution show", "src/core/constitution.go"),
			cmd("archive", "qrtx change archive", "src/core/change.go"),
			cmd("release", "qrtx sync claim --release", "src/core/sync.go"),
			cmd("outbox", "qrtx tracker outbox", "src/core/cli/tracker.go"),
			cmd("land", "qrtx tracker land", "src/core/cli/tracker.go"),
		},
		Flows: []DocFlow{{ID: "archive", Title: "Archive, command by command", Steps: []DocStep{
			{From: "skill", To: "status", Label: "confirms the change is complete"},
			{From: "status", To: "validate", Label: "runs the Validate lines not yet run"},
			{From: "validate", To: "constitution", Label: "reads the rules the change must meet"},
			{From: "constitution", To: "archive", Label: "runs the Validate lines, moves it, writes the contracts, comments on the issue"},
			{From: "archive", To: "release", Label: "releases the claims"},
			{From: "release", To: "outbox", Label: "shows tracker calls still pending"},
			{From: "outbox", To: "land", Label: "after the merge, completes the card"},
		}}},
	}
	return []DocSpec{WorkflowSpec(), propose, apply, archive}
}

// ResolveWorkflowSources makes the Source of each workflow node true in the
// repository the page is written for. The table names files of the qrtx
// repository; elsewhere a skill is at .claude/skills/<name>/SKILL.md, and a
// file of qrtx's own code does not exist, so its source is dropped instead of
// pointing at nothing.
func ResolveWorkflowSources(repoRoot string, specs []DocSpec) []DocSpec {
	exists := func(rel string) bool {
		st, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		return err == nil && !st.IsDir()
	}
	const skillDir = "src/core/skills/"
	for i := range specs {
		nodes := append([]DocNode(nil), specs[i].Nodes...)
		for j, n := range nodes {
			switch {
			case n.Source == "" || exists(n.Source):
			case strings.HasPrefix(n.Source, skillDir) && exists(".claude/skills/"+strings.TrimPrefix(n.Source, skillDir)):
				nodes[j].Source = ".claude/skills/" + strings.TrimPrefix(n.Source, skillDir)
			default:
				nodes[j].Source = ""
			}
		}
		specs[i].Nodes = nodes
	}
	return specs
}
