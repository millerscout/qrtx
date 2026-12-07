package cli

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	ghfake "github.com/millerscout/qrtx/src/qrtx-tracker-github/provider/fakeapi"
)

// twoRepos serves o/r and o/other from one host, so that a move between them
// is a move within one host's credentials, as on github.com.
type twoRepos struct {
	url, place string // API URL and its "<host>" prefix in scopes
	old, other *ghfake.Server
}

func newTwoRepos(t *testing.T) twoRepos {
	t.Helper()
	pluginPath(t, "qrtx-tracker-github")
	old, other := ghfake.New("o/r"), ghfake.New("o/other")
	proxy := func(to string) *httputil.ReverseProxy {
		u, err := url.Parse(to)
		if err != nil {
			t.Fatal(err)
		}
		return httputil.NewSingleHostReverseProxy(u)
	}
	a, b := proxy(old.URL), proxy(other.URL)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/o/other") {
			b.ServeHTTP(w, r)
			return
		}
		a.ServeHTTP(w, r)
	}))
	t.Cleanup(func() { front.Close(); old.Close(); other.Close() })
	u, _ := url.Parse(front.URL)
	return twoRepos{url: front.URL, place: u.Host, old: old, other: other}
}

func (g twoRepos) setup(repo string, extra ...string) []string {
	return append([]string{"tracker", "setup", "github", "--repo", repo, "--api-url", g.url, "--token-command", "printf tok", "--yes"}, extra...)
}

func (g twoRepos) scope(repo string) string { return g.place + "/" + repo }

func scopedRoot(t *testing.T) (root, creds string) {
	t.Helper()
	noTerminal(t)
	root = newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, root)
	return root, tempCreds(t)
}

