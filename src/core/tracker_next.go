package qrtx

import (
	"fmt"
	"time"
)

// NextIssues returns up to count issues to work on next, best first: open
// issues that are not started, not a phase or domain parent, not blocked by an
// open issue, not assigned and not claimed by another live session. Order is
// priority (1 first, none last), then the tracker's own. who is the caller,
// whose own claim does not hide an issue. It writes nothing; a sync state it
// cannot read is a warning and counts as no claims. The result is never nil.
func NextIssues(t *Tracker, repoRoot string, who SessionInfo, now time.Time, count int) (next []Issue, warnings []string, err error) {
	next = []Issue{}
	open, complete, err := ListOpenIssues(t.IssueTracker)
	if err != nil {
		return next, nil, err
	}
	if !complete {
		warnings = append(warnings, "the open-issue listing was incomplete; some issues may be missing")
	}
	blockers := BlockerIndex(t.Backend, open)
	held := map[string]bool{}
	claims, cerr := ReadScopedClaims(repoRoot, now)
	if cerr != nil {
		warnings = append(warnings, fmt.Sprintf("claims not checked: %v", cerr))
	}
	for _, c := range claims {
		if c.Live && c.Session != who.ID {
			held[t.canonicalMoved(c.Key)] = true
		}
	}
	list := WithoutDomains(WithoutPhases(open))
	SortByPriority(list)
	for _, is := range list {
		if is.Status.Category != CategoryBacklog && is.Status.Category != CategoryUnstarted {
			continue
		}
		ref := t.Ref("", "", is.ID)
		if len(blockers[ref]) > 0 || isAssigned(is) || held[t.canonicalMoved(ref)] {
			continue
		}
		next = append(next, is)
		if count > 0 && len(next) >= count {
			break
		}
	}
	return next, warnings, nil
}
