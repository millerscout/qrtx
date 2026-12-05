package qrtx

import (
	"strings"
	"testing"
)

func TestRenderHTMLPanZoom(t *testing.T) {
	s := renderSpec()
	page := RenderHTML("Page", []DocSpec{s})
	for _, want := range []string{
		`class="vp"`, `class="zin"`, `class="zout"`, `class="zfit"`, `class="z100"`,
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
