package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// The SVG renderer draws one flow of a spec on a fixed grid: four columns and
// three rows (the skill-style 2/26/52/78% and 8/38/70% positions), with more
// rows after the third for a larger spec. The nodes a flow uses fill the first
// slots in step order, every second row right to left, and the other nodes
// follow in spec order (see flowOrder). It uses integer arithmetic only, so the
// same spec gives the same bytes on every machine, and it never emits script,
// an event handler, a foreignObject or a link to another file.

const (
	svgW      = 1000
	svgBoxW   = 200
	svgBoxH   = 84
	svgGridH  = 500
	svgLineH  = 20
	svgMaxLbl = 22
	svgMaxSrc = 30
	svgMaxStp = 90
)

var (
	svgCols = [4]int{20, 260, 520, 780}
	svgRows = [3]int{45, 213, 392}
)

// Fixed colour roles: user mint, orch sky, compute magenta, embed amber,
// vector violet, seed orange, ext slate.
var roleColour = map[string]string{
	"user": "#2dd4bf", "orch": "#38bdf8", "compute": "#e879f9", "embed": "#fbbf24",
	"vector": "#a78bfa", "seed": "#fb923c", "ext": "#94a3b8",
}

type svgOpts struct {
	// inline drops the xmlns attribute and adds the classes the HTML page's
	// script toggles; the standalone file keeps the namespace.
	inline bool
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func truncLeft(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n+1:])
}

type slot struct{ x, y int }

func nodeSlot(i int) slot { return slot{svgCols[i%4], rowY(i / 4)} }

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

const (
	svgBadgeR   = 11
	svgBadgePad = 4
)

// badgeSteps are the sixteenths of the curve a badge may take, nearest the
// middle first.
var badgeSteps = [...]int{8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13}

// badgePoint returns where the step badge of the quadratic curve S-C-E goes:
// the first point of badgeSteps clear of every box and of the badges already
// placed, or the middle of the curve when none is. It uses integer arithmetic
// only, so the result is the same on every machine.
func badgePoint(sx, sy, cx, cy, ex, ey int, boxes []slot, placed [][2]int) (int, int) {
	r := svgBadgeR + svgBadgePad
	mid := func(k int) (int, int) {
		a, b, c := (16-k)*(16-k), 2*k*(16-k), k*k
		return (a*sx + b*cx + c*ex) / 256, (a*sy + b*cy + c*ey) / 256
	}
	// Two passes: clear of boxes and badges, then, for a wire between boxes
	// too close to hold it (or one repeated step on the same curve), clear of
	// the badges only, so badges never stack.
	for pass := 0; pass < 2; pass++ {
		for _, k := range badgeSteps {
			x, y := mid(k)
			clear := true
			for _, p := range boxes {
				if pass == 0 && x > p.x-r && x < p.x+svgBoxW+r && y > p.y-r && y < p.y+svgBoxH+r {
					clear = false
					break
				}
			}
			for _, q := range placed {
				if clear && iabs(x-q[0]) < 2*r && iabs(y-q[1]) < 2*r {
					clear = false
				}
			}
			if clear {
				return x, y
			}
		}
	}
	// A curve too short for two badges (a step repeated between close boxes):
	// hang the badge below the middle of the curve, clear of the others.
	mx, my := mid(8)
	for n := 0; n <= len(placed); n++ {
		y := my + 2*r*n
		clear := true
		for _, q := range placed {
			if iabs(mx-q[0]) < 2*r && iabs(y-q[1]) < 2*r {
				clear = false
				break
			}
		}
		if clear {
			return mx, y
		}
	}
	return mx, my
}

// RenderFlowSVG draws flow of spec. The spec must pass LintSpec.
func RenderFlowSVG(spec DocSpec, flow DocFlow) string {
	return renderFlowSVG(spec, flow, svgOpts{})
}

