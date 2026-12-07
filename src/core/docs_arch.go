package qrtx

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The architecture view: one node per Go package, linked to its
// contract.sdd.md when it has one, and one flow per entry point that follows
// the first unvisited package it calls, in sorted order, until none is left; a
// flow with no call falls back to the first unvisited import.

// ErrNoComponents is returned when the repository has no Go package.
var ErrNoComponents = errors.New("no Go packages found: the architecture view has no components")

// GoPackage is one directory of Go code.
type GoPackage struct {
	Dir     string   // repository-relative, "." for the root
	Imports []string // in-repo package dirs imported, sorted
	// Calls maps a called in-repo package dir to the first function called
	// there, as the call finder saw it.
	Calls       map[string]string
	HasContract bool
}

// ArchView is the architecture diagrams of a repository.
type ArchView struct {
	Specs []DocSpec
	// Overviews are the diagrams of namespaces, one box per namespace, each
	// opening the diagram that holds its packages. Empty when the whole
	// architecture fits in one diagram.
	Overviews []DocSpec
	// Code is the diagram of the files of a package, one for each of the
	// packages with the most importers; a package box of Specs opens its one.
	// It is kept apart from Specs, which the prose step reads.
	Code         []DocSpec
	Packages     int
	WithContract int
	// DroppedFlows counts import chains left out of a diagram by the 6-flow limit.
	DroppedFlows int
	// Finder names the call finder that produced the flows; Warnings are what
	// it skipped.
	Finder   string
	Warnings []string
}

var nonIDRE = regexp.MustCompile(`[^a-z0-9]+`)

// docNodeID makes a snake_case node id from a package directory.
func docNodeID(dir string) string {
	if dir == "." {
		return "root"
	}
	id := strings.Trim(nonIDRE.ReplaceAllString(strings.ToLower(dir), "_"), "_")
	if id == "" || id[0] < 'a' || id[0] > 'z' {
		id = "p_" + id
	}
	return id
}

// ScanGoPackages lists the Go packages under repoRoot: every directory with a
// non-test .go file, except dot directories, vendor, node_modules and
// testdata. Imports are resolved by module prefix, with no contract needed.
func ScanGoPackages(repoRoot string) ([]GoPackage, error) {
	pkgs, _, err := scanGoPackages(repoRoot, SyntacticFinder)
	return pkgs, err
}

