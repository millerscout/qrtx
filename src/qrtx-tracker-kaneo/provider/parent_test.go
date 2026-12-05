package kaneo_test

import (
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func setParent(id string) tracker.UpdateIssueInput { return tracker.UpdateIssueInput{SetParent: &id} }

// listedParent reads a task's parent from list_issues.
func listedParent(t *testing.T, p interface {
	ListIssuesPage(tracker.IssueFilter) ([]tracker.Issue, string, error)
}, id string) string {
	t.Helper()
	page, _, err := p.ListIssuesPage(tracker.IssueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range page {
		if is.ID == id {
			return is.Parent
		}
	}
	t.Fatalf("%s not listed", id)
	return ""
}

// S1: set, read and clear a parent; get and list agree.
func TestParentSetReadClear(t *testing.T) {
	fake, p := setup(t)
	caps, err := p.Capabilities()
	if err != nil || !caps.Parent {
		t.Fatalf("caps %+v %v", caps, err)
	}
	ids := tasks(fake, 2)
	parent, child := ids[0], ids[1]
	before := must(t)(p.GetIssue(child))
	got := must(t)(p.UpdateIssue(child, setParent(parent)))
	if got.Parent != parent || rels(fake) != parent+" subtask "+child {
		t.Fatalf("set: %q %s", got.Parent, rels(fake))
	}
	read := must(t)(p.GetIssue(child))
	if read.Parent != parent || listedParent(t, p, child) != parent {
		t.Fatalf("get %q list %q", read.Parent, listedParent(t, p, child))
	}
	if read.UpdatedAt == before.UpdatedAt {
		t.Fatal("updated_at ignores the parent")
	}
	if got := must(t)(p.GetIssue(parent)); got.Parent != "" || len(got.Links) != 0 {
		t.Fatalf("parent side: %+v", got)
	}
	cleared := must(t)(p.UpdateIssue(child, setParent("")))
	if cleared.Parent != "" || rels(fake) != "" || listedParent(t, p, child) != "" || cleared.UpdatedAt != before.UpdatedAt {
		t.Fatalf("clear: %q %s %s", cleared.Parent, rels(fake), cleared.UpdatedAt)
	}
	for _, bad := range []string{child, fake.AddForeignTask("x").ID} {
		if _, err := p.UpdateIssue(child, setParent(bad)); code(err) != tracker.ErrCodeInvalid || rels(fake) != "" {
			t.Fatalf("parent %s: %v %s", bad, err, rels(fake))
		}
	}
}

// S3: the oldest of two drawn parents is reported; setting a third leaves it
// alone, and other relations are untouched.
func TestParentOldestAndReplace(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 5)
	first, second, third, child, grandchild := ids[0], ids[1], ids[2], ids[3], ids[4]
	newer := fake.AddRelation(second, child, "subtask")
	older := fake.AddRelation(first, child, "subtask")
	fake.AddRelation(first, child, "blocks")
	fake.AddRelation(child, grandchild, "subtask")
	fake.Mu.Lock()
	newer.CreatedAt, older.CreatedAt = "2026-11-03T00:00:02Z", "2026-11-03T00:00:01Z"
	fake.Mu.Unlock()
	if got := must(t)(p.GetIssue(child)); got.Parent != first {
		t.Fatalf("oldest: %q want %q", got.Parent, first)
	}
	if got := listedParent(t, p, child); got != first {
		t.Fatalf("listed oldest: %q", got)
	}
	got := must(t)(p.UpdateIssue(child, setParent(third)))
	want := []string{child + " subtask " + grandchild, first + " blocks " + child, third + " subtask " + child}
	if got.Parent != third || rels(fake) != sorted(want) {
		t.Fatalf("replace: %q %s", got.Parent, rels(fake))
	}
	n := writes(fake.RequestLog())
	must(t)(p.UpdateIssue(child, setParent(third)))
	if writes(fake.RequestLog()) != n {
		t.Fatal("setting the stored parent wrote")
	}
}

// S3: a create that stored the task but not its parent is finished by the
// replay, which keeps a parent set since.
func TestParentCreateReplay(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 2)
	parent, other := ids[0], ids[1]
	fake.Mu.Lock()
	fail := true
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if fail && r.Method == "POST" && r.URL.Path == "/api/task-relation" {
			w.WriteHeader(500)
			return true
		}
		return false
	}
	fake.Mu.Unlock()
	in := tracker.CreateIssueInput{Title: "sub", Parent: parent, ClientRef: "ref-1", Fresh: true}
	if _, err := p.CreateIssue(in); code(err) != tracker.ErrCodeUnavailable || rels(fake) != "" || taskCount(fake) != 3 {
		t.Fatalf("half create: %v %s", err, rels(fake))
	}
	fake.Mu.Lock()
	fail = false
	fake.Mu.Unlock()
	in.Fresh = false
	got := must(t)(p.CreateIssue(in))
	if got.Parent != parent || taskCount(fake) != 3 || rels(fake) != parent+" subtask "+got.ID {
		t.Fatalf("replay: %q %s", got.Parent, rels(fake))
	}
	must(t)(p.UpdateIssue(got.ID, setParent(other)))
	if again := must(t)(p.CreateIssue(in)); again.Parent != other {
		t.Fatalf("replay moved the parent to %q", again.Parent)
	}
	// A parent that is no task of the project stops the create before it.
	bad := tracker.CreateIssueInput{Title: "orphan", Parent: "missing", ClientRef: "ref-2", Fresh: true}
	if _, err := p.CreateIssue(bad); code(err) != tracker.ErrCodeInvalid || taskCount(fake) != 3 {
		t.Fatalf("missing parent: %v, %d tasks", err, taskCount(fake))
	}
}

func taskCount(fake *fakeapi.Server) int {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	return len(fake.Tasks)
}

func sorted(list []string) string {
	sort.Strings(list)
	return strings.Join(list, ",")
}
