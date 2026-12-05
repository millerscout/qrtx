package qrtx

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Ranked text search: BM25 over one document per source file, made of its path
// and text. It runs in memory on each call and stores nothing.

const (
	rankK1 = 1.2
	rankB  = 0.75
	// A term held by more than half the files counts toward the two-term floor
	// only when there are fewer candidates than this.
	rankCommonMinFiles = 10
)

// Over either limit ranked search returns nothing. Tests lower them.
var (
	rankMaxFiles       = 5000
	rankMaxBytes int64 = 50 << 20
)

var (
	rankURLRE  = regexp.MustCompile("(?i:https?)://(?:[^\\s\\p{Z}<>\"`\\]]|\\]+[^\\s\\p{Z}<>\"`(\\]])*")
	rankWordRE = regexp.MustCompile(`[A-Za-z0-9]+`)
	rankCaseRE = regexp.MustCompile(`([a-z])([A-Z])`)
)

var rankStopWords = wordSet(`a all also an and any are as asked at be been before but by can did do does each for from had has have how if in into is it its more most new no not of on only or other our own per should so some such than that the their them then there these they this those to too use user was we were what when where which while who why will with would you your after`)

func wordSet(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// rankTerms splits text into search terms, in order, repeats included.
func rankTerms(text string) []string {
	var out []string
	for _, run := range rankWordRE.FindAllString(text, -1) {
		for _, word := range strings.Fields(rankCaseRE.ReplaceAllString(run, "$1 $2")) {
			word = strings.ToLower(word)
			if rankStopWords[word] {
				continue
			}
			if len(word) > 3 {
				word = strings.TrimSuffix(word, "s")
			}
			if len(word) >= 3 {
				out = append(out, word)
			}
		}
	}
	return out
}

// rankRequestTerms are the distinct terms of a request. A URL gives none.
func rankRequestTerms(request string) []string {
	var out []string
	seen := map[string]bool{}
	for _, term := range rankTerms(rankURLRE.ReplaceAllString(request, " ")) {
		if !seen[term] {
			seen[term] = true
			out = append(out, term)
		}
	}
	return out
}

type rankCandidate struct {
	path string // slash path under the root
	size int64
}

// rankCandidates lists the source files ranked search reads: regular files with
// a source extension and a modest size that are not skipped, generated or tests.
func rankCandidates(root string) []rankCandidate {
	var out []rankCandidate
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && (touchSkip[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !touchExts[filepath.Ext(p)] || generatedBundleRE.MatchString(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > touchMaxFileSize {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !isTestSource(rel) {
			out = append(out, rankCandidate{path: rel, size: info.Size()})
		}
		return nil
	})
	return out
}

type rankDoc struct {
	path   string
	length int            // terms in the path and text
	freq   map[string]int // request terms only
	line   int            // first line holding the most distinct request terms
	score  float64
}

func readRankDoc(root, path string, wanted map[string]bool) (rankDoc, bool) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return rankDoc{}, false
	}
	doc := rankDoc{path: path, freq: map[string]int{}, line: 1}
	add := func(text string) (distinct int) {
		seen := map[string]bool{}
		for _, term := range rankTerms(text) {
			doc.length++
			if !wanted[term] {
				continue
			}
			doc.freq[term]++
			if !seen[term] {
				seen[term] = true
				distinct++
			}
		}
		return distinct
	}
	add(path)
	best := 0
	for i, line := range strings.Split(string(b), "\n") {
		if n := add(line); n > best {
			best, doc.line = n, i+1
		}
	}
	return doc, true
}

// rankText returns up to limit files under root that best match the request,
// each with its most relevant line. Source is left for the caller to set.
func rankText(root, request string, limit int) []CodeHit {
	terms := rankRequestTerms(request)
	if root == "" || limit <= 0 || len(terms) < 2 {
		return nil
	}
	candidates := rankCandidates(root)
	var size int64
	for _, c := range candidates {
		size += c.size
	}
	if len(candidates) > rankMaxFiles || size > rankMaxBytes {
		return nil
	}
	wanted := map[string]bool{}
	for _, term := range terms {
		wanted[term] = true
	}
	var docs []rankDoc
	holders := map[string]int{}
	total := 0
	for _, c := range candidates {
		doc, ok := readRankDoc(root, c.path, wanted)
		if !ok {
			continue
		}
		docs = append(docs, doc)
		total += doc.length
		for term := range doc.freq {
			holders[term]++
		}
	}
	var hits []CodeHit
	for _, doc := range rankSelect(terms, docs, holders, total, limit) {
		hits = append(hits, CodeHit{Path: doc.path, Line: doc.line})
	}
	return hits
}

// rankSelect scores docs with BM25 and returns the best limit matches, best
// first. holders counts the docs holding each request term and total is the
// summed length of all docs. The stored index calls it with the same inputs
// rankText builds, so both rank alike.
func rankSelect(terms []string, docs []rankDoc, holders map[string]int, total, limit int) []rankDoc {
	if total == 0 {
		return nil
	}
	n := len(docs)
	average := float64(total) / float64(n)
	var matches []rankDoc
	for _, doc := range docs {
		counting := 0
		for _, term := range terms {
			tf := float64(doc.freq[term])
			if tf == 0 {
				continue
			}
			df := holders[term]
			if n < rankCommonMinFiles || 2*df <= n {
				counting++
			}
			idf := math.Log(1 + (float64(n-df)+0.5)/(float64(df)+0.5))
			doc.score += idf * tf * (rankK1 + 1) / (tf + rankK1*(1-rankB+rankB*float64(doc.length)/average))
		}
		if counting >= 2 {
			matches = append(matches, doc)
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].path < matches[j].path
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}
