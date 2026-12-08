package qrtx

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
)

// The graph of every package: a compact node per package, the packages of a
// namespace gathered in one island, a curve per import. Islands are packed in
// rows, the packages of an island sit on rings round its most connected one.
// Only the HTML page draws it. Positions are rounded to whole pixels, so the
// same scan gives the same bytes.

const (
	allPillH   = 24
	allPillMax = 210 // widest node
	allRingY   = 62  // distance between two rings of an island, vertically
	allIslandG = 40  // between two islands
	allMargin  = 30
	allGap     = 16 // free space beside a node on its ring
	// MaxAllEdges is the most imports the graph of every package draws.
	MaxAllEdges = 600
)

type allIsland struct {
	name string
	ids  []string // nodes, most connected first
	w, h int      // size of the island
	cx   int      // centre of the island on the picture
	cy   int
	rel  map[string][2]int // node centres relative to the island centre
}

// layoutIsland puts the nodes of an island on rings round its first node. A
// node takes the first free slot of its ring, or goes to the next ring when
// the ring is full, so no two nodes overlap whatever their widths.
func layoutIsland(is *allIsland, widths map[string]int) {
	type rect struct{ x, y, w int }
	var placed []rect
	free := func(x, y, w int) bool {
		for _, r := range placed {
			if iabs(x-r.x) < (w+r.w)/2+allGap/2 && iabs(y-r.y) < allPillH+allGap/2 {
				return false
			}
		}
		return true
	}
	maxW := 0
	for _, id := range is.ids {
		maxW = max(maxW, widths[id])
	}
	is.rel = map[string][2]int{}
	const slots = 96
	k, onRing := 0, 0
	for i, id := range is.ids {
		w := widths[id]
		if i == 0 {
			is.rel[id] = [2]int{0, 0}
			placed = append(placed, rect{0, 0, w})
			k = 1
			continue
		}
		for {
			ry := float64(k * allRingY)
			rx := math.Max(ry*1.8, float64(maxW+allGap))
			per := 2 * math.Pi * math.Sqrt((rx*rx+ry*ry)/2)
			cap := max(2, int(per/float64(maxW+allGap)))
			start := int(float64(slots) * float64(onRing%cap) / float64(cap))
			done := false
			for t := 0; t < slots; t++ {
				a := 2*math.Pi*float64((start+t)%slots)/slots + float64(k)*0.9 - math.Pi/2
				x, y := int(math.Round(rx*math.Cos(a))), int(math.Round(ry*math.Sin(a)))
				if free(x, y, w) {
					is.rel[id] = [2]int{x, y}
					placed = append(placed, rect{x, y, w})
					onRing++
					done = true
					break
				}
			}
			if done {
				break
			}
			k++
			onRing = 0
		}
	}
	minX, maxX, minY, maxY := 0, 0, 0, 0
	for i, r := range placed {
		x0, x1, y0, y1 := r.x-r.w/2, r.x+r.w/2, r.y-allPillH/2, r.y+allPillH/2
		if i == 0 {
			minX, maxX, minY, maxY = x0, x1, y0, y1
		}
		minX, maxX, minY, maxY = min(minX, x0), max(maxX, x1), min(minY, y0), max(maxY, y1)
	}
	ox, oy := -(minX+maxX)/2, -(minY+maxY)/2
	for id, r := range is.rel {
		is.rel[id] = [2]int{r[0] + ox, r[1] + oy}
	}
	is.w = maxX - minX + 2*allGap
	is.h = maxY - minY + 2*allGap + 22
}

// allPillW is the width of the node of a label.
func allPillW(label string) int {
	return min(allPillMax, len([]rune(label))*7+22)
}

