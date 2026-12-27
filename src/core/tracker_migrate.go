package qrtx

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Migration modes for a switch to another tracker backend. Unstable until v1.
const (
	MigrateCopy = "copy"
	MigrateKeep = "keep"
	MigrateNone = "none"
)

// Migration scopes for a copy.
const (
	MigrateScopeOpen = "open"
	MigrateScopeAll  = "all"
)

// MovesFile records issues copied between backends, repository-relative. Its
// records are only ever appended and are read as a set, so a union merge is
// safe (it is marked merge=union in .gitattributes).
const MovesFile = "sdd/tracker-moves.jsonl"

// moveRecord is one line of MovesFile. Kind is attempt (before a create),
// move (after it), final (after the switch) or abandon (a copy given up).
// FromScope and ToScope are the places copied between, when the backends name
// them; Old and New then carry them as <backend>@<scope>:<id>.
type moveRecord struct {
	Kind string `json:"kind"`
	Copy string `json:"copy"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
	At   string `json:"at,omitempty"`

	FromScope string `json:"from_scope,omitempty"`
	ToScope   string `json:"to_scope,omitempty"`
}

func movesPath(repoRoot string) string { return filepath.Join(repoRoot, filepath.FromSlash(MovesFile)) }

func readMoves(repoRoot string) ([]moveRecord, error) {
	f, err := os.Open(movesPath(repoRoot))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []moveRecord
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || seen[string(line)] {
			continue
		}
		seen[string(line)] = true
		var r moveRecord
		if json.Unmarshal(line, &r) == nil && r.Kind != "" && r.Copy != "" {
			out = append(out, r)
		}
	}
	return out, sc.Err()
}

func appendMove(repoRoot string, r moveRecord) error {
	if r.At == "" {
		r.At = time.Now().UTC().Format(time.RFC3339Nano)
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := requireRepoRoot(repoRoot); err != nil {
		return err
	}
	path := movesPath(repoRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// copyState summarises the records of one copy id.
type copyState struct {
	id, from, to     string
	fromScope        string
	toScope          string
	final, abandoned bool
	attempted        map[string]bool
	moved            map[string]string
	firstAt, lastAt  string
}

func copyStates(recs []moveRecord) map[string]*copyState {
	out := map[string]*copyState{}
	for _, r := range recs {
		c := out[r.Copy]
		if c == nil {
			c = &copyState{id: r.Copy, attempted: map[string]bool{}, moved: map[string]string{}, firstAt: r.At}
			out[r.Copy] = c
		}
		if r.From != "" {
			c.from = r.From
		}
		if r.To != "" {
			c.to = r.To
		}
		if r.FromScope != "" {
			c.fromScope = r.FromScope
		}
		if r.ToScope != "" {
			c.toScope = r.ToScope
		}
		if r.At < c.firstAt || c.firstAt == "" {
			c.firstAt = r.At
		}
		if r.At > c.lastAt {
			c.lastAt = r.At
		}
		switch r.Kind {
		case "attempt":
			c.attempted[r.Old] = true
		case "move":
			if _, ok := c.moved[r.Old]; !ok {
				c.moved[r.Old] = r.New
			}
		case "final":
			c.final = true
		case "abandon":
			c.abandoned = true
		}
	}
	return out
}

// samePlaceScope reports whether a record's scope may stand for scope: a
// record without one predates places and matches any.
func samePlaceScope(recorded, scope string) bool { return recorded == "" || recorded == scope }

// unfinishedCopy returns the newest copy between the two places that is
// neither final nor abandoned.
func unfinishedCopy(repoRoot, from, fromScope, to, toScope string) (*copyState, error) {
	recs, err := readMoves(repoRoot)
	if err != nil {
		return nil, err
	}
	var best *copyState
	for _, c := range copyStates(recs) {
		if c.from == from && c.to == to && samePlaceScope(c.fromScope, fromScope) && samePlaceScope(c.toScope, toScope) &&
			!c.final && !c.abandoned && (best == nil || c.lastAt > best.lastAt) {
			best = c
		}
	}
	return best, nil
}

// copiesNameScopes reports whether an unfinished copy from→to names the place
// it copies to.
func copiesNameScopes(repoRoot, from, to string) bool {
	recs, err := readMoves(repoRoot)
	if err != nil {
		return false
	}
	for _, c := range copyStates(recs) {
		if c.from == from && c.to == to && c.toScope != "" && !c.final && !c.abandoned {
			return true
		}
	}
	return false
}

// unfinishedAfterSwitch returns the unfinished copy whose target the tracker
// block cur already names: tracker.previous ends with its source in mode copy,
// so only the final record is missing.
func unfinishedAfterSwitch(repoRoot string, cur TrackerConfig) (*copyState, PreviousTracker) {
	if len(cur.Previous) == 0 {
		return nil, PreviousTracker{}
	}
	last := cur.Previous[len(cur.Previous)-1]
	if last.Mode != MigrateCopy {
		return nil, last
	}
	recs, err := readMoves(repoRoot)
	if err != nil {
		return nil, last
	}
	to := backendName(cur)
	var toScope *string
	var best *copyState
	for _, c := range copyStates(recs) {
		if c.final || c.abandoned || c.to != to || c.from != strings.TrimSpace(last.Backend) || !samePlaceScope(c.fromScope, last.Scope) {
			continue
		}
		if c.toScope != "" {
			if toScope == nil {
				s, _ := placeOf(repoRoot, cur)
				toScope = &s
			}
			if c.toScope != *toScope {
				continue
			}
		}
		if best == nil || c.lastAt > best.lastAt {
			best = c
		}
	}
	return best, last
}

// backendName is the backend a tracker block names.
func backendName(c TrackerConfig) string {
	if b := strings.TrimSpace(c.Backend); b != "" {
		return b
	}
	return fileBackendName
}

// placeOf asks the plugin of c for its scope.
func placeOf(repoRoot string, c TrackerConfig) (string, error) {
	t, err := OpenTrackerWith(repoRoot, c)
	if err != nil {
		return "", err
	}
	return t.readScope()
}

// ResolveMovedRef follows final, unabandoned moves for ref, skipping moves
// whose old place is the current one of backend current (the repo switched
// back), and returns the ref it ends at. Chains are followed; a cycle stops at
// the last new ref. Unstable until v1.
func ResolveMovedRef(repoRoot, ref, current string) string {
	s, cfg, err := loadTrackerSettings(repoRoot)
	if err != nil {
		s = trackerSettings{Backend: current}
	}
	t := &Tracker{Root: repoRoot, Backend: current, settings: s, project: projectName(repoRoot, cfg), others: map[string]IssueTracker{}}
	if current == s.Backend {
		if impl, err := t.build(current, "", true); err == nil {
			t.IssueTracker = impl
		}
	}
	if refBackend(ref, "") == "" {
		return ref
	}
	r, err := t.parseRef(ref)
	if err != nil {
		return ref
	}
	moved := t.followMoves(r)
	if moved == r {
		return ref
	}
	return t.Ref(moved.Backend, moved.Scope, moved.ID)
}

// recordedRef reads a ref as a move record of backend's place scope wrote it.
func recordedRef(ref, backend, scope string) IssueRef {
	if scope != "" {
		if id, ok := strings.CutPrefix(ref, formatRef(backend, scope, "")); ok {
			return IssueRef{Backend: backend, Scope: scope, ID: id}
		}
	}
	b, id := ParseIssueRef(ref, backend)
	return IssueRef{Backend: b, ID: id}
}

// followMoves follows the moves of MovesFile from r. It asks a plugin for a
// scope only when a record names one.
func (t *Tracker) followMoves(r IssueRef) IssueRef {
	recs, err := readMoves(t.Root)
	if err != nil || len(recs) == 0 {
		return r
	}
	next := map[string]IssueRef{}
	scoped := map[string]bool{} // backends with a record naming its source place
	states := copyStates(recs)
	ids := make([]string, 0, len(states))
	for id := range states {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return states[ids[i]].firstAt < states[ids[j]].firstAt })
	isCurrent := func(backend, scope string) bool {
		return backend == t.Backend && (scope == "" || scope == t.Scope())
	}
	healed := finishedBySwitch(t.Root, t.Backend)
	for _, id := range ids {
		c := states[id]
		if c.abandoned || isCurrent(c.from, c.fromScope) {
			continue
		}
		if !c.final && !(healed != nil && c.from == strings.TrimSpace(healed.Backend) && samePlaceScope(c.fromScope, healed.Scope) && isCurrent(c.to, c.toScope)) {
			continue
		}
		for old, nw := range c.moved {
			from := recordedRef(old, c.from, c.fromScope)
			key := formatRef(from.Backend, from.Scope, from.ID)
			if _, ok := next[key]; !ok {
				next[key] = recordedRef(nw, c.to, c.toScope)
				if from.Scope != "" {
					scoped[from.Backend] = true
				}
			}
		}
	}
	if len(next) == 0 {
		return r
	}
	seen := map[string]bool{}
	for {
		if isCurrent(r.Backend, r.Scope) {
			return t.normalizeRef(r)
		}
		seen[formatRef(r.Backend, r.Scope, r.ID)] = true
		var n IssueRef
		ok := false
		if r.Scope == "" && scoped[r.Backend] {
			if s := t.unscopedPlace(r.Backend); s != "" {
				n, ok = next[formatRef(r.Backend, s, r.ID)]
			}
		}
		if !ok {
			n, ok = next[formatRef(r.Backend, r.Scope, r.ID)]
		}
		if !ok || seen[formatRef(n.Backend, n.Scope, n.ID)] {
			return t.normalizeRef(r)
		}
		r = n
	}
}

// finishedBySwitch returns the tracker.previous entry whose copy to current
// completed the switch: the newest one, in mode copy. A copy whose final record
// was lost (a crash right after the switch) still counts as final.
func finishedBySwitch(repoRoot, current string) *PreviousTracker {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil || backendName(cfg.Tracker) != current || len(cfg.Tracker.Previous) == 0 {
		return nil
	}
	if last := cfg.Tracker.Previous[len(cfg.Tracker.Previous)-1]; last.Mode == MigrateCopy {
		return &last
	}
	return nil
}

// ResolveRef parses ref with t's backend as default and follows moves. It fails
// for a scoped ref whose scope t does not know.
func (t *Tracker) ResolveRef(ref string) (IssueRef, error) {
	r, err := t.parseRef(ref)
	if err != nil {
		return r, err
	}
	return t.followMoves(r), nil
}

// SwitchReport is what a switch to another backend would leave behind.
type SwitchReport struct {
	// Switch is true when the backend or its place changes and the old one
	// holds issues or queued writes.
	Switch bool
	From   TrackerConfig
	To     string
	Open   int
	Total  int
	Queued int
	// Unreachable is set when the old backend could not be read (network,
	// timeout, 5xx, not found, or no plugin); only keep and none are offered.
	Unreachable error
	// Auth is set when the old backend refused its credentials.
	Auth error
	// Host is true when a host tracker replaces .sdd.yaml's backend.
	Host bool
	// Resume is the unfinished copy for this pair, if any.
	Resume string
	// FromScope and ToScope are the old and new places, "" when the plugin
	// names none or it could not be read.
	FromScope string
	ToScope   string
	// SamePlace is true when next reaches the place From reaches.
	SamePlace bool
	// ScopeErr is why a place could not be read; a changed config is then
	// treated as a move.
	ScopeErr error
	// fromScopeErr is set when the old place could not be read.
	fromScopeErr error
	// block is the tracker block as it stood.
	block TrackerConfig
	// written is true when the block already names the target of the copy being
	// resumed.
	written bool
	issues  []Issue
}

// FromBackend is the old backend's name.
func (r SwitchReport) FromBackend() string {
	if b := strings.TrimSpace(r.From.Backend); b != "" {
		return b
	}
	return fileBackendName
}

// FromPlace names the old place: the backend, with its scope for a move within
// one backend.
func (r SwitchReport) FromPlace() string {
	if r.FromBackend() == r.To {
		return formatPlace(r.To, r.FromScope)
	}
	return r.FromBackend()
}

// ToPlace names the new place, as FromPlace does the old one.
func (r SwitchReport) ToPlace() string {
	if r.FromBackend() == r.To {
		return formatPlace(r.To, r.ToScope)
	}
	return r.To
}

// Carry returns next with the settings of the existing block that survive the
// setup: comments and timeout while the backend stays, status_map only while
// the place stays too. A value next already sets wins.
func (r SwitchReport) Carry(next TrackerConfig) TrackerConfig {
	// The auto_land switch survives a change of backend too.
	if next.AutoLand == nil {
		next.AutoLand = r.block.AutoLand
	}
	if r.Host || backendName(r.block) != r.To {
		return next
	}
	if next.Comments == "" {
		next.Comments = r.block.Comments
	}
	if next.Timeout == 0 {
		next.Timeout = r.block.Timeout
	}
	if next.ReviewStatus == "" && r.SamePlace {
		next.ReviewStatus = r.block.ReviewStatus
	}
	if next.AutoCard == nil {
		next.AutoCard = r.block.AutoCard
	}
	if next.StatusMap == nil && r.SamePlace {
		next.StatusMap = r.block.StatusMap
	}
	return next
}

// Refuse says why the switch cannot be made, in any mode. Within one backend,
// an old place whose scope cannot be read cannot be named by refs or queued
// writes, so anything that refers to it stops the move: after it they would
// mean the new place.
func (r SwitchReport) Refuse(repoRoot string) error {
	if r.FromBackend() != r.To || r.fromScopeErr == nil {
		return nil
	}
	what := ""
	switch {
	case r.Queued > 0:
		what = fmt.Sprintf("%d queued writes refer to it (see `%s tracker outbox`)", r.Queued, CLIName)
	case plansRefer(repoRoot, r.To):
		what = "active plans refer to its issues"
	default:
		return nil
	}
	return fmt.Errorf("tracker migrate: no move was made, in any mode: the old %s place cannot be read (%v) and %s; fix its config or credentials, or remove what refers to it, then run %s tracker setup again", r.To, r.fromScopeErr, what, CLIName)
}

// DetectSwitch compares the configured tracker with next. It reads the old
// backend and the shared outbox but writes nothing. Unstable until v1.
func DetectSwitch(repoRoot string, next TrackerConfig) (SwitchReport, error) {
	rep := SwitchReport{To: strings.TrimSpace(next.Backend)}
	if rep.To == "" {
		rep.To = fileBackendName
	}
	if hostTracker != nil {
		rep.Host = true
		return rep, nil
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return rep, err
	}
	rep.From, rep.block = cfg.Tracker, cfg.Tracker
	// After a hand edit the switch is from the place setup last applied.
	applied := cfg.Tracker.Applied
	if applied != nil && detectHandEdit(repoRoot) != nil {
		rep.From = appliedConfig(cfg.Tracker)
	}
	from := rep.FromBackend()
	if from == rep.To && sameConfig(rep.From.Config, next.Config) {
		rep.SamePlace = true
		c, prev := unfinishedAfterSwitch(repoRoot, rep.block)
		if c == nil || backendName(rep.block) != rep.To || !sameConfig(rep.block.Config, next.Config) {
			return rep, nil
		}
		rep.From = TrackerConfig{Backend: prev.Backend, Config: prev.Config, StatusMap: prev.StatusMap, Timeout: prev.Timeout, Previous: cfg.Tracker.Previous}
		rep.Resume, rep.written = c.id, true
		rep.FromScope, rep.ToScope = c.fromScope, c.toScope
		return rep.readOld(repoRoot, rep.FromBackend())
	}
	rep.FromScope, rep.fromScopeErr = placeOf(repoRoot, rep.From)
	if rep.fromScopeErr != nil && applied != nil && applied.Scope != "" && applied.Backend == from && sameConfig(applied.Config, rep.From.Config) {
		rep.FromScope, rep.fromScopeErr = applied.Scope, nil
	}
	// The target is asked for its scope only when the answer decides something:
	// a move within one backend, or which unfinished copy this resumes.
	var toErr error
	if from == rep.To || copiesNameScopes(repoRoot, from, rep.To) {
		rep.ToScope, toErr = placeOf(repoRoot, next)
	}
	if from == rep.To {
		if rep.fromScopeErr == nil && toErr == nil && rep.FromScope == rep.ToScope {
			rep.SamePlace = true
			if c, prev := unfinishedAfterSwitch(repoRoot, rep.block); c != nil {
				rep.From = TrackerConfig{Backend: prev.Backend, Config: prev.Config, StatusMap: prev.StatusMap, Timeout: prev.Timeout, Previous: cfg.Tracker.Previous}
				rep.Resume, rep.written = c.id, true
				rep.FromScope = c.fromScope
				return rep.readOld(repoRoot, rep.FromBackend())
			}
			return rep, nil
		}
		if rep.ScopeErr = toErr; rep.ScopeErr == nil {
			rep.ScopeErr = rep.fromScopeErr
		}
	}
	if c, err := unfinishedCopy(repoRoot, from, rep.FromScope, rep.To, rep.ToScope); err == nil && c != nil {
		rep.Resume = c.id
	}
	return rep.readOld(repoRoot, from)
}

// readOld counts what the switch would leave behind in the old place.
func (r SwitchReport) readOld(repoRoot, from string) (SwitchReport, error) {
	r.Queued = len(queuedFor(repoRoot, from, r.FromScope))
	if r.written {
		r.Queued = 0 // writes for a place already switched away from stay queued
	}
	old, err := OpenTrackerWith(repoRoot, r.From)
	if err == nil {
		r.issues, err = old.ListIssues(IssueFilter{})
	}
	switch {
	case err == nil:
		for _, is := range r.issues {
			r.Total++
			if OpenCategory(is.Status.Category) {
				r.Open++
			}
		}
	case adapterCode(err) == ErrCodeAuth:
		r.Auth = err
	default:
		r.Unreachable = err
	}
	r.Switch = r.Total > 0 || r.Queued > 0 || r.Unreachable != nil || r.Auth != nil || r.Resume != ""
	if r.Unreachable != nil && r.Queued == 0 && !plansRefer(repoRoot, from) {
		r.Switch = false
	}
	return r, nil
}

// queuedFor lists the outbox entries for backend's place scope queued by any
// worktree of repoRoot's repository. An entry without a scope, or an unknown
// scope, matches the whole backend.
func queuedFor(repoRoot, backend, scope string) []OutboxEntry {
	entries, err := readOutbox(outboxPath(repoRoot))
	if err != nil {
		return nil
	}
	roots := repoRoots(repoRoot)
	var out []OutboxEntry
	for _, e := range entries {
		if e.Backend == backend && (scope == "" || samePlaceScope(e.Scope, scope)) && roots[e.RepoRoot] {
			out = append(out, e)
		}
	}
	return out
}

// repoRoots are the roots under which any worktree of repoRoot's repository
// queues writes.
func repoRoots(repoRoot string) map[string]bool {
	roots := map[string]bool{canonicalRoot(repoRoot): true}
	if rel, err := filepath.Rel(gitToplevel(repoRoot), canonicalRoot(repoRoot)); err == nil {
		for _, wt := range worktreesOf(repoRoot) {
			roots[canonicalRoot(filepath.Join(wt.Path, rel))] = true
		}
	}
	return roots
}

// stampOutbox gives backend's queued entries that name no place the scope they
// were queued for, before the tracker block stops naming it.
func stampOutbox(repoRoot, backend, scope string) error {
	if scope == "" || len(queuedFor(repoRoot, backend, scope)) == 0 {
		return nil
	}
	roots := repoRoots(repoRoot)
	return withStateLock(repoRoot, "outbox", func() error {
		path := outboxPath(repoRoot)
		have, err := readOutbox(path)
		if err != nil {
			return err
		}
		for i, e := range have {
			if e.Backend == backend && e.Scope == "" && roots[e.RepoRoot] {
				have[i].Scope = scope
			}
		}
		return writeOutbox(path, have)
	})
}

// plansRefer reports whether an active plan in this worktree refers to an
// issue on backend.
func plansRefer(repoRoot, backend string) bool {
	slugs, _ := ListChanges(repoRoot)
	for _, slug := range slugs {
		man, err := readChangeManifest(repoRoot, slug)
		if err != nil {
			continue
		}
		for _, r := range man.Issues {
			if refBackend(r, backend) == backend {
				return true
			}
		}
	}
	return false
}

func readChangeManifest(repoRoot, slug string) (*ChangeManifest, error) {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return nil, err
	}
	return ParseChangeMarkdown(string(raw), changeFilePath(repoRoot, slug))
}

// rewritePlanRefs rewrites the issues: list of every active plan in this
// worktree through fn and returns the slugs it changed.
func rewritePlanRefs(repoRoot string, fn func(ref string) string) ([]string, error) {
	slugs, err := ListChanges(repoRoot)
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, slug := range slugs {
		path := changeFilePath(repoRoot, slug)
		raw, err := os.ReadFile(path)
		if err != nil {
			return changed, err
		}
		man, err := ParseChangeMarkdown(string(raw), path)
		if err != nil || len(man.Issues) == 0 {
			continue
		}
		refs := make([]string, len(man.Issues))
		diff := false
		for i, r := range man.Issues {
			refs[i] = fn(r)
			diff = diff || refs[i] != r
		}
		if !diff {
			continue
		}
		text, err := setManifestIssues(string(raw), refs)
		if err != nil {
			return changed, fmt.Errorf("%s: %w", slug, err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return changed, err
		}
		changed = append(changed, slug)
	}
	return changed, nil
}

// QualifyBareRefs rewrites bare refs in this worktree's active plans to
// <backend>:<id>. Unstable until v1.
func QualifyBareRefs(repoRoot, backend string) ([]string, error) {
	return rewritePlanRefs(repoRoot, func(ref string) string {
		if refBackend(ref, "") == "" {
			_, id := ParseIssueRef(ref, "")
			return formatRef(backend, "", id)
		}
		return ref
	})
}

// MigrateOptions says how to switch to Next.
type MigrateOptions struct {
	Next  TrackerConfig
	Mode  string // copy, keep or none
	Scope string // open (default) or all, for copy
	// Resume continues the unfinished copy in the report; false with an
	// unfinished copy abandons it.
	Resume bool
	Out    io.Writer
}

// MigrateResult reports a switch.
type MigrateResult struct {
	Copied       int
	Skipped      int
	DroppedLinks []string
	// UnsetParents lists the parents of copied issues that were not set.
	UnsetParents []string
	LeftBehind   []Issue
	Plans        []string
	// SamePlace is true when the new place turned out to be the old one once it
	// could be read: nothing moved and only the tracker block was written.
	SamePlace bool
}

// Migrate switches the repository to opts.Next from the place in rep,
// copying, keeping or leaving the old issues, and writes the new tracker
// block last. Unstable until v1.
func Migrate(repoRoot string, rep SwitchReport, opts MigrateOptions) (MigrateResult, error) {
	var res MigrateResult
	from := rep.FromBackend()
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	// Every refusal comes before the first write.
	var to *Tracker
	switch opts.Mode {
	case MigrateKeep, MigrateNone:
	case MigrateCopy:
		if rep.Unreachable != nil || rep.Auth != nil {
			return res, fmt.Errorf("tracker migrate: copy needs the old backend %s, which could not be read; choose keep or none", from)
		}
		if q := queuedFor(repoRoot, from, rep.FromScope); len(q) > 0 && !rep.written {
			return res, fmt.Errorf("tracker migrate: %d queued writes for %s must be sent or dropped first; see %s tracker outbox", len(q), from, CLIName)
		}
		var err error
		if to, err = OpenTrackerWith(repoRoot, opts.Next); err != nil {
			return res, err
		}
		if to.Backend != fileBackendName {
			if _, err := FindPlugin(to.Backend); err != nil {
				return res, err
			}
		}
	default:
		return res, fmt.Errorf("tracker migrate: mode %q is not copy, keep or none", opts.Mode)
	}
	// The new place may be readable only now that its credentials are bound.
	var toScope string
	var toErr error
	if to != nil {
		toScope, toErr = to.readScope()
	} else if from == rep.To {
		toScope, toErr = placeOf(repoRoot, opts.Next)
	}
	within := from == rep.To
	if within && !rep.written {
		if rep.fromScopeErr == nil && toErr == nil && toScope == rep.FromScope {
			next := opts.Next
			if next.StatusMap == nil {
				next.StatusMap = rep.block.StatusMap
			}
			_, err := SetTrackerConfig(repoRoot, next)
			res.SamePlace = true
			return res, err
		}
		if err := rep.Refuse(repoRoot); err != nil {
			return res, err
		}
		if opts.Mode == MigrateCopy && toErr != nil {
			return res, fmt.Errorf("tracker migrate: copy needs the new %s place, which could not be read: %w", rep.To, toErr)
		}
	}
	if rep.Resume != "" && !(opts.Mode == MigrateCopy && opts.Resume) {
		if err := appendMove(repoRoot, moveRecord{Kind: "abandon", Copy: rep.Resume, From: from, To: rep.To}); err != nil {
			return res, err
		}
		rep.Resume = ""
	}
	if !rep.written {
		qualified, err := QualifyBareRefs(repoRoot, from)
		if err != nil {
			return res, err
		}
		res.Plans = qualified
	}
	prev := PreviousTracker{Backend: from, Scope: rep.FromScope, Config: rep.From.Config, StatusMap: rep.From.StatusMap, Timeout: rep.From.Timeout, Mode: opts.Mode}
	var copied *copyRun
	switch opts.Mode {
	case MigrateNone:
		for _, is := range rep.issues {
			if OpenCategory(is.Status.Category) {
				res.LeftBehind = append(res.LeftBehind, is)
			}
		}
	case MigrateCopy:
		var err error
		if copied, err = copyIssues(repoRoot, rep, to, toScope, opts, &res); err != nil {
			return res, err
		}
	}
	// Within one backend an unscoped ref is about to mean the new place, so
	// refs to the old one are scoped first. A copy then points them at the
	// copies; both rewrites can be repeated.
	if within && !rep.written {
		plans, err := rewritePlanRefs(repoRoot, func(ref string) string {
			if _, _, scoped := splitScopedRef(ref); scoped || rep.FromScope == "" || refBackend(ref, "") != from {
				return ref
			}
			_, id := ParseIssueRef(ref, "")
			return formatRef(from, rep.FromScope, id)
		})
		if err != nil {
			return res, err
		}
		res.Plans = appendPlans(res.Plans, plans)
	}
	if !rep.written {
		if err := stampOutbox(repoRoot, from, rep.FromScope); err != nil {
			return res, err
		}
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return res, err
	}
	next := opts.Next
	if !rep.written || opts.Mode != MigrateCopy {
		next.Previous = append(append([]PreviousTracker{}, cfg.Tracker.Previous...), prev)
	}
	if _, err := SetTrackerConfig(repoRoot, next); err != nil {
		return res, err
	}
	if copied != nil {
		if within {
			// A plan names a copied issue's old ref in its scoped form.
			plans, err := rewritePlanRefs(repoRoot, func(ref string) string {
				if nw, ok := copied.newRef[ref]; ok {
					return formatRef(rep.To, "", recordedRef(nw, rep.To, copied.toScope).ID)
				}
				return ref
			})
			if err != nil {
				return res, err
			}
			res.Plans = appendPlans(res.Plans, plans)
		}
		if err := appendMove(repoRoot, moveRecord{Kind: "final", Copy: copied.id, From: from, To: rep.To, FromScope: copied.fromScope, ToScope: copied.toScope}); err != nil {
			return res, err
		}
	}
	return res, nil
}

func appendPlans(list, more []string) []string {
	for _, p := range more {
		list = appendOnce(list, p)
	}
	return list
}

// copyRun is what one copy did: its id, the places and, per old ref, the new
// one.
type copyRun struct {
	id        string
	fromScope string
	toScope   string
	newRef    map[string]string
}

func copyIssues(repoRoot string, rep SwitchReport, to *Tracker, toScope string, opts MigrateOptions, res *MigrateResult) (*copyRun, error) {
	from := rep.FromBackend()
	run := &copyRun{id: rep.Resume, fromScope: rep.FromScope, toScope: toScope, newRef: map[string]string{}}
	state := &copyState{attempted: map[string]bool{}, moved: map[string]string{}}
	if run.id != "" {
		recs, err := readMoves(repoRoot)
		if err != nil {
			return nil, err
		}
		if c := copyStates(recs)[run.id]; c != nil {
			// A resumed copy keeps writing refs as its first records did.
			state, run.fromScope, run.toScope = c, c.fromScope, c.toScope
		}
	} else {
		run.id = "c" + NewNonce()
	}
	if err := ensureMovesUnion(repoRoot); err != nil {
		return nil, err
	}
	var selected []Issue
	for _, is := range rep.issues {
		if opts.Scope == MigrateScopeAll || OpenCategory(is.Status.Category) {
			selected = append(selected, is)
		}
	}
	newRef := run.newRef
	for old, nw := range state.moved {
		newRef[old] = nw
	}
	oldRef := func(id string) string { return formatRef(from, run.fromScope, id) }
	// linkKey is the old ref a link or parent id of an old issue names.
	linkKey := func(id string) string {
		if b, i := ParseIssueRef(id, from); b != from {
			return formatRef(b, "", i)
		} else {
			return oldRef(i)
		}
	}
	record := func(r moveRecord) error {
		r.Copy, r.From, r.To, r.FromScope, r.ToScope = run.id, from, rep.To, run.fromScope, run.toScope
		return appendMove(repoRoot, r)
	}
	newID := func(old string) string { return recordedRef(newRef[old], rep.To, run.toScope).ID }
	// Messages name the destination, about to be current, without its scope,
	// and the old place with it only within one backend.
	shownNew := func(old string) string { return formatRef(rep.To, "", newID(old)) }
	shownOld := func(old string) string {
		if from == rep.To {
			return old
		}
		r := recordedRef(old, from, run.fromScope)
		return formatRef(r.Backend, "", r.ID)
	}
	for _, is := range selected {
		old := oldRef(is.ID)
		// A resume after the block was written lists the old place again; the
		// copies it already made are skipped here too.
		if _, ok := newRef[old]; ok {
			res.Skipped++
			continue
		}
		if err := record(moveRecord{Kind: "attempt", Old: old}); err != nil {
			return nil, err
		}
		in := CreateIssueInput{
			Title: is.Title, Description: is.Description, Labels: is.Labels, Priority: is.Priority,
			Refs: is.Refs, Category: is.Status.Category,
			ClientRef: "migrate:" + old, Fresh: !state.attempted[old],
		}
		made, err := to.CreateIssue(in)
		if err != nil {
			return nil, fmt.Errorf("tracker migrate: copying %s: %w (run setup again to resume)", old, err)
		}
		if made.Status.Category != is.Status.Category && is.Status.Category != CategoryBacklog {
			if m, err := to.TransitionIssue(made.ID, is.Status.Category, to.Native(is.Status.Category)); err == nil {
				made = m
			}
		}
		RecordCreated(repoRoot, rep.To, run.toScope, made)
		nw := formatRef(rep.To, run.toScope, made.ID)
		if err := record(moveRecord{Kind: "move", Old: old, New: nw}); err != nil {
			return nil, err
		}
		newRef[old] = nw
		res.Copied++
		fmt.Fprintf(opts.Out, "copied     %s -> %s %s\n", shownOld(old), shownNew(old), is.Title)
	}
	// Links between copied issues point at the new refs; others are dropped.
	for _, is := range selected {
		if len(is.Links) == 0 {
			continue
		}
		old := oldRef(is.ID)
		var add []IssueLink
		for _, l := range is.Links {
			target := linkKey(l.ID)
			if _, ok := newRef[target]; ok {
				add = append(add, IssueLink{Type: l.Type, ID: newID(target)})
			} else {
				res.DroppedLinks = append(res.DroppedLinks, shownOld(old)+" "+l.Type+" "+shownOld(target)+" (target not copied)")
			}
		}
		if len(add) > 0 {
			id := newID(old)
			dropped, err := addCopiedLinks(to, id, add)
			res.DroppedLinks = append(res.DroppedLinks, dropped...)
			if err != nil {
				return nil, fmt.Errorf("tracker migrate: linking %s: %w (run setup again to resume)", id, err)
			}
		}
	}
	// Parents are set once every issue exists.
	for _, is := range selected {
		if is.Parent == "" {
			continue
		}
		old := oldRef(is.ID)
		parent := linkKey(is.Parent)
		if _, ok := newRef[parent]; !ok {
			res.UnsetParents = append(res.UnsetParents, shownOld(old)+" parent "+shownOld(parent)+" (parent not copied)")
			continue
		}
		childID := newID(old)
		unset, err := setCopiedParent(to, childID, newID(parent))
		if err != nil {
			return nil, fmt.Errorf("tracker migrate: setting the parent of %s: %w (run setup again to resume)", childID, err)
		}
		if unset != "" {
			res.UnsetParents = append(res.UnsetParents, shownNew(old)+" parent "+shownNew(parent)+" ("+unset+")")
		}
	}
	// Between backends the plans can be rewritten now: a new ref names another
	// backend than any old one. Within one, Migrate does it around the block.
	if from != rep.To {
		plans, err := rewritePlanRefs(repoRoot, func(ref string) string {
			key := ref
			if _, _, scoped := splitScopedRef(ref); !scoped && refBackend(ref, "") == from {
				_, id := ParseIssueRef(ref, "")
				key = oldRef(id)
			}
			if nw, ok := newRef[key]; ok {
				return formatRef(rep.To, "", recordedRef(nw, rep.To, run.toScope).ID)
			}
			return ref
		})
		if err != nil {
			return nil, err
		}
		res.Plans = append(res.Plans, plans...)
	}
	return run, nil
}

// addCopiedLinks adds links to the copied issue id. When the destination
// refuses them as invalid or not found, they are sent one at a time and the
// refused ones are returned instead of stopping the copy.
func addCopiedLinks(to *Tracker, id string, add []IssueLink) (dropped []string, err error) {
	refused := func(err error) bool {
		code := adapterCode(err)
		return code == ErrCodeInvalid || code == ErrCodeNotFound
	}
	if _, err = to.UpdateIssue(id, UpdateIssueInput{AddLinks: add}); err == nil || !refused(err) {
		return nil, err
	}
	for _, l := range add {
		_, err := to.UpdateIssue(id, UpdateIssueInput{AddLinks: []IssueLink{l}})
		if err == nil {
			continue
		}
		if !refused(err) {
			return dropped, err
		}
		dropped = append(dropped, fmt.Sprintf("%s %s %s (refused: %v)", formatRef(to.Backend, "", id), l.Type, l.ID, err))
	}
	return dropped, nil
}

// setCopiedParent puts the copied issue child under parent. It returns why
// when the destination cannot hold that parent, and an error when the write may
// succeed later.
func setCopiedParent(to *Tracker, child, parent string) (unset string, err error) {
	impl, err := parentBackend(to, to.Backend, "", OpUpdateIssue)
	var is Issue
	if err == nil {
		is, err = impl.UpdateIssue(child, UpdateIssueInput{SetParent: &parent})
	}
	switch code := adapterCode(err); {
	case code == ErrCodeInvalid || code == ErrCodeNotFound || code == ErrCodeUnsupported:
		return "refused: " + err.Error(), nil
	case err != nil:
		return "", err
	}
	if parentID(is, to.Backend) != parent {
		return "the backend did not store it", nil
	}
	return "", nil
}

// ensureMovesUnion appends the merge=union attribute for MovesFile to
// .gitattributes when it is missing, without rewriting the file.
func ensureMovesUnion(repoRoot string) error {
	path := filepath.Join(repoRoot, ".gitattributes")
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	line := MovesFile + " merge=union"
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	prefix := ""
	if len(raw) > 0 && !bytes.HasSuffix(raw, []byte("\n")) {
		prefix = "\n"
	}
	if _, err := f.WriteString(prefix + line + "\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
