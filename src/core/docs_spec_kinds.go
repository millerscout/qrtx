package qrtx

import (
	"fmt"
	"strings"
)

// Lint of the sequence and use case kinds. Every error starts with the kind and
// the diagram id, and names the message, link or relation it is about; the file
// is added by the caller.

// strayFields names the fields of s that do not belong to kind, or "".
func strayFields(s DocSpec, kind string) string {
	var bad []string
	if kind != KindFlow {
		if len(s.Nodes) > 0 {
			bad = append(bad, "nodes")
		}
		if len(s.Flows) > 0 {
			bad = append(bad, "flows")
		}
	}
	if kind != KindSequence {
		if len(s.Participants) > 0 {
			bad = append(bad, "participants")
		}
		if len(s.Messages) > 0 {
			bad = append(bad, "messages")
		}
	}
	if kind != KindUseCase {
		if s.System != "" {
			bad = append(bad, "system")
		}
		if len(s.Actors) > 0 {
			bad = append(bad, "actors")
		}
		if len(s.UseCases) > 0 {
			bad = append(bad, "usecases")
		}
		if len(s.Links) > 0 {
			bad = append(bad, "links")
		}
		if len(s.Relations) > 0 {
			bad = append(bad, "relations")
		}
	}
	return strings.Join(bad, ", ")
}

// groupLinter checks the group of each box and counts the groups of a spec.
type groupLinter struct {
	groups map[string]bool
	add    func(format string, a ...any)
}

func (g *groupLinter) check(what, id, group string) {
	if group == "" {
		return
	}
	if !specIDRE.MatchString(group) {
		g.add("%s %q has group %q; a group must be snake_case", what, id, group)
		return
	}
	if !g.groups[group] {
		g.groups[group] = true
		if len(g.groups) == MaxSpecGroups+1 {
			g.add("%s %q starts group %d; the limit is %d groups", what, id, len(g.groups), MaxSpecGroups)
		}
	}
}

func lintSequence(s DocSpec) []string {
	var out []string
	add := func(format string, a ...any) {
		out = append(out, fmt.Sprintf("sequence %q: ", s.ID)+fmt.Sprintf(format, a...))
	}
	if bad := strayFields(s, KindSequence); bad != "" {
		add("a sequence spec takes participants and messages, not %s", bad)
	}
	if len(s.Participants) == 0 {
		add("spec has no participants")
	}
	if len(s.Participants) > MaxSeqParticipants {
		add("spec has %d participants; the limit is %d", len(s.Participants), MaxSeqParticipants)
	}
	if len(s.Messages) == 0 {
		add("spec has no messages")
	}
	if len(s.Messages) > MaxSeqMessages {
		add("spec has %d messages; the limit is %d", len(s.Messages), MaxSeqMessages)
	}
	gl := &groupLinter{groups: map[string]bool{}, add: add}
	known := map[string]bool{}
	for _, p := range s.Participants {
		switch {
		case !specIDRE.MatchString(p.ID):
			add("participant id %q must be snake_case", p.ID)
		case known[p.ID]:
			add("duplicate participant id %q", p.ID)
		}
		known[p.ID] = true
		gl.check("participant", p.ID, p.Group)
	}
	for i, m := range s.Messages {
		for _, ref := range []string{m.From, m.To} {
			if !known[ref] {
				add("message %d names participant %q, which does not exist", i+1, ref)
			}
		}
	}
	return out
}

func lintUseCase(s DocSpec) []string {
	var out []string
	add := func(format string, a ...any) {
		out = append(out, fmt.Sprintf("usecase %q: ", s.ID)+fmt.Sprintf(format, a...))
	}
	if bad := strayFields(s, KindUseCase); bad != "" {
		add("a usecase spec takes system, actors, usecases, links and relations, not %s", bad)
	}
	if len(s.UseCases) == 0 {
		add("spec has no usecases")
	}
	if len(s.Actors) > MaxUCActors {
		add("spec has %d actors; the limit is %d", len(s.Actors), MaxUCActors)
	}
	if len(s.UseCases) > MaxUCUseCases {
		add("spec has %d usecases; the limit is %d", len(s.UseCases), MaxUCUseCases)
	}
	if len(s.Links) > MaxUCLinks {
		add("spec has %d links; the limit is %d", len(s.Links), MaxUCLinks)
	}
	if len(s.Relations) > MaxUCRelations {
		add("spec has %d relations; the limit is %d", len(s.Relations), MaxUCRelations)
	}
	gl := &groupLinter{groups: map[string]bool{}, add: add}
	actors := map[string]bool{}
	cases := map[string]bool{}
	for _, a := range s.Actors {
		switch {
		case !specIDRE.MatchString(a.ID):
			add("actor id %q must be snake_case", a.ID)
		case actors[a.ID] || cases[a.ID]:
			add("duplicate id %q", a.ID)
		}
		actors[a.ID] = true
		gl.check("actor", a.ID, a.Group)
	}
	for _, u := range s.UseCases {
		switch {
		case !specIDRE.MatchString(u.ID):
			add("usecase id %q must be snake_case", u.ID)
		case actors[u.ID] || cases[u.ID]:
			add("duplicate id %q", u.ID)
		}
		cases[u.ID] = true
		gl.check("usecase", u.ID, u.Group)
	}
	for i, l := range s.Links {
		if !actors[l.Actor] {
			add("link %d names actor %q, which does not exist", i+1, l.Actor)
		}
		if !cases[l.UseCase] {
			add("link %d names usecase %q, which does not exist", i+1, l.UseCase)
		}
	}
	for i, r := range s.Relations {
		if r.Type != RelInclude && r.Type != RelExtend {
			add("relation %d has type %q; use include or extend", i+1, r.Type)
		}
		for _, ref := range []string{r.From, r.To} {
			if !cases[ref] {
				add("relation %d names usecase %q, which does not exist", i+1, ref)
			}
		}
	}
	return out
}
