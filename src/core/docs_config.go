package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/wiki"
	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

// DocsConfig is the `docs:` block of .sdd.yaml.
type DocsConfig struct {
	Wiki DocsWikiConfig `yaml:"wiki"`
	// Callgraph tunes the call finder used for architecture flows.
	Callgraph DocsCallgraphConfig `yaml:"callgraph"`
	// LLM names an optional command that adds prose to generated pages.
	LLM DocsLLMConfig `yaml:"llm"`
	// Exclude lists globs, relative to the repository root, that the
	// architecture scan leaves out (`**` crosses directories), for example a
	// vendored sample under Content/plugins.
	Exclude []string `yaml:"exclude"`
	// DefaultDiagram is a hand-written choice of the diagram a generated HTML
	// page opens on: page name (architecture, bdd-<slug>) to view id. `docs gen`
	// reads it and never writes it; it wins over the answer saved in the state.
	DefaultDiagram map[string]string `yaml:"default_diagram"`
	// Animate lists the animations docs are generated with: local, wiki, gif,
	// apng, webp. Decoded loosely so a bad value can name its key.
	Animate any `yaml:"animate"`
}

// DocsAnimation is the docs.animate block of .sdd.yaml.
type DocsAnimation struct {
	Local, Wiki bool
	// Formats are the image formats, in the order listed; the first is the one
	// the wiki page embeds.
	Formats []string
}

// Options are the generation options that apply a. maxKB limits one image; 0
// keeps DefaultAnimMaxKB.
func (a DocsAnimation) Options(maxKB int) []DocsOption {
	var opts []DocsOption
	if a.Local {
		opts = append(opts, WithAnimateLocal())
	}
	if a.Wiki {
		opts = append(opts, WithAnimateWiki())
	}
	for _, f := range a.Formats {
		opts = append(opts, WithAnimation(f, maxKB))
	}
	return opts
}

// AnimateSettings reads docs.animate from .sdd.yaml. A value that is not a list
// of known names is an error naming the key.
func AnimateSettings(repoRoot string) (DocsAnimation, error) {
	var a DocsAnimation
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return a, err
	}
	if cfg.Docs.Animate == nil {
		return a, nil
	}
	bad := func(v any) (DocsAnimation, error) {
		return DocsAnimation{}, fmt.Errorf("%s: docs.animate %v must be a list of local, wiki, gif, apng or webp", RepoConfigFile, v)
	}
	list, ok := cfg.Docs.Animate.([]any)
	if !ok {
		return bad(cfg.Docs.Animate)
	}
	for _, v := range list {
		switch name, _ := v.(string); name {
		case "local":
			a.Local = true
		case "wiki":
			a.Wiki = true
		case AnimGIF, AnimAPNG, AnimWebP:
			a.Formats = append(a.Formats, name)
		default:
			return bad(v)
		}
	}
	return a, nil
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
	// Driver is "fs" (the default, the built-in engine) or <name> for the
	// plugin qrtx-wiki-<name>.
	Driver string `yaml:"driver"`
	// Root is the wiki directory, relative to the repository root. Default docs/wiki.
	Root string `yaml:"root"`
	// Mode is "direct" (the default: write the wiki root) or "pr" (propose the
	// pages as a draft pull request).
	Mode string `yaml:"mode"`
	// Base is the branch a pull request is cut from and opened against; empty
	// means the branch origin/HEAD points at.
	Base string `yaml:"base"`
	// Config is passed verbatim to the plugin of a driver other than fs, as
	// its config block. Never put secrets here.
	Config map[string]any `yaml:"config"`
	// Timeout is the per-op plugin timeout in seconds (default 30).
	Timeout int `yaml:"timeout"`
}

// DefaultWikiRoot is the wiki directory when docs.wiki.root is unset.
const DefaultWikiRoot = "docs/wiki"

// checkWikiModeDriver refuses docs.wiki.mode pr with a driver other than fs:
// a pull request needs files in git.
func checkWikiModeDriver(w DocsWikiConfig) error {
	d := strings.TrimSpace(w.Driver)
	if strings.TrimSpace(w.Mode) == WikiModePR && d != "" && d != "fs" {
		return fmt.Errorf("%s: docs.wiki.mode %s works only with docs.wiki.driver fs, not %q", RepoConfigFile, WikiModePR, d)
	}
	return nil
}

// WikiLabel is how a command names the wiki: a repository-relative path for the
// fs engine, the plugin's location (such as s3://bucket/prefix) otherwise.
func WikiLabel(repoRoot, location string) string {
	if filepath.IsAbs(location) {
		if rel, err := filepath.Rel(repoRoot, location); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return location
}

// OpenDocsWiki opens the wiki that .sdd.yaml names: the built-in fs engine by
// default, or the plugin qrtx-wiki-<driver>. The second result is the fs root
// (absolute), or a location label for a plugin.
func OpenDocsWiki(repoRoot string) (wiki.Store, string, error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil, "", err
	}
	w := cfg.Docs.Wiki
	if err := checkWikiModeDriver(w); err != nil {
		return nil, "", err
	}
	if d := strings.TrimSpace(w.Driver); d != "" && d != "fs" {
		if w.Timeout < 0 || w.Timeout > 3600 {
			return nil, "", fmt.Errorf("%s: docs.wiki.timeout %d must be between 0 (the default, 30) and 3600 seconds", RepoConfigFile, w.Timeout)
		}
		s, err := newExecWiki(d, w.Config, time.Duration(w.Timeout)*time.Second)
		if err != nil {
			return nil, "", err
		}
		return s, pluginLocation(d, w.Config), nil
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

// WikiNotCreated reports that the wiki is the built-in fs one and its folder
// does not exist yet, and gives the folder's label. OpenDocsWiki creates the
// folder, so a read-only command asks this first and has no pages to list
// rather than create it.
func WikiNotCreated(repoRoot string) (label string, missing bool) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return "", false
	}
	w := cfg.Docs.Wiki
	if d := strings.TrimSpace(w.Driver); d != "" && d != "fs" {
		return "", false
	}
	root := strings.TrimSpace(w.Root)
	if root == "" {
		root = DefaultWikiRoot
	}
	if filepath.IsAbs(root) || strings.HasPrefix(filepath.ToSlash(filepath.Clean(root)), "..") {
		return "", false
	}
	abs := filepath.Join(repoRoot, root)
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		return "", false
	}
	return WikiLabel(repoRoot, abs), true
}

// pluginLocation names where a plugin driver keeps the wiki, from its
// non-secret config: <driver>://<bucket>/<prefix>, or <driver>://<owner>/<name> for a GitHub wiki.
func pluginLocation(driver string, config map[string]any) string {
	if repo, _ := config["repo"].(string); repo != "" { // a GitHub wiki: github://owner/name
		return driver + "://" + repo
	}
	bucket, _ := config["bucket"].(string)
	prefix, _ := config["prefix"].(string)
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	if bucket == "" {
		return driver + " plugin"
	}
	return driver + "://" + bucket + "/" + prefix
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
