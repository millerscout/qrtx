package qrtx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// landWindow bounds how far back `tracker land` with no slug looks for
// archived changes, so a long history costs no tracker reads.
const landWindow = 60 * 24 * time.Hour

// linkedByOtherChanges returns the canonical refs that an active change other
// than slug links. Those cards stay where they are until that change finishes.
func linkedByOtherChanges(repoRoot string, t *Tracker, slug string) (map[string]bool, error) {
	others := map[string]bool{}
	slugs, err := ListChanges(repoRoot)
	if err != nil {
		return nil, err
	}
	for _, other := range slugs {
		if other == slug {
			continue
		}
		om, err := ParseChangeFile(repoRoot, other)
		if err != nil {
			continue
		}
		for _, r := range om.Issues {
			others[t.canonicalRef(r)] = true
		}
	}
	return others, nil
}

// reviewTransition is the queued move of a card to the review status. It never
// moves a card back, and a board without that status drops the write with a
// warning instead of leaving it in the outbox.
func reviewTransition(t *Tracker) outboxTransitionArgs {
	return outboxTransitionArgs{Category: CategoryStarted, Native: t.ReviewStatus(), NoRegress: true, DropMissing: true}
}

// QueueReview queues the move of slug's linked cards to the review status and
// returns how many writes it queued. It does nothing when tracker.review_status
// is unset, when the change links no issue, or for a card that another active
// change still links.
func QueueReview(repoRoot, slug string) (int, error) {
	s, _, err := loadTrackerSettings(repoRoot)
	if err != nil || s.ReviewStatus == "" {
		return 0, err
	}
	man, err := ParseChangeFile(repoRoot, slug)
	if err != nil || len(man.Issues) == 0 {
		return 0, err
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return 0, err
	}
	others, err := linkedByOtherChanges(repoRoot, t, slug)
	if err != nil {
		return 0, err
	}
	var entries []OutboxEntry
	for _, issue := range man.Issues {
		r, err := t.ResolveRef(issue)
		if err != nil {
			return 0, err
		}
		ref := t.Ref(r.Backend, r.Scope, r.ID)
		if others[ref] {
			continue
		}
		e, err := queueEntry(repoRoot, "review:"+slug+":"+ref+":transition", OpTransitionIssue, r.Backend, t.stampScope(r.Backend, r.Scope), r.ID, reviewTransition(t))
		if err != nil {
			return 0, err
		}
		entries = append(entries, e)
	}
	added, err := appendOutbox(repoRoot, entries)
	return len(added), err
}

// ReviewAfterApply moves slug's cards to the review status once finish-apply
// has passed every gate. It is best effort: a tracker that cannot be reached
// leaves the write queued and prints a warning, and never fails the apply.
func ReviewAfterApply(repoRoot, slug string, stderr io.Writer) {
	n, err := QueueReview(repoRoot, slug)
	if err != nil {
		fmt.Fprintf(stderr, "warning: tracker review: %v\n", err)
		return
	}
	if n == 0 {
		return
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		fmt.Fprintf(stderr, "warning: tracker: %v; the review move stays queued (%s tracker outbox)\n", err, CLIName)
		return
	}
	rep := DrainOutbox(repoRoot, t)
	for _, w := range rep.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	if rep.Pending > 0 {
		fmt.Fprintf(stderr, "tracker: %d pending (%s tracker outbox)\n", rep.Pending, CLIName)
	}
}

// LandResult reports what `tracker land` queued.
type LandResult struct {
	Queued int
	Refs   []string
}

