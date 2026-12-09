package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// The sequence renderer draws one lifeline per participant and the messages
// top to bottom in list order. Like the flow renderer it uses integer
// arithmetic only, so the same spec gives the same bytes, and it never emits a
// script, an event handler, a foreignObject or a link.

const (
	seqMinW    = 1000 // narrowest canvas; it grows by seqColW per lifeline
	seqColW    = 190  // room for one lifeline: a head box plus a gap
	seqHeadY   = 46   // top of a head box or a figure
	seqHeadH   = 46   // height of a head box
	seqHeadW   = 170  // width of a head box
	seqLifeTop = 112  // where a lifeline starts
	seqFirstY  = 150  // y of the first message
	seqPitch   = 44   // distance between messages
	seqBarHalf = 6    // half the width of an activation bar
	seqSelfW   = 44   // how far a message to itself sticks out
	seqMaxLbl  = 60
)

// seqBar is an activation bar: a column and the first and last message rows.
type seqBar struct{ col, from, to int }

// seqCol returns the x of the lifeline of participant i of n.
func seqCol(i, n int) int { return (2*i + 1) * seqWidth(n) / (2 * n) }

// seqWidth is the canvas width for n lifelines: heads never overlap.
func seqWidth(n int) int {
	if w := n * seqColW; w > seqMinW {
		return w
	}
	return seqMinW
}

// seqRowY is the y of message row i.
func seqRowY(i int) int { return seqFirstY + seqPitch*i }

// seqBars finds the activation bars of a sequence spec. A message with Activate
// opens a bar on its receiver; the bar runs to the last later message that goes
// from the receiver back to the sender, or to the last message when there is none.
func seqBars(s DocSpec, col map[string]int) []seqBar {
	var out []seqBar
	for i, m := range s.Messages {
		if !m.Activate {
			continue
		}
		end := len(s.Messages) - 1
		for j := len(s.Messages) - 1; j > i; j-- {
			if s.Messages[j].From == m.To && s.Messages[j].To == m.From {
				end = j
				break
			}
		}
		out = append(out, seqBar{col: col[m.To], from: i, to: end})
	}
	return out
}

// RenderSequenceSVG draws a sequence spec. The spec must pass LintSpecLimits.
func RenderSequenceSVG(spec DocSpec) string {
	return renderSequenceSVG(spec, svgOpts{})
}

