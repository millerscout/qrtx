package qrtx

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// launchFixture is a project with the key on, the changes, uncommitted in the
// main checkout, and a fake Orca CLI whose launches answer session sess-1.
func launchFixture(t *testing.T, slugs ...string) (string, fakeOrca) {
	t.Helper()
	root := orchestrateRepo(t, "on")
	for _, s := range slugs {
		pickChangeAt(t, root, s)
	}
	f := newFakeOrca(t, root)
	f.answer("agent_launch", `{"outcome":{"kind":"structured","sessionId":"sess-1"}}`)
	f.answer("chat_rename", `{}`)
	t.Setenv(orcaSessionEnv, "orchestrator")
	return root, f
}

func launchAs(root, slug string, approved bool) (string, error) {
	var out strings.Builder
	err := OrchestrateLaunch(root, LaunchOptions{Slug: slug, Role: HandoffRoleBuild, Approved: approved}, time.Now(), &out)
	return out.String(), err
}

func setLevel(t *testing.T, root, level string, limit int) {
	t.Helper()
	if _, err := SetOrchestrateLevel(root, level, limit); err != nil {
		t.Fatal(err)
	}
}

// refusal is the reason status shows for the refused launch of slug.
func refusal(t *testing.T, root, slug string) string {
	t.Helper()
	run, err := ReadOrchestrateRun(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range run.Launches {
		if r.Change == slug && r.State == launchRefused {
			return r.Reason
		}
	}
	return ""
}

// S2, S3: nothing starts in ask level without the approval.
func TestOrchestrateLaunchAsk(t *testing.T) {
	root, f := launchFixture(t, "demo")
	_, err := launchAs(root, "demo", false)
	if !errors.Is(err, ErrNeedsApproval) {
		t.Fatalf("err %v", err)
	}
	wantErr(t, err, "needs approval: demo build")
	if got := f.calls(); len(got) != 0 {
		t.Fatalf("Orca was called: %q", got)
	}
	if got := refusal(t, root, "demo"); got != "needs-approval" {
		t.Errorf("reason %q", got)
	}
	out, err := launchAs(root, "demo", true)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := f.called("agent|launch|"); len(got) != 1 {
		t.Fatalf("launches %q", got)
	}
	if got := f.called("chat|rename|--session|sess-1|--name|demo · build"); len(got) != 1 {
		t.Errorf("rename %q", f.calls())
	}
	run, _ := ReadOrchestrateRun(root)
	if len(run.Launches) != 1 || run.Launches[0].State != launchStarted || run.Launches[0].Session != "sess-1" || !run.Launches[0].Approved {
		t.Fatalf("records %+v", run.Launches)
	}
	evs, _ := EventsAfter(root, 0)
	var events int
	for _, e := range evs {
		if e.Kind == EventOrchestrate && e.Change == "demo" {
			events++
		}
	}
	if events != 1 {
		t.Errorf("orchestrate events %d", events)
	}
}

// S4: auto starts up to the cap, and stop starts nothing.
func TestOrchestrateLaunchCap(t *testing.T) {
	root, f := launchFixture(t, "one", "two", "three")
	setLevel(t, root, OrchestrateAuto, 2)
	for _, s := range []string{"one", "two"} {
		if out, err := launchAs(root, s, false); err != nil {
			t.Fatalf("%s: %v\n%s", s, err, out)
		}
	}
	_, err := launchAs(root, "three", true)
	wantErr(t, err, "cap reached (2)")
	if got := refusal(t, root, "three"); got != "cap" {
		t.Errorf("reason %q", got)
	}
	setLevel(t, root, OrchestrateStop, 0)
	_, err = launchAs(root, "three", true)
	wantErr(t, err, "stopped")
	if got := refusal(t, root, "three"); got != "stopped" {
		t.Errorf("reason %q", got)
	}
	setLevel(t, root, OrchestrateAuto, 1)
	if out, err := launchAs(root, "three", false); err != nil {
		t.Fatalf("after a new count: %v\n%s", err, out)
	}
	if got := f.called("agent|launch|"); len(got) != 3 {
		t.Fatalf("launches %q", got)
	}
}

// S5, S6: one change gets one session.
func TestOrchestrateLaunchDuplicate(t *testing.T) {
	t.Run("S5 two at once", func(t *testing.T) {
		root, f := launchFixture(t, "demo")
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = launchAs(root, "demo", true)
			}()
		}
		wg.Wait()
		bad := errors.Join(errs...)
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("errors %v", errs)
		}
		wantErr(t, bad, "a launch of demo (build) is recorded")
		if got := f.called("agent|launch|"); len(got) != 1 {
			t.Fatalf("launches %q", got)
		}
		if run, _ := ReadOrchestrateRun(root); run.Used != 1 {
			t.Errorf("used %d", run.Used)
		}
	})

	t.Run("S6 a claim", func(t *testing.T) {
		root, f := launchFixture(t, "demo")
		claimAs(t, root, "someone", "demo/1.1", false, time.Now())
		_, err := launchAs(root, "demo", true)
		wantErr(t, err, "someone", "demo/1.1")
		if got := refusal(t, root, "demo"); got != "claimed" {
			t.Errorf("reason %q", got)
		}
		if got := f.called("agent|launch|"); len(got) != 0 {
			t.Fatalf("launched %q", got)
		}
		if run, _ := ReadOrchestrateRun(root); run.Used != 0 {
			t.Errorf("a refusal used a slot: %d", run.Used)
		}
	})

	t.Run("S6 a busy agent", func(t *testing.T) {
		root, f := launchFixture(t, "demo")
		f.agents("working", root)
		_, err := launchAs(root, "demo", true)
		wantErr(t, err, "other work", "working")
		if got := refusal(t, root, "demo"); got != "busy" {
			t.Errorf("reason %q", got)
		}
		if got := f.called("agent|launch|"); len(got) != 0 {
			t.Fatalf("launched %q", got)
		}
	})

	t.Run("the orchestrator itself is not a busy agent", func(t *testing.T) {
		root, f := launchFixture(t, "demo")
		f.answer("agent_list", map[string]any{"agents": []any{map[string]any{"orcaSessionId": "orchestrator", "state": "working", "title": "me", "worktreeId": "id1::" + root}}})
		if out, err := launchAs(root, "demo", true); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})
}

