package qrtx

import (
	"fmt"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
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
		if !strings.HasSuffix(n.Sub, "package") && !strings.HasSuffix(n.Sub, "packages") { // the count is its own line, so a long name is the part that is cut
			t.Errorf("box %q shows no package count: %q", n.Label, n.Sub)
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
		to[n.Label] = n.Opens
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
		if !strings.HasPrefix(n.Opens, "arch_only_top_level_") {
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
	// the page opens on the graph of every package, whose nodes open the
	// diagrams; the overviews stay in the wiki page and the assets
	if !strings.Contains(page, `id="v-all-d"`) || !strings.Contains(page, `data-opens=`) {
		t.Error("the architecture page lacks the graph or its links")
	}
	if !strings.Contains(out.Pages["generated/architecture.md"], "Architecture overview") {
		t.Error("the wiki page lacks the overview")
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
			if !strings.Contains(svg, ">"+n.Sub+"<") {
				t.Errorf("%s: the count of %q is not drawn", s.ID, n.Label)
			}
		}
	}
}

// checkIDs verifies that every diagram id and every opens of an architecture
// view is a form the wiki and the lint accept, and that every box opens a
// diagram of the view.
func checkIDs(t *testing.T, v ArchView) {
	t.Helper()
	have := map[string]bool{}
	specs := append(append([]DocSpec(nil), v.Overviews...), v.Specs...)
	for _, s := range specs {
		have[s.ID] = true
		if !specIDRE.MatchString(s.ID) {
			t.Errorf("diagram id %q is not snake_case", s.ID)
		}
		if _, err := wiki.CleanPath("generated/" + s.ID + "__f.svg"); err != nil {
			t.Errorf("diagram id %q is not a valid wiki path: %v", s.ID, err)
		}
	}
	for _, s := range v.Overviews {
		for _, n := range s.Nodes {
			if !opensRE.MatchString(n.Opens) || !have[n.Opens] {
				t.Errorf("%s: box %s opens %q: not a valid id of this view", s.ID, n.ID, n.Opens)
			}
		}
	}
}

// S5, S6, S9: 150 top-level directories, three levels of nesting and a
// directory of 120 packages keep every overview at 12 boxes or fewer, and every
// id and target valid, including the tenth slice and later.
func TestDocsGenOverviewShapesLarge(t *testing.T) {
	var wide []string
	for i := 1; i <= 150; i++ {
		wide = append(wide, fmt.Sprintf("t%03d/x", i))
	}
	w, err := archViewOf(archPkgs(wide...), "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	checkOverviews(t, w)
	checkIDs(t, w)
	if w.Overviews[0].ID != "ov__top" || len(w.Overviews[0].Nodes) > MaxSpecNodes {
		t.Errorf("S5: top overview %s has %d boxes", w.Overviews[0].ID, len(w.Overviews[0].Nodes))
	}

	var nested []string
	for i := 1; i <= 40; i++ {
		nested = append(nested, fmt.Sprintf("a/b/c%02d/x", i))
	}
	nested = append(nested, "other/x")
	n, err := archViewOf(archPkgs(nested...), "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	all := checkOverviews(t, n)
	checkIDs(t, n)
	// S6: from the top a click path reaches a diagram that holds packages
	cur := n.Overviews[0]
	for depth := 0; cur.Nodes[0].Opens != "" && depth < 10; depth++ {
		next, ok := all[cur.Nodes[0].Opens]
		if !ok {
			t.Fatalf("S6: %s: first box opens %q, which does not exist", cur.ID, cur.Nodes[0].Opens)
		}
		cur = next
	}
	if len(cur.Nodes) == 0 || cur.Nodes[0].Source == "" {
		t.Errorf("S6: the click path ends in %s, which is not a diagram of packages", cur.ID)
	}

	var big []string
	for i := 1; i <= 120; i++ {
		big = append(big, fmt.Sprintf("only/x%03d", i))
	}
	b, err := archViewOf(archPkgs(big...), "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	checkOverviews(t, b)
	checkIDs(t, b)
	ids := map[string]bool{}
	for _, s := range append(append([]DocSpec(nil), b.Overviews...), b.Specs...) {
		ids[s.ID] = true
	}
	for _, want := range []string{"arch_top_level_9_of_10", "arch_top_level_10_of_10"} {
		if !ids[want] {
			t.Errorf("S9: no diagram %s among %v", want, ids)
		}
	}
}

// S6: no box label or diagram title of a generated architecture says "part N"
// or shows the id "arch"; the parts of a directory of packages are named by
// their layer and the count is the second line of the box.
func TestDocsGenNoPartNames(t *testing.T) {
	var dirs []string
	for i := 1; i <= 30; i++ {
		dirs = append(dirs, fmt.Sprintf("only/sub/x%02d", i))
	}
	dirs = append(dirs, "tiny/x", "cmd/app")
	v, err := archViewNamed(archPkgs(dirs...), "syntactic", "shop")
	if err != nil {
		t.Fatal(err)
	}
	all := checkOverviews(t, v)
	specs := append(append([]DocSpec(nil), v.Overviews...), v.Specs...)
	for _, s := range specs {
		if strings.Contains(s.Title, "part ") || strings.Contains(s.Title, " arch") {
			t.Errorf("title %q names a part or the id arch", s.Title)
		}
		for _, n := range s.Nodes {
			if strings.Contains(n.Label, "part ") || n.Label == "arch" {
				t.Errorf("%s: label %q names a part or the id arch", s.ID, n.Label)
			}
		}
	}
	if v.Overviews[0].Title != "Architecture overview: shop" {
		t.Errorf("top overview title %q", v.Overviews[0].Title)
	}
	sliced := all[func() string {
		for _, n := range v.Overviews[0].Nodes {
			if n.Label == "only" {
				return n.Opens
			}
		}
		return ""
	}()]
	if len(sliced.Nodes) != 3 || sliced.Nodes[0].Label != "Top level 1 of 3" || sliced.Nodes[0].Sub == "" {
		t.Errorf("slices of one directory: %+v", sliced.Nodes)
	}
	if got := packagesText(1); got != "1 package" {
		t.Errorf("one package reads %q", got)
	}
}
