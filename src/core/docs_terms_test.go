package qrtx

import (
	"strings"
	"testing"
)

func termsSpec() DocSpec {
	return DocSpec{ID: "t", Title: "T", Terms: map[string]string{"D8": "Chunks go to GCS.", "D30": "Blocked gate."},
		Nodes: []DocNode{
			{ID: "a", Label: "Pushed set (RULED D8, D13)", Role: "compute", Detail: "Files land in the bucket."},
			{ID: "b", Label: "Gate (BLOCKED by D30(c))", Role: "compute"},
			{ID: "c", Label: "Plain", Role: "compute"},
		},
		Edges: []DocStep{{From: "a", To: "b"}, {From: "b", To: "c"}}}
}

// S11: an id with no entry in terms is warned about, one with an entry (as
// written or by its base id) is not, and a spec with no ids has no warning.
func TestTermsWarning(t *testing.T) {
	w := TermWarnings(termsSpec())
	if len(w) != 1 || !strings.Contains(w[0], `box "a" mentions D13 with no entry in terms`) {
		t.Errorf("warnings = %v, want only D13 of box a", w)
	}
	if w := TermWarnings(DocSpec{ID: "p", Nodes: []DocNode{{ID: "a", Label: "S3 bucket", Role: "compute"}}}); len(w) != 0 {
		t.Errorf("S3 warned: %v", w)
	}
}

// S12, S13: the glossary has limits that lint enforces.
func TestTermsLimits(t *testing.T) {
	s := termsSpec()
	s.Terms["D13"] = strings.Repeat("x", MaxTermLen+1)
	s.Nodes[2].Detail = strings.Repeat("y", MaxDetailLen+1)
	for i := 0; i <= MaxSpecTerms; i++ {
		s.Terms["D"+strings.Repeat("9", i+3)] = "z"
	}
	all := strings.Join(LintSpec(s), "\n")
	for _, want := range []string{"terms:", `term "D13"`, `node "c" detail`} {
		if !strings.Contains(all, want) {
			t.Errorf("lint lacks %q: %s", want, all)
		}
	}
	if p := LintSpec(termsSpec()); len(p) != 0 {
		t.Errorf("a good glossary fails lint: %v", p)
	}
}

// S11: the card shows the detail, the status and the sentence of each id, and
// is absent when the spec has nothing for it.
func TestCardMarkup(t *testing.T) {
	c := cardHTML(termsSpec())
	for _, want := range []string{`data-for="n-a"`, "Files land in the bucket.", "D8 — Chunks go to GCS.", "D30(c) — Blocked gate."} {
		if !strings.Contains(c, want) {
			t.Errorf("card lacks %q", want)
		}
	}
	if strings.Contains(c, "D13 —") {
		t.Error("the card explains an id with no entry")
	}
	if cardHTML(DocSpec{ID: "p", Nodes: []DocNode{{ID: "a", Label: "A", Role: "compute"}}}) != "" {
		t.Error("a spec with no terms or detail has a card")
	}
	page := RenderHTML("T", []DocSpec{termsSpec()})
	if !strings.Contains(page, `class="card"`) || !strings.Contains(page, "D8 — Chunks go to GCS.") {
		t.Error("the page lacks the card")
	}
}

// S12: the wiki markdown lists the terms, and is unchanged without them.
func TestMdTerms(t *testing.T) {
	md := RenderSpecMarkdown(termsSpec())
	if !strings.Contains(md, "**Terms**") || !strings.Contains(md, "- D8: Chunks go to GCS.") {
		t.Errorf("md lacks the Terms list:\n%s", md)
	}
	s := termsSpec()
	s.Terms = nil
	if strings.Contains(RenderSpecMarkdown(s), "Terms") {
		t.Error("md has a Terms list without terms")
	}
}

// S14: a spec with no terms and no detail gives a page with no card.
func TestDocsGenUnchangedWithoutTerms(t *testing.T) {
	s := termsSpec()
	s.Terms = nil
	s.Nodes[0].Detail = ""
	page := RenderHTML("T", []DocSpec{s})
	if strings.Contains(page, `class="card"`) || strings.Contains(page, "data-for=") {
		t.Error("the page has card markup with nothing to show")
	}
}

// A walkthrough (one flow, no edges) has the card too, a key is read without
// regard to case, and the warning is once per id.
func TestCardInWalkthroughAndCaseFold(t *testing.T) {
	s := termsSpec()
	s.Edges = nil
	s.Flows = []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "a", To: "b"}}}}
	if page := RenderHTML("T", []DocSpec{s}); !strings.Contains(page, `class="card"`) {
		t.Error("a walkthrough has no card")
	}
	s.Terms = map[string]string{"d8": "lower"}
	s.Nodes[2].Label = "Plain D13"
	s.Nodes[1].Label = "Gate D13"
	w := TermWarnings(s)
	if n := strings.Count(strings.Join(w, "\n"), "D13"); n != 1 {
		t.Errorf("D13 warned %d times: %v", n, w)
	}
	for _, x := range w {
		if strings.Contains(x, "D8") {
			t.Errorf("d8 key not read as D8: %v", w)
		}
	}
	// a note shows on a spec with no flows
	n := DocSpec{ID: "n", Title: "N", Note: "found by hand", Nodes: []DocNode{{ID: "a", Label: "A", Role: "compute"}}}
	if !strings.Contains(RenderHTML("T", []DocSpec{n}), "found by hand") {
		t.Error("the note of a flowless spec is lost")
	}
}