// scanGoPackages is ScanGoPackages with a call finder; it also returns the
// finder's warnings.
func scanGoPackages(repoRoot string, finder CallFinder) ([]GoPackage, []string, error) {
	mods, modWarns := findGoModules(repoRoot)
	dirs := map[string]bool{}
	err := filepath.WalkDir(repoRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if path != repoRoot && (strings.HasPrefix(n, ".") || n == "vendor" || n == "node_modules" || n == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") && !strings.HasSuffix(d.Name(), "_test.go") {
			rel, _ := filepath.Rel(repoRoot, filepath.Dir(path))
			dirs[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	var out []GoPackage
	for dir := range dirs {
		out = append(out, GoPackage{Dir: dir})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	scanWarns := modWarns
	for i := range out {
		p := &out[i]
		owned := inModules(mods, p.Dir) // a directory under no module has no module path to resolve against
		imps, iw, err := goImportsLenient(filepath.Join(repoRoot, filepath.FromSlash(p.Dir)))
		if err != nil {
			return nil, nil, err
		}
		for _, w := range iw { // a file that does not parse costs only its own imports
			scanWarns = append(scanWarns, p.Dir+"/"+w)
		}
		seen := map[string]bool{}
		for _, imp := range imps {
			target := ""
			if owned {
				target = moduleDirIn(mods, imp)
			}
			if target != "" && target != p.Dir && dirs[target] && !seen[target] {
				seen[target] = true
				p.Imports = append(p.Imports, target)
			}
		}
		sort.Strings(p.Imports)
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(p.Dir), contractFileName)); err == nil {
			p.HasContract = true
		}
	}
	var dirList []string
	for _, p := range out {
		if len(mods) == 0 || inModules(mods, p.Dir) { // with no module the finders see every dir, as before
			dirList = append(dirList, p.Dir)
		}
	}
	edges, warns, err := finder.Find(repoRoot, mods, dirList)
	if err != nil {
		return nil, nil, err
	}
	for i := range out {
		out[i].Calls = edges[out[i].Dir]
	}
	return out, append(scanWarns, warns...), nil
}

// isEntryDir reports whether dir is a binary's main package: src/qrtx or a
// plugin at src/qrtx-<kind>-<name> (the kit and telemetry are libraries).
func isEntryDir(dir string) bool {
	name, ok := strings.CutPrefix(dir, "src/")
	if !ok || strings.Contains(name, "/") {
		return false
	}
	return name == "qrtx" || (strings.HasPrefix(name, "qrtx-") && name != "qrtx-kit" && name != "qrtx-telemetry")
}

func archRole(dir string) string {
	switch {
	case strings.HasPrefix(dir, "cmd/") || isEntryDir(dir):
		return "user"
	case strings.HasPrefix(dir, "providers/") || strings.HasSuffix(dir, "/provider") || dir == "src/qrtx-kit":
		return "ext"
	case strings.HasPrefix(dir, "wiki") || strings.HasPrefix(dir, "src/core/wiki"):
		return "vector"
	case dir == "src/core" || dir == ".":
		return "orch"
	}
	return "compute"
}

// BuildArchView builds the architecture diagrams. More than MaxSpecNodes
// packages split by top-level directory, then by the next one, until each
// diagram fits; a group that cannot be split further is cut into slices.
func BuildArchView(repoRoot string) (ArchView, error) {
	return BuildArchViewWith(repoRoot, SyntacticFinder)
}

// BuildArchViewWith builds the architecture diagrams with the given call finder.
func BuildArchViewWith(repoRoot string, finder CallFinder) (ArchView, error) {
	pkgs, warns, err := scanGoPackages(repoRoot, finder)
	if err != nil {
		return ArchView{}, err
	}
	name := path.Base(goModulePath(repoRoot))
	if goModulePath(repoRoot) == "" {
		name = filepath.Base(repoRoot)
	}
	v, err := archViewNamed(pkgs, finder.Name, name)
	v.Warnings = warns
	if err == nil {
		addCodeSpecs(repoRoot, pkgs, &v)
	}
	return v, err
}

func archViewOf(pkgs []GoPackage, finder string) (ArchView, error) {
	return archViewNamed(pkgs, finder, "")
}

// archViewNamed is archViewOf with the name of the project, which the top
// overview carries in its title so the page says what it is an overview of.
func archViewNamed(pkgs []GoPackage, finder, name string) (ArchView, error) {
	if len(pkgs) == 0 {
		return ArchView{}, ErrNoComponents
	}
	v := ArchView{Packages: len(pkgs), Finder: finder}
	for _, p := range pkgs {
		if p.HasContract {
			v.WithContract++
		}
	}
	split := splitArch(pkgs, "arch", 0)
	for _, g := range split.groups {
		spec, dropped := archSpec(g.id, g.title, g.pkgs, finder)
		v.Specs = append(v.Specs, spec)
		v.DroppedFlows += dropped
	}
	if len(split.groups) > 1 {
		title := "Architecture overview"
		if name != "" {
			title += ": " + name
		}
		v.Overviews = append(overviewSpecs("ov__top", title, split.entries, 0), split.ovs...)
	}
	return v, nil
}

type archGroup struct {
	id, title string
	pkgs      []GoPackage
}

// archEntry is one namespace box of an overview: a top-level key, a packed
// shared diagram's key or a slice, and the diagram that holds its packages.
type archEntry struct {
	label string
	pkgs  int
	role  string
	to    string // id of the diagram or overview the box opens
}

// archSplit is the diagrams of an architecture and what an overview needs:
// one entry per top-level namespace, and the overviews of the namespaces that
// were split further.
type archSplit struct {
	groups  []archGroup
	entries []archEntry
	ovs     []DocSpec
}

func splitArch(pkgs []GoPackage, id string, depth int) archSplit {
	if len(pkgs) <= MaxSpecNodes {
		title := "Architecture"
		if id != "arch" {
			title = "Architecture: " + strings.TrimPrefix(id, "arch_")
		}
		return archSplit{groups: []archGroup{{id: id, title: title, pkgs: pkgs}}}
	}
	keyOf := func(dir string) string {
		parts := strings.Split(dir, "/")
		if dir == "." {
			return "root"
		}
		if depth < len(parts)-1 {
			return strings.Join(parts[:depth+1], "/")
		}
		return dir
	}
	groups := map[string][]GoPackage{}
	var keys []string
	for _, p := range pkgs {
		k := keyOf(p.Dir)
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], p)
	}
	sort.Strings(keys)
	if len(keys) == 1 {
		// cannot split by directory: cut into slices of MaxSpecNodes
		var out archSplit
		for i := 0; i*MaxSpecNodes < len(pkgs); i++ {
			lo, hi := i*MaxSpecNodes, min((i+1)*MaxSpecNodes, len(pkgs))
			n := strconv.Itoa(i + 1) // "10" after "9"; a rune would be ':' from the tenth slice
			name := spanName(pkgs[lo:hi])
			g := archGroup{id: id + "_part" + n, title: "Architecture: " + name, pkgs: pkgs[lo:hi]}
			out.groups = append(out.groups, g)
			out.entries = append(out.entries, archEntry{label: name, pkgs: hi - lo, role: archRole(pkgs[lo].Dir), to: g.id})
		}
		return out
	}
	// Pack whole top-level groups, in sorted order, into diagrams of at most
	// MaxSpecNodes; a group that is too big alone is split further.
	var out archSplit
	var bucket []GoPackage
	var names []string
	var pending []archEntry // the boxes of the bucket being filled
	flush := func() {
		if len(bucket) == 0 {
			return
		}
		bid := "arch_" + docNodeID(names[0])
		title := "Architecture: " + strings.Join(names, ", ")
		if len(names) > 3 {
			title = "Architecture: " + strings.Join(names[:3], ", ") + " and " + fmt.Sprint(len(names)-3) + " more"
		}
		out.groups = append(out.groups, archGroup{id: bid, title: title, pkgs: bucket})
		for _, e := range pending {
			e.to = bid
			out.entries = append(out.entries, e)
		}
		bucket, names, pending = nil, nil, nil
	}
	for _, k := range keys {
		g := groups[k]
		if len(g) > MaxSpecNodes {
			flush()
			sub := splitArch(g, "arch_"+docNodeID(k), depth+1)
			out.groups = append(out.groups, sub.groups...)
			ov := overviewSpecs("ov_"+docNodeID(k), "Architecture overview: "+k, sub.entries, 0)
			out.ovs = append(append(out.ovs, ov...), sub.ovs...)
			out.entries = append(out.entries, archEntry{label: k, pkgs: len(g), role: archRole(g[0].Dir), to: ov[0].ID})
			continue
		}
		if len(bucket)+len(g) > MaxSpecNodes {
			flush()
		}
		bucket = append(bucket, g...)
		names = append(names, k)
		pending = append(pending, archEntry{label: k, pkgs: len(g), role: archRole(g[0].Dir)})
	}
	flush()
	return out
}