func renderSequenceSVG(spec DocSpec, o svgOpts) string {
	n := len(spec.Participants)
	col := map[string]int{}
	idx := map[string]int{}
	for i, p := range spec.Participants {
		col[p.ID] = i
		idx[p.ID] = seqCol(i, n)
	}
	bars := seqBars(spec, col)
	covered := func(c, row int) bool {
		for _, b := range bars {
			if b.col == c && row >= b.from && row <= b.to {
				return true
			}
		}
		return false
	}
	bottom := seqRowY(len(spec.Messages)-1) + 30
	legend := legendHeight(spec)
	h := bottom + 20 + legend
	var b strings.Builder
	ns := ` xmlns="http://www.w3.org/2000/svg"`
	if o.inline {
		ns = ""
	}
	fmt.Fprintf(&b, "<svg%s class=\"q-flow\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", ns, seqWidth(len(spec.Participants)), h, seqWidth(len(spec.Participants)), h, html.EscapeString(spec.Title))
	b.WriteString("<defs><marker id=\"arr\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"7\" markerHeight=\"7\" orient=\"auto-start-reverse\"><path class=\"ar\" d=\"M0 0L10 5L0 10z\" fill=\"#cbd5e1\"/></marker></defs>\n")
	motion := MotionSequence
	if len(spec.Messages) > motionSeqMaxSteps {
		motion = MotionFlow
	}
	if !o.inline {
		b.WriteString(themeStyle())
		b.WriteString(motionStyle(motion, len(spec.Messages), true))
	}
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", seqWidth(len(spec.Participants)), h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(spec.Title, 70)))
	// lifelines, then activation bars, so messages are drawn over both
	for _, p := range spec.Participants {
		x := idx[p.ID]
		fmt.Fprintf(&b, "<line class=\"life\" x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" stroke=\"#64748b\" stroke-width=\"2\" stroke-dasharray=\"6 6\"/>\n", x, seqLifeTop, x, bottom)
	}
	for _, br := range bars {
		x := seqCol(br.col, n)
		y1, y2 := seqRowY(br.from)-10, seqRowY(br.to)+10
		fmt.Fprintf(&b, "<rect class=\"bar cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" fill=\"#1e293b\" stroke=\"#38bdf8\" stroke-width=\"2\"/>\n", x-seqBarHalf, y1, 2*seqBarHalf, y2-y1)
	}
	for i, m := range spec.Messages {
		y := seqRowY(i)
		x1, x2 := idx[m.From], idx[m.To]
		cls := fmt.Sprintf("wire s%d", i+1)
		base := ""
		if !o.inline {
			base = " class=\"base\""
		}
		dash := ""
		if m.Reply {
			dash = " stroke-dasharray=\"7 5\""
		}
		var d string
		var lx, ly, nx, ny int
		anchor := "middle"
		if m.From == m.To {
			x := x1
			if covered(col[m.From], i) {
				x += seqBarHalf
			}
			d = fmt.Sprintf("M%d %dL%d %dL%d %dL%d %d", x, y-8, x+seqSelfW, y-8, x+seqSelfW, y+10, x+2, y+10)
			lx, ly, anchor = x+seqSelfW+8, y+2, "start"
			nx, ny = x+seqSelfW/2, y-8
		} else {
			dir := 1
			if x2 < x1 {
				dir = -1
			}
			if covered(col[m.From], i) {
				x1 += dir * seqBarHalf
			}
			if covered(col[m.To], i) {
				x2 -= dir * seqBarHalf
			}
			d = fmt.Sprintf("M%d %dL%d %d", x1, y, x2, y)
			lx, ly = (x1+x2)/2, y-8
			nx, ny = x1+dir*18, y
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s><path%s d=\"%s\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"2\"%s marker-end=\"url(#arr)\"/>", cls, wireEnds(o, m.From, m.To), base, d, dash)
		if !o.inline && motion == MotionSequence && m.From != m.To {
			fmt.Fprintf(&b, "<path class=\"glow\" d=\"%s\" pathLength=\"100\" fill=\"none\" stroke=\"%s\" stroke-width=\"4\" stroke-dasharray=\"10 200\" stroke-dashoffset=\"10\"/>", d, motionGlow)
		}
		lblMax := seqMaxLbl
		if m.From != m.To {
			// about 7px a character: keep the label between its two lifelines
			span := x2 - x1
			if span < 0 {
				span = -span
			}
			if c := (span - 30) / 7; c < lblMax {
				lblMax = max(c, 4)
			}
		}
		if m.Label != "" {
			fmt.Fprintf(&b, "<text class=\"ti\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"13\" text-anchor=\"%s\">%s</text>", lx, ly, anchor, html.EscapeString(truncRunes(m.Label, lblMax)))
		}
		fmt.Fprintf(&b, "<circle class=\"bd\" cx=\"%d\" cy=\"%d\" r=\"10\" fill=\"#1e293b\" stroke=\"#cbd5e1\"/><text class=\"bt\" x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"11\" text-anchor=\"middle\">%d</text></g>\n", nx, ny, nx, ny+4, i+1)
	}
	// heads last, so a label never hides behind a line
	for i, p := range spec.Participants {
		x := seqCol(i, n)
		colour := sequenceColour(spec, p)
		cls := "node"
		if o.inline {
			cls = "node n-" + p.ID
		}
		fmt.Fprintf(&b, "<g class=\"%s\"%s>", cls, nodeFocus(o)+nodeName(o, p.Label))
		if p.Actor {
			fmt.Fprintf(&b, "<circle class=\"cd\" cx=\"%d\" cy=\"%d\" r=\"9\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/><path d=\"M%d %dL%d %dM%d %dL%d %dM%d %dL%d %dM%d %dL%d %d\" fill=\"none\" stroke=\"%s\" stroke-width=\"2\"/>",
				x, seqHeadY+9, colour, x, seqHeadY+18, x, seqHeadY+34, x-13, seqHeadY+25, x+13, seqHeadY+25, x, seqHeadY+34, x-10, seqHeadY+48, x, seqHeadY+34, x+10, seqHeadY+48, colour)
			fmt.Fprintf(&b, "<text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"13\" text-anchor=\"middle\">%s</text>", x, seqLifeTop-4, html.EscapeString(truncRunes(p.Label, 24)))
		} else {
			fmt.Fprintf(&b, "<rect class=\"cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"8\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"/>", x-seqHeadW/2, seqHeadY+20, seqHeadW, seqHeadH, colour)
			fmt.Fprintf(&b, "<text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"14\" text-anchor=\"middle\">%s</text>", x, seqHeadY+48, html.EscapeString(truncRunes(p.Label, 22)))
		}
		b.WriteString("</g>\n")
	}
	b.WriteString(legendSVG(spec, bottom+20))
	if o.inline {
		for i, m := range spec.Messages {
			line := fmt.Sprintf("%d. %s → %s", i+1, participantLabel(spec, m.From), participantLabel(spec, m.To))
			if m.Label != "" {
				line += ": " + m.Label
			}
			fmt.Fprintf(&b, "<text class=\"cap s%d\" x=\"20\" y=\"%d\">%s</text>\n", i+1, h-4, html.EscapeString(truncRunes(line, svgMaxStp)))
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func participantLabel(s DocSpec, id string) string {
	for _, p := range s.Participants {
		if p.ID == id {
			return p.Label
		}
	}
	return id
}

// sequenceColour is the stroke of a participant: its group colour, or a default.
func sequenceColour(s DocSpec, p DocParticipant) string {
	if c := groupColour(s, p.Group); c != "" {
		return c
	}
	if p.Actor {
		return roleColour["user"]
	}
	return roleColour["orch"]
}

// RenderSequenceMermaid is a Mermaid sequenceDiagram of a sequence spec.
func RenderSequenceMermaid(spec DocSpec) string {
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	for _, p := range spec.Participants {
		kw := "participant"
		if p.Actor {
			kw = "actor"
		}
		fmt.Fprintf(&b, "  %s %s as %s\n", kw, p.ID, mermaidText(p.Label))
	}
	for _, m := range spec.Messages {
		arrow := "->>"
		if m.Reply {
			arrow = "-->>"
		}
		fmt.Fprintf(&b, "  %s%s%s: %s\n", m.From, arrow, m.To, mermaidText(m.Label))
	}
	return b.String()
}
