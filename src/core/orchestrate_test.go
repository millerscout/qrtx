package qrtx

import (
	"path/filepath"
	"testing"
)

// orchestrateRepo is a project with the key set to value; "" leaves it out.
func orchestrateRepo(t *testing.T, value string) string {
	t.Helper()
	root := pickRepo(t)
	body := "sync:\n  lease: 1h\ntracker:\n  backend: kaneo\n"
	if value != "" {
		body += "orchestrator: " + value + "\n"
	}
	writeAt(t, filepath.Join(root, ".sdd.yaml"), body)
	return root
}

// S1: unset and off refuse, naming the command that turns it on.
func TestOrchestrateKey(t *testing.T) {
	for _, v := range []string{"", "off", `"on"`, "yes"} {
		root := orchestrateRepo(t, v)
		wantErr(t, RequireOrchestrator(root), "qrtx config set orchestrator on")
		_, err := SetOrchestrateLevel(root, OrchestrateStop, 0)
		wantErr(t, err, "qrtx config set orchestrator on")
	}
	for _, v := range []string{"on", "On"} {
		if err := RequireOrchestrator(orchestrateRepo(t, v)); err != nil {
			t.Fatalf("%q: %v", v, err)
		}
	}
}

// S4: the level is written and read back, and a bad word changes nothing.
func TestOrchestrateLevel(t *testing.T) {
	root := orchestrateRepo(t, "on")
	if run, err := ReadOrchestrateRun(root); err != nil || run.Level != OrchestrateAsk || run.Used != 0 {
		t.Fatalf("a new run: %+v %v", run, err)
	}
	if _, err := updateOrchestrateRun(root, func(r *OrchestrateRun) error { r.Used = 3; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := SetOrchestrateLevel(root, OrchestrateAuto, 2); err != nil {
		t.Fatal(err)
	}
	run, err := ReadOrchestrateRun(root)
	if err != nil || run.Level != OrchestrateAuto || run.Cap != 2 || run.Used != 0 {
		t.Fatalf("auto: %+v %v", run, err)
	}
	for _, bad := range []struct {
		word string
		cap  int
	}{{"often", 0}, {OrchestrateAuto, 0}, {OrchestrateAuto, -1}, {OrchestrateAsk, 2}, {OrchestrateStop, 1}} {
		if _, err := SetOrchestrateLevel(root, bad.word, bad.cap); err == nil {
			t.Errorf("%q cap %d was accepted", bad.word, bad.cap)
		}
	}
	if run, _ = ReadOrchestrateRun(root); run.Level != OrchestrateAuto || run.Cap != 2 {
		t.Fatalf("a refused level changed the run: %+v", run)
	}
	for _, word := range []string{OrchestrateStop, OrchestrateAsk} {
		if run, err = SetOrchestrateLevel(root, word, 0); err != nil || run.Level != word {
			t.Fatalf("%s: %+v %v", word, run, err)
		}
	}
}

// S11: another reader, here from a second worktree, sees the same run.
func TestOrchestrateRunSurvives(t *testing.T) {
	root := orchestrateRepo(t, "on")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "key")
	wt := pickWorktree(t, root, "other")
	if _, err := SetOrchestrateLevel(root, OrchestrateAuto, 3); err != nil {
		t.Fatal(err)
	}
	_, err := updateOrchestrateRun(root, func(r *OrchestrateRun) error {
		r.Used = 1
		r.Launches = append(r.Launches, OrchestrateRecord{Change: "demo", Role: HandoffRoleBuild, State: launchStarted, Session: "s1", Approved: true})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := ReadOrchestrateRun(wt)
	if err != nil || run.Level != OrchestrateAuto || run.Cap != 3 || run.Used != 1 || len(run.Launches) != 1 {
		t.Fatalf("from the other worktree: %+v %v", run, err)
	}
	if got := run.Launches[0]; got.Change != "demo" || got.Session != "s1" || !got.Approved {
		t.Fatalf("record %+v", got)
	}
}
