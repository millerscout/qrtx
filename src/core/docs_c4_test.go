package qrtx

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
)

// c4Copy is a copy of s whose slices can be changed without touching s.
func c4Copy(s DocSpec) DocSpec {
	s.Elements = append([]DocC4Element(nil), s.Elements...)
	s.Relationships = append([]DocC4Rel(nil), s.Relationships...)
	return s
}

func TestSpecLintC4(t *testing.T) {
	ctx := loadFixture(t, "c4-context.json")
	if len(LintSpec(ctx)) != 0 {
		t.Fatalf("context fixture: %v", LintSpec(ctx))
	}
	loadFixture(t, "c4-container.json")

	// S5: an unknown element names the diagram and the relationship
	bad := c4Copy(ctx)
	bad.Relationships[1].To = "ghost"
	p := LintSpec(bad)
	if len(p) != 1 || !strings.Contains(p[0], `c4 "qrtx_context"`) || !strings.Contains(p[0], `relationship 2 names element "ghost"`) {
		t.Errorf("want one error naming the diagram and relationship 2, got %v", p)
	}

	// S6: a boundary must be a system or container, and must not loop
	cmp := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Component, Elements: []DocC4Element{
		{ID: "a", Name: "A", Type: C4Part},
		{ID: "b", Name: "B", Type: C4Part, Boundary: "a"},
	}}
	if p := LintSpec(cmp); len(p) != 1 || !strings.Contains(p[0], `element "b"`) || !strings.Contains(p[0], "a boundary must be a system or container") {
		t.Errorf("component boundary: %v", p)
	}
	loop := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "a", Name: "A", Type: C4Box, Boundary: "b"},
		{ID: "b", Name: "B", Type: C4Box, Boundary: "a"},
	}}
	if p := LintSpec(loop); len(p) != 2 || !strings.Contains(p[0], "must not loop") || !strings.Contains(p[1], "must not loop") {
		t.Errorf("two elements naming each other: %v", p)
	}
	self := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "a", Name: "A", Type: C4Box, Boundary: "a"},
	}}
	if p := LintSpec(self); len(p) != 1 || !strings.Contains(p[0], "must not loop") {
		t.Errorf("an element in itself: %v", p)
	}

	// S11: boundaries do not nest
	nest := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "sys", Name: "S", Type: C4System},
		{ID: "box", Name: "B", Type: C4Box, Boundary: "sys"},
		{ID: "part", Name: "P", Type: C4Part, Boundary: "box"},
	}}
	if p := LintSpec(nest); len(p) != 1 || !strings.Contains(p[0], `element "box"`) || !strings.Contains(p[0], "boundaries do not nest") {
		t.Errorf("nested boundaries: %v", p)
	}

	// the rest of Q5 and Q1
	many := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Context}
	for i := 0; i <= MaxC4Elements; i++ {
		many.Elements = append(many.Elements, DocC4Element{ID: fmt.Sprintf("e%02d", i), Name: "E", Type: C4System})
	}
	if p := LintSpec(many); len(p) != 1 || !strings.Contains(p[0], "the limit is 48") {
		t.Errorf("49 elements: %v", p)
	}
	for name, s := range map[string]DocSpec{
		"no level":     {ID: "k", Title: "K", Kind: KindC4, Elements: ctx.Elements},
		"bad type":     {ID: "k", Title: "K", Kind: KindC4, Level: C4Context, Elements: []DocC4Element{{ID: "a", Name: "A", Type: "db"}}},
		"no name":      {ID: "k", Title: "K", Kind: KindC4, Level: C4Context, Elements: []DocC4Element{{ID: "a", Type: C4System}}},
		"duplicate id": {ID: "k", Title: "K", Kind: KindC4, Level: C4Context, Elements: []DocC4Element{{ID: "a", Name: "A", Type: C4System}, {ID: "a", Name: "B", Type: C4System}}},
		"stray nodes":  {ID: "k", Title: "K", Kind: KindC4, Level: C4Context, Elements: ctx.Elements[:1], Nodes: []DocNode{{ID: "n", Label: "N", Role: "user"}}},
	} {
		if p := LintSpec(s); len(p) == 0 {
			t.Errorf("%s: want an error", name)
		}
	}
	noLabel := c4Copy(ctx)
	noLabel.Relationships[0].Label = ""
	if p := LintSpec(noLabel); len(p) != 1 || !strings.Contains(p[0], "relationship 1 has no label") {
		t.Errorf("no label: %v", p)
	}
	// a flow spec may not carry c4 fields
	flow := goodSpec()
	flow.Level = C4Context
	if p := LintSpec(flow); len(p) != 1 || !strings.Contains(p[0], "not level") {
		t.Errorf("flow with level: %v", p)
	}
}

