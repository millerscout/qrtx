package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/millerscout/qrtx"
)

var routeTaskDir = filepath.Join("testdata", "route-task")

const routeSolutionDir = "testdata/route-solution"

// copyStart writes the task's start files, with the solution when asked.
func copyStart(t *testing.T, solved bool) (task, string) {
	t.Helper()
	tk, err := loadTask(routeTaskDir)
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(t.TempDir(), "work")
	if err := tk.copyTree("start", work); err != nil {
		t.Fatal(err)
	}
	if solved {
		if err := copyOverlay(routeSolutionDir, work); err != nil {
			t.Fatal(err)
		}
	}
	return tk, work
}

// S5: the start holds one change with two accepted phases that both route
// standard, uses no private name, and can be finished once solved and ticked.
func TestRouteTaskStart(t *testing.T) {
	_, work := copyStart(t, true)
	report, err := qrtx.RouteChange(work, "tally")
	if err != nil || len(report.Phases) != 2 {
		t.Fatalf("%v %+v", err, report)
	}
	for _, p := range report.Phases {
		if p.Status != "accepted" || p.Tier != "standard" || p.Source != "rules" || p.ID == "" {
			t.Errorf("%+v", p)
		}
	}
	private := regexp.MustCompile(`(?i)aurora|leadhype|mimile|/Users/|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-`)
	_ = filepath.WalkDir(routeTaskDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if raw, _ := os.ReadFile(p); private.Match(raw) {
				t.Errorf("%s holds a private name, a path or a session id", p)
			}
		}
		return nil
	})
	phases, _ := filepath.Glob(filepath.Join(work, "sdd", "changes", "tally", "phases", "*.md"))
	if len(phases) != 2 {
		t.Fatal(phases)
	}
	for _, p := range phases {
		raw, _ := os.ReadFile(p)
		if err := os.WriteFile(p, bytes.ReplaceAll(raw, []byte("- [ ]"), []byte("- [x]")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := qrtx.FinishApply(work, "tally", &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

// S1, S5: the two folders differ only in routing.enabled, and after a run of
// each side the work folder reports that side.
func TestRouteTaskSides(t *testing.T) {
	off, _ := os.ReadFile(filepath.Join(routeTaskDir, "versions", "off", ".sdd.yaml"))
	on, _ := os.ReadFile(filepath.Join(routeTaskDir, "versions", "on", ".sdd.yaml"))
	if string(off) == string(on) || strings.Replace(string(off), "enabled: false", "enabled: true", 1) != string(on) {
		t.Fatalf("%q %q", off, on)
	}
	e := taskEnv(t)
	solution, err := filepath.Abs(routeSolutionDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEMETRYBENCH_SOLUTION", solution)
	dir := filepath.Join(t.TempDir(), "out")
	var out bytes.Buffer
	args := []string{"run", "--claude", e.claude, "--out", dir, "--task", routeTaskDir, "--runs", "2",
		"--version", "name=off,model=opus,files=" + filepath.Join(routeTaskDir, "versions", "off"),
		"--version", "name=on,model=opus,files=" + filepath.Join(routeTaskDir, "versions", "on")}
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, c := range []struct {
		run     string
		enabled bool
	}{{"off-1", false}, {"on-1", true}, {"off-2", false}, {"on-2", true}} {
		report, err := qrtx.RouteChange(filepath.Join(dir, c.run, "work"), "tally")
		if err != nil || !report.Configured || report.Enabled != c.enabled || len(report.Phases) != 2 {
			t.Fatalf("%s: %v %+v", c.run, err, report)
		}
		for _, p := range report.Phases {
			if p.Tier != "standard" || p.Model != "sonnet" {
				t.Errorf("%s: %+v", c.run, p)
			}
		}
	}
	if !strings.Contains(out.String(), "off-1: ended ok, passed true") || !strings.Contains(out.String(), "on-2: ended ok, passed true") {
		t.Fatalf("%s", out.String())
	}
}

// S5: every command the manifest and phase files name has an allowed rule, the
// tools and rules include Agent, and the prompt names the skill and bars
// unrelated subagents.
func TestRouteTaskAllowed(t *testing.T) {
	tk, err := loadTask(routeTaskDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]string{tk.Tools, tk.Allowed} {
		if !slices.Contains(list, "Agent") {
			t.Errorf("no Agent in %v", list)
		}
	}
	if !slices.Contains(tk.Allowed, "Bash(qrtx *)") || tk.Timeout != 900 {
		t.Errorf("%v %d", tk.Allowed, tk.Timeout)
	}
	for _, want := range []string{".claude/skills/sdd-apply/SKILL.md", "no subagent", "Do not commit"} {
		if !strings.Contains(tk.prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	code := regexp.MustCompile("`([^`]+)`")
	var commands []string
	_ = filepath.WalkDir(filepath.Join(routeTaskDir, "start", "sdd"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		raw, _ := os.ReadFile(p)
		for _, m := range code.FindAllStringSubmatch(string(raw), -1) {
			if strings.HasPrefix(m[1], "go ") || strings.HasPrefix(m[1], "qrtx ") || strings.HasPrefix(m[1], "gofmt ") {
				commands = append(commands, m[1])
			}
		}
		return nil
	})
	if len(commands) < 3 {
		t.Fatalf("found %v", commands)
	}
	for _, c := range commands {
		ok := false
		for _, rule := range tk.Allowed {
			if prefix, found := strings.CutSuffix(strings.TrimPrefix(rule, "Bash("), " *)"); found && strings.HasPrefix(c, prefix+" ") {
				ok = true
			}
		}
		if !ok {
			t.Errorf("no allowed rule for %q", c)
		}
	}
	// The commands the skill itself runs.
	for _, c := range []string{"qrtx change status --change tally", "qrtx change route --change tally --json", "qrtx change finish-apply --change tally", "qrtx sync claim tally/1.1"} {
		if !slices.ContainsFunc(tk.Allowed, func(r string) bool { return r == "Bash(qrtx *)" }) || !strings.HasPrefix(c, "qrtx ") {
			t.Errorf("%q", c)
		}
	}
}

// S7: the task carries the shipped skill text.
func TestRouteTaskSkillCopy(t *testing.T) {
	shippedText, err := os.ReadFile(filepath.Join("..", "..", "skills", "sdd-apply", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join(routeTaskDir, "start", ".claude", "skills", "sdd-apply", "SKILL.md"))
	if err != nil || !bytes.Equal(shippedText, copied) {
		t.Fatalf("the task's sdd-apply differs from skills/sdd-apply/SKILL.md (%v); copy it again", err)
	}
}

// S6: the check fails on the untouched start and passes on the solution, also
// beside an extra test file that does not compile.
func TestRouteTaskCheck(t *testing.T) {
	for _, c := range []struct {
		name         string
		solved, junk bool
		want         bool
	}{{"start", false, false, false}, {"solution", true, false, true}, {"solution beside a broken test", true, true, true}} {
		tk, work := copyStart(t, c.solved)
		if c.junk {
			if err := os.WriteFile(filepath.Join(work, "extra_test.go"), []byte("package tally\nfunc ("), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out := t.TempDir()
		passed, err := tk.judge(context.Background(), work, out)
		if err != nil || passed != c.want {
			log, _ := os.ReadFile(filepath.Join(out, "check.log"))
			t.Fatalf("%s: passed %t, %v\n%s", c.name, passed, err, log)
		}
	}
}
