package qrtx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// advanceOrca is workerOrca for phases: `agent list` shows every started
// worker in its workspace.
type advanceOrca struct {
	mu sync.Mutex
	*workerOrca
	// states overrides the state of a session; "" hides it.
	states map[string]string
	names  []string
}

func (a *advanceOrca) run(cli string, d time.Duration, args ...string) (json.RawMessage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if args[0] == "agent" && args[1] == "list" {
		a.calls = append(a.calls, strings.Join(args, "|"))
		rows := []map[string]string{}
		for i, name := range a.names {
			id := fmt.Sprintf("wsess-%d", i+1)
			state, set := a.states[id]
			if !set {
				state = "working"
			}
			if state != "" {
				rows = append(rows, map[string]string{"orcaSessionId": id, "state": state, "workspace": name})
			}
		}
		b, _ := json.Marshal(map[string]any{"agents": rows})
		return b, nil
	}
	if args[1] == "worker-start" && !a.failStart {
		for i, arg := range args {
			if arg == "--name" {
				a.names = append(a.names, args[i+1])
			}
		}
	}
	return a.workerOrca.run(cli, d, args...)
}

const advanceRoadmap = `
## Tasks

### Phase one
{: id="phase-01" status="accepted" file="phases/01-a.md"}

### Phase two
{: id="phase-02" status="accepted" file="phases/02-b.md"}

### Phase three
{: id="phase-03" status="accepted" file="phases/03-c.md"}
`

// advanceFixture is a committed change of three phases on branch `work`.
// Phases 2 and 3 wait for phase 1 when fan is set.
func advanceFixture(t *testing.T, fan bool) (*chainFix, *advanceOrca) {
	t.Helper()
	f, w := workerFixture(t)
	a := &advanceOrca{workerOrca: w, states: map[string]string{}}
	chainOrca = a.run
	writeAt(t, filepath.Join(f.root, "sdd", "changes", "demo", "change.sdd.md"), "# demo\n"+advanceRoadmap)
	for _, name := range []string{"01-a", "02-b", "03-c"} {
		writeAt(t, filepath.Join(f.root, "sdd", "changes", "demo", "phases", name+".md"), "- [ ] 1.1 do it\n")
	}
	advanceGit(t, f.root, "checkout", "-q", "-B", "work")
	advanceGit(t, f.root, "add", "-A")
	advanceGit(t, f.root, "commit", "-qm", "plan")
	if fan {
		prev := advanceWaits
		advanceWaits = func(n int) []int {
			if n == 1 {
				return nil
			}
			return []int{1}
		}
		t.Cleanup(func() { advanceWaits = prev })
	}
	return f, a
}

func advanceGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := gitOut(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

func advance(t *testing.T, f *chainFix, opt AdvanceOptions) string {
	t.Helper()
	opt.Slug = "demo"
	var out strings.Builder
	if err := RunAdvance(f.root, opt, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	return out.String()
}

func tickAdvancePhase(t *testing.T, f *chainFix, name string) {
	t.Helper()
	writeAt(t, filepath.Join(f.root, "sdd", "changes", "demo", "phases", name+".md"), "- [x] 1.1 do it\n")
}

// unmergedBranch gives the worker branch a commit the change branch lacks.
func unmergedBranch(t *testing.T, f *chainFix, name string) {
	t.Helper()
	advanceGit(t, f.root, "checkout", "-q", "-b", name)
	advanceGit(t, f.root, "commit", "-q", "--allow-empty", "-m", "work of "+name)
	advanceGit(t, f.root, "checkout", "-q", "work")
}

// S6, S7, S8, S11, S15.
func TestAdvanceStart(t *testing.T) {
	t.Run("S15 with no dependencies one phase starts at a time", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		out := advance(t, f, AdvanceOptions{})
		if a.starts != 1 || !strings.Contains(out, "phase 2: waits (for phase 1)") {
			t.Fatalf("starts %d\n%s", a.starts, out)
		}
		start := a.called("orchestration|worker-start|")[0]
		for _, want := range []string{"--keep-open|", "--worktree|new-child|", "--name|demo-p1", "--base-branch|work", "--repo|path:", "phases/01-a.md", "Commit your work"} {
			if !strings.Contains(start, want) {
				t.Errorf("start %q lacks %q", start, want)
			}
		}
	})

	t.Run("S6 a report alone starts no dependent, S7 merged and ticked starts both", func(t *testing.T) {
		f, a := advanceFixture(t, true)
		advance(t, f, AdvanceOptions{})
		unmergedBranch(t, f, "demo-p1")
		a.outcomes["disp-1"] = "succeeded"
		tickAdvancePhase(t, f, "01-a")
		advance(t, f, AdvanceOptions{})
		if a.starts != 1 {
			t.Fatalf("started a dependent of an unmerged phase:\n%q", a.calls)
		}
		advanceGit(t, f.root, "stash", "-q")
		advanceGit(t, f.root, "merge", "-q", "--no-edit", "demo-p1")
		advanceGit(t, f.root, "stash", "pop", "-q")
		advance(t, f, AdvanceOptions{})
		starts := strings.Join(a.called("orchestration|worker-start|"), "\n")
		if a.starts != 3 || !strings.Contains(starts, "--name|demo-p2") || !strings.Contains(starts, "--name|demo-p3") {
			t.Fatalf("starts %d\n%s", a.starts, starts)
		}
	})

	t.Run("S8 two calls at once start a phase once", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var out strings.Builder
				if err := RunAdvance(f.root, AdvanceOptions{Slug: "demo"}, &out); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if a.starts != 1 {
			t.Fatalf("starts %d", a.starts)
		}
	})

	t.Run("S11 a replacement joins the run and starts nothing twice", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		advance(t, f, AdvanceOptions{})
		t.Setenv(orcaSessionEnv, "replacement")
		advance(t, f, AdvanceOptions{})
		if a.starts != 1 || len(a.called("orchestration|run-use|--id|run-1")) != 1 || len(a.called("orchestration|run-create")) != 1 {
			t.Fatalf("calls %q", a.calls)
		}
	})

	t.Run("an uncommitted plan starts nothing", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		advanceGit(t, f.root, "rm", "-q", "--cached", "sdd/changes/demo/phases/01-a.md")
		advanceGit(t, f.root, "commit", "-qm", "drop")
		var out strings.Builder
		wantErr(t, RunAdvance(f.root, AdvanceOptions{Slug: "demo"}, &out), "not committed")
		if a.starts != 0 {
			t.Errorf("starts %d", a.starts)
		}
	})

	t.Run("an Orca without workers says the phase is built here", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		a.failStart = true
		if out := advance(t, f, AdvanceOptions{}); !strings.Contains(out, "build it in this session") {
			t.Errorf("output:\n%s", out)
		}
	})
}

// S9, S16.
func TestAdvanceFailed(t *testing.T) {
	t.Run("S9 a failed phase is named and its dependents wait", func(t *testing.T) {
		f, a := advanceFixture(t, true)
		advance(t, f, AdvanceOptions{})
		a.outcomes["disp-1"] = "failed"
		out := advance(t, f, AdvanceOptions{})
		if a.starts != 1 || !strings.Contains(out, "phase 1: failed") {
			t.Fatalf("starts %d\n%s", a.starts, out)
		}
		// Built here: ticked is enough, and the dependents start.
		tickAdvancePhase(t, f, "01-a")
		advance(t, f, AdvanceOptions{})
		if a.starts != 3 {
			t.Errorf("starts %d", a.starts)
		}
	})
	t.Run("S9 an idle silent worker is stalled", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		advance(t, f, AdvanceOptions{})
		a.states["wsess-1"] = "done"
		advance(t, f, AdvanceOptions{})
		f.now = f.now.Add(chainQuiet)
		if out := advance(t, f, AdvanceOptions{}); !strings.Contains(out, "phase 1: stalled") {
			t.Errorf("output:\n%s", out)
		}
	})
	t.Run("a gone worker's phase built here counts, unmerged commits or not", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		advance(t, f, AdvanceOptions{})
		unmergedBranch(t, f, "demo-p1")
		a.states["wsess-1"] = ""
		advance(t, f, AdvanceOptions{})
		tickAdvancePhase(t, f, "01-a")
		advance(t, f, AdvanceOptions{})
		if a.starts != 2 {
			t.Errorf("starts %d", a.starts)
		}
	})
	t.Run("S16 two reports before one call are both handled", func(t *testing.T) {
		f, a := advanceFixture(t, true)
		tickAdvancePhase(t, f, "01-a")
		advance(t, f, AdvanceOptions{})
		a.outcomes["disp-1"], a.outcomes["disp-2"] = "succeeded", "succeeded"
		out := advance(t, f, AdvanceOptions{})
		if !strings.Contains(out, "phase 2: reported") || !strings.Contains(out, "phase 3: reported") {
			t.Errorf("output:\n%s", out)
		}
	})
}

