package qrtx

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type testBox struct{ x, y, w, h int }

var (
	boxRE     = regexp.MustCompile(`<g class="node n-([^"]+)"[^>]*><title>[^<]*</title><rect class="cd" x="(\d+)" y="(\d+)" width="(\d+)" height="(\d+)"`)
	layWireRE = regexp.MustCompile(`<g class="wire lay[^"]*" data-from="([^"]*)" data-to="([^"]*)"(?: data-h="\d")?><title>[^<]*</title><path d="([^"]*)"`)
	numRE     = regexp.MustCompile(`-?\d+`)
)

// drawnBoxes and drawnWires read the boxes and the arrows back out of a
// picture, so the check is on what is drawn and not on what the code meant.
func drawnBoxes(svg string) map[string]testBox {
	out := map[string]testBox{}
	for _, m := range boxRE.FindAllStringSubmatch(svg, -1) {
		n := func(s string) int { v, _ := strconv.Atoi(s); return v }
		out[m[1]] = testBox{n(m[2]), n(m[3]), n(m[4]), n(m[5])}
	}
	return out
}

type drawnWire struct {
	from, to string
	pts      [][2]float64
	curve    bool
}

func drawnWires(svg string) []drawnWire {
	var out []drawnWire
	for _, m := range layWireRE.FindAllStringSubmatch(svg, -1) {
		var nums []float64
		for _, s := range numRE.FindAllString(m[3], -1) {
			v, _ := strconv.Atoi(s)
			nums = append(nums, float64(v))
		}
		w := drawnWire{from: m[1], to: m[2], curve: strings.Contains(m[3], "Q")}
		if w.curve && len(nums) == 6 {
			for k := 0; k <= 400; k++ {
				t := float64(k) / 400
				a, b, c := (1-t)*(1-t), 2*t*(1-t), t*t
				w.pts = append(w.pts, [2]float64{a*nums[0] + b*nums[2] + c*nums[4], a*nums[1] + b*nums[3] + c*nums[5]})
			}
		} else {
			for i := 0; i+1 < len(nums); i += 2 {
				w.pts = append(w.pts, [2]float64{nums[i], nums[i+1]})
			}
			// walk every straight stretch a pixel at a time
			var dense [][2]float64
			for i := 1; i < len(w.pts); i++ {
				p, q := w.pts[i-1], w.pts[i]
				n := int(max(absf(q[0]-p[0]), absf(q[1]-p[1])))
				for k := 0; k <= n; k++ {
					dense = append(dense, [2]float64{p[0] + (q[0]-p[0])*float64(k)/float64(max(n, 1)), p[1] + (q[1]-p[1])*float64(k)/float64(max(n, 1))})
				}
			}
			w.pts = dense
		}
		out = append(out, w)
	}
	return out
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// crossings counts the arrows that pass through the inside of a box: a box
// that is not one of its two ends, or the inside of an end beyond 2 pixels
// from its border.
func crossings(svg string) []string {
	boxes := drawnBoxes(svg)
	var bad []string
	for _, w := range drawnWires(svg) {
		for id, b := range boxes {
			pad := 0.0
			if id == w.from || id == w.to {
				pad = 2
			}
			for _, p := range w.pts {
				if p[0] > float64(b.x)+pad && p[0] < float64(b.x+b.w)-pad && p[1] > float64(b.y)+pad && p[1] < float64(b.y+b.h)-pad {
					bad = append(bad, fmt.Sprintf("%s→%s through %s", w.from, w.to, id))
					break
				}
			}
		}
	}
	return bad
}

// randomSpec is a graph of n boxes and m arrows, mostly forward, from a seed,
// the same every run.
func randomSpec(seed, n, m int) DocSpec {
	s := DocSpec{ID: "r", Title: "R"}
	for i := 0; i < n; i++ {
		s.Nodes = append(s.Nodes, DocNode{ID: fmt.Sprintf("n%d", i), Label: fmt.Sprintf("Box number %d with some words", i), Role: "compute"})
	}
	x := seed*7919 + 13
	next := func(k int) int { x = (x*1103515245 + 12345) & 0x7fffffff; return (x >> 8) % k }
	for len(s.Edges) < m {
		a, b := next(n), next(n)
		if a == b {
			continue
		}
		if next(8) != 0 && a > b {
			a, b = b, a
		}
		s.Edges = append(s.Edges, DocStep{From: fmt.Sprintf("n%d", a), To: fmt.Sprintf("n%d", b), Label: fmt.Sprintf("goes %d", len(s.Edges))})
	}
	return s
}

func wholeSVG(s DocSpec) string {
	return renderFlowSVG(s, DocFlow{ID: "__all", Title: "Whole picture"}, svgOpts{inline: true, only: true, layered: true})
}

// S1, S3: whatever the graph, no arrow is drawn through a box, and some of
// the graphs do need the polyline.
func TestRouteAvoidsBoxes(t *testing.T) {
	rerouted := 0
	for seed := 1; seed <= 60; seed++ {
		n := 8 + seed%16
		m := 10 + seed%31 // up to MaxSpecEdges
		s := randomSpec(seed, n, m)
		svg := wholeSVG(s)
		if got := len(drawnBoxes(svg)); got != n {
			t.Fatalf("seed %d: read %d boxes back, want %d", seed, got, n)
		}
		if got, want := len(drawnWires(svg)), len(specEdges(s)); got != want {
			t.Fatalf("seed %d: read %d wires back, want %d", seed, got, want)
		}
		if bad := crossings(svg); len(bad) > 0 {
			t.Fatalf("seed %d (%d boxes, %d arrows): %v", seed, n, m, bad)
		}
		vb := regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`).FindStringSubmatch(svg)
		vw, _ := strconv.Atoi(vb[1])
		for _, lm := range regexp.MustCompile(`<rect class="bd" x="(-?\d+)" y="-?\d+" width="(\d+)"`).FindAllStringSubmatch(svg, -1) {
			x, wd := 0, 0
			x, _ = strconv.Atoi(lm[1])
			wd, _ = strconv.Atoi(lm[2])
			if x < 0 || x+wd > vw {
				t.Errorf("seed %d: the words of an arrow stick out of the picture (x %d, width %d of %d)", seed, x, wd, vw)
			}
		}
		for _, w := range drawnWires(svg) {
			if !w.curve {
				rerouted++
			}
		}
		if again := wholeSVG(s); again != svg {
			t.Fatalf("seed %d: two renders differ", seed)
		}
	}
	if rerouted == 0 {
		t.Error("no graph needed a polyline, so the reroute is not exercised")
	}
	// the most arrows a picture holds, all between the same few boxes
	s := randomSpec(99, 6, MaxSpecEdges)
	if bad := crossings(wholeSVG(s)); len(bad) > 0 {
		t.Errorf("%d arrows between six boxes: %v", MaxSpecEdges, bad)
	}
}

// S2: an arrow whose curve clears every box is drawn as the curve of before.
func TestRouteKeepsCleanCurves(t *testing.T) {
	s := layeredSpec()
	svg := wholeSVG(s)
	ws := drawnWires(svg)
	if len(ws) != 3 {
		t.Fatalf("%d wires, want 3", len(ws))
	}
	for _, w := range ws {
		if !w.curve {
			t.Errorf("%s→%s was rerouted although nothing is in its way", w.from, w.to)
		}
	}
}
