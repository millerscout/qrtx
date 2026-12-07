package qrtx

import (
	"fmt"
	"strings"
	"testing"
)

// Critic findings F2-F5: full words kept, self steps drawn, plain labels kept, equal dirs end.
func TestLayeredCriticCases(t *testing.T) {
	s := layeredSpec()
	long := strings.Repeat("slow ", 40)
	s.Flows[0].Steps[0].Label = long
	s.Flows[0].Steps = append(s.Flows[0].Steps, DocStep{From: "a", To: "a", Label: "loop"})
	svg := renderFlowSVG(s, s.Flows[0], svgOpts{inline: true, only: true, layered: true})
	if !strings.Contains(svg, "<title>1 "+strings.TrimSpace(long)+"</title>") {
		t.Error("the arrow keeps its whole words in a tooltip")
	}
	if !strings.Contains(svg, `class="wire lay s3"`) {
		t.Error("a step from a box to itself is drawn")
	}
	plain := DocSpec{Nodes: []DocNode{{ID: "x", Label: "Read/Write"}, {ID: "y", Label: "Read/Query"}}}
	if got := displayLabels(plain); got["x"] != "Read/Write" {
		t.Errorf("label with a slash and no path shape trimmed: %q", got["x"])
	}
	withSub := DocSpec{Nodes: []DocNode{{ID: "x", Label: "Read/Write", Sub: "the writer"}, {ID: "y", Label: "Read/Query", Sub: "the reader"}}}
	if got := displayLabels(withSub); got["x"] != "Read/Write" {
		t.Errorf("label with a Sub trimmed: %q", got["x"])
	}
	s.Edges = append(s.Edges, DocStep{From: "a", To: "a", Label: "loop"})
	if whole := renderLayered(s, DocFlow{}, svgOpts{inline: true, layered: true}); strings.Contains(whole, ">0 ") {
		t.Error("an unnumbered edge shows a zero")
	}
	var pkgs []GoPackage
	for i := 0; i < 15; i++ {
		pkgs = append(pkgs, GoPackage{Dir: "a/b"})
	}
	_ = fmt.Sprint(splitArch(pkgs, "arch", 0))
}
