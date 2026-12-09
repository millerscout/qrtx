package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	kaneo "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// checking is the transport the plugin's requests go through: it records each
// request and notes the ones the proxy would not add the key to.
type checking struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen []string
	bad  []string
}

func (c *checking) RoundTrip(r *http.Request) (*http.Response, error) {
	line := r.Method + " " + r.URL.RequestURI()
	c.mu.Lock()
	c.seen = append(c.seen, line)
	if !injectable(r) {
		c.bad = append(c.bad, line)
	}
	c.mu.Unlock()
	return c.next.RoundTrip(r)
}

// TestPluginFlows runs the Kaneo plugin's own flows against its fake API and
// fails when it sends a call the proxy would not add the key to, so a new
// plugin call cannot ship without the injection table learning it (S15, D9).
func TestPluginFlows(t *testing.T) {
	fake := fakeapi.New("key-1")
	t.Cleanup(fake.Close)
	fake.Users = map[string]string{"user-1": "Fake User"}
	ck := &checking{next: http.DefaultTransport}
	old := http.DefaultTransport
	http.DefaultTransport = ck
	t.Cleanup(func() { http.DefaultTransport = old })

	u, _ := url.Parse(fake.URL)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_TEST_KANEO, scopes: [%q]}\n", u.Host, fake.ProjectID)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_KANEO", "key-1")
	p := &kaneo.Provider{}
	if err := p.Init([]byte(fmt.Sprintf(`{"url":%q,"project":%q}`, fake.URL, fake.ProjectID))); err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }
	must := func(is tracker.Issue, err error) tracker.Issue {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return is
	}

	// Create, update, transition, comment, read and list: the calls qrtx core
	// makes for a change.
	a := must(p.CreateIssue(tracker.CreateIssueInput{Title: "First", Description: "d", Category: tracker.CategoryUnstarted, Labels: []string{"x"}, ClientRef: "ref-a", Fresh: true}))
	b := must(p.CreateIssue(tracker.CreateIssueInput{Title: "Second", Category: tracker.CategoryUnstarted, ClientRef: "ref-b", Parent: a.ID}))
	prio := 2
	must(p.UpdateIssue(a.ID, tracker.UpdateIssueInput{Title: str("First, edited"), Description: str("d2"), Priority: &prio, Labels: []string{"y"}}))
	must(p.UpdateIssue(a.ID, tracker.UpdateIssueInput{AddLinks: []tracker.IssueLink{{Type: "blocks", ID: b.ID}}}))
	must(p.UpdateIssue(a.ID, tracker.UpdateIssueInput{RemoveLinks: []tracker.IssueLink{{Type: "blocks", ID: b.ID}}}))
	must(p.UpdateIssue(b.ID, tracker.UpdateIssueInput{SetParent: str("")}))
	must(p.UpdateIssue(a.ID, tracker.UpdateIssueInput{SetAssignee: str("user-1")}))
	for _, step := range [][2]string{{tracker.CategoryStarted, ""}, {tracker.CategoryStarted, "In Review"}, {tracker.CategoryCompleted, ""}} {
		must(p.TransitionIssue(a.ID, step[0], step[1]))
	}
	if err := p.Comment(a.ID, "a note", "c-1"); err != nil {
		t.Fatal(err)
	}
	must(p.GetIssue(a.ID))
	if _, _, err := p.ListIssuesPage(tracker.IssueFilter{}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Capabilities(); err != nil {
		t.Fatal(err)
	}

	if len(ck.seen) < 15 {
		t.Fatalf("only %d requests ran; the flow no longer exercises the plugin", len(ck.seen))
	}
	if len(ck.bad) > 0 {
		t.Fatalf("the plugin sends calls the proxy would refuse; add them to injectRoutes if the plugin needs them:\n  %s", strings.Join(ck.bad, "\n  "))
	}
}
