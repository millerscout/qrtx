package qrtx

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// DomainsFile is the committed list of the project's domains, repository-relative.
const DomainsFile = "sdd/domains.yaml"

// Domain is one area of the project: an id slug, a title, the paths it covers
// and the words that mark an issue as belonging to it.
type Domain struct {
	ID    string   `yaml:"id"`
	Title string   `yaml:"title"`
	Paths []string `yaml:"paths,omitempty"`
	Match []string `yaml:"match,omitempty"`
}

type domainsDoc struct {
	Domains []Domain `yaml:"domains"`
}

// LoadDomains reads sdd/domains.yaml. A project without the file has no
// domains and no error. A repeated id, a bad slug or an unknown key fails
// naming the line.
func LoadDomains(repoRoot string) ([]Domain, error) {
	d, _, err := loadDomainsFile(repoRoot)
	return d, err
}

// loadDomainsFile is LoadDomains that also says whether the file exists.
func loadDomainsFile(repoRoot string) ([]Domain, bool, error) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(DomainsFile)))
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	d, err := parseDomains(raw)
	return d, true, err
}

func domainErr(line int, format string, a ...any) error {
	return fmt.Errorf("%s:%d: %s", DomainsFile, line, fmt.Sprintf(format, a...))
}

func parseDomains(raw []byte) ([]Domain, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: invalid yaml: %w", DomainsFile, err)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, domainErr(top.Line, "want a mapping with a domains list")
	}
	var list *yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i]
		if k.Value != "domains" {
			return nil, domainErr(k.Line, "unknown key %q", k.Value)
		}
		list = top.Content[i+1]
	}
	if list == nil || (list.Kind == yaml.ScalarNode && list.Tag == "!!null") {
		return nil, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, domainErr(list.Line, "domains must be a list")
	}
	var out []Domain
	seen := map[string]int{}
	for _, item := range list.Content {
		if item.Kind != yaml.MappingNode {
			return nil, domainErr(item.Line, "each domain must be a mapping")
		}
		keyLine := map[string]int{}
		for i := 0; i+1 < len(item.Content); i += 2 {
			switch k := item.Content[i]; k.Value {
			case "id", "title", "paths", "match":
				keyLine[k.Value] = k.Line
			default:
				return nil, domainErr(k.Line, "unknown key %q", k.Value)
			}
		}
		at := func(key string) int {
			if l, ok := keyLine[key]; ok {
				return l
			}
			return item.Line
		}
		var d Domain
		if err := item.Decode(&d); err != nil {
			return nil, domainErr(item.Line, "%v", err)
		}
		d.ID = strings.TrimSpace(d.ID)
		if !ValidChangeSlug(d.ID) {
			return nil, domainErr(at("id"), "bad domain id %q: use lowercase kebab-case", d.ID)
		}
		if first, dup := seen[d.ID]; dup {
			return nil, domainErr(at("id"), "repeated domain id %q (first at line %d)", d.ID, first)
		}
		seen[d.ID] = item.Line
		if strings.TrimSpace(d.Title) == "" {
			return nil, domainErr(at("title"), "domain %q has no title", d.ID)
		}
		for i, p := range d.Paths {
			p = strings.Trim(filepath.ToSlash(strings.TrimSpace(p)), "/")
			if p == "" || p == "." {
				return nil, domainErr(at("paths"), "domain %q has an empty path", d.ID)
			}
			d.Paths[i] = path.Clean(p)
		}
		out = append(out, d)
	}
	return out, nil
}

// covers reports whether file is one of the domain's paths or under one.
func (d Domain) covers(file string) bool {
	for _, p := range d.Paths {
		if inDomain(p, file) {
			return true
		}
	}
	return false
}

// changeDomainID is the change's domain: the manifest's field, else the single
// domain whose paths cover the files the request or Observed names, else "".
func changeDomainID(domains []Domain, man *ChangeManifest, text string) string {
	if id := strings.TrimSpace(man.Domain); id != "" {
		return id
	}
	var hit string
	for _, section := range []string{"User request", "Observed"} {
		for _, tok := range codeTokens(sectionMarkdown(text, section)) {
			if !namesPath(tok) {
				continue
			}
			file := strings.TrimPrefix(tok, "./")
			for _, d := range domains {
				if !d.covers(file) {
					continue
				}
				if hit != "" && hit != d.ID {
					return ""
				}
				hit = d.ID
			}
		}
	}
	return hit
}

// CheckDomains fails, naming the line, when sdd/domains.yaml exists and is
// malformed. A project without the file passes.
func CheckDomains(repoRoot string) error {
	_, err := LoadDomains(repoRoot)
	return err
}

// DomainWarning names a change's domain id when sdd/domains.yaml does not list
// it. A malformed file is CheckDomains' business, not a warning. It is empty when the project has no domains file, the change has no
// domain field, or the id is listed.
func DomainWarning(repoRoot, slug string) string {
	man, err := ParseChangeFile(repoRoot, slug)
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(man.Domain)
	if id == "" {
		return ""
	}
	domains, present, err := loadDomainsFile(repoRoot)
	if err != nil || !present {
		return ""
	}
	for _, d := range domains {
		if d.ID == id {
			return ""
		}
	}
	return fmt.Sprintf("%s: domain %q is not in %s", slug, id, DomainsFile)
}
