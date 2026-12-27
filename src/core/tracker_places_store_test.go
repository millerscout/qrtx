package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// placeSetup is a rules file for owners acme and zed over the fake plugin, and
// the fake's directory.
func placeSetup(t *testing.T) (dir string) {
	t.Helper()
	body := "rules:\n"
	for _, owner := range []string{"acme", "zed"} {
		body += "  - match: github.com/" + owner + "/*\n    backend: fake\n    config: {url: \"https://kaneo.example/\", workspace: ws1}\n"
	}
	writeRules(t, body)
	dir = t.TempDir()
	t.Setenv("QRTX_FAKE_DIR", dir)
	installHelper(t, "qrtx-tracker-fake")
	return dir
}

func openList(t *testing.T, root string) (*Tracker, error) {
	t.Helper()
	tr, err := OpenTracker(root)
	if err != nil {
		return nil, err
	}
	_, err = tr.ListIssues(IssueFilter{})
	return tr, err
}

func ensureCalls(dir string) int {
	n := 0
	for _, op := range fakeLog(dir) {
		if op == OpEnsurePlace {
			n++
		}
	}
	return n
}

func storedPlaces(t *testing.T) trackerPlaces {
	t.Helper()
	path, err := trackerPlacesPath()
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadTrackerPlaces(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTrackerPlacesStore(t *testing.T) {
	writeRules(t, "rules: []\n")
	path, err := trackerPlacesPath()
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadTrackerPlaces(path)
	if err != nil || len(m) != 0 {
		t.Fatalf("missing file: %v %v", m, err)
	}
	unlock, err := lockTrackerPlaces(path)
	if err != nil {
		t.Fatal(err)
	}
	m["github.com/a/b"] = TrackerPlace{Backend: "kaneo", URL: "u", Parent: "w", ID: "p", Name: "b"}
	if err := saveTrackerPlaces(path, m); err != nil {
		t.Fatal(err)
	}
	unlock()
	got := storedPlaces(t)
	if got["github.com/a/b"] != m["github.com/a/b"] {
		t.Fatalf("round trip: %+v", got)
	}
	info, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
}

// S1, S2: the first use creates and stores the project; later ones reuse it.
func TestTrackerPlacesFirstUse(t *testing.T) {
	dir := placeSetup(t)
	root := originRepoT(t, "https://github.com/acme/foo")
	tr, err := openList(t, root)
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.Scope(); got != "p1" {
		t.Fatalf("scope in the first process %q", got)
	}
	want := TrackerPlace{Backend: "fake", URL: "https://kaneo.example", Parent: "ws1", ID: "p1", Name: "foo"}
	if got := storedPlaces(t)["github.com/acme/foo"]; got != want {
		t.Fatalf("stored %+v", got)
	}
	if _, err := openList(t, root); err != nil {
		t.Fatal(err)
	}
	if n := ensureCalls(dir); n != 1 {
		t.Fatalf("%d ensure_place calls", n)
	}
	// S6: nothing is written into the repository.
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = root
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != "" {
		t.Fatalf("status %q %v", out, err)
	}
}

// S19: two owners, one workspace.
func TestTrackerPlacesSameName(t *testing.T) {
	placeSetup(t)
	if _, err := openList(t, originRepoT(t, "https://github.com/acme/foo")); err != nil {
		t.Fatal(err)
	}
	// The plugin adopts by name, so make it answer the first project again.
	tr, err := openList(t, originRepoT(t, "https://github.com/zed/foo"))
	if err != nil {
		t.Fatal(err)
	}
	got := storedPlaces(t)["github.com/zed/foo"]
	if got.Name != "zed/foo" || got.ID == "p1" || tr.Scope() != got.ID {
		t.Fatalf("stored %+v scope %q", got, tr.Scope())
	}
}

// S8: two first uses at once make one project.
func TestTrackerPlacesConcurrent(t *testing.T) {
	dir := placeSetup(t)
	root := originRepoT(t, "https://github.com/acme/foo")
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tr, err := OpenTracker(root)
			if err == nil {
				_, err = tr.ListIssues(IssueFilter{})
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := ensureCalls(dir); n != 1 {
		t.Fatalf("%d ensure_place calls", n)
	}
}

// S7, S14: a failed first use stores nothing and queues nothing.
func TestTrackerPlacesUnreachable(t *testing.T) {
	dir := placeSetup(t)
	root := originRepoT(t, "https://github.com/acme/foo")
	for mode, want := range map[string]string{"down": "https://kaneo.example", "noensure": "qrtx plugin update"} {
		setFakeMode(t, dir, mode)
		_, err := openList(t, root)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", mode, err)
		}
		tr, err := OpenTracker(root)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := queueEntry(root, "k", OpCreateIssue, "fake", tr.Scope(), "", CreateIssueInput{Title: "x"}); err == nil {
			t.Fatalf("%s: a write with no place was queued", mode)
		}
	}
	if m := storedPlaces(t); len(m) != 0 {
		t.Fatalf("stored %+v", m)
	}
	if _, err := os.Stat(filepath.Join(root, IssuesFile)); !os.IsNotExist(err) {
		t.Fatalf("a file issue was written: %v", err)
	}
	setFakeMode(t, dir, "")
	if _, err := openList(t, root); err != nil {
		t.Fatal(err)
	}
}

// S16: a rule that moved, or a project that is gone, names --forget.
func TestTrackerPlacesForgetHint(t *testing.T) {
	dir := placeSetup(t)
	root := originRepoT(t, "https://github.com/acme/foo")
	if _, err := openList(t, root); err != nil {
		t.Fatal(err)
	}
	const hint = "--forget github.com/acme/foo"
	path, _ := trackerPlacesPath()
	m := storedPlaces(t)
	moved := m["github.com/acme/foo"]
	moved.Parent = "old"
	if err := saveTrackerPlaces(path, trackerPlaces{"github.com/acme/foo": moved}); err != nil {
		t.Fatal(err)
	}
	if _, err := openList(t, root); err == nil || !strings.Contains(err.Error(), hint) {
		t.Fatalf("moved rule: %v", err)
	}
	if err := saveTrackerPlaces(path, m); err != nil {
		t.Fatal(err)
	}
	setFakeMode(t, dir, "gone")
	if _, err := openList(t, root); err == nil || !strings.Contains(err.Error(), hint) {
		t.Fatalf("gone project: %v", err)
	}
}

// ruleOver turns a repo of the oidc or login helpers into one a rule covers:
// no .sdd.yaml, an origin, and the plugin's own cred_scope left to the fake.
func ruleOver(t *testing.T, root, dir string) {
	t.Helper()
	writeRules(t, "rules:\n  - match: github.com/acme/*\n    backend: fake\n    config: {url: \"https://kaneo.example\", workspace: ws1}\n")
	for _, f := range []string{filepath.Join(root, RepoConfigFile), filepath.Join(dir, "cred-scope")} {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	gitT(t, root, "init", "-q")
	gitT(t, root, "remote", "add", "origin", "https://github.com/acme/foo")
}

// S10: a binding scoped to the workspace covers the resolved project, from
// any of the three binding files, which keep their bytes.
func TestTrackerPlacesBindings(t *testing.T) {
	check := func(t *testing.T, root, file string, allowed bool, host string) {
		t.Helper()
		before, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		err = listOnce(t, root)
		if allowed && err != nil {
			t.Fatal(err)
		}
		if !allowed && (err == nil || !strings.Contains(err.Error(), "ws1") || !strings.Contains(err.Error(), host)) {
			t.Fatalf("want a refusal naming the workspace and host, got %v", err)
		}
		if after, _ := os.ReadFile(file); string(after) != string(before) {
			t.Fatalf("%s changed", file)
		}
	}
	for _, scope := range []string{"ws1", "other"} {
		t.Run("keychain "+scope, func(t *testing.T) {
			old := loginStore
			loginStore = fakeSecrets{credentialKeychainService + "/item": "fake-kc"}
			t.Cleanup(func() { loginStore = old; resetKeychainTimeouts() })
			resetTokenCache(t)
			root, dir := fakeRepo(t, "")
			cred := filepath.Join(t.TempDir(), "credentials.yaml")
			t.Setenv("QRTX_CREDENTIALS", cred)
			body := "hosts:\n  kaneo.example:\n    token_keychain: item\n    scopes: [" + scope + "]\n"
			for name, v := range map[string]string{cred: body, filepath.Join(dir, "host"): "kaneo.example", filepath.Join(dir, "cred-scope"): "x"} {
				if err := os.WriteFile(name, []byte(v), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			ruleOver(t, root, dir)
			check(t, root, cred, scope == "ws1", "kaneo.example")
		})
		t.Run("oidc "+scope, func(t *testing.T) {
			tok := fakeJWT(map[string]any{"aud": "A", "sub": "s"})
			root, dir, _ := oidcRepo(t, "ok", tok, "api_key bearer")
			path := os.Getenv("QRTX_OIDC")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "'*'", scope, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			ruleOver(t, root, dir)
			check(t, root, path, scope == "ws1", "kaneo.example.com")
		})
		t.Run("login "+scope, func(t *testing.T) {
			root, dir, iss, _ := loginRepo(t, "api_key bearer")
			seedLogin(t, iss, "rt-0", time.Hour)
			rebindLogin(t, iss, func(b *kit.LoginBinding) { b.Scopes = []string{scope} })
			ruleOver(t, root, dir)
			check(t, root, os.Getenv("QRTX_LOGIN"), scope == "ws1", testHost)
		})
	}
}
