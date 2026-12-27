package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeRules points QRTX_TRACKERS at a new rules file holding body.
func writeRules(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), TrackerDefaultsFileName)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_TRACKERS", p)
	return p
}

// originRepoT is a git repository with origin url ("" for none).
func originRepoT(t *testing.T, url string) string {
	t.Helper()
	root := newGitRepoT(t)
	if url != "" {
		gitT(t, root, "remote", "add", "origin", url)
	}
	return root
}

const twoRules = `rules:
  - match: github.com/millerscout/*
    backend: fake
    config: {scope: mine}
    mirror: phases
  - match: github.com/acme/*
    backend: fake
    config: {scope: acme}
  - match: github.com/millerscout/f*
    backend: fake
    config: {scope: later}
`

func ruleScope(t *testing.T, root string) string {
	t.Helper()
	s, _, err := loadTrackerSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	if s.Rule == nil {
		return ""
	}
	return s.Config["scope"].(string)
}

func TestTrackerDefaultsMatch(t *testing.T) {
	writeRules(t, twoRules)
	for url, want := range map[string]string{
		"https://github.com/millerscout/foo.git": "mine",
		"git@github.com:MillerScout/Foo.git":     "mine",
		"https://github.com/acme/bar":            "acme",
		"https://github.com/other/foo":           "",
		"https://github.com/millerscout/a/foo":   "",
		"https://gitlab.com/millerscout/foo":     "",
		"":                                       "",
	} {
		if got := ruleScope(t, originRepoT(t, url)); got != want {
			t.Errorf("origin %q: rule %q, want %q", url, got, want)
		}
	}
}

func TestTrackerDefaultsBlockWins(t *testing.T) {
	writeRules(t, twoRules)
	for _, yml := range []string{"tracker:\n  backend: file\n", "tracker:\n  mirror: change\n", "tracker: {}\n", "tracker:\n"} {
		root := originRepoT(t, "https://github.com/millerscout/foo")
		writeT(t, root, RepoConfigFile, yml)
		s, cfg, err := loadTrackerSettings(root)
		if err != nil || s.Rule != nil || s.Backend != fileBackendName {
			t.Errorf("%q: rule %v backend %s err %v", yml, s.Rule, s.Backend, err)
		}
		_ = cfg
	}
	// Other keys of .sdd.yaml do not count as a tracker block, and the raw
	// block stays empty.
	root := originRepoT(t, "https://github.com/millerscout/foo")
	writeT(t, root, RepoConfigFile, "pr_mode: change\n")
	s, cfg, err := loadTrackerSettings(root)
	if err != nil || s.Rule == nil || cfg.Tracker.Backend != "" {
		t.Fatalf("rule %v block %+v err %v", s.Rule, cfg.Tracker, err)
	}
}

func TestTrackerDefaultsHostTracker(t *testing.T) {
	writeRules(t, "rules: [{match: nonsense}]\n")
	root := originRepoT(t, "https://github.com/millerscout/foo")
	SetIssueTracker(newFileTracker(root))
	t.Cleanup(func() { SetIssueTracker(nil) })
	s, _, err := loadTrackerSettings(root)
	if err != nil || s.Rule != nil {
		t.Fatalf("rule %v err %v", s.Rule, err)
	}
}

