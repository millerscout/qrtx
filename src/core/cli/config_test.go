package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func configProject(t *testing.T, content string) (string, func() string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv("QRTX_PROJECTS_FILE", filepath.Join(t.TempDir(), "projects.json"))
	path := filepath.Join(root, qrtx.RepoConfigFile)
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, func() string {
		raw, _ := os.ReadFile(path)
		return string(raw)
	}
}

// answers makes init see a terminal that types input.
func answers(t *testing.T, input string) {
	t.Helper()
	prevTerm, prevIn, prevNull := isTerminal, promptIn, stdinIsNull
	isTerminal = func() bool { return true }
	stdinIsNull = func() bool { return false }
	promptIn, promptReader = strings.NewReader(input), nil
	t.Cleanup(func() { isTerminal, promptIn, stdinIsNull, promptReader = prevTerm, prevIn, prevNull, nil })
}

func TestConfigPRAccountToken(t *testing.T) {
	// Built from two parts so that no secret scanner reads it as a token.
	bad := "gh" + "p_" + "zzzzzzzz"
	_, file := configProject(t, "pr_account: "+bad+"\n")
	quiet := func(args ...string) {
		t.Helper()
		out, errOut, err := run(t, args...)
		if all := fmt.Sprint(out, errOut, err); strings.Contains(all, bad) {
			t.Errorf("%v shows the value: %s", args, all)
		}
	}
	quiet("config", "list")
	quiet("config", "list", "--json")
	quiet("config", "get", "pr_account")
	quiet("config", "set", "pr_account", bad)
	quiet("init", "--no-skills", "--set", "pr_account="+bad)
	quiet("init", "--no-skills", "--set", bad)
	if got := file(); got != "pr_account: "+bad+"\n" {
		t.Errorf("file changed: %q", got)
	}
}

