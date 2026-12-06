package qrtx

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	// sourceGraph is the CodeHit.Source for CodeIndex.Related hits.
	sourceGraph = "graph"
	// sourceText marks a ranked guess from RankedIndex.
	sourceText = "text"
)

// CodeHit is one propose-context code lookup row.
type CodeHit struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Source string `json:"source"`
}

var tokenRE = regexp.MustCompile(`[A-Za-z0-9_./-]+`)

// urlRE matches a URL with a scheme. It stops at whitespace, <, >, a double
// quote, a backtick or a markdown "](" boundary.
var urlRE = regexp.MustCompile("[A-Za-z][A-Za-z0-9+.-]*://(?:[^\\s\\p{Z}<>\"`\\]]|\\]+[^\\s\\p{Z}<>\"`(\\]])*")

var letterWordRE = regexp.MustCompile(`[A-Za-z]{4,}`)

var confirmWordRE = regexp.MustCompile(`\bconfirm\b`)

// AcceptanceEcho reports a bullet whose every word of four or more letters is already in the request.
// A bullet with no such word is an echo.
func AcceptanceEcho(bullet, request string) bool {
	have := map[string]bool{}
	for _, word := range letterWordRE.FindAllString(strings.ToLower(request), -1) {
		have[word] = true
	}
	words := letterWordRE.FindAllString(strings.ToLower(bullet), -1)
	for _, word := range words {
		if !have[word] {
			return false
		}
	}
	return true
}

// manualRequestEcho reports a manual checkbox that only repeats the request.
// The manual: marker and the word confirm are ignored.
func manualRequestEcho(line, request string) bool {
	lower := strings.ToLower(line)
	idx := strings.Index(lower, "manual:")
	if idx < 0 {
		return false
	}
	rest := confirmWordRE.ReplaceAllString(lower[idx+len("manual:"):], " ")
	return AcceptanceEcho(rest, request)
}

// OutcomeBullets returns acceptance bullets that add a word the request did not use.
func OutcomeBullets(request, acceptance string) []string {
	var out []string
	for _, line := range strings.Split(acceptance, "\n") {
		trim := strings.TrimSpace(line)
		if !strings.HasPrefix(trim, "- ") || strings.Contains(trim, "(TBD") {
			continue
		}
		body := strings.TrimSpace(strings.TrimPrefix(trim, "- "))
		if AcceptanceEcho(body, request) {
			continue
		}
		out = append(out, body)
	}
	return out
}

// OnlyEchoAcceptance reports acceptance that has bullets and every one repeats the request.
func OnlyEchoAcceptance(request, acceptance string) bool {
	echo := 0
	for _, line := range strings.Split(acceptance, "\n") {
		trim := strings.TrimSpace(line)
		if !strings.HasPrefix(trim, "- ") || strings.Contains(trim, "(TBD") {
			continue
		}
		body := strings.TrimSpace(strings.TrimPrefix(trim, "- "))
		if !AcceptanceEcho(body, request) {
			return false
		}
		echo++
	}
	return echo > 0
}

// GraphHitCount counts Kùzu hits for a request that names a path or an identifier.
// A product request with neither stays at zero and does not query the graph.
func GraphHitCount(project, request string) int {
	if !hasPath(request) && !hasIdentifier(request) {
		return 0
	}
	n := 0
	for _, h := range queryRelatedHits(project, withoutURLs(request), 3) {
		if h.Source == sourceGraph && h.Path != "" {
			n++
		}
	}
	return n
}

// queryRelatedHits, querySymbolHits and queryEmbeddingHits are the code
// lookups. Tests replace them.
var (
	queryRelatedHits   = indexRelatedHits
	querySymbolHits    = indexSymbolHits
	queryEmbeddingHits = indexEmbeddingHits
	queryRankedHits    = indexRankedHits
)

// indexRankedHits is the ranked text lookup, when the index has one.
func indexRankedHits(project, request string, limit int) []CodeHit {
	ranked, ok := codeIndex.(RankedIndex)
	if !ok {
		return nil
	}
	return withSource(ranked.Ranked(project, request, limit), sourceText)
}

// indexRelatedHits is the graph lookup.
func indexRelatedHits(project, query string, limit int) []CodeHit {
	if strings.TrimSpace(query) == "" || limit <= 0 || codeIndex == nil {
		return nil
	}
	return withSource(codeIndex.Related(project, query, limit), sourceGraph)
}

