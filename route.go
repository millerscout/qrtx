package qrtx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/millerscout/qrtx/telemetry"
	"gopkg.in/yaml.v3"
)

const (
	tierStandard = "standard"
	tierStrong   = "strong"

	sourceRules    = "rules"
	sourceOverride = "override"
)

// RouteReport is what `change route` shows: the toggle and one entry per
// roadmap phase, or one for the whole change.
type RouteReport struct {
	Slug string `json:"slug"`
	// Configured says .sdd.yaml has a routing block.
	Configured bool `json:"configured"`
	Enabled    bool `json:"enabled"`
	// Models names the configured model of both tiers, whether or not a phase
	// uses them: a retry needs the strong one.
	Models map[string]string `json:"models"`
	Phases []RoutePhase      `json:"phases"`
}

// RoutePhase is the routing of one phase. ID, Phase, File and Status are empty
// for the entry that stands for a whole change.
type RoutePhase struct {
	ID      string   `json:"id"`
	Phase   string   `json:"phase"`
	File    string   `json:"file"`
	Status  string   `json:"status"`
	Tier    string   `json:"tier"`
	Model   string   `json:"model"`
	Source  string   `json:"source"` // rules or override
	Reasons []string `json:"reasons"`
}

// RouteAttempt is one attempt at a phase, as the caller reports it.
type RouteAttempt struct {
	Slug    string
	Phase   string // a phase id from RouteReport; empty for a whole change
	Attempt int    // 1 or 2
	Result  string // pass or fail
	Model   string // empty when qrtx chose none
	Agent   string
}

type routeRecord struct {
	Time        time.Time `json:"time"`
	Project     string    `json:"project"`
	ProjectHash string    `json:"project_hash"`
	Slug        string    `json:"slug"`
	Phase       string    `json:"phase"`
	Tier        string    `json:"tier"`
	Source      string    `json:"source"`
	Enabled     bool      `json:"enabled"`
	Attempt     int       `json:"attempt"`
	Result      string    `json:"result"`
	Model       string    `json:"model"`
	Agent       string    `json:"agent"`
	Session     string    `json:"session"`
}

type routingConfig struct {
	configured, enabled bool
	models              map[string]string
}

// RouteChange gives every phase of a change a model tier. It writes nothing.
func RouteChange(repoRoot, slug string) (RouteReport, error) {
	slug = strings.TrimSpace(slug)
	report := RouteReport{Slug: slug}
	if !ValidChangeSlug(slug) {
		return report, fmt.Errorf("invalid change slug %q", slug)
	}
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if errors.Is(err, fs.ErrNotExist) {
		return report, fmt.Errorf("change %q not found", slug)
	}
	if err != nil {
		return report, err
	}
	if _, err := ParseChangeMarkdown(string(raw), changeFilePath(repoRoot, slug)); err != nil {
		return report, err
	}
	cfg, err := loadRouting(repoRoot)
	if err != nil {
		return report, err
	}
	report.Configured, report.Enabled, report.Models = cfg.configured, cfg.enabled, cfg.models

	dir := changeDir(repoRoot, slug)
	tasks := sectionMarkdown(string(raw), "Tasks")
	phases := parseRoadmap(tasks)
	phased := false
	for _, p := range phases {
		phased = phased || p.File != ""
	}
	if !phased {
		for _, p := range phases {
			if p.Tier != "" {
				return report, fmt.Errorf("%s: tier=%q has no effect: the roadmap names no phase file", p.Heading, p.Tier)
			}
		}
		entry := RoutePhase{}
		text, err := wholeChangeText(dir, tasks)
		entry.routeByRules(text, err)
		entry.Model = cfg.models[entry.Tier]
		report.Phases = []RoutePhase{entry}
		return report, nil
	}
	for _, p := range phases {
		id := p.ID
		if id == "" {
			id = phaseSlug(p.Heading)
		}
		entry := RoutePhase{ID: id, Phase: p.Heading, File: p.File, Status: p.Status}
		switch p.Tier {
		case tierStandard, tierStrong:
			entry.Tier, entry.Source, entry.Reasons = p.Tier, sourceOverride, []string{"tier attribute"}
		case "":
			text, err := readPhaseText(dir, p.File)
			entry.routeByRules(text, err)
		default:
			return report, fmt.Errorf("%s: tier=%q: use %q or %q", p.Heading, p.Tier, tierStandard, tierStrong)
		}
		entry.Model = cfg.models[entry.Tier]
		report.Phases = append(report.Phases, entry)
	}
	return report, nil
}

