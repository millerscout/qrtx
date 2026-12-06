package cli

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	plankafake "github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

// The everyday commands move cards on a Planka board: add lands in Backlog,
// start in Doing with the change ref in the marker, close in Done, and close
// --canceled in the board's Archive.
func TestTrackerPlankaLifecycle(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-planka")
	fake := plankafake.New("pk")
	defer fake.Close()
	backlog := fake.AddList("active", "Backlog")
	fake.AddList("active", "To do")
	doing := fake.AddList("active", "Doing")
	done := fake.AddList("closed", "Done")
	archive := fake.ListOfType("archive")
	u, _ := url.Parse(fake.URL)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	_ = os.MkdirAll(filepath.Dir(creds), 0o755)
	_ = os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: T_PK, scopes: [%q]}\n", u.Host, fake.BoardID)), 0o600)
	t.Setenv("T_PK", "pk")
	_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(fmt.Sprintf("tracker:\n  backend: planka\n  config: {url: %q, board: %q}\n", fake.URL, fake.BoardID)), 0o644)

	listOf := func(ref string) string {
		t.Helper()
		id := ref[strings.LastIndex(ref, ":")+1:]
		c := fake.Card(id)
		if c == nil {
			t.Fatalf("no card %s (ref %s)", id, ref)
		}
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		return c.ListID
	}
	a := addIssue(t, "Dark mode")
	if !strings.HasPrefix(a, "planka:") || listOf(a) != backlog.ID {
		t.Fatalf("add: ref %s in list %s, want Backlog", a, listOf(a))
	}
	if out, errOut, err := run(t, "tracker", "start", a, "dark-mode"); err != nil {
		t.Fatalf("start: %v\n%s%s", err, out, errOut)
	}
	if listOf(a) != doing.ID {
		t.Fatalf("start left card in %s, want Doing", listOf(a))
	}
	c := fake.Card(a[strings.LastIndex(a, ":")+1:])
	fake.Mu.Lock()
	desc := *c.Description
	fake.Mu.Unlock()
	if !strings.Contains(desc, "dark-mode") {
		t.Fatalf("change ref missing from marker:\n%s", desc)
	}
	if out, errOut, err := run(t, "tracker", "close", a); err != nil || listOf(a) != done.ID {
		t.Fatalf("close: %v in %s\n%s%s", err, listOf(a), out, errOut)
	}
	b := addIssue(t, "Drop IE")
	if out, errOut, err := run(t, "tracker", "close", b, "--canceled"); err != nil || listOf(b) != archive.ID {
		t.Fatalf("close --canceled: %v in %s\n%s%s", err, listOf(b), out, errOut)
	}
	out, _, err := run(t, "tracker", "list", "--all")
	if err != nil || !strings.Contains(out, "Dark mode") || !strings.Contains(out, "Drop IE") {
		t.Fatalf("list --all: %v\n%s", err, out)
	}
}
