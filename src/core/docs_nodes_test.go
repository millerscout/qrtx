package qrtx

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func nodeSpec() DocSpec {
	return DocSpec{ID: "n", Title: "N", View: ViewNodes, Nodes: []DocNode{
		{ID: "a", Label: "alpha (built)", Role: "compute", Source: "a/"},
		{ID: "b", Label: "beta", Role: "compute"},
		{ID: "c", Label: "gamma", Role: "compute"},
		{ID: "d", Label: "delta", Role: "compute"},
	}, Edges: []DocStep{
		{From: "a", To: "b", Label: "12 imports"},
		{From: "a", To: "c"},
		{From: "a", To: "d"},
		{From: "b", To: "d"},
	}}
}

var nodeCircleRE = regexp.MustCompile(`<circle class="ar head" cx="(\d+)" cy="(\d+)"`)

// S1, S2: a card per box, a port per link end, a path per link that starts at
// an output port and ends at an input port, and a card tall enough for its ports.
func TestNodeViewPorts(t *testing.T) {
	svg := renderNodes(nodeSpec(), DocFlow{ID: "d", Title: "N"}, svgOpts{inline: true})
	if n := strings.Count(svg, `class="node n-`); n != 4 {
		t.Errorf("%d cards, want 4", n)
	}
	if n := strings.Count(svg, `<circle class="ar head"`); n != 8 {
		t.Errorf("%d port circles, want 8 (4 links, two ends each)", n)
	}
	if n := strings.Count(svg, `class="wire lay"`); n != 4 {
		t.Errorf("%d links, want 4", n)
	}
	// every link starts on the right edge of a card and ends on the left edge of another
	rect := regexp.MustCompile(`class="cd" x="(\d+)" y="(\d+)" width="(\d+)" height="(\d+)"`)
	cards := rect.FindAllStringSubmatch(svg, -1)
	if len(cards) != 4 {
		t.Fatalf("%d card rects", len(cards))
	}
	for _, p := range nodeCircleRE.FindAllStringSubmatch(svg, -1) {
		x, y := nodeAtoi(p[1]), nodeAtoi(p[2])
		ok := false
		for _, c := range cards {
			cx, cy, cw, ch := nodeAtoi(c[1]), nodeAtoi(c[2]), nodeAtoi(c[3]), nodeAtoi(c[4])
			if (x == cx || x == cx+cw) && y > cy+nodeHeadH && y < cy+ch {
				ok = true
			}
		}
		if !ok {
			t.Errorf("port at %d,%d is not inside a card edge", x, y)
		}
	}
	// the box with three links out has three port rows
	for _, c := range cards {
		if nodeAtoi(c[4]) == nodeHeadH+3*nodePortH+nodePadB {
			return
		}
	}
	t.Error("no card is tall enough for three ports")
}

func nodeAtoiSigned(s string) int {
	if strings.HasPrefix(s, "-") {
		return -nodeAtoi(s[1:])
	}
	return nodeAtoi(s)
}

func nodeAtoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// S1: no words on the lines of a node graph.
func TestNodeViewNoLineWords(t *testing.T) {
	svg := renderNodes(nodeSpec(), DocFlow{ID: "d", Title: "N"}, svgOpts{inline: true})
	for _, g := range regexp.MustCompile(`(?s)<g class="wire lay".*?</g>`).FindAllString(svg, -1) {
		if strings.Contains(g, "<text") {
			t.Errorf("words on a link line: %s", g)
		}
	}
	if strings.Contains(svg, `class="bt"`) {
		t.Error("a label badge in a node graph")
	}
}

// S3: the wording of a link is in its tooltip, the port text and the alt.
func TestNodeViewLinkTooltip(t *testing.T) {
	s := nodeSpec()
	svg := renderNodes(s, DocFlow{ID: "d", Title: "N"}, svgOpts{inline: true})
	if !strings.Contains(svg, "<title>alpha (built) → beta: 12 imports</title>") {
		t.Error("the tooltip of the link lacks its words")
	}
	if !strings.Contains(svg, "beta (12 imports)") {
		t.Error("the output port does not name the target with the words")
	}
	if !strings.Contains(svg, "<title>alpha (built) → gamma</title>") {
		t.Error("a link with no words has no bare tooltip")
	}
	if alt := flowAlt(s, DocFlow{}); !strings.Contains(alt, "12 imports") {
		t.Errorf("the text alternative lacks the words: %s", alt)
	}
}

