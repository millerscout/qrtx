package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// fakeAutomationsOrca is an Orca CLI that remembers the names it was asked to
// create and lists them back.
const fakeAutomationsOrca = `#!/bin/sh
dir="$(dirname "$0")"
echo "$@" >> "$dir/calls"
case "$1 $2" in
"automations create")
  while [ $# -gt 0 ]; do [ "$1" = --name ] && echo "$2" >> "$dir/names"; shift; done
  echo '{"ok":true,"result":{}}';;
"automations list")
  [ -f "$dir/list.fail" ] && { echo '{"ok":false}'; exit 1; }
  printf '{"ok":true,"result":{"automations":['
  sep=""
  if [ -f "$dir/names" ]; then while IFS= read -r n; do printf '%s{"name":"%s"}' "$sep" "$n"; sep=","; done < "$dir/names"; fi
  echo ']}}';;
*) echo '{"ok":true,"result":{}}';;
esac
`

// automationsProject is a git project with the stateful fake Orca first on
// PATH. calls reads what the fake was asked; dir is where the fake lives.
func automationsProject(t *testing.T) (root, dir string, calls func() string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Orca CLI is a shell script")
	}
	root = handoffProject(t, false)
	dir = t.TempDir()
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	fake := filepath.Join(dir, name)
	if err := os.WriteFile(fake, []byte(fakeAutomationsOrca), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	prev := qrtx.OrcaBundleCLI
	qrtx.OrcaBundleCLI = fake
	t.Cleanup(func() { qrtx.OrcaBundleCLI = prev })
	return root, dir, func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return string(b)
	}
}

func asTerminal(t *testing.T, input string) {
	t.Helper()
	prevTerm, prevNull, prevIn := isTerminal, stdinIsNull, promptIn
	isTerminal = func() bool { return true }
	stdinIsNull = func() bool { return false }
	promptIn, promptReader = strings.NewReader(input), nil
	t.Cleanup(func() { isTerminal, stdinIsNull, promptIn, promptReader = prevTerm, prevNull, prevIn, nil })
}

// orca-automations S1, S2, S12: the print form.
func TestWorkspaceAutomationsPrint(t *testing.T) {
	root, _, calls := automationsProject(t)
	out, _ := mustRun(t, "workspace", "automations")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines:\n%s", out)
	}
	for _, want := range []string{"automations create", "qrtx update", "--trigger weekly", "--workspace path:" + root, "--provider claude"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("first line lacks %q:\n%s", want, lines[0])
		}
	}
	if got := calls(); got != "" {
		t.Fatalf("Orca was called: %s", got)
	}
	one, _ := mustRun(t, "workspace", "automations", "--recipe", "outbox")
	if strings.Count(one, "\n") != 1 || !strings.Contains(one, "qrtx outbox") {
		t.Fatalf("one recipe:\n%s", one)
	}
	if _, _, err := run(t, "workspace", "automations", "--recipe", ""); err == nil || !strings.Contains(err.Error(), "needs a name") {
		t.Fatalf("empty recipe: %v", err)
	}
	_, _, err := run(t, "workspace", "automations", "--recipe", "nope")
	if err == nil || !strings.Contains(err.Error(), "backlog") {
		t.Fatalf("unknown recipe: %v", err)
	}
	_, usage, _ := run(t, "workspace")
	if !strings.Contains(usage, "automations") {
		t.Errorf("usage lacks automations:\n%s", usage)
	}
}

