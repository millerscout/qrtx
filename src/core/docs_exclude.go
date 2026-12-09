package qrtx

import (
	"regexp"
	"strings"
)

// docsSkipNames are directory names no architecture scan enters, at any depth:
// third-party code that a repository checks in.
var docsSkipNames = map[string]bool{
	"vendor": true, "node_modules": true, "testdata": true,
	"third_party": true, "bower_components": true,
}

// excludeMatcher decides whether a repository-relative path is left out by the
// `docs.exclude` globs of .sdd.yaml. `*` matches within one path segment, `**`
// matches across segments, `?` one character. A glob that matches a directory
// leaves out everything below it.
type excludeMatcher struct{ res []*regexp.Regexp }

func newExcludeMatcher(globs []string) excludeMatcher {
	var m excludeMatcher
	for _, g := range globs {
		g = strings.Trim(strings.TrimSpace(strings.ReplaceAll(g, `\`, "/")), "/")
		if g == "" {
			continue
		}
		var b strings.Builder
		b.WriteString("^")
		for i := 0; i < len(g); i++ {
			switch c := g[i]; {
			case c == '*' && i+1 < len(g) && g[i+1] == '*':
				i++
				if i+1 < len(g) && g[i+1] == '/' {
					i++
					b.WriteString(`(?:.*/)?`)
				} else {
					b.WriteString(`.*`)
				}
			case c == '*':
				b.WriteString(`[^/]*`)
			case c == '?':
				b.WriteString(`[^/]`)
			default:
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		b.WriteString("$")
		if re, err := regexp.Compile(b.String()); err == nil {
			m.res = append(m.res, re)
		}
	}
	return m
}

// match reports whether rel, or one of its parent directories, matches a glob.
func (m excludeMatcher) match(rel string) bool {
	if len(m.res) == 0 || rel == "" || rel == "." {
		return false
	}
	for p := rel; p != "" && p != "."; {
		for _, re := range m.res {
			if re.MatchString(p) {
				return true
			}
		}
		i := strings.LastIndex(p, "/")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return false
}

// docsExcludeFor reads docs.exclude from .sdd.yaml; a missing or unreadable
// file leaves nothing excluded.
func docsExcludeFor(repoRoot string) excludeMatcher {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return excludeMatcher{}
	}
	return newExcludeMatcher(cfg.Docs.Exclude)
}