// S4, S9: a spec with no view is the layered picture, and a walkthrough with
// the view keeps the layered picture.
func TestNodeViewOptIn(t *testing.T) {
	s := nodeSpec()
	s.View = ""
	if strings.Contains(renderFlowSVG(s, DocFlow{ID: "d", Title: "N"}, svgOpts{inline: true, only: true, layered: true}), "q-nodes") {
		t.Error("a spec with no view is a node graph")
	}
	s.View = ViewNodes
	if !strings.Contains(renderFlowSVG(s, DocFlow{ID: "d", Title: "N"}, svgOpts{inline: true, only: true, layered: true}), "q-nodes") {
		t.Error("a spec with view nodes is not a node graph")
	}
	s.View = "cube"
	found := false
	for _, p := range LintSpec(s) {
		found = found || strings.Contains(p, `view "cube"`)
	}
	if !found {
		t.Error("lint accepts an unknown view")
	}
	if wiki := RenderFlowSVG(nodeSpec(), DocFlow{ID: "f", Title: "F", Steps: []DocStep{{From: "a", To: "b"}}}); strings.Contains(wiki, "q-nodes") {
		t.Error("the wiki SVG is a node graph")
	}
}

// S9: a one-flow spec with no edges keeps its stepped layered picture.
func TestNodeViewWalkthroughStaysLayered(t *testing.T) {
	s := nodeSpec()
	s.Edges = nil
	s.Flows = []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "a", To: "b", Label: "go"}}}}
	page := RenderHTML("T", []DocSpec{s})
	if strings.Contains(page, `class="q-flow q-nodes"`) {
		t.Error("a walkthrough became a node graph")
	}
	if !strings.Contains(page, `class="steps sr"`) {
		t.Error("the walkthrough lost its steps")
	}
}

// S5: the generated architecture and overview specs are node graphs, their
// JSON does not carry the view, and a hand-written spec is not one.
func TestNodeViewArchitecturePages(t *testing.T) {
	o := overviewSpec("ov", "OV", []archEntry{{label: "x", pkgs: 1, role: "compute"}})
	if !nodeGraphSpec(o) {
		t.Error("the overview spec is not a node graph")
	}
	a, _, _ := archSpec("a", "A", []GoPackage{{Dir: "x"}}, "syntactic")
	if !nodeGraphSpec(a) {
		t.Error("the architecture spec is not a node graph")
	}
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), `"view"`) {
		t.Errorf("the JSON of a generated spec carries the view: %s", raw)
	}
	if nodeGraphSpec(goodSpec()) {
		t.Error("a hand-written spec is a node graph")
	}
}

// S7: the same spec renders to the same bytes, and the paths are in the markup.
func TestNodeViewDeterministic(t *testing.T) {
	a := RenderHTML("T", []DocSpec{nodeSpec()})
	b := RenderHTML("T", []DocSpec{nodeSpec()})
	if a != b {
		t.Error("two renders differ")
	}
	if !strings.Contains(a, `<path d="M`) || !strings.Contains(a, "C") {
		t.Error("the links have no path in the markup")
	}
}

// S6, S8: the drag script is in a page with a node graph and only there, and it
// redraws the links of a moved card from the same curve the page was drawn with.
func TestNodeViewDragScript(t *testing.T) {
	page := RenderHTML("T", []DocSpec{nodeSpec()})
	for _, want := range []string{"translate(", "data-dx", "qopen", "getScreenCTM"} {
		if !strings.Contains(page, strings.ReplaceAll(want, "data-dx", "dataset.dx")) {
			t.Errorf("the drag script lacks %q", want)
		}
	}
	if !strings.Contains(page, "svg.q-nodes .node") {
		t.Error("the pan does not skip a node of a node graph")
	}
	if !strings.Contains(page, "go(e.detail)") {
		t.Error("the page script does not open a box on qopen")
	}
	if nodePath(0, 0, 100, 50) != "M0 0C50 0 50 50 100 50" {
		t.Errorf("curve = %s", nodePath(0, 0, 100, 50))
	}
}

func TestNodeViewScriptOnlyWithGraph(t *testing.T) {
	s := nodeSpec()
	s.View = ""
	if page := RenderHTML("T", []DocSpec{s}); strings.Contains(page, "function redraw(") {
		t.Error("a page with no node graph carries the drag script")
	}
}