// routeByRules fills the tier from text. A phase that could not be read is
// strong: nothing looked at it.
func (p *RoutePhase) routeByRules(text string, readErr error) {
	p.Source = sourceRules
	if readErr != nil {
		p.Tier, p.Reasons = tierStrong, []string{"phase could not be read: " + readErr.Error()}
		return
	}
	p.Tier, p.Reasons = routeTier(text)
}

// readPhaseText reads the non-empty regular file that rel names inside the
// change directory, following symlinks only while they stay inside it.
func readPhaseText(dir, rel string) (string, error) {
	if rel == "" {
		return "", errors.New("no file named")
	}
	local := filepath.FromSlash(rel)
	if !filepath.IsLocal(local) {
		return "", errors.New("file is outside the change directory")
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", errors.New("change directory cannot be resolved")
	}
	path, err := filepath.EvalSymlinks(filepath.Join(dir, local))
	if err != nil {
		return "", errors.New("file is missing")
	}
	if in, err := filepath.Rel(root, path); err != nil || !filepath.IsLocal(in) {
		return "", errors.New("file is outside the change directory")
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("file cannot be read")
	}
	if strings.TrimSpace(string(raw)) == "" {
		return "", errors.New("file is empty")
	}
	return string(raw), nil
}

// wholeChangeText is the task text of a change without phase files: every
// phases/*.md when that folder exists, else the Tasks section.
func wholeChangeText(dir, tasks string) (string, error) {
	folder := filepath.Join(dir, "phases")
	info, err := os.Stat(folder)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		if strings.TrimSpace(tasks) == "" {
			return "", errors.New("the Tasks section is empty")
		}
		return tasks, nil
	}
	if err != nil {
		return "", errors.New("phases folder cannot be read")
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return "", errors.New("phases folder cannot be read")
	}
	var all strings.Builder
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		text, err := readPhaseText(dir, "phases/"+entry.Name())
		if err != nil {
			return "", fmt.Errorf("phases/%s: %w", entry.Name(), err)
		}
		all.WriteString(text + "\n")
	}
	if all.Len() == 0 {
		return "", errors.New("the phases folder holds no task file")
	}
	return all.String(), nil
}

// loadRouting reads and checks the routing block of .sdd.yaml.
func loadRouting(repoRoot string) (routingConfig, error) {
	cfg := routingConfig{models: map[string]string{tierStandard: "sonnet", tierStrong: "opus"}}
	repo, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return cfg, err
	}
	if repo.Routing.Kind == 0 {
		return cfg, nil
	}
	cfg.configured = true
	bad := func(key, want string) error {
		return fmt.Errorf("%s: %s %s", RepoConfigFile, key, want)
	}
	block, ok := yamlMapping(&repo.Routing)
	if !ok {
		return cfg, bad("routing", "must be a mapping")
	}
	if node := block["enabled"]; node != nil {
		if node.Tag != "!!bool" || node.Decode(&cfg.enabled) != nil {
			return cfg, bad("routing.enabled", "must be true or false")
		}
	}
	node := block["models"]
	if node == nil {
		return cfg, nil
	}
	models, ok := yamlMapping(node)
	if !ok {
		return cfg, bad("routing.models", "must be a mapping")
	}
	for tier, name := range models {
		key := "routing.models." + tier
		if tier != tierStandard && tier != tierStrong {
			return cfg, bad(key, "is not a tier; use standard or strong")
		}
		if name.Tag != "!!str" || strings.TrimSpace(name.Value) == "" {
			return cfg, bad(key, "must be a model name")
		}
		cfg.models[tier] = strings.TrimSpace(name.Value)
	}
	return cfg, nil
}

