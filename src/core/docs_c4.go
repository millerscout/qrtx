package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// The c4 renderer places elements on a grid of four columns. Elements that
// belong to no boundary keep list order; the members of one boundary are placed
// together, starting on a new row, inside a dashed frame that carries the name
// and type of the element they name. Everything comes from list order and
// integer arithmetic, so the same spec gives the same bytes on every machine.

const (
	c4X0      = 45
	c4ColP    = 290 // distance between two columns
	c4BoxW    = 190
	c4BoxH    = 140
	c4RowP    = 210 // distance between two rows
	c4Y0      = 60
	c4FramePd = 16 // margin of a frame around its members
	c4FrameHd = 44 // height of the title band of a frame
	c4DescW   = 26 // runes of a description line
	c4LabelW  = 15 // runes of a relationship label line
	c4LabelMx = 3  // lines of a relationship label
	c4DescMax = 3  // lines of a description
)

// The colours of the C4 model: person, internal system, container, component,
// and grey for anything external.
const (
	c4Person    = "#08427b"
	c4System    = "#1168bd"
	c4Container = "#438dd5"
	c4Component = "#85bbf0"
	c4External  = "#999999"
)

// c4Columns is the number of grid columns: three for a small diagram, so that
// neighbours in a row are the ones that talk to each other, else four.
func c4Columns(spec DocSpec) int {
	if len(spec.Elements) <= 6 {
		return 3
	}
	return 4
}

// c4Width is the width of the canvas for cols columns.
func c4Width(cols int) int { return 2*c4X0 + (cols-1)*c4ColP + c4BoxW }

type c4Rect struct{ x, y, w, h int }

func (r c4Rect) cx() int { return r.x + r.w/2 }
func (r c4Rect) cy() int { return r.y + r.h/2 }

// c4Typename is the type line of an element: [Container: Go].
func c4Typename(e DocC4Element) string {
	name := map[string]string{C4Person: "Person", C4System: "Software System", C4Box: "Container", C4Part: "Component"}[e.Type]
	if e.Technology != "" {
		name += ": " + e.Technology
	}
	return truncRunes("["+name+"]", 32)
}

// c4Fill is the box colour of e, and whether its text is dark.
func c4Fill(e DocC4Element) (fill string, darkText bool) {
	if e.External {
		return c4External, true
	}
	switch e.Type {
	case C4Person:
		return c4Person, false
	case C4System:
		return c4System, false
	case C4Box:
		return c4Container, true
	}
	return c4Component, true
}

