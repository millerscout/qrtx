package qrtx

import (
	"fmt"
	"strings"
)

func mermaidText(s string) string {
	s = strings.NewReplacer(`"`, "'", "\n", " ", "|", "/").Replace(s)
	return s
}

// RenderFlowMermaid is a Mermaid flowchart of one flow: its nodes in spec
// order, then its steps in order, each edge numbered.
func RenderFlowMermaid(spec DocSpec, flow DocFlow) string {
	on := map[string]bool{}
	for _, st := range flow.Steps {
		on[st.From], on[st.To] = true, true
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	for _, n := range spec.Nodes {
		if on[n.ID] {
			fmt.Fprintf(&b, "  %s[\"%s\"]\n", n.ID, mermaidText(n.Label))
		}
	}
	for i, st := range flow.Steps {
		lbl := fmt.Sprintf("%d", i+1)
		if st.Label != "" {
			lbl += " " + mermaidText(st.Label)
		}
		fmt.Fprintf(&b, "  %s -->|%s| %s\n", st.From, lbl, st.To)
	}
	return b.String()
}