// overviewSpecs draws entries as an overview of at most MaxSpecNodes boxes,
// each opening what it names. More entries are packed into overviews of that
// size, with an overview of those above them; the first spec is the top.
func overviewSpecs(id, title string, entries []archEntry, level int) []DocSpec {
	if len(entries) <= MaxSpecNodes {
		return []DocSpec{overviewSpec(id, title, entries)}
	}
	var chunks []DocSpec
	var above []archEntry
	for i := 0; i*MaxSpecNodes < len(entries); i++ {
		part := entries[i*MaxSpecNodes : min((i+1)*MaxSpecNodes, len(entries))]
		cid := fmt.Sprintf("%s_g%d_%d", id, level, i+1)
		ctitle := fmt.Sprintf("%s, %s to %s", title, part[0].label, part[len(part)-1].label)
		chunks = append(chunks, overviewSpec(cid, ctitle, part))
		n := 0
		for _, e := range part {
			n += e.pkgs
		}
		above = append(above, archEntry{label: part[0].label + " to " + part[len(part)-1].label, pkgs: n, role: part[0].role, to: cid})
	}
	return append(overviewSpecs(id, title, above, level+1), chunks...)
}

// packagesText is the second line of an overview box.
func packagesText(n int) string {
	if n == 1 {
		return "1 package"
	}
	return fmt.Sprintf("%d packages", n)
}

