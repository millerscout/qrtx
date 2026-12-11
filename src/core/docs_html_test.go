package qrtx

import (
	"strings"
	"testing"
)

func TestRenderHTMLPanZoom(t *testing.T) {
	s := renderSpec()
	page := RenderHTML("Page", []DocSpec{s})
	for _, want := range []string{
		`class="vp`, `class="zin"`, `class="zout"`, `class="zfit"`,
		"pointerdown", "pointermove", "setPointerCapture", "{passive:false}", "dblclick", "translate(", "scale(",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// the page stays self-contained: no network, no library, no link
	for _, bad := range []string{"http://", "https://", "<link", "src=", "fetch(", "XMLHttpRequest", "import("} {
		if strings.Contains(page, bad) {
			t.Errorf("page contains %q", bad)
		}
	}
	if again := RenderHTML("Page", []DocSpec{s}); again != page {
		t.Error("two renders differ")
	}
}

func TestRenderHTMLAnimateOptIn(t *testing.T) {
	s := renderSpec()
	still := RenderHTMLWith("Page", []DocSpec{s}, false)
	if still != RenderHTML("Page", []DocSpec{s}) {
		t.Error("RenderHTML must be the unanimated page")
	}
	if strings.Contains(still, "@keyframes") || strings.Contains(still, "prefers-reduced-motion") {
		t.Error("the default page carries animation")
	}
	moving := RenderHTMLWith("Page", []DocSpec{s}, true)
	i := strings.Index(moving, "@media (prefers-reduced-motion: no-preference)")
	j := strings.Index(moving, "@keyframes")
	if i < 0 || j < i {
		t.Fatal("the animation must sit inside the no-preference media block")
	}
	if strings.Count(moving, "@keyframes") != 2 || strings.Contains(moving[:i], "animation:") {
		t.Error("nothing may animate outside the media block")
	}
	if again := RenderHTMLWith("Page", []DocSpec{s}, true); again != moving {
		t.Error("two animated renders differ")
	}
}

func TestRenderHTMLGroupLegend(t *testing.T) {
	s := bigSpec(4)
	s.Nodes[0].Group, s.Nodes[1].Group = "billing", "auth"
	page := RenderHTML("Page", []DocSpec{s})
	if !strings.Contains(page, `class="legend"`) || !strings.Contains(page, ">billing<") || !strings.Contains(page, ">auth<") {
		t.Error("the local page must show the legend of the groups")
	}
}

func filterSpec(flows int) DocSpec {
	s := DocSpec{ID: "s", Title: "S"}
	groups := []string{"g1", "g1", "g2", "g2", "g3", "g3"}
	for i, g := range groups {
		s.Nodes = append(s.Nodes, DocNode{ID: "n" + string(rune('a'+i)), Label: "Box " + string(rune('A'+i)), Role: "compute", Group: g})
	}
	for i := 0; i < flows; i++ {
		a, b := 2*(i%3), 2*(i%3)+1
		s.Flows = append(s.Flows, DocFlow{ID: "f" + string(rune('a'+i)), Title: "Flow " + string(rune('A'+i)), Steps: []DocStep{{From: s.Nodes[a].ID, To: s.Nodes[b].ID, Label: "go " + string(rune('a'+i))}}})
	}
	return s
}

func viewOf(page, id string) string {
	i := strings.Index(page, `id="`+id+`"`)
	if i < 0 {
		return ""
	}
	v := page[i:]
	return v[:strings.Index(v, "</section>")]
}

// S4: a spec with several flows is one picture: every box, in the colour its
// group has, every arrow of every flow, and no tab, dropdown or step panel; a
// spec with one flow and no edges is a walkthrough and keeps its stepped view.
func TestRenderHTMLOnePicture(t *testing.T) {
	for _, flows := range []int{2, 3, 4, 5, 6} {
		s := filterSpec(flows)
		page := RenderHTML("Page", []DocSpec{s})
		for _, bad := range []string{`class="tab"`, `class="flowpick"`, `>Previous<`, `class="steps`, `data-view=`} {
			if strings.Contains(page, bad) {
				t.Errorf("%d flows: the page has %q", flows, bad)
			}
		}
		if n := strings.Count(page, `<section class="view"`); n != 1 {
			t.Fatalf("%d flows: %d views, want one", flows, n)
		}
		all := viewOf(page, "v-s-__all")
		if strings.Count(all, `class="node n-`) != 6 {
			t.Errorf("%d flows: the picture does not draw every box", flows)
		}
		if n := strings.Count(all, `<g class="wire lay" `); n != len(specEdges(s)) {
			t.Errorf("%d flows: %d arrows drawn, want %d", flows, n, len(specEdges(s)))
		}
		for _, n := range s.Nodes {
			i := strings.Index(all, `<g class="node n-`+n.ID+`"`)
			if i < 0 || !strings.Contains(all[i:i+400], `stroke="`+nodeColour(s, n)+`"`) {
				t.Errorf("%d flows: box %s is not in the colour of its group", flows, n.ID)
			}
		}
	}
	// one flow and no edges: the walkthrough keeps every box, its steps, and its view id
	one := RenderHTML("Page", []DocSpec{filterSpec(1)})
	if strings.Count(viewOf(one, "v-s-fa"), `class="node n-`) != 6 || strings.Contains(one, "__all") || !strings.Contains(viewOf(one, "v-s-fa"), `<ol class="steps sr">`) {
		t.Error("a spec with one flow and no edges keeps its stepped view")
	}
	// one flow with edges that belong to no flow is a whole picture
	edged := filterSpec(1)
	edged.Edges = []DocStep{{From: "nc", To: "nd"}}
	if page := RenderHTML("Page", []DocSpec{edged}); viewOf(page, "v-s-__all") == "" || strings.Contains(page, `class="steps`) {
		t.Error("a spec with edges is one picture")
	}
	// the id of the picture never equals the id of a flow
	clash := filterSpec(2)
	clash.Flows[0].ID = "__all"
	if page := RenderHTML("Page", []DocSpec{clash}); !strings.Contains(page, `id="v-s-__all_"`) {
		t.Error("the whole picture id equals a flow id")
	}
	// the wiki and standalone drawing keep every box
	s := filterSpec(3)
	if strings.Count(RenderFlowSVG(s, s.Flows[0]), `class="node"`) != 6 {
		t.Error("the standalone svg changed")
	}
}

// S5: a link to a spec lands on its picture (a walkthrough on its one flow), and
// a spec that is not a flow diagram keeps its own view id.
func TestFirstViewIsWhole(t *testing.T) {
	if got := firstView(filterSpec(3)); got != "v-s-__all" {
		t.Errorf("several flows land on %q", got)
	}
	if got := firstView(filterSpec(1)); got != "v-s-fa" {
		t.Errorf("one flow lands on %q", got)
	}
	clash := filterSpec(2)
	clash.Flows[0].ID = "__all"
	if got := firstView(clash); got != "v-s-__all_" {
		t.Errorf("a clashing id lands on %q", got)
	}
	// the view the link names is on the page
	page := RenderHTML("Page", []DocSpec{filterSpec(3)})
	if !strings.Contains(page, `id="`+firstView(filterSpec(3))+`"`) {
		t.Error("the page has no view for the link")
	}
}

// S16: the script shows the first view of every spec that no box opens, not one
// view for the whole page, and a page read without scripts shows every view.
func TestRenderHTMLEveryPictureShown(t *testing.T) {
	a, b := filterSpec(3), filterSpec(3)
	b.ID, b.Title = "t", "T"
	page := RenderHTML("Page", []DocSpec{a, b})
	for _, want := range []string{`var sel={}`, `sel[gid(id)]=id`, `!(v.id in par)&&sel[gid(v.id)]===v.id`, `<noscript><style>.view{display:block}</style></noscript>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if viewOf(page, "v-s-__all") == "" || viewOf(page, "v-t-__all") == "" {
		t.Error("each spec has its picture")
	}
}

// S6: a sequence diagram keeps its steps and Previous and Next.
func TestRenderHTMLSequenceKeepsSteps(t *testing.T) {
	s := DocSpec{ID: "seq", Title: "Seq", Kind: KindSequence,
		Participants: []DocParticipant{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}},
		Messages:     []DocMessage{{From: "a", To: "b", Label: "ping"}, {From: "b", To: "a", Label: "pong"}}}
	page := RenderHTML("Page", []DocSpec{s})
	for _, want := range []string{`>Previous<`, `>Next<`, `class="steps`} {
		if !strings.Contains(page, want) {
			t.Errorf("the sequence page lacks %q", want)
		}
	}
}

// S9: the panel says the step's own label, "Step n of m", and keeps the lines
// of the steps hidden; the drawing carries no caption that repeats the labels.
func TestRenderHTMLStepPanelShowsOneStep(t *testing.T) {
	page := RenderHTML("Page", []DocSpec{filterSpec(1)})
	fa := viewOf(page, "v-s-fa")
	for _, want := range []string{`<ol class="steps sr">`, `data-say="go a"`, `data-nodes="na nb"`} {
		if !strings.Contains(fa, want) {
			t.Errorf("view lacks %q", want)
		}
	}
	for _, want := range []string{`'Step '+k+' of '+n`, `li.dataset.say`} {
		if !strings.Contains(page, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	if strings.Contains(page, `class="cap s`) {
		t.Error("a caption that repeats the box labels is drawn")
	}
	if got := stepSay("A", "B", ""); got != "A → B" {
		t.Errorf("a step with no label says %q", got)
	}
	if got := stepSay("A", "B", "go"); got != "go" {
		t.Errorf("a step with a label says %q", got)
	}
}

// S10: a label wraps to two lines of at most 22 runes on spaces, a long word is
// split, and only the end of the second line is cut.
func TestWrapLabel(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"Pushed set", []string{"Pushed set"}},
		{"Baseline gate: Allowed(email), legal basis", []string{"Baseline gate:", "Allowed(email), legal…"}},
		{"Pushed set as chunks in GCS", []string{"Pushed set as chunks", "in GCS"}},
		{"abcdefghijklmnopqrstuvwxyz", []string{"abcdefghijklmnopqrstuv", "wxyz"}},
		{"", []string{""}},
	} {
		got := wrapLabel(c.in, 22, 2)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("wrapLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// S1, S3, S5, S6: a view with an image has one link to it and the page loads
// nothing from it; a view with none has no link.
func TestRenderHTMLAnimatedLink(t *testing.T) {
	s, f := gifTestSpec(3)
	seq := gifSequenceSpec()
	nav := &htmlNav{animLinks: map[string]string{s.ID + "/" + f.ID: "x__" + f.ID + ".gif", seq.ID: "q.webp"}}
	page := renderHTMLNav("T", []DocSpec{s, seq}, false, nav)
	if n := strings.Count(page, ">Animated copy</a>"); n != 2 {
		t.Fatalf("%d links, want 2", n)
	}
	for _, href := range []string{`href="anim/x__` + f.ID + `.gif"`, `href="anim/q.webp"`} {
		if strings.Count(page, href) != 1 {
			t.Errorf("want one %s", href)
		}
	}
	// the link is the last thing of the view, below the diagram and the panel
	i, j, k := strings.Index(page, `id="v-`+s.ID+`-`+f.ID), strings.Index(page, "Animated copy"), strings.Index(page, `class="panel"`)
	if !(i < k && k < j) || !strings.Contains(page[j:], "</section>") || strings.Contains(page[j:strings.Index(page[j:], "</section>")+j], "<section") {
		t.Errorf("link out of place: view %d, link %d, panel %d", i, j, k)
	}
	if !strings.Contains(page, "img-src data:") || strings.Contains(page, "<img") {
		t.Error("the page policy changed or the page loads an image")
	}
	// a view with no image, and a page with no links at all
	other := renderHTMLNav("T", []DocSpec{s, seq}, false, &htmlNav{animLinks: map[string]string{"ghost/none": "g.gif"}})
	if strings.Contains(other, "Animated copy") {
		t.Error("a link for a view that has no image")
	}
	if renderHTMLNav("T", []DocSpec{s, seq}, false, nil) != other {
		t.Error("a page with no links differs from one with unmatched links")
	}
}
