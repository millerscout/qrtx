package qrtx

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func layeredSpec() DocSpec {
	node := func(id string) DocNode { return DocNode{ID: id, Label: "Box " + id, Role: "compute"} }
	return DocSpec{
		ID: "s", Title: "S",
		Nodes: []DocNode{node("a"), node("b"), node("c"), node("d")},
		Flows: []DocFlow{
			{ID: "f1", Title: "One", Steps: []DocStep{{From: "a", To: "b", Label: "first"}, {From: "b", To: "c", Label: "second"}}},
			{ID: "f2", Title: "Two", Steps: []DocStep{{From: "a", To: "b", Label: "other"}, {From: "b", To: "d"}}},
		},
	}
}

// S3: the edges of a spec are its steps and its Edges, each pair once.
func TestSpecEdgesUnion(t *testing.T) {
	s := layeredSpec()
	s.Edges = []DocStep{{From: "c", To: "d", Label: "link"}}
	got := specEdges(s)
	want := []layEdge{{from: "a", to: "b", label: "first / other"}, {from: "b", to: "c", label: "second"}, {from: "b", to: "d"}, {from: "c", to: "d", label: "link"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %+v, want %+v", got, want)
	}
}

// S10: a generated diagram keeps the first MaxSpecEdges edges and counts the rest.
func TestSpecEdgesLimit(t *testing.T) {
	var many []DocStep
	for i := 0; i < MaxSpecEdges+20; i++ {
		many = append(many, DocStep{From: "a", To: fmt.Sprintf("n%d", i)})
	}
	if kept, left := capEdges(many); len(kept) != MaxSpecEdges || left != 20 {
		t.Errorf("kept %d, left %d", len(kept), left)
	}
	if kept, left := capEdges(many[:5]); len(kept) != 5 || left != 0 {
		t.Errorf("kept %d, left %d", len(kept), left)
	}
}

// S3: layers follow the longest path and the order is the same on every run.
func TestLayerLayoutDeterministic(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	edges := []layEdge{{from: "a", to: "b"}, {from: "b", to: "c"}, {from: "a", to: "d"}}
	want := [][]string{{"a"}, {"b", "d"}, {"c"}}
	for i := 0; i < 3; i++ {
		if got := layerLayout(ids, edges); !reflect.DeepEqual(got, want) {
			t.Fatalf("layers = %v, want %v", got, want)
		}
	}
	if got := layerLayout([]string{"x", "y"}, nil); !reflect.DeepEqual(got, [][]string{{"x", "y"}}) {
		t.Errorf("boxes with no edge share layer 0, got %v", got)
	}
}

// S3: the edge that closes a cycle does not count for the layers.
func TestLayerLayoutCycle(t *testing.T) {
	ids := []string{"a", "b", "c"}
	edges := []layEdge{{from: "a", to: "b"}, {from: "b", to: "c"}, {from: "c", to: "a"}}
	if got, want := layerLayout(ids, edges), [][]string{{"a"}, {"b"}, {"c"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("layers = %v, want %v", got, want)
	}
}

// S11: an edge names boxes that exist, and only a flow spec has edges.
func TestLintSpecEdges(t *testing.T) {
	s := layeredSpec()
	s.Edges = []DocStep{{From: "a", To: "zz"}}
	if p := strings.Join(LintSpec(s), "\n"); !strings.Contains(p, `edge 1 names node "zz"`) {
		t.Errorf("problems %q", p)
	}
	s.Edges = []DocStep{{From: "a", To: "b"}}
	if p := LintSpec(s); len(p) != 0 {
		t.Errorf("a good edge: %v", p)
	}
	if got := strayFields(DocSpec{Kind: KindSequence, Edges: s.Edges}, KindSequence); !strings.Contains(got, "edges") {
		t.Errorf("stray fields of a sequence with edges: %q", got)
	}
}

// S1, S2: a flow picture has the whole label of each box and the words of each arrow on its line.
func TestRenderLayeredFlowLabels(t *testing.T) {
	s := layeredSpec()
	long := strings.Repeat("word ", 60)
	s.Nodes[2].Label = long
	svg := renderFlowSVG(s, s.Flows[0], svgOpts{inline: true, only: true, layered: true})
	for _, want := range []string{`class="wire lay s1"`, `class="wire lay s2"`, `>1 first<`, `>2 second<`, `class="node n-a"`, `class="node n-c"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("no %s in the picture", want)
		}
	}
	if strings.Contains(svg, `class="node n-d"`) {
		t.Error("a flow draws only the boxes its steps use")
	}
	if !strings.Contains(svg, "<title>"+strings.TrimSpace(long)+"</title>") && !strings.Contains(svg, "<title>"+long+"</title>") {
		t.Error("the whole label is not in the tooltip of the long box")
	}
	if !strings.Contains(svg, "…") {
		t.Error("a label over five lines ends with an ellipsis")
	}
	if strings.Contains(svg, "<foreignObject") || strings.Contains(svg, "<script") {
		t.Error("the picture must carry no script")
	}
}

// S3, S4: the whole picture replaces All boxes, draws every box and every edge, and numbers none.
func TestRenderWholePicture(t *testing.T) {
	s := layeredSpec()
	page := RenderHTML("Page", []DocSpec{s})
	if strings.Contains(page, "All boxes") {
		t.Error("All boxes is gone")
	}
	i := strings.Index(page, `id="v-s-__all"`)
	if i < 0 || !strings.Contains(page, `>Whole picture<`) || !strings.Contains(page[i:], `class="vp tall"`) {
		t.Fatal("no Whole picture view")
	}
	view := page[i : i+strings.Index(page[i:], "</section>")]
	if n, want := strings.Count(view, `class="wire lay"`), len(specEdges(s)); n != want {
		t.Errorf("%d arrows in the whole picture, want %d", n, want)
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		if !strings.Contains(view, `class="node n-`+id+`"`) {
			t.Errorf("box %s is missing from the whole picture", id)
		}
	}
	if !strings.Contains(view, "Links: ") {
		t.Error("the text alternative lists no links")
	}
	one := layeredSpec()
	one.Flows = one.Flows[:1]
	if strings.Contains(RenderHTML("Page", []DocSpec{one}), "Whole picture") {
		t.Error("a spec with one flow and no Edges has no Whole picture")
	}
	one.Edges = []DocStep{{From: "c", To: "d"}}
	if !strings.Contains(RenderHTML("Page", []DocSpec{one}), "Whole picture") {
		t.Error("a spec with Edges beyond its flow has a Whole picture")
	}
}

// S6: labels break at / - _ and spaces, never inside a piece.
func TestWrapLabelBreakPoints(t *testing.T) {
	lines := wrapBreak("workers/dss/internal/airtable", 12, 4)
	if strings.Join(lines, "") != "workers/dss/internal/airtable" {
		t.Errorf("lines %q lose text", lines)
	}
	for _, l := range lines {
		if len([]rune(l)) > 12 {
			t.Errorf("line %q is wider than 12", l)
		}
	}
	if got := wrapBreak("aaaaaaaaaaaaaaaaaaaa b", 8, 3); got[0] != "aaaaaaa…" {
		t.Errorf("a piece wider than the box is shortened, got %q", got)
	}
	if got := wrapBreak("one two three four five six seven", 8, 2); len(got) != 2 || !strings.HasSuffix(got[1], "…") {
		t.Errorf("text over the line limit ends with an ellipsis, got %q", got)
	}
}

// S5: every diagram of an architecture carries the imports between its
// packages, and an overview has an arrow between two layers, worded with the
// count; two packages of one layer have none between them in the overview.
func TestDocsGenArchEdges(t *testing.T) {
	var pkgs []GoPackage
	// 14 leaf packages with no directory structure: entry points under cmd,
	// services that import foundations, foundations that import nothing
	pkgs = append(pkgs, GoPackage{Dir: "x/cmd/app", Imports: []string{"x/svc1", "x/svc2"}})
	for i := 1; i <= 7; i++ {
		pkgs = append(pkgs, GoPackage{Dir: fmt.Sprintf("x/svc%d", i), Imports: []string{fmt.Sprintf("x/base%d", i)}})
	}
	for i := 1; i <= 7; i++ {
		pkgs = append(pkgs, GoPackage{Dir: fmt.Sprintf("x/base%d", i)})
	}
	v, err := archViewOf(pkgs, "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	all := checkOverviews(t, v)
	if len(v.Overviews) == 0 {
		t.Fatal("15 packages need an overview")
	}
	top := v.Overviews[0]
	label := map[string]string{}
	for _, n := range top.Nodes {
		label[n.ID] = n.Label
	}
	var arrows []string
	for _, e := range top.Edges {
		arrows = append(arrows, label[e.From]+" > "+label[e.To]+": "+e.Label)
	}
	got := strings.Join(arrows, "; ")
	// svc1 and svc2 are imported by the command (services), the other five by
	// nobody (top level); every service imports its own foundation
	for _, want := range []string{"Entry points > Services: 2 imports", "Services > Foundations: 2 imports", "Top level > Foundations: 5 imports"} {
		if !strings.Contains(got, want) {
			t.Errorf("overview arrows %q lack %q", got, want)
		}
	}
	for _, n := range top.Nodes {
		if strings.Contains(n.Label, "…") {
			t.Errorf("box %q is named by a span", n.Label)
		}
	}
	// the diagram that holds the services has the imports among them, none here
	for _, s := range all {
		if s.Title == "Architecture: Services" && len(s.Edges) != 0 {
			t.Errorf("services import foundations, not each other, got %v", s.Edges)
		}
	}
	// a small diagram carries its imports as Edges
	small, _ := archViewOf([]GoPackage{{Dir: "cmd/app", Imports: []string{"svc"}}, {Dir: "svc"}}, "syntactic")
	if e := small.Specs[0].Edges; len(e) != 1 || e[0].Label != "" {
		t.Errorf("small diagram edges %v", e)
	}
}

// S6: the directories every box shares are left off the label drawn, the
// tooltip keeps the whole path, and a spec that is not paths is drawn as is.
func TestDocsGenLabelPrefix(t *testing.T) {
	s := DocSpec{ID: "a", Title: "A", Nodes: []DocNode{
		{ID: "x", Label: "workers/dss/internal/airtable", Role: "compute", Source: "workers/dss/internal/airtable"},
		{ID: "y", Label: "workers/dss/cmd/api", Role: "compute", Source: "workers/dss/cmd/api"},
	}}
	got := displayLabels(s)
	if got["x"] != "internal/airtable" || got["y"] != "cmd/api" {
		t.Errorf("labels %v", got)
	}
	svg := renderFlowSVG(s, DocFlow{ID: "d", Title: "A"}, svgOpts{inline: true, only: true, layered: true})
	if strings.Contains(svg, ">workers/dss/internal/airtable</text>") || !strings.Contains(svg, ">internal/airtable</text>") {
		t.Error("the box must show the short label")
	}
	if !strings.Contains(svg, "<title>workers/dss/internal/airtable") {
		t.Error("the tooltip must keep the whole path")
	}
	if strings.Contains(svg, `class="ns"`) {
		t.Error("a box with a trimmed label does not repeat its path as the muted line")
	}
	plain := DocSpec{ID: "p", Title: "P", Nodes: []DocNode{{ID: "a", Label: "Entry points", Role: "user"}, {ID: "b", Label: "workers/dss", Role: "user"}}}
	if got := displayLabels(plain); got["a"] != "Entry points" || got["b"] != "workers/dss" {
		t.Errorf("mixed labels are drawn as they are: %v", got)
	}
}
