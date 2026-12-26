package qrtx

// What `tracker setup` and the wizard need from the trackers.yaml rules and the
// places resolved from them.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// TrackerRuleInfo is one rule of trackers.yaml.
type TrackerRuleInfo struct {
	Match, Backend string
	URL, Workspace string
	Project        string // a fixed place; "" when each repository gets its own
	Mirror         string
	File           string
	Config         map[string]any
	Timeout        int
	// Matches marks the first rule the repository's origin matches, and
	// InForce that rule when nothing in the repository overrides it.
	Matches, InForce bool
}

// NeedsPlace reports whether each repository gets a project of its own.
func (r TrackerRuleInfo) NeedsPlace() bool { return r.Workspace != "" && r.Project == "" }

func (r *trackerRule) info() TrackerRuleInfo {
	b := r.block()
	return TrackerRuleInfo{Match: r.Match, Backend: r.Backend, URL: normalizeTrackerURL(configString(r.Config, "url")),
		Workspace: configString(r.Config, "workspace"), Project: configString(r.Config, "project"),
		Mirror: r.Mirror, File: r.file, Config: b.Config, Timeout: r.Timeout}
}

// OriginRepo is the repository's origin remote as host/owner/name.
func OriginRepo(root string) (string, bool) { return originRepo(root) }

// TrackerRules lists the rules of trackers.yaml in file order. With a host
// tracker there are none.
func TrackerRules(root string) ([]TrackerRuleInfo, error) {
	if hostTracker != nil {
		return nil, nil
	}
	file, err := trackerDefaultsPath()
	if err != nil {
		return nil, nil
	}
	rules, err := loadTrackerRules(file)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	block, err := hasTrackerBlock(root)
	if err != nil {
		return nil, err
	}
	repo, ok := originRepo(root)
	out := make([]TrackerRuleInfo, len(rules))
	found := false
	for i := range rules {
		out[i] = rules[i].info()
		if ok && !found && rules[i].matches(repo) {
			found = true
			out[i].Matches, out[i].InForce = true, !block
		}
	}
	return out, nil
}

// RuleInForce is the rule the repository's tracker comes from, or nil.
func RuleInForce(root string) (*TrackerRuleInfo, error) {
	r, err := ruleFor(root)
	if err != nil || r == nil {
		return nil, err
	}
	info := r.info()
	info.Matches, info.InForce = true, true
	return &info, nil
}

// CheckTrackerRulePattern refuses a pattern a rule cannot hold.
func CheckTrackerRulePattern(p string) error { return checkRulePattern(p) }

// TrackerRulesFile is the path of trackers.yaml.
func TrackerRulesFile() (string, error) { return trackerDefaultsPath() }

// SaveTrackerRule writes the rule for match, replacing one with the same
// pattern where it stands and keeping that one's settings outside config. The
// file's other rules and comments are kept. It reports whether the file
// changed.
func SaveTrackerRule(match, backend string, config map[string]any, timeout int) (file string, changed bool, err error) {
	if err := checkRulePattern(match); err != nil {
		return "", false, fmt.Errorf("--match %w", err)
	}
	if file, err = trackerDefaultsPath(); err != nil {
		return "", false, err
	}
	// A file that cannot be read as rules is not rewritten.
	if _, err := loadTrackerRules(file); err != nil {
		return file, false, err
	}
	raw, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return file, false, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return file, false, fmt.Errorf("%s: %v", file, err)
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, HeadComment: doc.HeadComment, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		*top = yaml.Node{Kind: yaml.MappingNode, HeadComment: top.HeadComment}
	}
	var list *yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "rules" {
			list = top.Content[i+1]
		}
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode}
		top.Content = append(top.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "rules"}, list)
	}
	if list.Kind != yaml.SequenceNode {
		*list = yaml.Node{Kind: yaml.SequenceNode}
	}
	list.Style = 0

	at := -1
	rule := trackerRule{}
	for i, item := range list.Content {
		var have trackerRule
		if err := item.Decode(&have); err != nil {
			return file, false, fmt.Errorf("%s: %v", file, err)
		}
		if strings.EqualFold(strings.TrimSpace(have.Match), match) {
			at = i
			if have.Backend == backend {
				rule = have
			}
			break
		}
	}
	rule.Match, rule.Backend, rule.Config = match, backend, config
	if rule.Timeout == 0 {
		rule.Timeout = timeout
	}
	if _, err := validateTrackerBlock(rule.block(), file+": "); err != nil {
		return file, false, err
	}
	var node yaml.Node
	if err := node.Encode(&rule); err != nil {
		return file, false, err
	}
	if at < 0 {
		list.Content = append(list.Content, &node)
	} else {
		old := list.Content[at]
		node.HeadComment, node.LineComment, node.FootComment = old.HeadComment, old.LineComment, old.FootComment
		list.Content[at] = &node
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return file, false, err
	}
	if err := enc.Close(); err != nil {
		return file, false, err
	}
	if bytes.Equal(out.Bytes(), raw) {
		return file, false, nil
	}
	return file, true, writeUserFile(file, out.Bytes())
}

