package qrtx

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

// layHues is the number of arrow colours; arrow i is drawn in hue i mod layHues.
const layHues = 8

// hueCSS gives the arrows of the page their hues, in the colour of the current
// theme: the line, the arrowhead and the border of its words.
func hueCSS() string {
	var b strings.Builder
	for i := 0; i < layHues; i++ {
		v := fmt.Sprintf("var(--q-s%d,%s)", i, svgStrokes[i].dark)
		fmt.Fprintf(&b, "svg.q-flow .wire[data-h=\"%d\"]>path:first-of-type{stroke:%s}svg.q-flow .wire[data-h=\"%d\"] rect.bd{stroke:%s}svg.q-flow .a%d{fill:%s}\n", i, v, i, v, i, v)
	}
	return b.String()
}

// layMarkers is the defs of a layered picture: the arrowhead of the shared
// style, and one of each hue (class aN, recoloured by the theme).
func layMarkers(inline bool) string {
	var b strings.Builder
	b.WriteString("<defs><marker id=\"arr\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"7\" markerHeight=\"7\" orient=\"auto-start-reverse\"><path class=\"ar\" d=\"M0 0L10 5L0 10z\" fill=\"#cbd5e1\"/></marker>")
	for i := 0; inline && i < layHues; i++ {
		fmt.Fprintf(&b, "<marker id=\"arr%d\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"7\" markerHeight=\"7\" orient=\"auto-start-reverse\"><path class=\"a%d\" d=\"M0 0L10 5L0 10z\" fill=\"%s\"/></marker>", i, i, svgStrokes[i].dark)
	}
	b.WriteString("</defs>\n")
	return b.String()
}

// The layered picture is the drawing of the HTML page: the boxes a view uses,
// each with its whole label, and every arrow with its words on the line. Boxes
// are put in layers (the longest path from a source), the layers run left to
// right and wrap to a new row, every second row right to left, so an arrow that
// wraps stays vertical. It uses integer arithmetic only, so the same spec gives
// the same bytes on every machine.

const (
	layBoxW     = 200
	layGapX     = 150 // between layers of one row: room for the words of an arrow
	layRowGap   = 100 // between rows
	layStackGap = 28  // between the boxes of one layer
	layLineH    = 16
	layLblGap   = 10 // the free margin round the words of an arrow, where there is room
	layMaxLbl   = 26 // runes of a label line
	layMaxLines = 5
	layMargin   = 20
	layTop      = 50
	layEdgeLbl  = 22 // runes of an arrow label line
	layFlowCols = 3  // layers per row of a flow
	layWholeCol = 5  // layers per row of the whole picture
)

// layEdge is one arrow of the layered picture. num is the step number in a
// flow, and 0 for an arrow that belongs to no flow.
type layEdge struct {
	from, to string
	label    string
	num      int
}

// specEdges is every arrow of s: the steps of its flows, then its Edges, each
// pair of boxes once. A pair that two flows word differently keeps both words;
// a pair listed in Edges keeps the words of Edges, so a generated diagram's
// plain import arrows are not worded by the flows that follow some of them.
func specEdges(s DocSpec) []layEdge {
	var out []layEdge
	at := map[string]int{}
	owned := map[string]DocStep{}
	for _, e := range s.Edges {
		owned[e.From+"\x00"+e.To] = e
	}
	add := func(st DocStep) {
		k := st.From + "\x00" + st.To
		if e, ok := owned[k]; ok {
			st = e
		}
		i, had := at[k]
		if !had {
			at[k] = len(out)
			out = append(out, layEdge{from: st.From, to: st.To, label: st.Label})
			return
		}
		if _, ok := owned[k]; ok {
			return
		}
		if st.Label != "" && !strings.Contains(out[i].label, st.Label) {
			if out[i].label == "" {
				out[i].label = st.Label
			} else {
				out[i].label += " / " + st.Label
			}
		}
	}
	for _, f := range s.Flows {
		for _, st := range f.Steps {
			add(st)
		}
	}
	for _, e := range s.Edges {
		add(e)
	}
	return out
}

