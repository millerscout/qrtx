package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	qrtx "github.com/millerscout/qrtx/src/core"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// wizardRig is globalRig with a rule for another owner before the matching one
// (workspace ws2, holding Billing and Reports) and the host bound for proj0.
func wizardRig(t *testing.T, name string) (fake *kaneofake.Server, root, creds, rules string) {
	t.Helper()
	fake, root, creds, rules = globalRig(t, name)
	body := fmt.Sprintf(`rules:
  - match: github.com/zed/*
    backend: kaneo
    config: {url: %q, workspace: ws1}
  - match: github.com/acme/*
    backend: kaneo
    config: {url: %q, workspace: ws2}
`, fake.URL, fake.URL)
	if err := os.WriteFile(rules, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimPrefix(fake.URL, "http://")
	bound := fmt.Sprintf("hosts:\n  %q:\n    token_env: KANEO_API_KEY\n    owner: me\n    scopes: [proj0]\n", host)
	if err := os.MkdirAll(filepath.Dir(creds), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(creds, []byte(bound), 0o600); err != nil {
		t.Fatal(err)
	}
	return fake, root, creds, rules
}

func noSdd(t *testing.T, root string) {
	t.Helper()
	if got := readIf(t, filepath.Join(root, qrtx.RepoConfigFile)); got != "" {
		t.Fatalf("%s written:\n%s", qrtx.RepoConfigFile, got)
	}
}

// rowsShown fails unless each text is in out, in that order.
func rowsShown(t *testing.T, out string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(out[at:], w)
		if i < 0 {
			t.Fatalf("output missing %q (in order):\n%s", w, out)
		}
		at += i + len(w)
	}
}

// S21, S23, S24, S27: the matching rule's row is first and highlighted, its
// workspace's projects are listed, and a confirmed pick is kept in the place
// file with no block, adding the workspace to the binding as it is.
func TestWizardGlobalPick(t *testing.T) {
	fake, root, creds, _ := wizardRig(t, "widget")
	fake.ProjectID = "proj2"
	wizardKeys(t, kEnter+ // the matching rule
		"bill"+kEnter+
		kEnter+ // Write
		kDown+kEnter) // Yes, the binding
	out, _ := mustRun(t, "tracker", "setup")
	rowsShown(t, out, "(github.com/acme/*)", "Billing", "About to write", `project "Billing"`, "is not changed", "token_env: KANEO_API_KEY")
	noSdd(t, root)
	p, ok, err := qrtx.StoredTrackerPlace(root)
	if err != nil || !ok || p.ID != "proj2" || p.Parent != "ws2" || p.Name != "Billing" {
		t.Fatalf("stored %+v %v %v\n%s", p, ok, err, out)
	}
	got := readIf(t, creds)
	if !strings.Contains(got, "owner: me") || hostScopes(t, creds, fake) != "proj0,ws2" {
		t.Fatalf("binding:\n%s", got)
	}
	// The stored project is highlighted on the next run, and keeping it asks
	// for no binding.
	wizardKeys(t, kEnter+kEnter+kEnter)
	out, _ = mustRun(t, "tracker", "setup")
	if !strings.Contains(out, "unchanged") {
		t.Fatalf("rerun:\n%s", out)
	}
}

// S27: declining the binding stops before any write, skills included.
func TestWizardGlobalDecline(t *testing.T) {
	_, root, creds, _ := wizardRig(t, "widget")
	before := readIf(t, creds)
	wizardKeys(t, kEnter+"bill"+kEnter+
		enters(11)+ // the options; tracker.mirror is not asked
		kEnter+ // Write
		kEnter) // No
	out, _, err := run(t, "init")
	if err == nil || !strings.Contains(err.Error(), "declined") {
		t.Fatalf("err %v\n%s", err, out)
	}
	if strings.Contains(out, "tracker.mirror") {
		t.Fatalf("mirror asked:\n%s", out)
	}
	noSdd(t, root)
	if _, ok, _ := qrtx.StoredTrackerPlace(root); ok || readIf(t, creds) != before {
		t.Fatal("something was written")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude")); err == nil {
		t.Fatal("skills were installed")
	}
}

// S24: init keeps a matching pick without a tracker block, and a project
// another repository holds is refused.
func TestWizardGlobalInitAndHeld(t *testing.T) {
	fake, root, _, _ := wizardRig(t, "widget")
	fake.ProjectID = "proj2"
	wizardKeys(t, kEnter+"bill"+kEnter+enters(11)+kEnter+kDown+kEnter)
	out, _ := mustRun(t, "init", "--no-skills", "--no-constitution")
	if cfg := readIf(t, filepath.Join(root, qrtx.RepoConfigFile)); strings.Contains(cfg, "tracker:") {
		t.Fatalf("block written:\n%s\n%s", cfg, out)
	}
	if p, ok, _ := qrtx.StoredTrackerPlace(root); !ok || p.ID != "proj2" {
		t.Fatalf("stored %+v %v\n%s", p, ok, out)
	}

	other := t.TempDir()
	t.Setenv(qrtx.EnvRepo, other)
	setOrigin(t, other, "https://github.com/acme/second.git")
	wizardKeys(t, kEnter+"bill"+kEnter+kEnter+kDown+kEnter)
	if _, _, err := run(t, "tracker", "setup"); err == nil || !strings.Contains(err.Error(), "already used by github.com/acme/widget") {
		t.Fatalf("held: %v", err)
	}
	if _, ok, _ := qrtx.StoredTrackerPlace(other); ok {
		t.Fatal("stored")
	}
}

// S26: a new project is named, refused when the list has the name, and made
// only after the writes are confirmed.
func TestWizardGlobalCreate(t *testing.T) {
	fake, root, _, _ := wizardRig(t, "widget")
	created := func() int {
		n := 0
		for _, r := range fake.RequestLog() {
			if r == "POST /api/project" {
				n++
			}
		}
		return n
	}
	// Cancel at the summary creates nothing.
	wizardKeys(t, kEnter+"create"+kEnter+kEnter+kDown+kDown+kEnter)
	if _, _, err := run(t, "tracker", "setup"); !errors.Is(err, errCancelled) {
		t.Fatalf("cancel: %v", err)
	}
	if created() != 0 {
		t.Fatal("created before the confirmation")
	}
	backspaces := strings.Repeat(kBack, len("widget"))
	wizardKeys(t, kEnter+"create"+kEnter+
		"Billing"+kEnter+ // refused: the list has it
		strings.Repeat(kBack, len("Billing"))+backspaces+"gadget"+kEnter+
		kEnter+kDown+kEnter)
	out, _, _ := run(t, "tracker", "setup")
	if !strings.Contains(out, `already has a project "Billing"`) || created() != 1 {
		t.Fatalf("created %d:\n%s", created(), out)
	}
	p, ok, err := qrtx.StoredTrackerPlace(root)
	if err != nil || !ok || p.Name != "gadget" {
		t.Fatalf("stored %+v %v %v\n%s", p, ok, err, out)
	}
	noSdd(t, root)
}

// S23: an id typed by hand that the workspace does not list is refused, and
// nothing is stored.
func TestWizardGlobalTypedIDRefused(t *testing.T) {
	_, root, _, _ := wizardRig(t, "widget")
	wizardKeys(t, kEnter+"zzz"+kDown+kEnter+"nope"+kEnter)
	out, _, _ := run(t, "tracker", "setup")
	if !strings.Contains(out, `"nope" is not a project of workspace`) {
		t.Fatalf("not refused:\n%s", out)
	}
	if _, ok, _ := qrtx.StoredTrackerPlace(root); ok {
		t.Fatal("stored")
	}
	noSdd(t, root)
}

// S25: a rule that does not match is written to .sdd.yaml with the project.
func TestWizardGlobalOtherRule(t *testing.T) {
	fake, root, creds, _ := wizardRig(t, "widget")
	fake.ProjectID = "proj1"
	wizardKeys(t, kDown+kEnter+ // the zed rule
		kEnter+ // its first project
		kEnter+ // Write
		kDown+kEnter)
	out, _ := mustRun(t, "tracker", "setup")
	cfg := readIf(t, filepath.Join(root, qrtx.RepoConfigFile))
	for _, want := range []string{"backend: kaneo", "project: proj1", "workspace: ws1", "url: " + fake.URL, "timeout: 90"} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("%q missing:\n%s\n%s", want, cfg, out)
		}
	}
	if s := hostScopes(t, creds, fake); s != "proj0,ws1" {
		t.Fatalf("scopes %q", s)
	}
	if _, ok, _ := qrtx.StoredTrackerPlace(root); ok {
		t.Fatal("kept in the place file")
	}
}

