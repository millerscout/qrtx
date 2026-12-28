package qrtx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// RepoName is the repository's normalized origin remote
// (github.com/owner/name), or its directory name without one.
func RepoName(repoRoot string) string {
	if n, ok := originRepo(repoRoot); ok {
		return n
	}
	abs, err := filepath.Abs(repoRoot)
	if err != nil {
		return filepath.Base(repoRoot)
	}
	return filepath.Base(abs)
}

// originRepo is the normalized origin remote, when the repository has one.
func originRepo(repoRoot string) (string, bool) {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = repoRoot
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	n := normalizeRemote(strings.TrimSpace(string(out)))
	return n, n != ""
}

var scpRemoteRE = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

func normalizeRemote(u string) string {
	u = strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".git")
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
		if at := strings.Index(u, "@"); at >= 0 && at < strings.Index(u+"/", "/") {
			u = u[at+1:]
		}
		return u
	}
	if m := scpRemoteRE.FindStringSubmatch(u); m != nil {
		return m[1] + "/" + m[2]
	}
	return u
}

func gitBranch(repoRoot string) string {
	if b, ok := headBranch(repoRoot); ok {
		return b
	}
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = repoRoot
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	b := strings.TrimSpace(string(out))
	if b == "HEAD" {
		return ""
	}
	return b
}

// StartResult says what StartFromIssue did.
type StartResult struct {
	Slug    string
	Ref     string
	Created bool
	// AlsoActive lists other active changes, in any worktree of the
	// repository, whose manifests already link this issue. Starting is still
	// allowed; callers warn.
	AlsoActive []ActiveLink
	// Blockers are the open issues (as backend:id) that block this one.
	Blockers []string
	// Forced says the start went ahead past Blockers, or past a blocker
	// listing that could not be completed, because of StartOptions.Force.
	Forced bool
	// Warnings are checks that could not run (the backend cannot list issues).
	Warnings []string
	// LeftAssigned is who held the issue when a --force start went ahead and
	// left them as it was; Taken says --take replaces them.
	LeftAssigned string
	Taken        bool
	// AssignQueued says an assignment of the user was queued.
	AssignQueued bool
}

// StartOptions tunes StartFromIssueWith.
type StartOptions struct {
	// Force starts an issue that an open issue blocks or that someone else
	// holds, leaving the assignee as it is.
	Force bool
	// Take starts an issue someone else holds and assigns the user, replacing
	// them. It fails when no identity is set or the plugin cannot assign.
	Take bool
	// Fresh skips the blocker listing for a card the caller just created
	// unstarted: it has no links yet. Only EnsureCardFresh sets it.
	Fresh bool
}

// BlockedError is returned when an issue cannot be started: an open issue
// blocks it, or the blocker listing was incomplete and so proves nothing.
type BlockedError struct {
	Ref        string
	Blockers   []string
	Incomplete bool
	Cause      error
}

func (e *BlockedError) Error() string {
	if len(e.Blockers) > 0 {
		return fmt.Sprintf("%s is blocked by %s; finish or close them first, or start anyway with --force", e.Ref, strings.Join(e.Blockers, ", "))
	}
	why := "the listing of open issues was incomplete (page cap reached)"
	if e.Cause != nil {
		why = "the listing of open issues failed: " + e.Cause.Error()
	}
	return fmt.Sprintf("cannot tell whether %s is blocked: %s; start anyway with --force", e.Ref, why)
}

func (e *BlockedError) Unwrap() error { return e.Cause }

// checkBlockers lists the open issues on impl and returns those that block
// ref. A listing that fails or stops at the page cap is incomplete; a backend
// that cannot list issues yields a warning.
func checkBlockers(t *Tracker, impl IssueTracker, backend, scope, id string) (blockers []string, warning string, incomplete bool, cause error) {
	ref := t.Ref(backend, scope, id)
	caps, err := impl.Capabilities()
	if err == nil && !caps.Has(OpListIssues) {
		return nil, fmt.Sprintf("blockers of %s were not checked: %s cannot list issues", ref, backend), false, nil
	}
	if err != nil {
		return nil, "", true, err
	}
	open, complete, err := ListOpenIssues(impl)
	if err != nil {
		return nil, "", true, err
	}
	// BlockerIndex keys issues as backend:id within the listed place.
	for _, by := range BlockerIndex(backend, open)[formatRef(backend, "", id)] {
		_, blocker := ParseIssueRef(by, backend)
		blockers = append(blockers, t.Ref(backend, scope, blocker))
	}
	return blockers, "", !complete, nil
}

