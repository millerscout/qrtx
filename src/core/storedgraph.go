package qrtx

import (
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// graphRelated switches StoredIndex.Related on. The rank_bench graph column
// decides it once (change file-symbol-graph, D7): it is true only when the
// verdict was "go". relatedGraph ignores it, so the bench and the tests can
// measure the graph either way.
var graphRelated = false

const (
	// graphHubMax is the most files that may define an identifier for it to
	// make an edge; a name defined in more files is a hub and links nothing.
	graphHubMax = 3
	// graphRankedSeeds is how many files seed the graph, by stored term score,
	// when no file defines a word of the query.
	graphRankedSeeds = 3
	// graphTwoHopSeeds is how many 1-hop neighbours seed the 2-hop expansion.
	graphTwoHopSeeds = 5
)

// A reference is an identifier a file uses, kept unresolved: its scope is ""
// (same package for Go, same language family otherwise), "*" (a selector on
// something that is not an import, so any package), or the import path of a
// qualified Go name. Resolution against the stored definitions happens when
// a lookup runs, so editing one file rewrites only that file's rows.
type refKey struct{ ident, scope string }

var (
	generatedHeaderRE = regexp.MustCompile(`Code generated .*DO NOT EDIT`)
	graphWordRE       = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)
	goVersionDirRE    = regexp.MustCompile(`^v[0-9]+$`)
	// Predeclared names are not worth a row: no repository defines them in
	// three files or fewer in a way the graph should follow.
	goPredeclared = map[string]bool{"string": true, "error": true, "bool": true, "byte": true, "rune": true, "int": true, "int64": true,
		"uint": true, "uint64": true, "float64": true, "any": true, "nil": true, "true": true, "false": true, "len": true, "cap": true,
		"append": true, "make": true, "new": true, "copy": true, "delete": true, "panic": true, "recover": true, "print": true,
		"println": true, "close": true, "iota": true, "min": true, "max": true, "clear": true}
)

// isGeneratedSource reports whether the file's head says it is generated.
func isGeneratedSource(src []byte) bool {
	head := src
	if len(head) > 2048 {
		head = head[:2048]
	}
	return generatedHeaderRE.Match(head)
}

// extractRefs returns the references of one file with the first line of each.
// Go files are parsed with go/parser, with no build and no type check; a file
// that does not parse, and every other language, falls back to the words of
// the file.
func extractRefs(rel string, src []byte) map[refKey]int {
	if langFamily(rel) == "go" {
		if refs, ok := goRefs(rel, src); ok {
			return refs
		}
		return wordRefs(src, "*")
	}
	return wordRefs(src, "")
}

func wordRefs(src []byte, scope string) map[refKey]int {
	out := map[refKey]int{}
	line := 1
	for _, text := range strings.Split(string(src), "\n") {
		for _, w := range graphWordRE.FindAllString(text, -1) {
			if len(w) < 3 {
				continue
			}
			k := refKey{w, scope}
			if _, seen := out[k]; !seen {
				out[k] = line
			}
		}
		line++
	}
	return out
}

func goRefs(rel string, src []byte) (map[refKey]int, bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, src, parser.SkipObjectResolution)
	if err != nil || f == nil {
		return nil, false
	}
	imports := map[string]string{} // local name -> import path
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := ""
		switch {
		case imp.Name != nil && (imp.Name.Name == "_" || imp.Name.Name == "."):
			continue
		case imp.Name != nil:
			name = imp.Name.Name
		default:
			parts := strings.Split(p, "/")
			name = parts[len(parts)-1]
			if goVersionDirRE.MatchString(name) && len(parts) > 1 {
				name = parts[len(parts)-2]
			}
		}
		imports[name] = p
	}
	skip := map[*ast.Ident]bool{f.Name: true}
	ast.Inspect(f, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.FuncDecl:
			skip[d.Name] = true
		case *ast.TypeSpec:
			skip[d.Name] = true
		case *ast.ValueSpec:
			for _, id := range d.Names {
				skip[id] = true
			}
		case *ast.Field:
			for _, id := range d.Names {
				skip[id] = true
			}
		}
		return true
	})
	out := map[refKey]int{}
	add := func(id *ast.Ident, scope string) {
		if id == nil || len(id.Name) < 3 || id.Name == "_" || goPredeclared[id.Name] {
			return
		}
		k := refKey{id.Name, scope}
		if _, seen := out[k]; !seen {
			out[k] = fset.Position(id.Pos()).Line
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if base, ok := x.X.(*ast.Ident); ok {
				if p, ok := imports[base.Name]; ok {
					add(x.Sel, p)
					skip[base] = true
					skip[x.Sel] = true
					return true
				}
			}
			add(x.Sel, "*")
			skip[x.Sel] = true
		case *ast.Ident:
			if !skip[x] {
				add(x, "")
			}
		}
		return true
	})
	return out, true
}

// ---- lookup ---------------------------------------------------------------