func TestTrackerDefaultsBadFile(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"unknown key": {"rules:\n  - {match: github.com/a/*, backend: fake, token: x}\n", `unknown key "token"`},
		"top key":     {"token: x\n", `unknown key "token"`},
		"not yaml":    {"rules: [\n", "yaml"},
		"host glob":   {"rules:\n  - {match: '*/a/*', backend: fake}\n", "host and owner"},
		"owner glob":  {"rules:\n  - {match: 'github.com/*/x', backend: fake}\n", "host and owner"},
		"short":       {"rules:\n  - {match: 'github.com/*', backend: fake}\n", "<host>/<owner>/<name>"},
		"no backend":  {"rules:\n  - {match: 'github.com/a/*'}\n", "backend is required"},
		"bad mirror":  {"rules:\n  - {match: 'github.com/a/*', backend: fake, mirror: x}\n", "rules[0]: mirror"},
	} {
		p := writeRules(t, tc.body)
		_, _, err := loadTrackerSettings(originRepoT(t, "https://github.com/z/z"))
		if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
		// Repositories a rule could not apply to keep working.
		if _, _, err := loadTrackerSettings(originRepoT(t, "")); err != nil {
			t.Errorf("%s, no origin: %v", name, err)
		}
		block := originRepoT(t, "https://github.com/z/z")
		writeT(t, block, RepoConfigFile, "tracker:\n  backend: file\n")
		if _, _, err := loadTrackerSettings(block); err != nil {
			t.Errorf("%s, with a block: %v", name, err)
		}
	}
}

func TestTrackerDefaultsReadableWarning(t *testing.T) {
	skipOnWindows(t, "file modes")
	p := writeRules(t, twoRules)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	old := rulesWarnOut
	rulesWarnOut = &out
	t.Cleanup(func() { rulesWarnOut = old })
	if got := ruleScope(t, originRepoT(t, "https://github.com/acme/bar")); got != "acme" {
		t.Fatalf("rule %q", got)
	}
	if !strings.Contains(out.String(), p) {
		t.Fatalf("no warning: %q", out.String())
	}
}

// S6, S18, S20: the readers that do not go through loadTrackerSettings.
func TestTrackerDefaultsOtherReaders(t *testing.T) {
	writeRules(t, twoRules)
	dir := t.TempDir()
	t.Setenv("QRTX_FAKE_DIR", dir)
	installHelper(t, "qrtx-tracker-fake")
	root := originRepoT(t, "https://github.com/millerscout/foo")

	tr, warn := proposeTracker(root)
	if tr == nil || warn != "" || tr.Backend != "fake" {
		t.Fatalf("proposeTracker %v %q", tr, warn)
	}
	if !mirrorEnabled(root) {
		t.Fatal("the rule's mirror: phases does not count")
	}
	if mirrorEnabled(originRepoT(t, "https://github.com/acme/bar")) {
		t.Fatal("mirror on without the key")
	}
	rep, err := DetectSwitch(root, TrackerConfig{Backend: "fake", Config: map[string]any{"scope": "mine"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.SamePlace || rep.FromBackend() != fileBackendName {
		t.Fatalf("switch leaves %s (same %v)", rep.FromBackend(), rep.SamePlace)
	}
	if _, err := os.Stat(filepath.Join(root, RepoConfigFile)); !os.IsNotExist(err) {
		t.Fatalf("%s was written: %v", RepoConfigFile, err)
	}
}

// S13: a rule that takes over a repository with open file issues says so once
// and still opens.
func TestTrackerDefaultsFileIssuesWarning(t *testing.T) {
	writeRules(t, twoRules)
	installHelper(t, "qrtx-tracker-fake")
	root := originRepoT(t, "https://github.com/millerscout/foo")
	var out bytes.Buffer
	old := rulesWarnOut
	rulesWarnOut = &out
	t.Cleanup(func() { rulesWarnOut = old })

	ft := newFileTracker(root)
	done, err := ft.CreateIssue(CreateIssueInput{Title: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ft.TransitionIssue(done.ID, CategoryCompleted, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenTracker(root); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("no open issue, yet: %s", out.String())
	}
	if _, err := ft.CreateIssue(CreateIssueInput{Title: "open"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := OpenTracker(root); err != nil {
			t.Fatal(err)
		}
	}
	got := out.String()
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, "1 open issues") || !strings.Contains(got, "backend: file") || !strings.Contains(got, "tracker setup fake") {
		t.Fatalf("warning: %q", got)
	}
}
