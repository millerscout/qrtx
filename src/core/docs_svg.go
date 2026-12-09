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
	svgW      = 1110
	svgBoxW   = 200
	svgBoxH   = 84
	svgGridH  = 500
	svgLineH  = 20
	svgMaxLbl = 22
	svgMaxSrc = 30
	svgMaxStp = 90
)

var (
	svgCols = [4]int{20, 310, 600, 890}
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
	// only is the picture of the HTML page: a flow with steps draws only the
	// boxes its steps use (with the groups of those boxes in the legend, in the
	// colours of the whole spec), labels wrap to two lines, and the step
	// captions, which the page keeps in its panel, are not drawn.
	only bool
	// whole keeps every box in an only picture: a spec with one flow has no
	// other view to show the boxes that flow does not use.
	whole bool
	// layered draws the picture of the HTML page with renderLayered: whole
	// labels, the words of each arrow on its line, boxes in layers.
	layered bool
}

// usedNodes is spec cut to the boxes the steps of flow use, in the order
// flowOrder gives them. A flow with no steps keeps every box.
func usedNodes(spec DocSpec, flow DocFlow) DocSpec {
	if len(flow.Steps) == 0 {
		return spec
	}
	on := map[string]bool{}
	for _, st := range flow.Steps {
		on[st.From], on[st.To] = true, true
	}
	byID := map[string]DocNode{}
	for _, n := range spec.Nodes {
		byID[n.ID] = n
	}
	out := spec
	out.Nodes = nil
	for _, id := range flowOrder(spec, flow) {
		if on[id] {
			out.Nodes = append(out.Nodes, byID[id])
		}
	}
	return out
}