func c4Inside(inner, outer c4Rect) bool {
	return inner.x >= outer.x && inner.y >= outer.y && inner.x+inner.w <= outer.x+outer.w && inner.y+inner.h <= outer.y+outer.h
}

func c4Overlap(a, b c4Rect) bool {
	return a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h
}

// c4Labels is the text of each relationship label of svg, its lines joined by
// a space.
func c4Labels(svg string) []string {
	var out []string
	for _, g := range regexp.MustCompile(`(?s)<g class="rlabel">(.*?)</g>`).FindAllStringSubmatch(svg, -1) {
		var parts []string
		for _, m := range regexp.MustCompile(`<text [^>]*>([^<]*)</text>`).FindAllStringSubmatch(g[1], -1) {
			parts = append(parts, m[1])
		}
		out = append(out, strings.Join(parts, " "))
	}
	return out
}

func TestRenderSVGC4(t *testing.T) {
	ctx := loadFixture(t, "c4-context.json")
	svg := RenderC4SVG(ctx)
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatalf("own svg rejected: %v", err)
	}
	if RenderC4SVG(ctx) != svg {
		t.Fatal("two renders differ")
	}
	// S1: four boxes, the person with a head, the two external ones grey
	if n := strings.Count(svg, `class="node c4box"`); n != 4 {
		t.Errorf("want 4 boxes, got %d", n)
	}
	if n := strings.Count(svg, `class="head"`); n != 1 {
		t.Errorf("want 1 head, got %d", n)
	}
	if n := len(regexp.MustCompile(`<g class="node c4box"><rect [^>]*fill="#999999"`).FindAllString(svg, -1)); n != 2 {
		t.Errorf("want 2 grey boxes, got %d", n)
	}
	if n := strings.Count(svg, `class="relation"`); n != 3 {
		t.Errorf("want 3 arrows, got %d", n)
	}
	// S4: the label, then the technology in brackets
	got := c4Labels(svg)
	if len(got) != 3 || got[0] != "Runs commands [CLI]" || !strings.HasPrefix(got[1], "Reads and writes") {
		t.Errorf("labels must read the text then the technology in brackets: %q", got)
	}
	box := RenderC4SVG(loadFixture(t, "c4-container.json"))
	if !strings.Contains(strings.Join(c4Labels(box), "|"), "Reads and writes issues [HTTPS]") {
		t.Errorf("a short technology follows the label: %q", c4Labels(box))
	}
	// S7: the legend names the three types present and nothing else
	var legend []string
	for _, m := range regexp.MustCompile(`<g class="legend[^"]*">.*?>([^<]*)</text></g>`).FindAllStringSubmatch(svg, -1) {
		legend = append(legend, m[1])
	}
	if got := strings.Join(legend, ","); got != "Person,Software System,External" {
		t.Errorf("legend = %q", got)
	}
	for _, bad := range []string{"<script", "onload", "foreignObject", "href"} {
		if strings.Contains(svg, bad) {
			t.Errorf("svg contains %q", bad)
		}
	}
}

func TestRenderSVGC4Boxes(t *testing.T) {
	long := strings.Repeat("A long description that cannot fit. ", 6)
	s := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "cli", Name: "cli", Type: C4Box, Technology: "Go", Description: long},
		{ID: "cmd", Name: "cmd", Type: C4Part, Boundary: "cli", Technology: "Go"},
		{ID: "run", Name: "run", Type: C4Part, Boundary: "cli"},
		{ID: "sub", Name: "sub", Type: C4Part, Boundary: "cli"},
	}}
	if p := LintSpec(s); len(p) != 0 {
		t.Fatal(p)
	}
	svg := RenderC4SVG(s)
	// S3: one dashed frame, titled with the name and type of cli, around its members
	if n := strings.Count(svg, `class="boundary"`); n != 1 || !strings.Contains(svg, `stroke-dasharray="8 6"`) {
		t.Errorf("want one dashed frame, got %d", n)
	}
	if !strings.Contains(svg, ">cli<") || !strings.Contains(svg, ">[Container: Go]<") {
		t.Error("the frame carries the name and type of its element")
	}
	l := c4Place(s)
	for _, id := range []string{"cmd", "run", "sub"} {
		if !c4Inside(l.box[id], l.frame["cli"]) {
			t.Errorf("%s lies outside the frame", id)
		}
	}
	// S2: a long description is cut after three lines with an ellipsis and stays in the box
	e := DocC4Element{ID: "x", Name: "X", Type: C4System, Description: long}
	lines := c4Wrap(e.Description, c4DescW, c4DescMax)
	if len(lines) != 3 || !strings.HasSuffix(lines[2], "…") {
		t.Errorf("want 3 lines ending in an ellipsis, got %q", lines)
	}
	for _, ln := range lines {
		if len([]rune(ln)) > c4DescW {
			t.Errorf("line %q is wider than %d", ln, c4DescW)
		}
	}
	if y := 72 + 24 + 16*2; y+4 > c4BoxH {
		t.Errorf("a person's third description line (y=%d) must fit the %d box", y, c4BoxH)
	}
	if got := c4Wrap("short text", c4DescW, c4DescMax); len(got) != 1 || got[0] != "short text" {
		t.Errorf("short text: %q", got)
	}
	if got := c4Wrap(strings.Repeat("w", 70), 28, 3); len(got) != 3 || strings.Contains(got[0], " ") {
		t.Errorf("a long word is cut: %q", got)
	}
}

