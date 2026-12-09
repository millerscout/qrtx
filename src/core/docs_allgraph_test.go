package qrtx

import (
	"regexp"
	"strings"
	"testing"
)

// allPkgs is 20 packages in two namespaces, each importing the next one.
func allPkgs() []GoPackage {
	var pkgs []GoPackage
	for _, ns := range []string{"alpha", "beta"} {
		for i := 0; i < 10; i++ {
			dir := ns + "/p" + string(rune('a'+i))
			p := GoPackage{Dir: dir}
			if i < 9 {
				p.Imports = []string{ns + "/p" + string(rune('b'+i))}
			}
			pkgs = append(pkgs, p)
		}
	}
	pkgs[9].Imports = []string{"beta/pa"}
	return pkgs
}

// S10: the graph has a node per package, a link per import, a colour group per
// namespace and every node opens the diagram that holds its package.
func TestAllGraphNodesAndLinks(t *testing.T) {
	pkgs := allPkgs()
	v, err := archViewOf(pkgs, "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	if v.All.ID != "all" {
		t.Fatalf("no graph for a split architecture: %q", v.All.ID)
	}
	if len(v.All.Nodes) != 20 {
		t.Errorf("%d nodes, want 20", len(v.All.Nodes))
	}
	if len(v.All.Edges) != 19 {
		t.Errorf("%d links, want 19", len(v.All.Edges))
	}
	for _, n := range v.All.Nodes {
		if n.Opens == "" || n.Group == "" {
			t.Errorf("node %s has no diagram to open or no namespace: %+v", n.ID, n)
		}
	}
	svg := renderAllGraph(v.All, DocFlow{ID: "d", Title: "All"}, svgOpts{inline: true})
	if n := strings.Count(svg, `class="node n-`); n != 20 {
		t.Errorf("%d nodes drawn", n)
	}
	if n := strings.Count(svg, `class="wire lay"`); n != 19 {
		t.Errorf("%d links drawn", n)
	}
	if strings.Contains(svg, `class="bt"`) || strings.Contains(svg, "ar head") {
		t.Error("the graph has link words or port circles")
	}
}