// QueueLand queues the move to the final status for the cards of archived
// changes once their work has merged. With a slug it lands that change; with
// none it lands every change archived within landWindow whose card still sits
// in the review status. A card an active change still links is skipped, and
// the write never moves a card back from a later status.
func QueueLand(repoRoot, slug string) (LandResult, error) {
	var res LandResult
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return res, err
	}
	if slug == "" && t.ReviewStatus() == "" {
		return res, nil
	}
	dirs, err := archivedChangeDirs(repoRoot, slug)
	if err != nil {
		return res, err
	}
	others, err := linkedByOtherChanges(repoRoot, t, "")
	if err != nil {
		return res, err
	}
	seen := map[string]bool{}
	var entries []OutboxEntry
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(d.path, changeFileName))
		if err != nil {
			continue
		}
		man, err := ParseChangeMarkdown(string(raw), d.path)
		if err != nil {
			continue
		}
		for _, issue := range man.Issues {
			r, err := t.ResolveRef(issue)
			if err != nil {
				continue
			}
			ref := t.Ref(r.Backend, r.Scope, r.ID)
			if others[ref] || seen[ref] {
				continue
			}
			seen[ref] = true
			if slug == "" {
				// Only cards still waiting in review; skip the rest without a write.
				impl, err := t.For(r.Backend, r.Scope)
				if err != nil {
					continue
				}
				is, err := impl.GetIssue(r.ID)
				if err != nil || !sameStatus(is.Status.Name, t.ReviewStatus()) {
					continue
				}
			}
			e, err := landEntry(repoRoot, t, d.slug, ref, r)
			if err != nil {
				return res, err
			}
			entries = append(entries, e)
			res.Refs = append(res.Refs, ref)
		}
	}
	added, err := appendOutbox(repoRoot, entries)
	res.Queued = len(added)
	return res, err
}

// landEntry is the queued move of slug's card to the final status; it never
// moves a card back from a later one.
func landEntry(repoRoot string, t *Tracker, slug, ref string, r IssueRef) (OutboxEntry, error) {
	return queueEntry(repoRoot, "land:"+slug+":"+ref+":transition", OpTransitionIssue, r.Backend, t.stampScope(r.Backend, r.Scope), r.ID,
		outboxTransitionArgs{Category: CategoryCompleted, Native: t.Native(CategoryCompleted), NoRegress: true})
}

type archivedChange struct {
	slug, path string
}

// archivedChangeDirs lists archive/<date>-<slug> folders: the one named slug,
// or with an empty slug every folder dated within landWindow.
func archivedChangeDirs(repoRoot, slug string) ([]archivedChange, error) {
	root := filepath.Join(changesRoot(repoRoot), archiveDirName)
	ents, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []archivedChange
	for _, ent := range ents {
		name := ent.Name()
		if !ent.IsDir() || len(name) < len("2006-01-02-x") {
			continue
		}
		when, err := time.Parse("2006-01-02", name[:10])
		if err != nil {
			continue
		}
		rest := name[11:]
		switch {
		case slug != "":
			if rest != slug {
				continue
			}
		case time.Since(when) > landWindow:
			continue
		}
		out = append(out, archivedChange{slug: rest, path: filepath.Join(root, name)})
	}
	return out, nil
}

// CardResult reports what EnsureCard did.
type CardResult struct {
	// Ref is the card the change is linked to, "" when none was made.
	Ref string
	// Skipped says why no card was made, "" when one was.
	Skipped string
	// Notice is set when the skip is one the user should hear about even from
	// a command that makes cards on the side (a finished card of a reused slug).
	Notice string
	Start  StartResult
}

// EnsureCardAfter is EnsureCard for a command that runs it on the side
// (`change new`, `finish-propose`): it opens the tracker, makes and starts the
// card, sends the queued writes now, and only ever warns. The change is never
// blocked by the tracker; a move that cannot be sent stays in the outbox.
func EnsureCardAfter(repoRoot, slug string, stdout, stderr io.Writer) {
	ensureCardAfter(repoRoot, slug, false, stdout, stderr)
}

// EnsureCardAfterNew is EnsureCardAfter for `change new`, which has just made
// the change folder: it makes the card with EnsureCardFresh.
func EnsureCardAfterNew(repoRoot, slug string, stdout, stderr io.Writer) {
	ensureCardAfter(repoRoot, slug, true, stdout, stderr)
}

func ensureCardAfter(repoRoot, slug string, fresh bool, stdout, stderr io.Writer) {
	// A change that already links a card needs no tracker at all.
	if man, err := ParseChangeFile(repoRoot, slug); err == nil && len(man.Issues) > 0 {
		return
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		fmt.Fprintf(stderr, "warning: no card for %s: %v; run `%s tracker card %s` later\n", slug, err, CLIName, slug)
		return
	}
	if !t.AutoCard() {
		return
	}
	ensure := EnsureCard
	if fresh {
		ensure = EnsureCardFresh
	}
	res, err := ensure(repoRoot, t, slug, "")
	if err != nil {
		fmt.Fprintf(stderr, "warning: no card for %s: %v; run `%s tracker card %s` later\n", slug, err, CLIName, slug)
		return
	}
	if res.Notice != "" {
		fmt.Fprintf(stdout, "no card: %s\n", res.Notice)
	}
	if res.Ref == "" {
		return
	}
	for _, w := range res.Start.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	rep := DrainOutbox(repoRoot, t)
	for _, w := range rep.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	if rep.Pending > 0 {
		fmt.Fprintf(stderr, "tracker: %d pending (%s tracker outbox)\n", rep.Pending, CLIName)
	}
	fmt.Fprintf(stdout, "card %s started for %s\n", res.Ref, slug)
}

