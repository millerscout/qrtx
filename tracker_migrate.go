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
type moveRecord struct {
	Kind string `json:"kind"`
	Copy string `json:"copy"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
	At   string `json:"at,omitempty"`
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

// unfinishedCopy returns the newest copy from→to that is neither final nor
// abandoned.
func unfinishedCopy(repoRoot, from, to string) (*copyState, error) {
	recs, err := readMoves(repoRoot)
	if err != nil {
		return nil, err
	}
	var best *copyState
	for _, c := range copyStates(recs) {
		if c.from == from && c.to == to && !c.final && !c.abandoned && (best == nil || c.lastAt > best.lastAt) {
			best = c
		}
	}
	return best, nil
}

// ResolveMovedRef follows final, unabandoned moves for ref, skipping moves
// whose old backend is current (the repo switched back), and returns the ref
// it ends at. Chains are followed; a cycle stops at the last new ref.
// Unstable until v1.
func ResolveMovedRef(repoRoot, ref, current string) string {
	recs, err := readMoves(repoRoot)
	if err != nil || len(recs) == 0 {
		return ref
	}
	next := map[string]string{}
	states := copyStates(recs)
	ids := make([]string, 0, len(states))
	for id := range states {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return states[ids[i]].firstAt < states[ids[j]].firstAt })
	healed := finishedBySwitch(repoRoot, current)
	for _, id := range ids {
		c := states[id]
		if c.abandoned || c.from == current || !(c.final || (c.to == current && healed[c.from])) {
			continue
		}
		for old, nw := range c.moved {
			if _, ok := next[old]; !ok {
				next[old] = nw
			}
		}
	}
	seen := map[string]bool{ref: true}
	for {
		n, ok := next[ref]
		if !ok || seen[n] {
			return ref
		}
		b, _ := ParseIssueRef(ref, "")
		if b == current {
			return ref
		}
		seen[n] = true
		ref = n
	}
}

// finishedBySwitch returns the backends whose copy to current completed the
// switch: tracker.previous ends with them in mode copy. A copy whose final
// record was lost (a crash right after the switch) still counts as final.
func finishedBySwitch(repoRoot, current string) map[string]bool {
	out := map[string]bool{}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return out
	}
	b := strings.TrimSpace(cfg.Tracker.Backend)
	if b == "" {
		b = fileBackendName
	}
	if b != current || len(cfg.Tracker.Previous) == 0 {
		return out
	}
	if last := cfg.Tracker.Previous[len(cfg.Tracker.Previous)-1]; last.Mode == MigrateCopy {
		out[strings.TrimSpace(last.Backend)] = true
	}
	return out
}

// resolveIssueRef is ParseIssueRef followed by the moves of MovesFile.
func resolveIssueRef(repoRoot, ref, current string) (backend, id string) {
	b, i := ParseIssueRef(ref, current)
	return ParseIssueRef(ResolveMovedRef(repoRoot, b+":"+i, current), current)
}

// ResolveRef parses ref with t's backend as default and follows moves.
func (t *Tracker) ResolveRef(ref string) (backend, id string) {
	return resolveIssueRef(t.Root, ref, t.Backend)
}

// SwitchReport is what a switch to another backend would leave behind.
type SwitchReport struct {
	// Switch is true when the backend changes and the old one holds issues
	// or queued writes.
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
	issues []Issue
}

// FromBackend is the old backend's name.
func (r SwitchReport) FromBackend() string {
	if b := strings.TrimSpace(r.From.Backend); b != "" {
		return b
	}
	return fileBackendName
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
	rep.From = cfg.Tracker
	from := rep.FromBackend()
	if from == rep.To {
		return rep, nil
	}
	if c, err := unfinishedCopy(repoRoot, from, rep.To); err == nil && c != nil {
		rep.Resume = c.id
	}
	rep.Queued = len(queuedFor(repoRoot, from))
	old, err := OpenTrackerWith(repoRoot, cfg.Tracker)
	if err == nil {
		rep.issues, err = old.ListIssues(IssueFilter{})
	}
	switch {
	case err == nil:
		for _, is := range rep.issues {
			rep.Total++
			if OpenCategory(is.Status.Category) {
				rep.Open++
			}
		}
	case adapterCode(err) == ErrCodeAuth:
		rep.Auth = err
	default:
		rep.Unreachable = err
	}
	rep.Switch = rep.Total > 0 || rep.Queued > 0 || rep.Unreachable != nil || rep.Auth != nil || rep.Resume != ""
	if rep.Unreachable != nil && rep.Queued == 0 && !plansRefer(repoRoot, from) {
		rep.Switch = false
	}
	return rep, nil
}

// queuedFor lists the outbox entries for backend queued by any worktree of
// repoRoot's repository.
func queuedFor(repoRoot, backend string) []OutboxEntry {
	entries, err := readOutbox(outboxPath(repoRoot))
	if err != nil {
		return nil
	}
	roots := map[string]bool{canonicalRoot(repoRoot): true}
	if rel, err := filepath.Rel(gitToplevel(repoRoot), canonicalRoot(repoRoot)); err == nil {
		for _, wt := range worktreesOf(repoRoot) {
			roots[canonicalRoot(filepath.Join(wt.Path, rel))] = true
		}
	}
	var out []OutboxEntry
	for _, e := range entries {
		if e.Backend == backend && roots[e.RepoRoot] {
			out = append(out, e)
		}
	}
	return out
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
			if b, _ := ParseIssueRef(r, backend); b == backend {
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
		b, id := ParseIssueRef(ref, "")
		if b == "" {
			return backend + ":" + id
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
}

// Migrate switches the repository to opts.Next from the backend in rep,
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
		if q := queuedFor(repoRoot, from); len(q) > 0 {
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
	if rep.Resume != "" && !(opts.Mode == MigrateCopy && opts.Resume) {
		if err := appendMove(repoRoot, moveRecord{Kind: "abandon", Copy: rep.Resume, From: from, To: rep.To}); err != nil {
			return res, err
		}
		rep.Resume = ""
	}
	qualified, err := QualifyBareRefs(repoRoot, from)
	if err != nil {
		return res, err
	}
	res.Plans = qualified
	prev := PreviousTracker{Backend: from, Config: rep.From.Config, StatusMap: rep.From.StatusMap, Timeout: rep.From.Timeout, Mode: opts.Mode}
	copyID := ""
	switch opts.Mode {
	case MigrateNone:
		for _, is := range rep.issues {
			if OpenCategory(is.Status.Category) {
				res.LeftBehind = append(res.LeftBehind, is)
			}
		}
	case MigrateCopy:
		copyID, err = copyIssues(repoRoot, rep, to, opts, &res)
		if err != nil {
			return res, err
		}
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return res, err
	}
	next := opts.Next
	next.Previous = append(append([]PreviousTracker{}, cfg.Tracker.Previous...), prev)
	if _, err := SetTrackerConfig(repoRoot, next); err != nil {
		return res, err
	}
	if copyID != "" {
		if err := appendMove(repoRoot, moveRecord{Kind: "final", Copy: copyID, From: from, To: rep.To}); err != nil {
			return res, err
		}
	}
	return res, nil
}

func copyIssues(repoRoot string, rep SwitchReport, to *Tracker, opts MigrateOptions, res *MigrateResult) (string, error) {
	from := rep.FromBackend()
	copyID := rep.Resume
	state := &copyState{attempted: map[string]bool{}, moved: map[string]string{}}
	if copyID != "" {
		recs, err := readMoves(repoRoot)
		if err != nil {
			return "", err
		}
		if c := copyStates(recs)[copyID]; c != nil {
			state = c
		}
	} else {
		copyID = "c" + NewNonce()
	}
	if err := ensureMovesUnion(repoRoot); err != nil {
		return "", err
	}
	var selected []Issue
	for _, is := range rep.issues {
		if opts.Scope == MigrateScopeAll || OpenCategory(is.Status.Category) {
			selected = append(selected, is)
		}
	}
	newRef := map[string]string{}
	for old, nw := range state.moved {
		newRef[old] = nw
	}
	for _, is := range selected {
		old := from + ":" + is.ID
		if _, ok := newRef[old]; ok {
			res.Skipped++
			continue
		}
		if err := appendMove(repoRoot, moveRecord{Kind: "attempt", Copy: copyID, From: from, To: rep.To, Old: old}); err != nil {
			return copyID, err
		}
		in := CreateIssueInput{
			Title: is.Title, Description: is.Description, Labels: is.Labels, Priority: is.Priority,
			Refs: is.Refs, Category: is.Status.Category,
			ClientRef: "migrate:" + old, Fresh: !state.attempted[old],
		}
		made, err := to.CreateIssue(in)
		if err != nil {
			return copyID, fmt.Errorf("tracker migrate: copying %s: %w (run setup again to resume)", old, err)
		}
		if made.Status.Category != is.Status.Category && is.Status.Category != CategoryBacklog {
			if m, err := to.TransitionIssue(made.ID, is.Status.Category, to.Native(is.Status.Category)); err == nil {
				made = m
			}
		}
		RecordCreated(repoRoot, rep.To, made)
		nw := rep.To + ":" + made.ID
		if err := appendMove(repoRoot, moveRecord{Kind: "move", Copy: copyID, From: from, To: rep.To, Old: old, New: nw}); err != nil {
			return copyID, err
		}
		newRef[old] = nw
		res.Copied++
		fmt.Fprintf(opts.Out, "copied     %s -> %s %s\n", old, nw, is.Title)
	}
	// Links between copied issues point at the new refs; others are dropped.
	for _, is := range selected {
		if len(is.Links) == 0 {
			continue
		}
		var add []IssueLink
		for _, l := range is.Links {
			target := normalizeLink(l.ID, from)
			if nw, ok := newRef[target]; ok {
				_, id := ParseIssueRef(nw, rep.To)
				add = append(add, IssueLink{Type: l.Type, ID: id})
			} else {
				res.DroppedLinks = append(res.DroppedLinks, from+":"+is.ID+" "+l.Type+" "+target+" (target not copied)")
			}
		}
		if len(add) > 0 {
			_, id := ParseIssueRef(newRef[from+":"+is.ID], rep.To)
			dropped, err := addCopiedLinks(to, id, add)
			res.DroppedLinks = append(res.DroppedLinks, dropped...)
			if err != nil {
				return copyID, fmt.Errorf("tracker migrate: linking %s: %w (run setup again to resume)", id, err)
			}
		}
	}
	// Parents are set once every issue exists.
	for _, is := range selected {
		if is.Parent == "" {
			continue
		}
		old := from + ":" + is.ID
		parent := normalizeLink(is.Parent, from)
		nw, ok := newRef[parent]
		if !ok {
			res.UnsetParents = append(res.UnsetParents, old+" parent "+parent+" (parent not copied)")
			continue
		}
		_, childID := ParseIssueRef(newRef[old], rep.To)
		_, parentID := ParseIssueRef(nw, rep.To)
		unset, err := setCopiedParent(to, childID, parentID)
		if err != nil {
			return copyID, fmt.Errorf("tracker migrate: setting the parent of %s: %w (run setup again to resume)", childID, err)
		}
		if unset != "" {
			res.UnsetParents = append(res.UnsetParents, newRef[old]+" parent "+nw+" ("+unset+")")
		}
	}
	plans, err := rewritePlanRefs(repoRoot, func(ref string) string {
		if nw, ok := newRef[ref]; ok {
			return nw
		}
		return ref
	})
	if err != nil {
		return copyID, err
	}
	res.Plans = append(res.Plans, plans...)
	return copyID, nil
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
		dropped = append(dropped, fmt.Sprintf("%s:%s %s %s (refused: %v)", to.Backend, id, l.Type, l.ID, err))
	}
	return dropped, nil
}

// setCopiedParent puts the copied issue child under parent. It returns why
// when the destination cannot hold that parent, and an error when the write may
// succeed later.
func setCopiedParent(to *Tracker, child, parent string) (unset string, err error) {
	impl, err := parentBackend(to, to.Backend, OpUpdateIssue)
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
