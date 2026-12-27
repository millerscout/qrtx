package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// cleanupProject is a repository whose change demo, built on branch demo in the
// worktree wt, is squash-merged into its bare origin. It links no card.
func cleanupProject(t *testing.T) (root, wt string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv("QRTX_SESSION", "sess-1")
	gitInit(t, root)
	gitIn(t, root, "checkout", "-q", "-b", "main")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "init")
	// Resolved, as git prints a worktree's path (/private/var on macOS).
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(tmp, "origin.git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", bare)
	gitIn(t, root, "remote", "add", "origin", bare)
	gitIn(t, root, "push", "-q", "-u", "origin", "main")

	wt = filepath.Join(filepath.Dir(bare), "wt")
	gitIn(t, root, "worktree", "add", "-q", "-b", "demo", wt)
	archived := filepath.Join(wt, "sdd", "changes", "archive", "2026-01-02-demo")
	if err := os.MkdirAll(archived, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archived, "change.sdd.md"), []byte("```change\nname: demo\nstatus: complete\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, wt, "add", "-A")
	gitIn(t, wt, "commit", "-q", "-m", "archive")
	gitIn(t, root, "merge", "-q", "--squash", "demo")
	gitIn(t, root, "commit", "-q", "-m", "squash")
	gitIn(t, root, "push", "-q")
	noOrca(t)
	return root, wt
}

// noOrca puts an orca that only fails first on PATH, so no cleanup test reaches
// a real Orca app.
func noOrca(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	body := "#!/bin/sh\nexit 1\n"
	if runtime.GOOS == "windows" {
		name, body = "orca.bat", "@exit /b 1\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestChangeCleanupCLI(t *testing.T) {
	root, wt := cleanupProject(t)
	for _, args := range [][]string{{}, {"demo", "--force"}, {"demo", "--branch"}, {"demo", "other"}} {
		if _, _, err := run(t, append([]string{"change", "cleanup"}, args...)...); err == nil {
			t.Errorf("%v passed", args)
		}
	}

	if err := os.WriteFile(filepath.Join(wt, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "change", "cleanup", "demo")
	if err == nil || !strings.Contains(out, "refused: ") || !strings.Contains(out, "new.txt") {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.Remove(filepath.Join(wt, "new.txt")); err != nil {
		t.Fatal(err)
	}

	out, _, err = run(t, "change", "cleanup", "demo")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"card: none linked", "claims: already done", "worktree: removed", "branch: deleted demo"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) || gitIn(t, root, "branch", "--list", "demo") != "" {
		t.Error("the worktree or the branch is left")
	}

	help, _, err := run(t, "change", "--help")
	if err != nil || !strings.Contains(help, "cleanup <slug> [--branch <name>] [--dry-run]") {
		t.Errorf("help: %v\n%s", err, help)
	}
}

func TestChangeCleanupDryRun(t *testing.T) {
	root, wt := cleanupProject(t)
	sha := gitIn(t, root, "rev-parse", "demo")
	out, _, err := run(t, "change", "cleanup", "demo", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"is merged by", "would land the card of demo", "would release the claims of demo", "would remove the worktree " + wt, "would delete the branch demo at " + sha} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if _, err := os.Stat(wt); err != nil || gitIn(t, root, "rev-parse", "demo") != sha {
		t.Error("the dry run changed something")
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "sdd", "state.json")); err == nil {
		t.Error("the dry run wrote sync state")
	}
}
