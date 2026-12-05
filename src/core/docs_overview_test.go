package qrtx

import (
	"fmt"
	"strings"
	"testing"
)

func archPkgs(dirs ...string) []GoPackage {
	out := make([]GoPackage, len(dirs))
	for i, d := range dirs {
		out[i] = GoPackage{Dir: d}
	}
	return out
}

// checkOverviews verifies the promises every overview keeps: at most 12 boxes,
// a passing lint, and every box opening a diagram that exists.
func checkOverviews(t *testing.T, v ArchView) map[string]DocSpec {
	t.Helper()
	all := map[string]DocSpec{}
	for _, s := range append(append([]DocSpec(nil), v.Overviews...), v.Specs...) {
		if _, dup := all[s.ID]; dup {
			t.Errorf("diagram id %q is used twice", s.ID)
		}
		all[s.ID] = s
	}
	for _, s := range v.Overviews {
		if len(s.Nodes) > MaxSpecNodes {
			t.Errorf("%s has %d boxes", s.ID, len(s.Nodes))
		}
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("%s: %v", s.ID, p)
		}
		for _, n := range s.Nodes {
			if _, ok := all[n.Opens]; !ok {
				t.Errorf("%s: box %s opens %q, which does not exist", s.ID, n.ID, n.Opens)
			}
		}
	}
	return all
}