// ActiveLink is an active change that links an issue. Worktree is empty for
// the worktree StartFromIssue ran in.
type ActiveLink struct {
	Slug     string
	Worktree string
}

// activeLinksTo returns the active changes in every worktree of repoRoot's
// repository whose manifests list ref, except slug in repoRoot itself.
func activeLinksTo(repoRoot string, t *Tracker, ref, slug string) []ActiveLink {
	here := canonicalRoot(repoRoot)
	var out []ActiveLink
	for _, wt := range worktreesOf(repoRoot) {
		dir := canonicalRoot(wt.Path)
		slugs, err := ListChanges(dir)
		if err != nil {
			continue
		}
		for _, s := range slugs {
			if dir == here && s == slug {
				continue
			}
			raw, err := os.ReadFile(changeFilePath(dir, s))
			if err != nil {
				continue
			}
			man, err := ParseChangeMarkdown(string(raw), changeFilePath(dir, s))
			if err != nil {
				continue
			}
			for _, r := range man.Issues {
				if t.canonicalRef(r) == ref {
					link := ActiveLink{Slug: s}
					if dir != here {
						link.Worktree = dir
					}
					out = append(out, link)
					break
				}
			}
		}
	}
	return out
}

// StartFromIssue links issue ref to change slug in both directions. It reads
// the issue first and creates nothing if that fails. It creates the change
// when missing, fills User request only while it is template text, adds the
// ref to the manifest's issues list, and queues a transition to started plus
// an update that adds this change's SDDRef. Unstable until v1.
func StartFromIssue(repoRoot string, t *Tracker, ref, slug string) (StartResult, error) {
	return StartFromIssueWith(repoRoot, t, ref, slug, StartOptions{})
}

