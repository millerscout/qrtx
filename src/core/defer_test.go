package qrtx

import (
	"io"
	"strings"
	"testing"
)

func TestDeferQuestion(t *testing.T) {
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1,S2")
	if err := FinishApply(root, slug, io.Discard, io.Discard); err != nil {
		t.Fatalf("fixture should pass finish-apply: %v", err)
	}

	// S11: the question becomes an unchecked task, listed, and finish-apply stops.
	id, err := DeferQuestion(root, slug, "which `format` should the list use?\n  json or text")
	if err != nil {
		t.Fatal(err)
	}
	open, err := deferredQuestions(root, slug)
	if err != nil || len(open) != 1 || open[0] != "which 'format' should the list use? json or text" {
		t.Fatalf("open = %q err %v (id %s)", open, err, id)
	}
	err = FinishApply(root, slug, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "deferred questions still open (1)") {
		t.Fatalf("finish-apply should stop on the open question: %v", err)
	}
	sum, err := SummarizeChange(root, slug)
	if err != nil || len(sum.Deferred) != 1 {
		t.Fatalf("status should list it: %+v %v", sum, err)
	}

	// A second question gets the next id.
	if id2, err := DeferQuestion(root, slug, "second?"); err != nil || id2 == id {
		t.Fatalf("second id %q (first %q) err %v", id2, id, err)
	}

	// S12: ticking the tasks clears the list and finish-apply passes again.
	editManifest(t, root, slug, func(s string) string {
		return strings.ReplaceAll(s, "- [ ] ", "- [x] ")
	})
	if open, _ := deferredQuestions(root, slug); len(open) != 0 {
		t.Fatalf("still open after ticking: %q", open)
	}
	if err := FinishApply(root, slug, io.Discard, io.Discard); err != nil {
		t.Fatalf("finish-apply after answering: %v", err)
	}

	if _, err := DeferQuestion(root, slug, "  "); err == nil {
		t.Fatal("an empty question should be refused")
	}
}
