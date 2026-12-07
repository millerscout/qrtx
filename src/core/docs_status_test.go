package qrtx

import (
	"strings"
	"testing"
)

// S8, S10: the status is read from tag words inside parentheses, the strongest
// wins, and a word outside parentheses or no tag gives none.
func TestNodeStatusInference(t *testing.T) {
	for label, want := range map[string]string{
		"Pipeline scripts (built, OBSERVED)":                  StatusBuilt,
		"Stage deal, set by a person (existing)":              StatusBuilt,
		"Master DuckDB: 159 originals (OBSERVED, handover D)": StatusBuilt,
		"Feed job on reply_jobs (PROPOSED, no change yet)":    StatusProposed,
		"Company at New (PROPOSED for fed companies":          StatusProposed, // the group is never closed
		"Contacts into DSS (GAP: no change owns it)":          StatusGap,
		"Baseline gate (ASK OQ-17; no change owns it)":        StatusAsk,
		"Mixed (built, PROPOSED)":                             StatusProposed,
		"Mixed (PROPOSED, ASK)":                               StatusAsk,
		"Mixed (ASK, GAP, built)":                             StatusGap,
		"Pushed set as chunks in GCS (RULED D8, D13)":         "",
		"BLOCKED by D30(c) until OQ-30 is ruled":              "",
		"It is built and OBSERVED, not in parentheses":        "",
		"Smartlead campaigns and inboxes":                     "",
		"Ask the person (c) to approve (maybe)":               "",
		"Two asks from two different people (built, D33)":     StatusBuilt,
		"Unbuilt thing (unbuilt)":                             "",
		"Parser (not built)":                                  "",
		"Parser (built-in parser)":                            "",
		"Thing (Built)":                                       "", // only the exact tag words count
		"Thing (proposed by Ana)":                             "",
		"Thing (the gap is wide)":                             "",
		"Nested (outer (PROPOSED) still) text":                StatusProposed,
		"After the group closes (built) it is PROPOSED again": StatusBuilt,
	} {
		if got := nodeStatus(DocNode{ID: "x", Label: label}); got != want {
			t.Errorf("%q: status %q, want %q", label, got, want)
		}
	}
}

// S9: a Status that is set wins over the label, and a value that is not one of
// the four fails lint.
func TestNodeStatusExplicit(t *testing.T) {
	n := DocNode{ID: "x", Label: "Thing (built)", Status: StatusGap}
	if got := nodeStatus(n); got != StatusGap {
		t.Errorf("explicit status lost to the label: %q", got)
	}
	s := goodSpec()
	s.Nodes[0].Status = "done"
	found := false
	for _, p := range LintSpec(s) {
		if strings.Contains(p, `status "done"`) {
			found = true
		}
	}
	if !found {
		t.Error("lint accepts a status that is not built, proposed, gap or ask")
	}
	s.Nodes[0].Status = StatusBuilt
	for _, p := range LintSpec(s) {
		if strings.Contains(p, "status") {
			t.Errorf("lint refuses a good status: %s", p)
		}
	}
}

// S8, S10: a box with a status carries a badge and keeps its label text, a
// proposed box is dashed, the legend names the statuses present, and a box with
// none is drawn as before.
func TestRenderStatusBadge(t *testing.T) {
	s := DocSpec{ID: "b", Title: "B", Nodes: []DocNode{
		{ID: "a", Label: "Built thing (built, OBSERVED)", Role: "compute"},
		{ID: "b", Label: "Future thing (PROPOSED)", Role: "compute"},
		{ID: "c", Label: "Missing thing (GAP: nobody)", Role: "compute"},
		{ID: "d", Label: "Open thing (ASK OQ-1)", Role: "compute"},
		{ID: "e", Label: "Plain thing", Role: "compute"},
	}, Edges: []DocStep{{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "c", To: "d"}, {From: "d", To: "e"}}}
	svg := wholeSVG(s)
	for _, st := range specStatuses {
		if strings.Count(svg, `class="st st-`+st+`"`) != 1 {
			t.Errorf("want one %s badge", st)
		}
		if !strings.Contains(svg, statusName(st)) {
			t.Errorf("the legend or a tooltip does not name %q", statusName(st))
		}
	}
	if strings.Count(svg, `class="st st-`) != 4 {
		t.Error("the plain box has a badge")
	}
	if strings.Count(svg, `stroke-dasharray="7 4"`) != 1 {
		t.Error("only the proposed box has a dashed outline")
	}
	for _, label := range []string{"Built thing (built,", "Future thing (PROPOSED)", "Missing thing (GAP:", "Open thing (ASK OQ-1)"} {
		if !strings.Contains(svg, label) {
			t.Errorf("the label text %q changed", label)
		}
	}
	// no box has a status: no badge and no dashed outline
	plain := DocSpec{ID: "p", Title: "P", Nodes: []DocNode{{ID: "a", Label: "A", Role: "compute"}, {ID: "b", Label: "B", Role: "compute"}}, Edges: []DocStep{{From: "a", To: "b"}}}
	if p := wholeSVG(plain); strings.Contains(p, `class="st`) || strings.Contains(p, "stroke-dasharray") {
		t.Error("a spec with no status draws a badge")
	}
	// the text alternative says the status
	if alt := flowAlt(s, DocFlow{ID: "__all"}); !strings.Contains(alt, "["+statusName(StatusBuilt)+"]") {
		t.Errorf("the text alternative lacks the status: %s", alt)
	}
}