// yamlMapping returns node's keys and values, following aliases. A null node is
// an empty mapping.
func yamlMapping(node *yaml.Node) (map[string]*yaml.Node, bool) {
	var decoded map[string]yaml.Node
	if node.Decode(&decoded) != nil {
		return nil, false
	}
	out := map[string]*yaml.Node{}
	for key, value := range decoded {
		v := &value
		for v.Kind == yaml.AliasNode && v.Alias != nil {
			v = v.Alias
		}
		out[key] = v
	}
	return out, true
}

// LogRoute appends one attempt to the routing records in the local telemetry
// store. It writes nothing when it returns an error.
func LogRoute(repoRoot string, attempt RouteAttempt) error {
	if attempt.Attempt != 1 && attempt.Attempt != 2 {
		return fmt.Errorf("attempt %d: use 1 or 2", attempt.Attempt)
	}
	if attempt.Result != "pass" && attempt.Result != "fail" {
		return fmt.Errorf("result %q: use pass or fail", attempt.Result)
	}
	report, err := RouteChange(repoRoot, attempt.Slug)
	if err != nil {
		return err
	}
	if !report.Configured {
		return fmt.Errorf("%s has no routing block; nothing recorded", RepoConfigFile)
	}
	var matches []RoutePhase
	for _, p := range report.Phases {
		if p.ID == attempt.Phase {
			matches = append(matches, p)
		}
	}
	switch {
	case len(matches) == 1:
	case attempt.Phase == "":
		return errors.New("pass --phase <id>: the change has roadmap phases")
	case len(matches) == 0:
		return fmt.Errorf("unknown phase %q", attempt.Phase)
	default:
		return fmt.Errorf("phase id %q is used more than once", attempt.Phase)
	}
	dir, err := telemetry.Dir()
	if err != nil {
		return err
	}
	if insideDir(gitToplevel(repoRoot), dir) {
		return fmt.Errorf("the telemetry store %s is inside the repository; set %s to a directory outside it", dir, telemetry.EnvDir)
	}
	session := ResolveSession(repoRoot, "", "")
	if session.Unattributed {
		session.ID = ""
	}
	project := ProjectID(repoRoot)
	now := time.Now().UTC()
	return telemetry.AppendRouting(dir, now, routeRecord{
		Time: now, Project: project, ProjectHash: project[strings.LastIndex(project, "-")+1:],
		Slug: report.Slug, Phase: matches[0].ID, Tier: matches[0].Tier, Source: matches[0].Source,
		Enabled: report.Enabled, Attempt: attempt.Attempt, Result: attempt.Result,
		Model: attempt.Model, Agent: attempt.Agent, Session: session.ID,
	})
}

// insideDir reports whether path, which may not exist yet, is root or below it.
func insideDir(root, path string) bool {
	rel, err := filepath.Rel(resolveExisting(root), resolveExisting(path))
	return err == nil && filepath.IsLocal(rel)
}

// resolveExisting follows the symlinks of the longest part of path that exists.
func resolveExisting(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolveExisting(parent), filepath.Base(path))
}

// routeRiskTerms are the word starts that send a phase to the strong tier.
// They are lower case; routeTier matches them without regard to case.
var routeRiskTerms = []string{
	"migrat",
	"concurren",
	"race",
	"deadlock",
	"credential",
	"secret",
	"authoriz",
	"delet",
	"data loss",
	"lock",
	"goroutin",
	"rewrit",
	"listener",
	"worktree",
}

// routeTier returns the tier for the text of a readable phase and the reasons
// for it.
func routeTier(text string) (string, []string) {
	lower := strings.ToLower(text)
	var reasons []string
	for _, term := range routeRiskTerms {
		if hasWordStart(lower, term) {
			reasons = append(reasons, "risk term: "+term)
		}
	}
	if len(reasons) > 0 {
		return tierStrong, reasons
	}
	return tierStandard, []string{"no risk term"}
}

// hasWordStart reports whether term occurs in text at its start or after a
// character that is neither a letter nor a digit.
func hasWordStart(text, term string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], term)
		if i < 0 {
			return false
		}
		at := from + i
		prev, size := utf8.DecodeLastRuneInString(text[:at])
		if size == 0 || !unicode.IsLetter(prev) && !unicode.IsDigit(prev) {
			return true
		}
		from = at + 1
	}
}
