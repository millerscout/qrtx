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
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
	plankafake "github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

// The everyday commands move tasks in a Kaneo project: add lands in planned,
// start in In Progress with the change ref in the qrtx field, close in Done,
// and close --canceled in archived.
func TestTrackerKaneoLifecycle(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-kaneo")
	fake := kaneofake.New("kk")
	defer fake.Close()
	u, _ := url.Parse(fake.URL)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	_ = os.MkdirAll(filepath.Dir(creds), 0o755)
	_ = os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: T_KN, scopes: [%q]}\n", u.Host, fake.ProjectID)), 0o600)
	t.Setenv("T_KN", "kk")
	_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(fmt.Sprintf("tracker:\n  backend: kaneo\n  config: {url: %q, project: %q}\n", fake.URL, fake.ProjectID)), 0o644)
	statusOf := func(ref string) string {
		t.Helper()
		task := fake.Task(ref[strings.LastIndex(ref, ":")+1:])
		if task == nil {
			t.Fatalf("no task for %s", ref)
		}
		return task.Status
	}
	a := addIssue(t, "Dark mode")
	if !strings.HasPrefix(a, "kaneo:") || statusOf(a) != "planned" {
		t.Fatalf("add: %s in %s", a, statusOf(a))
	}
	if out, errOut, err := run(t, "tracker", "start", a, "dark-mode"); err != nil || statusOf(a) != "in-progress" {
		t.Fatalf("start: %v in %s\n%s%s", err, statusOf(a), out, errOut)
	}
	fake.Mu.Lock()
	var values []string
	for _, v := range fake.Values {
		values = append(values, v.Value)
	}
	fake.Mu.Unlock()
	if !strings.Contains(strings.Join(values, "\n"), "dark-mode") {
		t.Fatalf("change ref missing from the qrtx field: %v", values)
	}
	if out, errOut, err := run(t, "tracker", "close", a); err != nil || statusOf(a) != "done" {
		t.Fatalf("close: %v in %s\n%s%s", err, statusOf(a), out, errOut)
	}
	b := addIssue(t, "Drop IE")
	if out, errOut, err := run(t, "tracker", "close", b, "--canceled"); err != nil || statusOf(b) != "archived" {
		t.Fatalf("close --canceled: %v in %s\n%s%s", err, statusOf(b), out, errOut)
	}
	if out, errOut, err := run(t, "tracker", "priority", a, "0"); err != nil {
		t.Fatalf("priority 0: %v\n%s%s", err, out, errOut)
	}
	out, _, err := run(t, "tracker", "list", "--all")
	if err != nil || !strings.Contains(out, "Dark mode") || !strings.Contains(out, "Drop IE") {
		t.Fatalf("list --all: %v\n%s", err, out)
	}
}

// Switching a Planka repo to Kaneo copies every issue in one run, waiting out
// Kaneo's rate limit, and old refs resolve to the new tasks.
func TestTrackerKaneoMigrateFromPlanka(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs in CI and nightly")
	}
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-planka", "qrtx-tracker-kaneo")
	pk := plankafake.New("pk")
	defer pk.Close()
	pk.AddList("active", "Backlog")
	pk.AddList("active", "To do")
	pk.AddList("active", "Doing")
	pk.AddList("closed", "Done")
	kn := kaneofake.New("kk")
	defer kn.Close()
	root := newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, root)
	tempCreds(t)
	t.Setenv("PLANKA_API_KEY", "pk")
	t.Setenv("KANEO_API_KEY", "kk")
	if out, _, err := run(t, "tracker", "setup", "planka", "--url", pk.URL, "--board", pk.BoardID, "--token-env", "PLANKA_API_KEY", "--yes"); err != nil {
		t.Fatalf("planka setup: %v\n%s", err, out)
	}
	var refs []string
	for i := 0; i < 30; i++ {
		refs = append(refs, addIssue(t, fmt.Sprintf("issue %02d", i)))
	}
	for _, args := range [][]string{
		{"tracker", "start", refs[1], "one"},
		{"tracker", "close", refs[2]},
		{"tracker", "close", refs[3], "--canceled"},
		{"tracker", "priority", refs[4], "2"},
		{"tracker", "link", refs[5], "blocks", refs[6]},
	} {
		if out, errOut, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, out, errOut)
		}
	}
	id := func(ref string) string { return ref[strings.LastIndex(ref, ":")+1:] }
	card := pk.Card(id(refs[0]))
	pk.Mu.Lock()
	label := &plankafake.Label{ID: "99", BoardID: pk.BoardID, Position: 1, Name: "bug"}
	pk.Labels = append(pk.Labels, label)
	pk.CardLabels = append(pk.CardLabels, &plankafake.CardLabel{ID: "100", CardID: card.ID, LabelID: label.ID})
	pk.Mu.Unlock()
	// One wait is longer than the default 30 s timeout allows.
	kn.Mu.Lock()
	kn.RateEvery, kn.RetryAfter, kn.FirstRetryAfter = 20, 1, 28
	kn.Mu.Unlock()
	out, _, err := run(t, "tracker", "setup", "kaneo", "--url", kn.URL, "--project", kn.ProjectID, "--token-env", "KANEO_API_KEY", "--migrate", "copy", "--migrate-scope", "all", "--yes")
	if err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	cfgRaw, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfgRaw), "backend: kaneo") || !strings.Contains(string(cfgRaw), "timeout: 90") {
		t.Fatalf(".sdd.yaml:\n%s", cfgRaw)
	}
	kn.Mu.Lock()
	kn.RateEvery = 0
	statuses := map[string]string{}
	var labels []string
	for _, task := range kn.Tasks {
		statuses[task.Title] = task.Status + " " + task.Priority
	}
	for _, l := range kn.Labels {
		if l.TaskID != "" {
			labels = append(labels, l.Name)
		}
	}
	count := len(kn.Tasks)
	kn.Mu.Unlock()
	sort.Strings(labels)
	if count != 30 || strings.Join(labels, ",") != "bug" {
		t.Fatalf("%d tasks, labels %v", count, labels)
	}
	for title, want := range map[string]string{
		"issue 00": "planned no-priority", "issue 01": "in-progress no-priority", "issue 02": "done no-priority",
		"issue 03": "archived no-priority", "issue 04": "planned high",
	} {
		if statuses[title] != want {
			t.Errorf("%s: %q want %q", title, statuses[title], want)
		}
	}
	get := func(ref string) string {
		t.Helper()
		out, errOut, err := run(t, "tracker", "get", ref, "--json")
		if err != nil {
			t.Fatalf("get %s: %v\n%s", ref, err, errOut)
		}
		return out
	}
	var moved, target qrtx.Issue
	if err := json.Unmarshal([]byte(get(refs[5])), &moved); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(get(refs[6])), &target); err != nil {
		t.Fatal(err)
	}
	if moved.Title != "issue 05" || target.Title != "issue 06" || len(moved.Links) != 1 || moved.Links[0].Type != "blocks" || !strings.HasSuffix(moved.Links[0].ID, target.ID) {
		t.Fatalf("old refs:\n%+v\n%+v", moved, target)
	}
}
