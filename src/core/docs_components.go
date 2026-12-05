package qrtx

import (
	"fmt"
	"sort"
	"strings"
)

// Components is the propose-context view of the packages a change touches:
// for each, the packages that import it (callers), the ones it imports
// (callees), and a Mermaid diagram of them. The packages are those the
// manifest lists plus the Go packages of the files its tasks name. It has its
// own line budget and does not change graph_neighbors.

const maxComponentLines = 20

// Component is one touched package and its neighbours.
type Component struct {
	Package string   `json:"package"`
	Callers []string `json:"callers"`
	Callees []string `json:"callees"`
	Diagram string   `json:"diagram"`
	// Truncated is set when the line budget cut neighbours off.
	Truncated bool `json:"truncated,omitempty"`
}

func componentsFor(repoRoot, slug string, declared []string) ([]Component, error) {
	pkgs, err := ScanGoPackages(repoRoot)
	if err != nil || len(pkgs) == 0 {
		return nil, err
	}
	byDir := map[string]GoPackage{}
	dirs := map[string]bool{}
	for _, p := range pkgs {
		byDir[p.Dir] = p
		dirs[p.Dir] = true
	}
	touched := map[string]bool{}
	for _, d := range declared {
		d = strings.Trim(strings.ReplaceAll(d, `\`, "/"), "/")
		if dirs[d] {
			touched[d] = true
		}
	}
	if _, tasks, err := readChangeText(repoRoot, slug); err == nil {
		for _, t := range ParseTasks(tasks) {
			for _, p := range t.Paths {
				if d := packageOfPath(p, dirs); d != "" {
					touched[d] = true
				}
			}
		}
	}
	var order []string
	for d := range touched {
		order = append(order, d)
	}
	sort.Strings(order)
	budget := maxComponentLines
	var out []Component
	for _, d := range order {
		c := Component{Package: d, Callers: []string{}, Callees: []string{}}
		for _, p := range pkgs {
			for _, imp := range p.Imports {
				if imp == d {
					c.Callers = append(c.Callers, p.Dir)
				}
			}
		}
		c.Callees = append(c.Callees, byDir[d].Imports...)
		if len(c.Callers) > budget {
			c.Callers, c.Truncated = c.Callers[:budget], true
		}
		budget -= len(c.Callers)
		if len(c.Callees) > budget {
			c.Callees, c.Truncated = c.Callees[:budget], true
		}
		budget -= len(c.Callees)
		c.Diagram = componentDiagram(c)
		out = append(out, c)
		if budget <= 0 {
			break
		}
	}
	return out, nil
}

func componentDiagram(c Component) string {
	label := func(d string) string {
		if d == "." {
			return "(root)"
		}
		return d
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	fmt.Fprintf(&b, "  %s[\"%s\"]\n", docNodeID(c.Package), mermaidText(label(c.Package)))
	for _, d := range c.Callers {
		fmt.Fprintf(&b, "  %s[\"%s\"] --> %s\n", docNodeID(d), mermaidText(label(d)), docNodeID(c.Package))
	}
	for _, d := range c.Callees {
		fmt.Fprintf(&b, "  %s --> %s[\"%s\"]\n", docNodeID(c.Package), docNodeID(d), mermaidText(label(d)))
	}
	return b.String()
}
