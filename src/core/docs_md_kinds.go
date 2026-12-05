package qrtx

import (
	"fmt"
	"strings"
)

func mdCell(s string) string { return strings.ReplaceAll(s, "|", "/") }

// renderSequenceMarkdown describes a sequence spec: a participant table, then
// the messages as a numbered list.
func renderSequenceMarkdown(spec DocSpec) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", spec.Title)
	b.WriteString("| Participant | Group | Source |\n|---|---|---|\n")
	for _, p := range spec.Participants {
		src := ""
		if p.Source != "" {
			src = "`" + p.Source + "`"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", mdCell(p.Label), p.Group, src)
	}
	b.WriteString("\n")
	for i, m := range spec.Messages {
		fmt.Fprintf(&b, "%d. %s → %s", i+1, participantLabel(spec, m.From), participantLabel(spec, m.To))
		if m.Label != "" {
			fmt.Fprintf(&b, ": %s", m.Label)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// renderUseCaseMarkdown describes a use case spec: the use cases, then which
// actor takes part in which, then the include and extend relations.
func renderUseCaseMarkdown(spec DocSpec) string {
	actor := map[string]string{}
	for _, a := range spec.Actors {
		actor[a.ID] = a.Label
	}
	use := map[string]string{}
	for _, u := range spec.UseCases {
		use[u.ID] = u.Label
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", spec.Title)
	b.WriteString("| Use case | Actors |\n|---|---|\n")
	for _, u := range spec.UseCases {
		var who []string
		for _, l := range spec.Links {
			if l.UseCase == u.ID {
				who = append(who, actor[l.Actor])
			}
		}
		fmt.Fprintf(&b, "| %s | %s |\n", mdCell(u.Label), mdCell(strings.Join(who, ", ")))
	}
	if len(spec.Relations) > 0 {
		b.WriteString("\n")
	}
	for _, r := range spec.Relations {
		fmt.Fprintf(&b, "- %s <<%s>> %s\n", use[r.From], r.Type, use[r.To])
	}
	return b.String()
}

// renderC4Markdown describes a c4 spec: a table of the elements, then the
// relationships as a list.
func renderC4Markdown(spec DocSpec) string {
	name := map[string]string{}
	for _, e := range spec.Elements {
		name[e.ID] = e.Name
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", spec.Title)
	b.WriteString("| Element | Type | Technology | Description |\n|---|---|---|---|\n")
	for _, e := range spec.Elements {
		kind := e.Type
		if e.External {
			kind = "external " + kind
		}
		if e.Boundary != "" {
			kind += " in " + mdCell(name[e.Boundary])
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", mdCell(e.Name), kind, mdCell(e.Technology), mdCell(e.Description))
	}
	if len(spec.Relationships) > 0 {
		b.WriteString("\n")
	}
	for _, r := range spec.Relationships {
		fmt.Fprintf(&b, "- %s → %s: %s", name[r.From], name[r.To], r.Label)
		if r.Technology != "" {
			fmt.Fprintf(&b, " [%s]", r.Technology)
		}
		b.WriteString("\n")
	}
	return b.String()
}
