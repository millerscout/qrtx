package qrtx

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// RepoConfigFile is the optional per-repository settings file at the repo root.
const RepoConfigFile = ".sdd.yaml"

// RepoConfig is the content of .sdd.yaml.
type RepoConfig struct {
	// ValidateAllow lists extra command prefixes run-validate may execute.
	ValidateAllow []string `yaml:"validate_allow"`
	// VerifyPackages lists the packages verify-ast, sync-from-code and status
	// check when none are named. Empty means every package with a contract.
	VerifyPackages []string `yaml:"verify_packages"`
	// Constitution lists the project's rule files, repository-relative.
	// Empty means sdd/constitution.md when it exists.
	Constitution []string `yaml:"constitution"`
	// Workspace says this repository belongs to a workspace whose shared
	// rules sit in a lock file in the repository. Nil means no workspace.
	// Unstable until v1.
	Workspace *WorkspaceConfig `yaml:"workspace"`
	// QuickCheck is a shell command run by `change archive --quick-check`.
	QuickCheck string `yaml:"quick_check"`
	// EvidenceMaxBytes caps one screenshot attached with `evidence attach`.
	// Zero or negative means 2 MiB.
	EvidenceMaxBytes int `yaml:"evidence_max_bytes"`
	// DiffCheck is what finish-apply does when the git diff and the tasks
	// disagree: warn (the default), fail or off. Unstable until v1.
	DiffCheck string `yaml:"diff_check"`
	// PRSync is how `change sync-base` brings the branch up to date with the
	// default branch before a PR: off (the default), rebase or merge.
	PRSync string `yaml:"pr_sync"`
	// PRMode is how /sdd-apply splits a change into pull requests: change (the
	// default) puts every phase in one PR, phase opens one PR per phase.
	PRMode string `yaml:"pr_mode"`
	// EditGuard set to off silences the `sync edit-guard` hook, which reminds
	// agents to use the Edit tool after a scripted file edit.
	EditGuard string `yaml:"edit_guard"`
	// SessionRotateAt is the context size, in tokens, past which the inbox
	// hook advises handing the session off: a number, or off. It is a node so
	// that no value of the key can fail the load; read it with RotateLimit.
	SessionRotateAt yaml.Node `yaml:"session_rotate_at"`
	// Project names this project in tracker refs; empty means DefaultProject,
	// then the repository directory name.
	Project string `yaml:"project"`
	// Tracker selects the issue tracker backend. Unstable until v1.
	Tracker TrackerConfig `yaml:"tracker"`
	// Sync tunes session leases and the sync daemon. Unstable until v1.
	Sync SyncConfig `yaml:"sync"`
	// Docs configures `qrtx docs`: where generated pages and diagrams are
	// published, and how the architecture view finds calls. Unstable until v1.
	Docs DocsConfig `yaml:"docs"`
}

// WorkspaceConfig is the `workspace:` block of .sdd.yaml. Every field is
// optional: Name prefixes the shared rules ("W" when empty), Lock is the
// repository-relative lock file (DefaultWorkspaceLockFile when empty) and
// MaxAge is a Go duration after which a lock with a header is stale (30 days
// when empty).
type WorkspaceConfig struct {
	Name   string `yaml:"name"`
	Lock   string `yaml:"lock"`
	MaxAge string `yaml:"max_age"`
}

// workspaceNameRE is what a workspace name may hold. A "/" is left out on
// purpose: it separates the name from the rule title.
var workspaceNameRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// validateWorkspace fills the defaults of a workspace block and rejects a
// bad name, lock path or age.
func validateWorkspace(w *WorkspaceConfig) error {
	if w.Name == "" {
		w.Name = DefaultWorkspaceName
	}
	if !workspaceNameRE.MatchString(w.Name) {
		return fmt.Errorf("%s: workspace.name %q may hold only letters, digits, underscore and hyphen", RepoConfigFile, w.Name)
	}
	if w.Lock == "" {
		w.Lock = DefaultWorkspaceLockFile
	}
	if clean := filepath.Clean(w.Lock); filepath.IsAbs(w.Lock) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s: workspace.lock %q must be a path inside the repository", RepoConfigFile, w.Lock)
	}
	if w.MaxAge == "" {
		w.MaxAge = DefaultWorkspaceMaxAge.String()
	}
	if d, err := time.ParseDuration(w.MaxAge); err != nil || d <= 0 {
		return fmt.Errorf("%s: workspace.max_age %q must be a positive duration such as 720h", RepoConfigFile, w.MaxAge)
	}
	return nil
}

// SyncConfig is the `sync:` block of .sdd.yaml; durations as Go strings.
type SyncConfig struct {
	Lease    string `yaml:"lease"`    // default 1h
	Tick     string `yaml:"tick"`     // default 5s
	Interval string `yaml:"interval"` // remote poll, default 2m
}