// S8: a split architecture gets an overview of its namespaces; a single
// diagram gets none.
func TestDocsGenSplitOverview(t *testing.T) {
	var dirs []string
	for i := 1; i <= 7; i++ {
		dirs = append(dirs, fmt.Sprintf("pkg/a%02d", i), fmt.Sprintf("svc/b%02d", i))
	}
	dirs = append(dirs, "cmd/app")
	v, err := archViewOf(archPkgs(dirs...), "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	all := checkOverviews(t, v)
	if len(v.Overviews) != 1 || v.Overviews[0].ID != "ov__top" {
		t.Fatalf("want one overview, got %d", len(v.Overviews))
	}
	top := v.Overviews[0]
	if len(top.Nodes) != 3 || len(top.Flows) != 0 {
		t.Errorf("want 3 namespace boxes and no flow, got %+v", top.Nodes)
	}
	for _, n := range top.Nodes {
		if !strings.HasPrefix(n.Label, "(") { // the count comes first, so a long name is the part that is cut
			t.Errorf("box %q shows no package count", n.Label)
		}
	}
	if all[top.Nodes[0].Opens].ID == "" {
		t.Error("a box opens nothing")
	}

	one, _ := archViewOf(archPkgs("cmd/app", "pkg/a01"), "syntactic")
	if len(one.Overviews) != 0 {
		t.Error("an architecture that fits in one diagram gets no overview")
	}
}

// S11: small namespaces share a diagram and so a target, a big namespace has
// an overview of its own, a namespace of one directory is cut into slices, and
// twenty top-level directories never make an overview of more than 12 boxes.
func TestDocsGenOverviewShapes(t *testing.T) {
	var dirs []string
	for i := 1; i <= 30; i++ {
		dirs = append(dirs, fmt.Sprintf("big/s%02d/x", i))
	}
	for i := 1; i <= 30; i++ {
		dirs = append(dirs, fmt.Sprintf("only/sub/x%02d", i))
	}
	dirs = append(dirs, "tiny1/x", "tiny2/x")
	v, err := archViewOf(archPkgs(dirs...), "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	all := checkOverviews(t, v)
	to := map[string]string{}
	for _, n := range v.Overviews[0].Nodes {
		to[strings.SplitN(n.Label, ") ", 2)[1]] = n.Opens
	}
	if to["tiny1"] == "" || to["tiny1"] != to["tiny2"] {
		t.Errorf("two small namespaces share one diagram: %v", to)
	}
	if ov, ok := all[to["big"]]; !ok || !strings.HasPrefix(to["big"], "ov_") || len(ov.Flows) != 0 {
		t.Errorf("a big namespace opens an overview of its own: %v", to)
	}
	sliced := all[to["only"]]
	if len(sliced.Nodes) != 3 {
		t.Errorf("a namespace of one directory has one box per slice, got %d", len(sliced.Nodes))
	}
	for _, n := range sliced.Nodes {
		if !strings.HasPrefix(n.Opens, "arch_only_part") {
			t.Errorf("slice box opens %q", n.Opens)
		}
	}

	var wide []string
	for i := 1; i <= 20; i++ {
		wide = append(wide, fmt.Sprintf("d%02d/p", i), fmt.Sprintf("d%02d/q", i), fmt.Sprintf("d%02d/r", i))
	}
	w, _ := archViewOf(archPkgs(wide...), "syntactic")
	checkOverviews(t, w)
	if len(w.Overviews) < 3 {
		t.Errorf("20 namespaces need an overview of overviews, got %d overviews", len(w.Overviews))
	}
	if w.Overviews[0].ID != "ov__top" || len(w.Overviews[0].Nodes) > MaxSpecNodes {
		t.Errorf("top overview: %s with %d boxes", w.Overviews[0].ID, len(w.Overviews[0].Nodes))
	}
}

// The overview reaches the architecture page: its boxes open the diagrams of
// the same page, and the wiki page lists the links.
func TestDocsGenOverviewPage(t *testing.T) {
	files := map[string]string{"cmd/app/main.go": pkgSrc("main")}
	for i := 1; i <= 7; i++ {
		files[fmt.Sprintf("pkg/a%02d/a.go", i)] = pkgSrc("a")
		files[fmt.Sprintf("svc/b%02d/b.go", i)] = pkgSrc("b")
	}
	out, err := GenerateDocs(fixtureModule(t, files), nil)
	if err != nil {
		t.Fatal(err)
	}
	page := out.HTML["architecture.html"]
	if !strings.Contains(page, `id="v-ov__top-d"`) || !strings.Contains(page, `data-opens=`) {
		t.Error("the architecture page lacks the overview or its links")
	}
	if !strings.Contains(out.Pages["generated/architecture.md"], "opens [Architecture: ") {
		t.Errorf("the wiki page lists no links:\n%s", out.Pages["generated/architecture.md"])
	}
	if _, ok := out.Assets["generated/ov__top.svg"]; !ok {
		t.Error("the overview has no SVG asset")
	}
}

// A directory called arch or ov cannot take the id of an overview.
func TestDocsGenOverviewIDsDoNotClash(t *testing.T) {
	var dirs []string
	for _, top := range []string{"arch", "ov", "arch_x"} {
		for i := 1; i <= 13; i++ {
			dirs = append(dirs, fmt.Sprintf("%s/p%02d", top, i))
		}
	}
	v, _ := archViewOf(archPkgs(dirs...), "syntactic")
	checkOverviews(t, v)
	if v.Overviews[0].ID != "ov__top" {
		t.Fatalf("top overview %s", v.Overviews[0].ID)
	}
	for _, n := range v.Overviews[0].Nodes {
		if n.Opens == v.Overviews[0].ID {
			t.Errorf("box %s opens its own overview", n.ID)
		}
	}
}

// A long namespace name is cut in the drawing, never the package count.
func TestDocsGenOverviewLongNameKeepsCount(t *testing.T) {
	var dirs []string
	for i := 1; i <= 13; i++ {
		dirs = append(dirs, fmt.Sprintf("src/qrtx-tracker-github-enterprise/p%02d", i), fmt.Sprintf("src/qrtx-tracker-kaneo-oidc/p%02d", i))
	}
	v, _ := archViewOf(archPkgs(dirs...), "syntactic")
	checkOverviews(t, v)
	for _, s := range v.Overviews {
		svg := RenderFlowSVG(s, DocFlow{ID: "d", Title: s.Title})
		for _, n := range s.Nodes {
			if !strings.Contains(svg, ">("+strings.SplitN(n.Label[1:], ")", 2)[0]+") ") {
				t.Errorf("%s: the count of %q is not drawn", s.ID, n.Label)
			}
		}
	}
}
