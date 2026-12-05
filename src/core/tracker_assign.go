package qrtx

import (
	"fmt"
	"strings"
)

// AssignedError is returned when an issue is held by someone other than the
// user and the caller did not say what to do about it.
type AssignedError struct {
	Ref      string
	Assigned string
	// Hint names the flags that go on anyway.
	Hint string
}

func (e *AssignedError) Error() string {
	return fmt.Sprintf("%s is assigned to %s; %s", e.Ref, e.Assigned, e.Hint)
}

// holders names an issue's assignees for a message: the shown name and the
// ids, whichever it has.
func holders(is Issue) string {
	ids := strings.Join(is.AssigneeIDs, ", ")
	switch {
	case is.Assignee != "" && ids != "" && is.Assignee != ids:
		return fmt.Sprintf("%s (%s)", is.Assignee, ids)
	case ids != "":
		return ids
	default:
		return is.Assignee
	}
}

// AssigneeLabel is how list and get show an issue's assignee: the name its
// backend gives, else the ids; empty when it has none.
func AssigneeLabel(is Issue) string {
	if is.Assignee != "" {
		return is.Assignee
	}
	return strings.Join(is.AssigneeIDs, ", ")
}

// isAssigned reports whether the issue has any assignee, by id or name.
func isAssigned(is Issue) bool { return len(is.AssigneeIDs) > 0 || is.Assignee != "" }

// identityAndCaps finds the user's id and whether the plugin can assign.
func identityAndCaps(t *Tracker, impl IssueTracker, backend, scope string) (me string, canAssign bool, err error) {
	if scope == "" {
		scope = t.Scope()
	}
	me, err = Identity(backend, scope)
	if err != nil {
		return "", false, err
	}
	caps, cerr := impl.Capabilities()
	return me, cerr == nil && caps.Assign, nil
}

// startIdentity is identityAndCaps for a start; a take needs both an
// identity and the capability, any other start goes on without them.
func startIdentity(t *Tracker, impl IssueTracker, backend, scope, ref string, take bool) (me string, canAssign bool, err error) {
	me, canAssign, err = identityAndCaps(t, impl, backend, scope)
	if err != nil {
		return "", false, err
	}
	if take {
		switch {
		case me == "":
			return "", false, fmt.Errorf("cannot take %s: no identity is set for %s (see %s in docs/providers.md)", ref, backend, IdentityFileName)
		case !canAssign:
			return "", false, fmt.Errorf("cannot take %s: the %s plugin does not declare assign support (is it up to date?)", ref, backend)
		}
	}
	return me, canAssign, nil
}

// planAssignment applies the assignee rules of a start: it refuses an issue
// someone else holds, records warnings for what it cannot check, and says
// whether an assignment of the user is to be queued.
func planAssignment(res *StartResult, is Issue, me string, canAssign bool, opts StartOptions) (assign bool, err error) {
	assigned := isAssigned(is)
	switch {
	case me == "" || (assigned && len(is.AssigneeIDs) == 0):
		// The user, or the holder's id, is unknown: nothing to compare.
		if assigned {
			why := "no identity is set"
			if me != "" {
				why = "the plugin reports no assignee ids"
			}
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s is assigned to %s; not checked whether that is you: %s", res.Ref, holders(is), why))
		}
		return false, nil
	case len(is.AssigneeIDs) > 0 && !is.HoldsAssignee(me):
		switch {
		case opts.Take:
			res.Taken = true
			return true, nil
		case opts.Force:
			res.LeftAssigned = holders(is)
			return false, nil
		}
		return false, &AssignedError{Ref: res.Ref, Assigned: holders(is), Hint: "start it anyway with --force (leaves them as assignee) or --take (assigns you)"}
	case assigned:
		return false, nil // already the user's
	case !canAssign:
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s was not assigned to you: its plugin does not declare assign support", res.Ref))
		return false, nil
	}
	return true, nil
}

// dropWarning drops an outbox entry and puts its text in the drain report.
type dropWarning struct{ msg string }

