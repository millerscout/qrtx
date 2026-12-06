package planka_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit/kittest"
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

// setup starts a fake board with the four default lists and a provider bound
// to it. Its board id is unquoted in the config, as a hand-written YAML
// leaves it.
func setup(t *testing.T) (*fakeapi.Server, *planka.Provider, json.RawMessage) {
	t.Helper()
	fake := fakeapi.New("key-1")
	t.Cleanup(fake.Close)
	fake.AddList("active", "Backlog")
	fake.AddList("active", "To do")
	fake.AddList("active", "Doing")
	fake.AddList("closed", "Done")
	return fake, bind(t, fake, "key-1", ""), config(fake, "")
}

func config(fake *fakeapi.Server, extra string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"url":%q,"board":%s%s}`, fake.URL, fake.BoardID, extra))
}

func bind(t *testing.T, fake *fakeapi.Server, key, extra string) *planka.Provider {
	t.Helper()
	u, _ := url.Parse(fake.URL)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_TEST_PLANKA, scopes: [%q]}\n", u.Host, fake.BoardID)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_PLANKA", key)
	p := &planka.Provider{}
	if err := p.Init(config(fake, extra)); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFakeHidesArchivedCardsFromBoard(t *testing.T) {
	fake, _, _ := setup(t)
	arch := fake.ListOfType("archive")
	c := fake.AddCard(arch.ID, "old", "")
	p := bind(t, fake, "key-1", "")
	is, next, err := p.ListIssuesPage(tracker.IssueFilter{})
	if err != nil || len(is) != 0 || next != "archive" {
		t.Fatalf("board page: %v %v", is, err)
	}
	is, _, err = p.ListIssuesPage(tracker.IssueFilter{Cursor: "archive"})
	if err != nil || len(is) != 1 || is[0].ID != c.ID {
		t.Fatalf("archive page: %v %v", is, err)
	}
}

func TestPlankaConformance(t *testing.T) {
	_, p, cfg := setup(t)
	kittest.Run(t, p, cfg)
}

func TestPlankaMapping(t *testing.T) {
	fake, _, _ := setup(t)
	fake.AddList("active", "Review")
	want := map[string][2]string{}
	for _, l := range fake.Lists {
		c := fake.AddCard(l.ID, "card", "")
		name := ""
		if l.Name != nil {
			name = *l.Name
		}
		switch {
		case l.Type == "archive":
			want[c.ID] = [2]string{"canceled", "Archive"}
		case l.Type == "trash":
			want[c.ID] = [2]string{"canceled", "Trash"}
		case l.Type == "closed":
			want[c.ID] = [2]string{"completed", name}
		case name == "Backlog":
			want[c.ID] = [2]string{"backlog", name}
		case name == "Doing":
			want[c.ID] = [2]string{"started", name}
		default: // To do, Review
			want[c.ID] = [2]string{"unstarted", name}
		}
	}
	p := bind(t, fake, "key-1", "")
	all, err := kitList(p, tracker.IssueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(want)-1 { // trash is not listed
		t.Fatalf("listed %d, want %d", len(all), len(want)-1)
	}
	for _, is := range all {
		if got := [2]string{is.Status.Category, is.Status.Name}; got != want[is.ID] {
			t.Errorf("%s: %v want %v", is.ID, got, want[is.ID])
		}
		if is.Status.Name == "Trash" {
			t.Errorf("trash card listed")
		}
	}
	trash := fake.ListOfType("trash")
	for _, c := range fake.Cards {
		if c.ListID == trash.ID {
			is, err := p.GetIssue(c.ID)
			if err != nil || is.Status.Category != "canceled" || is.Status.Name != "Trash" {
				t.Fatalf("trash card: %+v %v", is.Status, err)
			}
		}
	}
	// Filters run in-process.
	got, _ := kitList(p, tracker.IssueFilter{Categories: []string{"started"}})
	if len(got) != 1 || got[0].Status.Name != "Doing" {
		t.Fatalf("started filter: %v", got)
	}
	if got, _ := kitList(p, tracker.IssueFilter{Assignee: "me"}); len(got) != 0 {
		t.Fatalf("assignee filter matched %d", len(got))
	}
	if got, _ := kitList(p, tracker.IssueFilter{Categories: []string{"backlog"}}); len(got) != 1 {
		t.Fatalf("backlog filter: %v", got)
	}
}

// kitList follows cursors to the end.
func kitList(p *planka.Provider, f tracker.IssueFilter) ([]tracker.Issue, error) {
	var out []tracker.Issue
	for {
		page, next, err := p.ListIssuesPage(f)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if next == "" {
			return out, nil
		}
		f.Cursor = next
	}
}

func TestPlankaTransitions(t *testing.T) {
	fake, p, _ := setup(t)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "move me", ClientRef: "t1", Fresh: true})
	if err != nil || is.Status.Name != "Backlog" || is.Status.Category != "backlog" {
		t.Fatalf("create: %+v %v", is.Status, err)
	}
	for _, step := range []struct{ cat, name string }{{"started", "Doing"}, {"completed", "Done"}, {"canceled", "Archive"}} {
		got, err := p.TransitionIssue(is.ID, step.cat, "")
		if err != nil || got.Status.Category != step.cat || got.Status.Name != step.name {
			t.Fatalf("%s: %+v %v", step.cat, got.Status, err)
		}
	}
	var patches []string
	for _, r := range fake.Requests {
		if strings.HasPrefix(r, "PATCH /api/cards/"+is.ID) {
			patches = append(patches, r)
		}
	}
	if len(patches) != 3 {
		t.Fatalf("patches %v", patches)
	}
	// native names the list and wins.
	got, err := p.TransitionIssue(is.ID, "started", "To do")
	if err != nil || got.Status.Name != "To do" {
		t.Fatalf("native: %+v %v", got.Status, err)
	}
}

func TestPlankaMissingList(t *testing.T) {
	fake, _, _ := setup(t)
	c := fake.AddCard(fake.Lists[2].ID, "x", "")
	p := bind(t, fake, "key-1", `,"lists":{"started":"In progress"}`)
	_, err := p.TransitionIssue(c.ID, "started", "")
	var ae *tracker.AdapterError
	if !asAdapter(err, &ae) || ae.Code != tracker.ErrCodeInvalidTransition || !strings.Contains(ae.Message, "In progress") {
		t.Fatalf("want invalid_transition naming the list, got %v", err)
	}
	if fake.Card(c.ID).ListID != fake.Lists[2].ID {
		t.Fatal("card moved")
	}
	fake.AddList("closed", "Shipped")
	p = bind(t, fake, "key-1", "")
	if _, err := p.TransitionIssue(c.ID, "completed", ""); !asAdapter(err, &ae) || ae.Code != tracker.ErrCodeInvalidTransition {
		t.Fatalf("two closed lists: %v", err)
	}
	p = bind(t, fake, "key-1", `,"lists":{"completed":"Shipped"}`)
	if got, err := p.TransitionIssue(c.ID, "completed", ""); err != nil || got.Status.Name != "Shipped" {
		t.Fatalf("lists.completed: %+v %v", got.Status, err)
	}
}

func asAdapter(err error, ae **tracker.AdapterError) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*tracker.AdapterError)
	*ae = e
	return ok
}

func TestFakeRequiresPosition(t *testing.T) {
	fake, _, _ := setup(t)
	resp, err := fakeDo(fake, "POST", "/api/lists/"+fake.Lists[2].ID+"/cards", `{"type":"project","name":"x"}`)
	if err != nil || resp != 422 {
		t.Fatalf("create without position: %d %v", resp, err)
	}
	c := fake.AddCard(fake.Lists[2].ID, "x", "")
	if resp, _ := fakeDo(fake, "PATCH", "/api/cards/"+c.ID, fmt.Sprintf(`{"listId":%q}`, fake.Lists[3].ID)); resp != 422 {
		t.Fatalf("move without position: %d", resp)
	}
	if resp, _ := fakeDo(fake, "PATCH", "/api/cards/"+c.ID, fmt.Sprintf(`{"listId":%q}`, fake.ListOfType("archive").ID)); resp != 200 {
		t.Fatalf("archive move: %d", resp)
	}
}

func TestPlankaArchivePaging(t *testing.T) {
	fake, _, _ := setup(t)
	arch := fake.ListOfType("archive")
	for i := 0; i < 120; i++ {
		fake.AddCard(arch.ID, fmt.Sprintf("old %d", i), "")
	}
	p := bind(t, fake, "key-1", "")
	all, err := kitList(p, tracker.IssueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, is := range all {
		if seen[is.ID] {
			t.Fatalf("%s twice", is.ID)
		}
		seen[is.ID] = true
	}
	if len(all) != 120 {
		t.Fatalf("listed %d of 120", len(all))
	}
	pages := 0
	for _, r := range fake.Requests {
		if strings.HasPrefix(r, "GET /api/lists/"+arch.ID+"/cards") {
			pages++
		}
	}
	if pages != 3 {
		t.Fatalf("archive pages %d, want 3", pages)
	}
	// Open categories never page the archive.
	before := len(fake.Requests)
	if _, err := kitList(p, tracker.IssueFilter{Categories: []string{"started"}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range fake.Requests[before:] {
		if strings.Contains(r, arch.ID) {
			t.Fatalf("open filter paged archive: %s", r)
		}
	}
}

func TestPlankaLabelsAndPriority(t *testing.T) {
	fake, p, _ := setup(t)
	two := 2
	a, err := p.CreateIssue(tracker.CreateIssueInput{Title: "a", Labels: []string{"bug"}, Priority: &two, ClientRef: "l1", Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.CreateIssue(tracker.CreateIssueInput{Title: "b", Labels: []string{"bug"}, ClientRef: "l2", Fresh: true}); err != nil {
		t.Fatal(err)
	}
	if n := len(fake.Labels); n != 1 {
		t.Fatalf("board labels %d, want 1", n)
	}
	got, err := p.GetIssue(a.ID)
	if err != nil || len(got.Labels) != 1 || got.Labels[0] != "bug" || got.Priority == nil || *got.Priority != 2 {
		t.Fatalf("get: %+v %v", got, err)
	}
	up, err := p.UpdateIssue(a.ID, tracker.UpdateIssueInput{Labels: []string{"docs"}})
	if err != nil || len(up.Labels) != 1 || up.Labels[0] != "docs" {
		t.Fatalf("labels replace: %+v %v", up.Labels, err)
	}
	if err := p.Comment(a.ID, "hello", "c1"); err != nil || fake.Card(a.ID).Comments[0] != "hello" {
		t.Fatalf("comment: %v", err)
	}
}

func TestPlankaAuth(t *testing.T) {
	fake, _, _ := setup(t)
	p := bind(t, fake, "wrong", "")
	_, err := p.GetIssue("1")
	var ae *tracker.AdapterError
	if !asAdapter(err, &ae) || ae.Code != tracker.ErrCodeAuth || !strings.Contains(ae.Message, "API key") || !strings.Contains(ae.Message, "v2.0.3") {
		t.Fatalf("401: %v", err)
	}
	cfgBad := json.RawMessage(`{"url":"http://example.com","board":"1"}`)
	if err := (&planka.Provider{}).Init(cfgBad); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("non-loopback http: %v", err)
	}
}

func TestPlankaSendsOnlyAPIKey(t *testing.T) {
	fake, p, cfg := setup(t)
	kittest.Run(t, p, cfg)
	for i, k := range fake.Keys {
		if k != "x-api-key=key-1 authorization=" {
			t.Fatalf("request %s sent %q", fake.Requests[i], k)
		}
	}
	for _, r := range fake.Requests {
		if strings.Contains(r, "access-tokens") {
			t.Fatalf("called %s", r)
		}
	}
}

func TestPlankaBoardID(t *testing.T) {
	for _, board := range []string{`"1357158568008091264"`, `1357158568008091264`} {
		p := &planka.Provider{}
		t.Setenv("QRTX_CREDENTIALS", filepath.Join(t.TempDir(), "none.yaml"))
		err := p.Init(json.RawMessage(`{"url":"http://localhost:3000","board":` + board + `}`))
		if err != nil && strings.Contains(err.Error(), "board") {
			t.Fatalf("board %s: %v", board, err)
		}
	}
	for _, bad := range []string{`""`, `1.5`, `"abc"`} {
		if err := (&planka.Provider{}).Init(json.RawMessage(`{"url":"http://localhost:3000","board":` + bad + `}`)); err == nil {
			t.Fatalf("board %s accepted", bad)
		}
	}
}

// A replayed create comes from a new plugin process (fresh Init and
// deadline) with Fresh false, after the first one stalled past its deadline.
func TestCreateRetry(t *testing.T) {
	fake, _, cfg := setup(t)
	fake.Mu.Lock()
	fake.StallCreate = 3 * time.Second
	fake.Mu.Unlock()
	t.Setenv("QRTX_TRACKER_DEADLINE", time.Now().Add(time.Second).Format(time.RFC3339Nano))
	p := bind(t, fake, "key-1", "")
	in := tracker.CreateIssueInput{Title: "once", ClientRef: "retry-1"}
	if _, err := p.CreateIssue(in); err == nil {
		t.Fatal("stalled create should time out")
	}
	t.Setenv("QRTX_TRACKER_DEADLINE", time.Now().Add(10*time.Second).Format(time.RFC3339Nano))
	p2 := &planka.Provider{}
	if err := p2.Init(cfg); err != nil {
		t.Fatal(err)
	}
	is, err := p2.CreateIssue(in)
	if err != nil || is.ClientRef != "retry-1" || fake.CountCards() != 1 {
		t.Fatalf("replay: %+v %v count=%d", is, err, fake.CountCards())
	}
	// Still found once moved to Archive.
	if _, err := p2.TransitionIssue(is.ID, "canceled", ""); err != nil {
		t.Fatal(err)
	}
	again, err := p2.CreateIssue(in)
	if err != nil || again.ID != is.ID || fake.CountCards() != 1 {
		t.Fatalf("archived replay: %+v %v count=%d", again, err, fake.CountCards())
	}
	// Fresh skips the scan.
	before := len(fake.Requests)
	if _, err := p2.CreateIssue(tracker.CreateIssueInput{Title: "new", ClientRef: "fresh-1", Fresh: true}); err != nil {
		t.Fatal(err)
	}
	for _, r := range fake.Requests[before:] {
		if strings.Contains(r, fake.ListOfType("archive").ID+"/cards") {
			t.Fatalf("fresh create scanned: %s", r)
		}
	}
}

// fakeDo sends one raw request to the fake with its key and returns the status.
func fakeDo(fake *fakeapi.Server, method, path, body string) (int, error) {
	req, err := http.NewRequest(method, fake.URL+path, strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Api-Key", fake.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

// A card dragged in Planka's UI can get a fractional position; every op
// must still decode the board.
func TestPlankaFractionalPositions(t *testing.T) {
	fake, _, _ := setup(t)
	c := fake.AddCard(fake.Lists[2].ID, "dragged", "")
	fake.Mu.Lock()
	half := 98303.5
	c.Position = &half
	fake.Mu.Unlock()
	p := bind(t, fake, "key-1", "")
	if all, err := kitList(p, tracker.IssueFilter{}); err != nil || len(all) != 1 {
		t.Fatalf("list: %v %v", all, err)
	}
	if _, err := p.CreateIssue(tracker.CreateIssueInput{Title: "after", ClientRef: "f1", Fresh: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := p.TransitionIssue(c.ID, "started", ""); err != nil || got.Status.Name != "Doing" {
		t.Fatalf("transition: %+v %v", got.Status, err)
	}
}

// S9: members are read in full, a set leaves the user the only member, an
// empty id removes everyone, and sending the same user adds nothing.
func TestPlankaAssignee(t *testing.T) {
	fake, p, _ := setup(t)
	backlog := fake.AddList("active", "Backlog")
	ann, bob := fake.AddUser("Ann"), fake.AddUser("Bob")
	card := fake.AddCard(backlog.ID, "work", "")
	fake.Assign(card.ID, ann.ID)
	fake.Assign(card.ID, bob.ID)
	if caps, _ := p.Capabilities(); !caps.Assign {
		t.Fatal("planka must declare assign")
	}
	got, err := p.GetIssue(card.ID)
	if err != nil || got.Assignee != "Ann" || len(got.AssigneeIDs) != 2 || !got.HoldsAssignee(bob.ID) {
		t.Fatalf("read: %+v %v", got, err)
	}
	list, _, err := p.ListIssuesPage(tracker.IssueFilter{})
	if err != nil || len(list) != 1 || len(list[0].AssigneeIDs) != 2 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if got, err = p.UpdateIssue(card.ID, tracker.UpdateIssueInput{SetAssignee: &bob.ID}); err != nil || len(got.AssigneeIDs) != 1 || got.AssigneeIDs[0] != bob.ID {
		t.Fatalf("only bob: %+v %v", got, err)
	}
	fake.Mu.Lock()
	before := len(fake.Requests)
	fake.Mu.Unlock()
	if _, err = p.UpdateIssue(card.ID, tracker.UpdateIssueInput{SetAssignee: &bob.ID}); err != nil {
		t.Fatal(err)
	}
	fake.Mu.Lock()
	for _, r := range fake.Requests[before:] {
		if strings.Contains(r, "card-memberships") {
			t.Fatalf("an unchanged assignee was written again: %s", r)
		}
	}
	fake.Mu.Unlock()
	title := "renamed"
	if got, err = p.UpdateIssue(card.ID, tracker.UpdateIssueInput{Title: &title}); err != nil || !got.HoldsAssignee(bob.ID) {
		t.Fatalf("an unrelated update dropped the member: %+v %v", got, err)
	}
	if list, _, err = p.ListIssuesPage(tracker.IssueFilter{Assignee: "Bob"}); err != nil || len(list) != 1 {
		t.Fatalf("filter by name: %+v %v", list, err)
	}
	none := ""
	if got, err = p.UpdateIssue(card.ID, tracker.UpdateIssueInput{SetAssignee: &none}); err != nil || len(got.AssigneeIDs) != 0 || got.Assignee != "" {
		t.Fatalf("clear: %+v %v", got, err)
	}
	ghost := "999"
	if _, err = p.UpdateIssue(card.ID, tracker.UpdateIssueInput{SetAssignee: &ghost}); err == nil {
		t.Fatal("an unknown user must fail")
	}
}
