package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/telemetry"
)

// taskRun lets the stand-in act on the task: record how it was started, solve
// it when told to, and hang on its third start.
func taskRun(notes, name string, has func(string) bool) {
	args := fmt.Sprintf("model=%s effort=%s tools=%s path=%s settings=%s", arg("--model"), arg("--effort"), arg("--tools"),
		strings.SplitN(os.Getenv("PATH"), string(os.PathListSeparator), 2)[0], arg("--settings"))
	if i := slices.Index(os.Args, "--allowedTools"); i >= 0 {
		args += " rules=" + strings.Join(os.Args[i+1:], "|")
	}
	_ = os.WriteFile(filepath.Join(notes, "args-"+name), []byte(args), 0o600)
	if source := os.Getenv("TELEMETRYBENCH_SOLUTION"); source != "" && !has("unsolved") {
		raw, err := os.ReadFile(source)
		if err == nil {
			err = os.WriteFile("ranges.go", raw, 0o600)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	started, _ := filepath.Glob(filepath.Join(notes, "s-*"))
	if has("hang-third") && len(started) == 3 || has("hang") {
		_ = os.WriteFile(filepath.Join(notes, "hanging"), []byte(strconv.Itoa(os.Getpid())), 0o600)
		time.Sleep(time.Minute)
	}
}

func taskEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	solution, err := filepath.Abs(filepath.Join("testdata", "solution", "ranges.go"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEMETRYBENCH_TASK", "1")
	t.Setenv("TELEMETRYBENCH_SOLUTION", solution)
	return e
}

func (e env) run(ctx context.Context, t *testing.T, args ...string) (string, []telemetry.Run, error) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "out")
	var out bytes.Buffer
	err := run(ctx, append([]string{"run", "--claude", e.claude, "--out", dir}, args...), &out)
	runs, rerr := telemetry.ReadRuns(filepath.Join(dir, "runs.jsonl"))
	if rerr != nil && !os.IsNotExist(rerr) {
		t.Fatal(rerr)
	}
	return out.String(), runs, err
}

// S15: alternating runs, one full line each, judged by the hidden test; the
// result is accepted by compare.
func TestRunAlternates(t *testing.T) {
	e := taskEnv(t)
	bin := t.TempDir()
	extra := filepath.Join(t.TempDir(), "b.json")
	if err := os.WriteFile(extra, []byte(`{"env":{"X":"1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	out, runs, err := e.run(ctx, t, "--version", "name=a", "--version", "name=b,model=sonnet,effort=low,path="+bin+",settings="+extra)
	if err != nil || len(runs) != 10 {
		t.Fatalf("%v %d\n%s", err, len(runs), out)
	}
	var order []string
	for _, r := range runs {
		order = append(order, r.Version)
		if r.SessionID == "" || r.Task != "merge-ranges" || r.ClaudeVersion != "9.9.9" || r.Ended != "ok" || !r.Passed || len(r.Models) == 0 {
			t.Fatalf("%+v\n%s", r, out)
		}
	}
	if got := strings.Join(order, ""); got != "ababababab" {
		t.Fatalf("order %s", got)
	}
	if runs[1].Model != "sonnet" || runs[1].Effort != "low" || runs[0].Model != "haiku" || runs[0].Effort != "medium" {
		t.Fatalf("%+v %+v", runs[0], runs[1])
	}
	raw, err := os.ReadFile(filepath.Join(e.notes, "args-s-"+runs[1].SessionID))
	if err != nil || !strings.Contains(string(raw), "model=sonnet effort=low tools=Bash,Read,Edit,Write,Glob,Grep path="+bin+" settings="+extra) {
		t.Fatalf("%v %s", err, raw)
	}
	// Each rule is its own argument.
	if !strings.Contains(string(raw), "rules=Read|Edit|Write|Glob|Grep|Bash(go test *)|Bash(go build *)|Bash(go vet *)|Bash(gofmt *)") {
		t.Fatalf("%s", raw)
	}
	for _, s := range e.starts(t) {
		if s != "session= advisorOff=1 sub=" {
			t.Errorf("environment %q", s)
		}
	}
	calOut, cal, err := e.run(ctx, t, "--version", "name=a")
	if err != nil || len(cal) != 5 {
		t.Fatalf("%v\n%s", err, calOut)
	}
	// The stand-in reports the same model for both, so compare can judge them.
	got, err := telemetry.Compare(e.store, cal, runs, "a", "b")
	if err != nil || got.Verdict != telemetry.NoDifference {
		t.Fatalf("%v %+v", err, got)
	}
}

// S15: a run that does not solve the task, and one that times out.
func TestRunFailures(t *testing.T) {
	e := taskEnv(t)
	t.Setenv(behave, "unsolved")
	out, runs, err := e.run(context.Background(), t, "--version", "name=a", "--runs", "1")
	if err != nil || len(runs) != 1 || runs[0].Passed || runs[0].Ended != "ok" {
		t.Fatalf("%v %+v\n%s", err, runs, out)
	}
	short := writeTask(t, `{"name":"slow","prompt":"p.md","check":["go","version"],"timeout_seconds":2}`)
	t.Setenv(behave, "hang no-utilization")
	out, runs, err = e.run(context.Background(), t, "--version", "name=a", "--runs", "1", "--task", short)
	if err != nil || len(runs) != 1 || runs[0].Ended != "timeout" || runs[0].Passed || runs[0].Models != nil || runs[0].SessionID == "" {
		t.Fatalf("%v %+v\n%s", err, runs, out)
	}
}

func writeTask(t *testing.T, definition string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"task.json": definition, "p.md": "do it", "start/data.txt": "x"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// S17: a receiver gone after a run marks that line and ends the bench.
func TestRunReceiverLost(t *testing.T) {
	e := taskEnv(t)
	t.Setenv(behave, "kill-receiver")
	out, runs, err := e.run(context.Background(), t, "--version", "name=a", "--runs", "2")
	if err == nil || len(runs) != 1 || runs[0].Ended != "error" || runs[0].Passed {
		t.Fatalf("%v %+v\n%s", err, runs, out)
	}
}

// S18: interrupting keeps finished lines, ends started processes and leaves the
// settings alone.
func TestRunInterrupted(t *testing.T) {
	e := taskEnv(t)
	t.Setenv(behave, "hang-third")
	before, err := os.ReadFile(e.settings)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	marker := filepath.Join(e.notes, "hanging")
	go func() {
		for ctx.Err() == nil {
			if raw, err := os.ReadFile(marker); err == nil && len(raw) > 0 {
				cancel()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	start := time.Now()
	out, runs, err := e.run(ctx, t, "--version", "name=a", "--version", "name=b")
	if err == nil || !strings.Contains(err.Error(), "interrupted") || len(runs) != 2 || time.Since(start) > 40*time.Second {
		t.Fatalf("%v %d\n%s", err, len(runs), out)
	}
	if after, _ := os.ReadFile(e.settings); !bytes.Equal(before, after) {
		t.Error("user settings changed")
	}
	if runtime.GOOS == "windows" {
		return
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(raw))
	if processAlive(pid) {
		t.Errorf("process %d is still running", pid)
	}
}

func TestRunRefused(t *testing.T) {
	e := taskEnv(t)
	bad := writeTask(t, `{"name":"x"}`)
	for want, args := range map[string][]string{
		"once (calibration) or twice": {},
		"--runs":                      {"--version", "name=a", "--runs", "0"},
		"needs name":                  {"--version", "model=x"},
		"given twice":                 {"--version", "name=a", "--version", "name=a"},
		"not a directory":             {"--version", "name=a,path=/nonexistent-dir"},
		"needs name, prompt":          {"--version", "name=a", "--task", bad},
	} {
		out, runs, err := e.run(context.Background(), t, args...)
		if err == nil || !strings.Contains(err.Error()+out, want) || runs != nil {
			t.Errorf("%s: %v\n%s", want, err, out)
		}
	}
	if n := len(e.starts(t)); n != 0 {
		t.Fatalf("started %d runs", n)
	}
}

// The shipped task fails as delivered and passes with the reference solution.
func TestRunShippedTask(t *testing.T) {
	task, err := loadTask("")
	if err != nil {
		t.Fatal(err)
	}
	for _, solved := range []bool{false, true} {
		out := t.TempDir()
		work := filepath.Join(out, "work")
		if err := task.copyTree("start", work); err != nil {
			t.Fatal(err)
		}
		if solved {
			raw, err := os.ReadFile(filepath.Join("testdata", "solution", "ranges.go"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(work, "ranges.go"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		passed, err := task.judge(context.Background(), work, out)
		if err != nil || passed != solved {
			log, _ := os.ReadFile(filepath.Join(out, "check.log"))
			t.Fatalf("solved %t: passed %t, %v\n%s", solved, passed, err, log)
		}
		// The hidden test never reaches the run's own directory.
		var names []string
		_ = fs.WalkDir(os.DirFS(work), ".", func(p string, d fs.DirEntry, _ error) error { names = append(names, p); return nil })
		if slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, "hidden") }) {
			t.Fatal(names)
		}
	}
}
