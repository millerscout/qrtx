package qrtx

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var lblBoxRE = regexp.MustCompile(`lbl"[^>]*><rect class="bd" x="(-?\d+)" y="(-?\d+)" width="(\d+)" height="(\d+)"`)

var viewBoxRE = regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`)

func scenarioSpec(when, then string) (DocSpec, DocFlow) {
	v := bddViewOf("s", []BDDScenario{{ID: "S1", Req: "Q1", When: when, Then: then}},
		[]BDDTask{{Covers: []string{"S1"}, Paths: []string{"src/core/docs_html.go"}}}, map[string]bool{"src/core": true})
	return v.Specs[0], v.Specs[0].Flows[0]
}

// S6: the box of an edge label lies inside the picture, also when the picture
// is a single row of three boxes with a long label on each arrow.
func TestSVGLabelInside(t *testing.T) {
	spec, flow := scenarioSpec("a page is rendered with the title My Title and animation off", "the heading is My Title and the text MISSING does not occur at all")
	svg := renderFlowSVG(spec, flow, svgOpts{inline: true, only: true, layered: true})
	m := viewBoxRE.FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("no viewBox")
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	n := 0
	for _, r := range lblBoxRE.FindAllStringSubmatch(svg, -1) {
		x, _ := strconv.Atoi(r[1])
		y, _ := strconv.Atoi(r[2])
		rw, _ := strconv.Atoi(r[3])
		rh, _ := strconv.Atoi(r[4])
		n++
		if x < 0 || y < 0 || x+rw > w || y+rh > h {
			t.Errorf("label box %d,%d %dx%d lies outside %dx%d", x, y, rw, rh, w, h)
		}
	}
	if n == 0 {
		t.Fatal("no label box found")
	}
}

// S7: a clause of 61 to 120 characters is shown whole, wrapped, in its box.
func TestSVGWrapNodeLabel(t *testing.T) {
	when := "the reader loads the architecture page from a link and then presses Back twice" // 78
	spec, flow := scenarioSpec(when, "it shows")
	svg := renderFlowSVG(spec, flow, svgOpts{inline: true, only: true, layered: true})
	if strings.Contains(spec.Nodes[0].Label, "…") {
		t.Errorf("label cut: %q", spec.Nodes[0].Label)
	}
	for _, word := range strings.Fields(when) {
		if !strings.Contains(svg, word) {
			t.Errorf("word %q is missing from the picture", word)
		}
	}
}

// S4, S5: the page fits a viewer from a resize observer, a box with no size is
// skipped by fit, and only a reader's own zoom or drag stops the refit.
func TestRenderHTMLViewerObserver(t *testing.T) {
	page := RenderHTMLWith("T", headSpec(), false)
	for name, want := range map[string]string{
		"observer":   "new ResizeObserver(function(){if(!vp._u)fit(vp)}).observe(vp)",
		"empty box":  "function fit(vp){if(!vp.clientWidth||!vp.clientHeight)return;",
		"show":       "if(vp&&!vp._u)fit(vp)",
		"zoom flag":  "vp._u=1;put(vp)}",
		"drag flag":  "if(drag.moved>4)vp._u=1",
		"fit resets": "vp._u=0;put(vp)}",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
}

// The box takes the ratio of its picture, within 200 and 560 pixels, so a short
// graph does not sit in a tall canvas.
func TestRenderHTMLViewerHeight(t *testing.T) {
	page := RenderHTMLWith("T", headSpec(), false)
	for name, want := range map[string]string{
		"limits": "min-height:200px;max-height:560px;",
		"ratio":  "vp.style.aspectRatio=sv.getAttribute('width')+'/'+sv.getAttribute('height')",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
}
