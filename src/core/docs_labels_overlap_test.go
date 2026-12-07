package qrtx

import (
	"regexp"
	"strconv"
	"testing"
)

var lblRectRE = regexp.MustCompile(`<g class="wire lay[^"]*" data-from="[^"]*" data-to="[^"]*"(?: data-h="\d")?><rect class="bd" x="(-?\d+)" y="(-?\d+)" width="(\d+)" height="(\d+)"`)

// The words of two arrows never lie over one another, also for arrows that go
// both ways between the same two boxes and share one gap.
func TestLabelsNeverOverlap(t *testing.T) {
	node := func(id string) DocNode { return DocNode{ID: id, Label: id, Role: "compute"} }
	s := DocSpec{ID: "o", Title: "O", Nodes: []DocNode{node("a"), node("b"), node("c"), node("d")}, Edges: []DocStep{
		{From: "a", To: "b", Label: "defer or not interested"},
		{From: "b", To: "a", Label: "revisit pass returns the stage"},
		{From: "a", To: "c", Label: "person sets the stage"},
		{From: "c", To: "a", Label: "set it back after review"},
		{From: "b", To: "d", Label: "date reached"},
		{From: "d", To: "b", Label: "needs a future revisit date"},
		{From: "c", To: "d", Label: "set stage"},
		{From: "d", To: "c", Label: "set stage again"},
	}}
	svg := wholeSVG(s)
	var rects [][4]int
	for _, m := range lblRectRE.FindAllStringSubmatch(svg, -1) {
		var r [4]int
		for i := range r {
			r[i], _ = strconv.Atoi(m[i+1])
		}
		rects = append(rects, r)
	}
	if len(rects) != len(s.Edges) {
		t.Fatalf("read %d label boxes, want %d", len(rects), len(s.Edges))
	}
	for i := range rects {
		for j := i + 1; j < len(rects); j++ {
			a, b := rects[i], rects[j]
			if overlapArea(a[0], a[1], a[2], a[3], b[0], b[1], b[2], b[3]) > 0 {
				t.Errorf("the words of arrows %d and %d overlap: %v %v", i+1, j+1, a, b)
			}
		}
	}
}
