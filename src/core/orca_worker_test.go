package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// workerOrca adds the orchestration calls to scriptOrca: workers disp-1,
// disp-2 with sessions wsess-1, wsess-2.
type workerOrca struct {
	*scriptOrca
	starts int
	// failStart refuses worker-start; appears makes a session show up anyway.
	failStart, appears bool
	// outcomes is what each dispatch has reported.
	outcomes map[string]string
	release  string // the release state; "" is released, "error" refuses
}

func (w *workerOrca) run(cli string, d time.Duration, args ...string) (json.RawMessage, error) {
	if len(args) < 2 || args[0] != "orchestration" {
		return w.scriptOrca.run(cli, d, args...)
	}
	w.calls = append(w.calls, strings.Join(args, "|"))
	switch args[1] {
	case "run-create":
		return json.RawMessage(`{"runId":"run-1"}`), nil
	case "worker-start":
		if w.failStart {
			if w.appears {
				w.lists = [][]map[string]string{{working("ghost")}}
			}
			return nil, errors.New("orca orchestration worker-start: unknown command")
		}
		w.starts++
		return json.RawMessage(fmt.Sprintf(`{"taskId":"task-%[1]d","dispatchId":"disp-%[1]d"}`, w.starts)), nil
	case "worker-list":
		var rows []string
		for i := 1; i <= w.starts; i++ {
			rows = append(rows, fmt.Sprintf(`{"dispatchId":"disp-%[1]d","resource":{"endpointIncarnation":"structured:wsess-%[1]d"}}`, i))
		}
		return json.RawMessage(`{"workers":[` + strings.Join(rows, ",") + `]}`), nil
	case "inbox":
		var msgs []map[string]string
		for disp, outcome := range w.outcomes {
			p, _ := json.Marshal(map[string]string{"dispatchId": disp, "outcome": outcome})
			msgs = append(msgs, map[string]string{"type": "worker_done", "payload": string(p)})
		}
		b, _ := json.Marshal(map[string]any{"messages": msgs})
		return b, nil
	case "worker-release":
		if w.release == "error" {
			return nil, errors.New("release refused")
		}
		return json.RawMessage(fmt.Sprintf(`{"state":%q}`, orElse(w.release, "released"))), nil
	}
	return json.RawMessage(`{}`), nil
}

func workerFixture(t *testing.T) (*chainFix, *workerOrca) {
	t.Helper()
	f := chainFixture(t)
	w := &workerOrca{scriptOrca: f.orca, outcomes: map[string]string{}}
	chainOrca = w.run
	return f, w
}

func moveDemoToArchive(t *testing.T, root string) {
	t.Helper()
	from := filepath.Join(root, "sdd", "changes", "demo")
	to := filepath.Join(root, "sdd", "changes", "archive", "2026-12-27-demo")
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// S1, S12.
func TestChainStartWorker(t *testing.T) {
	t.Run("S1 the build session is a kept-open worker of the change's run", func(t *testing.T) {
		f, w := workerFixture(t)
		f.done = 2
		w.outcomes["disp-1"] = "succeeded"
		w.outcomes["disp-2"] = "succeeded"
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		starts := f.orca.called("orchestration|worker-start|")
		if len(starts) != 2 {
			t.Fatalf("starts %q", starts)
		}
		for _, want := range []string{"--keep-open|", "--agent|claude|", "--worktree|path:" + f.root + "|", "--run|run-1|", "--task-title|demo · build|", "--model|" + DefaultHandoffModel, "--spec|Continue change demo"} {
			if !strings.Contains(starts[0], want) {
				t.Errorf("start %q lacks %q", starts[0], want)
			}
		}
		if got := f.orca.called("agent|launch"); len(got) != 0 {
			t.Errorf("also launched %q", got)
		}
	})

	t.Run("S12 a refused worker-start falls back after looking", func(t *testing.T) {
		f, w := workerFixture(t)
		f.done = 2
		w.failStart = true
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		calls := strings.Join(f.orca.calls, "\n")
		start, launch := strings.Index(calls, "worker-start"), strings.Index(calls, "agent|launch")
		if launch < start || !strings.Contains(calls[start:launch], "agent|list") {
			t.Errorf("no look between the refusal and the launch:\n%s", calls)
		}
		if !strings.Contains(out, "stays open") || len(f.orca.called("orchestration|worker-release")) != 0 {
			t.Errorf("output:\n%s", out)
		}
	})

	t.Run("S12 a session that appeared stops the fallback", func(t *testing.T) {
		f, w := workerFixture(t)
		w.failStart, w.appears = true, true
		_, err := f.run(false)
		wantErr(t, err, "may have started", "ghost")
		if got := f.orca.called("agent|launch"); len(got) != 0 {
			t.Errorf("launched %q", got)
		}
		rec, _ := readChainRecord(f.root, "demo")
		if rec == nil || rec.Workers[HandoffRoleBuild].State != workerLaunching {
			t.Errorf("record %+v", rec)
		}
	})
}

// S11, S3.
func TestChainResumeWorker(t *testing.T) {
	f, w := workerFixture(t)
	f.done = 2
	rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainBuilding, Stopped: true, Keep: true, Run: "run-9", Started: f.now,
		Workers: map[string]*ChainWorker{HandoffRoleBuild: {Dispatch: "disp-0", Session: "old", State: workerStarted}}}
	if err := writeChainRecord(f.root, rec); err != nil {
		t.Fatal(err)
	}
	w.outcomes["disp-0"] = "succeeded"
	out, err := f.run(true)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(f.orca.called("orchestration|run-use|--id|run-9")) != 1 || len(f.orca.called("orchestration|run-create")) != 0 {
		t.Errorf("calls %q", f.orca.calls)
	}
	// Only the validate worker is started, and --keep releases nothing.
	if w.starts != 1 || len(f.orca.called("orchestration|worker-release")) != 0 || !strings.Contains(out, "--keep was given") {
		t.Errorf("starts %d\n%s", w.starts, out)
	}
}