// wrapLabel breaks s into at most maxLines lines of at most width runes, on
// spaces where it can; what does not fit ends the last line with an ellipsis.
func wrapLabel(s string, width, maxLines int) []string {
	var lines []string
	cur := ""
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, w := range strings.Fields(s) {
		for len([]rune(w)) > width {
			flush()
			r := []rune(w)
			lines = append(lines, string(r[:width]))
			w = string(r[width:])
		}
		switch {
		case cur == "":
			cur = w
		case len([]rune(cur))+1+len([]rune(w)) <= width:
			cur += " " + w
		default:
			flush()
			cur = w
		}
	}
	flush()
	if len(lines) > maxLines {
		lines = append(lines[:maxLines-1], truncRunes(strings.Join(lines[maxLines-1:], " "), width))
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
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
	// hang the badge above or below the middle of the curve, nearest first,
	// clear of every box and of the badges already placed, and inside the
	// canvas, below the title.
	mx, my := mid(8)
	ymin, ymax := 40+svgBadgeR, 0
	for _, p := range boxes {
		ymax = max(ymax, p.y+svgBoxH+svgBadgeR)
	}
	for n := 0; n <= 2*len(placed)+2; n++ {
		d := (n + 1) / 2 * 2 * r
		if n%2 == 1 {
			d = -d
		}
		y := my + d
		if len(boxes) > 0 && (y < ymin || y > ymax) {
			continue
		}
		clear := true
		for _, q := range placed {
			if iabs(mx-q[0]) < 2*r && iabs(y-q[1]) < 2*r {
				clear = false
				break
			}
		}
		for _, p := range boxes {
			if clear && mx+svgBadgeR > p.x && mx-svgBadgeR < p.x+svgBoxW && y+svgBadgeR > p.y && y-svgBadgeR < p.y+svgBoxH {
				clear = false
			}
		}
		if clear {
			return mx, y
		}
	}
	// No such position: hang the badge below the middle, clear of the badges
	// only, so no flow loses a badge.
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
	full := spec // group colours come from the whole spec, so a group keeps its colour in every flow
	if o.layered && o.inline {
		if spec.allGraph {
			return renderAllGraph(spec, flow, o)
		}
		if nodeGraphSpec(spec) && len(flow.Steps) == 0 {
			return renderNodes(spec, flow, o)
		}
		return renderLayered(spec, flow, o)
	}
	if o.only && !o.whole {
		spec = usedNodes(spec, flow)
	}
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
	caps := len(flow.Steps)
	if o.only {
		caps = 0
	}
	h := grid + legend + svgLineH*caps + 16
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
		sx, sy, ex, ey = wireInset(sx, sy, ex, ey)
		cx, cy := (x1+x2)/2-dy/6, (y1+y2)/2+dx/6
		var others []slot
		for _, p := range boxes {
			if p != a && p != c {
				others = append(others, p)
			}
		}
		d, dg := fmt.Sprintf("M%d %dQ%d %d %d %d", sx, sy, cx, cy, ex, ey), ""
		if wireStraightClear(sx, sy, ex, ey, others) { // a straight line unless a box is in the way
			cx, cy = (sx+ex)/2, (sy+ey)/2
			d = fmt.Sprintf("M%d %dL%d %d", sx, sy, ex, ey)
		}
		dg = d
		mx, my := badgePoint(sx, sy, cx, cy, ex, ey, boxes, badges)
		badges = append(badges, [2]int{mx, my})
		cls := fmt.Sprintf("wire s%d", i+1)
		base, ends := "", wireEnds(o, st.From, st.To)
		if !o.inline {
			base = " class=\"base\""
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s><path%s d=\"%s\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"2\"/>", cls, ends, base, d)
		// the head is its own shape, so it can bounce when the step plays
		fmt.Fprintf(&b, "<path class=\"ar ah\" d=\"%s\" fill=\"#cbd5e1\" style=\"%s\"/>", wireHead(ex, ey, cx, cy), wireHeadStyle(ex, ey))
		if !o.inline && motion == MotionSequence {
			// the travelling glow: a short dash that starts off the path
			fmt.Fprintf(&b, "<path class=\"glow\" d=\"%s\" pathLength=\"100\" fill=\"none\" stroke=\"%s\" stroke-width=\"4\" stroke-dasharray=\"10 200\" stroke-dashoffset=\"10\"/>", dg, motionGlow)
		}
		fmt.Fprintf(&b, "<circle class=\"bd\" cx=\"%d\" cy=\"%d\" r=\"%d\" fill=\"#1e293b\" stroke=\"#cbd5e1\"/><text class=\"bt\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"middle\">%d</text></g>\n", mx, my, svgBadgeR, mx, my+4, i+1)
	}
	for _, n := range spec.Nodes {
		p := pos[n.ID]
		col := nodeColour(full, n)
		op := "1"
		if !on[n.ID] {
			op = "0.35"
		}
		cls, focus := "node", nodeFocus(o)+nodeName(o, n.Label)
		if o.inline {
			cls = "node n-" + n.ID
		}
		fmt.Fprintf(&b, "<g class=\"%s\" opacity=\"%s\"%s><rect class=\"cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"10\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/>", cls, op, focus, p.x, p.y, svgBoxW, svgBoxH, col)
		lines, ys, mutedY := []string{truncRunes(n.Label, svgMaxLbl)}, []int{36}, 58
		if o.only {
			if lines = wrapLabel(n.Label, svgMaxLbl, 2); len(lines) == 2 {
				ys, mutedY = []int{30, 46}, 66
			}
		}
		for i, line := range lines {
			y := 36
			if i < len(ys) {
				y = ys[i]
			}
			fmt.Fprintf(&b, "<text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"15\" text-anchor=\"middle\">%s</text>", p.x+svgBoxW/2, p.y+y, html.EscapeString(line))
		}
		if n.Source != "" {
			fmt.Fprintf(&b, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"monospace\" font-size=\"11\" text-anchor=\"middle\">%s</text>", p.x+svgBoxW/2, p.y+mutedY, html.EscapeString(truncLeft(n.Source, svgMaxSrc)))
		} else if n.Sub != "" {
			fmt.Fprintf(&b, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"middle\">%s</text>", p.x+svgBoxW/2, p.y+mutedY, html.EscapeString(truncRunes(n.Sub, svgMaxSrc)))
		}
		b.WriteString("</g>\n")
	}
	b.WriteString(legendSVGFor(full, spec, grid))
	for i, st := range flow.Steps {
		if o.only {
			break
		}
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