// relatedGraph returns the callers and callees of the files the query's words
// resolve to: one hop, or with hops of 2 the neighbours of the heaviest
// neighbours after every 1-hop hit. It ignores graphRelated.
func (ix *StoredIndex) relatedGraph(query string, limit, hops int) []CodeHit {
	if ix.Root == "" || limit <= 0 || strings.TrimSpace(query) == "" {
		return nil
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for attempt := 0; ; attempt++ {
		hits, err := ix.queryGraph(query, limit, hops)
		if err == nil {
			return hits
		}
		if attempt == 0 && ix.recover(err) {
			continue
		}
		ix.fail(err)
		return nil
	}
}

type graphNeighbour struct {
	path   string
	line   int
	weight float64
	best   float64 // weight of the single contribution the line comes from
}

func (ix *StoredIndex) queryGraph(query string, limit, hops int) ([]CodeHit, error) {
	db := ix.ready()
	if db == nil {
		return nil, errStoredUnavailable
	}
	g, err := ix.newGraphQuery(db)
	if err != nil {
		return nil, err
	}
	seeds, err := g.seeds(query)
	if err != nil || len(seeds) == 0 {
		return nil, err
	}
	seedSet := map[string]bool{}
	for _, s := range seeds {
		seedSet[s] = true
	}
	first, err := g.neighbours(seeds, seedSet)
	if err != nil {
		return nil, err
	}
	ordered := sortNeighbours(first)
	if hops >= 2 && len(ordered) > 0 {
		var next []string
		skip := map[string]bool{}
		for p := range seedSet {
			skip[p] = true
		}
		for i, n := range ordered {
			skip[n.path] = true
			if i < graphTwoHopSeeds {
				next = append(next, n.path)
			}
		}
		second, err := g.neighbours(next, skip)
		if err != nil {
			return nil, err
		}
		ordered = append(ordered, sortNeighbours(second)...)
	}
	var hits []CodeHit
	for _, n := range ordered {
		if len(hits) == limit {
			break
		}
		// A file deleted since the last refresh is dropped, not returned.
		if _, err := os.Lstat(filepath.Join(ix.Root, filepath.FromSlash(n.path))); err != nil {
			continue
		}
		hits = append(hits, CodeHit{Path: n.path, Line: n.line})
	}
	return hits, nil
}

// newGraphQuery loads the files a hit may be: ranked-eligible and not generated.
func (ix *StoredIndex) newGraphQuery(db *sql.DB) (*graphQuery, error) {
	g := &graphQuery{db: db, module: goModulePath(ix.Root), eligible: map[string]bool{}}
	rows, err := db.Query(`SELECT path FROM files WHERE rank_ok = 1 AND gen = 0`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return nil, err
		}
		g.eligible[p] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return g, nil
}

// Neighbours returns the callers and callees of the seed files, best first,
// skipping the seeds and the files in exclude. No file content is read.
func (ix *StoredIndex) Neighbours(_ string, seeds, exclude []string, limit int) []CodeHit {
	if ix.Root == "" || limit <= 0 || len(seeds) == 0 {
		return nil
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for attempt := 0; ; attempt++ {
		hits, err := ix.queryNeighbours(seeds, exclude, limit)
		if err == nil {
			return hits
		}
		if attempt == 0 && ix.recover(err) {
			continue
		}
		ix.fail(err)
		return nil
	}
}

func (ix *StoredIndex) queryNeighbours(seeds, exclude []string, limit int) ([]CodeHit, error) {
	db := ix.ready()
	if db == nil {
		return nil, errStoredUnavailable
	}
	g, err := ix.newGraphQuery(db)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	for _, p := range seeds {
		skip[p] = true
	}
	for _, p := range exclude {
		skip[p] = true
	}
	found, err := g.neighbours(seeds, skip)
	if err != nil {
		return nil, err
	}
	var hits []CodeHit
	for _, n := range sortNeighbours(found) {
		if len(hits) == limit {
			break
		}
		if _, err := os.Lstat(filepath.Join(ix.Root, filepath.FromSlash(n.path))); err != nil {
			continue
		}
		hits = append(hits, CodeHit{Path: n.path, Line: n.line})
	}
	return hits, nil
}

func sortNeighbours(m map[string]*graphNeighbour) []*graphNeighbour {
	out := make([]*graphNeighbour, 0, len(m))
	for _, n := range m {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].weight != out[j].weight {
			return out[i].weight > out[j].weight
		}
		return out[i].path < out[j].path
	})
	return out
}

type graphQuery struct {
	db       *sql.DB
	module   string
	eligible map[string]bool
}

// seeds are the files that define a word of the query; when none does, the
// files whose stored terms score highest for the words. No file is read.
func (g *graphQuery) seeds(query string) ([]string, error) {
	var idents []string
	seen := map[string]bool{}
	for _, w := range strings.Fields(query) {
		if identRE.MatchString(w) && !seen[w] {
			seen[w] = true
			idents = append(idents, w)
		}
	}
	var out []string
	if len(idents) > 0 {
		rows, err := g.db.Query(`SELECT DISTINCT d.path FROM defs d JOIN files f ON f.path = d.path WHERE f.gen = 0 AND d.ident IN (`+marks(len(idents))+`) ORDER BY d.path`, anyArgs(idents)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, p)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	terms := rankRequestTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	docs, err := rankedDocs(g.db, terms, graphRankedSeeds)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		if g.eligible[d.path] {
			out = append(out, d.path)
		}
	}
	return out, nil
}