// S9 and the fast done signal.
func TestChainDone(t *testing.T) {
	t.Run("a report with every task ticked needs no quiet time", func(t *testing.T) {
		f, w := workerFixture(t)
		f.done = 2
		w.outcomes["disp-1"] = "succeeded"
		w.outcomes["disp-2"] = "succeeded"
		began := f.now
		if out, err := f.run(false); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if f.now.Sub(began) >= chainQuiet {
			t.Errorf("waited %s", f.now.Sub(began))
		}
	})
	t.Run("S9 a failed report releases nothing", func(t *testing.T) {
		f, w := workerFixture(t)
		f.done = 2
		w.outcomes["disp-1"] = "failed"
		_, err := f.run(false)
		wantErr(t, err, "reported failed")
		if len(f.orca.called("orchestration|worker-release")) != 0 || w.starts != 1 {
			t.Errorf("calls %q", f.orca.calls)
		}
	})
}

// S2, S3, S4, S5, S13.
func TestChainRelease(t *testing.T) {
	run := func(t *testing.T, release string, archive bool) (*chainFix, string) {
		t.Helper()
		f, w := workerFixture(t)
		f.done, w.release = 2, release
		w.outcomes["disp-1"] = "succeeded"
		f.onPoll = func(int) {
			if w.starts == 2 && w.outcomes["disp-2"] == "" {
				if archive {
					moveDemoToArchive(t, f.root)
				}
				w.outcomes["disp-2"] = "succeeded"
			}
		}
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if rec, _ := readChainRecord(f.root, "demo"); rec != nil {
			t.Errorf("record left: %+v", rec)
		}
		return f, out
	}
	t.Run("S2 both verified workers are released", func(t *testing.T) {
		f, out := run(t, "", true)
		got := f.orca.called("orchestration|worker-release|")
		if len(got) != 2 {
			t.Fatalf("releases %q\n%s", got, out)
		}
		// S4, S5: nothing is deleted and no session is closed by hand. A
		// worker-start carries the prompt, which says when to close.
		for _, c := range f.orca.calls {
			if strings.HasPrefix(c, "orchestration|worker-start|") {
				continue
			}
			if strings.Contains(c, "delete") || strings.Contains(c, "close") {
				t.Errorf("call %q", c)
			}
		}
	})
	t.Run("S3 a change that is not archived keeps the validate chat", func(t *testing.T) {
		f, out := run(t, "", false)
		if got := f.orca.called("orchestration|worker-release|"); len(got) != 1 || !strings.Contains(out, "is not archived") {
			t.Errorf("releases %q\n%s", got, out)
		}
	})
	// finish-before-close S10.
	t.Run("an unmerged change keeps the finishing chat", func(t *testing.T) {
		f, w := workerFixture(t)
		f.done = 2
		w.outcomes["disp-1"] = "succeeded"
		w.outcomes["disp-2"] = "succeeded"
		chainMerged = func(string, string) error { return errors.New("demo is not merged") }
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		// The build worker handed to the validate one; only the latter stays.
		if got := f.orca.called("orchestration|worker-release|"); len(got) != 1 {
			t.Errorf("releases %q\n%s", got, out)
		}
		for _, want := range []string{"the chat stays open: the validate worker reported and demo is not merged", "orca close-self --change demo --wait"} {
			if !strings.Contains(out, want) {
				t.Errorf("the output lacks %q:\n%s", want, out)
			}
		}
	})
	t.Run("an unmerged archive keeps the build chat that archived", func(t *testing.T) {
		f, w := workerFixture(t)
		chainMerged = func(string, string) error { return errors.New("demo is not merged") }
		archived := false
		chainTasks = func(string, string) (int, int, error) {
			if archived {
				return 0, 0, errors.New("gone")
			}
			return 1, 2, nil
		}
		f.onPoll = func(int) {
			if w.starts == 1 && !archived {
				moveDemoToArchive(t, f.root)
				archived = true
			}
		}
		f.orca.lists = [][]map[string]string{{}, {working("build")}}
		out, err := f.run(false)
		wantErr(t, err, "is archived")
		if got := f.orca.called("orchestration|worker-release|"); len(got) != 0 || !strings.Contains(out, "the build session archived demo and demo is not merged") {
			t.Errorf("releases %q\n%s", got, out)
		}
	})
	t.Run("S13 a refused or unknown release leaves the chat open", func(t *testing.T) {
		for _, state := range []string{"error", "release_unknown"} {
			_, out := run(t, state, true)
			if strings.Count(out, "the chat stays open") != 2 {
				t.Errorf("%s:\n%s", state, out)
			}
		}
	})
	t.Run("S5 the caller's own session is never released", func(t *testing.T) {
		var out strings.Builder
		f, _ := workerFixture(t)
		releaseWorker("orca", &ChainWorker{Dispatch: "d", Session: "own-session"}, "own-session", "chain", false, &out)
		if len(f.orca.calls) != 0 || !strings.Contains(out.String(), "this session") {
			t.Errorf("calls %q, %s", f.orca.calls, out.String())
		}
	})
}
