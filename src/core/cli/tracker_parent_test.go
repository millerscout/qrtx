package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	ghfake "github.com/millerscout/qrtx/src/qrtx-tracker-github/provider/fakeapi"
	jirafake "github.com/millerscout/qrtx/src/qrtx-tracker-jira/provider/fakeapi"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
	plankafake "github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

func mustRun(t *testing.T, args ...string) (string, string) {
	t.Helper()
	out, errOut, err := run(t, args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s%s", args, err, out, errOut)
	}
	return out, errOut
}

func bareID(ref string) string { return ref[strings.Index(ref, ":")+1:] }

// parentCommands drives `tracker add --parent`, `tracker parent` and --none,
// checking that get and list agree.
func parentCommands(t *testing.T) {
	t.Helper()
	top := addIssue(t, "Top")
	out, _ := mustRun(t, "tracker", "add", "--parent", top, "Child")
	child := strings.TrimSpace(strings.TrimPrefix(out, "added "))
	other := addIssue(t, "Other")
	check := func(ref, parent string) {
		t.Helper()
		want := ""
		if parent != "" {
			want = bareID(parent)
		}
		if got := getJSON(t, ref).Parent; got != want {
			t.Fatalf("get %s: parent %q want %q", ref, got, want)
		}
		for _, is := range listJSON(t) {
			if is.ID == bareID(ref) && is.Parent != want {
				t.Fatalf("list %s: parent %q want %q", ref, is.Parent, want)
			}
		}
	}
	check(child, top)
	if out, _ := mustRun(t, "tracker", "get", child); !strings.Contains(out, "parent: "+top) {
		t.Fatalf("get text:\n%s", out)
	}
	if out, _ := mustRun(t, "tracker", "parent", other, child); !strings.Contains(out, other+" parent "+child) {
		t.Fatalf("parent: %q", out)
	}
	check(other, child)
	// S2: a cycle and another backend fail and change nothing.
	for _, bad := range [][2]string{{top, other}, {top, top}, {child, "github:1"}} {
		if _, _, err := run(t, "tracker", "parent", bad[0], bad[1]); err == nil {
			t.Fatalf("parent %v accepted", bad)
		}
	}
	check(top, "")
	check(child, top)
	if _, _, err := run(t, "tracker", "add", "Foreign", "--parent", "github:1"); err == nil || strings.Contains(strings.Join(titles(listJSON(t)), ","), "Foreign") {
		t.Fatalf("add under another backend: %v", err)
	}
	if out, _ := mustRun(t, "tracker", "parent", child, "--none"); !strings.Contains(out, "has no parent") {
		t.Fatalf("--none: %q", out)
	}
	check(child, "")
	if _, _, err := run(t, "tracker", "parent", child); err == nil {
		t.Fatal("parent without a ref or --none accepted")
	}
}

func listJSON(t *testing.T, extra ...string) []qrtx.Issue {
	t.Helper()
	out, _ := mustRun(t, append([]string{"tracker", "list", "--json"}, extra...)...)
	var list []qrtx.Issue
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	return list
}

func titles(list []qrtx.Issue) []string {
	var out []string
	for _, is := range list {
		out = append(out, is.Title)
	}
	sort.Strings(out)
	return out
}

func TestTrackerParentFile(t *testing.T) {
	noTerminal(t)
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	parentCommands(t)
}

func TestTrackerParentKaneo(t *testing.T) {
	fake := kaneoRepo(t, 30)
	parentCommands(t)
	// A subtask made in Kaneo is read by qrtx.
	a, b := fake.AddTask("to-do", "drawn parent", "").ID, fake.AddTask("to-do", "drawn child", "").ID
	fake.AddRelation(a, b, "subtask")
	if got := getJSON(t, "kaneo:"+b).Parent; got != a {
		t.Fatalf("drawn subtask: %q", got)
	}
}

