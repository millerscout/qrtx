package qrtx

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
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

// flowSpec is a 17-node spec whose one flow uses nodes 16, 2, 8, 4 and 11.
func flowSpec() (DocSpec, DocFlow) {
	s := bigSpec(17)
	ids := []string{"n16", "n02", "n08", "n04", "n11"}
	f := DocFlow{ID: "pick", Title: "Pick"}
	for i := 0; i+1 < len(ids); i++ {
		f.Steps = append(f.Steps, DocStep{From: ids[i], To: ids[i+1]})
	}
	s.Flows = []DocFlow{f}
	return s, f
}

func TestFlowOrder(t *testing.T) {
	s, f := flowSpec()
	got := flowOrder(s, f)
	if len(got) != 17 {
		t.Fatalf("want all 17 nodes, got %d", len(got))
	}
	want := []string{"n16", "n02", "n08", "n04", "n11", "n00", "n01", "n03", "n05"}
	for i, id := range want {
		if got[i] != id {
			t.Errorf("slot %d: want %s, got %s", i, id, got[i])
		}
	}
	// S1: the used nodes take the first slots in step order
	for k := 0; k < 4; k++ {
		if flowSlot(k) != nodeSlot(k) {
			t.Errorf("row one is left to right: slot %d", k)
		}
	}
	// S2: the fifth node sits under the fourth, not under the first
	if a, b := flowSlot(3), flowSlot(4); a.x != b.x || b.y <= a.y {
		t.Errorf("slot 4 should sit under slot 3, got %v and %v", a, b)
	}
	// S3: an unused node keeps a slot of its own and all slots differ
	seen := map[slot]bool{}
	for k := range got {
		if seen[flowSlot(k)] {
			t.Errorf("slot %d repeats", k)
		}
		seen[flowSlot(k)] = true
	}
	svg := RenderFlowSVG(s, f)
	if n := strings.Count(svg, `opacity="0.35"`); n != 12 {
		t.Errorf("want 12 dimmed boxes, got %d", n)
	}
	if RenderFlowSVG(s, f) != svg {
		t.Error("the same input must give the same bytes")
	}
	// S1: no wire crosses a box the flow does not use
	checkWiresClear(t, "pick", svg)
	chain := bigSpec(12)
	checkWiresClear(t, "chain", RenderFlowSVG(chain, chain.Flows[0]))
}

var (
	wireRE   = regexp.MustCompile(`<path class="base" d="M(-?\d+) (-?\d+)Q(-?\d+) (-?\d+) (-?\d+) (-?\d+)"`)
	dimBoxRE = regexp.MustCompile(`<g class="node" opacity="0.35"><rect x="(\d+)" y="(\d+)"`)
)

// checkWiresClear fails when a sampled point of a wire of svg lies inside a
// dimmed box.
func checkWiresClear(t *testing.T, name, svg string) {
	t.Helper()
	atoi := func(s string) int {
		n := 0
		fmt.Sscanf(s, "%d", &n)
		return n
	}
	var dim [][2]int
	for _, m := range dimBoxRE.FindAllStringSubmatch(svg, -1) {
		dim = append(dim, [2]int{atoi(m[1]), atoi(m[2])})
	}
	wires := wireRE.FindAllStringSubmatch(svg, -1)
	if len(wires) == 0 {
		t.Fatalf("%s: no wire found", name)
	}
	for i, m := range wires {
		v := make([]int, 6)
		for j := range v {
			v[j] = atoi(m[j+1])
		}
		for k := 1; k < 16; k++ {
			a, b, c := (16-k)*(16-k), 2*k*(16-k), k*k
			x, y := (a*v[0]+b*v[2]+c*v[4])/256, (a*v[1]+b*v[3]+c*v[5])/256
			for _, p := range dim {
				if x > p[0] && x < p[0]+svgBoxW && y > p[1] && y < p[1]+svgBoxH {
					t.Errorf("%s: wire %d passes through the unused box at %v (point %d,%d)", name, i+1, p, x, y)
				}
			}
		}
	}
}