// S7: an unread answer keeps the record until the caller says it checked.
func TestOrchestrateLaunchUnknown(t *testing.T) {
	root, f := launchFixture(t, "demo")
	f.file("agent_launch.exit", "1")
	_, err := launchAs(root, "demo", true)
	wantErr(t, err, "orca agent list")
	run, _ := ReadOrchestrateRun(root)
	if len(run.Launches) != 1 || run.Launches[0].State != launchUnknown || run.Used != 1 {
		t.Fatalf("run %+v", run)
	}
	_, err = launchAs(root, "demo", true)
	wantErr(t, err, "orca agent list", "--forget")
	run, _ = ReadOrchestrateRun(root)
	if got := refusal(t, root, "demo"); got != "unknown" {
		t.Errorf("reason %q in %+v", got, run)
	}
	if err := os.Remove(filepath.Join(f.dir, "agent_launch.exit")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := OrchestrateLaunch(root, LaunchOptions{Slug: "demo", Role: HandoffRoleBuild, Forget: true}, time.Now(), &out); err != nil {
		t.Fatal(err)
	}
	if run, _ = ReadOrchestrateRun(root); len(run.Launches) != 0 || run.Used != 1 {
		t.Fatalf("after forget %+v", run)
	}
	if got := f.called("agent|launch|"); len(got) != 1 {
		t.Fatalf("forget launched: %q", got)
	}
	if out, err := launchAs(root, "demo", true); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// S5: a launch in flight cannot be forgotten, one a crash left can.
func TestOrchestrateLaunchForgetInFlight(t *testing.T) {
	root, _ := launchFixture(t, "demo")
	now := time.Now()
	if err := reserveLaunch(root, OrchestrateRecord{Change: "demo", Role: HandoffRoleBuild, Approved: true, State: launchLaunching, At: now}); err != nil {
		t.Fatal(err)
	}
	forget := func(at time.Time) error {
		var out strings.Builder
		return OrchestrateLaunch(root, LaunchOptions{Slug: "demo", Forget: true}, at, &out)
	}
	wantErr(t, forget(now), "may still be running")
	if err := forget(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// S13: with no Orca CLI nothing starts.
func TestOrchestrateLaunchNoOrca(t *testing.T) {
	root := orchestrateRepo(t, "on")
	pickChangeAt(t, root, "demo")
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
	_, err = launchAs(root, "demo", true)
	wantErr(t, err, "no Orca CLI")
	if got := refusal(t, root, "demo"); got != "no-orca" {
		t.Errorf("reason %q", got)
	}
}

// S14: the launch carries the words chain's builder makes.
func TestOrchestrateLaunchFlags(t *testing.T) {
	root, f := launchFixture(t, "demo")
	writeAt(t, filepath.Join(root, ".sdd.yaml"), "tracker:\n  backend: kaneo\norchestrator: on\nhandoff_model: claude-x\nhandoff_effort: high\n")
	if out, err := launchAs(root, "demo", true); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	prompt, _ := HandoffPromptFor("demo", HandoffRoleBuild)
	want := strings.Join(orcaLaunchArgs(root, prompt, "claude-x", "high"), "|") + "|--json|"
	if got := f.called("agent|launch|"); len(got) != 1 || got[0] != want {
		t.Fatalf("launch %q\nwant %q", got, want)
	}
}
