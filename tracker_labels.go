package qrtx

import (
	"fmt"
	"strings"
)

func hasLabel(labels []string, name string) bool {
	for _, l := range labels {
		if strings.EqualFold(l, name) {
			return true
		}
	}
	return false
}

// MissingLabels returns the names of want that labels lacks, ignoring case.
func MissingLabels(labels, want []string) []string {
	var out []string
	for _, w := range want {
		if !hasLabel(labels, w) {
			out = append(out, w)
		}
	}
	return out
}

// SetLabels adds and removes labels on the issue ref names, ignoring case. It
// reads the issue, sends the whole new set with UpdateIssue and checks the
// returned issue, so a backend that ignored the change is reported. A label
// edit made elsewhere between the read and the write is lost. Unstable until
// v1.
func SetLabels(t *Tracker, ref string, add, remove []string) (Issue, error) {
	for _, name := range append(append([]string(nil), add...), remove...) {
		if strings.TrimSpace(name) == "" {
			return Issue{}, fmt.Errorf("tracker label: a label name is empty")
		}
	}
	r, err := t.ResolveRef(ref)
	if err != nil {
		return Issue{}, err
	}
	backend, id := r.Backend, r.ID
	impl, err := t.For(backend, r.Scope)
	if err != nil {
		return Issue{}, err
	}
	is, err := impl.GetIssue(id)
	if err != nil {
		return Issue{}, err
	}
	next := []string{}
	changed := false
	for _, l := range is.Labels {
		if hasLabel(remove, l) {
			changed = true
			continue
		}
		next = append(next, l)
	}
	for _, a := range add {
		if !hasLabel(next, a) {
			next = append(next, strings.TrimSpace(a))
			changed = true
		}
	}
	if !changed {
		return is, nil
	}
	got, err := impl.UpdateIssue(id, UpdateIssueInput{Labels: next})
	if err != nil {
		return Issue{}, err
	}
	for _, l := range got.Labels {
		if hasLabel(remove, l) && !hasLabel(add, l) {
			return got, fmt.Errorf("tracker %s did not remove label %q from %s (update_issue ignored labels)", backend, l, ref)
		}
	}
	if missing := MissingLabels(got.Labels, add); len(missing) > 0 {
		return got, fmt.Errorf("tracker %s did not store label %q on %s (update_issue ignored labels)", backend, missing[0], ref)
	}
	return got, nil
}

// SetTitle renames the issue ref names and checks the returned issue, so a
// backend that ignored the change is reported. Unstable until v1.
func SetTitle(t *Tracker, ref, title string) (Issue, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Issue{}, fmt.Errorf("tracker title: the title is empty")
	}
	r, err := t.ResolveRef(ref)
	if err != nil {
		return Issue{}, err
	}
	impl, err := t.For(r.Backend, r.Scope)
	if err != nil {
		return Issue{}, err
	}
	got, err := impl.UpdateIssue(r.ID, UpdateIssueInput{Title: &title})
	if err != nil {
		return Issue{}, err
	}
	if strings.TrimSpace(got.Title) != title {
		return got, fmt.Errorf("tracker %s did not store the new title on %s (update_issue ignored title)", r.Backend, ref)
	}
	return got, nil
}
