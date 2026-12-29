package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// Tracker is the issue tracker a repository uses: the backend .sdd.yaml
// names (or the built-in file backend, or a host tracker), with its settings.
// Unstable until v1.
type Tracker struct {
	Root    string
	Backend string
	IssueTracker
	settings trackerSettings
	project  string
	others   map[string]IssueTracker
	own      *scopeRead        // the configured backend's place, once asked
	entries  map[int]scopeRead // places of unscoped tracker.previous entries
	guard    handEditCache
	bound    *pluginBound // the deadline of a hook's plugin runs
}

// OpenTracker resolves the repository's tracker. It validates the .sdd.yaml
// tracker block and the backend name but runs no plugin.
func OpenTracker(repoRoot string) (*Tracker, error) { return openTracker(repoRoot, nil) }

// openTracker is OpenTracker, with bound, when set, holding every plugin run
// of the tracker to it.
func openTracker(repoRoot string, bound *pluginBound) (*Tracker, error) {
	s, cfg, err := loadTrackerSettings(repoRoot)
	if err != nil {
		return nil, err
	}
	t := &Tracker{Root: repoRoot, Backend: s.Backend, settings: s, project: projectName(repoRoot, cfg), others: map[string]IssueTracker{}, bound: bound}
	impl, err := t.build(s.Backend, "", true)
	if err != nil {
		return nil, err
	}
	t.IssueTracker = impl
	if s.Rule != nil && s.Backend != fileBackendName {
		warnFileIssuesLeft(repoRoot, s.Rule)
	}
	return t, nil
}

func (t *Tracker) build(name, scope string, configured bool) (IssueTracker, error) {
	if configured && hostTracker != nil {
		return hostTracker, nil
	}
	// The file store is always here, whatever tracker.previous says about it.
	if name == fileBackendName {
		f := newFileTracker(t.Root)
		f.guard = t.checkHandEdit
		return f, nil
	}
	var config map[string]any
	timeout := t.settings.Timeout
	if configured {
		config = t.settings.Config
	} else if p, ok := t.previous(name, scope); ok {
		if p.Mode == MigrateNone {
			return nil, fmt.Errorf("tracker backend %s was left behind when this repo switched trackers (%s tracker.previous, mode none); its issues are not reachable from here", formatPlace(name, scope), RepoConfigFile)
		}
		config = p.Config
		if p.Timeout > 0 {
			timeout = p.Timeout
		}
	} else if scope != "" {
		if _, err := t.readScope(); name == t.Backend && err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("tracker backend %s is not a place %s knows (tracker.backend or tracker.previous)", formatPlace(name, scope), RepoConfigFile)
	}
	e, err := newExecTracker(name, config, time.Duration(timeout)*time.Second)
	if err != nil {
		return nil, err
	}
	e.guard = t.checkHandEdit
	if t.bound != nil {
		t.bound.hold(e)
	}
	if rule := t.settings.Rule; configured && rule != nil && rule.needsPlace() {
		e.resolve = func(e *execTracker) error { return resolveRulePlace(t.Root, rule, e) }
	}
	return e, nil
}

// formatPlace names a backend and, when set, its scope.
func formatPlace(backend, scope string) string {
	if scope != "" {
		return backend + "@" + scope
	}
	return backend
}

// OpenTrackerWith resolves a tracker from c instead of .sdd.yaml, for a
// backend the repository is about to switch to. Unstable until v1.
func OpenTrackerWith(repoRoot string, c TrackerConfig) (*Tracker, error) {
	s, err := validateTrackerConfig(c)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil, err
	}
	t := &Tracker{Root: repoRoot, Backend: s.Backend, settings: s, project: projectName(repoRoot, cfg), others: map[string]IssueTracker{}}
	if s.Backend == fileBackendName {
		t.IssueTracker = newFileTracker(repoRoot)
		return t, nil
	}
	impl, err := newExecTracker(s.Backend, s.Config, time.Duration(s.Timeout)*time.Second)
	if err != nil {
		return nil, err
	}
	t.IssueTracker = impl
	return t, nil
}