type graphDef struct {
	path string
	line int
}

// definers returns, per identifier, the files that define it.
func (g *graphQuery) definers(idents []string) (map[string][]graphDef, error) {
	out := map[string][]graphDef{}
	for start := 0; start < len(idents); start += 200 {
		end := start + 200
		if end > len(idents) {
			end = len(idents)
		}
		chunk := idents[start:end]
		// A generated file is not a definer: it must not count towards the hub limit or the weight.
		rows, err := g.db.Query(`SELECT d.ident, d.path, d.line FROM defs d JOIN files f ON f.path = d.path WHERE f.gen = 0 AND d.ident IN (`+marks(len(chunk))+`) ORDER BY d.ident, d.path`, anyArgs(chunk)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var d graphDef
			if err := rows.Scan(&id, &d.path, &d.line); err != nil {
				rows.Close()
				return nil, err
			}
			out[id] = append(out[id], d)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// neighbours returns the callers and callees of the seeds, skipping the files
// in exclude.
func (g *graphQuery) neighbours(seeds []string, exclude map[string]bool) (map[string]*graphNeighbour, error) {
	out := map[string]*graphNeighbour{}
	add := func(p string, line int, w float64) {
		if exclude[p] || !g.eligible[p] {
			return
		}
		n := out[p]
		if n == nil {
			n = &graphNeighbour{path: p}
			out[p] = n
		}
		n.weight += w
		if w > n.best || (w == n.best && (n.line == 0 || line < n.line)) {
			n.best, n.line = w, line
		}
	}
	for _, s := range seeds {
		// Callers: files that reference what the seed defines.
		rows, err := g.db.Query(`SELECT ident FROM defs WHERE path = ? ORDER BY ident`, s)
		if err != nil {
			return nil, err
		}
		var defined []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			defined = append(defined, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		defs, err := g.definers(defined)
		if err != nil {
			return nil, err
		}
		for _, id := range defined {
			n := countFamily(defs[id], s)
			if n == 0 || n > graphHubMax {
				continue
			}
			refs, err := g.db.Query(`SELECT path, scope, line FROM refs WHERE ident = ? ORDER BY path`, id)
			if err != nil {
				return nil, err
			}
			for refs.Next() {
				var rp, scope string
				var line int
				if err := refs.Scan(&rp, &scope, &line); err != nil {
					refs.Close()
					return nil, err
				}
				if rp != s && g.reaches(rp, scope, s) {
					add(rp, line, 1/float64(n))
				}
			}
			err = refs.Err()
			refs.Close()
			if err != nil {
				return nil, err
			}
		}
		// Callees: files that define what the seed references.
		rrows, err := g.db.Query(`SELECT ident, scope FROM refs WHERE path = ? ORDER BY ident, scope`, s)
		if err != nil {
			return nil, err
		}
		type use struct{ ident, scope string }
		var uses []use
		var used []string
		last := ""
		for rrows.Next() {
			var u use
			if err := rrows.Scan(&u.ident, &u.scope); err != nil {
				rrows.Close()
				return nil, err
			}
			uses = append(uses, u)
			if u.ident != last {
				used = append(used, u.ident)
				last = u.ident
			}
		}
		err = rrows.Err()
		rrows.Close()
		if err != nil {
			return nil, err
		}
		defs, err = g.definers(used)
		if err != nil {
			return nil, err
		}
		for _, u := range uses {
			n := countFamily(defs[u.ident], s)
			if n == 0 || n > graphHubMax {
				continue
			}
			for _, d := range defs[u.ident] {
				if d.path != s && langFamily(d.path) == langFamily(s) && g.reaches(s, u.scope, d.path) {
					add(d.path, d.line, 1/float64(n))
				}
			}
		}
	}
	return out, nil
}

// countFamily counts the definers in the same language family as path.
func countFamily(defs []graphDef, rel string) int {
	n := 0
	fam := langFamily(rel)
	for _, d := range defs {
		if langFamily(d.path) == fam {
			n++
		}
	}
	return n
}

// reaches reports whether a reference with scope, made in the file from, can
// mean a definition in the file to.
func (g *graphQuery) reaches(from, scope, to string) bool {
	fam := langFamily(from)
	if fam == "" || fam != langFamily(to) {
		return false
	}
	if fam != "go" {
		return true
	}
	switch scope {
	case "*":
		return true
	case "":
		return path.Dir(from) == path.Dir(to)
	}
	dir := moduleDirOf(g.module, scope)
	return dir != "" && dir == path.Dir(to)
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func anyArgs(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

// Related returns the callers and callees of the files the query names. It
// answers only while graphRelated is on, which the bench verdict sets.
func (ix *StoredIndex) Related(_, query string, limit int) []CodeHit {
	if !graphRelated {
		return nil
	}
	return ix.relatedGraph(query, limit, 1)
}
