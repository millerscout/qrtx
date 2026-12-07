package qrtx

import (
	"regexp"
	"strings"
	"testing"
)

// The arrows keep a clear gap to the boxes they join.
func TestWireInsetKeepsGap(t *testing.T) {
	sx, sy, ex, ey := wireInset(0, 50, 100, 50)
	if sx != wireGap || ex != 100-wireGap || sy != 50 || ey != 50 {
		t.Errorf("got %d,%d to %d,%d", sx, sy, ex, ey)
	}
	// boxes so close that the full gap would leave no arrow: the gap shrinks
	sx, _, ex, _ = wireInset(0, 0, 40, 0)
	if ex-sx < wireMinLen-1 {
		t.Errorf("arrow of %d px is shorter than %d", ex-sx, wireMinLen)
	}
	if a, b, c, d := wireInset(5, 5, 5, 5); a != 5 || b != 5 || c != 5 || d != 5 {
		t.Error("a zero-length arrow stays put")
	}
}

// A line is straight unless a box stands in its way.
func TestWireStraightClear(t *testing.T) {
	box := slot{300, 0}
	if !wireStraightClear(0, 40, 200, 40, []slot{box}) {
		t.Error("a line that stops short of the box is clear")
	}
	if wireStraightClear(0, 40, 600, 40, []slot{box}) {
		t.Error("a line through the box is not clear")
	}
}

var (
	wireDRE = regexp.MustCompile(`<g class="wire s\d+"[^>]*><path[^>]* d="([^"]+)"`)
	headRE  = regexp.MustCompile(`<path class="ar ah" d="M[^"]+z" fill="#cbd5e1" style="transform-box:view-box;transform-origin:\d+px \d+px"/>`)
)

// The step diagram draws straight arrows between neighbours, a head of its own
// for each, and no shared marker on the line.
func TestFlowSVGStraightArrowsWithHeads(t *testing.T) {
	s, f := flowSpec()
	svg := RenderFlowSVG(s, f)
	ds := wireDRE.FindAllStringSubmatch(svg, -1)
	if len(ds) != len(f.Steps) {
		t.Fatalf("want %d wires, got %d", len(f.Steps), len(ds))
	}
	straight := 0
	for _, m := range ds {
		if strings.Contains(m[1], "L") {
			straight++
		}
	}
	if straight == 0 {
		t.Error("no arrow is straight")
	}
	if n := len(headRE.FindAllString(svg, -1)); n != len(f.Steps) {
		t.Errorf("want a head per arrow (%d), got %d", len(f.Steps), n)
	}
	if strings.Contains(svg, "marker-end") {
		t.Error("the arrows use their own heads, not a marker")
	}
}

// The head of the playing step bounces, and not for a reader who asked for less motion.
func TestArrowHeadBounces(t *testing.T) {
	s, f := flowSpec()
	svg := RenderFlowSVG(s, f)
	if !strings.Contains(svg, ".wire.s1 .ah{animation:h1 ") || !strings.Contains(svg, "@keyframes h1{") || !strings.Contains(svg, "scale(1.6)") {
		t.Error("the head of step 1 does not bounce")
	}
	if !strings.Contains(svg, ".cap,.ah{animation:none!important}") {
		t.Error("reduced motion must stop the bounce")
	}
	moving := RenderHTMLWith("Page", []DocSpec{renderSpec()}, true)
	if !strings.Contains(moving, ".wire.cur .ah{animation:qbounce") {
		t.Error("the local page bounces the head of the current step when animated")
	}
	if strings.Contains(RenderHTML("Page", []DocSpec{renderSpec()}), "qbounce") {
		t.Error("the still page carries no bounce")
	}
}