// S10: two boundaries with three members each and a free element: each frame
// holds only its own members and the frames do not overlap.
func TestRenderSVGC4Boundaries(t *testing.T) {
	s := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "free", Name: "Free", Type: C4Person},
		{ID: "s1", Name: "S1", Type: C4System},
		{ID: "a1", Name: "A1", Type: C4Box, Boundary: "s1"},
		{ID: "a2", Name: "A2", Type: C4Box, Boundary: "s1"},
		{ID: "a3", Name: "A3", Type: C4Box, Boundary: "s1"},
		{ID: "s2", Name: "S2", Type: C4System},
		{ID: "b1", Name: "B1", Type: C4Box, Boundary: "s2"},
		{ID: "mid", Name: "Mid", Type: C4System, External: true},
		{ID: "b2", Name: "B2", Type: C4Box, Boundary: "s2"},
		{ID: "b3", Name: "B3", Type: C4Box, Boundary: "s2"},
	}}
	if p := LintSpec(s); len(p) != 0 {
		t.Fatal(p)
	}
	l := c4Place(s)
	own := map[string][]string{"s1": {"a1", "a2", "a3"}, "s2": {"b1", "b2", "b3"}}
	for f, ms := range own {
		in := map[string]bool{}
		for _, m := range ms {
			in[m] = true
			if !c4Inside(l.box[m], l.frame[f]) {
				t.Errorf("%s lies outside frame %s", m, f)
			}
		}
		for id, r := range l.box {
			if !in[id] && c4Overlap(r, l.frame[f]) {
				t.Errorf("%s, not a member, touches frame %s", id, f)
			}
		}
	}
	if c4Overlap(l.frame["s1"], l.frame["s2"]) {
		t.Error("the two frames overlap")
	}
	if len(l.box) != 8 || len(l.frame) != 2 {
		t.Errorf("want 8 boxes and 2 frames, got %d and %d", len(l.box), len(l.frame))
	}
}

// S8: two containers in different groups get different strokes and both group
// names in the legend.
func TestRenderSVGC4Groups(t *testing.T) {
	s := DocSpec{ID: "k", Title: "K", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "a", Name: "A", Type: C4Box, Group: "core"},
		{ID: "b", Name: "B", Type: C4Box, Group: "plugins"},
	}}
	if p := LintSpec(s); len(p) != 0 {
		t.Fatal(p)
	}
	svg := RenderC4SVG(s)
	if !strings.Contains(svg, `stroke="`+groupPalette[0]+`" stroke-width="5"`) || !strings.Contains(svg, `stroke="`+groupPalette[1]+`" stroke-width="5"`) {
		t.Error("the two groups need two strokes")
	}
	if !strings.Contains(svg, ">core<") || !strings.Contains(svg, ">plugins<") {
		t.Error("the legend names both groups")
	}
}

func TestRenderSVGC4Container(t *testing.T) {
	svg := RenderC4SVG(loadFixture(t, "c4-container.json"))
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(svg, `class="boundary"`); n != 1 {
		t.Errorf("want 1 frame, got %d", n)
	}
	if !strings.Contains(svg, ">Container<") || !strings.Contains(svg, ">core<") || !strings.Contains(svg, ">plugins<") {
		t.Error("legend: types and groups present")
	}
}

