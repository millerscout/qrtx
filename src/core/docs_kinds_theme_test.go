package qrtx

import (
	"html"
	"os"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
)

// kindRenders is the wiki and the inline SVG of each kind the theme reaches.
func kindRenders(t *testing.T) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	seq := loadFixture(t, "ticket-sequence.json")
	out["sequence"] = [2]string{RenderSequenceSVG(seq), renderSequenceSVG(seq, svgOpts{inline: true})}
	uc := loadFixture(t, "ticket-usecase.json")
	out["usecase"] = [2]string{RenderUseCaseSVG(uc), renderUseCaseSVG(uc, svgOpts{inline: true})}
	for _, name := range []string{"c4-context.json", "c4-container.json"} {
		c4 := loadFixture(t, name)
		out[name] = [2]string{RenderC4SVG(c4), renderC4SVG(c4, svgOpts{inline: true})}
	}
	return out
}

// S1, S2, S7: the wiki file of each kind carries the light scheme and keeps its
// dark attributes, the inline one carries only the class, and both are stable
// and inside what CheckSVG accepts.
func TestKindsTheme(t *testing.T) {
	for name, r := range kindRenders(t) {
		wikiSVG, inline := r[0], r[1]
		if !strings.Contains(wikiSVG, `class="q-flow"`) || !strings.Contains(inline, `class="q-flow"`) {
			t.Errorf("%s: the svg root lacks class q-flow", name)
		}
		if !strings.Contains(wikiSVG, "@media (prefers-color-scheme: light){:root{") || !strings.Contains(wikiSVG, "svg.q-flow .bg{fill:var(--q-bg,#0f172a)}") {
			t.Errorf("%s: the wiki svg lacks the light scheme or the theme rules", name)
		}
		if strings.Contains(inline, "<style") {
			t.Errorf("%s: the inline svg has a style of its own", name)
		}
		// the dark picture stays in the attributes
		for _, want := range []string{`<rect class="bg" width=`, `fill="#0f172a"`, `<text class="ti" x="20" y="28" fill="#e2e8f0"`} {
			if !strings.Contains(wikiSVG, want) {
				t.Errorf("%s: the wiki svg lost %q", name, want)
			}
		}
		if err := wiki.CheckSVG([]byte(wikiSVG)); err != nil {
			t.Errorf("%s: CheckSVG: %v", name, err)
		}
	}
	// the renders are the same on every run
	for name, r := range kindRenders(t) {
		for i, again := range kindRenders(t)[name] {
			if again != r[i] {
				t.Errorf("%s: two renders differ", name)
			}
		}
	}
}

// S5: the C4 element-type swatches keep their C4 fill, the group swatches take
// the theme, and no theme rule fills a C4 box.
func TestKindsThemeC4Legend(t *testing.T) {
	svg := RenderC4SVG(loadFixture(t, "c4-context.json"))
	if !strings.Contains(svg, `<g class="legend c4l"><rect`) {
		t.Error("the element-type swatches lack class c4l")
	}
	if !strings.Contains(svg, "svg.q-flow .legend:not(.c4l) rect{") {
		t.Error("the card fill must skip the c4l swatches")
	}
	for _, c := range []string{c4Person, c4System, c4External} {
		if !strings.Contains(svg, `fill="`+c+`"`) {
			t.Errorf("a C4 fill %s is gone", c)
		}
	}
}

// S8: the sequence animation reads its colours from the custom properties,
// whether it plays one step at a time or as flowing dashes.
func TestKindsThemeSequenceMotion(t *testing.T) {
	short := RenderSequenceSVG(loadFixture(t, "ticket-sequence.json"))
	if !strings.Contains(short, "stroke:var(--q-lit,#2dd4bf)") || !strings.Contains(short, "fill:var(--q-caplit,#ffffff)") {
		t.Error("the stepped animation does not read the theme")
	}
	long := DocSpec{ID: "l", Title: "L", Kind: KindSequence, Participants: []DocParticipant{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}}
	for i := 0; i <= motionSeqMaxSteps; i++ {
		long.Messages = append(long.Messages, DocMessage{From: "a", To: "b", Label: "m"})
	}
	svg := RenderSequenceSVG(long)
	if !strings.Contains(svg, "@keyframes dash{from{stroke:#2dd4bf;stroke:var(--q-lit,#2dd4bf)") {
		t.Error("the flowing dashes do not read the theme")
	}
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Errorf("CheckSVG: %v", err)
	}
}