func renderFlowSVG(spec DocSpec, flow DocFlow, o svgOpts) string {
	pos := map[string]slot{}
	node := map[string]DocNode{}
	for _, n := range spec.Nodes {
		node[n.ID] = n
	}
	for k, id := range flowOrder(spec, flow) {
		pos[id] = flowSlot(k)
	}
	on := map[string]bool{}
	for _, st := range flow.Steps {
		on[st.From], on[st.To] = true, true
	}
	if len(flow.Steps) == 0 { // a spec with no flow shows every box, none dimmed
		for _, n := range spec.Nodes {
			on[n.ID] = true
		}
	}
	grid := gridHeight(len(spec.Nodes))
	legend := legendHeight(spec)
	h := grid + legend + svgLineH*len(flow.Steps) + 16
	var b strings.Builder
	ns := ` xmlns="http://www.w3.org/2000/svg"`
	if o.inline {
		ns = ""
	}
	fmt.Fprintf(&b, "<svg%s class=\"q-flow\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", ns, svgW, h, svgW, h, html.EscapeString(flow.Title))
	b.WriteString("<defs><marker id=\"arr\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"7\" markerHeight=\"7\" orient=\"auto-start-reverse\"><path class=\"ar\" d=\"M0 0L10 5L0 10z\" fill=\"#cbd5e1\"/></marker></defs>\n")
	motion := flow.Motion
	if motion == "" {
		motion = MotionSequence
	}
	// A flow too long for per-step keyframes plays as flowing dashes, whose loop
	// and file size do not depend on the step count.
	if motion == MotionSequence && len(flow.Steps) > motionSeqMaxSteps {
		motion = MotionFlow
	}
	if !o.inline {
		b.WriteString(themeStyle())
		b.WriteString(motionStyle(motion, len(flow.Steps), true))
	}
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", svgW, h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(flow.Title, 70)))
	boxes := make([]slot, 0, len(spec.Nodes))
	for _, n := range spec.Nodes {
		boxes = append(boxes, pos[n.ID])
	}
	var badges [][2]int
	// wires first, so boxes cover their ends
	for i, st := range flow.Steps {
		a, c := pos[st.From], pos[st.To]
		x1, y1, x2, y2 := a.x+svgBoxW/2, a.y+svgBoxH/2, c.x+svgBoxW/2, c.y+svgBoxH/2
		dx, dy := x2-x1, y2-y1
		if dx == 0 && dy == 0 {
			continue
		}
		// shorten both ends to the box edge, in thousandths of the vector
		t := 1 << 30
		if dx != 0 {
			t = min(t, svgBoxW/2*1000/iabs(dx))
		}
		if dy != 0 {
			t = min(t, svgBoxH/2*1000/iabs(dy))
		}
		sx, sy := x1+dx*t/1000, y1+dy*t/1000
		ex, ey := x2-dx*t/1000, y2-dy*t/1000
		cx, cy := (x1+x2)/2-dy/6, (y1+y2)/2+dx/6
		mx, my := badgePoint(sx, sy, cx, cy, ex, ey, boxes, badges)
		badges = append(badges, [2]int{mx, my})
		cls := fmt.Sprintf("wire s%d", i+1)
		base, ends := "", ""
		if !o.inline {
			base = " class=\"base\""
		} else {
			// the local page's hover finds the ends of a wire here
			ends = fmt.Sprintf(" data-from=\"%s\" data-to=\"%s\"", html.EscapeString(st.From), html.EscapeString(st.To))
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s><path%s d=\"M%d %dQ%d %d %d %d\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"2\" marker-end=\"url(#arr)\"/>", cls, ends, base, sx, sy, cx, cy, ex, ey)
		if !o.inline && motion == MotionSequence {
			// the travelling glow: a short dash that starts off the path
			fmt.Fprintf(&b, "<path class=\"glow\" d=\"M%d %dQ%d %d %d %d\" pathLength=\"100\" fill=\"none\" stroke=\"%s\" stroke-width=\"4\" stroke-dasharray=\"10 200\" stroke-dashoffset=\"10\"/>", sx, sy, cx, cy, ex, ey, motionGlow)
		}
		fmt.Fprintf(&b, "<circle class=\"bd\" cx=\"%d\" cy=\"%d\" r=\"%d\" fill=\"#1e293b\" stroke=\"#cbd5e1\"/><text class=\"bt\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"middle\">%d</text></g>\n", mx, my, svgBadgeR, mx, my+4, i+1)
	}
	for _, n := range spec.Nodes {
		p := pos[n.ID]
		col := nodeColour(spec, n)
		op := "1"
		if !on[n.ID] {
			op = "0.35"
		}
		cls, focus := "node", ""
		if o.inline {
			// focusable, so the keyboard highlights a node as the pointer does
			cls, focus = "node n-"+n.ID, " tabindex=\"0\""
		}
		fmt.Fprintf(&b, "<g class=\"%s\" opacity=\"%s\"%s><rect class=\"cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"10\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/>", cls, op, focus, p.x, p.y, svgBoxW, svgBoxH, col)
		fmt.Fprintf(&b, "<text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"15\" text-anchor=\"middle\">%s</text>", p.x+svgBoxW/2, p.y+36, html.EscapeString(truncRunes(n.Label, svgMaxLbl)))
		if n.Source != "" {
			fmt.Fprintf(&b, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"monospace\" font-size=\"11\" text-anchor=\"middle\">%s</text>", p.x+svgBoxW/2, p.y+58, html.EscapeString(truncLeft(n.Source, svgMaxSrc)))
		}
		b.WriteString("</g>\n")
	}
	b.WriteString(legendSVG(spec, grid))
	for i, st := range flow.Steps {
		line := fmt.Sprintf("%d. %s → %s", i+1, node[st.From].Label, node[st.To].Label)
		if st.Label != "" {
			line += ": " + st.Label
		}
		cls := fmt.Sprintf("cap s%d", i+1)
		fmt.Fprintf(&b, "<text class=\"%s\" x=\"20\" y=\"%d\" fill=\"#cbd5e1\" font-family=\"sans-serif\" font-size=\"13\">%s</text>\n", cls, grid+legend+svgLineH*(i+1), html.EscapeString(truncRunes(line, svgMaxStp)))
	}
	b.WriteString("</svg>\n")
	return b.String()
}
