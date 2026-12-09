package qrtx

import (
	"strings"
	"testing"
)

// The words of an arrow keep clear of the lines of other arrows where there is
// room, and the page has a button that draws them without their box.
func TestLabelsKeepOffOtherLines(t *testing.T) {
	s := DocSpec{ID: "l", Title: "L", Nodes: []DocNode{
		{ID: "a", Label: "A", Role: "compute"}, {ID: "b", Label: "B", Role: "compute"}, {ID: "c", Label: "C", Role: "compute"},
	}, Edges: []DocStep{{From: "a", To: "b", Label: "one"}, {From: "b", To: "c", Label: "two"}, {From: "a", To: "c", Label: "three"}}}
	page := RenderHTML("L", []DocSpec{s})
	for _, want := range []string{`id="lblmode"`, "html.plain svg .lbl rect.bd", "Labels: boxed"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// each arrow of the page has its own hue (line, arrowhead, border of its words);
	// the wiki svg keeps the one colour
	if strings.Count(page, `data-h="`) < 2*len(s.Edges) || !strings.Contains(page, `marker id="arr1"`) {
		t.Error("the arrows of the page are not drawn in different hues")
	}
	if wiki := RenderFlowSVG(s, DocFlow{ID: "d", Title: "L"}); strings.Contains(wiki, "data-h=") || strings.Contains(wiki, `id="arr1"`) {
		t.Error("the wiki svg carries hues")
	}
	if routeMinLane < 10 {
		t.Errorf("lines in a corridor may be %d pixels apart, want at least 10", routeMinLane)
	}
	if layLblGap < 10 {
		t.Errorf("the margin round the words is %d, want at least 10", layLblGap)
	}
}