// A link that goes back is a loop that stays inside the picture, the words of a
// link survive a long box name, and a self link is not listed in the alt.
func TestNodeViewBackLinkAndLongNames(t *testing.T) {
	if p := nodePath(700, 90, 20, 90); !strings.Contains(p, "150") && !strings.Contains(p, "C840 150") {
		t.Errorf("back link is a straight line: %s", p)
	}
	s := DocSpec{ID: "n", Title: "N", View: ViewNodes, Nodes: []DocNode{
		{ID: "a", Label: "a", Role: "compute"},
		{ID: "b", Label: "very/long/package/name/of/the/target", Role: "compute"},
	}, Edges: []DocStep{{From: "a", To: "b", Label: "12 imports"}, {From: "b", To: "a"}, {From: "a", To: "a"}}}
	svg := renderNodes(s, DocFlow{ID: "d", Title: "N"}, svgOpts{inline: true})
	if !strings.Contains(svg, "(12 imports)") {
		t.Error("the words of a link were cut with a long box name")
	}
	vb := regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`).FindStringSubmatch(svg)
	// the curve itself (not its control points) stays in the picture
	for _, m := range regexp.MustCompile(`d="M(\d+) (\d+)C(-?\d+) (-?\d+) (-?\d+) (-?\d+) (\d+) (\d+)"`).FindAllStringSubmatch(svg, -1) {
		var v [8]float64
		for i := range v {
			v[i] = float64(nodeAtoiSigned(m[i+1]))
		}
		for k := 0; k <= 20; k++ {
			u := float64(k) / 20
			a, b, c, d := (1-u)*(1-u)*(1-u), 3*(1-u)*(1-u)*u, 3*(1-u)*u*u, u*u*u
			x, y := a*v[0]+b*v[2]+c*v[4]+d*v[6], a*v[1]+b*v[3]+c*v[5]+d*v[7]
			if x < 0 || x > float64(nodeAtoi(vb[1])) || y < 0 || y > float64(nodeAtoi(vb[2])) {
				t.Errorf("the curve leaves the picture at %.0f,%.0f: %v in %s", x, y, m[0], vb[0])
				break
			}
		}
	}
	if alt := flowAlt(s, DocFlow{}); strings.Contains(alt, "a to a") {
		t.Errorf("the alt lists a link that is not drawn: %s", alt)
	}
}

// S3, S5: a flow node, drawn by the box, layered and pill renderers, is named
// by its whole label when inline, and by nothing in the wiki svg.
func TestNodeNameFlow(t *testing.T) {
	long := "a<b & \"c\" and a label well past twenty two runes"
	spec := DocSpec{ID: "m", Title: "M", Nodes: []DocNode{
		{ID: "a", Label: long, Role: "orch"},
		{ID: "b", Label: "B", Role: "orch"},
	}, Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "a", To: "b", Label: "go"}}}}}
	want := `role="img" aria-label="` + html.EscapeString(long) + `"`
	flow := spec.Flows[0]
	for name, svg := range map[string]string{
		"box":     renderFlowSVG(spec, flow, svgOpts{inline: true}),
		"layered": renderLayered(spec, flow, svgOpts{inline: true}),
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("%s: no node named by its whole label", name)
		}
	}
	for name, svg := range map[string]string{"box": RenderFlowSVG(spec, flow), "layered": renderLayered(spec, flow, svgOpts{})} {
		for _, g := range strings.Split(svg, `<g class="node`)[1:] {
			if head := g[:strings.Index(g, ">")]; strings.Contains(head, "aria-label") || strings.Contains(head, "role=") || strings.Contains(head, "tabindex") {
				t.Errorf("%s: a wiki node is named or focusable: %s", name, head)
			}
		}
	}
}

// R1: every place that makes a node focusable also names it, so a renderer
// added later cannot leave a node without a name.
func TestNodeNameCalls(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		focus := strings.Count(src, "nodeFocus(") - strings.Count(src, "func nodeFocus(") - strings.Count(src, "// nodeFocus")
		name := strings.Count(src, "nodeName(") - strings.Count(src, "func nodeName(") - strings.Count(src, "// nodeName")
		if focus != name {
			t.Errorf("%s: %d nodeFocus calls and %d nodeName calls", f, focus, name)
		}
	}
}
