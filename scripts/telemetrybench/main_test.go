package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

const (
	standIn = "TELEMETRYBENCH_STANDIN" // directory the stand-in notes its starts in
	behave  = "TELEMETRYBENCH_BEHAVE"  // space-separated faults
)

// The test binary is also the receiver and a stand-in for Claude Code, so no
// test needs a sign-in or reaches the real store.
func TestMain(m *testing.M) {
	if os.Getenv(standIn) != "" {
		switch {
		case len(os.Args) > 2 && os.Args[1] == "telemetry" && os.Args[2] == "serve":
			if err := telemetry.Serve(os.Getenv(telemetry.EnvDir)); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		case len(os.Args) > 1 && os.Args[1] == "--version":
			fmt.Println("9.9.9 (stand-in)")
			os.Exit(0)
		case len(os.Args) > 1 && os.Args[1] == "-p":
			fakeClaude()
			os.Exit(0)
		}
	}
	os.Unsetenv(optIn)
	os.Exit(m.Run())
}

func arg(name string) string {
	if i := slices.Index(os.Args, name); i >= 0 && i+1 < len(os.Args) {
		return os.Args[i+1]
	}
	return ""
}

// fakeClaude stores events and prints stream output as a run would.
func fakeClaude() {
	notes, faults := os.Getenv(standIn), strings.Fields(os.Getenv(behave))
	has := func(f string) bool { return slices.Contains(faults, f) }
	store := os.Getenv("TELEMETRYBENCH_STORE")
	session := fmt.Sprintf("s-%d-%d", os.Getpid(), time.Now().UnixNano())
	if id := arg("--session-id"); id != "" {
		session = id
	}
	env := strings.Join([]string{"session=" + os.Getenv("QRTX_SESSION"), "advisorOff=" + os.Getenv("CLAUDE_CODE_DISABLE_ADVISOR_TOOL"), "sub=" + os.Getenv("CLAUDE_CODE_SUBAGENT_MODEL")}, " ")
	name := session
	if !strings.HasPrefix(name, "s-") {
		name = "s-" + name
	}
	_ = os.WriteFile(filepath.Join(notes, name), []byte(env), 0o600)
	if os.Getenv("TELEMETRYBENCH_TASK") != "" {
		taskRun(notes, name, has)
	}
	prompt := arg("-p")
	at := time.Now().UTC()
	if has("serial") && strings.Contains(prompt, "numbers") {
		if f, err := os.OpenFile(filepath.Join(notes, "first-parallel"), os.O_CREATE|os.O_EXCL, 0o600); err == nil {
			f.Close()
			at = at.Add(-time.Hour)
		}
	}
	var events []telemetry.Record
	models := map[string]map[string]int{}
	request := func(model, source, agent string) {
		seq := len(events) + 1
		events = append(events, telemetry.Record{At: at.Add(time.Duration(seq) * time.Millisecond), Name: "api_request", Attrs: map[string]any{
			"session.id": session, "event.sequence": seq, "model": model, "query_source": source, "agent.name": agent,
			"input_tokens": 1, "output_tokens": 2, "cache_read_tokens": 3, "cache_creation_tokens": 4, "cost_usd": 0.001, "duration_ms": 60000}})
		if models[model] == nil {
			models[model] = map[string]int{}
		}
		for k, v := range map[string]int{"inputTokens": 1, "outputTokens": 2, "cacheReadInputTokens": 3, "cacheCreationInputTokens": 4} {
			models[model][k] += v
		}
	}
	request("claude-haiku-x", "sdk", "")
	lost, advised := -1, false
	switch {
	case strings.Contains(prompt, "Agent tool") && !has("no-subagent"):
		request("claude-haiku-x", "agent:builtin:general-purpose", "general-purpose")
		if has("lose-subagent") {
			lost = len(events) - 1
		}
	case strings.Contains(prompt, "advisor") && !has("no-advisor") && !has("advisor-unstored"):
		advised = true
	case strings.Contains(prompt, "qrtx change status"):
		slug := strings.Fields(prompt[strings.Index(prompt, "--change ")+len("--change "):])[0]
		slug = strings.TrimSuffix(slug, "`")
		cwd, _ := os.Getwd()
		id := session
		if has("other-session") {
			id = "inherited"
		}
		_ = telemetry.RecordCommand(store, telemetry.Command{At: at, Command: "change status", Project: qrtx.ProjectID(cwd), Change: slug, Session: id})
		request("claude-haiku-x", "sdk", "")
	}
	if lost >= 0 {
		events = slices.Delete(events, lost, lost+1)
	}
	if err := telemetry.Append(store, "events", at, events); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var metrics []telemetry.Record
	point := func(name, model, kind string, v float64) {
		metrics = append(metrics, telemetry.Record{At: at, Name: name, Value: &v, Attrs: map[string]any{"session.id": session, "model": model, "type": kind}})
	}
	for _, e := range events {
		model := e.Attrs["model"].(string)
		for kind, attr := range map[string]string{"input": "input_tokens", "output": "output_tokens", "cacheRead": "cache_read_tokens", "cacheCreation": "cache_creation_tokens"} {
			point("claude_code.token.usage", model, kind, float64(e.Attrs[attr].(int)))
		}
		point("claude_code.cost.usage", model, "", e.Attrs["cost_usd"].(float64))
	}
	// An advisor shows up in the metrics and the result, with no request event.
	if advised {
		point("claude_code.token.usage", "claude-opus-x", "input", 7)
		point("claude_code.cost.usage", "claude-opus-x", "", 0.001)
		models["claude-opus-x"] = map[string]int{"inputTokens": 7}
	}
	if err := telemetry.Append(store, "metrics", at, metrics); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if has("kill-receiver") {
		_, _ = telemetry.Stop(store)
	}
	out := json.NewEncoder(os.Stdout)
	called := func(name string) {
		_ = out.Encode(map[string]any{"type": "assistant", "session_id": session, "message": map[string]any{
			"content": []any{map[string]any{"type": "tool_use", "id": name + "-1", "name": name}}}})
	}
	if strings.Contains(prompt, "Agent tool") && !has("no-subagent") {
		called("Agent")
	}
	if strings.Contains(prompt, "advisor") && !has("no-advisor") || has("advisor-unstored") && strings.Contains(prompt, "advisor") {
		called("advisor")
	}
	if !has("no-utilization") {
		u := 0.1
		for _, f := range faults {
			if v, ok := strings.CutPrefix(f, "utilization="); ok {
				u, _ = strconv.ParseFloat(v, 64)
			}
		}
		_ = out.Encode(map[string]any{"type": "rate_limit_event", "session_id": session,
			"rate_limit_info": map[string]any{"unifiedWindows": map[string]any{"five_hour": map[string]any{"utilization": u}}}})
	}
	_ = out.Encode(map[string]any{"type": "result", "session_id": session, "is_error": has("error"), "total_cost_usd": 0.001, "modelUsage": models})
}