// For returns the tracker for backend's place scope, which may differ from
// the configured one (an issue ref such as file:sdd-abc in a repo that uses
// github, or github@o/r:15 after a move to another repository). An empty
// backend is the configured one; an empty scope is the place an unscoped ref
// means.
func (t *Tracker) For(backend, scope string) (IssueTracker, error) {
	if backend == "" {
		backend = t.Backend
	}
	if backend == t.Backend && (scope == "" || scope == t.Scope()) {
		return t.IssueTracker, nil
	}
	if err := checkBackendName(backend); err != nil {
		return nil, err
	}
	key := backend + "@" + scope
	if impl, ok := t.others[key]; ok {
		return impl, nil
	}
	impl, err := t.build(backend, scope, false)
	if err != nil {
		return nil, err
	}
	t.others[key] = impl
	return impl, nil
}

// Native returns the status_map entry for category, or "".
func (t *Tracker) Native(category string) string { return t.settings.StatusMap[category] }

// ReviewStatus returns the native status for a change awaiting merge, or ""
// when the review stage is off.
func (t *Tracker) ReviewStatus() string { return t.settings.ReviewStatus }

// AutoCard reports whether propose creates a card for a change with none.
func (t *Tracker) AutoCard() bool { return t.settings.AutoCard }

// Comments returns the archive comment mode: summary, minimal or off.
func (t *Tracker) Comments() string { return t.settings.Comments }

// Project returns the project name used in refs.
func (t *Tracker) Project() string { return t.project }

// Warnings reports malformed lines in the file backend's store.
func (t *Tracker) Warnings() []string {
	if f, ok := t.IssueTracker.(*fileTracker); ok {
		return f.Warnings()
	}
	return nil
}

// ParseIssueRef splits "<backend>:<id>"; a bare id uses defaultBackend.
func ParseIssueRef(ref, defaultBackend string) (backend, id string) {
	ref = strings.TrimSpace(ref)
	if i := strings.Index(ref, ":"); i > 0 && ValidBackendName(ref[:i]) && i < len(ref)-1 {
		return ref[:i], ref[i+1:]
	}
	return defaultBackend, ref
}

func projectName(repoRoot string, cfg RepoConfig) string {
	if p := strings.TrimSpace(cfg.Project); p != "" {
		return p
	}
	if DefaultProject != "" {
		return DefaultProject
	}
	abs, err := filepath.Abs(repoRoot)
	if err != nil {
		return filepath.Base(repoRoot)
	}
	return filepath.Base(abs)
}

// CheckTracker runs the conformance checks against backend ("" = configured).
// The file backend is checked on a temporary copy. Other backends are only
// read unless allowWrites is set.
func CheckTracker(repoRoot, backend string, allowWrites bool) ([]CheckResult, error) {
	return checkTracker(repoRoot, backend, allowWrites, false)
}

// CheckTrackerReadOnly is CheckTracker that never writes, on any backend: the
// file backend does not even get its temporary copy written to. It reports
// capabilities and list_issues, and a `read-only` line saying so.
func CheckTrackerReadOnly(repoRoot, backend string) ([]CheckResult, error) {
	res, err := checkTracker(repoRoot, backend, false, true)
	if err != nil {
		return nil, err
	}
	return append(res, CheckResult{Op: "read-only", OK: true, Detail: "no issue was created, updated or transitioned"}), nil
}

func checkTracker(repoRoot, backend string, allowWrites, readOnly bool) ([]CheckResult, error) {
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return nil, err
	}
	if backend == "" {
		backend = t.Backend
	}
	// Report a hand-edited block itself, not the creates it would refuse.
	if allowWrites {
		if err := t.checkHandEdit(); err != nil {
			return nil, err
		}
	}
	var impl IssueTracker
	if backend == fileBackendName && readOnly && (hostTracker == nil || backend != t.Backend) {
		// Read-only: no temporary copy at all; the checks only read the file.
		impl = newFileTracker(repoRoot)
	} else if backend == fileBackendName && (hostTracker == nil || backend != t.Backend) {
		tmp, err := os.MkdirTemp("", "qrtx-tracker-check-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		if raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(IssuesFile))); err == nil {
			dst := filepath.Join(tmp, filepath.FromSlash(IssuesFile))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(dst, raw, 0o644); err != nil {
				return nil, err
			}
		}
		impl = newFileTracker(tmp)
		allowWrites = !readOnly
	} else if impl, err = t.For(backend, ""); err != nil {
		return nil, err
	}
	// A plugin backend gets the retried create 10s later, as an outbox retry
	// on a later command would; hosted lists lag behind a new issue.
	delay := time.Duration(0)
	if _, ok := impl.(*execTracker); ok {
		delay = checkRetryDelay
		if d, err := time.ParseDuration(os.Getenv("QRTX_CHECK_RETRY_DELAY")); err == nil {
			delay = d
		}
	}
	results := tracker.ConformanceWith(impl, allowWrites, delay)
	// The review status is only meaningful on the configured, hosted backend.
	if status := t.ReviewStatus(); status != "" && backend == t.Backend && backend != fileBackendName {
		results = append(results, checkReviewStatus(impl, status, allowWrites))
	}
	return results, nil
}

