package qrtx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// hookRepo is a pickRepo whose tracker is the fake plugin, with a long
// timeout as a real .sdd.yaml may have.
func hookRepo(t *testing.T, extra string) (root, dir string) {
	t.Helper()
	root = pickRepo(t)
	dir = t.TempDir()
	t.Setenv("QRTX_FAKE_DIR", dir)
	installHelper(t, "qrtx-tracker-fake", "sdd-child")
	writeAt(t, filepath.Join(root, ".sdd.yaml"), "sync:\n  lease: 1h\ntracker:\n  backend: fake\n  config: {project: here}\n  timeout: 90\n"+extra)
	return root, dir
}

// scoped is a ref that names the current place, which only the plugin knows,
// so comparing it with a ref written otherwise runs the plugin.
func scoped(id string) string { return formatRef("fake", "here", id) }

func TestSessionChangePluginRuns(t *testing.T) {
	root, dir := hookRepo(t, "")
	pickChangeAt(t, root, "a", "fake:F-1")
	pickChangeAt(t, root, "b", scoped("F-2"))
	pickChangeAt(t, root, "archive/2026-12-01-c", scoped("F-3"))
	now := time.Now()

	// A ref as the manifest writes it needs no plugin.
	claimAs(t, root, "A", "fake:F-1", false, now)
	_ = os.Remove(filepath.Join(dir, "log"))
	wantPick(t, root, "A", root, "a")
	if log := fakeLog(dir); len(log) != 0 {
		t.Errorf("linked card: %v", log)
	}

	// Cards that no change links share one plugin run.
	for i, key := range []string{"fake:X-1", "fake:X-2", "fake:X-3"} {
		claimAs(t, root, "N", key, false, now.Add(time.Duration(i)*time.Second))
	}
	_ = os.Remove(filepath.Join(dir, "log"))
	wantPick(t, root, "N", "", "")
	if log := fakeLog(dir); len(log) > 1 {
		t.Errorf("unlinked cards: %d runs %v", len(log), log)
	}
}

// A slow plugin holds a hook for the budget, not for tracker.timeout.
func TestSessionChangeSlowPlugin(t *testing.T) {
	for _, tc := range []struct{ name, extra, ref string }{
		{"configured", "", scoped("F-9")},
		{"previous", "  previous:\n    - backend: fake\n      config: {project: old}\n      timeout: 90\n      mode: copy\n", "fake@old:F-9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, dir := hookRepo(t, tc.extra)
			pickChangeAt(t, root, "b", tc.ref)
			claimAs(t, root, "A", "fake:X-1", false, time.Now())
			setFakeMode(t, dir, "sleep")
			for _, session := range []string{"A", "other"} {
				start := time.Now()
				wantPick(t, root, session, "", "")
				if took := time.Since(start); took > 6*time.Second {
					t.Errorf("session %s took %s", session, took)
				}
			}
		})
	}
}

// A plugin that fails leaves it unknown whether another session's card is of
// the only active change, so that change is not named.
func TestSessionChangeFailingPlugin(t *testing.T) {
	root, dir := hookRepo(t, "")
	pickChangeAt(t, root, "b", scoped("F-9"))
	claimAs(t, root, "B", "fake:X-1", false, time.Now())
	wantPick(t, root, "A", root, "b")
	setFakeMode(t, dir, "nonjson")
	wantPick(t, root, "A", "", "")
}

// The newest claim's card may be of an archived change: with the plugin
// failing that cannot be told, so the older claim is not a guess to fall on.
func TestSessionChangeFailingPluginArchive(t *testing.T) {
	root, dir := hookRepo(t, "")
	pickChangeAt(t, root, "a")
	pickChangeAt(t, root, "archive/2026-12-01-c", scoped("F-3"))
	now := time.Now()
	claimAs(t, root, "A", "a/1.1", false, now)
	claimAs(t, root, "A", "fake:F-3", false, now.Add(time.Second))
	setFakeMode(t, dir, "nonjson")
	wantPick(t, root, "A", "", "")
}

// A hook never finds or creates the project of a trackers.yaml rule: until
// one is stored, the answer is unknown.
func TestSessionChangeRulePlace(t *testing.T) {
	root, dir := hookRepo(t, "")
	rules := writeRules(t, "rules:\n  - match: github.com/acme/*\n    backend: fake\n    config: {url: \"https://kaneo.example\", workspace: ws1}\n")
	writeAt(t, filepath.Join(root, ".sdd.yaml"), "sync:\n  lease: 1h\n")
	gitIn(t, root, "remote", "add", "origin", "https://github.com/acme/foo")
	pickChangeAt(t, root, "b", "fake@elsewhere:F-9")
	claimAs(t, root, "A", "fake:X-1", false, time.Now())
	places := filepath.Join(filepath.Dir(rules), TrackerPlacesFileName)
	_ = os.Remove(places)
	_ = os.Remove(filepath.Join(dir, "log"))
	wantPick(t, root, "A", "", "")
	if log := fakeLog(dir); slices.Contains(log, OpEnsurePlace) {
		t.Errorf("a hook asked for a project: %v", log)
	}
	if _, err := os.Stat(places); err == nil {
		t.Error("a hook stored a place")
	}
}

func TestListWorktreesNewline(t *testing.T) {
	skipOnWindows(t, "a newline in a path")
	root := pickRepo(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(dir, "two\nlines")
	gitIn(t, root, "worktree", "add", "-q", "-b", "side", wt)
	list, err := listWorktrees(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(list, func(w worktree) bool { return w.Path == wt && w.Branch == "side" }) {
		t.Errorf("worktrees: %v", list)
	}
}

// Both forms of the listing, -z and the older lines, read the same.
func TestParseWorktrees(t *testing.T) {
	lines := []string{"worktree /a", "HEAD 111", "branch refs/heads/main", "", "worktree /b", "HEAD 222", "detached", "locked why", ""}
	want := []worktree{{Path: "/a", Head: "111", Branch: "main"}, {Path: "/b", Head: "222", Locked: true}}
	for _, sep := range []string{"\n", "\x00"} {
		if got := parseWorktrees(strings.Join(lines, sep), sep); !slices.Equal(got, want) {
			t.Errorf("sep %q: %+v", sep, got)
		}
	}
}

func TestConfigKeyToken(t *testing.T) {
	token := "ghp_" + strings.Repeat("a1", 18)
	for _, key := range []string{token, "github_pat_" + strings.Repeat("b", 70), strings.Repeat("f0", 20)} {
		if _, err := FindConfigOption(key); err == nil || strings.Contains(err.Error(), key) {
			t.Errorf("FindConfigOption(%.6s…): %v", key, err)
		}
	}
	if _, err := FindConfigOption("nope"); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("an ordinary key is still named: %v", err)
	}
}