type env struct{ store, settings, notes, claude, port string }

// newEnv enables telemetry in temporary directories and opts in.
func newEnv(t *testing.T) env {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "OTEL_") || k == "CLAUDE_CODE_ENABLE_TELEMETRY" {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	config := t.TempDir()
	e := env{store: filepath.Join(t.TempDir(), "store"), settings: filepath.Join(config, "settings.json"), notes: t.TempDir(), claude: exe, port: strconv.Itoa(port)}
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	t.Setenv(telemetry.EnvDir, e.store)
	t.Setenv("TELEMETRYBENCH_STORE", e.store)
	t.Setenv(standIn, e.notes)
	t.Setenv(behave, "")
	t.Setenv(optIn, "1")
	oldServe, oldWait := telemetry.ServeCommand, matchWait
	telemetry.ServeCommand = func() (string, []string, error) { return exe, []string{"telemetry", "serve"}, nil }
	matchWait = 300 * time.Millisecond
	t.Cleanup(func() {
		_, _ = telemetry.Stop(e.store)
		telemetry.ServeCommand, matchWait = oldServe, oldWait
	})
	if _, err := telemetry.Enable(e.store, e.settings, "qrtx telemetry start --hook", port); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e env) smoke(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	args = append([]string{"smoke", "--claude", e.claude, "--out", filepath.Join(t.TempDir(), "out")}, args...)
	err := run(context.Background(), args, &out)
	return out.String(), err
}

// starts returns what each started stand-in saw of the environment.
func (e env) starts(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(e.notes, "s-*"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		out = append(out, string(raw))
	}
	return out
}

// S12: without the opt-in nothing is started.
func TestOptIn(t *testing.T) {
	e := newEnv(t)
	for _, value := range []string{"", "0", "true"} {
		t.Setenv(optIn, value)
		for _, command := range []string{"smoke", "run"} {
			var out bytes.Buffer
			err := run(context.Background(), []string{command, "--claude", e.claude}, &out)
			if err == nil || !strings.Contains(err.Error(), optIn+"=1") {
				t.Errorf("%s with %q: %v", command, value, err)
			}
		}
	}
	if got := e.starts(t); len(got) != 0 {
		t.Fatalf("started %d runs", len(got))
	}
}