// checkRetryDelay is how long `tracker check` waits before retrying a create
// against a plugin backend. Tests shorten it.
var checkRetryDelay = 10 * time.Second

const maxBacklog = 20

// maxBacklogDescRunes caps each backlog issue's description in propose-context.
// The backlog is the same for every change and was most of the output; the full
// text stays one `tracker get` away.
const maxBacklogDescRunes = 160

// proposeTracker opens the repository's tracker for propose-context, with
// plugin calls capped at 10s. A repo with no tracker block and no issues file
// has no tracker and gets no warning.
func proposeTracker(repoRoot string) (*Tracker, string) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil, ""
	}
	if strings.TrimSpace(cfg.Tracker.Backend) == "" && hostTracker == nil {
		rule, err := ruleFor(repoRoot)
		if err != nil {
			return nil, "tracker: " + err.Error()
		}
		if rule == nil {
			if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(IssuesFile))); err != nil {
				return nil, ""
			}
		}
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return nil, "tracker: " + err.Error()
	}
	if e, ok := t.IssueTracker.(*execTracker); ok && e.timeout > proposeTrackerBudget {
		e.timeout = proposeTrackerBudget
	}
	return t, ""
}

// proposeTrackerBudget bounds propose-context's tracker reads.
const proposeTrackerBudget = 10 * time.Second

// proposeBacklog lists open issues for propose-context, without the ones the
// change slug links itself. A card another active change links keeps no
// description and is mapped to that change's slug in the second result. A repo
// with no tracker block and no issues file has no backlog and gets no warning.
func proposeBacklog(repoRoot, slug string) ([]Issue, map[string]string, string) {
	t, warn := proposeTracker(repoRoot)
	if t == nil {
		return nil, nil, warn
	}
	own, others := linkedRefs(repoRoot, slug, t)
	// The change's own cards are dropped before the cap, so ask for that many more.
	list, err := listWithoutPhases(t.IssueTracker, IssueFilter{Categories: []string{CategoryBacklog, CategoryUnstarted, CategoryStarted}, Limit: maxBacklog + len(own)})
	if err != nil {
		return nil, nil, "tracker backlog unavailable: " + err.Error()
	}
	list = slices.DeleteFunc(list, func(is Issue) bool { return own[t.Ref(t.Backend, "", is.ID)] })
	if len(list) > maxBacklog {
		list = list[:maxBacklog]
	}
	var linked map[string]string
	for i := range list {
		list[i].Description = truncateRunes(strings.TrimSpace(list[i].Description), maxBacklogDescRunes)
		if by := others[t.Ref(t.Backend, "", list[i].ID)]; by != "" {
			if linked == nil {
				linked = map[string]string{}
			}
			linked[list[i].ID] = by
			list[i].Description = ""
		}
		// Bookkeeping the propose agent does not read. Every one is optional in
		// the issue schema, so the output still validates; `tracker get` has them.
		list[i].URL = ""
		list[i].ClientRef = ""
		list[i].UpdatedAt = ""
		list[i].Refs = nil
		list[i].Extra = nil
		list[i].AssigneeIDs = nil
	}
	return list, linked, ""
}

