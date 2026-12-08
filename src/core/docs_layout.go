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

// svgTheme is the colour of each custom property of a flow diagram in the dark
// and the light scheme. The dark values are the colours the drawing has always
// had, and they stay in the SVG as presentation attributes, so a renderer that
// ignores the style shows the dark picture. The light values sit on the light
// background with at least 4.5 to 1 for text and 3 to 1 for strokes
// (TestThemeContrast).
var svgTheme = []struct{ name, dark, light string }{
	{"bg", "#0f172a", "#f8fafc"},
	{"title", "#e2e8f0", "#0f172a"},
	{"card", "#1e293b", "#ffffff"},
	{"text", "#f1f5f9", "#0f172a"},
	{"src", "#94a3b8", "#475569"},
	{"wire", "#cbd5e1", "#475569"},
	{"badge", "#1e293b", "#e2e8f0"},
	{"badgetext", "#e2e8f0", "#0f172a"},
	{"cap", "#cbd5e1", "#334155"},
	{"capdim", "#94a3b8", "#475569"},
	{"caplit", "#ffffff", "#0f172a"},
	{"dim", "#cbd5e1", "#64748b"},
	{"lit", "#2dd4bf", "#0f766e"},
	{"glow", "#fde047", "#b45309"},
	{"deco", "#64748b", "#475569"},
}

// svgStrokes maps each node outline and legend swatch colour of the dark
// palette (the group palette and the role colours) to the darker colour that
// reads on the light card. Both are matched by attribute value, so the shared
// legendSVG needs no class (TestThemeContrast holds each light value at 3 to 1
// against the light card).
var svgStrokes = []struct{ dark, light string }{
	{"#f472b6", "#db2777"}, {"#34d399", "#059669"}, {"#60a5fa", "#2563eb"}, {"#fbbf24", "#b45309"},
	{"#a78bfa", "#7c3aed"}, {"#fb923c", "#c2410c"}, {"#22d3ee", "#0e7490"}, {"#f87171", "#dc2626"},
	{"#a3e635", "#4d7c0f"}, {"#e879f9", "#a21caf"}, {"#2dd4bf", "#0f766e"}, {"#facc15", "#a16207"},
	{"#38bdf8", "#0369a1"}, {"#94a3b8", "#64748b"},
}

// themeVars returns the custom property declarations of the dark or light
// scheme, for a rule body.
func themeVars(light bool) string {
	var b strings.Builder
	for _, t := range svgTheme {
		v := t.dark
		if light {
			v = t.light
		}
		fmt.Fprintf(&b, "--q-%s:%s;", t.name, v)
	}
	for i, s := range svgStrokes {
		v := s.dark
		if light {
			v = s.light
		}
		fmt.Fprintf(&b, "--q-s%d:%s;", i, v)
	}
	return b.String()
}

// themeDark is the dark value of a theme token, for a var() fallback.
func themeDark(name string) string {
	for _, t := range svgTheme {
		if t.name == name {
			return t.dark
		}
	}
	return ""
}

// themeVar writes var(--q-name, dark value): the colour of the current scheme,
// or the dark value where custom properties are not resolved.
func themeVar(name string) string {
	return "var(--q-" + name + "," + themeDark(name) + ")"
}

// themeRules returns the rules that recolour a flow diagram from the custom
// properties. Every selector starts with svg.q-flow, so the rules reach no
// other diagram kind, and the legend is reached by descendant selectors
// because legendSVG is shared with the sequence and use case renderers.
func themeRules() string {
	rule := func(sel, prop, name string) string {
		return "svg.q-flow " + sel + "{" + prop + ":" + themeVar(name) + "}\n"
	}
	var b strings.Builder
	b.WriteString(rule(".bg", "fill", "bg"))
	b.WriteString(rule(".ti", "fill", "title"))
	b.WriteString(rule(".cd", "fill", "card"))
	b.WriteString(rule(".nl", "fill", "text"))
	b.WriteString(rule(".ns", "fill", "src"))
	b.WriteString(rule(".ar", "fill", "wire"))
	b.WriteString(rule(".wire>path:first-of-type, svg.q-flow .relation>path:first-of-type, svg.q-flow path.relation", "stroke", "wire"))
	b.WriteString(rule(".glow", "stroke", "glow"))
	b.WriteString(rule(".life, svg.q-flow rect.ucbound", "stroke", "deco"))
	b.WriteString(rule(".bd", "fill", "badge"))
	b.WriteString(rule(".bd", "stroke", "wire"))
	b.WriteString(rule(".bt", "fill", "badgetext"))
	b.WriteString(rule(".cap", "fill", "cap"))
	// a C4 element-type swatch (class c4l) keeps its C4 fill
	b.WriteString(rule(".legend:not(.c4l) rect", "fill", "card"))
	b.WriteString(rule(".legend text", "fill", "title"))
	for i, s := range svgStrokes {
		fmt.Fprintf(&b, "svg.q-flow [stroke=\"%s\"]{stroke:var(--q-s%d,%s)}\n", s.dark, i, s.dark)
	}
	return b.String()
}

// themeStyle returns the <style> of a standalone flow SVG: the custom
// properties for the dark scheme, those for the light scheme under
// prefers-color-scheme, and the rules that use them.
func themeStyle() string {
	return "<style>\n:root{" + themeVars(false) + "}\n@media (prefers-color-scheme: light){:root{" + themeVars(true) + "}}\n" + themeRules() + "</style>\n"
}

// wireEnds names the two ends of a wire for the local page's hover, which finds
// the wires that touch a node by data-from and data-to. The wiki svg has none.
func wireEnds(o svgOpts, from, to string) string {
	if !o.inline {
		return ""
	}
	return fmt.Sprintf(" data-from=\"%s\" data-to=\"%s\"", html.EscapeString(from), html.EscapeString(to))
}

// nodeFocus makes an inline node focusable, so the keyboard highlights it as
// the pointer does. The wiki svg has no tabindex.
func nodeFocus(o svgOpts) string {
	if !o.inline {
		return ""
	}
	return " tabindex=\"0\""
}

// nodeName gives an inline node its full label as an accessible name, since the
// drawn text is cut. The page script replaces it with "Open <title>" for a node
// that opens a diagram. The wiki svg carries no role or name.
func nodeName(o svgOpts, label string) string {
	if !o.inline {
		return ""
	}
	return " role=\"img\" aria-label=\"" + html.EscapeString(label) + "\""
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
	return legendSVGFor(s, s, y)
}

// legendSVGFor draws the legend of the groups of drawn, in the colours of
// full, so a picture of some of the boxes of a spec keeps the colours of the
// whole spec.
func legendSVGFor(full, drawn DocSpec, y int) string {
	var b strings.Builder
	for i, g := range specGroups(drawn) {
		x := 20 + (i%svgLegendCols)*240
		ly := y + 4 + (i/svgLegendCols)*svgLegendRowH
		fmt.Fprintf(&b, "<g class=\"legend\"><rect x=\"%d\" y=\"%d\" width=\"16\" height=\"16\" rx=\"4\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"3\"/><text x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"13\">%s</text></g>\n",
			x, ly, groupColour(full, g), x+24, ly+13, html.EscapeString(truncRunes(g, 28)))
	}
	return b.String()
}
