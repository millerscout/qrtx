package qrtx

import (
	"strings"
	"testing"
)

// Inside a run the sources are read once; outside it, and after it, afresh.
func TestReviewShareSourcesLiveOneRun(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.go": "package a\n\nfunc A() {}\n"})

	end := shareReviewScan()
	inner := shareReviewScan()
	srcs := sharedReview.sources(root)
	writeTree(t, root, map[string]string{"b.go": "package a\n"})
	inner()
	if got := len(sharedReview.sources(root)); got != 1 {
		t.Errorf("inside the outer run: %d sources, want the 1 already read", got)
	}

	// What tree-sitter adds to one caller's definitions stays its own.
	defs := sharedReview.goDefs(root, srcs)
	defs["A"] = append(defs["A"], codeDef{name: "A"})
	defs["extra"] = []codeDef{{name: "extra"}}
	again := sharedReview.goDefs(root, srcs)
	if len(again["A"]) != 1 || len(again["extra"]) != 0 {
		t.Errorf("shared definitions changed by a caller: %v", again)
	}
	end()

	if got := len(sharedReview.sources(root)); got != 2 {
		t.Errorf("after the run: %d sources, want 2", got)
	}
}

// S2: a source changed between two checks shows in the second.
func TestReviewHintsSeeChangesBetweenRuns(t *testing.T) {
	root := t.TempDir()
	text := "## Decisions\n\n- D1 Replace `oldName_call` with a queue. Rejected: a lock because it blocks.\n"
	writeTree(t, root, map[string]string{"one.go": "package a\n\nfunc oldName_call() {}\n\nfunc one() {\n\toldName_call()\n}\n"})
	hints := func() string {
		var out []string
		for _, h := range allReviewHints(root, text, reviewClaims(text)) {
			out = append(out, h.Text)
		}
		return strings.Join(out, "\n")
	}
	if got := hints(); !strings.Contains(got, "one.go") || strings.Contains(got, "two.go") {
		t.Fatalf("first run: %q", got)
	}
	writeTree(t, root, map[string]string{"two.go": "package a\n\nfunc two() {\n\toldName_call()\n}\n"})
	if got := hints(); !strings.Contains(got, "two.go") {
		t.Errorf("second run does not see two.go: %q", got)
	}
}
