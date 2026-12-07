package qrtx

import (
	"strings"
	"testing"
)

func TestRenderHTMLPanZoom(t *testing.T) {
	s := renderSpec()
	page := RenderHTML("Page", []DocSpec{s})
	for _, want := range []string{
		`class="vp"`, `class="zin"`, `class="zout"`, `class="zfit"`,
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
	if strings.Count(moving, "@keyframes") != 1 || strings.Contains(moving[:i], "animation:") {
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

// S7: a flow view draws only the boxes its steps use, in the colour the whole
// spec gives their group, and its legend lists only their groups; All boxes
// draws every box; a spec with one flow keeps every box.
func TestRenderHTMLFlowDrawsOnlyItsBoxes(t *testing.T) {
	s := filterSpec(3)
	page := RenderHTML("Page", []DocSpec{s})
	fa := viewOf(page, "v-s-fa")
	if !strings.Contains(fa, `n-na"`) || !strings.Contains(fa, `n-nb"`) || strings.Contains(fa, `n-nc"`) || strings.Contains(fa, `n-ne"`) {
		t.Errorf("flow A draws boxes it does not use")
	}
	if strings.Contains(fa, ">g2<") || strings.Contains(fa, ">g3<") || !strings.Contains(fa, ">g1<") {
		t.Errorf("the legend of flow A is not just its group")
	}
	for _, id := range []string{"v-s-fa", "v-s-fb", "v-s-fc", "v-s-__all"} {
		v := viewOf(page, id)
		for _, n := range s.Nodes {
			g := `<g class="node n-` + n.ID + `"`
			i := strings.Index(v, g)
			if i < 0 {
				continue
			}
			if !strings.Contains(v[i:i+400], `stroke="`+nodeColour(s, n)+`"`) {
				t.Errorf("%s: box %s is not in the colour of its group in the whole spec", id, n.ID)
			}
		}
	}
	if all := viewOf(page, "v-s-__all"); strings.Count(all, `class="node n-`) != 6 {
		t.Error("All boxes does not draw every box")
	}
	one := RenderHTML("Page", []DocSpec{filterSpec(1)})
	if strings.Count(viewOf(one, "v-s-fa"), `class="node n-`) != 6 || strings.Contains(one, "__all") {
		t.Error("a spec with one flow keeps every box and has no All boxes view")
	}
	// the wiki and standalone drawing keep every box
	if strings.Count(RenderFlowSVG(s, s.Flows[0]), `class="node"`) != 6 {
		t.Error("the standalone svg changed")
	}
}

// S8: four flows keep tabs, five or more are chosen from one dropdown with All
// boxes last, and an All boxes id never equals the id of a flow.
func TestRenderHTMLManyFlowsDropdown(t *testing.T) {
	four := RenderHTML("Page", []DocSpec{filterSpec(4)})
	if strings.Contains(four, `class="flowpick"`) || strings.Count(four, `class="tab"`) != 5 {
		t.Error("four flows keep a row of tabs, with All boxes")
	}
	five := RenderHTML("Page", []DocSpec{filterSpec(5)})
	if strings.Contains(five, `class="tab"`) || !strings.Contains(five, `<select class="flowpick"`) {
		t.Fatal("five flows use a dropdown")
	}
	if n := strings.Count(five, "<option "); n != 6 {
		t.Errorf("%d options, want five flows and All boxes", n)
	}
	if !strings.Contains(five, `<option value="v-s-__all">All boxes</option></select>`) {
		t.Error("All boxes is not the last option")
	}
	clash := filterSpec(2)
	clash.Flows[0].ID = "__all"
	if page := RenderHTML("Page", []DocSpec{clash}); !strings.Contains(page, `id="v-s-__all_"`) {
		t.Error("the All boxes id equals a flow id")
	}
}

// S9: the panel says the step's own label, "Step n of m", and keeps the lines
// of the steps hidden; the drawing carries no caption that repeats the labels.
func TestRenderHTMLStepPanelShowsOneStep(t *testing.T) {
	page := RenderHTML("Page", []DocSpec{filterSpec(2)})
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