// S9: the diagrams reach the wiki as SVG assets and a text description, with
// no Mermaid block and no draw.io file, and the files are the same on every run.
func TestDocsGenC4(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	ctx, _ := os.ReadFile("testdata/docs/c4-context.json")
	box, _ := os.ReadFile("testdata/docs/c4-container.json")
	handChange(t, root, "k", map[string]string{"a.json": string(ctx), "b.json": string(box)})
	out, err := GenerateDocs(root, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"generated/k__qrtx_context.svg", "generated/k__qrtx_containers.svg"} {
		if _, ok := out.Assets[a]; !ok {
			t.Errorf("missing asset %s", a)
		}
	}
	for a := range out.Assets {
		if strings.HasPrefix(a, "generated/k__") && strings.HasSuffix(a, ".drawio") {
			t.Errorf("no draw.io file for c4, got %s", a)
		}
	}
	page := out.Pages["generated/spec-k.md"]
	if strings.Contains(page, "```mermaid") || !strings.Contains(page, "assets/generated/k__qrtx_containers.svg") {
		t.Errorf("wiki page:\n%s", page)
	}
	for _, want := range []string{"| Issue tracker | external system |", "- Developer → qrtx binary: Runs commands [CLI]", "container in qrtx"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	again, err := GenerateDocs(root, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	for n, body := range out.Assets {
		if string(again.Assets[n]) != string(body) {
			t.Errorf("asset %s differs between runs", n)
		}
	}
	if again.HTML["spec-k.html"] != out.HTML["spec-k.html"] || again.Pages["generated/spec-k.md"] != page {
		t.Error("pages differ between runs")
	}
	// a spec that fails lint stops the run before anything is written
	bad := strings.Replace(string(ctx), `"to": "tracker"`, `"to": "ghost"`, 1)
	handChange(t, root, "bad", map[string]string{"a.json": bad})
	if _, err := GenerateDocs(root, []string{"bad"}); err == nil || !strings.Contains(err.Error(), `relationship 2 names element "ghost"`) {
		t.Errorf("want a lint error naming the relationship, got %v", err)
	}
}

func TestRenderHTMLC4(t *testing.T) {
	page := RenderHTML("Page", []DocSpec{loadFixture(t, "c4-context.json"), loadFixture(t, "c4-container.json")})
	if !strings.Contains(page, `id="v-qrtx_context-d" data-steps="0"`) || !strings.Contains(page, `id="v-qrtx_containers-d" data-steps="0"`) {
		t.Error("each c4 diagram is a view with no steps")
	}
	if n := strings.Count(page, `class="vp"`); n != 2 {
		t.Errorf("want a viewport per diagram, got %d", n)
	}
	if n := strings.Count(page, `class="node c4box n-`); n != 4+6 {
		t.Errorf("want 10 boxes with the ids the page script uses, got %d", n)
	}
	if strings.Contains(page, "@keyframes") {
		t.Error("the local page carries animation")
	}
}

// A frame takes its group's colour, adds no type swatch of its own, and a
// narrow frame keeps its title inside.
func TestRenderSVGC4FrameStyle(t *testing.T) {
	s := c4Copy(loadFixture(t, "c4-container.json"))
	for i := range s.Elements {
		if s.Elements[i].ID == "qrtx" {
			s.Elements[i].Group = "frameonly"
		}
	}
	svg := RenderC4SVG(s)
	if !strings.Contains(svg, `stroke-width="3" stroke-dasharray`) && !strings.Contains(svg, `stroke-width="3"`) {
		t.Error("frame stroke should be 3 wide in its group colour")
	}
	if strings.Contains(svg, ">Software System<") {
		t.Error("a frame adds no Software System swatch")
	}
	if !strings.Contains(svg, ">frameonly<") {
		t.Error("a group used only by a frame is still in the legend")
	}

	n := DocSpec{ID: "n", Title: "N", Kind: KindC4, Level: C4Container, Elements: []DocC4Element{
		{ID: "big", Name: "A very long system name that cannot fit a frame of one", Type: C4System},
		{ID: "one", Name: "One", Type: C4Box, Boundary: "big"},
	}}
	out := RenderC4SVG(n)
	if err := wiki.CheckSVG([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "cannot fit a frame of one") {
		t.Error("frame title should be cut to the frame width")
	}
}

// S1, S2: the ink of every C4 box type reads at 4.5 to 1 on its fill and the
// five fills are the C4 colours.
func TestC4InkContrast(t *testing.T) {
	for _, e := range []DocC4Element{
		{Type: C4Person}, {Type: C4System}, {Type: C4Box}, {Type: C4Part}, {Type: C4System, External: true},
	} {
		fill, dark := c4Fill(e)
		ink := "#ffffff"
		if dark {
			ink = "#0f172a"
		}
		if r := contrast(t, ink, fill); r < 4.5 {
			t.Errorf("%s external=%v: ink %s on %s reads %.2f", e.Type, e.External, ink, fill, r)
		}
	}
	for got, want := range map[string]string{c4Person: "#08427b", c4System: "#1168bd", c4Container: "#438dd5", c4Component: "#85bbf0", c4External: "#999999"} {
		if got != want {
			t.Errorf("fill %s, want %s", got, want)
		}
	}
}