// StartFromIssueWith is StartFromIssue with options. Between reading the
// issue and creating the change it lists the open issues on the issue's own
// backend and refuses (BlockedError, nothing created) while one of them blocks
// it, unless opts.Force. Unstable until v1.
func StartFromIssueWith(repoRoot string, t *Tracker, ref, slug string, opts StartOptions) (StartResult, error) {
	slug = strings.TrimSpace(slug)
	if !ValidChangeSlug(slug) {
		return StartResult{}, fmt.Errorf("invalid change slug %q", slug)
	}
	r, err := t.ResolveRef(ref)
	if err != nil {
		return StartResult{}, err
	}
	backend := r.Backend
	impl, err := t.For(backend, r.Scope)
	if err != nil {
		return StartResult{}, err
	}
	is, err := impl.GetIssue(r.ID)
	if err != nil {
		return StartResult{}, err
	}
	if is.IsDomain() {
		return StartResult{}, fmt.Errorf("tracker start: %s is a domain, not work to start; start one of its issues", t.Ref(backend, r.Scope, is.ID))
	}
	// Refused before the change or its manifest is written.
	if err := t.checkHandEdit(); err != nil {
		return StartResult{}, err
	}
	res := StartResult{Slug: slug, Ref: t.Ref(backend, r.Scope, is.ID)}
	me, canAssign, err := startIdentity(t, impl, backend, r.Scope, res.Ref, opts.Take)
	if err != nil {
		return res, err
	}
	var (
		blockers   []string
		warn       string
		incomplete bool
		cause      error
	)
	if !opts.Fresh {
		blockers, warn, incomplete, cause = checkBlockers(t, impl, backend, r.Scope, is.ID)
	}
	if warn != "" {
		res.Warnings = append(res.Warnings, warn)
	}
	res.Blockers = blockers
	switch {
	case len(blockers) > 0 && !opts.Force:
		return res, &BlockedError{Ref: res.Ref, Blockers: blockers}
	case incomplete && !opts.Force:
		return res, &BlockedError{Ref: res.Ref, Incomplete: true, Cause: cause}
	case len(blockers) > 0 || incomplete:
		res.Forced = true
	}
	assign, err := planAssignment(&res, is, me, canAssign, opts)
	if err != nil {
		return res, err
	}
	res.AlsoActive = activeLinksTo(repoRoot, t, res.Ref, slug)
	path := changeFilePath(repoRoot, slug)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := NewChange(repoRoot, slug); err != nil {
			return res, err
		}
		res.Created = true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	text := string(raw)
	man, err := ParseChangeMarkdown(text, path)
	if err != nil {
		return res, err
	}
	if strings.Contains(sectionMarkdown(text, "User request"), "(TBD") {
		body := is.Title
		if strings.TrimSpace(is.Description) != "" {
			body += "\n\n" + strings.TrimSpace(is.Description)
		}
		body += "\n\nTracker: `" + res.Ref + "`"
		if is.URL != "" {
			body += " (" + is.URL + ")"
		}
		text = replaceSection(text, "User request", body)
	}
	refs := []string{}
	have := false
	for _, r := range man.Issues {
		n := t.canonicalRef(r)
		refs = append(refs, n)
		have = have || n == res.Ref
	}
	if !have {
		refs = append(refs, res.Ref)
	}
	if text, err = setManifestIssues(text, refs); err != nil {
		return res, err
	}
	if man.Domain == "" {
		if id, warn := parentDomain(impl, backend, is); id != "" {
			if edited, err := setManifestDomain(text, id); err != nil {
				res.Warnings = append(res.Warnings, "domain "+id+" not added to the manifest: "+err.Error())
			} else {
				text = edited
			}
		} else if warn != "" {
			res.Warnings = append(res.Warnings, warn)
		}
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return res, err
	}
	sref := SDDRef{Repo: RepoName(repoRoot), Project: t.Project(), Change: slug, Branch: gitBranch(repoRoot)}
	scope := t.stampScope(backend, r.Scope)
	upd, err := queueEntry(repoRoot, "start:"+slug+":"+res.Ref+":update", OpUpdateIssue, backend, scope, is.ID, outboxUpdateArgs{Input: UpdateIssueInput{AddRefs: []SDDRef{sref}}})
	if err != nil {
		return res, err
	}
	tr, err := queueEntry(repoRoot, "start:"+slug+":"+res.Ref+":transition", OpTransitionIssue, backend, scope, is.ID, outboxTransitionArgs{Category: CategoryStarted, Native: t.Native(CategoryStarted), Hold: t.ReviewStatus()})
	if err != nil {
		return res, err
	}
	entries := []OutboxEntry{upd, tr}
	if assign {
		// Last, so that no other write of the issue waits behind it.
		in := outboxUpdateArgs{Input: UpdateIssueInput{SetAssignee: &me}, Take: opts.Take}
		as, err := queueEntry(repoRoot, "start:"+slug+":"+res.Ref+":assign", OpUpdateIssue, backend, scope, is.ID, in)
		if err != nil {
			return res, err
		}
		entries = append(entries, as)
		res.AssignQueued = true
	}
	_, err = appendOutbox(repoRoot, entries)
	return res, err
}

// deferredBullets returns the bullets of a change's Deferred section.
func deferredBullets(text string) []string {
	var out []string
	for _, line := range strings.Split(sectionMarkdown(text, "Deferred"), "\n") {
		trim := strings.TrimSpace(line)
		if !strings.HasPrefix(trim, "- ") && !strings.HasPrefix(trim, "* ") {
			continue
		}
		b := strings.TrimSpace(trim[2:])
		if b == "" || strings.HasPrefix(b, "(Optional") || strings.HasPrefix(b, "(TBD") {
			continue
		}
		out = append(out, b)
	}
	return out
}