// S1: GitHub, Jira and Planka refuse a parent and see no write.
func TestTrackerParentUnsupported(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-github", "qrtx-tracker-jira", "qrtx-tracker-planka")
	gh := ghfake.New("o/r")
	defer gh.Close()
	jr := jirafake.New("SHOP")
	defer jr.Close()
	pk := plankafake.New("tok")
	defer pk.Close()
	pk.AddList("active", "Backlog")
	pk.AddList("closed", "Done")
	host := func(raw string) string { u, _ := url.Parse(raw); return u.Host }
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	_ = os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: T_GH, scopes: [o/r]}\n  %s: {email_env: T_EMAIL, token_env: T_JIRA, scopes: [SHOP]}\n  %s: {token_env: T_GH, scopes: [%q]}\n", host(gh.URL), host(jr.URL), host(pk.URL), pk.BoardID)), 0o600)
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("T_GH", "tok")
	t.Setenv("T_EMAIL", "me@example.com")
	t.Setenv("T_JIRA", "tok")
	written := func(log []string, from int) (out []string) {
		for _, r := range log[from:] {
			if !strings.HasPrefix(r, "GET ") && !strings.Contains(r, "/search") {
				out = append(out, r)
			}
		}
		return out
	}
	for _, tc := range []struct {
		backend, config string
		log             func() []string
	}{
		{"github", fmt.Sprintf("{repo: o/r, api_url: %q}", gh.URL), func() []string { gh.Mu.Lock(); defer gh.Mu.Unlock(); return append([]string(nil), gh.Requests...) }},
		{"jira", fmt.Sprintf("{url: %q, project: SHOP}", jr.URL), func() []string { jr.Mu.Lock(); defer jr.Mu.Unlock(); return append([]string(nil), jr.Requests...) }},
		{"planka", fmt.Sprintf("{url: %q, board: %q}", pk.URL, pk.BoardID), func() []string { pk.Mu.Lock(); defer pk.Mu.Unlock(); return append([]string(nil), pk.Requests...) }},
	} {
		t.Run(tc.backend, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv(qrtx.EnvRepo, root)
			_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(fmt.Sprintf("tracker:\n  backend: %s\n  config: %s\n", tc.backend, tc.config)), 0o644)
			a, b := addIssue(t, "Rename"), addIssue(t, "Release")
			before := len(tc.log())
			for _, args := range [][]string{{"tracker", "parent", b, a}, {"tracker", "parent", b, "--none"}, {"tracker", "add", "Sub", "--parent", a}} {
				if _, _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "unsupported") {
					t.Fatalf("%v: %v", args, err)
				}
			}
			if w := written(tc.log(), before); len(w) != 0 {
				t.Fatalf("the backend saw writes: %v", w)
			}
		})
	}
}

// S8: a copy sets parents after creating the issues, and lists those it cannot.
func TestTrackerMigrateParents(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-kaneo", "qrtx-tracker-planka")
	for _, backend := range []string{"kaneo", "planka"} {
		t.Run(backend, func(t *testing.T) {
			root := newGitRepo(t, nil)
			t.Setenv(qrtx.EnvRepo, root)
			tempCreds(t)
			t.Setenv("T_COPY", "tok")
			top := addIssue(t, "top")
			closed := addIssue(t, "closed parent")
			// The child is created first, so its parent does not exist yet
			// when it is copied.
			child := addIssue(t, "child")
			orphan := addIssue(t, "orphan")
			mustRun(t, "tracker", "parent", child, top)
			mustRun(t, "tracker", "parent", orphan, closed)
			mustRun(t, "tracker", "close", closed)
			var args []string
			var kn *kaneofake.Server
			if backend == "kaneo" {
				kn = kaneofake.New("tok")
				defer kn.Close()
				args = []string{"--url", kn.URL, "--project", kn.ProjectID}
			} else {
				pk := plankafake.New("tok")
				defer pk.Close()
				pk.AddList("active", "Backlog")
				pk.AddList("closed", "Done")
				args = []string{"--url", pk.URL, "--board", pk.BoardID}
			}
			args = append([]string{"tracker", "setup", backend}, append(args, "--token-env", "T_COPY", "--migrate", "copy", "--yes")...)
			out, errOut := mustRun(t, args...)
			if !strings.Contains(out, "copied 3 issues") || !strings.Contains(out, "parent "+closed+" (parent not copied)") {
				t.Fatalf("%s%s", out, errOut)
			}
			ids := map[string]qrtx.Issue{}
			for _, is := range listJSON(t) {
				ids[is.Title] = is
			}
			if backend == "kaneo" {
				if ids["child"].Parent == "" || ids["child"].Parent != ids["top"].ID || strings.Count(out, "not set    ") != 1 {
					t.Fatalf("child parent %q top %q\n%s", ids["child"].Parent, ids["top"].ID, out)
				}
				kn.Mu.Lock()
				defer kn.Mu.Unlock()
				if len(kn.Relations) != 1 || kn.Relations[0].Type != "subtask" || kn.Relations[0].Source != ids["top"].ID {
					t.Fatalf("relations %+v", kn.Relations)
				}
				return
			}
			want := fmt.Sprintf("planka:%s parent planka:%s (refused:", ids["child"].ID, ids["top"].ID)
			if strings.Count(out, "not set    ") != 2 || !strings.Contains(out, want) {
				t.Fatalf("want %q in\n%s", want, out)
			}
		})
	}
}