// indexSymbolHits is the exact-name lookup.
func indexSymbolHits(project, name string, limit int) []CodeHit {
	if codeIndex == nil {
		return nil
	}
	return withSource(codeIndex.Symbols(project, name, limit), "symbol")
}

// indexEmbeddingHits is the embedding lookup. An empty table returns no rows and does not fail.
func indexEmbeddingHits(project, query string, limit int) []CodeHit {
	if codeIndex == nil {
		return nil
	}
	return withSource(codeIndex.Semantic(project, query, limit), "embedding")
}

// ProposeBand classifies a request as simple, context, or goldfish.
func ProposeBand(request string, bullets int, overlap bool) string {
	return proposeBand(request, bullets, overlap)
}

// AcceptanceBulletCount counts request lines that are already acceptance checks.
func AcceptanceBulletCount(section string) int {
	return acceptanceBulletCount(section)
}

// FirstRequestPath returns the first path token in the request.
func FirstRequestPath(request string) string {
	for _, tok := range codeTokens(request) {
		if namesPath(tok) {
			return tok
		}
	}
	return ""
}

func proposeBand(request string, bullets int, overlap bool) string {
	pts := 0
	if !hasPath(request) && !hasIdentifier(request) {
		pts++
	}
	if bullets >= 2 {
		pts++
	}
	if overlap {
		pts++
	}
	switch {
	case pts >= 2:
		return "goldfish"
	case pts == 1:
		return "context"
	default:
		return "simple"
	}
}

func acceptanceBulletCount(section string) int {
	n := 0
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "- ") {
			n++
		}
	}
	return n
}

// groundedAcceptanceBullets counts an acceptance line only when its words are
// already in the user request. A TBD placeholder and a bullet the model invented
// do not add a point.
func groundedAcceptanceBullets(request, acceptance string) int {
	req := strings.ToLower(request)
	n := 0
	for _, line := range strings.Split(acceptance, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		body := strings.TrimSpace(strings.TrimPrefix(line, "- "))
		if strings.Contains(body, "TBD") || !bulletWordsInRequest(req, body) {
			continue
		}
		n++
	}
	return n
}

func bulletWordsInRequest(request, body string) bool {
	words := contentWords(body)
	if len(words) == 0 {
		return false
	}
	for _, word := range words {
		if !strings.Contains(request, word) {
			return false
		}
	}
	return true
}

func contentWords(text string) []string {
	var out []string
	for _, word := range requestTokens(strings.ToLower(text)) {
		if len(word) < 4 || stopWord[word] {
			continue
		}
		out = append(out, word)
	}
	return out
}

var stopWord = map[string]bool{
	"this": true, "that": true, "with": true, "from": true, "have": true,
	"will": true, "they": true, "them": true, "your": true, "into": true,
	"over": true, "only": true, "when": true, "does": true, "game": true,
}

func requestTokens(s string) []string {
	return tokenRE.FindAllString(s, -1)
}

func withoutURLs(s string) string {
	return urlRE.ReplaceAllString(s, " ")
}