// capEdges keeps the first MaxSpecEdges of edges and says how many it left
// out. A generated diagram uses it, so a large repository never fails lint.
func capEdges(edges []DocStep) ([]DocStep, int) {
	if len(edges) <= MaxSpecEdges {
		return edges, 0
	}
	return edges[:MaxSpecEdges], len(edges) - MaxSpecEdges
}

// layerLayout puts the boxes ids in layers and orders each layer. An edge that
// closes a cycle (found by a depth-first walk from the first box in order) does
// not count for the layers; a box with no edge is in layer 0. Within a layer
// the order follows the average position of the neighbours, with the order of
// ids as the tie, so two runs give the same picture.
func layerLayout(ids []string, edges []layEdge) [][]string {
	idx := map[string]int{}
	for i, id := range ids {
		idx[id] = i
	}
	type arc struct{ to, edge int }
	out := make([][]arc, len(ids))
	var kept []layEdge
	for _, e := range edges {
		a, ok1 := idx[e.from]
		b, ok2 := idx[e.to]
		if !ok1 || !ok2 || a == b {
			continue
		}
		out[a] = append(out[a], arc{b, len(kept)})
		kept = append(kept, e)
	}
	back := make([]bool, len(kept))
	state := make([]int, len(ids)) // 0 new, 1 on the walk, 2 done
	var walk func(u int)
	walk = func(u int) {
		state[u] = 1
		for _, a := range out[u] {
			switch state[a.to] {
			case 0:
				walk(a.to)
			case 1:
				back[a.edge] = true
			}
		}
		state[u] = 2
	}
	for i := range ids {
		if state[i] == 0 {
			walk(i)
		}
	}
	indeg := make([]int, len(ids))
	for u := range ids {
		for _, a := range out[u] {
			if !back[a.edge] {
				indeg[a.to]++
			}
		}
	}
	layer := make([]int, len(ids))
	var queue []int
	for i := range ids {
		if indeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, a := range out[u] {
			if back[a.edge] {
				continue
			}
			if layer[u]+1 > layer[a.to] {
				layer[a.to] = layer[u] + 1
			}
			if indeg[a.to]--; indeg[a.to] == 0 {
				queue = append(queue, a.to)
			}
		}
	}
	depth := 0
	for _, l := range layer {
		depth = max(depth, l)
	}
	layers := make([][]int, depth+1)
	for i := range ids {
		layers[layer[i]] = append(layers[layer[i]], i)
	}
	pos := make([]int, len(ids))
	renum := func() {
		for _, l := range layers {
			for k, n := range l {
				pos[n] = k
			}
		}
	}
	renum()
	// neighbours of each box on the side the sweep looks at
	preds := make([][]int, len(ids))
	for u := range ids {
		for _, a := range out[u] {
			if !back[a.edge] {
				preds[a.to] = append(preds[a.to], u)
			}
		}
	}
	sortBy := func(l []int, nbrs func(int) []int) {
		key := make(map[int]int, len(l))
		for _, n := range l {
			ns := nbrs(n)
			if len(ns) == 0 {
				key[n] = pos[n] * 1000
				continue
			}
			sum := 0
			for _, m := range ns {
				sum += pos[m]
			}
			key[n] = sum * 1000 / len(ns)
		}
		for i := 1; i < len(l); i++ {
			for j := i; j > 0 && (key[l[j]] < key[l[j-1]] || key[l[j]] == key[l[j-1]] && l[j] < l[j-1]); j-- {
				l[j], l[j-1] = l[j-1], l[j]
			}
		}
	}
	for pass := 0; pass < 2; pass++ {
		for k := 1; k < len(layers); k++ {
			sortBy(layers[k], func(n int) []int { return preds[n] })
			renum()
		}
		for k := len(layers) - 2; k >= 0; k-- {
			sortBy(layers[k], func(n int) []int {
				var ns []int
				for _, a := range out[n] {
					if !back[a.edge] {
						ns = append(ns, a.to)
					}
				}
				return ns
			})
			renum()
		}
	}
	res := make([][]string, len(layers))
	for k, l := range layers {
		for _, n := range l {
			res[k] = append(res[k], ids[n])
		}
	}
	return res
}

