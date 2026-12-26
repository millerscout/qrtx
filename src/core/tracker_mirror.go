package qrtx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/millerscout/qrtx/src/core/tasksmd"
	"github.com/millerscout/qrtx/src/core/tracker"
)

// Values of .sdd.yaml tracker.mirror: change (the default, one issue per
// change) and phases (also one subtask per roadmap phase).
const (
	mirrorChange = "change"
	mirrorPhases = "phases"
)

// MirrorResult says what one mirror run wrote.
type MirrorResult struct {
	Created  int
	Updated  int
	Canceled int
	// Skipped says why nothing was mirrored, or is empty.
	Skipped string
	// Warnings are problems the run left alone.
	Warnings []string
}

// mirrorPhase is the wanted state of one phase's subtask.
type mirrorPhase struct {
	ID, Title, Description, Category string
}

// mirrorStep is one phase of a plan against the tracker: a subtask to create,
// or the writes an existing one needs.
type mirrorStep struct {
	phase    string
	id       string // existing subtask, "" to create
	create   *CreateIssueInput
	update   *UpdateIssueInput
	category string // transition to it when set
	cancel   bool   // the phase left the plan
}

// mirrorPlan is what mirroring one change needs from its tracker.
type mirrorPlan struct {
	t        *Tracker
	impl     IssueTracker
	backend  string
	scope    string
	parent   string
	steps    []mirrorStep
	skipped  string
	warnings []string
}

// mirrorEnabled reports whether the repository asks for phase subtasks. Any
// other setting, a bad .sdd.yaml included, makes no tracker request.
func mirrorEnabled(repoRoot string) bool {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return false
	}
	if strings.TrimSpace(cfg.Tracker.Mirror) == mirrorPhases {
		return true
	}
	// A repository with no block takes its rule's mirror.
	s, _, err := loadTrackerSettings(repoRoot)
	return err == nil && s.Rule != nil && s.Mirror == mirrorPhases
}

var archivedChangeRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-(.+)$`)

// mirrorChangeDir is the directory of the active change slug, or of its newest
// archived copy.
func mirrorChangeDir(repoRoot, slug string) (string, error) {
	if !ValidChangeSlug(slug) {
		return "", fmt.Errorf("invalid change slug %q", slug)
	}
	if _, err := os.Stat(changeFilePath(repoRoot, slug)); err == nil {
		return changeDir(repoRoot, slug), nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	archive := filepath.Join(changesRoot(repoRoot), archiveDirName)
	entries, err := os.ReadDir(archive)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	newest := ""
	for _, e := range entries { // sorted by name, so by date
		if m := archivedChangeRE.FindStringSubmatch(e.Name()); e.IsDir() && m != nil && m[1] == slug {
			newest = filepath.Join(archive, e.Name())
		}
	}
	if newest == "" {
		return "", fmt.Errorf("change %q is neither active nor archived", slug)
	}
	return newest, nil
}

// readMirrorPhases returns the wanted subtask of every roadmap phase under
// dir. A plan without phase files has none, and skipped says so. A roadmap with
// a phase that cannot be read is an error, so that nothing changes.
func readMirrorPhases(dir, slug, text string) (phases []mirrorPhase, skipped string, err error) {
	roadmap := parseRoadmap(sectionMarkdown(text, "Tasks"))
	files := false
	for _, p := range roadmap {
		files = files || p.File != ""
	}
	if !files {
		return nil, "change " + slug + " has no roadmap phases with phase files", nil
	}
	seen := map[string]bool{}
	for _, p := range roadmap {
		unreadable := func(why string) error {
			return fmt.Errorf("cannot read the phases of %s: %q %s", slug, p.Heading, why)
		}
		switch {
		case p.ID == "":
			return nil, "", unreadable("has no id")
		case seen[p.ID]:
			return nil, "", unreadable("repeats id " + p.ID)
		case p.File == "":
			return nil, "", unreadable("names no phase file")
		case !filepath.IsLocal(filepath.FromSlash(p.File)):
			return nil, "", unreadable("names a file outside the change: " + p.File)
		}
		seen[p.ID] = true
		path := filepath.Join(dir, filepath.FromSlash(p.File))
		if _, err := os.ReadFile(path); err != nil {
			return nil, "", unreadable(err.Error())
		}
		progress := tasksmd.ParseTasksMD(path)
		category := CategoryStarted
		switch {
		case progress.Done == 0:
			category = CategoryUnstarted
		case progress.Done == progress.Total:
			category = CategoryCompleted
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Maintained by %s from phase `%s` of change `%s`; edits here are overwritten.\n", CLIName, p.ID, slug)
		if len(progress.Items) > 0 {
			b.WriteByte('\n')
		}
		for _, item := range progress.Items {
			mark := " "
			if item.Done {
				mark = "x"
			}
			fmt.Fprintf(&b, "- [%s] %s\n", mark, item.Text)
		}
		phases = append(phases, mirrorPhase{
			ID:          p.ID,
			Title:       strings.TrimSpace(strings.TrimPrefix(p.Heading, "### ")),
			Description: normalizeDescription(b.String()),
			Category:    category,
		})
	}
	return phases, "", nil
}

// normalizeDescription drops what a backend may change without changing a
// description: line ending style, spaces at line ends, and trailing blank
// lines or the empty paragraph a web editor leaves.
func normalizeDescription(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	for len(lines) > 0 {
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" && last != "&nbsp;" {
			break
		}
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// phaseRef returns the issue's ref as a phase subtask of change slug in repo.
func phaseRef(is Issue, repo, slug string) (SDDRef, bool) {
	for _, r := range is.Refs {
		if r.Role == tracker.RolePhase && r.Repo == repo && r.Change == slug && r.Phase != "" {
			return r, true
		}
	}
	return SDDRef{}, false
}

// diff returns the writes that bring the subtask is to want.
func (m *mirrorPlan) diff(is Issue, want mirrorPhase) mirrorStep {
	step := mirrorStep{phase: want.ID, id: is.ID}
	var in UpdateIssueInput
	changed := false
	if strings.TrimSpace(is.Title) != want.Title {
		title := want.Title
		in.Title, changed = &title, true
	}
	if normalizeDescription(is.Description) != want.Description {
		description := want.Description
		in.Description, changed = &description, true
	}
	if parentID(is, m.backend) != m.parent {
		parent := m.parent
		in.SetParent, changed = &parent, true
	}
	if changed {
		step.update = &in
	}
	if is.Status.Category != want.Category {
		step.category = want.Category
	}
	return step
}

// planMirror reads the change in dir and the tracker and returns what differs.
// It writes nothing.
func planMirror(repoRoot, dir, slug string) (*mirrorPlan, error) {
	path := filepath.Join(dir, changeFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	man, err := ParseChangeMarkdown(string(raw), path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the phases of %s: %w", slug, err)
	}
	if len(man.Issues) == 0 {
		return &mirrorPlan{skipped: "change " + slug + " lists no issue"}, nil
	}
	phases, skipped, err := readMirrorPhases(dir, slug, string(raw))
	if err != nil || skipped != "" {
		return &mirrorPlan{skipped: skipped}, err
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return nil, err
	}
	r, err := t.ResolveRef(man.Issues[0])
	if err != nil {
		return nil, err
	}
	backend, id := r.Backend, r.ID
	m := &mirrorPlan{t: t, backend: backend, scope: r.Scope}
	if m.impl, err = parentBackend(t, backend, r.Scope, OpUpdateIssue); err != nil {
		return nil, err
	}
	parent, err := m.impl.GetIssue(id)
	if err != nil {
		return nil, err
	}
	m.parent = parent.ID
	var list []Issue
	complete := true
	if cl, ok := m.impl.(completeLister); ok {
		list, complete, err = cl.listComplete(IssueFilter{Change: slug})
	} else {
		list, err = m.impl.ListIssues(IssueFilter{Change: slug})
	}
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, fmt.Errorf("tracker %s: the listing of change %s was incomplete (page cap reached)", backend, slug)
	}
	repo := RepoName(repoRoot)
	found := map[string][]Issue{}
	for _, is := range list {
		if r, ok := phaseRef(is, repo, slug); ok && is.ID != m.parent {
			found[r.Phase] = append(found[r.Phase], is)
		}
	}
	for _, want := range phases {
		have := found[want.ID]
		delete(found, want.ID)
		if len(have) == 0 {
			m.steps = append(m.steps, mirrorStep{phase: want.ID, create: &CreateIssueInput{
				Title: want.Title, Description: want.Description, Category: want.Category, Parent: m.parent,
				Refs:      []SDDRef{{Repo: repo, Project: t.Project(), Change: slug, Role: tracker.RolePhase, Phase: want.ID}},
				ClientRef: NewClientRef(repo, slug, "phase\x00"+want.ID, ""),
			}})
			continue
		}
		// With several, the one already under the parent and not canceled wins.
		rank := func(is Issue) int {
			n := 0
			if parentID(is, backend) != m.parent {
				n += 2
			}
			if is.Status.Category == CategoryCanceled {
				n++
			}
			return n
		}
		sort.SliceStable(have, func(i, j int) bool {
			if a, b := rank(have[i]), rank(have[j]); a != b {
				return a < b
			}
			return have[i].ID < have[j].ID
		})
		if len(have) > 1 {
			m.warnings = append(m.warnings, fmt.Sprintf("phase %s of %s has %d subtasks; only %s is kept up to date", want.ID, slug, len(have), t.Ref(backend, m.scope, have[0].ID)))
		}
		m.steps = append(m.steps, m.diff(have[0], want))
	}
	var removed []string
	for phase := range found {
		removed = append(removed, phase)
	}
	sort.Strings(removed)
	for _, phase := range removed {
		for _, is := range found[phase] {
			if is.Status.Category != CategoryCanceled {
				m.steps = append(m.steps, mirrorStep{phase: phase, id: is.ID, category: CategoryCanceled, cancel: true})
			}
		}
	}
	return m, nil
}

// apply sends the plan's writes in order.
func (m *mirrorPlan) apply(res *MirrorResult) error {
	for _, step := range m.steps {
		fail := func(err error) error { return fmt.Errorf("phase %s: %w", step.phase, err) }
		created := step.create != nil
		if created {
			is, err := m.impl.CreateIssue(*step.create)
			if err != nil {
				return fail(err)
			}
			res.Created++
			// A replayed create returns the earlier issue, which may be behind.
			in := *step.create
			step = m.diff(is, mirrorPhase{ID: step.phase, Title: in.Title, Description: in.Description, Category: in.Category})
			if _, ok := phaseRef(is, in.Refs[0].Repo, in.Refs[0].Change); !ok {
				if step.update == nil {
					step.update = &UpdateIssueInput{}
				}
				step.update.AddRefs = in.Refs
			}
		}
		if step.update != nil {
			is, err := m.impl.UpdateIssue(step.id, *step.update)
			if err != nil {
				return fail(err)
			}
			if step.update.SetParent != nil && parentID(is, m.backend) != m.parent {
				return fail(fmt.Errorf("tracker %s did not store the parent of %s", m.backend, m.t.Ref(m.backend, m.scope, step.id)))
			}
		}
		if step.category != "" {
			if _, err := m.impl.TransitionIssue(step.id, step.category, m.t.Native(step.category)); err != nil {
				return fail(err)
			}
		}
		switch {
		case created:
		case step.cancel:
			res.Canceled++
		case step.update != nil || step.category != "":
			res.Updated++
		}
	}
	return nil
}

// CheckMirrorChange reports whether slug names an active or archived change.
// Unstable until v1.
func CheckMirrorChange(repoRoot, slug string) error {
	_, err := mirrorChangeDir(repoRoot, strings.TrimSpace(slug))
	return err
}

// MirrorChange brings the phase subtasks of change slug, active or archived, up
// to date: one subtask per roadmap phase under the change's first issue. It
// writes only what differs, so it can be repeated after a failure. With
// tracker.mirror other than phases it makes no tracker request. Unstable until
// v1.
func MirrorChange(repoRoot, slug string) (MirrorResult, error) {
	var res MirrorResult
	slug = strings.TrimSpace(slug)
	dir, err := mirrorChangeDir(repoRoot, slug)
	if err != nil {
		return res, err
	}
	s, _, err := loadTrackerSettings(repoRoot)
	if err != nil {
		return res, err
	}
	if s.Mirror != mirrorPhases {
		res.Skipped = "mirroring is off (" + RepoConfigFile + " tracker.mirror: " + mirrorPhases + " turns it on)"
		return res, nil
	}
	m, err := planMirror(repoRoot, dir, slug)
	if err != nil {
		return res, err
	}
	res.Skipped, res.Warnings = m.skipped, m.warnings
	err = m.apply(&res)
	return res, err
}

// ReportMirror runs MirrorChange and reports on w. A failure is a warning that
// says how to finish: it never stops the command that mirrors.
func ReportMirror(repoRoot, slug string, w io.Writer) {
	res, err := MirrorChange(repoRoot, slug)
	for _, warning := range res.Warnings {
		_, _ = fmt.Fprintf(w, "warning: tracker mirror: %s\n", warning)
	}
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(w, "warning: tracker mirror: %v; run `%s tracker mirror --change %s` to finish\n", err, CLIName, slug)
	case res.Skipped != "":
		_, _ = fmt.Fprintf(w, "tracker mirror: skipped: %s\n", res.Skipped)
	default:
		_, _ = fmt.Fprintf(w, "tracker mirror: %s: %d created, %d updated, %d canceled\n", slug, res.Created, res.Updated, res.Canceled)
	}
}

// MirrorAfterChange runs ReportMirror when tracker.mirror is phases, as
// finish-propose, finish-apply and the archive command do. Unstable until v1.
func MirrorAfterChange(repoRoot, slug string, w io.Writer) {
	if mirrorEnabled(repoRoot) {
		ReportMirror(repoRoot, slug, w)
	}
}

// archiveMirrorEntries queues the final state of slug's existing subtasks. When
// the plan or the tracker cannot be read it queues nothing: the mirror run
// after the archive reports why, and can be repeated.
func archiveMirrorEntries(repoRoot, slug string) ([]OutboxEntry, error) {
	if !mirrorEnabled(repoRoot) {
		return nil, nil
	}
	m, err := planMirror(repoRoot, changeDir(repoRoot, slug), slug)
	if err != nil {
		return nil, nil
	}
	var entries []OutboxEntry
	for _, step := range m.steps {
		if step.id == "" {
			continue
		}
		key := "archive:" + slug + ":subtask:" + m.t.Ref(m.backend, m.scope, step.id)
		scope := m.t.stampScope(m.backend, m.scope)
		if step.update != nil {
			e, err := queueEntry(repoRoot, key+":update", OpUpdateIssue, m.backend, scope, step.id, outboxUpdateArgs{Input: *step.update})
			if err != nil {
				return nil, err
			}
			entries = append(entries, e)
		}
		if step.category != "" {
			e, err := queueEntry(repoRoot, key+":transition", OpTransitionIssue, m.backend, scope, step.id, outboxTransitionArgs{Category: step.category, Native: m.t.Native(step.category)})
			if err != nil {
				return nil, err
			}
			entries = append(entries, e)
		}
	}
	return entries, nil
}

// listWithoutPhases is ListIssues leaving out phase subtasks and domain
// parents before f.Limit applies, so they never crowd out other issues.
func listWithoutPhases(impl IssueTracker, f IssueFilter) ([]Issue, error) {
	keep := func(is Issue) bool { return !is.IsPhase() && !is.IsDomain() }
	switch v := impl.(type) {
	case *execTracker:
		list, _, err := v.listKept(f, keep)
		return list, err
	case *fileTracker:
		return v.listKept(f, keep)
	}
	limit := f.Limit
	f.Limit = 0
	list, err := impl.ListIssues(f)
	if err != nil {
		return nil, err
	}
	list = WithoutDomains(WithoutPhases(list))
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

// WithoutPhases returns the issues that are not the subtask of a change's
// phase. Unstable until v1.
func WithoutPhases(list []Issue) []Issue {
	out := []Issue{}
	for _, is := range list {
		if !is.IsPhase() {
			out = append(out, is)
		}
	}
	return out
}

// WithoutDomains returns the issues that are not a domain's parent issue.
// Unstable until v1.
func WithoutDomains(list []Issue) []Issue {
	out := []Issue{}
	for _, is := range list {
		if !is.IsDomain() {
			out = append(out, is)
		}
	}
	return out
}