// codeTokens are the request tokens that can name code, without the dots that
// end a sentence. A URL names none.
func codeTokens(s string) []string {
	var out []string
	for _, tok := range requestTokens(withoutURLs(s)) {
		if tok = strings.TrimRight(tok, "."); tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

func isPathToken(tok string) bool {
	if strings.Contains(tok, "/") {
		return true
	}
	lower := strings.ToLower(tok)
	return strings.HasSuffix(lower, ".go") || strings.HasSuffix(lower, ".py") || strings.HasSuffix(lower, ".md")
}

func isDottedName(tok string) bool {
	i := strings.Index(tok, ".")
	if i <= 0 || i >= len(tok)-1 {
		return false
	}
	return unicode.IsLetter(rune(tok[0])) && unicode.IsLetter(rune(tok[i+1]))
}

// sourceRoots start a repository directory written without an extension.
var sourceRoots = map[string]bool{"cmd": true, "internal": true, "pkg": true, "src": true, "lib": true, "sdd": true, "scripts": true, "skills": true, "testdata": true}

// fileNameRE is a last path segment with an extension, as in 404.html.
var fileNameRE = regexp.MustCompile(`[^.]\.[A-Za-z][A-Za-z0-9]+$`)

// namesPath reports a request token that names a file or directory. A slash
// alone, as in and/or, names neither.
func namesPath(tok string) bool {
	if !isPathToken(tok) {
		return false
	}
	if !strings.Contains(tok, "/") {
		return true
	}
	if !strings.ContainsFunc(tok, isLetterOrDigit) {
		return false
	}
	if strings.HasPrefix(tok, "./") || strings.HasPrefix(tok, "../") || strings.HasSuffix(tok, "/") {
		return true
	}
	if strings.HasPrefix(tok, "/") && strings.Count(tok, "/") > 1 {
		return true
	}
	segments := strings.Split(tok, "/")
	if sourceRoots[segments[0]] || fileNameRE.MatchString(segments[len(segments)-1]) {
		return true
	}
	for _, seg := range segments {
		seg = strings.TrimPrefix(seg, ".")
		if strings.Contains(seg, "_") || isDottedName(seg) && !isAbbreviation(seg) {
			return true
		}
	}
	// A hidden directory, as in .github/workflows.
	return len(segments[0]) > 1 && segments[0][0] == '.' && segments[0] != ".."
}

func isLetterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isAbbreviation reports single letters joined by dots, as in e.g or i.e.
func isAbbreviation(tok string) bool {
	for _, part := range strings.Split(strings.Trim(tok, "."), ".") {
		if len(part) != 1 {
			return false
		}
	}
	return strings.Contains(tok, ".")
}

func hasPath(request string) bool {
	for _, tok := range codeTokens(request) {
		if namesPath(tok) {
			return true
		}
	}
	return false
}

func hasIdentifier(request string) bool {
	for _, tok := range codeTokens(request) {
		if queryCodeToken(tok) && !namesPath(tok) {
			return true
		}
	}
	return false
}

// queryCodeToken is a name worth searching: a path, a snake_case or dotted
// name, or a word mixed in case. A single leading capital, as in Score or
// Goldfish, and an all-caps word, as in SDD or URLs, stay sentence words.
func queryCodeToken(tok string) bool {
	if namesPath(tok) {
		return true
	}
	tok = strings.Trim(tok, ".-")
	if strings.Contains(tok, "/") {
		return false
	}
	if strings.Contains(tok, "_") || isDottedName(tok) && !isAbbreviation(tok) {
		return true
	}
	for _, part := range strings.Split(tok, "-") {
		if mixedCase(part) {
			return true
		}
	}
	return false
}

// mixedCase reports a lower-case letter and a later capital, as in bufferPool
// or BoardState. The plural of an all-caps word is not one.
func mixedCase(word string) bool {
	if pluralCapsRE.MatchString(word) {
		return false
	}
	hasLower, internal := false, false
	for i, r := range word {
		if unicode.IsLower(r) {
			hasLower = true
		}
		if unicode.IsUpper(r) && i > 0 {
			internal = true
		}
	}
	return internal && hasLower
}

var pluralCapsRE = regexp.MustCompile(`^[A-Z0-9]{2,}s$`)

func queryTokens(request string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tok := range codeTokens(request) {
		if !queryCodeToken(tok) || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

func firstPath(request string) string {
	for _, tok := range codeTokens(request) {
		if namesPath(tok) {
			return strings.TrimPrefix(tok, "./")
		}
	}
	return ""
}

// hitPath reads a code hit, which is already a file path and not prose.
func hitPath(hit string) string {
	for _, tok := range codeTokens(hit) {
		if isPathToken(tok) {
			return strings.TrimPrefix(tok, "./")
		}
	}
	return ""
}

func proposeDomain(request string, hitPaths []string, observed string) string {
	p := firstPath(request)
	if p == "" {
		p = firstPath(observed)
	}
	if p == "" {
		for _, h := range hitPaths {
			if path := hitPath(h); path != "" {
				p = path
				break
			}
		}
	}
	if p == "" {
		return "(none)"
	}
	dir := filepath.ToSlash(filepath.Dir(p))
	if dir == "." || dir == "" {
		return "(none)"
	}
	return dir
}

func inDomain(domain, file string) bool {
	domain = filepath.ToSlash(strings.TrimSpace(domain))
	file = filepath.ToSlash(strings.TrimSpace(file))
	if domain == "" || domain == "(none)" || file == "" {
		return false
	}
	return file == domain || strings.HasPrefix(file, domain+"/")
}

// collectCodeHits returns up to 3 hits. The exact lookups need a code token and
// a band other than simple. Ranked text hits fill the slots they leave empty.
func collectCodeHits(band, project, request string) []CodeHit {
	var hits []CodeHit
	seen := map[string]bool{}
	add := func(rows []CodeHit) {
		for _, h := range rows {
			if len(hits) >= 3 || h.Path == "" || seen[h.Path] {
				continue
			}
			seen[h.Path] = true
			hits = append(hits, h)
		}
	}
	var tokens []string
	if band != "simple" {
		tokens = queryTokens(request)
	}
	if len(tokens) > 0 {
		for _, tok := range tokens {
			if isPathToken(tok) || len(hits) >= 3 {
				continue
			}
			add(querySymbolHits(project, tok, 3-len(hits)))
		}
		q := strings.Join(tokens, " ")
		if len(hits) < 3 {
			add(queryRelatedHits(project, q, 3-len(hits)))
		}
		// With embedMode on, the lookup runs once, from the ranked step below.
		if len(hits) < 3 && embedMode == "off" {
			add(queryEmbeddingHits(project, q, 3-len(hits)))
		}
	}
	// All 3 are asked for, so a file already listed does not leave a slot empty.
	if len(hits) < 3 {
		if embedMode == "fuse" {
			add(fuseHits(queryRankedHits(project, request, fuseAsk), queryEmbeddingHits(project, request, fuseAsk)))
		} else {
			add(queryRankedHits(project, request, 3))
		}
	}
	hits = withEmbedding(project, request, hits)
	return withNeighbours(project, hits)
}

// embedMode says how embedding hits join the list: "off", "replace" (fill the
// empty slots, else replace the third hit) or "fuse" (rank fusion with the
// ranked hits). The bench verdict of local-embeddings sets it.
var embedMode = "off"

// fuseAsk is how many hits each list gives the fusion.
const fuseAsk = 10

// fuseHits merges two best-first lists by reciprocal-rank fusion (k = 60). A
// hit in both outranks one in one; ties keep the first list's order. With an
// empty second list the first comes back as it was.
func fuseHits(a, b []CodeHit) []CodeHit {
	type entry struct {
		hit   CodeHit
		score float64
		order int
	}
	by := map[string]*entry{}
	var all []*entry
	for _, list := range [][]CodeHit{a, b} {
		rank := 0
		for _, h := range list {
			if h.Path == "" {
				continue
			}
			rank++
			e := by[h.Path]
			if e == nil {
				e = &entry{hit: h, order: len(all)}
				by[h.Path] = e
				all = append(all, e)
			}
			e.score += 1 / float64(60+rank)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	out := make([]CodeHit, len(all))
	for i, e := range all {
		out[i] = e.hit
	}
	return out
}

// withEmbedding applies embedMode "replace" to the list the ranked step ended
// with: it fills empty slots with embedding hits, and when the list is full it
// puts the best embedding hit that is not listed in place of the third.
func withEmbedding(project, request string, hits []CodeHit) []CodeHit {
	if embedMode != "replace" || strings.TrimSpace(request) == "" {
		return hits
	}
	listed := map[string]bool{}
	for _, h := range hits {
		listed[h.Path] = true
	}
	var fresh []CodeHit
	for _, h := range queryEmbeddingHits(project, request, 6) {
		if h.Path != "" && !listed[h.Path] {
			listed[h.Path] = true
			fresh = append(fresh, h)
		}
	}
	switch {
	case len(hits) < 3:
		for _, h := range fresh {
			if len(hits) == 3 {
				break
			}
			hits = append(hits, h)
		}
	case len(hits) == 3 && len(fresh) > 0:
		hits[2] = fresh[0]
	}
	return hits
}

// graphSlots says how graph neighbours of the listed hits take slots: "off",
// "fill" (only empty slots) or "replace" (the third hit). The bench verdict of
// graph-reachable-from-propose sets it.
var graphSlots = "off"

// withNeighbours applies graphSlots to the list the ranked step ended with.
func withNeighbours(project string, hits []CodeHit) []CodeHit {
	if graphSlots == "off" || len(hits) == 0 || codeIndex == nil {
		return hits
	}
	ni, ok := codeIndex.(NeighbourIndex)
	if !ok {
		return hits
	}
	paths := make([]string, len(hits))
	for i, h := range hits {
		paths[i] = h.Path
	}
	switch {
	case graphSlots == "fill" && len(hits) < 3:
		hits = append(hits, withSource(ni.Neighbours(project, paths, paths, 3-len(hits)), sourceGraph)...)
	case graphSlots == "replace" && len(hits) == 3:
		if n := withSource(ni.Neighbours(project, paths[:2], paths, 1), sourceGraph); len(n) == 1 {
			hits[2] = n[0]
		}
	}
	return hits
}
