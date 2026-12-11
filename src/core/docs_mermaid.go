package qrtx

import (
	"fmt"
	"strings"
)

func mermaidText(s string) string {
	// A backtick right after `["` opens a Mermaid markdown string that the cut
	// label never closes, so it is written as the plain quote.
	s = strings.NewReplacer(`"`, "'", "`", "'", "\n", " ", "|", "/").Replace(s)
	return s
}

// mermaidEdgeLabel is the text between the bars of an edge: an unquoted label
// cannot hold a bracket, brace or parenthesis, so a label with one is quoted
// (mermaidText has already taken the double quotes out). Any other label is
// returned as it was, so a plain scenario keeps its text.
func mermaidEdgeLabel(s string) string {
	s = mermaidText(s)
	if strings.ContainsAny(s, "()[]{}<>") {
		return `"` + s + `"`
	}
	return s
}

// RenderFlowMermaid is a Mermaid flowchart of one flow: its nodes in spec
// order, then its steps in order, each edge numbered.
func RenderFlowMermaid(spec DocSpec, flow DocFlow) string {
	return RenderFlowMermaidWith(spec, flow, false)
}

// RenderFlowMermaidWith is RenderFlowMermaid with the edge animation of
// Mermaid 11 when animate is set: each edge gets an id `E<n>` (uppercase, so no
// spec id can equal it) and a line `E<n>@{ animate: true }`. Without it the
// text has no edge ids and is valid for any Mermaid version. A node whose id is
// a Mermaid keyword (`end`) is written with a prefix, in both modes, since a
// graph that names it does not draw.
func RenderFlowMermaidWith(spec DocSpec, flow DocFlow, animate bool) string {
	on := map[string]bool{}
	for _, st := range flow.Steps {
		on[st.From], on[st.To] = true, true
	}
	taken := map[string]bool{}
	for _, n := range spec.Nodes {
		taken[n.ID] = true
	}
	id := map[string]string{}
	for _, n := range spec.Nodes {
		id[n.ID] = n.ID
		if mermaidKeywords[n.ID] {
			p := "n_" + n.ID
			for taken[p] {
				p = "n" + p
			}
			taken[p], id[n.ID] = true, p
		}
	}
	// nodeID is the id written for a spec id; one no node declares is kept as it is.
	nodeID := func(x string) string {
		if v, ok := id[x]; ok {
			return v
		}
		return x
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	for _, n := range spec.Nodes {
		if on[n.ID] {
			fmt.Fprintf(&b, "  %s[\"%s\"]\n", id[n.ID], mermaidText(n.Label))
		}
	}
	for i, st := range flow.Steps {
		num := fmt.Sprintf("%d", i+1)
		lbl := num
		if st.Label != "" {
			lbl = mermaidEdgeLabel(num + " " + st.Label)
		}
		edge := "-->"
		if animate {
			edge = fmt.Sprintf("E%d@-->", i+1)
		}
		fmt.Fprintf(&b, "  %s %s|%s| %s\n", nodeID(st.From), edge, lbl, nodeID(st.To))
	}
	if animate {
		for i := range flow.Steps {
			fmt.Fprintf(&b, "  E%d@{ animate: true }\n", i+1)
		}
	}
	return b.String()
}