// QueueDeferredIssues queues one create per Deferred bullet of slug. Each
// create's client_ref comes from the change and the bullet text, so a re-run
// never duplicates an issue, even while earlier creates are still pending.
// The issues carry role "deferred" and are not added to the manifest.
func QueueDeferredIssues(repoRoot string, t *Tracker, slug string) (int, error) {
	path := changeFilePath(repoRoot, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	repo := RepoName(repoRoot)
	// Skip bullets that already have an issue, so a re-run long after the
	// first one does not depend on the backend's idempotency window. A failed
	// list keeps the old behaviour: the backend's client_ref check.
	have := map[string]bool{}
	if existing, err := t.ListIssues(IssueFilter{Change: slug}); err == nil {
		for _, is := range existing {
			if is.ClientRef != "" {
				have[is.ClientRef] = true
			}
		}
	}
	var entries []OutboxEntry
	for _, b := range deferredBullets(string(raw)) {
		title := truncateRunes(strings.ReplaceAll(b, "`", ""), 120)
		cref := NewClientRef(repo, slug, "deferred\x00"+b, "")
		if have[cref] {
			continue
		}
		in := CreateIssueInput{
			Title:       title,
			Description: b + "\n\nDeferred from qrtx change `" + slug + "`.",
			Category:    CategoryBacklog,
			Refs:        []SDDRef{{Repo: repo, Project: t.Project(), Change: slug, Role: "deferred"}},
			ClientRef:   cref,
		}
		e, err := queueEntry(repoRoot, "deferred:"+slug+":"+cref, OpCreateIssue, t.Backend, t.Scope(), "", in)
		if err != nil {
			return 0, err
		}
		e.ClientRef = cref
		entries = append(entries, e)
	}
	added, err := appendOutbox(repoRoot, entries)
	return len(added), err
}

// queueArchiveTracker queues the tracker writes for archiving slug and
// returns their sequence numbers. With no linked issue it does nothing.
func queueArchiveTracker(repoRoot, slug string, man *ChangeManifest, archivedAs string, requirements int) ([]int, error) {
	if len(man.Issues) == 0 {
		return nil, nil
	}
	s, _, err := loadTrackerSettings(repoRoot)
	if err != nil {
		return nil, err
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return nil, err
	}
	others, err := linkedByOtherChanges(repoRoot, t, slug)
	if err != nil {
		return nil, err
	}
	repo := RepoName(repoRoot)
	// Existing phase subtasks reach their final state before the issue they are
	// under is completed.
	entries, err := archiveMirrorEntries(repoRoot, slug)
	if err != nil {
		return nil, err
	}
	for _, issue := range man.Issues {
		r, err := t.ResolveRef(issue)
		if err != nil {
			return nil, err
		}
		backend, id := r.Backend, r.ID
		ref := t.Ref(backend, r.Scope, id)
		if s.Comments != "off" {
			msg := fmt.Sprintf("qrtx change `%s` was archived in %s as `%s`.", slug, repo, archivedAs)
			if s.Comments == "summary" && requirements > 0 {
				msg += fmt.Sprintf(" It promised %d requirement(s); see its Scenarios for what was tested.", requirements)
			}
			if others[ref] {
				msg += " Another active change still links this issue, so it stays open."
			}
			e, err := queueEntry(repoRoot, "archive:"+slug+":"+ref+":comment", OpComment, backend, t.stampScope(backend, r.Scope), id, outboxCommentArgs{Markdown: msg})
			if err != nil {
				return nil, err
			}
			e.ClientRef = NewClientRef(repo, slug, "archive-comment\x00"+ref, "")
			entries = append(entries, e)
		}
		if !others[ref] {
			// With a review status the card waits there until the work merges
			// (`tracker land`); without one archive completes it as before.
			key, args := "archive:"+slug+":"+ref+":transition", outboxTransitionArgs{Category: CategoryCompleted, Native: s.StatusMap[CategoryCompleted]}
			if t.ReviewStatus() != "" {
				key, args = "review:"+slug+":"+ref+":transition", reviewTransition(t)
			}
			e, err := queueEntry(repoRoot, key, OpTransitionIssue, backend, t.stampScope(backend, r.Scope), id, args)
			if err != nil {
				return nil, err
			}
			entries = append(entries, e)
		}
	}
	return appendOutbox(repoRoot, entries)
}

// parentDomain returns the domain id of the issue's parent when that parent is
// a domain's parent issue. A parent that cannot be read gives a warning.
func parentDomain(impl IssueTracker, backend string, is Issue) (id, warn string) {
	pid := parentID(is, backend)
	if pid == "" {
		return "", ""
	}
	par, err := impl.GetIssue(pid)
	if err != nil {
		return "", "domain not read from the parent issue: " + err.Error()
	}
	for _, r := range par.Refs {
		if r.Role == RoleDomain && r.Domain != "" {
			return r.Domain, ""
		}
	}
	return "", ""
}
