package qrtx

import (
	"fmt"
	"sort"
	"strings"
)

// The read-only side of `docs gen`: these helpers only read a DocsOutput that
// was built in memory, so `docs preview` can show the pages and diagrams to a
// planner that may not write anything.

// MaxPreviewBlockLines is how many lines of a Mermaid block a preview prints
// unless it is asked for the whole page.
const MaxPreviewBlockLines = 40

// PreviewEntry is one page `docs gen` would write.
type PreviewEntry struct {
	Page    string   // the view name: architecture, workflow, bdd-<slug>, spec-<slug>
	Size    int      // bytes of the generated markdown
	SpecIDs []string // the specs the page was drawn from, in page order
}

// PreviewIndex lists the pages of out, sorted by name, with their spec ids.
func PreviewIndex(out DocsOutput) []PreviewEntry {
	var entries []PreviewEntry
	for path, body := range out.Pages {
		view := strings.TrimSuffix(strings.TrimPrefix(path, "generated/"), ".md")
		e := PreviewEntry{Page: view, Size: len(body)}
		for _, s := range out.ViewSpecs[view] {
			e.SpecIDs = append(e.SpecIDs, s.ID)
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Page < entries[j].Page })
	return entries
}

// PreviewPage returns the generated markdown of one page. Unless full is set,
// each Mermaid block is cut to MaxPreviewBlockLines lines and followed by a
// line that says how many were left out.
func PreviewPage(out DocsOutput, name string, full bool) (string, error) {
	body, ok := out.Pages["generated/"+name+".md"]
	if !ok {
		var names []string
		for _, e := range PreviewIndex(out) {
			names = append(names, e.Page)
		}
		return "", fmt.Errorf("no page %q; the pages are: %s", name, strings.Join(names, ", "))
	}
	if full {
		return body, nil
	}
	return capMermaidBlocks(body, MaxPreviewBlockLines), nil
}

func capMermaidBlocks(md string, max int) string {
	var b strings.Builder
	in, n := false, 0
	for _, line := range strings.SplitAfter(md, "\n") {
		trimmed := strings.TrimRight(line, "\n")
		switch {
		case !in && trimmed == "```mermaid":
			in, n = true, 0
		case in && trimmed == "```":
			if n > max {
				fmt.Fprintf(&b, "... %d more Mermaid lines left out; pass --full to print them\n", n-max)
			}
			in = false
		case in:
			n++
			if n > max {
				continue
			}
		}
		b.WriteString(line)
	}
	return b.String()
}

// FindDiagram finds one spec by id on any page. An id that is on two pages is
// an error that lists the matches as "<page>/<id>", which is also the form that
// picks one.
func FindDiagram(out DocsOutput, ref string) (page string, spec DocSpec, err error) {
	var pages []string
	for p := range out.ViewSpecs {
		pages = append(pages, p)
	}
	sort.Strings(pages)
	var found [][2]string // page, id
	var all []string
	for _, p := range pages {
		for _, s := range out.ViewSpecs[p] {
			all = append(all, p+"/"+s.ID)
			if ref == s.ID || ref == p+"/"+s.ID {
				found = append(found, [2]string{p, s.ID})
			}
		}
	}
	switch len(found) {
	case 0:
		return "", DocSpec{}, fmt.Errorf("no diagram %q; the diagrams are: %s", ref, strings.Join(all, ", "))
	case 1:
		for _, s := range out.ViewSpecs[found[0][0]] {
			if s.ID == found[0][1] {
				return found[0][0], s, nil
			}
		}
	}
	var names []string
	for _, f := range found {
		names = append(names, f[0]+"/"+f[1])
	}
	return "", DocSpec{}, fmt.Errorf("diagram %q is on %d pages; pick one: %s", ref, len(found), strings.Join(names, ", "))
}

// HasOpens reports whether any box of the spec opens another diagram.
func HasOpens(s DocSpec) bool { return len(specOpens(s)) > 0 }

// DiagramMermaid is the Mermaid text of one spec: a block per flow, the
// sequence diagram of a sequence, or a line that says the kind has none.
func DiagramMermaid(s DocSpec) string {
	var b strings.Builder
	switch KindOf(s) {
	case KindSequence:
		fmt.Fprintf(&b, "```mermaid\n%s```\n", RenderSequenceMermaid(s))
	case KindUseCase, KindC4:
		fmt.Fprintf(&b, "%s diagrams have no Mermaid text (SVG only)\n", KindOf(s))
	default:
		if len(s.Flows) == 0 {
			b.WriteString("no flows: the spec is one picture of its boxes, with no Mermaid text\n")
		}
		for _, f := range s.Flows {
			fmt.Fprintf(&b, "%s\n```mermaid\n%s```\n", f.Title, RenderFlowMermaid(s, f))
		}
	}
	return b.String()
}
