package qrtx

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestWatchTaskFiles(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string, age time.Duration) string {
		t.Helper()
		p := filepath.Join(root, "sdd", "changes", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		// Distinct mtimes, whatever the filesystem's resolution.
		at := time.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	files := func(box string, age time.Duration) {
		write("phased/change.sdd.md", "- ["+box+"] 1.1 `phases/01-a.md`\n- ["+box+"] V1.1 check\n- ["+box+"] a wiki page\n", age)
		write("phased/phases/01-a.md", "- ["+box+"] 1.1 do it\n", age)
		write("flat/change.sdd.md", "- ["+box+"] 2.1 do it\n", age)
	}
	files(" ", time.Hour)
	watchRoot(root, io.Discard)

	// Entries outside this root's folders: one file is gone, one is there.
	elsewhere := t.TempDir()
	gone, kept := filepath.Join(elsewhere, "gone.md"), filepath.Join(elsewhere, "kept.md")
	if err := os.WriteFile(kept, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := withSync(root, time.Now(), 0, true, func(tx *syncTx) error {
		tx.state.Watch[gone] = &watchEntry{}
		tx.state.Watch[kept] = &watchEntry{}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	files("x", time.Minute)
	watchRoot(root, io.Discard)

	evs, err := EventsAfter(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range evs {
		got = append(got, e.Summary()[:strings.Index(e.Summary(), " in ")])
	}
	sort.Strings(got)
	if want := "flat/2.1 done,phased/1.1 done"; strings.Join(got, ",") != want {
		t.Fatalf("events %q, want %q", got, want)
	}
	dir, _ := trackerStateDir(root)
	watch := readSyncStateRO(dir).Watch
	if _, ok := watch[gone]; ok {
		t.Fatal("the entry of a missing file stayed")
	}
	if _, ok := watch[kept]; !ok || len(watch) != 3 {
		t.Fatalf("watch entries: %v", watch)
	}
}

func TestWatchOrder(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "sdd", "changes", "demo", changeFileName)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	var want []string
	for i := 1; i <= 12; i++ {
		want = append(want, fmt.Sprintf("1.%d", i))
	}
	want = append(want, "V1")
	for n, box := range []string{" ", "x"} {
		body := ""
		for _, id := range want {
			body += "- [" + box + "] " + id + " do it\n"
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(time.Duration(n-2) * time.Minute)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		watchRoot(root, io.Discard)
	}
	evs, err := EventsAfter(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range evs {
		got = append(got, e.Task)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("order %v, want %v", got, want)
	}
}

// A tick in a second worktree belongs to that worktree, whichever root's scan
// found it.
func TestWatchAttributionByWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	base := t.TempDir()
	root, wt := filepath.Join(base, "main"), filepath.Join(base, "wt")
	rel := filepath.Join("sdd", "changes", "demo", changeFileName)
	tick := func(dir, box string, age time.Duration) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("- ["+box+"] 1.1 do it\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	tick(root, " ", time.Hour)
	git("init", "-q")
	git("add", "-A")
	git("commit", "-q", "-m", "demo")
	git("worktree", "add", "-q", "-b", "feature", wt)
	bFile := filepath.Join(canonicalRoot(wt), rel)
	tick(wt, " ", time.Hour)
	dir, _ := trackerStateDir(root)
	check := func(box string, age time.Duration, scanner string) {
		t.Helper()
		// An entry an older version wrote names the scanning root.
		if e := readSyncStateRO(dir).Watch; len(e) > 0 {
			if err := withSync(root, time.Now(), 0, true, func(tx *syncTx) error {
				for _, w := range tx.state.Watch {
					w.Root = canonicalRoot(root)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		tick(wt, box, age)
		watchRoot(scanner, io.Discard)
		var found *watchEntry
		for path, e := range readSyncStateRO(dir).Watch {
			if canonicalRoot(path) == bFile {
				found = e
			}
		}
		if found == nil || found.Root != canonicalRoot(wt) {
			t.Fatalf("scan by %s: watch entry %+v, want root %s", scanner, found, wt)
		}
	}
	watchRoot(root, io.Discard)
	check("x", 3*time.Minute, root)
	check(" ", 2*time.Minute, wt)
	evs, err := EventsAfter(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 {
		t.Fatalf("events %+v", evs)
	}
	for _, e := range evs {
		if e.Root != canonicalRoot(wt) {
			t.Fatalf("event root %s, want %s", e.Root, wt)
		}
	}
}