// renderAllGraph draws the graph of every package of full.
func renderAllGraph(full DocSpec, flow DocFlow, o svgOpts) string {
	if len(full.Nodes) == 0 {
		return `<svg class="q-flow q-all" viewBox="0 0 10 10" width="10" height="10"></svg>` + "\n"
	}
	shown := displayLabels(full)
	label := map[string]string{}
	byID := map[string]DocNode{}
	deg := map[string]int{}
	for _, n := range full.Nodes {
		label[n.ID] = truncRunes(shown[n.ID], 28)
		byID[n.ID] = n
	}
	edges := specEdges(full)
	for _, e := range edges {
		if e.from != e.to {
			deg[e.from]++
			deg[e.to]++
		}
	}
	// islands in order of first appearance
	var order []string
	members := map[string][]string{}
	for _, n := range full.Nodes {
		g := n.Group
		if _, ok := members[g]; !ok {
			order = append(order, g)
		}
		members[g] = append(members[g], n.ID)
	}
	islands := make([]*allIsland, 0, len(order))
	for _, g := range order {
		ids := append([]string(nil), members[g]...)
		sort.SliceStable(ids, func(i, j int) bool { return deg[ids[i]] > deg[ids[j]] })
		is := &allIsland{name: g, ids: ids}
		widths := map[string]int{}
		for _, id := range ids {
			widths[id] = allPillW(label[id])
		}
		layoutIsland(is, widths)
		islands = append(islands, is)
	}
	// pack the islands in rows, the biggest first, so the picture is about as wide as tall
	sorted := append([]*allIsland(nil), islands...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].w*sorted[i].h > sorted[j].w*sorted[j].h })
	area := 0
	for _, is := range sorted {
		area += (is.w + allIslandG) * (is.h + allIslandG)
	}
	target := max(int(math.Sqrt(float64(area))*1.5), sorted[0].w)
	x, y, rowH, width := allMargin, allTop, 0, 0
	for _, is := range sorted {
		if x > allMargin && x+is.w > target {
			x, y, rowH = allMargin, y+rowH+allIslandG, 0
		}
		is.cx, is.cy = x+is.w/2, y+is.h/2+11
		x += is.w + allIslandG
		rowH = max(rowH, is.h)
		width = max(width, x)
	}
	height := y + rowH
	pos := map[string][2]int{}
	for _, is := range islands {
		for id, r := range is.rel {
			pos[id] = [2]int{is.cx + r[0], is.cy + r[1]}
		}
	}
	w := max(width-allIslandG+allMargin, 20+min(len(order), svgLegendCols)*240+allMargin)
	legend := legendHeight(full)
	sts := statusesIn(full)
	statusH := 0
	if len(sts) > 0 {
		statusH = 28
	}
	h := height + 24 + legend + statusH + 40

	var b strings.Builder
	cls, ns := "q-flow q-all", ""
	if !o.inline {
		cls, ns = "q-flow", " xmlns=\"http://www.w3.org/2000/svg\""
	}
	fmt.Fprintf(&b, "<svg class=\"%s\"%s viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", cls, ns, w, h, w, h, html.EscapeString(flow.Title))
	b.WriteString("<defs><marker id=\"arr\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"6\" markerHeight=\"6\" orient=\"auto-start-reverse\"><path class=\"ar\" d=\"M0 0L10 5L0 10z\" fill=\"#cbd5e1\"/></marker></defs>\n")
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", w, h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(flow.Title, 90)))
	for _, is := range islands {
		first := byID[is.ids[0]]
		col := nodeColour(full, first)
		fmt.Fprintf(&b, "<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"18\" fill=\"%s\" fill-opacity=\".07\" stroke=\"%s\" stroke-opacity=\".5\" stroke-dasharray=\"5 5\"/>\n", is.cx-is.w/2, is.cy-is.h/2-11, is.w, is.h+11, col, col)
		fmt.Fprintf(&b, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"12\" font-weight=\"bold\">%s</text>\n", is.cx-is.w/2+12, is.cy-is.h/2+6, html.EscapeString(truncRunes(is.name, 40)))
	}
	for _, e := range edges {
		a, c := pos[e.from], pos[e.to]
		if e.from == e.to {
			continue
		}
		aw, cw := allPillW(label[e.from]), allPillW(label[e.to])
		sx, sy := edgePoint(a, c, aw, allPillH)
		ex, ey := edgePoint(c, a, cw, allPillH)
		mx, my := (sx+ex)/2, (sy+ey)/2
		bx, by := -(ey-sy)/8, (ex-sx)/8 // bow the curve a little so two links between two nodes do not lie on one line
		say := shown[e.from] + " → " + shown[e.to]
		if e.label != "" {
			say += ": " + e.label
		}
		fmt.Fprintf(&b, "<g class=\"wire lay\"%s><title>%s</title><path d=\"M%d %dQ%d %d %d %d\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"1.4\" marker-end=\"url(#arr)\"/></g>\n",
			wireEnds(svgOpts{inline: true}, e.from, e.to), html.EscapeString(say), sx, sy, mx+bx, my+by, ex, ey)
	}
	for _, n := range full.Nodes {
		p := pos[n.ID]
		pw := allPillW(label[n.ID])
		tip := n.Label
		if n.Source != "" {
			tip += " (" + n.Source + ")"
		}
		fmt.Fprintf(&b, "<g class=\"node n-%s\" opacity=\"1\"%s><title>%s</title><rect class=\"cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"12\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/><text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"11\" text-anchor=\"middle\">%s</text></g>\n",
			n.ID, nodeFocus(o)+nodeName(o, n.Label), html.EscapeString(tip), p[0]-pw/2, p[1]-allPillH/2, pw, allPillH, nodeColour(full, n), p[0], p[1]+4, html.EscapeString(label[n.ID]))
	}
	b.WriteString(legendSVGFor(full, full, height+24))
	b.WriteString(statusLegendSVG(sts, height+24+legend+4))
	b.WriteString("</svg>\n")
	return b.String()
}

// allTop is where the first row of islands starts.
const allTop = 56

// edgePoint is where the line from a to b leaves the pill of width w and
// height h centred at a.
func edgePoint(a, b [2]int, w, h int) (int, int) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if dx == 0 && dy == 0 {
		return a[0], a[1]
	}
	t := 1 << 30
	if dx != 0 {
		t = min(t, w/2*1000/iabs(dx))
	}
	if dy != 0 {
		t = min(t, h/2*1000/iabs(dy))
	}
	return a[0] + dx*t/1000, a[1] + dy*t/1000
}

// allGraphAlt says the graph in words: its size and the packages by namespace.
func allGraphAlt(s DocSpec) string {
	groups := map[string][]string{}
	var order []string
	for _, n := range s.Nodes {
		if _, ok := groups[n.Group]; !ok {
			order = append(order, n.Group)
		}
		groups[n.Group] = append(groups[n.Group], n.Label)
	}
	parts := make([]string, 0, len(order))
	for _, g := range order {
		parts = append(parts, g+": "+strings.Join(groups[g], ", "))
	}
	return fmt.Sprintf("%s. %d packages in %d namespaces, %d imports. %s.", s.Title, len(s.Nodes), len(order), len(s.Edges), strings.Join(parts, "; "))
}
