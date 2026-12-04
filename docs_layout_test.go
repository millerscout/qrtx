package qrtx

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/wiki"
)

// bigSpec is a spec of n nodes in a chain, one flow through all of them.
func bigSpec(n int) DocSpec {
	s := DocSpec{ID: "big", Title: "Big"}
	f := DocFlow{ID: "main", Title: "Main"}
	for i := 0; i < n; i++ {
		s.Nodes = append(s.Nodes, DocNode{ID: fmt.Sprintf("n%02d", i), Label: fmt.Sprintf("Node %d", i), Role: "compute"})
	}
	for i := 0; i+1 < n; i++ {
		f.Steps = append(f.Steps, DocStep{From: s.Nodes[i].ID, To: s.Nodes[i+1].ID})
	}
	s.Flows = []DocFlow{f}
	return s
}

func TestSpecLintHandLimits(t *testing.T) {
	s := bigSpec(40)
	if p := LintSpecLimits(s, MaxHandSpecNodes, MaxHandSpecFlows); len(p) != 0 {
		t.Fatalf("40 nodes rejected by the hand limits: %v", p)
	}
	if p := LintSpec(s); len(p) == 0 || !strings.Contains(p[0], "the limit is 12") {
		t.Errorf("generated limits must still refuse 40 nodes, got %v", p)
	}
	p := LintSpecLimits(bigSpec(49), MaxHandSpecNodes, MaxHandSpecFlows)
	if len(p) == 0 || !strings.Contains(p[0], "the limit is 48") {
		t.Errorf("49 nodes: want the limit of 48, got %v", p)
	}
}

func TestSpecLintGroups(t *testing.T) {
	s := bigSpec(14)
	for i := range s.Nodes {
		s.Nodes[i].Group = fmt.Sprintf("g%02d", i)
	}
	p := LintSpecLimits(s, MaxHandSpecNodes, MaxHandSpecFlows)
	if len(p) != 1 || !strings.Contains(p[0], `node "n12" starts group 13`) {
		t.Errorf("want one error naming node n12, got %v", p)
	}
	s = bigSpec(2)
	s.Nodes[1].Group = "Not Snake"
	if p := LintSpec(s); len(p) != 1 || !strings.Contains(p[0], "snake_case") {
		t.Errorf("want a snake_case error, got %v", p)
	}
}

var rectRE = regexp.MustCompile(`<rect x="(\d+)" y="(\d+)" width="200" height="84"`)

func TestRenderSVGGrid(t *testing.T) {
	s := bigSpec(30)
	svg := RenderFlowSVG(s, s.Flows[0])
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatalf("own svg rejected: %v", err)
	}
	seen := map[string]bool{}
	for _, m := range rectRE.FindAllStringSubmatch(svg, -1) {
		key := m[1] + "," + m[2]
		if seen[key] {
			t.Errorf("two boxes share slot %s", key)
		}
		seen[key] = true
	}
	if len(seen) != 30 {
		t.Errorf("want 30 boxes, got %d", len(seen))
	}
	rows := map[string]bool{}
	for k := range seen {
		rows[strings.Split(k, ",")[1]] = true
	}
	if len(rows) != 8 {
		t.Errorf("want 8 rows, got %d", len(rows))
	}
	h := gridHeight(30)
	if !strings.Contains(svg, fmt.Sprintf(`viewBox="0 0 1000 %d"`, h+svgLineH*len(s.Flows[0].Steps)+16)) {
		t.Errorf("viewBox does not hold the grid of height %d", h)
	}
	if gridHeight(12) != svgGridH || gridHeight(1) != svgGridH {
		t.Error("up to 12 nodes the grid keeps its old height")
	}
}

func TestRenderSVGGroups(t *testing.T) {
	s := bigSpec(4)
	s.Nodes[0].Group, s.Nodes[1].Group, s.Nodes[2].Group = "billing", "billing", "auth"
	svg := RenderFlowSVG(s, s.Flows[0])
	if strings.Count(svg, `stroke="`+groupPalette[0]+`"`) != 2+1 { // two billing nodes and the legend swatch
		t.Errorf("billing nodes and swatch should share %s", groupPalette[0])
	}
	if !strings.Contains(svg, `class="legend"`) || !strings.Contains(svg, ">billing<") || !strings.Contains(svg, ">auth<") {
		t.Error("legend must name both groups")
	}
	if again := RenderFlowSVG(s, s.Flows[0]); again != svg {
		t.Error("two renders differ")
	}
	plain := bigSpec(4)
	if strings.Contains(RenderFlowSVG(plain, plain.Flows[0]), "legend") {
		t.Error("a spec with no groups has no legend")
	}
	d := RenderDrawio(s)
	if !strings.Contains(d, groupPalette[0]) || !strings.Contains(d, `value="auth"`) {
		t.Error("draw.io file must carry the group colours and legend")
	}
}
