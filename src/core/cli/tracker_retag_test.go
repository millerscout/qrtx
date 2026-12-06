package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func addRef(t *testing.T, args ...string) string {
	t.Helper()
	out, errOut, err := run(t, append([]string{"tracker", "add"}, args...)...)
	if err != nil {
		t.Fatalf("add: %v\n%s", err, errOut)
	}
	return strings.Fields(out)[1]
}

func mustOut(t *testing.T, args ...string) string {
	t.Helper()
	out, errOut, err := run(t, args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s%s", args, err, out, errOut)
	}
	return out
}

// S2, and S3, S6 and S7 through the command.
func retagCommand(t *testing.T) {
	t.Helper()
	ref := addRef(t, "AB-1 [X][x] text", "--label", "keep")
	only := addRef(t, "[only]")
	out := mustOut(t, "tracker", "retag")
	if !strings.Contains(out, `"AB-1 [X][x] text" -> "AB-1 text" add labels: X`) || !strings.Contains(out, "would retag 1 issues; 1 skipped, 0 failed") || strings.Contains(out, "recorded in") {
		t.Fatalf("preview:\n%s", out)
	}
	if got := mustOut(t, "tracker", "get", ref); !strings.Contains(got, "AB-1 [X][x] text") || strings.Contains(got, "keep, X") {
		t.Fatalf("preview wrote:\n%s", got)
	}
	out, _, err := run(t, "tracker", "retag", "--yes")
	if err == nil || !strings.Contains(out, "retagged 1 issues; 1 skipped, 0 failed") || !strings.Contains(out, "recorded in") || !strings.Contains(out, "skipped "+only) {
		t.Fatalf("write: %v\n%s", err, out)
	}
	if got := mustOut(t, "tracker", "get", ref); !strings.Contains(got, "] AB-1 text\n") || !strings.Contains(got, "labels: ") {
		t.Fatalf("after write:\n%s", got)
	}
	// The recorded ref restores the old title as written.
	path := strings.TrimSpace(strings.SplitN(strings.SplitN(out, "recorded in ", 2)[1], "\n", 2)[0])
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Ref, Old string }
	if err := json.Unmarshal([]byte(strings.SplitN(string(raw), "\n", 2)[0]), &rec); err != nil {
		t.Fatal(err)
	}
	mustOut(t, "tracker", "title", rec.Ref, rec.Old)
	if got := mustOut(t, "tracker", "get", ref); !strings.Contains(got, "] AB-1 [X][x] text\n") {
		t.Fatalf("restore with %s:\n%s", rec.Ref, got)
	}
	mustOut(t, "tracker", "title", ref, "AB-1 text")
	mustOut(t, "tracker", "title", only, "named")
	if out := mustOut(t, "tracker", "retag", "--yes"); !strings.Contains(out, "retagged 0 issues") || strings.Contains(out, "recorded in") {
		t.Fatalf("second run:\n%s", out)
	}
	if _, _, err := run(t, "tracker", "retag", "--dry-run"); err == nil {
		t.Fatal("unknown flag accepted")
	}
}

func TestRetagFile(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	retagCommand(t)
	if m, _ := filepath.Glob(filepath.Join(root, ".sdd", "retag-*.jsonl")); len(m) != 1 {
		t.Fatal(m)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdd", ".gitignore")); err != nil {
		t.Fatal(err)
	}
}

func TestRetagKaneo(t *testing.T) {
	kaneoRepo(t, 30)
	retagCommand(t)
}

// S8.
func trackerTitle(t *testing.T) {
	t.Helper()
	other := addRef(t, "other")
	ref := addRef(t, "old", "--label", "ui", "--priority", "2")
	mustOut(t, "tracker", "link", ref, "blocks", other)
	before := mustOut(t, "tracker", "get", ref)
	mustOut(t, "tracker", "title", ref, "new name")
	after := mustOut(t, "tracker", "get", ref)
	if after != strings.Replace(before, "] old\n", "] new name\n", 1) || !strings.Contains(after, "labels: ui") || !strings.Contains(after, "priority: 2") || !strings.Contains(after, "blocks ") {
		t.Fatalf("before:\n%s\nafter:\n%s", before, after)
	}
	for _, args := range [][]string{{"tracker", "title", ref, "  "}, {"tracker", "title", ref}} {
		if _, _, err := run(t, args...); err == nil {
			t.Fatalf("%q accepted", args)
		}
	}
	if got := mustOut(t, "tracker", "get", ref); got != after {
		t.Fatalf("refused title wrote:\n%s", got)
	}
}

func TestTrackerTitleFile(t *testing.T) {
	noTerminal(t)
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	trackerTitle(t)
}

func TestTrackerTitleKaneo(t *testing.T) {
	kaneoRepo(t, 30)
	trackerTitle(t)
}

func TestTrackerTitleIgnored(t *testing.T) {
	tr := &qrtx.Tracker{Backend: "fake", IssueTracker: ignoringTracker{}, Root: t.TempDir()}
	if _, err := qrtx.SetTitle(tr, "1", "new"); err == nil || !strings.Contains(err.Error(), "ignored title") {
		t.Fatal(err)
	}
}

// S9.
func TestTrackerShowsLabels(t *testing.T) {
	noTerminal(t)
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	blocker := addRef(t, "blocker")
	ref := addRef(t, "blocked", "--label", "ui", "--label", "api", "--priority", "1")
	mustOut(t, "tracker", "link", blocker, "blocks", ref)
	list := mustOut(t, "tracker", "list")
	for _, want := range []string{
		ref + "\tbacklog\tblocked\tP1\tlabels ui, api\tblocked by " + blocker + "\n",
		blocker + "\tbacklog\tblocker\n",
	} {
		if !strings.Contains(list, want) {
			t.Fatalf("missing %q in\n%s", want, list)
		}
	}
	if got := mustOut(t, "tracker", "get", ref); !strings.Contains(got, "\n  labels: ui, api\n") {
		t.Fatal(got)
	}
	if got := mustOut(t, "tracker", "get", blocker); strings.Contains(got, "labels") {
		t.Fatal(got)
	}
}