// linkedRefs is the refs, as t prints them, that the change slug links, and
// those the other active changes link, each mapped to the first such change.
// A manifest or a ref that cannot be read links nothing.
func linkedRefs(repoRoot, slug string, t *Tracker) (own map[string]bool, others map[string]string) {
	own, others = map[string]bool{}, map[string]string{}
	slugs, _ := ListChanges(repoRoot)
	for _, s := range slugs {
		man, err := ParseChangeFile(repoRoot, s)
		if err != nil {
			continue
		}
		for _, ref := range man.Issues {
			r, err := t.ResolveRef(ref)
			if err != nil {
				continue
			}
			full := t.Ref(r.Backend, r.Scope, r.ID)
			switch {
			case s == slug:
				own[full] = true
			case others[full] == "":
				others[full] = s
			}
		}
	}
	return own, others
}

// orderOverlaps sets GoesFirst on each overlap whose changes link issues that
// are related by blocks: A blocks B puts the change linking A first. It reads
// each linked issue once with GetIssue, under the same 10s budget as
// proposeBacklog, and returns a warning instead when the tracker fails or the
// budget runs out. Links live on issues, not in manifests.
func orderOverlaps(repoRoot, slug string, mine []string, overlaps []PackageOverlap) string {
	theirs := map[string][]string{}
	need := false
	for _, o := range overlaps {
		man, err := ParseChangeFile(repoRoot, o.OtherSlug)
		if err != nil || len(man.Issues) == 0 || len(mine) == 0 {
			continue
		}
		theirs[o.OtherSlug] = man.Issues
		need = true
	}
	if !need {
		return ""
	}
	t, warn := proposeTracker(repoRoot)
	if t == nil {
		if warn == "" {
			return ""
		}
		return "order between overlapping changes not checked: " + warn
	}
	deadline := time.Now().Add(proposeTrackerBudget)
	cache := map[string]Issue{}
	norm := func(ref string) (r IssueRef, full string, err error) {
		if r, err = t.ResolveRef(ref); err != nil {
			return r, strings.TrimSpace(ref), err
		}
		return r, t.Ref(r.Backend, r.Scope, r.ID), nil
	}
	get := func(ref string) (Issue, error) {
		r, full, err := norm(ref)
		if err != nil {
			return Issue{}, nil // a ref that names no known place links nothing
		}
		if is, ok := cache[full]; ok {
			return is, nil
		}
		if time.Now().After(deadline) {
			return Issue{}, fmt.Errorf("timed out after %s", proposeTrackerBudget)
		}
		impl, err := t.For(r.Backend, r.Scope)
		if err != nil {
			return Issue{}, err
		}
		is, err := impl.GetIssue(r.ID)
		if adapterCode(err) == ErrCodeNotFound {
			err = nil // a stale ref in a manifest links nothing
		}
		if err != nil {
			return Issue{}, err
		}
		cache[full] = is
		return is, nil
	}
	blocks := func(from, to string) (bool, error) {
		is, err := get(from)
		if err != nil {
			return false, err
		}
		r, _, err := norm(from)
		if err != nil {
			return false, nil
		}
		_, want, _ := norm(to)
		for _, l := range is.Links {
			// A link joins issues of one place.
			b, id := ParseIssueRef(l.ID, r.Backend)
			if l.Type == "blocks" && t.Ref(b, r.Scope, id) == want {
				return true, nil
			}
		}
		return false, nil
	}
	for i, o := range overlaps {
		var firsts []string
		for _, a := range theirs[o.OtherSlug] {
			for _, b := range mine {
				_, fa, _ := norm(a)
				_, fb, _ := norm(b)
				ok, err := blocks(a, b)
				if err != nil {
					return "order between overlapping changes not checked: tracker unavailable: " + err.Error()
				}
				if ok {
					firsts = append(firsts, fmt.Sprintf("%s (%s blocks %s)", o.OtherSlug, fa, fb))
				}
				ok, err = blocks(b, a)
				if err != nil {
					return "order between overlapping changes not checked: tracker unavailable: " + err.Error()
				}
				if ok {
					firsts = append(firsts, fmt.Sprintf("%s (%s blocks %s)", slug, fb, fa))
				}
			}
		}
		overlaps[i].GoesFirst = strings.Join(firsts, "; ")
		overlaps[i].Unordered = len(firsts) == 0 && len(theirs[o.OtherSlug]) > 0
	}
	return ""
}
