package qrtx

import (
	"fmt"
	"strings"
)

// RenderSpecMarkdown describes a spec in text: a node table, then each flow as
// a numbered list. It carries no time, commit id or absolute path.
func RenderSpecMarkdown(spec DocSpec) string {
	switch spec.Kind {
	case KindSequence:
		return renderSequenceMarkdown(spec)
	case KindUseCase:
		return renderUseCaseMarkdown(spec)
	case KindC4:
		return renderC4Markdown(spec)
	}
	label := map[string]string{}
	for _, n := range spec.Nodes {
		label[n.ID] = n.Label
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", spec.Title)
	if spec.Evidence != "" {
		fmt.Fprintf(&b, "Evidence: %s\n\n", spec.Evidence)
	}
	b.WriteString("| Node | Role | Source |\n|---|---|---|\n")
	for _, n := range spec.Nodes {
		src := ""
		if n.Source != "" {
			src = "`" + n.Source + "`"
		}
		name := n.Label
		if n.Sub != "" {
			name += " (" + n.Sub + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", strings.ReplaceAll(name, "|", "/"), n.Role, src)
	}
	for _, f := range spec.Flows {
		fmt.Fprintf(&b, "\n#### %s\n\n", f.Title)
		for i, st := range f.Steps {
			fmt.Fprintf(&b, "%d. %s → %s", i+1, label[st.From], label[st.To])
			if st.Label != "" {
				fmt.Fprintf(&b, ": %s", st.Label)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString(termsMarkdown(spec))
	return b.String()
}