// S10.
func TestAdvanceWatch(t *testing.T) {
	watch := func(f *chainFix) error {
		var out strings.Builder
		return RunAdvance(f.root, AdvanceOptions{Slug: "demo", Watch: true}, &out)
	}
	t.Run("an idle silent worker ends the watch naming the phase", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		advance(t, f, AdvanceOptions{})
		a.states["wsess-1"] = "done"
		began := f.now
		wantErr(t, watch(f), "phase 1 is stalled")
		if f.now.Sub(began) < chainQuiet {
			t.Errorf("stalled after %s", f.now.Sub(began))
		}
	})
	t.Run("a gone agent ends the watch", func(t *testing.T) {
		f, a := advanceFixture(t, false)
		advance(t, f, AdvanceOptions{})
		a.states["wsess-1"] = ""
		wantErr(t, watch(f), "phase 1 is gone")
	})
	t.Run("every phase done ends it cleanly", func(t *testing.T) {
		f, _ := advanceFixture(t, false)
		for _, n := range []string{"01-a", "02-b", "03-c"} {
			tickAdvancePhase(t, f, n)
		}
		advance(t, f, AdvanceOptions{})
		if err := watch(f); err != nil {
			t.Fatal(err)
		}
	})
}

// S2, S3, S5, S13.
func TestAdvanceRelease(t *testing.T) {
	releases := func(a *advanceOrca) int { return len(a.called("orchestration|worker-release|")) }
	setup := func(t *testing.T, keep bool) (*chainFix, *advanceOrca) {
		t.Helper()
		f, a := advanceFixture(t, false)
		advance(t, f, AdvanceOptions{Keep: keep})
		a.outcomes["disp-1"] = "succeeded"
		return f, a
	}
	t.Run("S3 an unticked phase stays open", func(t *testing.T) {
		f, a := setup(t, false)
		if out := advance(t, f, AdvanceOptions{Release: 1}); releases(a) != 0 || !strings.Contains(out, "not merged and ticked") {
			t.Errorf("output:\n%s", out)
		}
	})
	t.Run("S3 --keep is remembered", func(t *testing.T) {
		f, a := setup(t, true)
		tickAdvancePhase(t, f, "01-a")
		advanceGit(t, f.root, "branch", "demo-p1")
		if out := advance(t, f, AdvanceOptions{Release: 1}); releases(a) != 0 || !strings.Contains(out, "--keep") {
			t.Errorf("output:\n%s", out)
		}
	})
	t.Run("S2 a merged and ticked phase is released", func(t *testing.T) {
		f, a := setup(t, false)
		tickAdvancePhase(t, f, "01-a")
		advanceGit(t, f.root, "branch", "demo-p1")
		advance(t, f, AdvanceOptions{Release: 1})
		if releases(a) != 1 {
			t.Fatalf("calls %q", a.calls)
		}
		// The record outlives the call, and the next phase starts.
		if out := advance(t, f, AdvanceOptions{}); !strings.Contains(out, "phase 1: released") || a.starts != 2 {
			t.Errorf("starts %d\n%s", a.starts, out)
		}
	})
	t.Run("S5 S13 the own session and a refusal stay open", func(t *testing.T) {
		for _, c := range []struct{ own, release string }{{"wsess-1", ""}, {"", "error"}} {
			f, a := setup(t, false)
			t.Setenv(orcaSessionEnv, c.own)
			a.release = c.release
			tickAdvancePhase(t, f, "01-a")
			advanceGit(t, f.root, "branch", "demo-p1")
			if out := advance(t, f, AdvanceOptions{Release: 1}); !strings.Contains(out, "stays open") {
				t.Errorf("%+v:\n%s", c, out)
			}
			if _, err := os.Stat(ChainRecordPath(f.root, "demo")); err != nil {
				t.Error(err)
			}
		}
	})
}
