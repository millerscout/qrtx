package qrtx

import "fmt"

// parentID returns the bare id of an issue's parent on backend, or "".
func parentID(is Issue, backend string) string {
	if is.Parent == "" {
		return ""
	}
	b, id := ParseIssueRef(is.Parent, backend)
	if b != backend {
		return is.Parent
	}
	return id
}

// parentBackend returns backend's tracker when it declares parent support. It
// reads capabilities only, so a refusal writes nothing.
func parentBackend(t *Tracker, backend, scope, op string) (IssueTracker, error) {
	impl, err := t.For(backend, scope)
	if err != nil {
		return nil, err
	}
	caps, err := impl.Capabilities()
	if err != nil {
		return nil, err
	}
	if !caps.Parent {
		return nil, &TrackerCallError{Backend: backend, Op: op, Err: noParentSupport()}
	}
	return impl, nil
}

// checkAncestors fails when child is parent or one of parent's ancestors, and
// returns parent as the backend spells its id.
func checkAncestors(t *Tracker, impl IssueTracker, backend, scope, child, parent string) (string, error) {
	cycle := fmt.Errorf("tracker parent: %s cannot be a subtask of %s: an issue cannot be its own ancestor", t.Ref(backend, scope, child), t.Ref(backend, scope, parent))
	canonical := ""
	seen := map[string]bool{}
	for cur := parent; cur != "" && !seen[cur]; {
		if cur == child {
			return "", cycle
		}
		seen[cur] = true
		is, err := impl.GetIssue(cur)
		if err != nil {
			return "", err
		}
		if is.ID == child {
			return "", cycle
		}
		if canonical == "" {
			canonical = is.ID
		}
		cur = parentID(is, backend)
	}
	return canonical, nil
}

// SetParent makes the issue ref names a subtask of parentRef, or with an empty
// parentRef leaves it without a parent. It refuses a parent on another backend
// or one that would make an issue its own ancestor, calls UpdateIssue directly
// and checks the returned issue. Unstable until v1.
func SetParent(t *Tracker, ref, parentRef string) (Issue, error) {
	r, err := t.ResolveRef(ref)
	if err != nil {
		return Issue{}, err
	}
	backend, id := r.Backend, r.ID
	parent := ""
	if parentRef != "" {
		p, err := t.ResolveRef(parentRef)
		if err != nil {
			return Issue{}, err
		}
		if p.Backend != backend {
			return Issue{}, fmt.Errorf("tracker parent: %s and %s are on different backends (%s, %s); a parent is an issue of the same backend", ref, parentRef, backend, p.Backend)
		}
		if p.Scope != r.Scope {
			return Issue{}, fmt.Errorf("tracker parent: %s and %s are in different places of %s; a parent is an issue in the same place", ref, parentRef, backend)
		}
		parent = p.ID
	}
	impl, err := parentBackend(t, backend, r.Scope, OpUpdateIssue)
	if err != nil {
		return Issue{}, err
	}
	if parent != "" {
		child, err := impl.GetIssue(id)
		if err != nil {
			return Issue{}, err
		}
		id = child.ID
		if parent, err = checkAncestors(t, impl, backend, r.Scope, id, parent); err != nil {
			return Issue{}, err
		}
	}
	is, err := impl.UpdateIssue(id, UpdateIssueInput{SetParent: &parent})
	if err != nil {
		return Issue{}, err
	}
	if got := parentID(is, backend); got != parent {
		if parent == "" {
			return is, fmt.Errorf("tracker %s did not clear the parent of %s (it still is %s)", backend, ref, got)
		}
		return is, fmt.Errorf("tracker %s did not store parent %s on %s (update_issue ignored set_parent)", backend, parentRef, ref)
	}
	return is, nil
}

// ParentForCreate checks that a new issue on the configured backend can be a
// subtask of parentRef and returns the id to send as CreateIssueInput.Parent.
// retryRef is the client ref of an earlier create being retried, or "": the
// issue that create made must not be an ancestor of the parent. Unstable until
// v1.
func ParentForCreate(t *Tracker, parentRef, retryRef string) (string, error) {
	r, err := t.ResolveRef(parentRef)
	if err != nil {
		return "", err
	}
	backend, id := r.Backend, r.ID
	if backend != t.Backend {
		return "", fmt.Errorf("tracker parent: %s is on backend %s; a new issue is created on %s", parentRef, backend, t.Backend)
	}
	if r.Scope != "" {
		return "", fmt.Errorf("tracker parent: %s is in another place of %s than the one a new issue is created in", parentRef, backend)
	}
	impl, err := parentBackend(t, backend, "", OpCreateIssue)
	if err != nil {
		return "", err
	}
	made := ""
	if retryRef != "" {
		list, err := impl.ListIssues(IssueFilter{})
		if err != nil {
			return "", err
		}
		for _, is := range list {
			if is.ClientRef == retryRef {
				made = is.ID
				break
			}
		}
	}
	return checkAncestors(t, impl, backend, "", made, id)
}

// CheckParent reports whether the issue a create returned is under parent (a
// bare id on the configured backend). Unstable until v1.
func CheckParent(t *Tracker, is Issue, parent string) error {
	if got := parentID(is, t.Backend); got != parent {
		return fmt.Errorf("tracker %s did not store parent %s on %s (create_issue ignored parent, or the issue already had another)", t.Backend, t.Ref("", "", parent), t.Ref("", "", is.ID))
	}
	return nil
}