func editBlock(t *testing.T, root, old, new string) {
	t.Helper()
	path := filepath.Join(root, ".sdd.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("no %q in\n%s", old, raw)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func block(t *testing.T, root string) qrtx.TrackerConfig {
	t.Helper()
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Tracker
}

// S4, S5, S19, S21 and S22 against the GitHub plugin, which checks its
// credentials before it reports a scope.
func TestTrackerSetupScoped(t *testing.T) {
	g := newTwoRepos(t)
	root, creds := scopedRoot(t)
	mustRun(t, g.setup("o/r")...)
	if a := block(t, root).Applied; a == nil || a.Scope != g.scope("o/r") {
		t.Fatalf("first setup applied %+v", a)
	}
	mustRun(t, "tracker", "add", "first")
	// S19: a rerun for the same place keeps the settings.
	editBlock(t, root, "backend: github", "backend: github\n  timeout: 40\n  comments: minimal\n  mirror: change\n  status_map: {completed: completed}")
	out, _ := mustRun(t, g.setup("o/r")...)
	kept := block(t, root)
	if kept.Timeout != 40 || kept.Comments != "minimal" || kept.Mirror != "change" || kept.StatusMap["completed"] != "completed" || strings.Contains(out, "Move the issues") {
		t.Fatalf("same place: %+v\n%s", kept, out)
	}
	// S5 and S22: the new repo cannot be read before it is bound, so it is a
	// move, refused without --migrate before anything is written.
	before, credsBefore := snapshotDir(t, root), fileText(t, creds)
	out, _, err := run(t, g.setup("o/other")...)
	if err == nil || !strings.Contains(err.Error(), "--migrate copy|keep|none") || !strings.Contains(err.Error(), "not in the scopes bound") || !strings.Contains(out, "treated as a move") {
		t.Fatalf("refusal: %v\n%s", err, out)
	}
	if !sameMap(before, snapshotDir(t, root)) || fileText(t, creds) != credsBefore {
		t.Fatal("refused setup wrote something")
	}
	// S4 and S21.
	mustRun(t, g.setup("o/other", "--migrate", "keep")...)
	moved := block(t, root)
	if len(moved.Previous) != 1 || moved.Previous[0].Scope != g.scope("o/r") || moved.Previous[0].Mode != "keep" {
		t.Fatalf("previous %+v", moved.Previous)
	}
	if moved.Timeout != 40 || moved.Comments != "minimal" || moved.Mirror != "change" || moved.StatusMap != nil {
		t.Fatalf("carried %+v", moved)
	}
	if moved.Applied.Scope != g.scope("o/other") || moved.Applied.PreviousCount != 1 {
		t.Fatalf("applied %+v", moved.Applied)
	}
	listed, _ := mustRun(t, "tracker", "list")
	if strings.Contains(listed, "first") {
		t.Fatalf("the old repo's issue is listed:\n%s", listed)
	}
	mustRun(t, "tracker", "add", "second")
	oldRef := "github@" + g.scope("o/r") + ":1"
	if out, _ := mustRun(t, "tracker", "get", oldRef); !strings.Contains(out, oldRef+"  [") || !strings.Contains(out, "first") {
		t.Fatalf("old get:\n%s", out)
	}
	if out, _ := mustRun(t, "tracker", "get", "github:1"); !strings.Contains(out, "second") {
		t.Fatalf("new get:\n%s", out)
	}
	editBlock(t, root, "timeout: 40", "timeout: 41")
	mustRun(t, "tracker", "priority", "github:1", "2")
	out, _ = mustRun(t, g.setup("o/other")...)
	if strings.Contains(out, "Move the issues") || len(block(t, root).Previous) != 1 {
		t.Fatalf("rerun asked: %s", out)
	}
	// S22: with the binding gone the place cannot be read, so setup treats a
	// changed config as a move; once bound it proves to be the same place.
	if err := os.Remove(creds); err != nil {
		t.Fatal(err)
	}
	// The trailing slash changes the config and not the place.
	slashed := []string{"tracker", "setup", "github", "--repo", "o/other", "--api-url", g.url + "/", "--token-command", "printf tok", "--yes"}
	out, _ = mustRun(t, append(slashed, "--migrate", "keep")...)
	// A plugin that answers capabilities before it resolves a credential
	// (tracker-credentials-federated) reports the place even with no binding,
	// so setup proves it is the same place up front instead of treating the
	// edit as a move and finding that out afterwards.
	if strings.Contains(out, "treated as a move") || len(block(t, root).Previous) != 1 {
		t.Fatalf("same place after binding: %+v\n%s", block(t, root).Previous, out)
	}
	// S19: another backend takes none of the old backend's settings.
	editBlock(t, root, "backend: github", "backend: github\n  status_map: {completed: completed}")
	mustRun(t, slashed...)
	mustRun(t, "tracker", "setup", "file", "--migrate", "keep")
	file := block(t, root)
	if file.StatusMap != nil || file.Comments != "" || file.Timeout != 0 || file.Mirror != "change" {
		t.Fatalf("carried across backends: %+v", file)
	}
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// S15: a repository set up before places were recorded gains tracker.applied
// from a rerun with the same values.
func TestTrackerSetupApplied(t *testing.T) {
	g := newTwoRepos(t)
	root, _ := scopedRoot(t)
	mustRun(t, g.setup("o/r")...)
	raw := fileText(t, filepath.Join(root, ".sdd.yaml"))
	before, _, found := strings.Cut(raw, "  applied:")
	if !found {
		t.Fatalf("no applied:\n%s", raw)
	}
	if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	// S11: without applied, a hand edit is not noticed.
	editBlock(t, root, "repo: o/r", "repo: o/other")
	g.other.Add(ghfake.Issue{Title: "there"})
	if _, _, err := run(t, "tracker", "priority", "github:1", "1"); err != nil && strings.Contains(err.Error(), "edited by hand") {
		t.Fatal(err)
	}
	editBlock(t, root, "repo: o/other", "repo: o/r")
	out, _ := mustRun(t, g.setup("o/r")...)
	if !strings.Contains(out, "updated    .sdd.yaml tracker block (github)") || strings.Contains(out, "Move the issues") || block(t, root).Applied == nil {
		t.Fatalf("rerun:\n%s", out)
	}
	editBlock(t, root, "repo: o/r", "repo: o/other")
	if _, _, err := run(t, "tracker", "add", "x"); err == nil || !strings.Contains(err.Error(), "edited by hand") {
		t.Fatalf("later edit: %v", err)
	}
}

// S9, S10 and S13.
func TestTrackerSetupHandEdit(t *testing.T) {
	g := newTwoRepos(t)
	root, creds := scopedRoot(t)
	mustRun(t, g.setup("o/r")...)
	mustRun(t, "tracker", "add", "first")
	g.other.Add(ghfake.Issue{Title: "there"})
	editBlock(t, root, "repo: o/r", "repo: o/other")
	if _, err := kit.BindHost(creds, g.place, kit.Binding{TokenCommand: "printf tok", Scopes: []string{"o/other"}}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "x"}, {"close", "github:1"}, {"link", "github:1", "blocks", "github:2"},
		{"priority", "github:1", "1"}, {"label", "add", "github:1", "y"}, {"start", "github:1", "c1"},
	} {
		_, _, err := run(t, append([]string{"tracker"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "edited by hand") || !strings.Contains(err.Error(), g.scope("o/r")) || !strings.Contains(err.Error(), g.scope("o/other")) || !strings.Contains(err.Error(), "tracker setup") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "sdd", "changes", "c1")); !os.IsNotExist(err) {
		t.Error("a refused start created the change")
	}
	if out, _ := mustRun(t, "tracker", "list"); !strings.Contains(out, "there") {
		t.Fatalf("list:\n%s", out)
	}
	mustRun(t, "tracker", "get", "github:1")
	mustRun(t, "change", "new", "p1")
	if out, _ := mustRun(t, "change", "propose-context", "--change", "p1", "--json"); !strings.Contains(out, "there") {
		t.Fatalf("propose-context:\n%s", out)
	}
	if g.other.Issues[0].State != "open" || len(g.other.Issues) != 1 {
		t.Fatalf("the new repo was written: %+v", g.other.Issues)
	}
	// S10: setup switches from the applied place.
	_, _, err := run(t, g.setup("o/other")...)
	if err == nil || !strings.Contains(err.Error(), "switching from github@"+g.scope("o/r")+" to github@"+g.scope("o/other")) {
		t.Fatalf("setup refusal: %v", err)
	}
	isTerminal = func() bool { return true }
	promptIn, promptReader = strings.NewReader("keep\n"), nil
	out, _ := mustRun(t, g.setup("o/other")...)
	if !strings.Contains(out, "Move the issues (copy, keep or none)?") {
		t.Fatalf("no prompt:\n%s", out)
	}
	b := block(t, root)
	if b.Applied.Scope != g.scope("o/other") || len(b.Previous) != 1 || b.Previous[0].Config["repo"] != "o/r" {
		t.Fatalf("%+v", b)
	}
	mustRun(t, "tracker", "priority", "github:1", "1")
}

// D19: while plans refer to an old place that cannot be read, setup refuses
// every mode before asking or writing; removing the refs, or giving the plugin
// credentials again, lets the move through even when the old repo is gone.
func TestTrackerSetupScopedOldUnreadable(t *testing.T) {
	prepare := func(t *testing.T) (g twoRepos, root, creds string, move []string) {
		t.Helper()
		g = newTwoRepos(t)
		root, creds = scopedRoot(t)
		t.Setenv("T_GH", "tok")
		setup := func(repo string, extra ...string) []string {
			return append([]string{"tracker", "setup", "github", "--repo", repo, "--api-url", g.url, "--token-env", "T_GH", "--yes"}, extra...)
		}
		mustRun(t, setup("o/r")...)
		mustRun(t, "tracker", "add", "first")
		// Scaffolded without `change new`, which would now make a card of its own.
		if err := qrtx.NewChange(root, "p1"); err != nil {
			t.Fatal(err)
		}
		editFile(t, filepath.Join(root, "sdd", "changes", "p1", "change.sdd.md"), "packages: []\n", "packages: []\nissues: [\"github:1\"]\n")
		// Set up before places were recorded, then lose the token and the repo.
		path := filepath.Join(root, ".sdd.yaml")
		before, _, _ := strings.Cut(fileText(t, path), "  applied:")
		if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		g.old.Close()
		t.Setenv("T_GH", "")
		return g, root, creds, setup("o/other")
	}

	t.Run("refused in every mode", func(t *testing.T) {
		_, root, creds, move := prepare(t)
		before, credsBefore := snapshotDir(t, root), fileText(t, creds)
		for _, extra := range [][]string{nil, {"--migrate", "none"}, {"--migrate", "keep"}, {"--migrate", "copy"}} {
			for _, cmd := range [][]string{move, append([]string{"init", "--tracker", "github"}, move[3:]...)} {
				_, _, err := run(t, append(append([]string{}, cmd...), extra...)...)
				if err == nil || !strings.Contains(err.Error(), "no move was made, in any mode") || !strings.Contains(err.Error(), "T_GH") || !strings.Contains(err.Error(), "plans refer") {
					t.Fatalf("%v %v: %v", cmd[0], extra, err)
				}
			}
		}
		// On a terminal it does not ask a question every answer would fail.
		isTerminal = func() bool { return true }
		promptIn, promptReader = strings.NewReader("none\n"), nil
		out, _, err := run(t, move...)
		if err == nil || strings.Contains(out, "Move the issues") {
			t.Fatalf("terminal: %v\n%s", err, out)
		}
		if !sameMap(before, snapshotDir(t, root)) || fileText(t, creds) != credsBefore {
			t.Fatal("a refusal wrote something")
		}
	})

	t.Run("any token reads the place of a repo that is gone", func(t *testing.T) {
		g, root, _, move := prepare(t)
		t.Setenv("T_GH", "any-value")
		mustRun(t, append(move, "--migrate", "none")...)
		b := block(t, root)
		if len(b.Previous) != 1 || b.Previous[0].Scope != g.scope("o/r") {
			t.Fatalf("%+v", b.Previous)
		}
		if got := fileText(t, filepath.Join(root, "sdd", "changes", "p1", "change.sdd.md")); !strings.Contains(got, "github@"+g.scope("o/r")+":1") {
			t.Fatalf("plan not scoped:\n%s", got)
		}
	})

	t.Run("removing the refs", func(t *testing.T) {
		_, root, _, move := prepare(t)
		editFile(t, filepath.Join(root, "sdd", "changes", "p1", "change.sdd.md"), "issues: [\"github:1\"]\n", "")
		// The token is still missing: with nothing referring to the old place the
		// move is allowed; only setup's check afterwards fails, for the token.
		out, _, err := run(t, append(move, "--migrate", "none")...)
		if err == nil || !strings.Contains(err.Error(), "check(s) failed") || block(t, root).Config["repo"] != "o/other" || !strings.Contains(out, "left github behind") {
			t.Fatalf("not moved: %v\n%s", err, out)
		}
	})
}