// wrapBreak breaks s into at most maxLines lines of at most width runes. It
// breaks at spaces and after a "/", "-" or "_", never inside a piece: a piece
// wider than a line is shortened with an ellipsis. What does not fit ends the
// last line with an ellipsis.
func wrapBreak(s string, width, maxLines int) []string {
	type piece struct {
		text  string
		space bool
	}
	var pieces []piece
	for _, w := range strings.Fields(s) {
		start, first := 0, true
		r := []rune(w)
		for i, c := range r {
			if c == '/' || c == '-' || c == '_' {
				pieces = append(pieces, piece{string(r[start : i+1]), first})
				start, first = i+1, false
			}
		}
		if start < len(r) {
			pieces = append(pieces, piece{string(r[start:]), first})
		}
	}
	var lines []string
	cur := ""
	for _, p := range pieces {
		t := truncRunes(p.text, width)
		sep := ""
		if p.space && cur != "" {
			sep = " "
		}
		if cur != "" && len([]rune(cur))+len([]rune(sep))+len([]rune(t)) > width {
			lines = append(lines, cur)
			cur, sep = "", ""
		}
		cur += sep + t
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines-1], truncRunes(strings.Join(lines[maxLines-1:], " "), width))
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// displayLabels is the label drawn in each box of s. When every box is named
// by a path (an architecture diagram), the directories all the paths share are
// left off, so the box says what is different; the tooltip keeps the whole
// path. Any other spec draws its labels as they are.
func displayLabels(s DocSpec) map[string]string {
	out := map[string]string{}
	prefix := ""
	for i, n := range s.Nodes {
		out[n.ID] = n.Label
		j := strings.LastIndex(n.Label, "/")
		if j < 0 || len(s.Nodes) < 2 || !pathBox(n) {
			prefix = ""
			for _, m := range s.Nodes {
				out[m.ID] = m.Label
			}
			return out
		}
		if i == 0 {
			prefix = n.Label[:j+1]
		}
		for prefix != "" && !strings.HasPrefix(n.Label, prefix) {
			prefix = prefix[:strings.LastIndex(strings.TrimSuffix(prefix, "/"), "/")+1]
		}
	}
	if prefix == "" {
		return out
	}
	for _, n := range s.Nodes {
		out[n.ID] = strings.TrimPrefix(n.Label, prefix)
	}
	return out
}

// layerBox is the place of one box of the picture.
type layerBox struct{ x, y int }

