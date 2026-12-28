package qrtx

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// finishPlan is a plan that passes finish-propose and names a symbol the
// review hints look for, written as change slug in root.
func finishPlan(t *testing.T, root, slug string) {
	t.Helper()
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	plan := "```change\nname: " + slug + "\nstatus: planning\npackages: []\nissues: []\n```\n\n" +
		"## Why\n\nTest plan.\n\n" +
		"## User request\n\n{: id=\"user-request\"}\nRename `oldName_call` to a queue.\n\n" +
		"## Acceptance\n\n- `oldName_call` is gone.\n\n" +
		"## Requirements\n\n- Q1 The code SHALL call the queue.\n\n" +
		"## Scenarios\n\n- S1 (Q1) WHEN the code runs THEN the queue is called.\n\n" +
		"## Decisions\n\n- D1 Replace `oldName_call` with a queue. Rejected: a lock because it is slow.\n\n" +
		"## Risks\n\n- A caller is missed → the check lists every caller.\n\nPRs: one for the change\n\nDeploy: n/a (nothing persists)\n\nRollback: n/a (nothing persists)\n\n" +
		"## Observed\n\n- `one.go` defines `oldName_call`.\n\n" +
		"## Assumptions\n\n- None.\n\n## Non-goals\n\n- None.\n\n## Deferred\n\n- None.\n\n" +
		"## Tasks\n\n- [ ] 1.1 `one.go`: rename it. covers S1. verify: `go test ./... -run TestX`\n\n" +
		"## Validate\n\n- [ ] V1.1 `go test ./... -run TestX` covers S1\n\n" +
		"## Constitution\n\n- None: a test plan.\n\n" +
		"## Review\n\n- None: a test plan.\n\n## Gaps\n\n- None: a test plan.\n"
	if err := os.WriteFile(changeFilePath(root, slug), []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
}

// countHints counts the computations of the review hints while fn runs.
func countHints(t *testing.T, fn func()) int {
	t.Helper()
	n := 0
	old := reviewHintsComputed
	reviewHintsComputed = func() { n++ }
	t.Cleanup(func() { reviewHintsComputed = old })
	fn()
	return n
}

// finish-propose-single-scan S1: the manifest check and the score share one
// computation of the hints of the plan.
func TestFinishProposeHintsOnce(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"one.go": "package a\n\nfunc oldName_call() {}\n\nfunc one() {\n\toldName_call()\n}\n"})
	finishPlan(t, root, "demo")
	var out, errOut bytes.Buffer
	n := countHints(t, func() {
		if err := FinishPropose(root, "demo", &out, &errOut); err != nil {
			t.Fatalf("finish-propose: %v\n%s", err, errOut.String())
		}
	})
	if !strings.Contains(out.String(), `"score"`) {
		t.Fatalf("the score did not run, so the second caller was never reached:\n%s", out.String())
	}
	if n != 1 {
		t.Fatalf("the hints were computed %d times, want 1", n)
	}
}

// finish-propose-single-scan S4: the kept hints end with the run.
func TestFinishProposeSeesEdits(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"one.go": "package a\n\nfunc oldName_call() {}\n\nfunc one() {\n\toldName_call()\n}\n"})
	finishPlan(t, root, "demo")
	if err := FinishPropose(root, "demo", &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("first run: %v", err)
	}
	// A second site that uses the symbol the plan replaces: the plan never
	// names it, so the second run must now fail with a hint that names it.
	writeTree(t, root, map[string]string{"two.go": "package a\n\nfunc two() {\n\toldName_call()\n}\n"})
	err := FinishPropose(root, "demo", &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "two.go") {
		t.Fatalf("a run after the edit does not see two.go: %v", err)
	}
}