// humanTitle turns a change slug into a card title.
func humanTitle(slug string) string {
	s := strings.ReplaceAll(slug, "-", " ")
	if s == "" {
		return slug
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// EnsureCard gives a change that has no card one: it creates the card on the
// configured tracker, links it under issues: and starts it, so a change begun
// from a slug shows on the board like one begun from an issue. It makes no
// card on the file backend unless tracker.auto_card is on, nor for a change
// that already links an issue. A client_ref fixed by repo and slug keeps a
// retry from creating a second card. Any tracker failure is returned for the
// caller to report; the change itself is never blocked.
func EnsureCard(repoRoot string, t *Tracker, slug, title string) (CardResult, error) {
	res, title, skip, err := cardGuards(repoRoot, t, slug, title)
	if skip || err != nil {
		return res, err
	}
	var is Issue
	existing, _ := t.ListIssues(IssueFilter{Change: slug})
	var open *Issue
	for i := range existing {
		if c := existing[i].Status.Category; c != CategoryCompleted && c != CategoryCanceled {
			open = &existing[i]
			break
		}
	}
	switch {
	case open != nil:
		is = *open
	case len(existing) > 0:
		// A reused slug: starting its finished card again would reopen old work.
		res.Skipped = "the slug already has a finished card " + t.Ref("", "", existing[0].ID) + "; use a new slug, or `" + CLIName + " tracker start <ref> " + slug + "` to reopen it on purpose"
		res.Notice = res.Skipped
		return res, nil
	default:
		created, err := createCard(repoRoot, t, slug, title)
		if err != nil {
			return res, err
		}
		is = created
	}
	ref := t.Ref("", "", is.ID)
	start, err := StartFromIssueWith(repoRoot, t, ref, slug, StartOptions{})
	res.Ref, res.Start = ref, start
	return res, err
}

// cardGuards runs the checks EnsureCard and EnsureCardFresh share. skip is
// true when no card is to be made; res then says why.
func cardGuards(repoRoot string, t *Tracker, slug, title string) (res CardResult, outTitle string, skip bool, err error) {
	if !ValidChangeSlug(slug) {
		return res, "", true, fmt.Errorf("invalid change slug %q", slug)
	}
	if !t.AutoCard() {
		res.Skipped = "tracker.auto_card is off for this tracker"
		return res, "", true, nil
	}
	if man, err := ParseChangeFile(repoRoot, slug); err == nil && len(man.Issues) > 0 {
		res.Skipped = "the change already links " + man.Issues[0]
		return res, "", true, nil
	}
	if strings.TrimSpace(title) == "" {
		title = humanTitle(slug)
	}
	return res, title, false, nil
}

// createCard creates the change's card. Its client ref is fixed by repo and
// slug, and every plugin answers a repeated ref with the existing issue.
func createCard(repoRoot string, t *Tracker, slug, title string) (Issue, error) {
	created, err := t.CreateIssue(CreateIssueInput{
		Title:       title,
		Description: "Started from qrtx change `" + slug + "`.",
		Category:    CategoryUnstarted,
		Refs:        []SDDRef{{Repo: RepoName(repoRoot), Project: t.Project(), Change: slug}},
		ClientRef:   NewClientRef(RepoName(repoRoot), slug, "card", ""),
	})
	if err != nil {
		return created, err
	}
	RecordCreated(repoRoot, t.Backend, t.Scope(), created)
	return created, nil
}

// archivedHere reports whether a folder under sdd/changes/archive ends with
// the slug: this checkout has finished a change of that name before.
func archivedHere(repoRoot, slug string) bool {
	ents, err := os.ReadDir(filepath.Join(changesRoot(repoRoot), archiveDirName))
	if err != nil {
		return false
	}
	for _, ent := range ents {
		if ent.IsDir() && strings.HasSuffix(ent.Name(), "-"+slug) {
			return true
		}
	}
	return false
}

// EnsureCardFresh is EnsureCard for `change new`, which has just made the
// change folder. With no archived change of that name here it creates the card
// first, without listing the board: the create returns the existing card for
// the same client ref, and the returned card's status decides. Unstarted is
// started with no blocker listing, started is started with its blockers
// checked, finished is named and left alone. Otherwise it is EnsureCard.
func EnsureCardFresh(repoRoot string, t *Tracker, slug, title string) (CardResult, error) {
	res, title, skip, err := cardGuards(repoRoot, t, slug, title)
	if skip || err != nil {
		return res, err
	}
	if archivedHere(repoRoot, slug) {
		return EnsureCard(repoRoot, t, slug, title)
	}
	is, err := createCard(repoRoot, t, slug, title)
	if err != nil {
		return res, err
	}
	ref := t.Ref("", "", is.ID)
	opts := StartOptions{}
	switch is.Status.Category {
	case CategoryCompleted, CategoryCanceled:
		res.Skipped = "the slug already has a finished card " + ref + "; use a new slug, or `" + CLIName + " tracker start <ref> " + slug + "` to reopen it on purpose"
		res.Notice = res.Skipped
		return res, nil
	case CategoryUnstarted, CategoryBacklog:
		opts.Fresh = true
	}
	start, err := StartFromIssueWith(repoRoot, t, ref, slug, opts)
	res.Ref, res.Start = ref, start
	return res, err
}

// LandWarning returns a warning when `tracker land` runs on a branch other than
// the default one. Landing completes cards, so it belongs after the merge: on
// the feature branch the PR has not been reviewed yet. A detached HEAD (CI) or
// a missing default branch gives no warning.
func LandWarning(repoRoot string) string {
	cur := gitBranch(repoRoot)
	def := strings.TrimPrefix(defaultBranchRef(repoRoot), "origin/")
	if cur == "" || def == "" || cur == def {
		return ""
	}
	return "on branch " + cur + ", not " + def + ": land after the pull request has merged, or the card reaches Done before review"
}

// checkReviewStatus tests that the board has tracker.review_status. The
// protocol has no call that lists a board's statuses, so with writes allowed it
// moves a throwaway issue there and cancels it; a refused move is the failure
// a real review move would hit. Read-only, it can only look for an issue that
// already holds the status, and says so when it finds none.
func checkReviewStatus(impl IssueTracker, status string, allowWrites bool) CheckResult {
	const op = "review_status"
	fail := func(err error) CheckResult {
		return CheckResult{Op: op, Detail: fmt.Sprintf("%q: %v; set tracker.review_status to a status the board has, or unset it", status, err)}
	}
	caps, err := impl.Capabilities()
	if err != nil {
		return fail(err)
	}
	if !allowWrites || !caps.Has(OpCreateIssue) || !caps.Has(OpTransitionIssue) {
		if caps.Has(OpListIssues) {
			if list, err := impl.ListIssues(IssueFilter{Limit: 100}); err == nil {
				for _, is := range list {
					if sameStatus(is.Status.Name, status) {
						return CheckResult{Op: op, OK: true, Detail: fmt.Sprintf("%q is held by %s", status, is.ID)}
					}
				}
			}
		}
		return CheckResult{Op: op, OK: true, Detail: fmt.Sprintf("%q not verified: no issue holds it; run with --allow-writes to test it", status)}
	}
	first, err := impl.CreateIssue(CreateIssueInput{
		Title:       "qrtx tracker check review_status " + time.Now().UTC().Format(time.RFC3339),
		Description: "Created by `qrtx tracker check`; safe to delete.",
		ClientRef:   NewClientRef("sdd-check", "", "review_status", NewNonce()),
	})
	if err != nil {
		return fail(err)
	}
	got, err := impl.TransitionIssue(first.ID, CategoryStarted, status)
	_, _ = impl.TransitionIssue(first.ID, CategoryCanceled, "")
	switch {
	case err != nil:
		return fail(err)
	case got.Status.Category != CategoryStarted || !sameStatus(got.Status.Name, status):
		return fail(fmt.Errorf("the board put the issue in %q (%s)", got.Status.Name, got.Status.Category))
	}
	return CheckResult{OK: true, Op: op, Detail: fmt.Sprintf("%q reachable", status)}
}