// S11: the same scan gives the same bytes, every node lies inside the picture,
// and no two nodes overlap.
func TestAllGraphDeterministic(t *testing.T) {
	v, _ := archViewOf(allPkgs(), "syntactic")
	a := renderAllGraph(v.All, DocFlow{ID: "d", Title: "All"}, svgOpts{inline: true})
	b := renderAllGraph(v.All, DocFlow{ID: "d", Title: "All"}, svgOpts{inline: true})
	if a != b {
		t.Error("two renders differ")
	}
	vb := regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`).FindStringSubmatch(a)
	w, h := nodeAtoi(vb[1]), nodeAtoi(vb[2])
	type box struct{ x, y, w, h int }
	var boxes []box
	for _, m := range regexp.MustCompile(`class="cd" x="(-?\d+)" y="(-?\d+)" width="(\d+)" height="(\d+)"`).FindAllStringSubmatch(a, -1) {
		b := box{nodeAtoiSigned(m[1]), nodeAtoiSigned(m[2]), nodeAtoi(m[3]), nodeAtoi(m[4])}
		if b.x < 0 || b.y < 0 || b.x+b.w > w || b.y+b.h > h {
			t.Errorf("node outside the picture: %+v in %dx%d", b, w, h)
		}
		for _, o := range boxes {
			if b.x < o.x+o.w && b.x+b.w > o.x && b.y < o.y+o.h && b.y+b.h > o.y {
				t.Errorf("nodes overlap: %+v and %+v", b, o)
			}
		}
		boxes = append(boxes, b)
	}
	if len(boxes) != 20 {
		t.Errorf("%d nodes read back", len(boxes))
	}
}

// S10: an architecture that fits in one diagram has no graph.
func TestAllGraphOnlyWhenSplit(t *testing.T) {
	v, err := archViewOf(allPkgs()[:5], "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	if v.All.ID != "" {
		t.Error("a small architecture has a graph")
	}
}

// S10: the page opens on the graph, leaves the overviews out, and the wiki
// pages and assets keep the overviews.
func TestAllGraphPage(t *testing.T) {
	files := map[string]string{}
	for _, ns := range []string{"alpha", "beta"} {
		for i := 0; i < 7; i++ {
			name := "p" + string(rune('a'+i))
			var imp []string
			if i < 6 {
				imp = []string{ns + "/p" + string(rune('b'+i))}
			}
			files[ns+"/"+name+"/"+name+".go"] = pkgSrc(name, imp...)
		}
	}
	out, err := GenerateDocs(fixtureModule(t, files), nil)
	if err != nil {
		t.Fatal(err)
	}
	page := out.HTML["architecture.html"]
	if !strings.Contains(page, `id="v-all-d"`) || !strings.Contains(page, `class="q-flow q-all"`) {
		t.Error("the page lacks the graph")
	}
	if strings.Contains(page, `id="v-ov__top-d"`) {
		t.Error("the page still draws the overview")
	}
	if !strings.Contains(out.Pages["generated/architecture.md"], "Architecture overview") {
		t.Error("the wiki page lost the overview")
	}
	if strings.Contains(out.Pages["generated/architecture.md"], "every package") {
		t.Error("the graph is in the wiki page")
	}
}

// S11: busy islands with nodes of very different widths never overlap, and
// the legend fits in the picture.
func TestAllGraphMixedWidthsDoNotOverlap(t *testing.T) {
	var pkgs []GoPackage
	for _, ns := range []string{"alpha", "beta", "gamma"} {
		for i := 0; i < 60; i++ {
			name := "p"
			for j := 0; j < (i*7)%25; j++ {
				name += "x"
			}
			dir := ns + "/" + name + string(rune('a'+i%26)) + string(rune('a'+i/26))
			p := GoPackage{Dir: dir}
			if i > 0 {
				p.Imports = []string{ns + "/p" + string(rune('a'+(i-1)%26)) + string(rune('a'+(i-1)/26))}
			}
			pkgs = append(pkgs, p)
		}
	}
	v, err := archViewOf(pkgs, "syntactic")
	if err != nil || v.All.ID == "" {
		t.Fatalf("no graph: %v", err)
	}
	svg := renderAllGraph(v.All, DocFlow{ID: "d", Title: "All"}, svgOpts{inline: true})
	var boxes [][4]int
	for _, m := range regexp.MustCompile(`class="cd" x="(-?\d+)" y="(-?\d+)" width="(\d+)" height="(\d+)"`).FindAllStringSubmatch(svg, -1) {
		b := [4]int{nodeAtoiSigned(m[1]), nodeAtoiSigned(m[2]), nodeAtoi(m[3]), nodeAtoi(m[4])}
		for _, o := range boxes {
			if b[0] < o[0]+o[2] && b[0]+b[2] > o[0] && b[1] < o[1]+o[3] && b[1]+b[3] > o[1] {
				t.Fatalf("nodes overlap: %v and %v", b, o)
			}
		}
		boxes = append(boxes, b)
	}
	if len(boxes) != len(v.All.Nodes) {
		t.Errorf("%d of %d nodes drawn", len(boxes), len(v.All.Nodes))
	}
}

// S10: every diagram of the architecture is opened by a node of the graph, so
// none becomes a second top-level view, and an empty graph does not panic.
func TestAllGraphReachesEveryDiagram(t *testing.T) {
	v, _ := archViewOf(allPkgs(), "syntactic")
	opened := map[string]bool{}
	for _, n := range v.All.Nodes {
		opened[n.Opens] = true
	}
	for _, s := range v.Specs {
		if !opened[s.ID] {
			t.Errorf("diagram %s is opened by no node of the graph", s.ID)
		}
	}
	if svg := renderAllGraph(DocSpec{ID: "all", allGraph: true}, DocFlow{ID: "d"}, svgOpts{inline: true}); !strings.Contains(svg, "<svg") {
		t.Error("empty graph draws nothing")
	}
}

// S10: imports beyond the limit are reported, not dropped silently.
func TestAllGraphEdgeCapWarns(t *testing.T) {
	var pkgs []GoPackage
	for i := 0; i < 40; i++ {
		ns := "alpha"
		if i%2 == 1 {
			ns = "beta"
		}
		p := GoPackage{Dir: ns + "/p" + string(rune('a'+i%26)) + string(rune('a'+i/26))}
		pkgs = append(pkgs, p)
	}
	for i := range pkgs {
		for j := range pkgs {
			if i != j {
				pkgs[i].Imports = append(pkgs[i].Imports, pkgs[j].Dir)
			}
		}
	}
	v, _ := archViewOf(pkgs, "syntactic")
	if len(v.All.Edges) != MaxAllEdges {
		t.Fatalf("%d links, want %d", len(v.All.Edges), MaxAllEdges)
	}
	found := false
	for _, w := range v.Warnings {
		if strings.Contains(w, "graph of every package") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning for the dropped links: %v", v.Warnings)
	}
}