// c4Wrap breaks text into lines of at most width runes on word boundaries, and
// keeps at most max lines, ending the last with an ellipsis when text was cut.
func c4Wrap(text string, width, max int) []string {
	var lines []string
	cur := ""
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, w := range strings.Fields(text) {
		for len([]rune(w)) > width { // a word longer than a line is cut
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
	if len(lines) > max {
		lines = lines[:max]
		r := []rune(lines[max-1])
		if len(r) > width-1 {
			r = r[:width-1]
		}
		lines[max-1] = string(r) + "…"
	}
	return lines
}

// c4Layout places the elements of a c4 spec: the box of every element that is
// not a frame, and the frame of every element that others name as boundary.
type c4Layout struct {
	box    map[string]c4Rect
	frame  map[string]c4Rect
	frames []string // frame ids in drawing order
	bottom int      // y of the lowest edge
}

func c4Place(spec DocSpec) c4Layout {
	c4Cols := c4Columns(spec)
	l := c4Layout{box: map[string]c4Rect{}, frame: map[string]c4Rect{}}
	members := map[string][]DocC4Element{}
	for _, e := range spec.Elements {
		if e.Boundary != "" {
			members[e.Boundary] = append(members[e.Boundary], e)
		}
	}
	cursor := c4Y0
	var free []DocC4Element
	flush := func() {
		for i, e := range free {
			l.box[e.ID] = c4Rect{c4X0 + (i%c4Cols)*c4ColP, cursor + (i/c4Cols)*c4RowP, c4BoxW, c4BoxH}
		}
		if n := len(free); n > 0 {
			l.bottom = cursor + ((n-1)/c4Cols)*c4RowP + c4BoxH
			cursor += ((n + c4Cols - 1) / c4Cols) * c4RowP
		}
		free = nil
	}
	emitted := map[string]bool{}
	for _, e := range spec.Elements {
		if len(members[e.ID]) > 0 {
			continue // drawn as a frame, when its first member comes
		}
		if e.Boundary == "" {
			free = append(free, e)
			continue
		}
		if emitted[e.Boundary] {
			continue
		}
		emitted[e.Boundary] = true
		flush()
		ms := members[e.Boundary]
		cols := min(len(ms), c4Cols)
		rows := (len(ms) + c4Cols - 1) / c4Cols
		y0 := cursor + c4FrameHd
		for i, m := range ms {
			l.box[m.ID] = c4Rect{c4X0 + (i%c4Cols)*c4ColP, y0 + (i/c4Cols)*c4RowP, c4BoxW, c4BoxH}
		}
		bottom := y0 + (rows-1)*c4RowP + c4BoxH + c4FramePd
		l.frame[e.Boundary] = c4Rect{c4X0 - c4FramePd, cursor, (cols-1)*c4ColP + c4BoxW + 2*c4FramePd, bottom - cursor}
		l.frames = append(l.frames, e.Boundary)
		l.bottom = bottom
		cursor = bottom + (c4RowP - c4BoxH)
	}
	flush()
	return l
}

// c4Edge is the point where the ray from (cx, cy) towards (tx, ty) leaves r,
// which is centred on (cx, cy) up to a small shift.
func c4Edge(r c4Rect, cx, cy, tx, ty int) (int, int) {
	dx, dy := tx-cx, ty-cy
	if dx == 0 && dy == 0 {
		return cx, cy
	}
	hw, hh := r.w/2, r.h/2
	ax, ay := dx, dy
	if ax < 0 {
		ax = -ax
	}
	if ay < 0 {
		ay = -ay
	}
	if ax*hh >= ay*hw {
		sx := hw
		if dx < 0 {
			sx = -hw
		}
		return cx + sx, cy + dy*hw/ax
	}
	sy := hh
	if dy < 0 {
		sy = -hh
	}
	return cx + dx*hh/ay, cy + sy
}

// c4Legend lists what a reader needs to decode the colours: the element types
// present, then the groups present.
type c4LegendItem struct{ label, fill, stroke string }

func c4LegendItems(spec DocSpec) []c4LegendItem {
	var person, system, ext, box, part bool
	frame := map[string]bool{} // drawn as a frame, so it adds no box swatch
	for _, e := range spec.Elements {
		if e.Boundary != "" {
			frame[e.Boundary] = true
		}
	}
	for _, e := range spec.Elements {
		if frame[e.ID] {
			continue
		}
		switch {
		case e.External:
			ext = true
		case e.Type == C4Person:
			person = true
		case e.Type == C4System:
			system = true
		case e.Type == C4Box:
			box = true
		case e.Type == C4Part:
			part = true
		}
	}
	var items []c4LegendItem
	add := func(on bool, label, fill string) {
		if on {
			items = append(items, c4LegendItem{label, fill, fill})
		}
	}
	add(person, "Person", c4Person)
	add(system, "Software System", c4System)
	add(ext, "External", c4External)
	add(box, "Container", c4Container)
	add(part, "Component", c4Component)
	for _, g := range specGroups(spec) {
		items = append(items, c4LegendItem{g, "#1e293b", groupColour(spec, g)})
	}
	return items
}

func c4LegendHeight(spec DocSpec) int {
	n := len(c4LegendItems(spec))
	if n == 0 {
		return 0
	}
	return svgLegendRowH*((n+svgLegendCols-1)/svgLegendCols) + 8
}

func c4LegendSVG(spec DocSpec, y int) string {
	var b strings.Builder
	for i, it := range c4LegendItems(spec) {
		x := 20 + (i%svgLegendCols)*240
		ly := y + 4 + (i/svgLegendCols)*svgLegendRowH
		cls := "legend"
		if it.fill == it.stroke {
			cls = "legend c4l" // an element type: its fill is the C4 colour
		}
		fmt.Fprintf(&b, "<g class=\"%s\"><rect x=\"%d\" y=\"%d\" width=\"16\" height=\"16\" rx=\"4\" fill=\"%s\" stroke=\"%s\" stroke-width=\"3\"/><text x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"13\">%s</text></g>\n",
			cls, x, ly, it.fill, it.stroke, x+24, ly+13, html.EscapeString(truncRunes(it.label, 28)))
	}
	return b.String()
}

// RenderC4SVG draws a c4 spec. The spec must pass LintSpecLimits.
func RenderC4SVG(spec DocSpec) string { return renderC4SVG(spec, svgOpts{}) }

func renderC4SVG(spec DocSpec, o svgOpts) string {
	l := c4Place(spec)
	c4W := c4Width(c4Columns(spec))
	byID := map[string]DocC4Element{}
	order := map[string]int{}
	for i, e := range spec.Elements {
		byID[e.ID] = e
		order[e.ID] = i
	}
	rectOf := func(id string) c4Rect {
		if r, ok := l.box[id]; ok {
			return r
		}
		return l.frame[id]
	}
	content := l.bottom + 30
	h := content + c4LegendHeight(spec)
	var b strings.Builder
	ns := ` xmlns="http://www.w3.org/2000/svg"`
	if o.inline {
		ns = ""
	}
	fmt.Fprintf(&b, "<svg%s class=\"q-flow\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", ns, c4W, h, c4W, h, html.EscapeString(spec.Title))
	b.WriteString("<defs><marker id=\"arr\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"7\" markerHeight=\"7\" orient=\"auto-start-reverse\"><path class=\"ar\" d=\"M0 0L10 5L0 10z\" fill=\"#cbd5e1\"/></marker></defs>\n")
	if !o.inline {
		b.WriteString(themeStyle())
	}
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", c4W, h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(spec.Title, 70)))
	for _, id := range l.frames {
		r := l.frame[id]
		cls := "boundary"
		if o.inline {
			cls += " n-" + id
		}
		stroke, sw := "#64748b", 2
		if c := groupColour(spec, byID[id].Group); c != "" {
			stroke, sw = c, 3
		}
		fmt.Fprintf(&b, "<rect class=\"%s\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"10\" fill=\"none\" stroke=\"%s\" stroke-width=\"%d\" stroke-dasharray=\"8 6\"/>\n", cls, r.x, r.y, r.w, r.h, stroke, sw)
	}
	// the arrows first, so boxes cover their ends; the labels go on top
	type label struct {
		x, y  int
		lines []string
		ends  string
	}
	var labels []label
	for _, r := range spec.Relationships {
		if r.From == r.To {
			continue
		}
		a, t := rectOf(r.From), rectOf(r.To)
		ax, ay, tx, ty := a.cx(), a.cy(), t.cx(), t.cy()
		// two arrows between the same pair would overlap: shift each aside
		for _, back := range spec.Relationships {
			if back.From == r.To && back.To == r.From {
				s := 9
				if order[r.From] > order[r.To] {
					s = -9
				}
				if abs(tx-ax) >= abs(ty-ay) {
					ay, ty = ay+s, ty+s
				} else {
					ax, tx = ax+s, tx+s
				}
				break
			}
		}
		sx, sy := c4Edge(a, ax, ay, tx, ty)
		ex, ey := c4Edge(t, tx, ty, ax, ay)
		fmt.Fprintf(&b, "<path class=\"relation\"%s d=\"M%d %dL%d %d\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"2\" marker-end=\"url(#arr)\"/>\n", wireEnds(o, r.From, r.To), sx, sy, ex, ey)
		text := r.Label
		if r.Technology != "" {
			text += " [" + r.Technology + "]"
		}
		labels = append(labels, label{(sx + ex) / 2, (sy + ey) / 2, c4Wrap(text, c4LabelW, c4LabelMx), wireEnds(o, r.From, r.To)})
	}
	// the title of a frame sits on a background, so an arrow never strikes it
	for _, id := range l.frames {
		r, e := l.frame[id], byID[id]
		name := truncRunes(e.Name, min(40, (r.w-24)/8)) // a frame of one member is narrow
		w := min(max(len([]rune(name))*8, len([]rune(c4Typename(e)))*6)+16, r.w-12)
		fmt.Fprintf(&b, "<g class=\"frame\"><rect class=\"bg\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"4\" fill=\"#0f172a\"/>", r.x+6, r.y+4, w, c4FrameHd-10)
		fmt.Fprintf(&b, "<text class=\"ar\" x=\"%d\" y=\"%d\" fill=\"#cbd5e1\" font-family=\"sans-serif\" font-size=\"14\" font-weight=\"bold\">%s</text>", r.x+12, r.y+20, html.EscapeString(name))
		fmt.Fprintf(&b, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"11\">%s</text></g>\n", r.x+12, r.y+36, html.EscapeString(c4Typename(e)))
	}
	for _, e := range spec.Elements {
		r, ok := l.box[e.ID]
		if !ok {
			continue
		}
		fill, dark := c4Fill(e)
		stroke, sw := fill, 2
		if c := groupColour(spec, e.Group); c != "" {
			stroke, sw = c, 5
		}
		ink := "#ffffff"
		if dark {
			ink = "#0f172a"
		}
		cls := "node c4box"
		if o.inline {
			cls += " n-" + e.ID
		}
		cx := r.cx()
		off := 0
		fmt.Fprintf(&b, "<g class=\"%s\"%s><rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"8\" fill=\"%s\" stroke=\"%s\" stroke-width=\"%d\"/>", cls, nodeFocus(o)+nodeName(o, e.Name+" "+c4Typename(e)), r.x, r.y, r.w, r.h, fill, stroke, sw)
		if e.Type == C4Person {
			off = 24
			fmt.Fprintf(&b, "<circle class=\"head\" cx=\"%d\" cy=\"%d\" r=\"8\" fill=\"%s\"/><path d=\"M%d %dQ%d %d %d %dQ%d %d %d %dZ\" fill=\"%s\"/>",
				cx, r.y+14, ink, cx-20, r.y+38, cx-20, r.y+25, cx, r.y+25, cx+20, r.y+25, cx+20, r.y+38, ink)
		}
		fmt.Fprintf(&b, "<text x=\"%d\" y=\"%d\" fill=\"%s\" font-family=\"sans-serif\" font-size=\"15\" font-weight=\"bold\" text-anchor=\"middle\">%s</text>", cx, r.y+30+off, ink, html.EscapeString(truncRunes(e.Name, 22)))
		fmt.Fprintf(&b, "<text x=\"%d\" y=\"%d\" fill=\"%s\" font-family=\"sans-serif\" font-size=\"11\" text-anchor=\"middle\">%s</text>", cx, r.y+50+off, ink, html.EscapeString(c4Typename(e)))
		for i, line := range c4Wrap(e.Description, c4DescW, c4DescMax) {
			fmt.Fprintf(&b, "<text x=\"%d\" y=\"%d\" fill=\"%s\" font-family=\"sans-serif\" font-size=\"11\" text-anchor=\"middle\">%s</text>", cx, r.y+72+off+16*i, ink, html.EscapeString(line))
		}
		b.WriteString("</g>\n")
	}
	// a label sits on its arrow, on a background that hides the line behind it
	for _, lb := range labels {
		w := 0
		for _, ln := range lb.lines {
			w = max(w, len([]rune(ln)))
		}
		w = w*6 + 10
		h := 14*len(lb.lines) + 4
		y0 := lb.y - h/2
		fmt.Fprintf(&b, "<g class=\"rlabel\"%s><rect class=\"bg\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"3\" fill=\"#0f172a\"/>", lb.ends, lb.x-w/2, y0, w, h)
		for i, ln := range lb.lines {
			fmt.Fprintf(&b, "<text class=\"ti\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"11\" text-anchor=\"middle\">%s</text>", lb.x, y0+13+14*i, html.EscapeString(ln))
		}
		b.WriteString("</g>\n")
	}
	b.WriteString(c4LegendSVG(spec, content))
	b.WriteString("</svg>\n")
	return b.String()
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
