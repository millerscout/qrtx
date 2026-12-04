package qrtx

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/millerscout/qrtx/wiki"
	wikifs "github.com/millerscout/qrtx/wiki/fs"
)

// DocsConfig is the `docs:` block of .sdd.yaml.
type DocsConfig struct {
	Wiki DocsWikiConfig `yaml:"wiki"`
	// Callgraph tunes the call finder used for architecture flows.
	Callgraph DocsCallgraphConfig `yaml:"callgraph"`
}

// DocsCallgraphConfig is the `docs.callgraph:` block of .sdd.yaml.
type DocsCallgraphConfig struct {
	// Auto is "on" (the default) or "off": whether `docs gen` runs the
	// type-checked finder by itself when it is due.
	Auto string `yaml:"auto"`
	// WindowDays is a positive integer, default 30: how long a type-checked run
	// holds before the next automatic one. Decoded loosely so a bad value can
	// name its key.
	WindowDays any `yaml:"window_days"`
}

// DefaultCallgraphWindowDays is docs.callgraph.window_days when it is unset.
const DefaultCallgraphWindowDays = 30

// CallgraphSettings reads docs.callgraph from .sdd.yaml. An invalid value is an
// error naming its key.
func CallgraphSettings(repoRoot string) (auto bool, window time.Duration, err error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return false, 0, err
	}
	c := cfg.Docs.Callgraph
	switch strings.TrimSpace(c.Auto) {
	case "", "on":
		auto = true
	case "off":
	default:
		return false, 0, fmt.Errorf("%s: docs.callgraph.auto %q must be on or off", RepoConfigFile, c.Auto)
	}
	days := DefaultCallgraphWindowDays
	if c.WindowDays != nil {
		n, ok := c.WindowDays.(int)
		if !ok || n < 1 {
			return false, 0, fmt.Errorf("%s: docs.callgraph.window_days %v must be a positive whole number of days", RepoConfigFile, c.WindowDays)
		}
		days = n
	}
	return auto, time.Duration(days) * 24 * time.Hour, nil
}

// DocsWikiConfig selects the wiki engine `qrtx docs` publishes to.
type DocsWikiConfig struct {
	// Driver is "fs" (the default, the built-in engine).
	Driver string `yaml:"driver"`
	// Root is the wiki directory, relative to the repository root. Default docs/wiki.
	Root string `yaml:"root"`
	// Mode is "direct" (the default: write the wiki root) or "pr" (propose the
	// pages as a draft pull request).
	Mode string `yaml:"mode"`
	// Base is the branch a pull request is cut from and opened against; empty
	// means the branch origin/HEAD points at.
	Base string `yaml:"base"`
}

// DefaultWikiRoot is the wiki directory when docs.wiki.root is unset.
const DefaultWikiRoot = "docs/wiki"

// OpenDocsWiki opens the wiki that .sdd.yaml names (the built-in fs engine by default).
func OpenDocsWiki(repoRoot string) (wiki.Store, string, error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil, "", err
	}
	w := cfg.Docs.Wiki
	switch strings.TrimSpace(w.Driver) {
	case "", "fs":
	default:
		return nil, "", fmt.Errorf("%s: docs.wiki.driver %q is not supported (use fs)", RepoConfigFile, w.Driver)
	}
	root := strings.TrimSpace(w.Root)
	if root == "" {
		root = DefaultWikiRoot
	}
	if filepath.IsAbs(root) || strings.HasPrefix(filepath.ToSlash(filepath.Clean(root)), "..") {
		return nil, "", fmt.Errorf("%s: docs.wiki.root %q must stay inside the repository", RepoConfigFile, root)
	}
	abs := filepath.Join(repoRoot, root)
	s, err := wikifs.New(abs)
	if err != nil {
		return nil, "", err
	}
	return s, abs, nil
}

// DocsEnabled reports whether the repository opted in to docs publishing: its
// .sdd.yaml has a docs.wiki block. Archive publishes only then, so a project
// that never asked for it gets no docs/wiki directory.
func DocsEnabled(repoRoot string) bool {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return false
	}
	return strings.TrimSpace(cfg.Docs.Wiki.Driver) != "" || strings.TrimSpace(cfg.Docs.Wiki.Root) != ""
}