var badgeRE = regexp.MustCompile(`<circle cx="(-?\d+)" cy="(-?\d+)" r="11"`)

// checkBadges fails when a badge overlaps a box or another badge in svg.
func checkBadges(t *testing.T, name, svg string) {
	t.Helper()
	atoi := func(s string) int {
		n := 0
		fmt.Sscanf(s, "%d", &n)
		return n
	}
	var boxes [][2]int
	for _, m := range rectRE.FindAllStringSubmatch(svg, -1) {
		boxes = append(boxes, [2]int{atoi(m[1]), atoi(m[2])})
	}
	var bs [][2]int
	for _, m := range badgeRE.FindAllStringSubmatch(svg, -1) {
		bs = append(bs, [2]int{atoi(m[1]), atoi(m[2])})
	}
	if len(bs) == 0 {
		t.Fatalf("%s: no badge found", name)
	}
	for i, b := range bs {
		for _, p := range boxes {
			if b[0]+svgBadgeR > p[0] && b[0]-svgBadgeR < p[0]+svgBoxW && b[1]+svgBadgeR > p[1] && b[1]-svgBadgeR < p[1]+svgBoxH {
				t.Errorf("%s: badge %d at %v overlaps the box at %v", name, i+1, b, p)
			}
		}
		for j := i + 1; j < len(bs); j++ {
			if iabs(b[0]-bs[j][0]) < 2*svgBadgeR && iabs(b[1]-bs[j][1]) < 2*svgBadgeR {
				t.Errorf("%s: badges %d and %d overlap", name, i+1, j+1)
			}
		}
	}
}

func TestBadgePlacement(t *testing.T) {
	// S4: a chain through 12 nodes has short wires between neighbours
	chain := bigSpec(12)
	checkBadges(t, "chain", RenderFlowSVG(chain, chain.Flows[0]))
	// S5: the picked flow has diagonal and row-wrapping wires
	s, f := flowSpec()
	checkBadges(t, "pick", RenderFlowSVG(s, f))
	// S4: a round trip puts two wires between the same two boxes
	back := bigSpec(3)
	back.Flows[0].Steps = []DocStep{{From: "n00", To: "n01"}, {From: "n01", To: "n00"}, {From: "n01", To: "n02"}}
	checkBadges(t, "back", RenderFlowSVG(back, back.Flows[0]))
	// a step repeated on the same pair shares one curve: the badges still
	// must not stack (boxes may be unavoidable between boxes this close)
	rep := bigSpec(3)
	rep.Flows[0].Steps = []DocStep{{From: "n00", To: "n01"}, {From: "n01", To: "n02"}, {From: "n02", To: "n01"}, {From: "n01", To: "n02"}}
	if p := LintSpec(rep); len(p) != 0 {
		t.Fatalf("repeated-step spec rejected: %v", p)
	}
	var bs [][2]int
	for _, m := range badgeRE.FindAllStringSubmatch(RenderFlowSVG(rep, rep.Flows[0]), -1) {
		var x, y int
		fmt.Sscanf(m[1], "%d", &x)
		fmt.Sscanf(m[2], "%d", &y)
		bs = append(bs, [2]int{x, y})
	}
	if len(bs) != 4 {
		t.Fatalf("want 4 badges, got %d", len(bs))
	}
	for i := range bs {
		for j := i + 1; j < len(bs); j++ {
			if iabs(bs[i][0]-bs[j][0]) < 2*svgBadgeR && iabs(bs[i][1]-bs[j][1]) < 2*svgBadgeR {
				t.Errorf("repeated step: badges %d and %d stack", i+1, j+1)
			}
		}
	}
	// the helper itself: the middle of a long free wire is kept
	if x, y := badgePoint(0, 0, 100, 0, 200, 0, nil, nil); x != 100 || y != 0 {
		t.Errorf("free wire: want the middle (100,0), got (%d,%d)", x, y)
	}
	// and a box on the middle moves the badge along the wire
	if x, _ := badgePoint(0, 0, 100, 0, 200, 0, []slot{{x: 60, y: -40}}, nil); x == 100 {
		t.Error("a box on the middle must move the badge")
	}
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
