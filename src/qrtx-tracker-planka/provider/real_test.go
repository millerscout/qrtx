package planka_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit/kittest"
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider"
)

// TestRealPlanka runs the conformance check against a real Planka board (for
// example examples/planka). It needs QRTX_PLANKA_URL, QRTX_PLANKA_BOARD and
// QRTX_PLANKA_API_KEY. It leaves its cards in the board's Archive list.
func TestRealPlanka(t *testing.T) {
	base, board, key := os.Getenv("QRTX_PLANKA_URL"), os.Getenv("QRTX_PLANKA_BOARD"), os.Getenv("QRTX_PLANKA_API_KEY")
	if base == "" || board == "" || key == "" {
		t.Skip("set QRTX_PLANKA_URL, QRTX_PLANKA_BOARD and QRTX_PLANKA_API_KEY to check a real Planka board")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_PLANKA_API_KEY, scopes: [%q]}\n", u.Host, board)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	cfg := json.RawMessage(fmt.Sprintf(`{"url":%q,"board":%q}`, base, board))
	p := &planka.Provider{}
	kittest.Run(t, p, cfg)

	// Page Archive past one page of 50, proving the before[...] query form.
	nonce := tracker.NewNonce()
	made := map[string]bool{}
	for i := 0; i < 51; i++ {
		if err := p.Init(cfg); err != nil {
			t.Fatal(err)
		}
		is, err := p.CreateIssue(tracker.CreateIssueInput{Title: fmt.Sprintf("qrtx paging check %d", i), Description: "Created by TestRealPlanka; safe to delete.", ClientRef: nonce + fmt.Sprint(i), Fresh: true, Category: tracker.CategoryCanceled})
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		made[is.ID] = true
	}
	if err := p.Init(cfg); err != nil {
		t.Fatal(err)
	}
	f := tracker.IssueFilter{Categories: []string{tracker.CategoryCanceled}}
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
		}
		if next == "" {
			break
		}
		f.Cursor = next
	}
	for id := range made {
		if !seen[id] {
			t.Fatalf("archived card %s not listed (%d pages)", id, pages)
		}
	}
	if pages < 3 {
		t.Fatalf("only %d pages: archive did not page past 50", pages)
	}
}
