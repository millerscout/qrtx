package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx"
	"github.com/millerscout/qrtx/telemetry"
)

const routeManifest = "```change\nname: demo\nstatus: planning\npackages: []\n```\n\n## Why\n\nA demo.\n\n## Tasks\n\n" +
	"### Phase one\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01.md\"}\n\n" +
	"### Phase two\n{: id=\"phase-02\" status=\"accepted\" file=\"phases/02.md\"}\n"

type att struct {
	phase  string
	n      int
	result string
	model  string
}

type runSpec struct {
	name, side, ended string
	attempts          []att
	calls, subagents  []string // models asked for, and models with a stored subagent request
	badUsage, noWork  bool
	enabled           *bool // the toggle the work folder holds, when it differs from the side
}

type routeFix struct {
	t                 *testing.T
	task, store, out  string
	runsFile          string
	lines             []string
	events, metricRec []telemetry.Record
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newRouteFix(t *testing.T) *routeFix {
	t.Helper()
	root := t.TempDir()
	f := &routeFix{t: t, task: filepath.Join(root, "task"), store: filepath.Join(root, "store"), out: filepath.Join(root, "out")}
	for _, name := range []string{"change.sdd.md", "phases/01.md", "phases/02.md"} {
		body := "docs"
		if name == "change.sdd.md" {
			body = routeManifest
		}
		writeFile(t, filepath.Join(f.task, "start", "sdd", "changes", "demo", name), body)
	}
	if err := os.MkdirAll(f.store, 0o700); err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	raw, _ := json.Marshal(map[string]any{"env": map[string]any{telemetry.EnvDir: f.store}})
	writeFile(t, filepath.Join(config, "settings.json"), string(raw))
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	t.Setenv(telemetry.EnvDir, f.store)
	t.Setenv("QRTX_SESSION", "")
	t.Setenv("QRTX_REPO", "")
	t.Setenv(optIn, "")
	f.runsFile = filepath.Join(f.out, "runs.jsonl")
	return f
}

func (f *routeFix) add(s runSpec) {
	t := f.t
	t.Helper()
	enabled := s.side == "on"
	if s.enabled != nil {
		enabled = *s.enabled
	}
	session := "sess-" + s.name
	if !s.noWork {
		work := filepath.Join(f.out, s.name, "work")
		writeFile(t, filepath.Join(work, ".sdd.yaml"), fmt.Sprintf("routing:\n  enabled: %t\n  models:\n    standard: sonnet\n    strong: opus\n", enabled))
		for _, name := range []string{"change.sdd.md", "phases/01.md", "phases/02.md"} {
			body := "docs"
			if name == "change.sdd.md" {
				body = routeManifest
			}
			writeFile(t, filepath.Join(work, "sdd", "changes", "demo", name), body)
		}
		for _, a := range s.attempts {
			if err := qrtx.LogRoute(work, qrtx.RouteAttempt{Slug: "demo", Phase: a.phase, Attempt: a.n, Result: a.result, Model: a.model}); err != nil {
				t.Fatal(err)
			}
		}
	}
	var stream strings.Builder
	for i, m := range s.calls {
		fmt.Fprintf(&stream, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t%d","name":"Agent","input":{"model":%q}}]}}`+"\n", i, m)
	}
	writeFile(t, filepath.Join(f.out, s.name, "stream.jsonl"), stream.String())
	models := map[string]*telemetry.Tokens{}
	now := time.Now()
	one := func(v float64) *float64 { return &v }
	use := func(model, source, agent string) {
		in := int64(10)
		if s.badUsage {
			in = 11
		}
		models[model] = &telemetry.Tokens{Input: in, Output: 5}
		attrs := map[string]any{"session.id": session, "model": model, "query_source": source, "agent.name": agent, "event.sequence": len(f.events)}
		f.events = append(f.events, telemetry.Record{At: now, Name: "api_request", Attrs: attrs})
		f.metricRec = append(f.metricRec,
			telemetry.Record{At: now, Name: "claude_code.token.usage", Value: one(10), Attrs: map[string]any{"session.id": session, "model": model, "type": "input"}},
			telemetry.Record{At: now, Name: "claude_code.token.usage", Value: one(5), Attrs: map[string]any{"session.id": session, "model": model, "type": "output"}},
			telemetry.Record{At: now, Name: "claude_code.cost.usage", Value: one(0.01), Attrs: map[string]any{"session.id": session, "model": model}})
	}
	use("claude-opus-4", "repl_main_thread", "")
	for _, m := range s.subagents {
		use(m, "agent:general-purpose", "general-purpose")
	}
	u := 0.1
	run := telemetry.Run{Format: 1, Run: s.name, Version: s.side, Task: "route-task", SessionID: session, Model: "opus", Effort: "medium",
		ClaudeVersion: "9.9.9", Ended: s.ended, Passed: true, Models: models, Utilization: &u}
	raw, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	f.lines = append(f.lines, string(raw))
}

// finish writes the runs file and the store.
func (f *routeFix) finish() {
	f.t.Helper()
	writeFile(f.t, f.runsFile, strings.Join(f.lines, "\n")+"\n")
	if err := telemetry.Append(f.store, "events", time.Now(), f.events); err != nil {
		f.t.Fatal(err)
	}
	if err := telemetry.Append(f.store, "metrics", time.Now(), f.metricRec); err != nil {
		f.t.Fatal(err)
	}
}

// listing names every file under the folders with its size.
func listing(t *testing.T, dirs ...string) string {
	t.Helper()
	var out []string
	for _, d := range dirs {
		_ = filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				info, _ := e.Info()
				out = append(out, fmt.Sprintf("%s %d", p, info.Size()))
			}
			return nil
		})
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func (f *routeFix) routes() (string, error) {
	var out bytes.Buffer
	err := run(context.Background(), []string{"routes", "--task", f.task, "--runs", f.runsFile, "--off", "off", "--on", "on"}, &out)
	return out.String(), err
}

var (
	passBoth   = []att{{"phase-01", 1, "pass", ""}, {"phase-02", 1, "pass", ""}}
	sonnetBoth = []att{{"phase-01", 1, "pass", "sonnet"}, {"phase-02", 1, "pass", "sonnet"}}
)

// S8, S10, S11: runs that did what their side asks, a retry, a stop; the
// command needs no opt-in and changes no file.
func TestRoutesFollowed(t *testing.T) {
	f := newRouteFix(t)
	f.add(runSpec{name: "off-1", side: "off", ended: "ok", attempts: passBoth})
	f.add(runSpec{name: "on-1", side: "on", ended: "ok", attempts: sonnetBoth,
		calls: []string{"sonnet", "sonnet"}, subagents: []string{"claude-sonnet-4"}})
	f.add(runSpec{name: "on-2", side: "on", ended: "ok",
		attempts: []att{{"phase-01", 1, "fail", "sonnet"}, {"phase-01", 2, "pass", "opus"}, {"phase-02", 1, "pass", "sonnet"}},
		calls:    []string{"sonnet", "opus", "sonnet"}, subagents: []string{"claude-sonnet-4", "claude-opus-4-1"}})
	f.add(runSpec{name: "on-3", side: "on", ended: "ok",
		attempts: []att{{"phase-01", 1, "fail", "sonnet"}, {"phase-01", 2, "fail", "opus"}},
		calls:    []string{"sonnet", "opus"}, subagents: []string{"claude-sonnet-4", "claude-opus-4-1"}})
	f.add(runSpec{name: "on-4", side: "on", ended: "timeout"})
	f.finish()
	// Records of an unattributed session still belong to the run's folder.
	records, broken, err := telemetry.ReadRouting(f.store)
	if err != nil || broken != 0 || len(records) != 2+2+3+2 {
		t.Fatalf("%v %d %d", err, broken, len(records))
	}
	for _, r := range records {
		if r.Session != "" {
			t.Fatalf("session %q", r.Session)
		}
	}
	before := listing(t, f.store, f.out)
	out, err := f.routes()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if after := listing(t, f.store, f.out); after != before {
		t.Errorf("files changed:\n%s\n---\n%s", before, after)
	}
	for _, want := range []string{
		"off-1 (off): ended ok, passed true: followed",
		"on-1 (on): ended ok, passed true: followed",
		"on-2 (on): ended ok, passed true: followed",
		"attempts 3, retries 1",
		"on-3 (on): ended ok, passed true: stopped (phase-01 failed",
		"on-4 (on): ended timeout, passed true: not judged (run ended: timeout)",
		"utilization 0.10", "usable, cost 0.0200 USD (claude-opus-4 0.0100, claude-sonnet-4 0.0100)",
		"off: 1 followed, 0 stopped, 0 not followed, 0 not judged", "on: 2 followed, 1 stopped, 0 not followed, 1 not judged",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

// S9, S11: a run that did not follow its side, a mismatch of usage and a
// missing folder each fail the command and say why.
func TestRoutesNotFollowed(t *testing.T) {
	no := false
	cases := []struct {
		name string
		spec runSpec
		want string
	}{
		{"no call", runSpec{side: "on", ended: "ok", attempts: sonnetBoth, calls: []string{"sonnet"}, subagents: []string{"claude-sonnet-4"}}, "phase-02 attempt 1 on \"sonnet\" has no Agent call"},
		{"off call", runSpec{side: "off", ended: "ok", attempts: passBoth, calls: []string{"sonnet"}}, "an off run made 1 Agent call(s)"},
		{"off subagent", runSpec{side: "off", ended: "ok", attempts: passBoth, subagents: []string{"claude-sonnet-4"}}, "an off run has a stored subagent request"},
		{"on no subagent", runSpec{side: "on", ended: "ok", attempts: sonnetBoth, calls: []string{"sonnet", "sonnet"}}, "has no stored subagent request"},
		{"extra call", runSpec{side: "on", ended: "ok", attempts: sonnetBoth, calls: []string{"sonnet", "sonnet", "haiku"}, subagents: []string{"claude-sonnet-4"}}, "1 Agent call(s) that no attempt accounts for"},
		{"missing record", runSpec{side: "on", ended: "ok", attempts: sonnetBoth[:1], calls: []string{"sonnet"}, subagents: []string{"claude-sonnet-4"}}, "no record of phase-02"},
		{"off retry", runSpec{side: "off", ended: "ok", attempts: []att{{"phase-01", 1, "fail", ""}, {"phase-01", 2, "pass", ""}, {"phase-02", 1, "pass", ""}}}, "second attempt on an off run"},
		{"wrong side flag", runSpec{side: "on", ended: "ok", attempts: sonnetBoth, enabled: &no, calls: []string{"sonnet", "sonnet"}, subagents: []string{"claude-sonnet-4"}}, "says enabled false on an on run"},
		{"after a failure", runSpec{side: "off", ended: "ok", attempts: []att{{"phase-01", 1, "fail", ""}, {"phase-02", 1, "pass", ""}}}, "phase-02 is recorded after phase-01 failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newRouteFix(t)
			c.spec.name = "r-1"
			f.add(c.spec)
			f.finish()
			out, err := f.routes()
			if err == nil || !strings.Contains(out, ": not followed (") || !strings.Contains(out, c.want) {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
	t.Run("usage mismatch and missing folder", func(t *testing.T) {
		f := newRouteFix(t)
		f.add(runSpec{name: "off-1", side: "off", ended: "ok", attempts: passBoth, badUsage: true})
		f.add(runSpec{name: "off-2", side: "off", ended: "ok", noWork: true})
		f.finish()
		out, err := f.routes()
		if err == nil || !strings.Contains(err.Error(), "without a working directory") {
			t.Fatalf("%v\n%s", err, out)
		}
		if !strings.Contains(out, "off-1 (off): ended ok, passed true: followed") || !strings.Contains(out, "not usable:") ||
			strings.Contains(out, "cost 0.") || !strings.Contains(out, "off-2 (off): working directory") {
			t.Fatalf("%s", out)
		}
	})
}

// A phase missing from the task, and arguments that are missing.
func TestRoutesRefused(t *testing.T) {
	f := newRouteFix(t)
	f.add(runSpec{name: "off-1", side: "off", ended: "ok", attempts: []att{{"phase-01", 1, "pass", ""}, {"phase-02", 1, "pass", ""}}})
	f.finish()
	for want, args := range map[string][]string{
		"give --task":    {"routes"},
		"same version":   {"routes", "--task", f.task, "--runs", f.runsFile, "--off", "a", "--on", "a"},
		"no run of":      {"routes", "--task", f.task, "--runs", f.runsFile, "--off", "x", "--on", "y"},
		"task:":          {"routes", "--task", t.TempDir(), "--runs", f.runsFile, "--off", "off", "--on", "on"},
		"unexpected arg": {"routes", "stray"},
	} {
		var out bytes.Buffer
		if err := run(context.Background(), args, &out); err == nil || !strings.Contains(err.Error()+out.String(), strings.Fields(want)[0]) {
			t.Errorf("%s: %v\n%s", want, err, out.String())
		}
	}
}