// spanName names a slice of packages by the directories it covers: the base
// names of its first and last package.
func spanName(pkgs []GoPackage) string {
	base := func(dir string) string {
		if dir == "." {
			return "root"
		}
		return path.Base(dir)
	}
	first, last := base(pkgs[0].Dir), base(pkgs[len(pkgs)-1].Dir)
	if first == last {
		return first
	}
	return first + " … " + last
}

// overviewSpec is one overview diagram: no flow, one box per entry with the
// number of packages it holds on a second line.
func overviewSpec(id, title string, entries []archEntry) DocSpec {
	spec := DocSpec{ID: id, Title: title}
	seen := map[string]int{}
	for _, e := range entries {
		nid := docNodeID(e.label)
		if seen[nid]++; seen[nid] > 1 {
			nid = fmt.Sprintf("%s_%d", nid, seen[nid])
		}
		spec.Nodes = append(spec.Nodes, DocNode{ID: nid, Label: e.label, Sub: packagesText(e.pkgs), Role: e.role, Opens: e.to})
	}
	return spec
}

// archSpec makes one diagram of pkgs and the flows over it.
func archSpec(id, title string, pkgs []GoPackage, finder string) (DocSpec, int) {
	spec := DocSpec{ID: id, Title: title}
	in := map[string]GoPackage{}
	inbound := map[string]bool{}
	for _, p := range pkgs {
		in[p.Dir] = p
	}
	// two directories that differ only by - _ . or case share docNodeID; the
	// later one in path order gets a numeric suffix, so the ids stay unique
	ids, takenIDs := map[string]string{}, map[string]bool{}
	for _, p := range pkgs {
		ids[p.Dir] = uniqueID(docNodeID(p.Dir), takenIDs)
	}
	for _, p := range pkgs {
		for _, t := range p.Imports {
			if _, ok := in[t]; ok {
				inbound[t] = true
			}
		}
		src := p.Dir
		if p.HasContract {
			src = p.Dir + "/" + contractFileName
			if p.Dir == "." {
				src = contractFileName
			}
		}
		label := p.Dir
		if p.Dir == "." {
			label = "(root)"
		}
		spec.Nodes = append(spec.Nodes, DocNode{ID: ids[p.Dir], Label: label, Role: archRole(p.Dir), Source: src})
	}
	var entries []string
	for _, p := range pkgs {
		if strings.HasPrefix(p.Dir, "cmd/") || isEntryDir(p.Dir) {
			entries = append(entries, p.Dir)
		}
	}
	if len(entries) == 0 {
		for _, p := range pkgs {
			if !inbound[p.Dir] {
				entries = append(entries, p.Dir)
			}
		}
	}
	if len(entries) == 0 {
		entries = []string{pkgs[0].Dir}
	}
	sort.Strings(entries)
	dropped := 0
	for _, e := range entries {
		chain, title, label := callChain(e, in), "Calls from "+e+" ("+finder+")", ""
		calls := len(chain) >= 2
		if !calls {
			chain, title, label = importChain(e, in), "Imports from "+e, "imports"
		}
		if len(chain) < 2 {
			continue
		}
		if len(spec.Flows) >= MaxSpecFlows {
			dropped++
			continue
		}
		f := DocFlow{ID: ids[e], Title: title}
		for i := 1; i < len(chain); i++ {
			l := label
			if calls {
				l = "calls " + in[chain[i-1]].Calls[chain[i]]
			}
			f.Steps = append(f.Steps, DocStep{From: ids[chain[i-1]], To: ids[chain[i]], Label: l})
		}
		spec.Flows = append(spec.Flows, f)
	}
	return spec, dropped
}

