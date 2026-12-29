package qrtx

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	// CleanupIgnore lists ignored paths, from the repository root, that
	// `change cleanup` may delete with a merged worktree, such as build
	// output. A folder ends in "/".
	CleanupIgnore []string `yaml:"cleanup_ignore"`
	// EditGuard set to off silences the `sync edit-guard` hook, which reminds
	// agents to use the Edit tool after a scripted file edit.
	EditGuard string `yaml:"edit_guard"`
	// SessionRotateAt is the context size at which every session is told to
	// hand off: a share of the compaction point (1 to 100, with or without %),
	// a token count above 100, or off. Unset it is 85% of the point. It is a
	// node so that no value of the key can fail the load; read it with
	// RotateCeiling.
	SessionRotateAt yaml.Node `yaml:"session_rotate_at"`
	// SessionRotateAtPhase is the context size from which the prepare and
	// phase lines appear, written like SessionRotateAt. Unset it is 55% of the
	// compaction point. Read it with RotatePhaseLimit.
	SessionRotateAtPhase yaml.Node `yaml:"session_rotate_at_phase"`
	// HandoffInApp turns on the steps by which `change handoff` has the agent
	// start the next session inside the Claude desktop app, and the rotation
	// lines that point at them. Off unless true. It is a node so that no value
	// of the key can fail the load; read it with HandoffInAppOn.
	HandoffInApp yaml.Node `yaml:"handoff_in_app"`
	// HandoffModel names the model `change handoff` gives the session it
	// starts: a model id, or off/inherit for none. Unset it is
	// DefaultHandoffModel. A node so that no value can fail the load; read it
	// with HandoffModelID.
	HandoffModel yaml.Node `yaml:"handoff_model"`
	// HandoffEffort names the reasoning effort `change handoff` gives the
	// session it starts, with the model: one of HandoffEfforts, or off. Unset
	// it is off. A node so that no value can fail the load; read it with
	// HandoffEffortValue.
	HandoffEffort yaml.Node `yaml:"handoff_effort"`
	// HandoffChain is handoff_chain: on has the Orca steps of a build handoff
	// run `change chain`, which starts the build session, waits for its tasks
	// and starts the validate session. Off unless on. A node so that no value
	// can fail the load; read it with HandoffChainOn.
	HandoffChain yaml.Node `yaml:"handoff_chain"`
	// HandoffClose is handoff_close: whether the Orca steps of a handoff close
	// chats (a replaced chat, a child the root has checked, a chain session that
	// finished its change) always (the default), only when the user's go-ahead
	// named archiving (ask), or never. It never covers the root, which only the
	// user closes. A node so that no value can fail the load; read it with
	// HandoffCloseMode.
	HandoffClose yaml.Node `yaml:"handoff_close"`
	// BuilderKey is apply_builder: phase has /sdd-apply hand each phase to the
	// qrtx-builder agent; off (the default) does not. A node so that no value
	// can fail the load; read it with ApplyBuilder.
	BuilderKey yaml.Node `yaml:"apply_builder"`
	// BuilderModelKey is apply_builder_model: the model alias /sdd-apply starts
	// the builder with. A node so that no value can fail the load; read it with
	// ApplyBuilderModel.
	BuilderModelKey yaml.Node `yaml:"apply_builder_model"`
	// PRAccountKey is pr_account: the GitHub login the skills run `gh` writes
	// as. It holds a login, never a token. A node so that no value can fail the
	// load; read it with PRAccount.
	PRAccountKey yaml.Node `yaml:"pr_account"`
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
	// AutoLand, when false, stops the sync daemon from moving a card in review
	// to Done after its changes reach origin's default branch. Unset means on
	// where review_status is set and the backend is not file.
	AutoLand *bool `yaml:"auto_land,omitempty"`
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

// DefaultCompactPoint is the context size at which Claude Code compacts a
// 1M-context model on its default window, used until a compaction of the
// model was recorded (see CompactPoint).
const DefaultCompactPoint = 367000

// rotateSetting resolves one rotation key: 1 to 100, with or without %, is
// that share of point; a larger number without % is a token count; off, false,
// no, 0 or 0% give 0; unset, and anything else (negative, a word, a share over
// 100%, a list, a map), gives share percent of point.
func rotateSetting(n yaml.Node, point, share int) int {
	if n.Kind == yaml.ScalarNode {
		v := strings.ToLower(strings.TrimSpace(n.Value))
		switch v {
		case "off", "false", "no", "0", "0%":
			return 0
		}
		num, percent := strings.CutSuffix(v, "%")
		if i, err := strconv.Atoi(num); err == nil && i > 0 {
			if i <= 100 {
				return point * i / 100
			}
			if !percent {
				return i
			}
		}
	}
	return point * share / 100
}

// RotateCeiling resolves session_rotate_at: the context size at which any
// session is told to hand off. 0 disables every rotation line.
func (c RepoConfig) RotateCeiling(point int) int {
	return rotateSetting(c.SessionRotateAt, point, 85)
}

// RotatePhaseLimit resolves session_rotate_at_phase: the context size from
// which the prepare and phase lines may appear. 0 disables those two lines.
func (c RepoConfig) RotatePhaseLimit(point int) int {
	return rotateSetting(c.SessionRotateAtPhase, point, 55)
}