// S16, S17: nothing starts when the setup cannot be trusted.
func TestPreconditions(t *testing.T) {
	refused := func(t *testing.T, e env, want string, args ...string) {
		t.Helper()
		out, err := e.smoke(t, args...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v\n%s", want, err, out)
		}
		if n := len(e.starts(t)); n != 0 {
			t.Errorf("started %d runs", n)
		}
	}
	t.Run("output exists", func(t *testing.T) {
		refused(t, newEnv(t), "already exists", "--out", t.TempDir())
	})
	t.Run("output in a repository", func(t *testing.T) {
		e := newEnv(t)
		refused(t, e, "inside a git repository", "--out", "new-output")
		if _, err := os.Stat("new-output"); err == nil {
			t.Error("created it")
		}
	})
	t.Run("telemetry off", func(t *testing.T) {
		e := newEnv(t)
		_, _ = telemetry.Stop(e.store)
		if err := os.WriteFile(e.settings, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		refused(t, e, "not enabled")
	})
	t.Run("foreign listener", func(t *testing.T) {
		e := newEnv(t)
		if _, err := telemetry.Stop(e.store); err != nil {
			t.Fatal(err)
		}
		l, err := net.Listen("tcp", "127.0.0.1:"+e.port)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		refused(t, e, "held by another program")
	})
	for name, body := range map[string]string{
		"OTEL_LOGS_EXPORTER": `{"env":{"OTEL_LOGS_EXPORTER":"none"}}`,
		telemetry.EnvDir:     `{"env":{"QRTX_TELEMETRY_DIR":"/x"}}`,
		"disables hooks":     `{"disableAllHooks":true}`,
	} {
		t.Run("settings "+name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "extra.json")
			if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			refused(t, newEnv(t), name, "--settings", file)
		})
	}
}

// S17: the first start is unguarded; later ones need a report under the limit.
func TestStop(t *testing.T) {
	for _, c := range []struct{ faults, want string }{
		{"utilization=0.70", "at or above the limit"},
		{"no-utilization", "reported no utilization"},
		{"kill-receiver", "after the run"},
	} {
		t.Run(c.faults, func(t *testing.T) {
			e := newEnv(t)
			t.Setenv(behave, c.faults)
			out, err := e.smoke(t)
			if err == nil || !strings.Contains(out, c.want) || !strings.Contains(out, "change: not run") {
				t.Fatalf("%v\n%s", err, out)
			}
			if n := len(e.starts(t)); n != 1 {
				t.Fatalf("started %d runs", n)
			}
		})
	}
}

// S13, S14: all checks pass on a faithful run, with a clean environment.
func TestSmokePasses(t *testing.T) {
	e := newEnv(t)
	t.Setenv("QRTX_SESSION", "calling-session")
	t.Setenv("CLAUDE_CODE_SUBAGENT_MODEL", "x")
	before, err := os.ReadFile(e.settings)
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.smoke(t)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"plain: pass", "subagent: pass", "parallel: pass", "change: pass", "row stays in the store", "advisor: not run"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	starts := e.starts(t)
	if len(starts) != 5 {
		t.Fatalf("started %d runs", len(starts))
	}
	for _, s := range starts {
		if s != "session= advisorOff=1 sub=" {
			t.Errorf("environment %q", s)
		}
	}
	if after, _ := os.ReadFile(e.settings); !bytes.Equal(before, after) {
		t.Error("user settings changed")
	}
	out, err = e.smoke(t, "--advisor")
	if err != nil || !strings.Contains(out, "advisor: pass") || !slices.Contains(e.starts(t), "session= advisorOff= sub=") {
		t.Fatalf("advisor: %v\n%s", err, out)
	}
}

// S13, S14: each fault fails its own check only.
func TestSmokeFaults(t *testing.T) {
	for _, c := range []struct{ fault, check, reason string }{
		{"lose-subagent", "subagent", "stored input/output"},
		{"no-subagent", "subagent", "Agent tool was never called"},
		{"serial", "parallel", "did not overlap"},
		{"other-session", "change", "no command record"},
		{"no-advisor", "advisor", "advisor was never called"},
		{"advisor-unstored", "advisor", "advisor was called 1 time(s), but no usage"},
	} {
		t.Run(c.fault, func(t *testing.T) {
			e := newEnv(t)
			t.Setenv(behave, c.fault)
			out, err := e.smoke(t, "--advisor")
			if err == nil || !strings.Contains(out, c.check+": fail") || !strings.Contains(out, c.reason) {
				t.Fatalf("%v\n%s", err, out)
			}
			if got := strings.Count(out, ": pass"); got != 4 {
				t.Fatalf("%d checks passed\n%s", got, out)
			}
		})
	}
}

func TestSmokeErroredRun(t *testing.T) {
	e := newEnv(t)
	t.Setenv(behave, "error")
	out, err := e.smoke(t)
	if err == nil || !strings.Contains(out, "plain: fail (run ended: error)") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// The output directory is resolved, so project ids match the ones qrtx records.
func TestSmokeOutputResolved(t *testing.T) {
	parent := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(parent, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	dir, err := newDir(filepath.Join(link, "out"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(parent, "out"))
	if err != nil || dir != want {
		t.Fatalf("%q, want %q (%v)", dir, want, err)
	}
}