// S22, S28: the file row of a matching repository writes the block; without a
// rule file the list is as before.
func TestWizardGlobalFileRow(t *testing.T) {
	_, root, _, rules := wizardRig(t, "widget")
	// Both rule rows, then the backends, file first.
	wizardKeys(t, kDown+kDown+kEnter)
	out, _ := mustRun(t, "tracker", "setup")
	if cfg := readIf(t, filepath.Join(root, qrtx.RepoConfigFile)); !strings.Contains(cfg, "backend: file") {
		t.Fatalf("%q\n%s", cfg, out)
	}
	if strings.Contains(out, "keep the file backend") {
		t.Fatalf("keep row offered:\n%s", out)
	}
	if err := os.Remove(rules); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, qrtx.RepoConfigFile)); err != nil {
		t.Fatal(err)
	}
	wizardKeys(t, kCtrlC)
	out, _, err := run(t, "tracker", "setup")
	if !errors.Is(err, errCancelled) || strings.Contains(out, "github.com/") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// S29: --global asks what its flags leave out, listing empty workspaces too,
// and names the flags without a capable terminal.
func TestWizardGlobalSetup(t *testing.T) {
	fake, root, creds, rules := globalRig(t, "widget")
	fake.AddWorkspace("ws9", "Empty")
	noTerminal(t)
	if _, _, err := run(t, "tracker", "setup", "kaneo", "--global"); err == nil || !strings.Contains(err.Error(), "--match, --url, --workspace") {
		t.Fatalf("no terminal: %v", err)
	}
	wizardKeys(t, kEnter+ // the origin's pattern
		fake.URL+kEnter+
		"KANEO_API_KEY"+kEnter+ // the host is unbound
		"empty"+kEnter+
		kDown+kEnter) // Yes
	out, _ := mustRun(t, "tracker", "setup", "kaneo", "--global")
	got := readIf(t, rules)
	for _, want := range []string{"match: github.com/acme/*", "workspace: ws9", "url: " + fake.URL} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing:\n%s\n%s", want, got, out)
		}
	}
	if s := hostScopes(t, creds, fake); s != "ws9" {
		t.Fatalf("scopes %q", s)
	}
	noSdd(t, root)
}
