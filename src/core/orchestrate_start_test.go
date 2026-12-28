package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startOrchestrator(root, level string, limit int) (string, error) {
	var out strings.Builder
	err := StartOrchestrator(root, OrchestratorOptions{Level: level, Cap: limit}, &out)
	return out.String(), err
}

// S11, S13: start opens one chat on the main checkout that reads the agent
// file, and a second start goes on with the same run.
func TestOrchestrateStart(t *testing.T) {
	root, f := launchFixture(t, "demo")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	_, err := startOrchestrator(root, "", 0)
	wantErr(t, err, "qrtx install")
	writeAt(t, filepath.Join(home, ".claude", "agents", "qrtx-orchestrator.md"), "agent\n")

	gitIn(t, root, "add", ".sdd.yaml")
	gitIn(t, root, "commit", "-q", "-m", "key")
	wt := pickWorktree(t, root, "other")
	out, err := startOrchestrator(wt, OrchestrateAuto, 2)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := strings.Join(orcaLaunchArgs(root, orchestratorPrompt("~/.claude/agents/qrtx-orchestrator.md"), DefaultHandoffModel, ""), "|") + "|--json|"
	if got := f.called("agent|launch|"); len(got) != 1 || got[0] != want {
		t.Fatalf("launch %q\nwant %q", got, want)
	}
	if got := f.called("chat|rename|--session|sess-1|--name|qrtx-orchestrator"); len(got) != 1 {
		t.Errorf("rename %q", f.calls())
	}
	if _, err := launchAs(root, "demo", false); err != nil {
		t.Fatal(err)
	}
	if out, err = startOrchestrator(root, "", 0); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	run, _ := ReadOrchestrateRun(root)
	if run.Level != OrchestrateAuto || run.Cap != 2 || run.Used != 1 || len(run.Launches) != 1 {
		t.Fatalf("the run was not kept: %+v", run)
	}
	_, err = launchAs(root, "demo", false)
	wantErr(t, err, "a launch of demo (build) is recorded")

	_, err = startOrchestrator(root, OrchestrateStop, 0)
	wantErr(t, err, "ask or auto")

	// --cap alone changes the cap of an auto run; a bad one asks Orca nothing.
	if out, err = startOrchestrator(root, "", 5); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if run, _ = ReadOrchestrateRun(root); run.Level != OrchestrateAuto || run.Cap != 5 {
		t.Fatalf("cap alone: %+v", run)
	}
	before := len(f.calls())
	_, err = startOrchestrator(root, OrchestrateAsk, 3)
	wantErr(t, err, "--cap goes with level auto only")
	if len(f.calls()) != before {
		t.Errorf("Orca was asked: %q", f.calls()[before:])
	}
	setLevel(t, root, OrchestrateAuto, 2)

	t.Run("S13 no Orca CLI", func(t *testing.T) {
		git, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		bin := t.TempDir()
		if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
			t.Skip(err)
		}
		t.Setenv("PATH", bin)
		prev := OrcaBundleCLI
		OrcaBundleCLI = filepath.Join(bin, "none")
		t.Cleanup(func() { OrcaBundleCLI = prev })
		_, err = startOrchestrator(root, "", 0)
		wantErr(t, err, "no Orca CLI", "claude --agent qrtx-orchestrator")
	})

	t.Run("S13 Orca not ready", func(t *testing.T) {
		f.answer("status", `{"runtime":{"state":"starting"}}`)
		orcaReadyWait = 50 * time.Millisecond
		_, err := startOrchestrator(root, OrchestrateAuto, 9)
		wantErr(t, err, "not ready", "claude --agent qrtx-orchestrator")
		if run, _ := ReadOrchestrateRun(root); run.Cap != 2 {
			t.Errorf("a failed start changed the level: %+v", run)
		}
	})
}