// HandoffInAppOn resolves handoff_in_app: true for true, yes or on (any
// case), false for everything else, including no key and a value of another
// type.
func (c RepoConfig) HandoffInAppOn() bool {
	if c.HandoffInApp.Kind != yaml.ScalarNode || c.HandoffInApp.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(c.HandoffInApp.Value)) {
	case "true", "yes", "on":
		return true
	}
	return false
}

// HandoffChainOn resolves handoff_chain: true only for a plain on (any case).
// No key, off, a quoted value, another word or another type is off.
func (c RepoConfig) HandoffChainOn() bool {
	n := c.HandoffChain
	if n.Kind != yaml.ScalarNode || n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(n.Value), "on")
}

// The values of handoff_close.
const (
	HandoffCloseAlways = "always"
	HandoffCloseAsk    = "ask"
	HandoffCloseNever  = "never"
)

// HandoffCloseMode resolves handoff_close: always, ask or never (any case,
// plain scalar). No key, an empty value, a quoted value, another word or
// another type is always.
func (c RepoConfig) HandoffCloseMode() string {
	n := c.HandoffClose
	if n.Kind != yaml.ScalarNode || n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
		return HandoffCloseAlways
	}
	switch v := strings.ToLower(strings.TrimSpace(n.Value)); v {
	case HandoffCloseAsk, HandoffCloseNever:
		return v
	}
	return HandoffCloseAlways
}

// DefaultHandoffModel is the model a handoff names when handoff_model is unset.
const DefaultHandoffModel = "claude-sonnet-5-6"

// HandoffModelID resolves handoff_model: the id to name, or "" for off and
// inherit (any case). Unset, empty, quoted-odd, non-scalar or any value that
// is not one plain model id gives DefaultHandoffModel.
func (c RepoConfig) HandoffModelID() string {
	n := c.HandoffModel
	if n.Kind != yaml.ScalarNode {
		return DefaultHandoffModel
	}
	v := strings.TrimSpace(n.Value)
	switch strings.ToLower(v) {
	case "off", "inherit":
		return ""
	}
	if v == "" || len(v) > 100 {
		return DefaultHandoffModel
	}
	for _, r := range v {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._:/[]", r)
		if !ok {
			return DefaultHandoffModel
		}
	}
	return v
}

// HandoffEfforts are the efforts handoff_effort takes besides off.
var HandoffEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// HandoffEffortValue resolves handoff_effort: the effort to name, or "" for
// off, unset and any value that is not one of HandoffEfforts. Only a plain
// word from the list reaches a launch line.
func (c RepoConfig) HandoffEffortValue() string {
	n := c.HandoffEffort
	if n.Kind != yaml.ScalarNode {
		return ""
	}
	v := strings.TrimSpace(n.Value)
	for _, e := range HandoffEfforts {
		if v == e {
			return v
		}
	}
	return ""
}

// The values of apply_builder.
const (
	BuilderOff   = "off"
	BuilderPhase = "phase"
)

// ApplyBuilder resolves apply_builder: phase only when the key says so, else
// off.
func (c RepoConfig) ApplyBuilder() string {
	if c.BuilderKey.Kind == yaml.ScalarNode && strings.TrimSpace(c.BuilderKey.Value) == BuilderPhase {
		return BuilderPhase
	}
	return BuilderOff
}

// BuilderInherit is the apply_builder_model value that names no model, so the
// builder runs on the session's.
const BuilderInherit = "inherit"

// BuilderModels are the values of apply_builder_model, the default first. They
// are aliases: the tool that starts an agent takes no full model id.
var BuilderModels = []string{"sonnet", "opus", "haiku", BuilderInherit}

// ApplyBuilderModel resolves apply_builder_model: the alias the key holds, else
// the default.
func (c RepoConfig) ApplyBuilderModel() string {
	if v := strings.TrimSpace(c.BuilderModelKey.Value); c.BuilderModelKey.Kind == yaml.ScalarNode && slices.Contains(BuilderModels, v) {
		return v
	}
	return BuilderModels[0]
}

// loginRE is a GitHub login: letters and digits, with inner hyphens, and inner
// underscores for managed accounts.
var loginRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_-]*[A-Za-z0-9])?$`)

// maxLogin is the longest login GitHub allows.
const maxLogin = 39

// githubTokenRE is how a GitHub token starts. A token can otherwise pass for a
// login, and .sdd.yaml is committed.
var githubTokenRE = regexp.MustCompile(`(?i)^(gh[pousr]_|github_pat_)`)

func validLogin(v string) bool {
	return len(v) <= maxLogin && loginRE.MatchString(v) && !githubTokenRE.MatchString(v)
}

// PRAccount resolves pr_account: the login, or "" when the key is unset or
// does not hold one.
func (c RepoConfig) PRAccount() string {
	if c.PRAccountKey.Kind != yaml.ScalarNode || c.PRAccountKey.Tag == "!!null" || !validLogin(c.PRAccountKey.Value) {
		return ""
	}
	return c.PRAccountKey.Value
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
