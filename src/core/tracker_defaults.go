package qrtx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// TrackerDefaultsFileName is the user-level file of tracker rules, keyed by a
// repository's origin remote. It sits next to credentials.yaml and is never
// committed.
const TrackerDefaultsFileName = "trackers.yaml"

// trackerDefaultsPath is $QRTX_TRACKERS, else <user config dir>/qrtx/trackers.yaml.
func trackerDefaultsPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("QRTX_TRACKERS")); p != "" {
		return p, nil
	}
	dir, err := userQrtxDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, TrackerDefaultsFileName), nil
}

// trackerRule is one entry of trackers.yaml: the tracker block a repository
// whose origin matches Match uses when .sdd.yaml has none.
type trackerRule struct {
	Match        string            `yaml:"match"`
	Backend      string            `yaml:"backend"`
	Config       map[string]any    `yaml:"config,omitempty"`
	StatusMap    map[string]string `yaml:"status_map,omitempty"`
	ReviewStatus string            `yaml:"review_status,omitempty"`
	AutoCard     *bool             `yaml:"auto_card,omitempty"`
	AutoLand     *bool             `yaml:"auto_land,omitempty"`
	Mirror       string            `yaml:"mirror,omitempty"`
	Comments     string            `yaml:"comments,omitempty"`
	Timeout      int               `yaml:"timeout,omitempty"`

	// file is the rules file the rule was read from.
	file string
}

var trackerRuleKeys = map[string]bool{"match": true, "backend": true, "config": true, "status_map": true,
	"review_status": true, "auto_card": true, "auto_land": true, "mirror": true, "comments": true, "timeout": true}

func (r *trackerRule) block() TrackerConfig {
	return TrackerConfig{Backend: r.Backend, Config: maps.Clone(r.Config), StatusMap: maps.Clone(r.StatusMap),
		ReviewStatus: r.ReviewStatus, AutoCard: r.AutoCard, AutoLand: r.AutoLand, Mirror: r.Mirror, Comments: r.Comments, Timeout: r.Timeout}
}

// matches reports whether repo (host/owner/name) is one of the rule's. The
// segments before the name are literal; case is ignored.
func (r *trackerRule) matches(repo string) bool {
	pattern, repo := strings.ToLower(r.Match), strings.ToLower(repo)
	i, j := strings.LastIndex(pattern, "/"), strings.LastIndex(repo, "/")
	if i < 0 || j < 0 || pattern[:i] != repo[:j] {
		return false
	}
	ok, err := path.Match(pattern[i+1:], repo[j+1:])
	return err == nil && ok
}

// checkRulePattern refuses a pattern that is not host/owner/name with `*` in
// the name alone.
func checkRulePattern(p string) error {
	parts := strings.Split(p, "/")
	if len(parts) < 3 {
		return fmt.Errorf("%q: write it as <host>/<owner>/<name>, for example github.com/acme/*", p)
	}
	for _, s := range parts {
		if s == "" {
			return fmt.Errorf("%q has an empty segment", p)
		}
	}
	if strings.ContainsAny(strings.Join(parts[:len(parts)-1], "/"), "*?[\\") {
		return fmt.Errorf("%q: the host and owner must be written out; only the name may hold *", p)
	}
	if strings.ContainsAny(parts[len(parts)-1], "?[\\") {
		return fmt.Errorf("%q: the name may hold * and no other wildcard", p)
	}
	return nil
}

var (
	rulesWarnMu  sync.Mutex
	rulesWarned            = map[string]bool{}
	rulesWarnOut io.Writer = os.Stderr
)

func warnReadableRules(file string) {
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm()&0o077 == 0 {
		return
	}
	rulesWarnMu.Lock()
	defer rulesWarnMu.Unlock()
	if !rulesWarned[file] {
		rulesWarned[file] = true
		fmt.Fprintf(rulesWarnOut, "warning: %s is readable by other users (mode %04o); `chmod 600` it when you can\n", file, info.Mode().Perm())
	}
}

// loadTrackerRules reads the rules in file order. A missing file holds none.
func loadTrackerRules(file string) ([]trackerRule, error) {
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	warnReadableRules(file)
	var doc map[string]yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %v", file, err)
	}
	for k := range doc {
		if k != "rules" {
			return nil, fmt.Errorf("%s: unknown key %q (the file holds a rules: list)", file, k)
		}
	}
	node, ok := doc["rules"]
	if !ok {
		return nil, nil
	}
	var entries []map[string]yaml.Node
	if err := node.Decode(&entries); err != nil {
		return nil, fmt.Errorf("%s: rules: %v", file, err)
	}
	rules := make([]trackerRule, 0, len(entries))
	for i, e := range entries {
		at := fmt.Sprintf("%s: rules[%d]", file, i)
		for k := range e {
			if !trackerRuleKeys[k] {
				return nil, fmt.Errorf("%s: unknown key %q", at, k)
			}
		}
		b, err := yaml.Marshal(e)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", at, err)
		}
		var r trackerRule
		dec := yaml.NewDecoder(bytes.NewReader(b))
		if err := dec.Decode(&r); err != nil {
			return nil, fmt.Errorf("%s: %v", at, err)
		}
		r.file, r.Match, r.Backend = file, strings.TrimSpace(r.Match), strings.TrimSpace(r.Backend)
		if err := checkRulePattern(r.Match); err != nil {
			return nil, fmt.Errorf("%s: match %w", at, err)
		}
		if r.Backend == "" {
			return nil, fmt.Errorf("%s: backend is required", at)
		}
		if _, err := validateTrackerBlock(r.block(), at+": "); err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// hasTrackerBlock reports whether .sdd.yaml has a tracker key at all.
func hasTrackerBlock(repoRoot string) (bool, error) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, RepoConfigFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var doc map[string]yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", RepoConfigFile, err)
	}
	_, ok := doc["tracker"]
	return ok, nil
}

// ruleFor is the first rule that applies to the repository, or nil: none
// applies under a host tracker, with a tracker block in .sdd.yaml, or without
// an origin remote. A rules file that cannot be read is an error only for a
// repository a rule could apply to.
func ruleFor(repoRoot string) (*trackerRule, error) {
	if hostTracker != nil {
		return nil, nil
	}
	if block, err := hasTrackerBlock(repoRoot); err != nil || block {
		return nil, err
	}
	file, err := trackerDefaultsPath()
	if err != nil {
		return nil, nil // no user config directory, so no rules
	}
	rules, loadErr := loadTrackerRules(file)
	if loadErr == nil && len(rules) == 0 {
		return nil, nil // do not run git when there is nothing to match
	}
	repo, ok := originRepo(repoRoot)
	if !ok {
		return nil, nil
	}
	if loadErr != nil {
		return nil, loadErr
	}
	for i := range rules {
		if rules[i].matches(repo) {
			return &rules[i], nil
		}
	}
	return nil, nil
}
