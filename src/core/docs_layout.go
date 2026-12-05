package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// Grid growth and group colours shared by the SVG and draw.io renderers.

// svgRowPitch is the gap between rows after the third: the gap between rows 2
// and 3 of the fixed grid, so a spec of 12 nodes or fewer keeps its old slots.
const svgRowPitch = 179

// svgLegendCols is the number of legend entries on one row of the legend.
const svgLegendCols = 4

// svgLegendRowH is the height of one row of the legend.
const svgLegendRowH = 28

// groupPalette is the colour of each group, taken in order of first appearance.
var groupPalette = [MaxSpecGroups]string{
	"#f472b6", "#34d399", "#60a5fa", "#fbbf24", "#a78bfa", "#fb923c",
	"#22d3ee", "#f87171", "#a3e635", "#e879f9", "#2dd4bf", "#facc15",
}

// rowY is the y of grid row r.
func rowY(r int) int {
	if r < len(svgRows) {
		return svgRows[r]
	}
	return svgRows[len(svgRows)-1] + (r-len(svgRows)+1)*svgRowPitch
}

// gridHeight is the height of the node grid for n nodes. Up to 12 nodes it is
// the fixed svgGridH.
func gridHeight(n int) int {
	rows := (n + 3) / 4
	if rows <= len(svgRows) {
		return svgGridH
	}
	return rowY(rows-1) + svgBoxH + (svgGridH - svgRows[len(svgRows)-1] - svgBoxH)
}

// flowOrder lists the node ids of spec in the order their slots are filled for
// flow: the nodes the flow uses first, in order of first appearance in its
// steps, then the others in spec order. A flow that uses at most four nodes,
// in spec order from the first node, therefore keeps the slots nodeSlot gives;
// past the first row flowSlot runs every second row right to left.
func flowOrder(spec DocSpec, flow DocFlow) []string {
	have := make(map[string]bool, len(spec.Nodes))
	for _, n := range spec.Nodes {
		have[n.ID] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(spec.Nodes))
	use := func(id string) {
		if have[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, st := range flow.Steps {
		use(st.From)
		use(st.To)
	}
	for _, n := range spec.Nodes {
		use(n.ID)
	}
	return out
}

// flowSlot is the slot of the k-th node in flowOrder: the grid of nodeSlot,
// with every second row filled right to left, so that a step that wraps to the
// next row stays under the box it came from.
func flowSlot(k int) slot {
	r, c := k/4, k%4
	if r%2 == 1 {
		c = 3 - c
	}
	return slot{svgCols[c], rowY(r)}
}

// specGroups lists the groups of a spec in order of first appearance.
func specGroups(s DocSpec) []string {
	var out []string
	seen := map[string]bool{}
	note := func(g string) {
		if g != "" && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	for _, n := range s.Nodes {
		note(n.Group)
	}
	for _, p := range s.Participants {
		note(p.Group)
	}
	for _, a := range s.Actors {
		note(a.Group)
	}
	for _, u := range s.UseCases {
		note(u.Group)
	}
	for _, e := range s.Elements {
		note(e.Group)
	}
	return out
}

// groupColour is the colour of group g in spec s, or "" when g is not in it.
func groupColour(s DocSpec, g string) string {
	for i, name := range specGroups(s) {
		if name == g && i < len(groupPalette) {
			return groupPalette[i]
		}
	}
	return ""
}

// nodeColour is the stroke colour of node n: its group's colour when it has
// one, otherwise the colour of its role.
func nodeColour(s DocSpec, n DocNode) string {
	if c := groupColour(s, n.Group); c != "" {
		return c
	}
	return roleColour[n.Role]
}

// legendHeight is the height of the legend: nothing when the spec has no group.
func legendHeight(s DocSpec) int {
	g := len(specGroups(s))
	if g == 0 {
		return 0
	}
	return svgLegendRowH*((g+svgLegendCols-1)/svgLegendCols) + 8
}

// legendSVG draws the legend at y: a swatch and the group name for each group.
func legendSVG(s DocSpec, y int) string {
	var b strings.Builder
	for i, g := range specGroups(s) {
		x := 20 + (i%svgLegendCols)*240
		ly := y + 4 + (i/svgLegendCols)*svgLegendRowH
		fmt.Fprintf(&b, "<g class=\"legend\"><rect x=\"%d\" y=\"%d\" width=\"16\" height=\"16\" rx=\"4\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"3\"/><text x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"13\">%s</text></g>\n",
			x, ly, groupColour(s, g), x+24, ly+13, html.EscapeString(truncRunes(g, 28)))
	}
	return b.String()
}
