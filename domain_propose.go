package qrtx

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// DomainCandidate is a proposed domain with the evidence behind it.
type DomainCandidate struct {
	Domain
	Evidence []string
	// Issues counts the open issues whose title tags or labels name it.
	Issues int
}

var (
	domainTagRE     = regexp.MustCompile(`\[([^\[\]]+)\]`)
	domainNonSlugRE = regexp.MustCompile(`[^a-z0-9]+`)
	domainSkipDirs  = map[string]bool{"node_modules": true, "vendor": true, "sdd": true, "docs": true, "testdata": true, "dist": true, "build": true, "bin": true, "out": true, "target": true}
	domainCodeExts  = map[string]bool{".go": true, ".py": true, ".js": true, ".ts": true, ".tsx": true, ".jsx": true, ".java": true, ".kt": true, ".rs": true, ".rb": true, ".cs": true, ".swift": true, ".c": true, ".cc": true, ".cpp": true, ".h": true, ".php": true}
)

func domainSlug(s string) string {
	return strings.Trim(domainNonSlugRE.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// ProposeDomains builds candidate domains from the top-level code directories,
// the package contracts, and the bracketed tags and labels of open issues. It
// reads files and lists issues; it calls no model. The warning is non-empty
// when the issues could not be listed.
func ProposeDomains(repoRoot string) ([]DomainCandidate, string, error) {
	byID := map[string]*DomainCandidate{}
	get := func(label string) *DomainCandidate {
		id := domainSlug(label)
		if id == "" {
			return nil
		}
		c := byID[id]
		if c == nil {
			c = &DomainCandidate{Domain: Domain{ID: id, Title: strings.TrimSpace(label)}}
			byID[id] = c
		}
		return c
	}
	addPath := func(c *DomainCandidate, p string) {
		for _, have := range c.Paths {
			if have == p {
				return
			}
		}
		c.Paths = append(c.Paths, p)
	}
	addEvidence := func(c *DomainCandidate, e string) {
		for _, have := range c.Evidence {
			if have == e {
				return
			}
		}
		c.Evidence = append(c.Evidence, e)
	}

	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		return nil, "", err
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || domainSkipDirs[name] || !hasCode(filepath.Join(repoRoot, name)) {
			continue
		}
		if c := get(name); c != nil {
			addPath(c, name)
			addEvidence(c, "code directory "+name+"/")
		}
	}
	contracts, err := FindContractPackages(repoRoot)
	if err != nil {
		return nil, "", err
	}
	for _, pkg := range contracts {
		pkg = filepath.ToSlash(pkg)
		top, _, _ := strings.Cut(pkg, "/")
		if pkg == "." || domainSkipDirs[top] || strings.HasPrefix(top, ".") {
			continue
		}
		if c := get(top); c != nil {
			addPath(c, top)
			addEvidence(c, "contract "+pkg)
		}
	}

	warn := ""
	if t, w := proposeTracker(repoRoot); t != nil {
		issues, err := listWithoutPhases(t.IssueTracker, IssueFilter{Categories: []string{CategoryBacklog, CategoryUnstarted, CategoryStarted}})
		if err != nil {
			warn = "issues unavailable: " + err.Error()
		}
		counted := map[string]map[string]bool{}
		note := func(label string, is Issue, kind string) {
			c := get(label)
			if c == nil {
				return
			}
			word := strings.ToLower(strings.TrimSpace(label))
			dup := false
			for _, m := range c.Match {
				dup = dup || m == word
			}
			if !dup {
				c.Match = append(c.Match, word)
			}
			if counted[c.ID] == nil {
				counted[c.ID] = map[string]bool{}
			}
			counted[c.ID][is.ID] = true
			addEvidence(c, kind+" "+word)
		}
		for _, is := range issues {
			for _, m := range domainTagRE.FindAllStringSubmatch(is.Title, -1) {
				note(m[1], is, "title tag")
			}
			for _, l := range is.Labels {
				note(l, is, "label")
			}
		}
		for id, set := range counted {
			byID[id].Issues = len(set)
		}
	} else {
		warn = w
	}

	out := make([]DomainCandidate, 0, len(byID))
	for _, c := range byID {
		sort.Strings(c.Evidence)
		sort.Strings(c.Match)
		sort.Strings(c.Paths)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Issues != out[j].Issues {
			return out[i].Issues > out[j].Issues
		}
		return out[i].ID < out[j].ID
	})
	return out, warn, nil
}

func hasCode(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || found {
			return fs.SkipDir
		}
		if d.IsDir() {
			if n := d.Name(); p != dir && (strings.HasPrefix(n, ".") || domainSkipDirs[n]) {
				return fs.SkipDir
			}
			return nil
		}
		if domainCodeExts[strings.ToLower(filepath.Ext(p))] {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// WriteDomainCandidates prints the candidates with their evidence.
func WriteDomainCandidates(w io.Writer, cands []DomainCandidate) {
	if len(cands) == 0 {
		_, _ = fmt.Fprintln(w, "no domain candidates found")
		return
	}
	for _, c := range cands {
		_, _ = fmt.Fprintf(w, "%s (%d open issues)\n", c.ID, c.Issues)
		for _, e := range c.Evidence {
			_, _ = fmt.Fprintf(w, "  %s\n", e)
		}
	}
}

// WriteDomainsFile creates sdd/domains.yaml from the candidates. It never
// overwrites an existing file.
func WriteDomainsFile(repoRoot string, cands []DomainCandidate) error {
	p := filepath.Join(repoRoot, filepath.FromSlash(DomainsFile))
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("%s exists; edit it instead", DomainsFile)
	} else if !os.IsNotExist(err) {
		return err
	}
	doc := domainsDoc{}
	for _, c := range cands {
		doc.Domains = append(doc.Domains, c.Domain)
	}
	body, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	head := "# Proposed by `" + CLIName + " domain propose`. Edit: merge repeats, rename titles, add paths and match words.\n"
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(head + string(body))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}
