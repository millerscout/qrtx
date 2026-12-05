package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// kaneoRepo is a repository on a fake Kaneo whose plugin calls time out
// after timeout seconds.
func kaneoRepo(t *testing.T, timeout int) *kaneofake.Server {
	t.Helper()
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-kaneo")
	fake := kaneofake.New("kk")
	t.Cleanup(fake.Close)
	u, _ := url.Parse(fake.URL)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	_ = os.MkdirAll(filepath.Dir(creds), 0o755)
	_ = os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: T_KN, scopes: [%q]}\n", u.Host, fake.ProjectID)), 0o600)
	t.Setenv("T_KN", "kk")
	_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(fmt.Sprintf("tracker:\n  backend: kaneo\n  timeout: %d\n  config: {url: %q, project: %q}\n", timeout, fake.URL, fake.ProjectID)), 0o644)
	return fake
}

func TestTrackerRelink(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs in CI and nightly")
	}
	fake := kaneoRepo(t, 5)
	// 77 links held in qrtx fields: 76 that can move and one whose reverse
	// already exists. One owner is closed.
	var ids []string
	for i := 0; i < 78; i++ {
		status := "planned"
		if i == 3 {
			status = "done"
		}
		ids = append(ids, fake.AddTask(status, fmt.Sprint(i), "").ID)
	}
	fake.Mu.Lock()
	fake.Fields = append(fake.Fields, &kaneofake.Field{ID: "fq", ProjectID: fake.ProjectID, Name: "qrtx", Type: "text", Position: 1})
	for i := 0; i < 77; i++ {
		b, _ := json.Marshal(map[string]any{"v": 1, "links": []map[string]string{{"type": "blocks", "id": ids[i+1]}}})
		fake.Values = append(fake.Values, &kaneofake.Value{ID: fmt.Sprint("v", i), TaskID: ids[i], FieldID: "fq", Value: string(b)})
	}
	fake.Mu.Unlock()
	fake.AddRelation(ids[77], ids[76], "blocks")
	count := func() (relations int, inField int) {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		for _, v := range fake.Values {
			if strings.Contains(v.Value, `"blocks"`) {
				inField++
			}
		}
		return len(fake.Relations), inField
	}
	writesSeen := func() int {
		n := 0
		for _, r := range fake.RequestLog() {
			if !strings.HasPrefix(r, "GET ") {
				n++
			}
		}
		return n
	}
	out, _, err := run(t, "tracker", "relink", "--dry-run")
	if err != nil || !strings.Contains(out, "would relink 78 links") || writesSeen() != 0 {
		t.Fatalf("dry run: %v, %d writes\n%s", err, writesSeen(), out)
	}
	// One relation write fails, and one asks for a wait longer than the
	// plugin deadline.
	posts := 0
	fake.Mu.Lock()
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != "POST" || r.URL.Path != "/api/task-relation" {
			return false
		}
		switch posts++; posts {
		case 5:
			w.WriteHeader(500)
			return true
		case 10:
			w.Header().Set("Retry-After", "6")
			w.WriteHeader(429)
			return true
		}
		return false
	}
	fake.Mu.Unlock()
	out, errOut, err := run(t, "tracker", "relink")
	if err == nil || !strings.Contains(out, "1 skipped, 1 failed") || !strings.Contains(errOut, "failed kaneo:") {
		t.Fatalf("first run: %v\n%s\n%s", err, out, errOut)
	}
	if rel, left := count(); rel != 76 || left != 2 {
		t.Fatalf("after first run: %d relations, %d links in fields", rel, left)
	}
	out, errOut, err = run(t, "tracker", "relink")
	if err != nil || !strings.Contains(out, "1 skipped, 0 failed") {
		t.Fatalf("second run: %v\n%s\n%s", err, out, errOut)
	}
	// 76 moved plus the one drawn by hand; only the refused link stays.
	if rel, left := count(); rel != 77 || left != 1 {
		t.Fatalf("after second run: %d relations, %d links in fields", rel, left)
	}
	before := writesSeen()
	if out, _, err = run(t, "tracker", "relink"); err != nil {
		t.Fatalf("third run: %v\n%s", err, out)
	}
	if rel, _ := count(); rel != 77 || writesSeen() != before {
		t.Fatalf("third run wrote: %d relations", rel)
	}
}

func TestTrackerRelinkNeedsNativeLinks(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "tracker", "relink"); err == nil || !strings.Contains(err.Error(), "native_links") {
		t.Fatalf("file backend: %v", err)
	}
}

// A copy into Kaneo drops the link it refuses and finishes.
func TestTrackerKaneoMigrateRefusedLink(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-kaneo")
	kn := kaneofake.New("kk")
	defer kn.Close()
	root := newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, root)
	tempCreds(t)
	t.Setenv("KANEO_API_KEY", "kk")
	a, b := addIssue(t, "first"), addIssue(t, "second")
	for _, args := range [][]string{{"tracker", "link", a, "blocks", b}, {"tracker", "link", b, "blocks", a}} {
		if out, errOut, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, out, errOut)
		}
	}
	out, _, err := run(t, "tracker", "setup", "kaneo", "--url", kn.URL, "--project", kn.ProjectID, "--token-env", "KANEO_API_KEY", "--migrate", "copy", "--yes")
	if err != nil || !strings.Contains(out, "copied 2 issues") || strings.Count(out, "dropped    link") != 1 || !strings.Contains(out, "already blocks") {
		t.Fatalf("copy: %v\n%s", err, out)
	}
	kn.Mu.Lock()
	defer kn.Mu.Unlock()
	if len(kn.Relations) != 1 {
		t.Fatalf("%d relations", len(kn.Relations))
	}
}

// A blocking relation drawn in Kaneo stops tracker start.
func TestTrackerKaneoDrawnBlocker(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a, b := fake.AddTask("to-do", "blocked", "").ID, fake.AddTask("to-do", "blocker", "").ID
	fake.AddRelation(b, a, "blocks")
	_, _, err := run(t, "tracker", "start", "kaneo:"+a, "blocked-work")
	if err == nil || !strings.Contains(err.Error(), "blocked by kaneo:"+b) {
		t.Fatalf("start: %v", err)
	}
	if out, errOut, err := run(t, "tracker", "start", "kaneo:"+a, "blocked-work", "--force"); err != nil {
		t.Fatalf("forced: %v\n%s%s", err, out, errOut)
	}
}
