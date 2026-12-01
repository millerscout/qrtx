package qrtx

import (
	"strings"
	"testing"
)

// S7: phase subtasks are dropped before a limit applies, whatever the tracker.
func TestMirrorListLimit(t *testing.T) {
	issue := func(id, role string) Issue {
		return Issue{ID: id, Title: id, Status: IssueStatus{Category: CategoryBacklog}, Refs: []SDDRef{{Repo: "r", Change: "c", Role: role}}}
	}
	seeded := []Issue{issue("a-sub", "phase"), issue("b-sub", "phase"), issue("c", ""), issue("d", "deferred"), issue("e", "")}
	ids := func(list []Issue) string {
		var out []string
		for _, is := range list {
			out = append(out, is.ID)
		}
		return strings.Join(out, ",")
	}
	t.Run("plugin", func(t *testing.T) {
		root, dir := fakeRepo(t, "")
		seedFake(t, dir, seeded...)
		list, err := listWithoutPhases(openT(t, root).IssueTracker, IssueFilter{Limit: 2})
		if err != nil || ids(list) != "c,d" {
			t.Fatalf("%q %v", ids(list), err)
		}
	})
	t.Run("host", func(t *testing.T) {
		list, err := listWithoutPhases(limitedHost{issues: seeded}, IssueFilter{Limit: 2})
		if err != nil || ids(list) != "c,d" {
			t.Fatalf("%q %v", ids(list), err)
		}
	})
}

// limitedHost is a host tracker that applies the filter's limit itself.
type limitedHost struct {
	IssueTracker
	issues []Issue
}

func (h limitedHost) ListIssues(f IssueFilter) ([]Issue, error) {
	if f.Limit > 0 && len(h.issues) > f.Limit {
		return h.issues[:f.Limit], nil
	}
	return h.issues, nil
}
