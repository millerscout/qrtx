package qrtx

import (
	"fmt"
	"strings"
)

// MoveResult says what MoveIssues did to one card.
type MoveResult struct {
	Ref string
	// From is the status read before the write and To the one read after it;
	// To is empty when Unknown.
	From, To IssueStatus
	// Assignee names who holds the card, "" when nobody does.
	Assignee string
	// Err is why the card did not move; nil when it moved or already was there.
	Err error
	// Unknown is set with Err when the card could not be read after the write.
	Unknown bool
	// Warn is the error of a write that changed the card all the same.
	Warn error
}

type moveCard struct {
	ref     string
	backend string
	id      string
	impl    IssueTracker
	before  Issue
}

// MoveIssues sets each card of refs to the status to names: a category word,
// sent with its status_map name, or a board status name. Every card is checked
// before the first write, and an error means none was written. A write that
// fails is in that card's result, and the others are still moved.
func MoveIssues(repoRoot string, t *Tracker, refs []string, to string) ([]MoveResult, error) {
	cards, err := moveCards(repoRoot, t, refs, to)
	if err != nil {
		return nil, err
	}
	out := make([]MoveResult, 0, len(cards))
	for _, c := range cards {
		out = append(out, moveOne(t, c, to))
	}
	return out, nil
}

// moveCards resolves and reads every ref and refuses the move as a whole.
func moveCards(repoRoot string, t *Tracker, refs []string, to string) ([]moveCard, error) {
	queued, err := ListOutbox(repoRoot)
	if err != nil {
		return nil, err
	}
	var cards []moveCard
	seen := map[string]bool{}
	for _, ref := range refs {
		r, err := t.ResolveRef(ref)
		if err != nil {
			return nil, err
		}
		typed := t.Ref(r.Backend, r.Scope, r.ID)
		if !ValidCategory(to) && (r.Backend == fileBackendName || r.Backend == "github") {
			return nil, fmt.Errorf("%s: the %s backend has no status %q; use %s", typed, r.Backend, to, strings.Join(StatusCategories, ", "))
		}
		impl, err := t.For(r.Backend, r.Scope)
		if err != nil {
			return nil, err
		}
		is, err := impl.GetIssue(r.ID)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", typed, err)
		}
		// The adapter's id, so another spelling of a card is the same card.
		name := t.Ref(r.Backend, r.Scope, is.ID)
		if seen[name] {
			continue
		}
		seen[name] = true
		for _, e := range queued {
			// A later drain would send the queued change and undo the move.
			if e.Op == OpTransitionIssue && !e.Failed && e.Backend == r.Backend && (e.IssueID == is.ID || e.IssueID == r.ID) &&
				samePlaceScope(e.Scope, t.stampScope(r.Backend, r.Scope)) {
				return nil, fmt.Errorf("%s: a status change is waiting in the outbox (entry %d); wait for it to be sent, or drop it with `%s tracker outbox --drop %d`", name, e.Seq, CLIName, e.Seq)
			}
		}
		cards = append(cards, moveCard{ref: name, backend: r.Backend, id: is.ID, impl: impl, before: is})
	}
	return cards, nil
}

// named reports whether the card's status already is the board status to.
func (c moveCard) named(to string) bool {
	name := c.before.Status.Name
	if sameStatus(name, to) {
		return true
	}
	// Jira shows the resolution after the name: "Done (Won't Do)".
	if c.backend == "jira" && strings.HasSuffix(name, ")") {
		if i := strings.LastIndex(name, " ("); i > 0 {
			return sameStatus(name[:i], to)
		}
	}
	return false
}

// moveOne writes one card and reads it back, because a write can fail after it
// changed the card and Kaneo answers one without reading what it stored.
func moveOne(t *Tracker, c moveCard, to string) MoveResult {
	res := MoveResult{Ref: c.ref, From: c.before.Status, To: c.before.Status, Assignee: AssigneeLabel(c.before)}
	byCategory := ValidCategory(to)
	category, native := to, ""
	if byCategory {
		native = t.Native(to)
	} else {
		if c.named(to) {
			return res
		}
		category, native = c.before.Status.Category, to
		if category == CategoryCanceled {
			category = CategoryUnstarted // so Jira adds no resolution
		}
	}
	wrote, werr := c.impl.TransitionIssue(c.id, category, native)
	after, err := c.impl.GetIssue(c.id)
	if err != nil {
		res.To, res.Unknown = IssueStatus{}, true
		if werr != nil {
			res.Err = werr
		} else {
			res.Err = fmt.Errorf("the card could not be read back: %w", err)
		}
		return res
	}
	res.To, res.Assignee = after.Status, AssigneeLabel(after)
	got := after.Status.Category
	inCategory := !byCategory || got == to ||
		to == CategoryBacklog && got == CategoryUnstarted && (c.backend == "jira" || c.backend == "github")
	switch {
	case werr != nil:
		if after.Status == c.before.Status || !inCategory {
			res.Err = werr
		} else {
			res.Warn = werr
		}
	case after.Status != wrote.Status:
		res.Err = fmt.Errorf("the board answered %q but did not store it", StatusLabel(wrote.Status))
	case !inCategory:
		res.Err = fmt.Errorf("the card is not %s after the write", to)
	}
	return res
}

// StatusLabel is a status's name, or its category when it has none.
func StatusLabel(s IssueStatus) string {
	if s.Name != "" {
		return s.Name
	}
	return s.Category
}
