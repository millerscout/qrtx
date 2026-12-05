package kaneo_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit/kittest"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
)

// TestRealKaneo runs the conformance check against a real Kaneo project (for
// example examples/kaneo). It needs QRTX_KANEO_URL, QRTX_KANEO_PROJECT and
// QRTX_KANEO_API_KEY. It leaves its tasks archived. It may take a few minutes,
// because it waits out Kaneo's rate limit.
func TestRealKaneo(t *testing.T) {
	base, project, key := os.Getenv("QRTX_KANEO_URL"), os.Getenv("QRTX_KANEO_PROJECT"), os.Getenv("QRTX_KANEO_API_KEY")
	if base == "" || project == "" || key == "" {
		t.Skip("set QRTX_KANEO_URL, QRTX_KANEO_PROJECT and QRTX_KANEO_API_KEY to check a real Kaneo project")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_KANEO_API_KEY, scopes: [%q]}\n", u.Host, project)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TRACKER_DEADLINE", time.Now().Add(9*time.Minute).UTC().Format(time.RFC3339Nano))
	cfg := json.RawMessage(fmt.Sprintf(`{"url":%q,"project":%q}`, base, project))
	p := &kaneo.Provider{}
	kittest.Run(t, p, cfg)

	// Page the list two tasks at a time, with labels and the qrtx field.
	p.PageSize = 2
	nonce := tracker.NewNonce()
	made := map[string]bool{}
	for i := 0; i < 5; i++ {
		is, err := p.CreateIssue(tracker.CreateIssueInput{Title: fmt.Sprintf("qrtx paging check %d", i), Description: "Created by TestRealKaneo; safe to delete.",
			ClientRef: nonce + fmt.Sprint(i), Fresh: true, Category: tracker.CategoryCanceled, Labels: []string{"qrtx-check"}})
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		made[is.ID] = true
	}
	f := tracker.IssueFilter{}
	seen := map[string]bool{}
	pages := 0
	for {
		page, next, err := p.ListIssuesPage(f)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, is := range page {
			if seen[is.ID] {
				t.Fatalf("%s listed twice", is.ID)
			}
			seen[is.ID] = true
			if made[is.ID] && (len(is.Labels) != 1 || is.ClientRef == "" || is.Status.Category != tracker.CategoryCanceled) {
				t.Fatalf("listed %+v", is)
			}
		}
		if next == "" {
			break
		}
		f.Cursor = next
	}
	for id := range made {
		if !seen[id] {
			t.Fatalf("task %s not listed (%d pages)", id, pages)
		}
	}
	if pages < 3 {
		t.Fatalf("only %d pages", pages)
	}
	// A replay finds the task by its client ref.
	again, err := p.CreateIssue(tracker.CreateIssueInput{Title: "replay", ClientRef: nonce + "0"})
	if err != nil || !made[again.ID] {
		t.Fatalf("replay: %+v %v", again, err)
	}
}