// StoredTrackerPlace is the place kept for the repository, if any.
func StoredTrackerPlace(root string) (TrackerPlace, bool, error) {
	repo, ok := originRepo(root)
	if !ok {
		return TrackerPlace{}, false, nil
	}
	file, err := trackerPlacesPath()
	if err != nil {
		return TrackerPlace{}, false, err
	}
	places, err := loadTrackerPlaces(file)
	if err != nil {
		return TrackerPlace{}, false, err
	}
	p, ok := places[placeKey(repo)]
	return p, ok, nil
}

// queuedForPlace counts the repository's queued writes that would go to p: the
// ones stamped with it, and the ones with no place recorded.
func queuedForPlace(root string, p TrackerPlace) int {
	n := 0
	for _, e := range queuedFor(root, p.Backend, "") {
		if e.Scope == "" || strings.HasSuffix(e.Scope, "/"+p.ID) {
			n++
		}
	}
	return n
}

func queuedRefusal(n int, p TrackerPlace) error {
	return fmt.Errorf("%d queued writes are for project %q (%s); send or drop them first, see %s tracker outbox", n, p.Name, p.ID, CLIName)
}

// plansNaming lists the active plans with an issue ref that means p.
func plansNaming(root string, p TrackerPlace) ([]string, error) {
	var out []string
	slugs, err := ListChanges(root)
	if err != nil {
		return nil, err
	}
	for _, slug := range slugs {
		path := changeFilePath(root, slug)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		man, err := ParseChangeMarkdown(string(raw), path)
		if err != nil {
			continue
		}
		for _, ref := range man.Issues {
			if refBackend(ref, "") != p.Backend {
				continue
			}
			if _, _, scoped := splitScopedRef(ref); !scoped || strings.Contains(ref, "/"+p.ID+":") {
				out = append(out, slug)
				break
			}
		}
	}
	return out, nil
}

// ForgetTrackerPlace drops the place kept for repo, which must be the
// repository at root, and names the active plans whose refs meant it. found is
// false when nothing was kept. It refuses while writes are queued for it.
func ForgetTrackerPlace(root, repo string) (p TrackerPlace, found bool, plans []string, err error) {
	if here := RepoName(root); !strings.EqualFold(repo, here) {
		return p, false, nil, fmt.Errorf("this directory is %s, not %s; run it in that repository, so its queued writes can be checked", here, repo)
	}
	file, err := trackerPlacesPath()
	if err != nil {
		return p, false, nil, err
	}
	unlock, err := lockTrackerPlaces(file)
	if err != nil {
		return p, false, nil, err
	}
	defer unlock()
	places, err := loadTrackerPlaces(file)
	if err != nil {
		return p, false, nil, err
	}
	if p, found = places[placeKey(repo)]; !found {
		return p, false, nil, nil
	}
	if n := queuedForPlace(root, p); n > 0 {
		return p, true, nil, queuedRefusal(n, p)
	}
	if plans, err = plansNaming(root, p); err != nil {
		return p, true, nil, err
	}
	delete(places, placeKey(repo))
	return p, true, plans, saveTrackerPlaces(file, places)
}

// refuseRulePlace says why the repository at root may not take p: another
// repository holds the project, or writes are queued for the one it has now.
func refuseRulePlace(root, repo string, places trackerPlaces, p TrackerPlace) error {
	if holder := places.holder(p, repo); holder != "" {
		return fmt.Errorf("project %q (%s) is already used by %s; pick another", p.Name, p.ID, holder)
	}
	if old, ok := places[placeKey(repo)]; ok && (old.ID != p.ID || old.URL != p.URL || old.Backend != p.Backend) {
		if n := queuedForPlace(root, old); n > 0 {
			return queuedRefusal(n, old)
		}
	}
	return nil
}