// renderLayered draws the boxes of spec (every one, or the ones the steps of
// flow use) and the arrows: the steps of the flow, or, for a flow with no
// steps, every edge of the spec. cols is the number of layers in a row.
func renderLayered(full DocSpec, flow DocFlow, o svgOpts) string {
	spec := full
	var edges []layEdge
	cols := layWholeCol
	if len(flow.Steps) > 0 {
		if !o.whole { // a one-flow spec shows every box
			spec = usedNodes(full, flow)
		}
		cols = layFlowCols
		for i, st := range flow.Steps {
			edges = append(edges, layEdge{from: st.From, to: st.To, label: st.Label, num: i + 1})
		}
	} else {
		edges = specEdges(full)
	}
	ids := make([]string, len(spec.Nodes))
	byID := map[string]DocNode{}
	for i, n := range spec.Nodes {
		ids[i] = n.ID
		byID[n.ID] = n
	}
	layers := layerLayout(ids, edges)
	cols = max(1, min(cols, len(layers)))

	// box height: the longest label of the picture, and a muted line when one has it
	lines, muted := 1, false
	wrapped := map[string][]string{}
	shown := displayLabels(full)
	// a box whose label lost its path prefix does not repeat the path as its
	// muted line; the tooltip has it whole
	trimmed := append([]DocNode(nil), spec.Nodes...)
	for i := range trimmed {
		if shown[trimmed[i].ID] != trimmed[i].Label {
			trimmed[i].Source = ""
		}
	}
	spec.Nodes = trimmed
	for _, n := range spec.Nodes {
		width := layMaxLbl
		if nodeStatus(n) != "" {
			width -= 4 // the badge takes the top right corner
		}
		w := wrapBreak(shown[n.ID], width, layMaxLines)
		wrapped[n.ID] = w
		lines = max(lines, len(w))
		muted = muted || n.Source != "" || n.Sub != ""
	}
	boxH := 22 + layLineH*lines
	if muted {
		boxH += 18
	}

	// rows of layers, each as tall as its tallest layer
	rows := (len(layers) + cols - 1) / cols
	rowH := make([]int, rows)
	for k, l := range layers {
		rowH[k/cols] = max(rowH[k/cols], len(l)*boxH+(len(l)-1)*layStackGap)
	}
	rowY := make([]int, rows)
	y := layTop
	for r := range rowH {
		rowY[r] = y
		y += rowH[r] + layRowGap
	}
	y -= layRowGap
	pos := map[string]layerBox{}
	layerOf := map[string]int{}
	colOf, rowOf := map[string]int{}, map[string]int{}
	for k, l := range layers {
		r, c := k/cols, k%cols
		if r%2 == 1 {
			c = cols - 1 - c
		}
		x := layMargin + c*(layBoxW+layGapX)
		top := rowY[r] + (rowH[r]-(len(l)*boxH+(len(l)-1)*layStackGap))/2
		for j, id := range l {
			pos[id] = layerBox{x, top + j*(boxH+layStackGap)}
			layerOf[id] = k
			colOf[id], rowOf[id] = c, r
		}
	}
	w := 2*layMargin + cols*layBoxW + (cols-1)*layGapX
	legend := legendHeight(spec)
	sts := statusesIn(spec)
	statusH := 0
	if len(sts) > 0 {
		statusH = 28 // one more legend row, for the badges
	}
	h := y + 24 + legend + statusH + 40 // room for the bulge of a curve and its label under the last row
	geom := layGeom{boxH: boxH, cols: cols, rows: rows, pos: pos, colOf: colOf, rowOf: rowOf, rowY: rowY, rowH: rowH, width: w, bottom: y}
	routes := routeEdges(geom, edges, layerOf)
	wirePts := make([][][2]int, len(routes))
	for i, rt := range routes {
		if rt.ok {
			wirePts[i] = routePoints(rt)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<svg class=\"q-flow\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", w, h, w, h, html.EscapeString(flow.Title))
	b.WriteString(layMarkers(o.inline))
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", w, h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(flow.Title, 90)))
	var nb strings.Builder // the boxes, written after the arrows so an arrow passing behind a box is hidden
	for _, n := range spec.Nodes {
		p := pos[n.ID]
		tip := n.Label
		if n.Source != "" {
			tip += " (" + n.Source + ")"
		}
		st, dash := nodeStatus(n), ""
		if st != "" {
			tip += " — " + statusName(st)
		}
		if st == StatusProposed {
			dash = " stroke-dasharray=\"7 4\"" // not built yet: a dashed outline
		}
		fmt.Fprintf(&nb, "<g class=\"node n-%s\" opacity=\"1\"%s><title>%s</title><rect class=\"cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"10\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"%s/>", n.ID, nodeFocus(o)+nodeName(o, n.Label), html.EscapeString(tip), p.x, p.y, layBoxW, boxH, nodeColour(full, n), dash)
		if st != "" {
			fmt.Fprintf(&nb, "<g class=\"st st-%s\"><title>%s</title>%s</g>", st, html.EscapeString(statusName(st)), statusIcon(st, p.x+layBoxW-13, p.y+13))
		}
		// the text sits in the middle of the box, whatever its height
		textH := layLineH * len(wrapped[n.ID])
		if n.Source != "" || n.Sub != "" {
			textH += 18
		}
		ty := p.y + (boxH-textH)/2 + 12
		for i, line := range wrapped[n.ID] {
			fmt.Fprintf(&nb, "<text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"13\" text-anchor=\"middle\">%s</text>", p.x+layBoxW/2, ty+layLineH*i, html.EscapeString(line))
		}
		my := ty + layLineH*len(wrapped[n.ID]) + 4
		if n.Source != "" {
			fmt.Fprintf(&nb, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"monospace\" font-size=\"11\" text-anchor=\"middle\">%s</text>", p.x+layBoxW/2, my, html.EscapeString(truncLeft(n.Source, svgMaxSrc)))
		} else if n.Sub != "" {
			fmt.Fprintf(&nb, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"middle\">%s</text>", p.x+layBoxW/2, my, html.EscapeString(truncRunes(n.Sub, svgMaxSrc)))
		}
		nb.WriteString("</g>\n")
	}
	var placed [][4]int    // the labels already put on arrows: x, y, width, height
	var lb strings.Builder // the words of the arrows, written over every arrow so a line passing a label goes behind it
	for i, e := range edges {
		a, okA := pos[e.from]
		_, okC := pos[e.to]
		if !okA || !okC {
			continue
		}
		// on the page each arrow has its own hue, so lines that run together can be
		// told apart; the wiki svg keeps the one colour
		ci, ec, hue := "", "#cbd5e1", ""
		if o.inline {
			n := i % layHues
			ci, ec, hue = strconv.Itoa(n), svgStrokes[n].dark, fmt.Sprintf(" data-h=\"%d\"", n)
		}
		if e.from == e.to {
			// a step from a box to itself: a small loop over its top edge
			cls := "wire lay"
			if e.num > 0 {
				cls += fmt.Sprintf(" s%d", e.num)
			}
			x, y := a.x+layBoxW/2, a.y
			text := e.label
			if e.num > 0 {
				text = strings.TrimSpace(fmt.Sprintf("%d %s", e.num, e.label))
			}
			fmt.Fprintf(&b, "<g class=\"%s\"%s><title>%s</title><path d=\"M%d %dC%d %d %d %d %d %d\" fill=\"none\" stroke=\""+ec+"\" stroke-width=\"2\" marker-end=\"url(#arr"+ci+")\"/><text class=\"bt\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"start\">%s</text></g>\n", cls, wireEnds(o, e.from, e.to)+hue, html.EscapeString(text), x+20, y, x+60, y-40, x-60, y-40, x-20, y, x+30, y-26, html.EscapeString(truncRunes(text, layEdgeLbl)))
			continue
		}
		rt := routes[i]
		if !rt.ok {
			continue
		}
		cls := "wire lay"
		if e.num > 0 {
			cls += fmt.Sprintf(" s%d", e.num)
		}
		text := e.label
		if e.num > 0 {
			text = strings.TrimSpace(fmt.Sprintf("%d %s", e.num, e.label))
		}
		d := fmt.Sprintf("M%d %dQ%d %d %d %d", rt.sx, rt.sy, rt.cx, rt.cy, rt.ex, rt.ey)
		if !rt.curve {
			d = fmt.Sprintf("M%d %d", rt.pts[0][0], rt.pts[0][1])
			for _, p := range rt.pts[1:] {
				d += fmt.Sprintf("L%d %d", p[0], p[1])
			}
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s><title>%s</title><path d=\"%s\" fill=\"none\" stroke=\""+ec+"\" stroke-width=\"2\" stroke-linejoin=\"round\" marker-end=\"url(#arr"+ci+")\"/></g>\n", cls, wireEnds(o, e.from, e.to)+hue, html.EscapeString(text), d)
		if text != "" {
			var ls []string
			var pw, ph, mx, my int
			found := false
			var lastCand [][3]int
			var lastPW, lastPH int
			// the words are wrapped wide first; where no spot is free for them, narrower
			// and a spot inside the picture, above and below, is tried before one that
			// leaves the picture, since the part outside is clipped
			for _, pass := range [...]struct {
				ww      int
				bounded bool
			}{{layEdgeLbl, true}, {12, true}, {layEdgeLbl, false}, {12, false}} {
				ww := pass.ww
				lines := 2
				if ww < layEdgeLbl {
					lines = 3
				}
				ls = wrapBreak(text, ww, lines)
				wid := 0
				for _, l := range ls {
					wid = max(wid, len([]rune(l)))
				}
				pw, ph = wid*6+14, layLineH*len(ls)+6
				// the label goes on the arrow where it covers no box and no other
				// label: the middle first, then points either side of it
				base := labelSpots(rt)
				// each spot is tried just above and just below the line first, so the
				// line does not run through the words, then on the line
				var cand [][3]int
				off := ph/2 + 7
				for _, k := range [...]int{1, 2, 3} { // further out when two arrows share the gap
					for _, s := range base {
						cand = append(cand, [3]int{s[0], s[1] - k*off, 1}, [3]int{s[0], s[1] + k*off, 1})
					}
				}
				for _, s := range base {
					cand = append(cand, [3]int{s[0], s[1], 0})
				}
				mx, my = base[0][0], base[0][1]
				lastCand, lastPW, lastPH = cand, pw, ph
				// three tries, strictest first: a margin of layLblGap round the words
				// kept free of boxes, other words and the lines of other arrows; then
				// the lines may come close; then only a thin margin from boxes and words
			tries:
				for _, t := range [...]struct{ gap, wire int }{{layLblGap, 6}, {layLblGap, -1}, {4, -1}, {0, -1}} {
				search:
					for _, spot := range cand {
						px, py := spot[0], spot[1]
						if px-pw/2 < 2 || px+pw/2 > w-2 || (pass.bounded && (py-ph/2 < 2 || py+ph/2 > h-2)) { // the words must lie inside the picture
							continue
						}
						hit := func(x, y, w, h, g int) bool {
							return px-pw/2 < x+w+g && px+pw/2 > x-g && py-ph/2 < y+h+g && py+ph/2 > y-g
						}
						for _, q := range pos {
							if hit(q.x, q.y, layBoxW, boxH, t.gap) {
								continue search
							}
						}
						for _, q := range placed {
							if hit(q[0], q[1], q[2], q[3], t.gap) {
								continue search
							}
						}
						if t.wire >= 0 {
							for j, pts := range wirePts {
								if j == i && spot[2] == 0 { // on its own line the words may touch it
									continue
								}
								for _, q := range pts {
									if hit(q[0], q[1], 0, 0, t.wire) {
										continue search
									}
								}
							}
						}
						mx, my = px, py
						found = true
						break tries
					}
				}
				if found {
					break
				}
			}
			if !found {
				// no free spot at all: take the place that covers the least of the other
				// words (they are never to lie over one another), then of the boxes
				best, bestCost := -1, 0
				for ci, spot := range lastCand {
					px, py := spot[0], spot[1]
					if px-lastPW/2 < 2 || px+lastPW/2 > w-2 {
						continue
					}
					cost := 0
					for _, q := range placed {
						cost += 4 * overlapArea(px-lastPW/2, py-lastPH/2, lastPW, lastPH, q[0], q[1], q[2], q[3])
					}
					for _, q := range pos {
						cost += overlapArea(px-lastPW/2, py-lastPH/2, lastPW, lastPH, q.x, q.y, layBoxW, boxH)
					}
					if best < 0 || cost < bestCost {
						best, bestCost = ci, cost
					}
				}
				if best >= 0 {
					mx, my = lastCand[best][0], lastCand[best][1]
				}
			}
			// no free spot: the words keep to the picture and may cover what is under them
			mx = max(pw/2+2, min(w-pw/2-2, mx))
			placed = append(placed, [4]int{mx - pw/2, my - ph/2, pw, ph})
			fmt.Fprintf(&lb, "<g class=\"%s lbl\"%s><rect class=\"bd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"6\" fill=\"#1e293b\" stroke=\""+ec+"\"/>", cls, wireEnds(o, e.from, e.to)+hue, mx-pw/2, my-ph/2, pw, ph)
			for i, l := range ls {
				fmt.Fprintf(&lb, "<text class=\"bt\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"middle\">%s</text>", mx, my-ph/2+layLineH*i+15, html.EscapeString(l))
			}
			lb.WriteString("</g>\n")
		}
	}
	b.WriteString(lb.String())
	b.WriteString(nb.String())
	b.WriteString(legendSVGFor(full, spec, y+24))
	b.WriteString(statusLegendSVG(sts, y+24+legend+4))
	b.WriteString("</svg>\n")
	return b.String()
}

// pathBox says a box is named by a repository path: the architecture builder
// gives it that path as its Source, or a package count for an overview entry.
func pathBox(n DocNode) bool {
	if n.Source != "" {
		return strings.HasPrefix(n.Source, n.Label)
	}
	return n.Sub == "1 package" || (strings.HasSuffix(n.Sub, " packages") && n.Opens != "")
}

// overlapArea is the area where two rectangles (x, y, width, height) overlap.
func overlapArea(ax, ay, aw, ah, bx, by, bw, bh int) int {
	w := min(ax+aw, bx+bw) - max(ax, bx)
	h := min(ay+ah, by+bh) - max(ay, by)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}
