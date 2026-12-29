package kaneo_test

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// deferredTasks adds tasks whose descriptions the fake leaves out of a list:
// six open ones and six completed ones, the first open one with a needle.
func deferredTasks(fake *fakeapi.Server) (open, done []string, needle string) {
	big := strings.Repeat("x", 70*1024)
	for i := range 6 {
		text := big
		if i == 0 {
			text += " Needle"
		}
		open = append(open, fake.AddTask("to-do", "open", text).ID)
		done = append(done, fake.AddTask("done", "done", big).ID)
	}
	return open, done, open[0]
}

// details is the ids whose task detail was read since the first from requests.
func details(fake *fakeapi.Server, from int, ids []string) []string {
	var out []string
	for _, req := range fake.RequestLog()[from:] {
		path, _, _ := strings.Cut(req, "?")
		if id, ok := strings.CutPrefix(path, "GET /api/task/"); ok && slices.Contains(ids, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// audit-token-trims S13.
func TestListDeferredOnlyMatching(t *testing.T) {
	fake, p := setup(t)
	open, done, _ := deferredTasks(fake)
	all := list(t, p, tracker.IssueFilter{})
	var want []tracker.Issue
	for _, is := range all {
		if slices.Contains(open, is.ID) {
			want = append(want, is)
		}
	}
	from := len(fake.RequestLog())
	got := list(t, p, tracker.IssueFilter{Categories: []string{want[0].Status.Category}})
	if len(want) != 6 || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %d issues, want %d equal ones", len(got), len(want))
	}
	read := details(fake, from, append(slices.Clone(open), done...))
	slices.Sort(open)
	if !slices.Equal(read, open) {
		t.Fatalf("details read for %v, want %v", read, open)
	}
}

// audit-token-trims S14.
func TestListDeferredText(t *testing.T) {
	fake, p := setup(t)
	_, _, needle := deferredTasks(fake)
	got := list(t, p, tracker.IssueFilter{Text: "needle"})
	if len(got) != 1 || got[0].ID != needle {
		t.Fatalf("got %d issues", len(got))
	}
}

// audit-token-trims S15.
func TestListDeferredError(t *testing.T) {
	fake, p := setup(t)
	open, done, _ := deferredTasks(fake)
	category := list(t, p, tracker.IssueFilter{Text: "needle"})[0].Status.Category
	refuse := func(id string) {
		fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != "/api/task/"+id {
				return false
			}
			w.WriteHeader(http.StatusInternalServerError)
			return true
		}
	}
	f := tracker.IssueFilter{Categories: []string{category}}
	refuse(open[3])
	if _, _, err := p.ListIssuesPage(f); err == nil {
		t.Fatal("a failed description read was not reported")
	}
	// A task the filter drops is not read, so its read cannot fail the list.
	refuse(done[3])
	if got := list(t, p, f); len(got) != 6 {
		t.Fatalf("got %d issues", len(got))
	}
}