// importChain starts at dir and follows the first unvisited in-diagram import
// in sorted order until none is left.
func importChain(dir string, in map[string]GoPackage) []string {
	chain := []string{dir}
	seen := map[string]bool{dir: true}
	for cur := dir; ; {
		next := ""
		for _, t := range in[cur].Imports {
			if _, ok := in[t]; ok && !seen[t] {
				next = t
				break
			}
		}
		if next == "" {
			return chain
		}
		seen[next] = true
		chain = append(chain, next)
		cur = next
	}
}

// mermaidKeywords are the words a flowchart node id must not be.
var mermaidKeywords = map[string]bool{"end": true, "graph": true, "subgraph": true, "flowchart": true, "class": true, "classdef": true, "style": true, "click": true, "default": true, "linkstyle": true, "direction": true}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// MaxCallGraphEdges is how many edges `docs status --graph` draws.
const MaxCallGraphEdges = 60

// CallGraphMermaid draws the calls between the in-repo packages as Mermaid text
// for `docs status --graph`. An edge is a package that calls another
// (GoPackage.Calls). At most MaxCallGraphEdges edges are drawn, those into the
// packages with the most importers first, then by path; the lines after the
// block say how many edges were left out and how many packages call and are
// called by none. It writes nothing and its output depends only on pkgs.
func CallGraphMermaid(pkgs []GoPackage, finder string) string {
	if len(pkgs) == 0 {
		return "call graph: no packages\n"
	}
	in := map[string]bool{}
	for _, p := range pkgs {
		in[p.Dir] = true
	}
	importers := map[string]int{}
	for _, p := range pkgs {
		for _, t := range p.Imports {
			if in[t] && t != p.Dir {
				importers[t]++
			}
		}
	}
	type edge struct{ from, to string }
	var edges []edge
	linked := map[string]bool{}
	for _, p := range pkgs {
		for to := range p.Calls {
			if in[to] && to != p.Dir {
				edges = append(edges, edge{p.Dir, to})
				linked[p.Dir], linked[to] = true, true
			}
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		switch {
		case importers[a.to] != importers[b.to]:
			return importers[a.to] > importers[b.to]
		case a.from != b.from:
			return a.from < b.from
		}
		return a.to < b.to
	})
	total := len(edges)
	if len(edges) > MaxCallGraphEdges {
		edges = edges[:MaxCallGraphEdges]
	}
	// node ids come from docNodeID; two directories that normalise alike get a
	// number, in sorted order, so the same tree always gives the same ids
	var dirs []string
	shown := map[string]bool{}
	for _, e := range edges {
		shown[e.from], shown[e.to] = true, true
	}
	for d := range shown {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	ids, taken := map[string]string{}, map[string]bool{}
	for _, d := range dirs {
		id := docNodeID(d)
		if mermaidKeywords[id] { // reserved or special in a Mermaid flowchart
			id += "_"
		}
		base := id
		for n := 2; taken[id]; n++ {
			id = base + "_" + strconv.Itoa(n)
		}
		taken[id], ids[d] = true, id
	}
	var b strings.Builder
	// the header counts what is drawn; the line after the block counts the rest
	fmt.Fprintf(&b, "call graph (%s): %s between %s\n", finder, plural(len(edges), "edge", "edges"), plural(len(dirs), "package", "packages"))
	if len(edges) > 0 {
		b.WriteString("```mermaid\nflowchart LR\n")
		for _, d := range dirs {
			label := d
			if d == "." {
				label = "(root)"
			}
			fmt.Fprintf(&b, "  %s[\"%s\"]\n", ids[d], mermaidText(label))
		}
		for _, e := range edges {
			fmt.Fprintf(&b, "  %s --> %s\n", ids[e.from], ids[e.to])
		}
		b.WriteString("```\n")
	}
	if left := total - len(edges); left > 0 {
		fmt.Fprintf(&b, "%s left out\n", plural(left, "edge", "edges"))
	}
	if none := len(pkgs) - len(linked); none > 0 {
		fmt.Fprintf(&b, "%s without calls\n", plural(none, "package", "packages"))
	}
	return b.String()
}
