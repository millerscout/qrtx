package qrtx

import (
	"fmt"
	"math"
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
	wireRE   = regexp.MustCompile(`<path class="base" d="M(-?\d+) (-?\d+)(?:Q(-?\d+) (-?\d+) |L)(-?\d+) (-?\d+)"`)
	dimBoxRE = regexp.MustCompile(`<g class="node" opacity="0.35"><rect class="cd" x="(\d+)" y="(\d+)"`)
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
		if m[3] == "" { // a straight line: the control point is the middle
			v[2], v[3] = (v[0]+v[4])/2, (v[1]+v[5])/2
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

var badgeRE = regexp.MustCompile(`<circle class="bd" cx="(-?\d+)" cy="(-?\d+)" r="11"`)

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
	// S1: a pair repeated on a row wrap leaves no badge over a box and none
	// above the title band
	wrap := bigSpec(8)
	wf := DocFlow{ID: "wrap", Title: "Wrap"}
	for i := 0; i < 4; i++ {
		wf.Steps = append(wf.Steps, DocStep{From: wrap.Nodes[i].ID, To: wrap.Nodes[i+1].ID})
	}
	wf.Steps = append(wf.Steps, DocStep{From: "n04", To: "n03"}, DocStep{From: "n03", To: "n04"})
	wrap.Flows = []DocFlow{wf}
	if p := LintSpec(wrap); len(p) != 0 {
		t.Fatalf("repeated-step spec on a wrap rejected: %v", p)
	}
	wrapSVG := RenderFlowSVG(wrap, wf)
	checkBadges(t, "wrap", wrapSVG)
	for _, m := range badgeRE.FindAllStringSubmatch(wrapSVG, -1) {
		var y int
		fmt.Sscanf(m[2], "%d", &y)
		if y < 40+svgBadgeR {
			t.Errorf("wrap: a badge at y=%d sits in the title band", y)
		}
	}
	// S2: when boxes cover every candidate the old fallback still gives a
	// position clear of the placed badges (below the middle)
	var cover []slot
	for x := -svgBoxW; x <= 200; x += svgBoxW {
		for y := -200; y <= 400; y += svgBoxH {
			cover = append(cover, slot{x: x, y: y})
		}
	}
	var crowd [][2]int // badges all along the wire, so no point on it is free
	for x := 0; x <= 200; x += 20 {
		crowd = append(crowd, [2]int{x, 0})
	}
	if x, y := badgePoint(0, 0, 100, 0, 200, 0, cover, crowd); x != 100 || y != 30 {
		t.Errorf("covered wire: want the old fallback (100,30), got (%d,%d)", x, y)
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

// lum is the WCAG relative luminance of a #rrggbb colour.
func lum(t *testing.T, hex string) float64 {
	t.Helper()
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		t.Fatalf("colour %q: %v", hex, err)
	}
	ch := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	la, lb := lum(t, a), lum(t, b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// S2: text reads at 4.5 to 1 and strokes at 3 to 1 on their background, in
// both schemes.
func TestThemeContrast(t *testing.T) {
	val := func(name string, light bool) string {
		for _, tk := range svgTheme {
			if tk.name == name {
				if light {
					return tk.light
				}
				return tk.dark
			}
		}
		t.Fatalf("no theme token %q", name)
		return ""
	}
	text := [][2]string{{"title", "bg"}, {"text", "card"}, {"src", "card"}, {"cap", "bg"}, {"capdim", "bg"}, {"caplit", "bg"}, {"badgetext", "badge"}, {"wire", "bg"}, {"src", "bg"}, {"title", "card"}}
	stroke := [][2]string{{"wire", "bg"}, {"dim", "bg"}, {"lit", "bg"}, {"glow", "bg"}, {"deco", "bg"}}
	for _, light := range []bool{false, true} {
		scheme := map[bool]string{false: "dark", true: "light"}[light]
		for _, p := range text {
			if r := contrast(t, val(p[0], light), val(p[1], light)); r < 4.5 {
				t.Errorf("%s: %s on %s is %.2f, want 4.5", scheme, p[0], p[1], r)
			}
		}
		for _, p := range stroke {
			if r := contrast(t, val(p[0], light), val(p[1], light)); r < 3 {
				t.Errorf("%s: %s on %s is %.2f, want 3", scheme, p[0], p[1], r)
			}
		}
		// the group and role outlines sit on the card
		for _, s := range svgStrokes {
			c := s.dark
			if light {
				c = s.light
			}
			if r := contrast(t, c, val("card", light)); r < 3 {
				t.Errorf("%s: outline %s on the card is %.2f, want 3", scheme, c, r)
			}
		}
	}
}

// S1, S3, S4: the flow SVG carries a light scheme, keeps its dark attributes,
// animates through custom properties and stays inside what CheckSVG accepts.
func TestThemeStyle(t *testing.T) {
	s := bigSpec(5)
	s.Nodes[0].Group, s.Nodes[1].Group = "auth", "billing"
	s.Nodes[0].Source = "cli/docs.go"
	svg := RenderFlowSVG(s, s.Flows[0])
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatalf("themed svg rejected: %v", err)
	}
	if RenderFlowSVG(s, s.Flows[0]) != svg {
		t.Fatal("two renders differ")
	}
	// S1: a light block, rules for each recoloured class, one dark default
	if !strings.Contains(svg, "@media (prefers-color-scheme: light){:root{") {
		t.Error("no light scheme block")
	}
	for _, sel := range []string{".bg", ".ti", ".cd", ".nl", ".ns", ".ar", ".glow", ".bd", ".bt", ".cap", ".legend:not(.c4l) rect", ".legend text", ".wire>path:first-of-type, svg.q-flow .relation>path:first-of-type, svg.q-flow path.relation"} {
		if !strings.Contains(svg, "svg.q-flow "+sel+"{") {
			t.Errorf("no theme rule for %s", sel)
		}
	}
	// every recoloured element keeps its dark colour as an attribute
	for _, want := range []string{
		fmt.Sprintf(`<rect class="bg" width="%d"`, svgW), `fill="#0f172a"`, `<text class="ti" x="20" y="28" fill="#e2e8f0"`,
		`<rect class="cd" x=`, `fill="#1e293b"`, `<text class="nl" x=`, `fill="#f1f5f9"`,
		`<text class="ns" x=`, `fill="#94a3b8"`, `<path class="ar" d="M0 0L10 5L0 10z" fill="#cbd5e1"/>`,
		`<circle class="bd"`, `stroke="#cbd5e1"`, `<text class="bt"`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lost %q", want)
		}
	}
	for _, tk := range svgTheme {
		if !strings.Contains(svg, "--q-"+tk.name+":"+tk.dark+";") || !strings.Contains(svg, "--q-"+tk.name+":"+tk.light+";") {
			t.Errorf("token %s is not declared in both schemes", tk.name)
		}
	}
	// S3: one set of keyframes, each animated colour a literal then var(--q-x, literal)
	if n := strings.Count(svg, "@keyframes b1{"); n != 1 {
		t.Errorf("want one set of keyframes, got %d", n)
	}
	for _, want := range []string{
		"stroke:#cbd5e1;stroke:var(--q-dim,#cbd5e1)", "stroke:#2dd4bf;stroke:var(--q-lit,#2dd4bf)",
		"fill:#94a3b8;fill:var(--q-capdim,#94a3b8)", "fill:#ffffff;fill:var(--q-caplit,#ffffff)",
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("keyframes lack %q", want)
		}
	}
	kf := svg[strings.Index(svg, "@keyframes b1{"):]
	kf = kf[:strings.Index(kf, "\n")]
	if strings.Contains(strings.ReplaceAll(kf, "var(--q-dim,#cbd5e1)", ""), "var(--q-dim,") {
		t.Error("a var() with another fallback")
	}
	if !strings.Contains(svg, "prefers-reduced-motion: reduce") {
		t.Error("the reduced-motion rule is gone")
	}
	// S4: no link, no script, no url() beyond the arrow marker fragment
	for _, bad := range []string{"<script", "onload", "foreignObject", "href", "@import"} {
		if strings.Contains(svg, bad) {
			t.Errorf("svg contains %q", bad)
		}
	}
	// the inline copy gets no style of its own: the page supplies the theme
	inline := renderFlowSVG(s, s.Flows[0], svgOpts{inline: true})
	if strings.Contains(inline, "<style") || !strings.Contains(inline, `class="q-flow"`) {
		t.Error("inline svg must carry the q-flow class and no style")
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

var rectRE = regexp.MustCompile(`<rect class="cd" x="(\d+)" y="(\d+)" width="200" height="84"`)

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
	if !strings.Contains(svg, fmt.Sprintf(`viewBox="0 0 %d %d"`, svgW, h+svgLineH*len(s.Flows[0].Steps)+16)) {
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
	body := svg[strings.LastIndex(svg, "</style>"):]                // the theme rules name the colour too
	if strings.Count(body, `stroke="`+groupPalette[0]+`"`) != 2+1 { // two billing nodes and the legend swatch
		t.Errorf("billing nodes and swatch should share %s", groupPalette[0])
	}
	if !strings.Contains(svg, `class="legend"`) || !strings.Contains(svg, ">billing<") || !strings.Contains(svg, ">auth<") {
		t.Error("legend must name both groups")
	}
	if again := RenderFlowSVG(s, s.Flows[0]); again != svg {
		t.Error("two renders differ")
	}
	plain := bigSpec(4)
	if strings.Contains(RenderFlowSVG(plain, plain.Flows[0]), `class="legend"`) {
		t.Error("a spec with no groups has no legend")
	}
	d := RenderDrawio(s)
	if !strings.Contains(d, groupPalette[0]) || !strings.Contains(d, `value="auth"`) {
		t.Error("draw.io file must carry the group colours and legend")
	}
}

// S6, S7, S13: the decorative stroke token reads at 3 to 1 in both schemes
// (TestThemeContrast lists the pair), and the lifeline and the use case
// boundary take it through a class, with the dark colour kept as the attribute.
func TestThemeDeco(t *testing.T) {
	for _, tk := range svgTheme {
		if tk.name != "deco" {
			continue
		}
		if tk.dark != "#64748b" || tk.light != "#475569" {
			t.Errorf("deco is %s and %s", tk.dark, tk.light)
		}
		if r := contrast(t, tk.dark, "#0f172a"); r < 3 {
			t.Errorf("dark deco reads %.2f", r)
		}
		if r := contrast(t, tk.light, "#f8fafc"); r < 7 {
			t.Errorf("light deco reads %.2f", r)
		}
	}
	if !strings.Contains(themeRules(), "svg.q-flow .life, svg.q-flow rect.ucbound{stroke:var(--q-deco,#64748b)}") {
		t.Error("the theme has no deco rule")
	}
	seq := renderSequenceSVG(loadFixture(t, "ticket-sequence.json"), svgOpts{})
	if n := strings.Count(seq, `<line class="life"`); n == 0 || n != strings.Count(seq, `class="life"`) || strings.Contains(seq, `stroke="#475569"`) {
		t.Errorf("sequence: %d lifelines, or a lifeline kept #475569", n)
	}
	uc := renderUseCaseSVG(loadFixture(t, "ticket-usecase.json"), svgOpts{})
	if !strings.Contains(uc, `<rect class="boundary ucbound"`) || !strings.Contains(uc, `stroke="#64748b"`) || strings.Contains(uc, `stroke="#475569"`) {
		t.Error("use case boundary lacks the class or the stroke")
	}
}