// orca-automations S3, S4: --apply on a terminal, then again.
func TestWorkspaceAutomationsApply(t *testing.T) {
	_, _, calls := automationsProject(t)
	asTerminal(t, "y\n")
	out, _ := mustRun(t, "workspace", "automations", "--apply")
	for _, want := range []string{"update: created", "outbox: created", "backlog: created"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
	if n := strings.Count(calls(), "automations create"); n != 3 {
		t.Fatalf("created %d:\n%s", n, calls())
	}
	out, _ = mustRun(t, "workspace", "automations", "--apply", "--yes")
	if strings.Contains(out, "created") || strings.Count(out, "exists") != 3 {
		t.Fatalf("second run:\n%s", out)
	}
	if n := strings.Count(calls(), "automations create"); n != 3 {
		t.Fatalf("created again: %d", n)
	}
}

// orca-automations S3: a no creates nothing.
func TestWorkspaceAutomationsDecline(t *testing.T) {
	_, _, calls := automationsProject(t)
	asTerminal(t, "n\n")
	out, _ := mustRun(t, "workspace", "automations", "--apply")
	if !strings.Contains(out, "nothing was created") || strings.Contains(calls(), "automations create") {
		t.Fatalf("out:\n%s\ncalls:\n%s", out, calls())
	}
}

// orca-automations S5, S7, S9.
func TestWorkspaceAutomationsFailures(t *testing.T) {
	t.Run("S5 no terminal and no --yes", func(t *testing.T) {
		_, _, calls := automationsProject(t)
		noTerminal(t)
		_, _, err := run(t, "workspace", "automations", "--apply")
		if err == nil || !strings.Contains(err.Error(), "--yes") || strings.Contains(calls(), "create") {
			t.Fatalf("err %v calls %s", err, calls())
		}
	})
	t.Run("S7 no CLI", func(t *testing.T) {
		handoffProject(t, false)
		prev := qrtx.OrcaBundleCLI
		qrtx.OrcaBundleCLI = filepath.Join(t.TempDir(), "none")
		t.Cleanup(func() { qrtx.OrcaBundleCLI = prev })
		git, err := exec.LookPath("git")
		if err != nil {
			t.Skip("no git")
		}
		bin := t.TempDir()
		if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		out, errOut := mustRun(t, "workspace", "automations")
		if !strings.Contains(out, "orca automations create") || !strings.Contains(errOut, "not found") {
			t.Fatalf("print form:\n%s\n%s", out, errOut)
		}
		if _, _, err := run(t, "workspace", "automations", "--apply", "--yes"); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("apply: %v", err)
		}
	})
	t.Run("S7 list fails", func(t *testing.T) {
		_, dir, calls := automationsProject(t)
		if err := os.WriteFile(filepath.Join(dir, "list.fail"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := run(t, "workspace", "automations", "--apply", "--yes")
		if err == nil || strings.Contains(calls(), "automations create") {
			t.Fatalf("err %v calls %s", err, calls())
		}
	})
	t.Run("S9 outside a project", func(t *testing.T) {
		t.Setenv(qrtx.EnvRepo, t.TempDir())
		if _, _, err := run(t, "workspace", "automations"); err == nil {
			t.Fatal("no error outside a git project")
		}
	})
}

// orca-automations S11: from a linked worktree the lines name the main checkout.
func TestWorkspaceAutomationsWorktree(t *testing.T) {
	root, _, _ := automationsProject(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, root, "worktree", "add", "-q", "-b", "side", wt)
	canon, err := filepath.EvalSymlinks(wt)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(qrtx.EnvRepo, canon)
	out, _ := mustRun(t, "workspace", "automations", "--recipe", "update")
	if !strings.Contains(out, "path:"+root) || strings.Contains(out, "path:"+canon) {
		t.Fatalf("lines:\n%s", out)
	}
}

// orca-automations S1: the flags the lines use are still Orca's. Skipped
// without a CLI.
func TestWorkspaceAutomationsDrift(t *testing.T) {
	cli := ""
	if _, err := os.Stat(qrtx.OrcaBundleCLI); err == nil {
		cli = qrtx.OrcaBundleCLI
	}
	if cli == "" {
		t.Skip("no Orca CLI")
	}
	raw, err := exec.Command(cli, "agent-context", "--json").Output()
	if err != nil {
		t.Skipf("agent-context: %v", err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Skipf("agent-context is not JSON: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "automations") {
		t.Skip("this Orca has no automations command")
	}
	for _, flag := range []string{"--name", "--trigger", "--prompt", "--provider", "--workspace", "--extra-agent-args"} {
		if !strings.Contains(text, flag) {
			t.Errorf("agent-context no longer lists %s", flag)
		}
	}
}