func (d *dropWarning) Error() string        { return d.msg }
func (d *dropWarning) Is(target error) bool { return target == errDropEntry }

// sendAssignment sends a queued assignment of the user. Without take it first
// reads the issue: it sends nothing when the user holds it already, and drops
// the entry, with a warning, when someone else holds it by now. A refused
// write is dropped too, so it never blocks the issue's other entries.
func sendAssignment(impl IssueTracker, e OutboxEntry, a outboxUpdateArgs) error {
	me := *a.Input.SetAssignee
	if !a.Take {
		is, err := impl.GetIssue(e.IssueID)
		if err != nil {
			return err
		}
		switch {
		case is.HoldsAssignee(me) && len(is.AssigneeIDs) == 1:
			return nil
		case isAssigned(is):
			return &dropWarning{msg: fmt.Sprintf("%s %s was assigned to %s before qrtx could assign you; left as it is", e.Backend, e.IssueID, holders(is))}
		}
	}
	_, err := impl.UpdateIssue(e.IssueID, a.Input)
	if err != nil {
		switch adapterCode(err) {
		case ErrCodeInvalid, ErrCodeNotFound, ErrCodeUnsupported:
			return &dropWarning{msg: fmt.Sprintf("%s %s: the assignment was refused and dropped: %v", e.Backend, e.IssueID, err)}
		}
	}
	return err
}

// SetAssignee assigns the user (assign) or clears the assignees (unassign) on
// ref at once, and checks the issue the plugin returns. Assigning an issue
// someone else holds needs override (--take); clearing one the user does not
// hold needs it too (--force). Unstable until v1.
func SetAssignee(t *Tracker, ref string, assign, override bool) (Issue, error) {
	r, err := t.ResolveRef(ref)
	if err != nil {
		return Issue{}, err
	}
	impl, err := t.For(r.Backend, r.Scope)
	if err != nil {
		return Issue{}, err
	}
	full := t.Ref(r.Backend, r.Scope, r.ID)
	me, canAssign, err := identityAndCaps(t, impl, r.Backend, r.Scope)
	if err != nil {
		return Issue{}, err
	}
	if !canAssign {
		return Issue{}, fmt.Errorf("cannot change the assignee of %s: the %s plugin does not declare assign support (is it up to date?)", full, r.Backend)
	}
	// Unassigning with --force needs no identity.
	if me == "" && (assign || !override) {
		return Issue{}, fmt.Errorf("cannot change the assignee of %s: no identity is set for %s (see %s in docs/providers.md)", full, r.Backend, IdentityFileName)
	}
	is, err := impl.GetIssue(r.ID)
	if err != nil {
		return Issue{}, err
	}
	held := is.HoldsAssignee(me) && me != ""
	if assign {
		if held && len(is.AssigneeIDs) == 1 {
			return is, nil
		}
		if isAssigned(is) && !held && !override {
			return is, &AssignedError{Ref: full, Assigned: holders(is), Hint: "assign it to you anyway with --take"}
		}
	} else {
		if !isAssigned(is) {
			return is, nil
		}
		if !(held && len(is.AssigneeIDs) == 1) && !override {
			return is, &AssignedError{Ref: full, Assigned: holders(is), Hint: "clear it anyway with --force"}
		}
	}
	want := ""
	if assign {
		want = me
	}
	got, err := impl.UpdateIssue(r.ID, UpdateIssueInput{SetAssignee: &want})
	if err != nil {
		return Issue{}, err
	}
	switch {
	case assign && !(got.HoldsAssignee(me) && len(got.AssigneeIDs) == 1):
		return got, fmt.Errorf("tracker %s did not store the assignee on %s (update_issue ignored set_assignee)", r.Backend, ref)
	case !assign && len(got.AssigneeIDs) > 0:
		return got, fmt.Errorf("tracker %s did not clear the assignee on %s (update_issue ignored set_assignee)", r.Backend, ref)
	}
	return got, nil
}