func count(s, sub string) int { return strings.Count(s, sub) }

// S3: in the inline svg every wire names its ends and every node takes focus;
// the wiki svg has neither.
func TestHoverKinds(t *testing.T) {
	seq := loadFixture(t, "ticket-sequence.json")
	uc := loadFixture(t, "ticket-usecase.json")
	c4 := loadFixture(t, "c4-container.json")
	selfFree := 0
	for _, r := range c4.Relationships {
		if r.From != r.To {
			selfFree++
		}
	}
	frames := map[string]bool{}
	for _, e := range c4.Elements {
		if e.Boundary != "" {
			frames[e.Boundary] = true
		}
	}
	boxes := 0
	for _, e := range c4.Elements {
		if !frames[e.ID] {
			boxes++
		}
	}
	cases := []struct {
		name         string
		wiki, inline string
		wires, nodes int
		wiresPerEdge int
	}{
		{"sequence", RenderSequenceSVG(seq), renderSequenceSVG(seq, svgOpts{inline: true}), len(seq.Messages), len(seq.Participants), 1},
		{"usecase", RenderUseCaseSVG(uc), renderUseCaseSVG(uc, svgOpts{inline: true}), len(uc.Links) + len(uc.Relations), len(uc.Actors) + len(uc.UseCases), 1},
		// a C4 relationship has an arrow and a label, and both name the ends
		{"c4", RenderC4SVG(c4), renderC4SVG(c4, svgOpts{inline: true}), selfFree, boxes, 2},
	}
	for _, c := range cases {
		if n := count(c.inline, ` data-from="`); n != c.wires*c.wiresPerEdge || count(c.inline, ` data-to="`) != n {
			t.Errorf("%s: want %d wires with data-from and data-to, got %d", c.name, c.wires*c.wiresPerEdge, n)
		}
		if n := count(c.inline, ` tabindex="0"`); n != c.nodes {
			t.Errorf("%s: want %d focusable nodes, got %d", c.name, c.nodes, n)
		}
		for _, bad := range []string{"data-from", "data-to", "tabindex"} {
			if strings.Contains(c.wiki, bad) {
				t.Errorf("%s: the wiki svg carries %s", c.name, bad)
			}
		}
	}
	// the page rules reach the shapes of an oval and a stick figure, for focus,
	// the current step and the Opens link
	page := RenderHTML("Page", []DocSpec{seq, uc, c4})
	for _, want := range []string{
		// a C4 person's head is a circle of the ink colour and takes no outline
		"svg.q-flow .node:focus-visible ellipse", "svg.q-flow .node:focus-visible circle:not(.head)",
		"svg .node.hot ellipse", "svg .node.hot circle:not(.head)", "svg .opens:hover circle:not(.head)", "svg .opens:focus circle:not(.head)",
		"svg.q-flow.hov [data-from]{opacity:.12}", "querySelectorAll('[data-from]')",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// the stepping code still reads the s<N> class of every .wire, and only those
	if !strings.Contains(page, `v.querySelectorAll('.wire').forEach`) {
		t.Error("the step script changed")
	}
	if n := count(renderUseCaseSVG(uc, svgOpts{inline: true}), `class="wire`); n != 0 {
		t.Errorf("a use case line must not carry class wire, got %d", n)
	}
}

// S9: a node with no wire is drawn, takes focus and passes CheckSVG, and a C4
// spec of frames only renders.
func TestHoverKindsNoWires(t *testing.T) {
	seq := DocSpec{ID: "s", Title: "S", Kind: KindSequence,
		Participants: []DocParticipant{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "idle", Label: "Idle"}},
		Messages:     []DocMessage{{From: "a", To: "b", Label: "go"}}}
	uc := DocSpec{ID: "u", Title: "U", Kind: KindUseCase,
		Actors:   []DocActor{{ID: "who", Label: "Who"}, {ID: "alone", Label: "Alone"}},
		UseCases: []DocUseCase{{ID: "do", Label: "Do"}}, Links: []DocLink{{Actor: "who", UseCase: "do"}}}
	c4 := DocSpec{ID: "c", Title: "C", Kind: KindC4, Level: "container",
		Elements: []DocC4Element{{ID: "sys", Name: "System", Type: C4System}, {ID: "api", Name: "API", Type: C4Box, Boundary: "sys"}}}
	for name, r := range map[string][2]string{
		"sequence": {RenderSequenceSVG(seq), renderSequenceSVG(seq, svgOpts{inline: true})},
		"usecase":  {RenderUseCaseSVG(uc), renderUseCaseSVG(uc, svgOpts{inline: true})},
		"c4":       {RenderC4SVG(c4), renderC4SVG(c4, svgOpts{inline: true})},
	} {
		if err := wiki.CheckSVG([]byte(r[0])); err != nil {
			t.Errorf("%s: CheckSVG: %v", name, err)
		}
		if !strings.Contains(r[1], ` tabindex="0"`) {
			t.Errorf("%s: no node takes focus", name)
		}
	}
	// the idle participant is focusable and named by no wire
	inline := renderSequenceSVG(seq, svgOpts{inline: true})
	if !strings.Contains(inline, `class="node n-idle" tabindex="0"`) || strings.Contains(inline, `data-from="idle"`) || strings.Contains(inline, `data-to="idle"`) {
		t.Error("the idle participant must light alone")
	}
}

