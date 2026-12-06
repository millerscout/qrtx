package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// RenderDrawio renders a spec as a draw.io file (an mxfile): one page per flow,
// every node of the spec at its SVG grid slot, and the flow's steps as numbered
// arrows. The XML is uncompressed and uses only the elements the format
// documents, so the same spec gives the same bytes. Labels are written in full
// and XML-escaped; no style sets html=1, so draw.io shows them as plain text.
// A node's source path is its tooltip, never a link.
func RenderDrawio(spec DocSpec) string {
	var b strings.Builder
	b.WriteString("<mxfile>\n")
	for _, f := range spec.Flows {
		drawioPage(&b, spec, f)
	}
	b.WriteString("</mxfile>\n")
	return b.String()
}

// drawioText escapes s for an XML attribute value. Invalid UTF-8 and the runes
// XML 1.0 forbids are dropped, and tab, newline and carriage return are written
// as character references so a conforming parser keeps them.
func drawioText(s string) string {
	var b strings.Builder
	for _, r := range strings.ToValidUTF8(s, "") {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000:
			b.WriteRune(r)
		}
	}
	return strings.NewReplacer("\t", "&#9;", "\n", "&#10;", "\r", "&#13;").Replace(html.EscapeString(b.String()))
}

func drawioPage(b *strings.Builder, spec DocSpec, flow DocFlow) {
	on := map[string]bool{}
	pos := map[string]slot{}
	for _, st := range flow.Steps {
		on[st.From], on[st.To] = true, true
	}
	for i, n := range spec.Nodes {
		pos[n.ID] = nodeSlot(i)
	}
	grid := gridHeight(len(spec.Nodes))
	pageH := grid + legendHeight(spec)
	fmt.Fprintf(b, "<diagram id=\"%s\" name=\"%s\">\n", drawioText(spec.ID+"__"+flow.ID), drawioText(flow.Title))
	fmt.Fprintf(b, "<mxGraphModel dx=\"%d\" dy=\"%d\" grid=\"0\" tooltips=\"1\" connect=\"1\" arrows=\"1\" page=\"1\" pageScale=\"1\" pageWidth=\"%d\" pageHeight=\"%d\" background=\"#0f172a\" math=\"0\" shadow=\"0\">\n", svgW, pageH, svgW, pageH)
	b.WriteString("<root>\n<mxCell id=\"0\"/>\n<mxCell id=\"1\" parent=\"0\"/>\n")
	for _, n := range spec.Nodes {
		style := fmt.Sprintf("rounded=1;whiteSpace=wrap;fillColor=#1e293b;strokeColor=%s;strokeWidth=2;fontColor=#f1f5f9;fontSize=15", nodeColour(spec, n))
		if !on[n.ID] {
			style += ";opacity=35;textOpacity=35"
		}
		tip := ""
		if n.Source != "" {
			tip = fmt.Sprintf(" tooltip=\"%s\"", drawioText(n.Source))
		}
		p := pos[n.ID]
		fmt.Fprintf(b, "<object id=\"n_%s\" label=\"%s\"%s><mxCell style=\"%s\" vertex=\"1\" parent=\"1\"><mxGeometry x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" as=\"geometry\"/></mxCell></object>\n",
			n.ID, drawioText(n.Label), tip, style, p.x, p.y, svgBoxW, svgBoxH)
	}
	for i, g := range specGroups(spec) {
		x := 20 + (i%svgLegendCols)*240
		y := grid + 4 + (i/svgLegendCols)*svgLegendRowH
		fmt.Fprintf(b, "<mxCell id=\"g%d\" value=\"%s\" style=\"rounded=1;fillColor=#1e293b;strokeColor=%s;strokeWidth=3;fontColor=#e2e8f0;fontSize=13;align=left;spacingLeft=24;verticalAlign=middle\" vertex=\"1\" parent=\"1\"><mxGeometry x=\"%d\" y=\"%d\" width=\"220\" height=\"20\" as=\"geometry\"/></mxCell>\n",
			i+1, drawioText(g), groupColour(spec, g), x, y)
	}
	for i, st := range flow.Steps {
		label := fmt.Sprintf("%d", i+1)
		if st.Label != "" {
			label += ". " + st.Label
		}
		fmt.Fprintf(b, "<mxCell id=\"e%d\" value=\"%s\" style=\"endArrow=classic;curved=1;strokeColor=#cbd5e1;strokeWidth=2;fontColor=#e2e8f0;labelBackgroundColor=#0f172a\" edge=\"1\" parent=\"1\" source=\"n_%s\" target=\"n_%s\"><mxGeometry relative=\"1\" as=\"geometry\"/></mxCell>\n",
			i+1, drawioText(label), st.From, st.To)
	}
	b.WriteString("</root>\n</mxGraphModel>\n</diagram>\n")
}