func rulePlace(r TrackerRuleInfo, id, name string) TrackerPlace {
	return TrackerPlace{Backend: r.Backend, URL: r.URL, Parent: r.Workspace, ID: id, Name: name}
}

// CheckRulePlace is SaveRulePlace's refusals, before anything is written. An
// empty id (a project not created yet) checks only the queued writes.
func CheckRulePlace(root string, r TrackerRuleInfo, id, name string) error {
	repo, ok := originRepo(root)
	if !ok {
		return fmt.Errorf("the repository has no origin remote")
	}
	file, err := trackerPlacesPath()
	if err != nil {
		return err
	}
	places, err := loadTrackerPlaces(file)
	if err != nil {
		return err
	}
	return refuseRulePlace(root, repo, places, rulePlace(r, id, name))
}

// SaveRulePlace keeps project id as the repository's place under rule r.
func SaveRulePlace(root string, r TrackerRuleInfo, id, name string) (file string, changed bool, err error) {
	repo, ok := originRepo(root)
	if !ok {
		return "", false, fmt.Errorf("the repository has no origin remote")
	}
	if file, err = trackerPlacesPath(); err != nil {
		return "", false, err
	}
	unlock, err := lockTrackerPlaces(file)
	if err != nil {
		return file, false, err
	}
	defer unlock()
	places, err := loadTrackerPlaces(file)
	if err != nil {
		return file, false, err
	}
	p := rulePlace(r, id, name)
	if err := refuseRulePlace(root, repo, places, p); err != nil {
		return file, false, err
	}
	if places[placeKey(repo)] == p {
		return file, false, nil
	}
	places[placeKey(repo)] = p
	return file, true, saveTrackerPlaces(file, places)
}

var (
	fileIssuesMu     sync.Mutex
	fileIssuesWarned = map[string]bool{}
)

// OpenFileIssues counts the open issues in the repository's issues file.
func OpenFileIssues(root string) int {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(IssuesFile))); err != nil {
		return 0
	}
	list, err := newFileTracker(root).ListIssues(IssueFilter{Categories: []string{CategoryBacklog, CategoryUnstarted, CategoryStarted}})
	if err != nil {
		return 0
	}
	return len(list)
}

// warnFileIssuesLeft says, once per process, that open issues stayed in the
// repository when a rule took over its tracker.
func warnFileIssuesLeft(root string, rule *trackerRule) {
	fileIssuesMu.Lock()
	defer fileIssuesMu.Unlock()
	if fileIssuesWarned[root] {
		return
	}
	n := OpenFileIssues(root)
	if n == 0 {
		return
	}
	fileIssuesWarned[root] = true
	fmt.Fprintf(rulesWarnOut, "warning: %d open issues stay in %s while the rule %s in %s is in force; set `tracker: {backend: file}` in %s to stay on the file backend, or run `%s tracker setup %s` here to copy them\n",
		n, IssuesFile, rule.Match, rule.file, RepoConfigFile, CLIName, rule.Backend)
}

// EnsureProject finds the project called name in workspace parent through the
// backend's plugin, creating it when there is none.
func EnsureProject(backend string, config map[string]any, name, parent string, timeout time.Duration) (Place, error) {
	var got Place
	e, err := newExecTracker(backend, config, timeout)
	if err != nil {
		return got, err
	}
	caps, err := e.Capabilities()
	if err != nil {
		return got, err
	}
	if !caps.Has(OpEnsurePlace) {
		return got, e.fail(OpEnsurePlace, &AdapterError{Code: ErrCodeUnsupported,
			Message: e.bin() + " cannot find or create a project; run `qrtx plugin update`"})
	}
	if err := e.call(OpEnsurePlace, EnsurePlaceArgs{Name: name, Parent: parent}, &got); err != nil {
		return got, err
	}
	if got.ID == "" {
		return got, e.fail(OpEnsurePlace, &AdapterError{Code: ErrCodeUnavailable, Message: "the result has no id"})
	}
	return got, nil
}