// TrackerConfig is the `tracker:` block of .sdd.yaml. LoadRepoConfig only
// decodes it; the tracker commands validate it when they resolve a backend.
type TrackerConfig struct {
	// Backend is "file" (default) or <name> for qrtx-tracker-<name> on PATH.
	Backend string `yaml:"backend"`
	// Config is passed verbatim to the plugin. Never put secrets here.
	Config map[string]any `yaml:"config"`
	// StatusMap names the exact native status per category.
	StatusMap map[string]string `yaml:"status_map"`
	// ReviewStatus names the native status a card holds between apply and
	// merge (for example "In Review"). Empty keeps the old flow, where archive
	// completes the card.
	ReviewStatus string `yaml:"review_status,omitempty"`
	// AutoCard, when false, stops /sdd-propose from creating a card for a
	// change that has none. Unset means on for hosted trackers.
	AutoCard *bool `yaml:"auto_card,omitempty"`
	// Mirror is the granularity of issues qrtx creates: change (default) or
	// phases, which adds a subtask per roadmap phase.
	Mirror string `yaml:"mirror"`
	// Comments is summary (default), minimal or off.
	Comments string `yaml:"comments"`
	// Timeout is the per-call plugin timeout in seconds (default 30).
	Timeout int `yaml:"timeout"`
	// Previous lists trackers this repo switched away from, newest last.
	// qrtx tracker setup appends to it; a keep or copy entry keeps its
	// backend's refs and queued writes working. Unstable until v1.
	Previous []PreviousTracker `yaml:"previous,omitempty"`
	// Applied is the place qrtx tracker setup last wrote. Writes stop while the
	// block names another one. Only setup writes it. Unstable until v1.
	Applied *AppliedTracker `yaml:"applied,omitempty"`
}

// AppliedTracker is tracker.applied.
type AppliedTracker struct {
	Backend string         `yaml:"backend"`
	Scope   string         `yaml:"scope,omitempty"`
	Config  map[string]any `yaml:"config,omitempty"`
	// PreviousCount is the number of tracker.previous entries when this was
	// written; a later entry records a move made by an older qrtx.
	PreviousCount int `yaml:"previous_count,omitempty"`
}

// PreviousTracker is one entry of tracker.previous. Mode is copy, keep or
// none: how the switch away from it was made.
type PreviousTracker struct {
	Backend   string            `yaml:"backend"`
	Scope     string            `yaml:"scope,omitempty"`
	Config    map[string]any    `yaml:"config,omitempty"`
	StatusMap map[string]string `yaml:"status_map,omitempty"`
	Timeout   int               `yaml:"timeout,omitempty"`
	Mode      string            `yaml:"mode"`
}

// PR modes of .sdd.yaml `pr_mode`.
const (
	PRModeChange = "change"
	PRModePhase  = "phase"
)

// ResolvePRMode returns the pr_mode setting, "change" when unset.
func (c RepoConfig) ResolvePRMode() (string, error) {
	switch m := strings.TrimSpace(c.PRMode); m {
	case "":
		return PRModeChange, nil
	case PRModeChange, PRModePhase:
		return m, nil
	default:
		return PRModeChange, fmt.Errorf("%s: pr_mode must be change or phase, not %q", RepoConfigFile, c.PRMode)
	}
}

// DefaultSessionRotateAt is the context size past which a session is advised
// to hand off when .sdd.yaml does not say.
const DefaultSessionRotateAt = 100000

// RotateLimit resolves session_rotate_at: a positive number is the limit in
// tokens; off, false, no or 0 is 0, which disables the advice; unset, and
// anything else (negative, a word, a list, a map), is the default.
func (c RepoConfig) RotateLimit() int {
	n := c.SessionRotateAt
	if n.Kind != yaml.ScalarNode {
		return DefaultSessionRotateAt
	}
	v := strings.ToLower(strings.TrimSpace(n.Value))
	switch v {
	case "off", "false", "no", "0":
		return 0
	}
	if i, err := strconv.Atoi(v); err == nil && i > 0 {
		return i
	}
	return DefaultSessionRotateAt
}

// LoadRepoConfig reads repoRoot/.sdd.yaml. A missing file is an empty config.
func LoadRepoConfig(repoRoot string) (RepoConfig, error) {
	var cfg RepoConfig
	raw, err := os.ReadFile(filepath.Join(repoRoot, RepoConfigFile))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", RepoConfigFile, err)
	}
	if cfg.Workspace != nil {
		if err := validateWorkspace(cfg.Workspace); err != nil {
			return cfg, err
		}
		for _, rel := range cfg.Constitution {
			if filepath.Clean(rel) == filepath.Clean(cfg.Workspace.Lock) {
				return cfg, fmt.Errorf("%s: %s is the workspace lock; do not also list it under constitution", RepoConfigFile, rel)
			}
		}
	}
	return cfg, nil
}

// RunQuickCheck runs the repo's quick_check command from repoRoot.
func RunQuickCheck(repoRoot string, stdout, stderr io.Writer) error {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return err
	}
	cmd := strings.TrimSpace(cfg.QuickCheck)
	if cmd == "" {
		return fmt.Errorf("quick-check: set quick_check in %s", RepoConfigFile)
	}
	c := exec.Command("bash", "-lc", cmd)
	c.Dir = repoRoot
	c.Stdout = stdout
	c.Stderr = stderr
	c.Env = os.Environ()
	if err := c.Run(); err != nil {
		return fmt.Errorf("quick-check: %w", err)
	}
	return nil
}
