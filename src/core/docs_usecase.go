package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// The use case renderer draws a system boundary, the use cases as ovals in two
// columns inside it, and the actors outside it, alternately left and right. All
// positions come from list order and integer arithmetic, so the same spec gives
// the same bytes on every machine.

const (
	ucW        = 1000
	ucBoundX   = 250
	ucBoundY   = 60
	ucBoundW   = 500
	ucOvalRX   = 100
	ucOvalRY   = 34
	ucRowPitch = 100
	ucFirstCY  = 150
	ucLeftX    = 110
	ucRightX   = 890
	ucActorGap = 130
)

var ucColX = [2]int{375, 625}

// isqrt is the integer square root of n.
func isqrt(n int) int {
	if n <= 0 {
		return 0
	}
	x := n
	y := (x + 1) / 2
	for y < x {
		x = y
		y = (x + n/x) / 2
	}
	return x
}

// ovalEdge is the point where the ray from the centre (cx, cy) of an oval
// towards (tx, ty) leaves the oval.
func ovalEdge(cx, cy, tx, ty int) (int, int) {
	dx, dy := tx-cx, ty-cy
	if dx == 0 && dy == 0 {
		return cx, cy
	}
	q := dx*dx*1000000/(ucOvalRX*ucOvalRX) + dy*dy*1000000/(ucOvalRY*ucOvalRY)
	s := isqrt(q)
	if s == 0 {
		return cx, cy
	}
	return cx + dx*1000/s, cy + dy*1000/s
}

// RenderUseCaseSVG draws a use case spec. The spec must pass LintSpecLimits.
func RenderUseCaseSVG(spec DocSpec) string {
	return renderUseCaseSVG(spec, svgOpts{})
}

func renderUseCaseSVG(spec DocSpec, o svgOpts) string {
	type pt struct{ x, y int }
	oval := map[string]pt{}
	for i, u := range spec.UseCases {
		oval[u.ID] = pt{ucColX[i%2], ucFirstCY + ucRowPitch*(i/2)}
	}
	rows := (len(spec.UseCases) + 1) / 2
	boundBottom := ucFirstCY + ucRowPitch*(max(rows, 1)-1) + ucOvalRY + 30
	// actors: alternately left and right, level with the use cases they join
	actor := map[string]pt{}
	last := [2]int{ucBoundY + 20, ucBoundY + 20}
	for i, a := range spec.Actors {
		side := i % 2
		sum, cnt := 0, 0
		for _, l := range spec.Links {
			if l.Actor == a.ID {
				sum += oval[l.UseCase].y
				cnt++
			}
		}
		y := last[side] + ucActorGap
		if cnt > 0 {
			y = max(sum/cnt, last[side]+ucActorGap)
		}
		last[side] = y
		x := ucLeftX
		if side == 1 {
			x = ucRightX
		}
		actor[a.ID] = pt{x, y}
	}
	content := boundBottom
	for _, p := range actor {
		content = max(content, p.y+80)
	}
	legend := legendHeight(spec)
	h := content + 20 + legend
	var b strings.Builder
	ns := ` xmlns="http://www.w3.org/2000/svg"`
	if o.inline {
		ns = ""
	}
	fmt.Fprintf(&b, "<svg%s class=\"q-flow\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", ns, ucW, h, ucW, h, html.EscapeString(spec.Title))
	b.WriteString("<defs><marker id=\"arr\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"7\" markerHeight=\"7\" orient=\"auto-start-reverse\"><path class=\"ar\" d=\"M0 0L10 5L0 10z\" fill=\"#cbd5e1\"/></marker></defs>\n")
	if !o.inline {
		b.WriteString(themeStyle())
	}
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", ucW, h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(spec.Title, 70)))
	system := spec.System
	if system == "" {
		system = spec.Title
	}
	fmt.Fprintf(&b, "<rect class=\"boundary ucbound\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"8\" fill=\"none\" stroke=\"#64748b\" stroke-width=\"2\"/>\n", ucBoundX, ucBoundY, ucBoundW, boundBottom-ucBoundY)
	fmt.Fprintf(&b, "<text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"15\" font-weight=\"bold\" text-anchor=\"middle\">%s</text>\n", ucBoundX+ucBoundW/2, ucBoundY+26, html.EscapeString(truncRunes(system, 40)))
	// lines first, so ovals and figures cover their ends
	for _, l := range spec.Links {
		a, u := actor[l.Actor], oval[l.UseCase]
		sx := a.x + 16
		if a.x > ucW/2 {
			sx = a.x - 16
		}
		ex, ey := ovalEdge(u.x, u.y, sx, a.y-4)
		fmt.Fprintf(&b, "<line class=\"link\"%s x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" stroke=\"#94a3b8\" stroke-width=\"2\"/>\n", wireEnds(o, l.Actor, l.UseCase), sx, a.y-4, ex, ey)
	}
	for _, r := range spec.Relations {
		f, t := oval[r.From], oval[r.To]
		sx, sy := ovalEdge(f.x, f.y, t.x, t.y)
		ex, ey := ovalEdge(t.x, t.y, f.x, f.y)
		fmt.Fprintf(&b, "<g class=\"relation\"%s><path d=\"M%d %dL%d %d\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"2\" stroke-dasharray=\"7 5\" marker-end=\"url(#arr)\"/><text class=\"ar\" x=\"%d\" y=\"%d\" fill=\"#cbd5e1\" font-family=\"sans-serif\" font-size=\"12\" text-anchor=\"middle\">&lt;&lt;%s&gt;&gt;</text></g>\n",
			wireEnds(o, r.From, r.To), sx, sy, ex, ey, (sx+ex)/2, (sy+ey)/2-6, r.Type)
	}
	for _, u := range spec.UseCases {
		p := oval[u.ID]
		colour := "#38bdf8"
		if c := groupColour(spec, u.Group); c != "" {
			colour = c
		}
		cls := "node"
		if o.inline {
			cls = "node n-" + u.ID
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s><ellipse class=\"cd\" cx=\"%d\" cy=\"%d\" rx=\"%d\" ry=\"%d\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/><text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"14\" text-anchor=\"middle\">%s</text></g>\n",
			cls, nodeFocus(o)+nodeName(o, u.Label), p.x, p.y, ucOvalRX, ucOvalRY, colour, p.x, p.y+5, html.EscapeString(truncRunes(u.Label, 22)))
	}
	for _, a := range spec.Actors {
		p := actor[a.ID]
		colour := roleColour["user"]
		if c := groupColour(spec, a.Group); c != "" {
			colour = c
		}
		cls := "node"
		if o.inline {
			cls = "node n-" + a.ID
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s><circle class=\"cd\" cx=\"%d\" cy=\"%d\" r=\"10\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/><path d=\"M%d %dL%d %dM%d %dL%d %dM%d %dL%d %dM%d %dL%d %d\" fill=\"none\" stroke=\"%s\" stroke-width=\"2\"/><text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"13\" text-anchor=\"middle\">%s</text></g>\n",
			cls, nodeFocus(o)+nodeName(o, a.Label), p.x, p.y-24, colour,
			p.x, p.y-14, p.x, p.y+12, p.x-16, p.y-4, p.x+16, p.y-4, p.x, p.y+12, p.x-12, p.y+34, p.x, p.y+12, p.x+12, p.y+34, colour,
			p.x, p.y+52, html.EscapeString(truncRunes(a.Label, 22)))
	}
	b.WriteString(legendSVG(spec, content+10))
	b.WriteString("</svg>\n")
	return b.String()
}