func TestConfigCommands(t *testing.T) {
	_, file := configProject(t, "pr_mode: phase\n")
	out, _ := mustRun(t, "config")
	for _, o := range qrtx.ConfigOptions {
		if !strings.Contains(out, o.Key) {
			t.Fatalf("list lacks %s:\n%s", o.Key, out)
		}
	}
	if !strings.Contains(out, "(default)") || !strings.Contains(out, "(.sdd.yaml; default change)") {
		t.Fatalf("no source:\n%s", out)
	}
	out, _ = mustRun(t, "config", "list", "--json")
	var items []map[string]any
	if err := json.Unmarshal([]byte(out), &items); err != nil || len(items) != len(qrtx.ConfigOptions) || len(items[0]) != 5 {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if out, _ = mustRun(t, "config", "get", "pr_mode"); out != "phase\n" {
		t.Fatalf("get: %q", out)
	}
	mustRun(t, "config", "set", "session_rotate_at", "off")
	mustRun(t, "config", "unset", "pr_mode")
	if got := file(); got != "session_rotate_at: off\n" {
		t.Fatalf("file: %q", got)
	}
	if out, _ = mustRun(t, "config", "unset", "pr_mode"); !strings.Contains(out, "is not set") {
		t.Fatalf("unset twice: %q", out)
	}
	for _, bad := range [][]string{{"set", "pr_mode", "x"}, {"get", "nope"}, {"set", "pr_mode"}, {"frob"}, {"set", "tracker.backend", "file"}} {
		if _, _, err := run(t, append([]string{"config"}, bad...)...); err == nil {
			t.Fatalf("%v was accepted", bad)
		}
	}
	if got := file(); got != "session_rotate_at: off\n" {
		t.Fatalf("a refused command wrote: %q", got)
	}
}

// cleanup-ignore-setting S1, S2, S5.
func TestConfigCommandsCleanupIgnore(t *testing.T) {
	_, file := configProject(t, "pr_mode: phase\n")
	mustRun(t, "config", "set", "cleanup_ignore", "target/,dist/")
	if got := file(); got != "pr_mode: phase\ncleanup_ignore: [target/, dist/]\n" {
		t.Fatalf("set: %q", got)
	}
	if out, _ := mustRun(t, "config", "get", "cleanup_ignore"); out != "target/,dist/\n" {
		t.Fatalf("get: %q", out)
	}
	if out, _ := mustRun(t, "config"); !strings.Contains(out, "target/,dist/") {
		t.Fatalf("list:\n%s", out)
	}
	mustRun(t, "config", "set", "cleanup_ignore", "build/")
	if got := file(); got != "pr_mode: phase\ncleanup_ignore: [build/]\n" {
		t.Fatalf("replace: %q", got)
	}
	mustRun(t, "config", "unset", "cleanup_ignore")
	if got := file(); got != "pr_mode: phase\n" {
		t.Fatalf("unset: %q", got)
	}

	configProject(t, "cleanup_ignore: [target/, ./x]\n")
	out, errOut := mustRun(t, "config", "get", "cleanup_ignore")
	if out != "target/\n" || !strings.Contains(errOut, "some cleanup_ignore entries in .sdd.yaml are ignored") || strings.Contains(errOut, "applies") {
		t.Fatalf("partly ignored get: %q %q", out, errOut)
	}
	out, _ = mustRun(t, "config")
	if !strings.Contains(out, "some entries are ignored") || strings.Contains(out, "default applies") {
		t.Fatalf("partly ignored list:\n%s", out)
	}
}

// cleanup-ignore-setting S8: line questions never ask about cleanup_ignore.
func TestInitAsksUnsetConfigOptionsNotCleanupIgnore(t *testing.T) {
	_, file := configProject(t, "")
	answers(t, strings.Repeat("\n", 40))
	out, _ := mustRun(t, "init", "--no-skills")
	if strings.Contains(out, "cleanup deletes") || strings.Contains(file(), "cleanup_ignore") || !strings.Contains(out, "GitHub account") {
		t.Fatalf("%q\n%s", file(), out)
	}
}

// cleanup-ignore-setting S8: nor does the wizard.
func TestWizardInitNotCleanupIgnore(t *testing.T) {
	_, file := configProject(t, "")
	wizardKeys(t, enters(17))
	out, _ := mustRun(t, "init", "--no-skills")
	if strings.Contains(out, "cleanup_ignore:") || strings.Contains(file(), "cleanup_ignore") || !strings.Contains(out, "pr_account:") {
		t.Fatalf("%q\n%s", file(), out)
	}
}

func TestInitAsksUnsetConfigOptions(t *testing.T) {
	_, file := configProject(t, "")
	// pr_mode, pr_sync (Enter), diff_check wrong twice, edit_guard (Enter),
	// handoff_in_app, then the input ends.
	answers(t, "phase\n\nnope\nnah\n\ntrue\n")
	out, _ := mustRun(t, "init", "--no-skills")
	want := "pr_mode: phase\npr_sync: off\nhandoff_in_app: true\n"
	if got := file(); got != want {
		t.Fatalf("file %q\n%s", got, out)
	}
	if !strings.Contains(out, "diff_check left unset") || !strings.Contains(out, "no answer") {
		t.Fatalf("output:\n%s", out)
	}
	answers(t, "")
	out, _ = mustRun(t, "init", "--no-skills")
	if strings.Contains(out, "Pull requests for a change") || !strings.Contains(out, "finish-apply") || file() != want {
		t.Fatalf("second run:\n%s", out)
	}
}

func TestInitConfigWithoutTerminal(t *testing.T) {
	_, file := configProject(t, "")
	answers(t, "phase\n")
	stdinIsNull = func() bool { return true }
	out, _ := mustRun(t, "init", "--no-skills")
	if file() != "" || !strings.Contains(out, "see: qrtx config") || strings.Contains(out, "Pull requests") {
		t.Fatalf("asked without a terminal: %q\n%s", file(), out)
	}
	_, file = configProject(t, "{project: x}\n")
	out, _ = mustRun(t, "init", "--no-skills", "--no-constitution")
	if file() != "{project: x}\n" || !strings.Contains(out, "options were not asked") {
		t.Fatalf("uneditable: %q\n%s", file(), out)
	}
}

func TestInitConfigSetFlags(t *testing.T) {
	root, file := configProject(t, "pr_mode: change\n")
	noTerminal(t)
	mustRun(t, "init", "--no-skills", "--set", "pr_mode=phase", "--set=handoff_in_app=true", "--tracker", "file")
	got := file()
	if !strings.Contains(got, "pr_mode: phase\n") || !strings.HasSuffix(got, "handoff_in_app: true\n") || strings.Contains(got, "change") {
		t.Fatalf("file: %q", got)
	}
	for _, bad := range []string{"pr_mode=x", "pr_mode", "nope=1"} {
		root, file = configProject(t, "")
		if _, _, err := run(t, "init", "--set", "pr_sync=merge", "--set", bad); err == nil {
			t.Fatalf("%s was accepted", bad)
		}
		if entries, _ := os.ReadDir(root); len(entries) != 0 || file() != "" {
			t.Fatalf("%s: wrote %v", bad, entries)
		}
	}
}

func TestSkillsRefreshAsksOnlyItsConfigOptions(t *testing.T) {
	root, _ := configProject(t, "")
	noTerminal(t)
	mustRun(t, "init", "--no-constitution")
	out, _ := mustRun(t, "skills", "refresh", "--no-prompt")
	if !strings.Contains(out, "pr_mode") || !strings.Contains(out, "pr_sync") || strings.Contains(out, "diff_check") {
		t.Fatalf("%s:\n%s", root, out)
	}
}
