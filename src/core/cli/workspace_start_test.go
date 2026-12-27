package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// startProject is a git project with change demo planned and uncommitted, and a
// fake Orca CLI first on PATH and as the bundle CLI, so no test reaches the
// real app. calls reads what the fake was asked.
func startProject(t *testing.T) (root string, calls func() string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Orca CLI is a shell script")
	}
	root = handoffProject(t, false)
	bin := t.TempDir()
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	log := filepath.Join(bin, "calls")
	fake := filepath.Join(bin, name)
	script := "#!/bin/sh\necho \"$@\" >> '" + log + "'\necho '{\"ok\":false,\"error\":\"fake\"}'\nexit 1\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	prev := qrtx.OrcaBundleCLI
	qrtx.OrcaBundleCLI = fake
	t.Cleanup(func() { qrtx.OrcaBundleCLI = prev })
	// An uncommitted edit makes this checkout the one that holds the change.
	write(t, filepath.Join(root, "sdd", "changes", "demo", "notes.md"), "x\n")
	return root, func() string {
		b, _ := os.ReadFile(log)
		return string(b)
	}
}

// S15: a dry run prints what it would do and calls nothing.
func TestWorkspaceStartDryRun(t *testing.T) {
	root, calls := startProject(t)
	out, _ := mustRun(t, "workspace", "start", "demo", "--dry-run")
	for _, want := range []string{"checkout: " + root, "/sdd-apply demo", "agent launch", "path:" + root} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := calls(); got != "" {
		t.Fatalf("Orca was called: %s", got)
	}
}

// S15: with no checkout holding the change, a dry run names the workspace.
func TestWorkspaceStartDryRunCreate(t *testing.T) {
	root, calls := startProject(t)
	// The project is committed on b; a new workspace is cut from main.
	gitIn(t, root, "branch", "main")
	gitIn(t, root, "rm", "-q", "-r", "--cached", "sdd")
	gitIn(t, root, "commit", "-q", "-m", "without the plan")
	gitIn(t, root, "branch", "-f", "main")
	if err := os.RemoveAll(filepath.Join(root, "sdd", "changes", "demo")); err != nil {
		t.Fatal(err)
	}
	out, _ := mustRun(t, "workspace", "start", "demo", "--dry-run")
	for _, want := range []string{"new Orca workspace on branch demo", "worktree create", "--setup run"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := calls(); got != "" {
		t.Fatalf("Orca was called: %s", got)
	}
}

// S16: handoff and the prompt hook run no Orca command.
func TestWorkspaceStartNotFromHandoffOrHook(t *testing.T) {
	root, calls := startProject(t)
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
	write(t, filepath.Join(root, qrtx.RepoConfigFile), "handoff_in_app: true\n")
	mustRun(t, "change", "handoff", "--change", "demo")
	inboxHook(t, root, "sess-1", "")
	if got := calls(); got != "" {
		t.Fatalf("Orca was called: %s", got)
	}
}

// S17: a missing or invalid slug, or a project below the repository root, is
// refused before any Orca command.
func TestWorkspaceStartRefused(t *testing.T) {
	root, calls := startProject(t)
	for want, args := range map[string][]string{
		"pass the change slug": {"workspace", "start"},
		"invalid change slug":  {"workspace", "start", "Not_A_Slug"},
		"misplaced argument":   {"workspace", "start", "demo", "--launch"},
		"--request needs":      {"workspace", "start", "demo", "--request", "--dry-run"},
	} {
		if _, _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(qrtx.EnvRepo, sub)
	if _, _, err := run(t, "workspace", "start", "demo"); err == nil || !strings.Contains(err.Error(), "not the repository root") {
		t.Errorf("subfolder: %v", err)
	}
	if got := calls(); got != "" {
		t.Fatalf("Orca was called: %s", got)
	}
}
