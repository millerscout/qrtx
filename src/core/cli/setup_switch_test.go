package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	plankafake "github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			b, _ := os.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

func TestTrackerSetupSwitch(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-planka")
	fake := plankafake.New("pk")
	defer fake.Close()
	fake.AddList("active", "Backlog")
	fake.AddList("active", "To do")
	fake.AddList("active", "Doing")
	fake.AddList("closed", "Done")
	root := newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	t.Setenv("PLANKA_API_KEY", "pk")
	for _, title := range []string{"one", "two", "three"} {
		if out, _, err := run(t, "tracker", "add", title); err != nil {
			t.Fatalf("add: %v %s", err, out)
		}
	}
	list, _, _ := run(t, "tracker", "list")
	third := strings.Fields(strings.Split(strings.TrimSpace(list), "\n")[2])[0]
	if _, _, err := run(t, "tracker", "close", third); err != nil {
		t.Fatal(err)
	}
	setup := []string{"tracker", "setup", "planka", "--url", fake.URL, "--board", fake.BoardID, "--token-env", "PLANKA_API_KEY", "--yes"}

	before := snapshotDir(t, root)
	_, _, err := run(t, setup...)
	if err == nil || !strings.Contains(err.Error(), "--migrate copy|keep|none") {
		t.Fatalf("want a refusal naming --migrate, got %v", err)
	}
	if !sameMap(before, snapshotDir(t, root)) {
		t.Fatal("refused setup changed the repo")
	}
	if _, err := os.Stat(creds); err == nil {
		t.Fatal("refused setup wrote credentials")
	}
	initArgs := []string{"init", "--tracker", "planka", "--url", fake.URL, "--board", fake.BoardID, "--token-env", "PLANKA_API_KEY", "--yes"}
	if _, _, err := run(t, initArgs...); err == nil || !strings.Contains(err.Error(), "--migrate") {
		t.Fatalf("init: want refusal, got %v", err)
	}
	if !sameMap(before, snapshotDir(t, root)) {
		t.Fatal("refused init changed the repo (skills, constitution, .gitattributes)")
	}

	// A copy refused for queued writes writes nothing, credentials included.
	queued := queueFileWrite(t, root)
	before = snapshotDir(t, root)
	if _, _, err := run(t, append(setup, "--migrate", "copy")...); err == nil || !strings.Contains(err.Error(), "queued writes") {
		t.Fatalf("want queued-writes refusal, got %v", err)
	}
	if !sameMap(before, snapshotDir(t, root)) {
		t.Fatal("refused copy changed the repo")
	}
	if _, err := os.Stat(creds); err == nil {
		t.Fatal("refused copy wrote credentials")
	}
	if err := qrtx.DropOutboxEntry(root, queued); err != nil {
		t.Fatal(err)
	}

	// On a terminal it asks: copy, then the default scope (open).
	isTerminal = func() bool { return true }
	promptIn = strings.NewReader("copy\n\n")
	out, _, err := run(t, setup...)
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	for _, want := range []string{"3 issues (2 open) and 0 queued writes in file", "Move the issues (copy, keep or none)?", "Copy open only (2) or all (3)? [open]", "copied 2 issues from file to planka"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if blk, bind := strings.Index(out, "tracker block (planka)"), strings.Index(out, "binding for"); blk < 0 || bind < 0 || blk > bind {
		t.Fatalf("steps out of order:\n%s", out)
	}
	if n := fake.CountCards(); n != 2 {
		t.Fatalf("board has %d cards, want 2", n)
	}
	cfg, _ := qrtx.LoadRepoConfig(root)
	if cfg.Tracker.Backend != "planka" || len(cfg.Tracker.Previous) != 1 || cfg.Tracker.Previous[0].Mode != "copy" {
		t.Fatalf("%+v", cfg.Tracker)
	}
	// A re-run is not a switch and asks nothing.
	promptIn = strings.NewReader("")
	out, _, err = run(t, setup...)
	if err != nil || strings.Contains(out, "Move the issues") || !strings.Contains(out, "unchanged  .sdd.yaml tracker block (planka)") {
		t.Fatalf("re-run: %v\n%s", err, out)
	}
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestTrackerSetupFileAndConfig(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	tempCreds(t)
	if out, _, err := run(t, "tracker", "setup", "file"); err != nil {
		t.Fatalf("setup file: %v\n%s", err, out)
	}
	out, _, err := run(t, "tracker", "setup", "fakeplug", "--config", "url=http://localhost:9", "--config", "board=0012", "--config", "on=true", "--config", "n=12")
	if err != nil {
		t.Fatalf("setup fakeplug: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	for _, want := range []string{"backend: fakeplug", `board: "0012"`, `"on": true`, `"n": 12`, "url: http://localhost:9"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf(".sdd.yaml missing %q:\n%s", want, raw)
		}
	}
	if !strings.Contains(out, "go install github.com/millerscout/qrtx/cmd/qrtx-tracker-fakeplug@latest") {
		t.Fatalf("no install hint:\n%s", out)
	}
	if _, _, err := run(t, "tracker", "setup", "fakeplug", "--config", "novalue"); err == nil {
		t.Fatal("--config without = accepted")
	}
}

// queueFileWrite writes one queued transition for the file backend into the
// repo's shared outbox and returns its seq.
func queueFileWrite(t *testing.T, root string) int {
	t.Helper()
	canon, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".git", "sdd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"seq":1,"key":"t:1","repo_root":%q,"op":"transition_issue","backend":"file","issue_id":"sdd-none","args":{"category":"completed"},"attempts":0,"queued_at":"2026-11-29T00:00:00Z"}`+"\n", canon)
	if err := os.WriteFile(filepath.Join(dir, "outbox.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	return 1
}

func TestTrackerSetupUnreachableWarns(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	tempCreds(t)
	t.Setenv("PATH", t.TempDir()) // the old backend's plugin is not installed
	if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("tracker:\n  backend: gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "tracker", "setup", "file")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	if !strings.Contains(out, "warning: the current backend gone could not be read") {
		t.Fatalf("no warning:\n%s", out)
	}
}
