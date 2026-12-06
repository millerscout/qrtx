package qrtx

import (
	"fmt"
	"strings"
	"testing"
)

func callPkg(dir string, imports []string, calls ...string) GoPackage {
	p := GoPackage{Dir: dir, Imports: imports, Calls: map[string]string{}}
	for _, c := range calls {
		p.Calls[c] = "F"
	}
	return p
}

// S1, S5, S7: a chain draws its nodes and edges, the lines after the block,
// and the same text twice.
func TestCallGraphMermaid(t *testing.T) {
	pkgs := []GoPackage{
		callPkg("a", []string{"b"}, "b"),
		callPkg("b", []string{"c"}, "c"),
		callPkg("c", nil),
		callPkg("lone", nil),
	}
	out := CallGraphMermaid(pkgs, "syntactic")
	for _, want := range []string{
		"call graph (syntactic): 2 edges between 3 packages",
		"```mermaid\nflowchart LR\n",
		"  a[\"a\"]\n", "  b[\"b\"]\n", "  c[\"c\"]\n",
		"  a --> b\n", "  b --> c\n",
		"1 package without calls\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "lone[") || strings.Contains(out, "edges left out") {
		t.Errorf("a package with no call is not drawn, and nothing was cut:\n%s", out)
	}
	if again := CallGraphMermaid(pkgs, "syntactic"); again != out {
		t.Error("the output differs between runs")
	}
}

// S3: 100 edges give 60, those into the most imported callees, and the count
// of the rest.
func TestCallGraphMermaidLimit(t *testing.T) {
	var pkgs []GoPackage
	hub := callPkg("hub", nil)
	pkgs = append(pkgs, hub)
	// 50 callers import and call hub (importers of hub = 50); 50 callers call
	// quiet, which nobody imports.
	for i := 0; i < 50; i++ {
		pkgs = append(pkgs, callPkg(fmt.Sprintf("h%02d", i), []string{"hub"}, "hub"))
	}
	pkgs = append(pkgs, callPkg("quiet", nil))
	for i := 0; i < 50; i++ {
		pkgs = append(pkgs, callPkg(fmt.Sprintf("q%02d", i), nil, "quiet"))
	}
	out := CallGraphMermaid(pkgs, "syntactic")
	if n := strings.Count(out, " --> "); n != MaxCallGraphEdges {
		t.Errorf("want %d edges, got %d", MaxCallGraphEdges, n)
	}
	if !strings.Contains(out, "40 edges left out\n") {
		t.Errorf("the cut is not counted:\n%s", out)
	}
	if strings.Count(out, "--> hub\n") != 50 {
		t.Error("the edges into the most imported callee are kept first")
	}
	if strings.Count(out, "--> quiet\n") != 10 {
		t.Error("the rest is filled in path order")
	}
}

// S6: no package, no graph; and a directory called end gets a legal id.
func TestCallGraphMermaidEdges(t *testing.T) {
	if got := CallGraphMermaid(nil, "syntactic"); got != "call graph: no packages\n" {
		t.Errorf("got %q", got)
	}
	out := CallGraphMermaid([]GoPackage{callPkg("end", nil, "x-y"), callPkg("x-y", nil), callPkg("x/y", nil, "x-y")}, "syntactic")
	if strings.Contains(out, "\n  end[") || strings.Contains(out, "\n  end -->") {
		t.Errorf("end is reserved in Mermaid:\n%s", out)
	}
	if !strings.Contains(out, "x_y[") || !strings.Contains(out, "x_y_2[") {
		t.Errorf("two directories with one id must get two:\n%s", out)
	}
	kw := CallGraphMermaid([]GoPackage{callPkg("graph", nil, "style"), callPkg("style", nil)}, "syntactic")
	if strings.Contains(kw, "\n  graph[") || strings.Contains(kw, "\n  style[") || !strings.Contains(kw, "graph_ --> style_") {
		t.Errorf("a keyword is not a node id:\n%s", kw)
	}
	if !strings.Contains(kw, "1 edge between 2 packages\n") {
		t.Errorf("singular counts:\n%s", kw)
	}
}
