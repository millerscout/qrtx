package kaneo_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit/kittest"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func setup(t *testing.T) (*fakeapi.Server, *kaneo.Provider) {
	t.Helper()
	fake := fakeapi.New("key-1")
	t.Cleanup(fake.Close)
	return fake, bind(t, fake, "")
}

func config(fake *fakeapi.Server, extra string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"url":%q,"project":%q%s}`, fake.URL, fake.ProjectID, extra))
}

// bind returns a new provider, as a new plugin process would be.
func bind(t *testing.T, fake *fakeapi.Server, extra string) *kaneo.Provider {
	t.Helper()
	u, _ := url.Parse(fake.URL)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_TEST_KANEO, scopes: [%q]}\n", u.Host, fake.ProjectID)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_KANEO", "key-1")
	p := &kaneo.Provider{}
	if err := p.Init(config(fake, extra)); err != nil {
		t.Fatal(err)
	}
	return p
}

func deadline(t *testing.T, d time.Duration) {
	t.Helper()
	t.Setenv("QRTX_TRACKER_DEADLINE", time.Now().Add(d).UTC().Format(time.RFC3339Nano))
}

func code(err error) string {
	var ae *tracker.AdapterError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func list(t *testing.T, p *kaneo.Provider, f tracker.IssueFilter) []tracker.Issue {
	t.Helper()
	var out []tracker.Issue
	for {
		page, next, err := p.ListIssuesPage(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, page...)
		if next == "" {
			return out
		}
		f.Cursor = next
	}
}

func count(log []string, prefix string) int {
	n := 0
	for _, r := range log {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func must(t *testing.T) func(tracker.Issue, error) tracker.Issue {
	return func(is tracker.Issue, err error) tracker.Issue {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
}

func intp(v int) *int { return &v }

func TestKaneoConformance(t *testing.T) {
	fake, p := setup(t)
	kittest.Run(t, p, config(fake, ""))
	if n := count(fake.RequestLog(), "PATCH "); n != 0 {
		t.Fatalf("%d PATCH requests; Kaneo 2.50.0 has no task PATCH", n)
	}
}

func TestMapping(t *testing.T) {
	fake, p := setup(t)
	fake.AddColumn("blocked", "Blocked", false)
	want := map[string][2]string{}
	for status, w := range map[string][2]string{
		"to-do": {"unstarted", "To Do"}, "in-progress": {"started", "In Progress"}, "in-review": {"started", "In Review"},
		"done": {"completed", "Done"}, "blocked": {"unstarted", "Blocked"}, "planned": {"backlog", "Planned"}, "archived": {"canceled", "Archived"},
	} {
		want[fake.AddTask(status, status, "").ID] = w
	}
	all := list(t, p, tracker.IssueFilter{})
	if len(all) != len(want) {
		t.Fatalf("listed %d, want %d", len(all), len(want))
	}
	for _, is := range all {
		if got := [2]string{is.Status.Category, is.Status.Name}; got != want[is.ID] {
			t.Errorf("%s: %v want %v", is.Title, got, want[is.ID])
		}
		one := must(t)(p.GetIssue(is.ID))
		if one.Status != is.Status {
			t.Errorf("%s: get %v list %v", is.Title, one.Status, is.Status)
		}
	}
	if got := list(t, p, tracker.IssueFilter{Categories: []string{"started"}}); len(got) != 2 {
		t.Fatalf("started filter: %d", len(got))
	}
	if got := list(t, p, tracker.IssueFilter{Assignee: "me"}); len(got) != 0 {
		t.Fatalf("assignee matched %d", len(got))
	}
}

func TestTransitions(t *testing.T) {
	fake, p := setup(t)
	id := fake.AddTask("to-do", "a", "").ID
	for _, step := range [][2]string{{"started", "in-progress"}, {"completed", "done"}, {"canceled", "archived"}, {"backlog", "planned"}, {"unstarted", "to-do"}} {
		must(t)(p.TransitionIssue(id, step[0], ""))
		if got := fake.Task(id).Status; got != step[1] {
			t.Fatalf("%s: status %s, want %s", step[0], got, step[1])
		}
	}
	must(t)(p.TransitionIssue(id, "started", "In Review"))
	if got := fake.Task(id).Status; got != "in-review" {
		t.Fatalf("native: %s", got)
	}
	// A review status written as the column slug lands on the same column, and the
	// card reads back with the column name qrtx compares against.
	must(t)(p.TransitionIssue(id, "unstarted", ""))
	must(t)(p.TransitionIssue(id, "started", "in-review"))
	if got := fake.Task(id).Status; got != "in-review" {
		t.Fatalf("native slug: %s", got)
	}
	if got := must(t)(p.GetIssue(id)).Status; got.Name != "In Review" || got.Category != "started" {
		t.Fatalf("read back: %+v", got)
	}
	refused := func(extra, category string) {
		t.Helper()
		q := bind(t, fake, extra)
		before := fake.Task(id).Status
		_, err := q.TransitionIssue(id, category, "")
		var ae *tracker.AdapterError
		if !errors.As(err, &ae) || ae.Code != tracker.ErrCodeInvalidTransition || len(ae.Allowed) == 0 {
			t.Fatalf("%s %s: %v", extra, category, err)
		}
		if fake.Task(id).Status != before {
			t.Fatalf("%s %s moved the task", extra, category)
		}
	}
	refused(`,"columns":{"started":["nope","gone"]}`, "started")
	refused(`,"columns":{"completed":"in-review"}`, "completed")
	refused(`,"columns":{"unstarted":"done"}`, "unstarted")
	fake.AddColumn("shipped", "Shipped", true)
	refused("", "completed")
	must(t)(bind(t, fake, `,"columns":{"completed":"shipped"}`).TransitionIssue(id, "completed", ""))
	if got := fake.Task(id).Status; got != "shipped" {
		t.Fatalf("configured completed: %s", got)
	}
}

func TestFieldStore(t *testing.T) {
	fake, p := setup(t)
	in := tracker.CreateIssueInput{Title: "a", Description: "Body <b> & more", ClientRef: "c1", Fresh: true,
		Refs: []tracker.SDDRef{{Repo: "r", Change: "ch"}}}
	made := must(t)(p.CreateIssue(in))
	log := fake.RequestLog()
	if count(log, "POST /api/task/") != 1 || count(log, "PUT /api/custom-field/value") != 0 {
		t.Fatalf("the field value must travel with the create: %v", log)
	}
	if got := fake.Task(made.ID).Description; got != in.Description {
		t.Fatalf("stored description %q", got)
	}
	fake.EditInEditor(made.ID)
	got := must(t)(bind(t, fake, "").GetIssue(made.ID))
	if got.Description != in.Description || got.ClientRef != "c1" || len(got.Refs) != 1 || got.Refs[0].Change != "ch" {
		t.Fatalf("after an editor save: %+v", got)
	}

	// Blank and missing values are writable; foreign values are not touched.
	add := tracker.UpdateIssueInput{AddRefs: []tracker.SDDRef{{Repo: "r", Change: "x"}}}
	ui := fake.AddTask("to-do", "made in the UI", "")
	if is := must(t)(p.UpdateIssue(ui.ID, add)); len(is.Refs) != 1 {
		t.Fatalf("missing value: %+v", is)
	}
	setValue := func(id, v string) {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		for _, val := range fake.Values {
			if val.TaskID == id {
				val.Value = v
			}
		}
	}
	setValue(ui.ID, "")
	if is := must(t)(p.UpdateIssue(ui.ID, add)); len(is.Refs) != 1 {
		t.Fatalf("blank value: %+v", is)
	}
	setValue(ui.ID, "hello")
	if is := must(t)(p.GetIssue(ui.ID)); len(is.Refs) != 0 {
		t.Fatalf("foreign value read: %+v", is.Refs)
	}
	if _, err := p.UpdateIssue(ui.ID, add); code(err) != tracker.ErrCodeInvalid || !strings.Contains(err.Error(), ui.ID) {
		t.Fatalf("overwrite: %v", err)
	}
	fake.Mu.Lock()
	for _, val := range fake.Values {
		if val.TaskID == ui.ID && val.Value != "hello" {
			t.Errorf("value changed to %q", val.Value)
		}
	}
	fields := len(fake.Fields)
	fake.Mu.Unlock()
	if fields != 1 {
		t.Fatalf("%d custom fields", fields)
	}
}

func TestFieldTwoFields(t *testing.T) {
	fake, p := setup(t)
	id := fake.AddTask("to-do", "a", "").ID
	fake.Mu.Lock()
	fake.Fields = append(fake.Fields,
		&fakeapi.Field{ID: "f2", ProjectID: fake.ProjectID, Name: "qrtx", Type: "text", Position: 2},
		&fakeapi.Field{ID: "f1", ProjectID: fake.ProjectID, Name: "qrtx", Type: "text", Position: 1})
	fake.Values = append(fake.Values, &fakeapi.Value{ID: "v2", TaskID: id, FieldID: "f2", Value: `{"v":1,"sdd":[{"repo":"r","change":"old"}],"links":[{"type":"blocks","id":"z"}]}`})
	fake.Mu.Unlock()
	is := must(t)(p.UpdateIssue(id, tracker.UpdateIssueInput{RemoveLinks: []tracker.IssueLink{{Type: "blocks", ID: "z"}}}))
	again := must(t)(p.GetIssue(id))
	if len(is.Links) != 0 || len(again.Links) != 0 || len(again.Refs) != 1 {
		t.Fatalf("merge: %+v %+v", is, again)
	}
}

func TestCreateRetry(t *testing.T) {
	fake, _ := setup(t)
	deadline(t, 400*time.Millisecond)
	p := bind(t, fake, "")
	fake.Mu.Lock()
	fake.StallCreate = time.Second
	fake.Mu.Unlock()
	in := tracker.CreateIssueInput{Title: "a", ClientRef: "c1", Labels: []string{"bug", "ui"}}
	first := in
	first.Fresh = true
	if _, err := p.CreateIssue(first); code(err) != tracker.ErrCodeUnavailable {
		t.Fatalf("stalled create: %v", err)
	}
	t.Setenv("QRTX_TRACKER_DEADLINE", "")
	replay := func() tracker.Issue {
		t.Helper()
		is := must(t)(bind(t, fake, "").CreateIssue(in))
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		if len(fake.Tasks) != 1 || fake.Tasks[0].ID != is.ID {
			t.Fatalf("%d tasks", len(fake.Tasks))
		}
		return is
	}
	if is := replay(); len(is.Labels) != 2 {
		t.Fatalf("replay labels %v", is.Labels)
	}
	fake.Mu.Lock()
	fake.Tasks[0].Status = "archived"
	fake.Mu.Unlock()
	if is := replay(); is.Status.Category != "canceled" {
		t.Fatalf("archived replay %+v", is.Status)
	}
}

func TestCreateRetryAfterLabelFailure(t *testing.T) {
	fake, p := setup(t)
	labels := 0
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == "POST" && r.URL.Path == "/api/label" {
			if labels++; labels == 2 {
				w.WriteHeader(500)
				return true
			}
		}
		return false
	}
	in := tracker.CreateIssueInput{Title: "a", ClientRef: "c1", Labels: []string{"bug", "ui"}, Fresh: true}
	_, err := p.CreateIssue(in)
	if code(err) != tracker.ErrCodeUnavailable {
		t.Fatalf("label failure after the POST: %v", err)
	}
	if count(fake.RequestLog(), "GET /api/custom-field/project/"+fake.ProjectID+"/values") != 0 {
		t.Fatal("a fresh create read field values")
	}
	in.Fresh = false
	is := must(t)(bind(t, fake, "").CreateIssue(in))
	if len(is.Labels) != 2 || count(fake.RequestLog(), "POST /api/task/") != 1 {
		t.Fatalf("replay: %v", is.Labels)
	}
}

func TestListPaging(t *testing.T) {
	fake, p := setup(t)
	statuses := []string{"planned", "archived", "to-do", "done"}
	for i := 0; i < 205; i++ {
		fake.AddTask(statuses[i%len(statuses)], fmt.Sprint(i), "d")
	}
	big := strings.Repeat("x", 70*1024)
	fake.Mu.Lock()
	fake.Tasks[204].Description = big
	n := 0
	for _, task := range fake.Tasks[105:] {
		for _, name := range []string{"a", "b"} {
			n++
			fake.Labels = append(fake.Labels, &fakeapi.Label{ID: fmt.Sprintf("l%05d", n), TaskID: task.ID, Name: name})
		}
	}
	fake.Mu.Unlock()
	all := list(t, p, tracker.IssueFilter{})
	if len(all) != 205 || all[0].Title != "204" || all[204].Title != "0" {
		t.Fatalf("%d issues, first %q", len(all), all[0].Title)
	}
	seen := map[string]bool{}
	for i, is := range all {
		if seen[is.ID] {
			t.Fatalf("%s twice", is.ID)
		}
		seen[is.ID] = true
		if i < 100 && len(is.Labels) != 2 {
			t.Fatalf("issue %s labels %v", is.Title, is.Labels)
		}
	}
	if all[0].Description != big {
		t.Fatalf("deferred description: %d bytes", len(all[0].Description))
	}
}

func TestPriority(t *testing.T) {
	fake, p := setup(t)
	names := []string{"no-priority", "urgent", "high", "medium", "low"}
	for i, pr := range []*int{intp(1), intp(2), intp(3), intp(4), intp(0), nil} {
		is := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "a", Priority: pr, Fresh: true}))
		want := "no-priority"
		if pr != nil {
			want = names[*pr]
		}
		got := must(t)(p.GetIssue(is.ID))
		if fake.Task(is.ID).Priority != want {
			t.Fatalf("%d: stored %s want %s", i, fake.Task(is.ID).Priority, want)
		}
		if want == "no-priority" && got.Priority != nil || want != "no-priority" && (got.Priority == nil || *got.Priority != *pr) {
			t.Fatalf("%d: read %v", i, got.Priority)
		}
		cleared := must(t)(p.UpdateIssue(is.ID, tracker.UpdateIssueInput{Priority: intp(0)}))
		if cleared.Priority == nil || *cleared.Priority != 0 || fake.Task(is.ID).Priority != "no-priority" {
			t.Fatalf("clear: %v", cleared.Priority)
		}
	}
}

func TestLabels(t *testing.T) {
	fake, p := setup(t)
	a := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "a", Labels: []string{"bug", "ui"}, Fresh: true}))
	b := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "b", Labels: []string{"ui"}, Fresh: true}))
	got := must(t)(p.UpdateIssue(a.ID, tracker.UpdateIssueInput{Labels: []string{"Bug", "api"}}))
	sort.Strings(got.Labels)
	if strings.Join(got.Labels, ",") != "api,bug" {
		t.Fatalf("labels %v", got.Labels)
	}
	if other := must(t)(p.GetIssue(b.ID)); strings.Join(other.Labels, ",") != "ui" {
		t.Fatalf("other task %v", other.Labels)
	}
	for _, r := range fake.RequestLog() {
		if strings.HasPrefix(r, "DELETE ") && !strings.HasSuffix(r, "/task") {
			t.Fatalf("workspace label delete: %s", r)
		}
	}
}

func TestUpdatedAt(t *testing.T) {
	fake, p := setup(t)
	a := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "a", Labels: []string{"z", "b"}, ClientRef: "c", Fresh: true}))
	other := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "other", Fresh: true}))
	read := func() map[string]string {
		out := map[string]string{}
		for _, is := range list(t, p, tracker.IssueFilter{}) {
			if _, err := time.Parse(time.RFC3339Nano, is.UpdatedAt); err != nil {
				t.Fatalf("updated_at %q: %v", is.UpdatedAt, err)
			}
			if one := must(t)(p.GetIssue(is.ID)); one.UpdatedAt != is.UpdatedAt {
				t.Fatalf("%s: get %s list %s", is.Title, one.UpdatedAt, is.UpdatedAt)
			}
			out[is.ID] = is.UpdatedAt
		}
		return out
	}
	before := read()
	if before[a.ID] != a.UpdatedAt || read()[a.ID] != before[a.ID] {
		t.Fatal("unstable updated_at")
	}
	title, desc := "a2", "new"
	for name, in := range map[string]tracker.UpdateIssueInput{
		"title": {Title: &title}, "description": {Description: &desc}, "priority": {Priority: intp(2)},
		"labels": {Labels: []string{"z"}}, "field": {AddRefs: []tracker.SDDRef{{Repo: "r", Change: "c"}}},
	} {
		prev := read()
		must(t)(p.UpdateIssue(a.ID, in))
		now := read()
		if now[a.ID] == prev[a.ID] || now[other.ID] != prev[other.ID] {
			t.Fatalf("%s: %v -> %v", name, prev, now)
		}
	}
	prev := read()
	must(t)(p.TransitionIssue(a.ID, "completed", ""))
	if read()[a.ID] == prev[a.ID] {
		t.Fatal("status did not change updated_at")
	}
	_ = fake
}

func TestAuthAndScope(t *testing.T) {
	fake, p := setup(t)
	foreign := fake.AddForeignTask("theirs")
	title := "x"
	for name, err := range map[string]error{
		"get":        second(p.GetIssue(foreign.ID)),
		"update":     second(p.UpdateIssue(foreign.ID, tracker.UpdateIssueInput{Title: &title})),
		"transition": second(p.TransitionIssue(foreign.ID, "completed", "")),
		"comment":    p.Comment(foreign.ID, "hi", "c"),
		"unknown":    second(p.GetIssue("task999999")),
		"path":       second(p.GetIssue("../x")),
	} {
		if code(err) != tracker.ErrCodeNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	log := fake.RequestLog()
	if count(log, "PUT ")+count(log, "POST ") != 0 {
		t.Fatalf("wrote to a foreign task: %v", log)
	}
	own := fake.AddTask("to-do", "mine", "")
	fake.Mu.Lock()
	fake.Forbidden = "task:update"
	fake.Mu.Unlock()
	_, err := p.UpdateIssue(own.ID, tracker.UpdateIssueInput{Title: &title})
	if code(err) != tracker.ErrCodeAuth || !strings.Contains(err.Error(), "task:update") {
		t.Fatalf("403: %v", err)
	}
	fake.Mu.Lock()
	fake.APIKey = "rotated"
	fake.Mu.Unlock()
	if _, err := p.GetIssue(own.ID); code(err) != tracker.ErrCodeAuth || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("401: %v", err)
	}
	if err := (&kaneo.Provider{}).Init(json.RawMessage(`{"url":"http://example.com","project":"p"}`)); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http: %v", err)
	}
}

func second(_ tracker.Issue, err error) error { return err }

func TestRateLimit(t *testing.T) {
	fake, _ := setup(t)
	limited := 0
	var retryAfter string
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == "POST" && (strings.HasPrefix(r.URL.Path, "/api/task/") || strings.HasPrefix(r.URL.Path, "/api/comment/")) && limited > 0 {
			limited--
			w.Header().Set("Retry-After", retryAfter)
			w.WriteHeader(429)
			return true
		}
		return false
	}
	set := func(n int, after string) {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		limited, retryAfter = n, after
	}
	tasks := func() int {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		return len(fake.Tasks)
	}
	set(1, "1")
	deadline(t, 20*time.Second)
	is := must(t)(bind(t, fake, "").CreateIssue(tracker.CreateIssueInput{Title: "a", ClientRef: "c1", Fresh: true}))
	if tasks() != 1 {
		t.Fatalf("%d tasks", tasks())
	}
	// The retry looked the client ref up again before resending.
	if count(fake.RequestLog(), "GET /api/custom-field/project/"+fake.ProjectID+"/values") != 1 {
		t.Fatalf("no lookup before resend: %v", fake.RequestLog())
	}
	set(1, "60")
	_, err := bind(t, fake, "").CreateIssue(tracker.CreateIssueInput{Title: "b", ClientRef: "c2", Fresh: true})
	var ae *tracker.AdapterError
	if !errors.As(err, &ae) || ae.Code != tracker.ErrCodeRateLimited || ae.RetryAfter != 60 || tasks() != 1 {
		t.Fatalf("long wait: %v (%d tasks)", err, tasks())
	}
	set(1, "1")
	before := count(fake.RequestLog(), "POST /api/comment/")
	if err := bind(t, fake, "").Comment(is.ID, "hi", "c"); code(err) != tracker.ErrCodeRateLimited {
		t.Fatalf("comment: %v", err)
	}
	if count(fake.RequestLog(), "POST /api/comment/")-before != 1 {
		t.Fatal("comment resent")
	}
}

func TestCommentTruncated(t *testing.T) {
	fake, p := setup(t)
	id := fake.AddTask("to-do", "a", "").ID
	long := "a" + strings.Repeat("😀", 6000)
	if err := p.Comment(id, long, "c"); err != nil {
		t.Fatal(err)
	}
	if err := p.Comment(id, "short", "d"); err != nil {
		t.Fatal(err)
	}
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	got := fake.Comments[id]
	if len(got) != 2 || got[1] != "short" {
		t.Fatalf("%d comments", len(got))
	}
	if n := len(utf16.Encode([]rune(got[0]))); n > 10000 || n < 9998 || !utf8.ValidString(got[0]) || strings.ContainsRune(got[0], utf8.RuneError) || !strings.HasSuffix(got[0], "… (truncated by qrtx)") {
		t.Fatalf("truncated to %d units", n)
	}
}

// S9: the assignee is read from the task, set with the assignee endpoint and
// cleared with null; an id Kaneo refuses comes back as invalid, and an update
// that names no assignee leaves it alone.
func TestKaneoAssignee(t *testing.T) {
	fake, p := setup(t)
	fake.Users = map[string]string{"u1": "Ann", "u2": "Bob"}
	task := fake.AddTask("to-do", "work", "")
	if caps, _ := p.Capabilities(); !caps.Assign {
		t.Fatal("kaneo must declare assign")
	}
	got, err := p.GetIssue(task.ID)
	if err != nil || got.Assignee != "" || len(got.AssigneeIDs) != 0 {
		t.Fatalf("free task: %+v %v", got, err)
	}
	u1 := "u1"
	if got, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{SetAssignee: &u1}); err != nil || got.Assignee != "Ann" || !got.HoldsAssignee("u1") {
		t.Fatalf("set: %+v %v", got, err)
	}
	u2 := "u2"
	if got, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{SetAssignee: &u2}); err != nil || len(got.AssigneeIDs) != 1 || got.AssigneeIDs[0] != "u2" {
		t.Fatalf("replace: %+v %v", got, err)
	}
	title := "renamed"
	if got, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{Title: &title}); err != nil || !got.HoldsAssignee("u2") {
		t.Fatalf("an unrelated update dropped the assignee: %+v %v", got, err)
	}
	list, _, err := p.ListIssuesPage(tracker.IssueFilter{})
	if err != nil || len(list) != 1 || !list[0].HoldsAssignee("u2") {
		t.Fatalf("list: %+v %v", list, err)
	}
	none := ""
	if got, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{SetAssignee: &none}); err != nil || got.Assignee != "" || len(got.AssigneeIDs) != 0 {
		t.Fatalf("clear: %+v %v", got, err)
	}
	bad := "ghost"
	if _, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{SetAssignee: &bad}); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("unknown user must be invalid: %v", err)
	}
	// Setting the same assignee twice sends nothing the second time.
	before := len(fake.RequestLog())
	if _, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{SetAssignee: &u1}); err != nil {
		t.Fatal(err)
	}
	mid := len(fake.RequestLog())
	if _, err = p.UpdateIssue(task.ID, tracker.UpdateIssueInput{SetAssignee: &u1}); err != nil {
		t.Fatal(err)
	}
	for _, r := range fake.RequestLog()[mid:] {
		if strings.HasPrefix(r, "PUT /api/task/assignee") {
			t.Fatalf("an unchanged assignee was written again: %v (before %d)", r, before)
		}
	}
}

func TestKaneoAssigneeFilter(t *testing.T) {
	fake, p := setup(t)
	fake.Users = map[string]string{"u1": "Ann"}
	a := fake.AddTask("to-do", "a", "")
	fake.AddTask("to-do", "b", "")
	u1 := "u1"
	if _, err := p.UpdateIssue(a.ID, tracker.UpdateIssueInput{SetAssignee: &u1}); err != nil {
		t.Fatal(err)
	}
	list, _, err := p.ListIssuesPage(tracker.IssueFilter{Assignee: "Ann"})
	if err != nil || len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("%+v %v", list, err)
	}
}