// S3, S4, S5: an inline node of a sequence, a use case and a C4 diagram has
// the full label as its name; the wiki svg has no name, role or tabindex.
func TestNodeNameKinds(t *testing.T) {
	long := "a<b & \"c\" and a label well past twenty two runes"
	want := `aria-label="` + html.EscapeString(long)
	seq := loadFixture(t, "ticket-sequence.json")
	seq.Participants[0].Label = long
	uc := loadFixture(t, "ticket-usecase.json")
	uc.UseCases[0].Label = long
	uc.Actors[0].Label = long
	c4 := loadFixture(t, "c4-container.json")
	for i := range c4.Elements {
		c4.Elements[i].Name = long
	}
	c4Want := want + " [" // the name is followed by the type line
	cases := []struct {
		name         string
		wiki, inline string
		want         string
	}{
		{"sequence", RenderSequenceSVG(seq), renderSequenceSVG(seq, svgOpts{inline: true}), want},
		{"usecase", RenderUseCaseSVG(uc), renderUseCaseSVG(uc, svgOpts{inline: true}), want},
		{"c4", RenderC4SVG(c4), renderC4SVG(c4, svgOpts{inline: true}), c4Want},
	}
	for _, c := range cases {
		if !strings.Contains(c.inline, c.want) {
			t.Errorf("%s: no node named %q", c.name, c.want)
		}
		nodes := 0
		for _, g := range strings.Split(c.inline, `<g class="node`)[1:] {
			head := g[:strings.Index(g, ">")]
			nodes++
			if !strings.Contains(head, `role="img" aria-label="`) {
				t.Errorf("%s: a node has no name: %s", c.name, head)
			}
		}
		if nodes == 0 {
			t.Errorf("%s: no node", c.name)
		}
		for _, g := range strings.Split(c.wiki, `<g class="node`)[1:] {
			head := g[:strings.Index(g, ">")]
			for _, bad := range []string{"aria-label", "role=", "tabindex"} {
				if strings.Contains(head, bad) {
					t.Errorf("%s: a wiki node has %s: %s", c.name, bad, head)
				}
			}
		}
	}
	// the page script still renames a node that opens a diagram
	src, err := os.ReadFile("docs_html.go")
	if err != nil || !strings.Contains(string(src), `setAttribute('aria-label','Open '+`) {
		t.Error("the page script no longer names an opening node")
	}
}
