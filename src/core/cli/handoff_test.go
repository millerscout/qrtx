package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

const handoffTasks = "- [x] 1.1 First done\n- [x] 1.2 Second done\n- [ ] 1.3 Third open\n- [ ] 1.4 Fourth open\n- [ ] 1.5 Fifth open\n"

// handoffProject makes a git project on branch b with one change, demo, that
// has five tasks (two ticked), everything committed, and then one modified
// tracked file. With phased, the tasks sit in phases/01-x.md.
func handoffProject(t *testing.T, phased bool) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv("QRTX_SESSION", "sess-1")
	// The suite may run inside the desktop app, which would add the in-app block.
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "")
	// Nor may the suite's own Orca session add the Orca block.
	t.Setenv("ORCA_AGENT_SESSION_ID", "")
	gitInit(t, root)
	gitIn(t, root, "checkout", "-q", "-b", "b")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "change", "new", "demo"); err != nil {
		t.Fatal(err)
	}
	setHandoffTasks(t, root, "demo", phased)
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func setHandoffTasks(t *testing.T, root, slug string, phased bool) {
	t.Helper()
	dir := filepath.Join(root, "sdd", "changes", slug)
	path := filepath.Join(dir, "change.sdd.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const stub = "- [ ] 1.1 First implementation task\n"
	if !strings.Contains(string(raw), stub) {
		t.Fatalf("scaffold has no stub task:\n%s", raw)
	}
	tasks := handoffTasks
	if phased {
		tasks = "### Phase x\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01-x.md\"}\n"
		if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "phases", "01-x.md"), []byte("# Phase x\n\n"+handoffTasks), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), stub, tasks, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func handoffPath(root, slug string) string {
	return filepath.Join(root, "sdd", "changes", slug, "handoff.md")
}

func readHandoff(t *testing.T, root, slug string) string {
	t.Helper()
	raw, err := os.ReadFile(handoffPath(root, slug))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// section returns the text of one "## <name>" section of a handoff file.
func section(text, name string) string {
	_, rest, ok := strings.Cut(text, "## "+name+"\n")
	if !ok {
		return ""
	}
	if i := strings.Index(rest, "\n## "); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

// noAgentCLIs leaves only git on PATH and points the Orca bundle path at a
// missing file, so no agent CLI can be found.
func noAgentCLIs(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	t.Setenv("PATH", bin)
	prev := qrtx.OrcaBundleCLI
	qrtx.OrcaBundleCLI = filepath.Join(bin, "missing-orca")
	t.Cleanup(func() { qrtx.OrcaBundleCLI = prev })
}

// S15: archive drops the handoff only when the archive goes through.
func TestArchiveDropsHandoff(t *testing.T) {
	const line = "start the next change in a new session"
	archived := func(root string) string {
		m, _ := filepath.Glob(filepath.Join(root, "sdd", "changes", "archive", "*-demo"))
		if len(m) != 1 {
			t.Fatalf("archived folder not found: %v", m)
		}
		return m[0]
	}

	t.Run("with a handoff", func(t *testing.T) {
		root, dir := docsArchiveRepo(t, false)
		writeFile(t, filepath.Join(dir, qrtx.HandoffFile), "## Notes\n\nkeep going\n")
		out, _ := mustRun(t, "change", "archive", "demo")
		if exists(filepath.Join(archived(root), qrtx.HandoffFile)) {
			t.Fatal("handoff.md was archived")
		}
		if !exists(filepath.Join(archived(root), "change.sdd.md")) || !strings.Contains(out, line) {
			t.Fatalf("out=%q", out)
		}
	})

	t.Run("without a handoff", func(t *testing.T) {
		root, _ := docsArchiveRepo(t, false)
		out, _ := mustRun(t, "change", "archive", "demo")
		if !exists(filepath.Join(archived(root), "change.sdd.md")) || !strings.Contains(out, "archived sdd/changes/demo") || !strings.Contains(out, line) {
			t.Fatalf("out=%q", out)
		}
	})

	t.Run("refused archive keeps it", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv(qrtx.EnvRepo, root)
		dir := mirrorPlanFile(t, root, "demo")
		writeFile(t, filepath.Join(dir, qrtx.HandoffFile), "## Notes\n\nkeep going\n")
		out, _, err := run(t, "change", "archive", "demo")
		if err == nil {
			t.Fatal("an unfinished change was archived")
		}
		if !exists(filepath.Join(dir, qrtx.HandoffFile)) || strings.Contains(out, line) {
			t.Fatalf("handoff lost or line printed on a refused archive: %q", out)
		}
	})
}

// session-flow-fixes S13: the brief of a child tells it to wait inside its turn.
func TestHandoffChildBriefWaits(t *testing.T) {
	root := handoffProject(t, false)
	noAgentCLIs(t)
	write(t, filepath.Join(root, qrtx.RepoConfigFile), "handoff_in_app: true\n")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
	for role, ends := range map[string]string{
		"build":    "End your turn only with PHASE DONE, CONTEXT FULL, BUILT, the PR link or a question.",
		"validate": "End your turn only with CONTEXT FULL, the PR link or a question.",
	} {
		out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--role", role, "--delegate")
		for _, want := range []string{
			"Do not end your turn to wait for a long run or a reviewer: keep it in the background, work on, and once nothing else is left wait for it in the same turn, at most 10 minutes per wait, again while it still runs.",
			ends,
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: the brief lacks %q:\n%s", role, want, out)
			}
		}
	}
}

func TestChangeHandoff(t *testing.T) {
	t.Run("content", func(t *testing.T) {
		for _, phased := range []bool{false, true} {
			root := handoffProject(t, phased)
			out, _, err := run(t, "change", "handoff")
			if err != nil {
				t.Fatalf("phased=%v: %v", phased, err)
			}
			if !strings.Contains(out, "sdd/changes/demo/handoff.md") {
				t.Fatalf("output names no path: %q", out)
			}
			got := readHandoff(t, root, "demo")
			sha := gitIn(t, root, "rev-parse", "--short", "HEAD")
			for _, want := range []string{"demo", time.Now().Format("2006-01-02"), "sess-1", "Branch: b", sha, root} {
				if !strings.Contains(got, want) {
					t.Fatalf("phased=%v: handoff lacks %q:\n%s", phased, want, got)
				}
			}
			open := section(got, "Open tasks")
			for _, want := range []string{"1.3 Third open", "1.4 Fourth open", "1.5 Fifth open"} {
				if !strings.Contains(open, want) {
					t.Fatalf("phased=%v: open tasks lack %q:\n%s", phased, want, open)
				}
			}
			if strings.Contains(open, "First done") || strings.Contains(open, "Second done") {
				t.Fatalf("phased=%v: ticked task listed as open:\n%s", phased, open)
			}
			if un := section(got, "Uncommitted files"); !strings.Contains(un, "a.txt") {
				t.Fatalf("uncommitted lacks a.txt:\n%s", un)
			}
			if !strings.HasSuffix(got, "## Notes\n") {
				t.Fatalf("Notes is not empty and last:\n%s", got)
			}
		}
	})

	t.Run("unreadable file is kept", func(t *testing.T) { // handoff-refresh S5
		if runtime.GOOS == "windows" || os.Getuid() == 0 {
			t.Skip("permissions do not stop a read here")
		}
		root := handoffProject(t, false)
		path := handoffPath(root, "demo")
		if err := os.WriteFile(path, []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
		if _, _, err := run(t, "change", "handoff"); err == nil {
			t.Fatal("no error")
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if got := readHandoff(t, root, "demo"); got != "keep\n" {
			t.Fatalf("file: %q", got)
		}
	})

	t.Run("long lists are cut", func(t *testing.T) { // minimal-handoff S1
		for _, phased := range []bool{false, true} {
			root := handoffProject(t, phased)
			path := filepath.Join(root, "sdd", "changes", "demo", "change.sdd.md")
			where := "in change.sdd.md"
			if phased {
				path = filepath.Join(root, "sdd", "changes", "demo", "phases", "01-x.md")
				where = "in the phase files"
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// 14 tasks are open in all. 3 are already, and in a change without
			// phases 2 Validate lines too. The first two added are at and past
			// the length limit, in multibyte runes.
			exact := "1.6 " + strings.Repeat("é", 116)
			long := "1.7 " + strings.Repeat("é", 117)
			extra := "- [ ] " + exact + "\n- [ ] " + long + "\n"
			last := 14
			if phased {
				last = 16
			}
			for i := 8; i <= last; i++ {
				extra += fmt.Sprintf("- [ ] 1.%d More\n", i)
			}
			// The long tasks go first, so that they are among those listed.
			writeFile(t, path, strings.Replace(string(raw), "- [ ] 1.3 Third open\n", extra+"- [ ] 1.3 Third open\n", 1))
			// a.txt is modified already: add 24 untracked files.
			for i := 0; i < 24; i++ {
				writeFile(t, filepath.Join(root, fmt.Sprintf("f%02d.txt", i)), "x\n")
			}
			gitIn(t, root, "add", "f00.txt")
			if _, _, err := run(t, "change", "handoff"); err != nil {
				t.Fatal(err)
			}
			got := readHandoff(t, root, "demo")
			open := strings.Split(strings.TrimSpace(section(got, "Open tasks")), "\n")
			if len(open) != 11 || open[10] != "… and 4 more "+where {
				t.Fatalf("open tasks:\n%s", strings.Join(open, "\n"))
			}
			if open[0] != "- "+exact {
				t.Fatalf("a task of 120 characters was cut: %q", open[0])
			}
			if want := "- " + string([]rune(long)[:119]) + "…"; open[1] != want {
				t.Fatalf("a task of 121 characters: %q", open[1])
			}
			files := strings.Split(strings.Trim(section(got, "Uncommitted files"), "\n"), "\n")
			// 24 new files, a.txt and the edited task file are 26.
			if len(files) != 11 || files[10] != "… and 16 more: run git status" {
				t.Fatalf("uncommitted files:\n%s", strings.Join(files, "\n"))
			}
		}
	})

	t.Run("long notes warn and are kept", func(t *testing.T) { // minimal-handoff S2, S3, S4, S6
		root := handoffProject(t, false)
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		head := readHandoff(t, root, "demo")
		for _, n := range []int{20, 21, 40} {
			// Blank lines do not count.
			notes := strings.Repeat("\nnote\n", n)
			writeFile(t, handoffPath(root, "demo"), head+notes)
			warning := ""
			if n > 20 {
				warning = fmt.Sprintf("warning: Notes are %d lines; keep them under 20\n", n)
			}
			for _, args := range [][]string{{"change", "handoff"}, {"change", "handoff", "--json"}} {
				out, errOut, err := run(t, args...)
				if err != nil || errOut != warning {
					t.Fatalf("%d lines, %v: err=%v stderr=%q", n, args, err, errOut)
				}
				if len(args) == 3 {
					var fields map[string]any
					if err := json.Unmarshal([]byte(out), &fields); err != nil {
						t.Fatalf("%v:\n%s", err, out)
					}
					var keys []string
					for k := range fields {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					if strings.Join(keys, ",") != "launch,model,no_steps,path,prompt,slug" {
						t.Fatalf("json fields: %v", keys)
					}
				}
				got := readHandoff(t, root, "demo")
				if !strings.HasSuffix(got, "## Notes\n"+notes) {
					t.Fatalf("%d lines: notes not kept byte for byte:\n%q", n, got)
				}
				// A short change lists everything, with no "more" line.
				if section(got, "Open tasks") != section(head, "Open tasks") || section(got, "Uncommitted files") != "\n     M a.txt\n" {
					t.Fatalf("short lists changed:\n%s", got)
				}
			}
		}
	})

	t.Run("rerun keeps notes and leaves itself out", func(t *testing.T) {
		root := handoffProject(t, false)
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		const notes = "\nTried X, it failed.\n\n- next: do Y\n"
		f, err := os.OpenFile(handoffPath(root, "demo"), os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(notes)
		_ = f.Close()
		if _, _, err := run(t, "change", "tick", "--change", "demo", "1.3"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		got := readHandoff(t, root, "demo")
		if !strings.HasSuffix(got, "## Notes\n"+notes) {
			t.Fatalf("notes not kept byte for byte:\n%q", got)
		}
		open := section(got, "Open tasks")
		if strings.Contains(open, "1.3 Third open") || !strings.Contains(open, "1.4 Fourth open") || !strings.Contains(open, "1.5 Fifth open") {
			t.Fatalf("open tasks after a tick:\n%s", open)
		}
		if un := section(got, "Uncommitted files"); strings.Contains(un, "handoff.md") {
			t.Fatalf("handoff.md lists itself:\n%s", un)
		}
	})

	t.Run("notes that hold a Notes heading, and a loose heading line", func(t *testing.T) {
		root := handoffProject(t, false)
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		const notes = "first\n## Notes\ninner\nlast\n"
		path := handoffPath(root, "demo")
		if err := os.WriteFile(path, []byte(readHandoff(t, root, "demo")+notes), 0o644); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if _, _, err := run(t, "change", "handoff"); err != nil {
				t.Fatal(err)
			}
			if got := readHandoff(t, root, "demo"); !strings.HasSuffix(got, "## Uncommitted files\n\n    "+" M a.txt\n\n## Notes\n"+notes) {
				t.Fatalf("run %d: notes with an inner heading not kept:\n%q", i, got)
			}
		}
		// A heading line with trailing spaces and CRLF is still the heading.
		loose := strings.Replace(readHandoff(t, root, "demo"), "\n## Notes\nfirst", "\n## Notes  \r\nfirst", 1)
		if err := os.WriteFile(path, []byte(loose), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		got := readHandoff(t, root, "demo")
		if strings.Count(got, "## Open tasks") != 1 || !strings.HasSuffix(got, "## Notes\n"+notes) {
			t.Fatalf("loose heading not recognised:\n%q", got)
		}
	})

	t.Run("hand-written file without a Notes heading", func(t *testing.T) {
		root := handoffProject(t, false)
		if err := os.WriteFile(handoffPath(root, "demo"), []byte("free text\nsecond line\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		if got := readHandoff(t, root, "demo"); !strings.HasSuffix(got, "## Notes\n\nfree text\nsecond line\n") {
			t.Fatalf("old text not kept under Notes:\n%q", got)
		}
	})

	t.Run("failed write leaves the old file", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs a read-only directory")
		}
		root := handoffProject(t, false)
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		before := readHandoff(t, root, "demo")
		dir := filepath.Dir(handoffPath(root, "demo"))
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if _, _, err := run(t, "change", "handoff"); err == nil {
			t.Fatal("write into a read-only folder succeeded")
		}
		if after := readHandoff(t, root, "demo"); after != before {
			t.Fatalf("old file changed:\n%s", after)
		}
	})

	t.Run("detached HEAD", func(t *testing.T) {
		root := handoffProject(t, false)
		gitIn(t, root, "checkout", "-q", "--detach")
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		if got := readHandoff(t, root, "demo"); !strings.Contains(got, "Branch: (detached)") {
			t.Fatalf("branch line:\n%s", got)
		}
	})

	t.Run("launch lines for the CLIs found", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell stubs")
		}
		root := handoffProject(t, false)
		bin := t.TempDir()
		mark := filepath.Join(bin, "started")
		orcaName := "orca"
		if runtime.GOOS == "linux" {
			orcaName = "orca-ide"
		}
		for _, name := range []string{orcaName, "claude"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\ntouch "+mark+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, _, err := run(t, "change", "handoff")
		if err != nil {
			t.Fatal(err)
		}
		prompt := "read sdd/changes/demo/handoff.md first, then run /sdd-apply demo"
		for _, want := range []string{prompt, filepath.Join(bin, orcaName) + " agent launch --agent claude", "path:" + root, "claude --model", qrtx.DefaultHandoffModel + " '"} {
			if !strings.Contains(out, want) {
				t.Fatalf("output lacks %q:\n%s", want, out)
			}
		}
		if exists(mark) {
			t.Fatal("handoff started a CLI")
		}
	})

	t.Run("no CLI found", func(t *testing.T) {
		root := handoffProject(t, false)
		noAgentCLIs(t)
		out, _, err := run(t, "change", "handoff")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "sdd/changes/demo/handoff.md") || !strings.Contains(out, "/sdd-apply demo") || !strings.Contains(out, "paste it into a new session") {
			t.Fatalf("output:\n%s", out)
		}
		if strings.Contains(out, "agent launch") {
			t.Fatalf("launch line without a CLI:\n%s", out)
		}
		out, _, err = run(t, "change", "handoff", "--json")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, `"launch":[]`) && !strings.Contains(out, `"launch": []`) {
			t.Fatalf("launch is not an empty list:\n%s", out)
		}
		_ = root
	})

	t.Run("json", func(t *testing.T) {
		handoffProject(t, false)
		out, _, err := run(t, "change", "handoff", "--json")
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Path   string `json:"path"`
			Prompt string `json:"prompt"`
			Launch []struct {
				Host    string `json:"host"`
				Command string `json:"command"`
			} `json:"launch"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		if got.Path != "sdd/changes/demo/handoff.md" || !strings.Contains(got.Prompt, "/sdd-apply demo") || got.Launch == nil {
			t.Fatalf("json: %+v", got)
		}
		for _, l := range got.Launch {
			if l.Host == "" || l.Command == "" {
				t.Fatalf("launch entry: %+v", l)
			}
		}
	})

	t.Run("picking the change", func(t *testing.T) {
		root := handoffProject(t, false)
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		_, _, err := run(t, "change", "handoff")
		if err == nil || !strings.Contains(err.Error(), "demo") || !strings.Contains(err.Error(), "other") {
			t.Fatalf("two active changes, no branch match: %v", err)
		}
		for _, bad := range []string{"nope", "../demo"} {
			if _, _, err := run(t, "change", "handoff", "--change", bad); err == nil || !strings.Contains(err.Error(), "demo") {
				t.Fatalf("--change %s: %v", bad, err)
			}
		}
		if exists(handoffPath(root, "demo")) || exists(handoffPath(root, "other")) {
			t.Fatal("a refused handoff wrote a file")
		}
		gitIn(t, root, "checkout", "-q", "-b", "other")
		if _, _, err := run(t, "change", "handoff"); err != nil || !exists(handoffPath(root, "other")) {
			t.Fatalf("branch named like the change: %v", err)
		}
		if _, _, err := run(t, "change", "handoff", "--change", "demo"); err != nil || !exists(handoffPath(root, "demo")) {
			t.Fatalf("--change demo: %v", err)
		}
		if _, _, err := run(t, "change", "handoff", "--bogus"); err == nil {
			t.Fatal("unknown flag accepted")
		}
	})

	t.Run("default role output is exactly today's", func(t *testing.T) { // S3
		handoffProject(t, false)
		noAgentCLIs(t)
		want := "wrote sdd/changes/demo/handoff.md\nFill its Notes section, then start a fresh session with this prompt:\n" +
			"  Continue change demo: read sdd/changes/demo/handoff.md first, then run /sdd-apply demo.\n" +
			"Model: " + qrtx.DefaultHandoffModel + "\n" +
			"No start steps: " + noStepsToggleOff + "\n" +
			"No agent CLI found on this machine: paste it into a new session.\n"
		for _, env := range []string{"empty", "cli", "unset"} {
			switch env {
			case "cli":
				t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
			case "unset":
				prev, had := os.LookupEnv("CLAUDE_CODE_ENTRYPOINT")
				_ = os.Unsetenv("CLAUDE_CODE_ENTRYPOINT")
				t.Cleanup(func() {
					if had {
						_ = os.Setenv("CLAUDE_CODE_ENTRYPOINT", prev)
					}
				})
			}
			for _, args := range [][]string{{"change", "handoff"}, {"change", "handoff", "--role", "build"}} {
				out, _, err := run(t, args...)
				if err != nil || out != want {
					t.Fatalf("env %s, %v: err=%v out=%q", env, args, err, out)
				}
			}
		}
	})

	t.Run("roles", func(t *testing.T) { // S4, S5
		root := handoffProject(t, false)
		noAgentCLIs(t)
		out, _, err := run(t, "change", "handoff", "--role", "validate")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"sdd/changes/demo/handoff.md", "tasks are built", "qrtx change finish-apply --change demo", "/sdd-archive demo"} {
			if !strings.Contains(out, want) {
				t.Fatalf("validate prompt lacks %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "/sdd-apply") {
			t.Fatalf("validate prompt asks for apply:\n%s", out)
		}
		prompt, err := qrtx.HandoffPromptFor("demo", "validate")
		if err != nil || strings.ContainsAny(prompt, "`'\"") {
			t.Fatalf("validate prompt %q: %v", prompt, err)
		}
		// every launch line carries the validate prompt
		bin := t.TempDir()
		for _, name := range []string{"claude", "orca", "orca-ide"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, _, err = run(t, "change", "handoff", "--role", "validate", "--json")
		if err != nil {
			t.Fatal(err)
		}
		var got qrtx.Handoff
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Launch) == 0 {
			t.Fatalf("%v: %+v", err, got)
		}
		for _, l := range got.Launch {
			if !strings.Contains(l.Command, got.Prompt) {
				t.Fatalf("launch line lacks the prompt: %q", l.Command)
			}
		}
		// an unknown role fails and writes nothing
		if err := os.Remove(handoffPath(root, "demo")); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"--role", "plan"}, {"--role", ""}, {"--role"}} {
			_, _, err := run(t, append([]string{"change", "handoff"}, args...)...)
			if err == nil || !strings.Contains(err.Error(), "build") || !strings.Contains(err.Error(), "validate") {
				t.Fatalf("%v: %v", args, err)
			}
			if exists(handoffPath(root, "demo")) {
				t.Fatalf("%v wrote handoff.md", args)
			}
		}
	})

	// handoff-toggle S1, S3, S6: without handoff_in_app (unset or false) the
	// desktop app gets what any other host gets; with it on, outside the app
	// there are still no steps; --role stays accepted.
	t.Run("toggle off or outside the app", func(t *testing.T) {
		root := handoffProject(t, false)
		noAgentCLIs(t)
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "")
		plain, _, err := run(t, "change", "handoff")
		if err != nil {
			t.Fatal(err)
		}
		plainJSON, _, err := run(t, "change", "handoff", "--json")
		if err != nil {
			t.Fatal(err)
		}
		for _, cfg := range []struct{ yaml, env string }{
			{"", "claude-desktop"},
			{"handoff_in_app: false\n", "claude-desktop"},
			{"handoff_in_app: maybe\n", "claude-desktop"},
			{"handoff_in_app: true\n", ""},
			{"handoff_in_app: true\n", "cli"},
		} {
			if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(cfg.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CLAUDE_CODE_ENTRYPOINT", cfg.env)
			// The reason line differs with the cause, so it is left out of the
			// comparison; the rest is what any other host gets.
			out, _, err := run(t, "change", "handoff")
			if err != nil || dropReason(out) != dropReason(plain) || strings.Contains(out, "mcp__") {
				t.Fatalf("%+v: %v\n%s\nwant\n%s", cfg, err, out, plain)
			}
			out, _, err = run(t, "change", "handoff", "--json")
			if err != nil || dropReasonJSON(t, out) != dropReasonJSON(t, plainJSON) || strings.Contains(out, `"app"`) {
				t.Fatalf("%+v json: %v\n%s", cfg, err, out)
			}
		}
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
		if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("handoff_in_app: false\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, _, err := run(t, "change", "handoff", "--role", "validate")
		if err != nil || !strings.Contains(out, "finish-apply") || strings.Contains(out, "mcp__") {
			t.Fatalf("validate with the toggle off: %v\n%s", err, out)
		}
	})

	t.Run("in the desktop app", func(t *testing.T) { // S1, S2, S10
		root := handoffProject(t, false)
		if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("handoff_in_app: true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		noAgentCLIs(t)
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
		out, _, err := run(t, "change", "handoff")
		if err != nil {
			t.Fatal(err)
		}
		// a child reads these lines too, so none of them tells it to start anything
		head := "wrote sdd/changes/demo/handoff.md\nFill its Notes section.\nThe prompt for the next session:\n" +
			"  Continue change demo: read sdd/changes/demo/handoff.md first, then run /sdd-apply demo.\n"
		if !strings.HasPrefix(out, head) {
			t.Fatalf("path and prompt:\n%s", out)
		}
		if !strings.Contains(out, "Steps for this session, in "+root+":\n") {
			t.Fatalf("steps heading:\n%s", out)
		}
		for _, bad := range []string{"start a fresh session", "Start it yourself"} {
			if strings.Contains(out, bad) {
				t.Fatalf("in-app output holds %q:\n%s", bad, out)
			}
		}
		last := -1
		for _, want := range []string{"mcp__ccd_session__start_session", "mcp__ccd_session_mgmt__detach_session", "mcp__ccd_session_mgmt__archive_session"} {
			i := strings.Index(out, want)
			if i <= last {
				t.Fatalf("%s is missing or out of order:\n%s", want, out)
			}
			last = i
		}
		for _, want := range []string{root, "use_worktree false", "not a new worktree", "pass no cwd", "context fresh", "sdd/changes/demo/change.sdd.md", "user_asked", "own_initiative", "session_id self",
			"only after steps 1 and 2 both succeeded", "do not archive", "which step and why in one line", "do not retry", "stays open", "give the user the prompt and the launch lines", "continues in the other session"} {
			if !strings.Contains(out, want) {
				t.Fatalf("steps lack %q:\n%s", want, out)
			}
		}
		// with a CLI found the launch lines follow under a heading
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, _, err = run(t, "change", "handoff")
		if err != nil {
			t.Fatal(err)
		}
		if h, c := strings.Index(out, "for when the session could not be started"), strings.Index(out, "claude: cd "); h < 0 || c < h {
			t.Fatalf("launch lines are not under their heading:\n%s", out)
		}

		var got struct {
			Path   string `json:"path"`
			Prompt string `json:"prompt"`
			Launch []any  `json:"launch"`
			App    *struct {
				Host   string   `json:"host"`
				Folder string   `json:"folder"`
				Steps  []string `json:"steps"`
			} `json:"app"`
		}
		out, _, err = run(t, "change", "handoff", "--json")
		if err != nil || json.Unmarshal([]byte(out), &got) != nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		if got.App == nil || got.App.Host != "claude-desktop" || got.App.Folder != root || len(got.App.Steps) == 0 || got.Path == "" || got.Prompt == "" || got.Launch == nil {
			t.Fatalf("json: %+v", got)
		}
		for _, env := range []string{"", "cli"} {
			t.Setenv("CLAUDE_CODE_ENTRYPOINT", env)
			out, _, err = run(t, "change", "handoff", "--json")
			if err != nil || strings.Contains(out, `"app"`) {
				t.Fatalf("env %q: %v\n%s", env, err, out)
			}
		}
	})
}

// parent-handback S1-S7: --delegate keeps the starting session open as the
// parent; without it, and wherever there are no steps, nothing changes.
func TestChangeHandoffDelegate(t *testing.T) {
	setup := func(t *testing.T, config, env string) string {
		root := handoffProject(t, false)
		noAgentCLIs(t)
		if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", env)
		return root
	}
	steps := func(t *testing.T, args ...string) []string {
		t.Helper()
		out, _ := mustRun(t, append([]string{"change", "handoff", "--json"}, args...)...)
		var h qrtx.Handoff
		if err := json.Unmarshal([]byte(out), &h); err != nil || h.App == nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		return h.App.Steps
	}

	t.Run("delegating steps", func(t *testing.T) { // S1, S3, S4, S5
		setup(t, "handoff_in_app: true\n", "claude-desktop")
		got := strings.Join(steps(t, "--delegate"), "\n")
		for _, bad := range []string{"detach_session", "Archive this session with", "this session stays open.", "continues in the other session"} {
			if strings.Contains(got, bad) {
				t.Errorf("delegating steps hold %q:\n%s", bad, got)
			}
		}
		last := -1
		for _, want := range []string{
			// S1
			"mcp__ccd_session_mgmt__get_session and session_id self",
			"mcp__ccd_session__start_session",
			"with <parent> replaced by the id from step 1",
			// S3
			"You are a child of session <parent>, which stays open as your parent",
			"Before anything else read it with mcp__ccd_session_mgmt__get_session",
			"archived or missing, or you cannot read it, say so in one line",
			"put your questions to the user instead of messaging it",
			// S4
			"your last message starts with the PR link and then lists the follow-ups left; the app relays it to the parent",
			"Archive nothing, yourself included",
			// S1
			"Keep this session open as the parent",
		} {
			i := strings.Index(got, want)
			if i <= last {
				t.Fatalf("%q is missing or out of order:\n%s", want, got)
			}
			last = i
		}
		if strings.Count(handoffChildText(got), `"`) != 0 {
			t.Errorf("child brief holds a quote:\n%s", got)
		}
	})

	// root-starts-phases S1, S2, S3, S13: both kinds of steps begin with the
	// rules of a child.
	childLines := []string{
		"First: when another session started this one to build or validate change demo, this session is a child, whatever words its background uses. A child starts, moves and archives no session and skips the numbered steps, the lines after them and any launch lines. A session started to plan the change is the root, not a child, even when another session started it, and so is one whose background says it replaces the root.",
		"A child stops and reports to the root, the parent its background names, when its phase is done, at any context size and whatever its brief says, when its context is full, when every task is built or when the PR is open. In a child, answer a user's continue or request for the next phase with the report to the root and one line saying that the root starts the next phase. A child asked to validate does not stop for built tasks and reports only CONTEXT FULL or the PR link.",
		"Before the report, in this order: run qrtx change handoff --change demo, fill its Notes and release this session's claims; once the change is archived, only release the claims. The child's last message starts with one of these lines: PHASE DONE: demo <phase>; CONTEXT FULL: demo <next task>; BUILT: demo (instead of PHASE DONE when no task is open); or the PR link. Then list the ticked tasks, the checks run with their results, the uncommitted files and what is left. When the user wrote in the child during that turn, send the same report with SendMessage as well.",
	}

	t.Run("both kinds of steps begin with the child lines", func(t *testing.T) { // S1, S2, S3, S13
		setup(t, "handoff_in_app: true\n", "claude-desktop")
		for _, args := range [][]string{nil, {"--delegate"}, {"--role", "validate"}, {"--role", "validate", "--delegate"}} {
			got := steps(t, args...)
			if len(got) < len(childLines) || strings.Join(got[:len(childLines)], "\n") != strings.Join(childLines, "\n") {
				t.Fatalf("%v: steps begin:\n%s\nwant\n%s", args, strings.Join(got, "\n"), strings.Join(childLines, "\n"))
			}
		}
	})

	t.Run("the root's steps after a report", func(t *testing.T) { // S4, S5, S6, S7
		setup(t, "handoff_in_app: true\n", "claude-desktop")
		got := strings.Join(steps(t, "--delegate"), "\n")
		last := -1
		for _, want := range []string{
			// one session at a time
			"at most one session working on the change at a time",
			// S4
			"report starts with PHASE DONE, CONTEXT FULL or BUILT",
			"qrtx change status, git status --short and the verify: commands of the tasks ticked since the last report",
			"tell the user the result before anything starts",
			// S5
			"When the check fails, send what failed to the same child with SendMessage and start nothing",
			// S6
			"only once the reporting child has ended its turn",
			"qrtx change handoff --change demo --delegate while a task is open",
			"qrtx change handoff --change demo --role validate --delegate when none is",
			"when the app refuses to start it on that turn, show it as a card",
			// an archived change has no handoff command left
			"Once the change is archived, skip those checks and that command",
			// S7
			"report starts with the PR link",
			"with tasks still open (pr_mode: phase) go on as for a finished phase",
			"check CI and fix what fails or send it to the child",
			"archive each child still open",
			"once the children have ended their turns",
			"qrtx change cleanup demo from the main checkout",
			"do not work around it by hand",
		} {
			i := strings.Index(got, want)
			if i <= last {
				t.Fatalf("%q is missing or out of order:\n%s", want, got)
			}
			last = i
		}
		for _, bad := range []string{"is itself a child", "pass it up"} {
			if strings.Contains(got, bad) {
				t.Errorf("delegating steps hold %q:\n%s", bad, got)
			}
		}
	})

	// archive-confirmed-phases S1-S4: a phase child is archived once its
	// report passed and the next session has started.
	t.Run("the root archives a confirmed phase", func(t *testing.T) {
		setup(t, "handoff_in_app: true\n", "claude-desktop")
		var confirm, final string
		for _, step := range steps(t, "--delegate") {
			switch {
			case strings.HasPrefix(step, "5. "):
				confirm = step
			case strings.HasPrefix(step, "6. "):
				final = step
			}
		}
		for _, c := range []struct {
			step  string
			wants []string
		}{
			{confirm, []string{
				// S1: after the start, a replaced child included
				"Once the change is archived, skip those checks and that command",
				"Once the next session has started, not when the start only showed a card, archive the reporting child, a child that was replaced included, with mcp__ccd_session_mgmt__archive_session",
				// S3
				"only when the user's go-ahead named archiving",
				// S2
				"Never archive a child whose check failed",
				"read its state with mcp__ccd_session_mgmt__list_sessions and leave one that is working or waits for input",
				// S1, S2, S3: tried again
				"the start only showed a card, or because the app will not archive it yet (working, or open on screen) is archived the next time you act on a report, which is not a retry",
				"denies the archive's approval or does not answer, leave that child open and do not ask for that child again",
			}},
			{final, []string{
				"go on as for a finished phase, but leave open the child that handed back the PR",
				// S4
				"After the merge",
				"archive each child still open with mcp__ccd_session_mgmt__archive_session and its session id, except one whose archive the user denied or left unanswered",
				// S2: the last cleanup keeps the same limits
				"never one whose check failed, and read each child's state with mcp__ccd_session_mgmt__list_sessions first, leaving one that is working or waits for input",
				"only after that report and only when the user's go-ahead named archiving",
				"denied or unanswered, leave the child open",
				// session-flow-fixes: the cleanup lands the card, once no child is left
				"qrtx change cleanup demo from the main checkout: it lands the card",
			}},
		} {
			last := -1
			for _, want := range c.wants {
				i := strings.Index(c.step, want)
				if i <= last {
					t.Fatalf("%q is missing or out of order:\n%s", want, c.step)
				}
				last = i
			}
		}
	})

	t.Run("the child brief names its scope and its report", func(t *testing.T) { // S8
		setup(t, "handoff_in_app: true\n", "claude-desktop")
		// Only a build child reports a phase: a BUILT report makes the root
		// start the validate session.
		for _, c := range []struct {
			role       string
			want, lack []string
		}{
			{"build", []string{
				"Build only the next open phase of change demo, then stop.",
				"PHASE DONE: demo <phase>",
				"BUILT: demo instead when no task is open",
			}, nil},
			{"validate", []string{
				"Your only work is to validate and archive change demo and open its PR.",
			}, []string{"PHASE DONE", "BUILT"}},
		} {
			brief := handoffChildText(strings.Join(steps(t, "--role", c.role, "--delegate"), "\n"))
			for _, want := range append(c.want,
				", which stays open as your parent and is the root of change demo.",
				"Start no session and move none.",
				"qrtx change handoff --change demo",
				"once the change is archived, only release your claims",
				"CONTEXT FULL: demo <next task>",
				"Once the change's PR is open, your last message starts with the PR link",
				"send the same report with SendMessage as well",
				"Archive nothing, ",
			) {
				if !strings.Contains(brief, want) {
					t.Errorf("%s brief lacks %q:\n%s", c.role, want, brief)
				}
			}
			for _, bad := range append(c.lack, "a session you started") {
				if strings.Contains(brief, bad) {
					t.Errorf("%s brief holds %q:\n%s", c.role, bad, brief)
				}
			}
		}
	})

	t.Run("steps without the flag", func(t *testing.T) { // S9, S14
		root := setup(t, "handoff_in_app: true\n", "claude-desktop")
		want := append(append([]string{}, childLines...),
			"A root whose child is still working on this change does not hand off: it waits for the child's report instead.",
			"1. Start the session with mcp__ccd_session__start_session: use_worktree false (this checkout, not a new worktree; the session starts in this session's own folder, "+root+", so pass no cwd, target, host, environment or preset), context fresh, model "+qrtx.DefaultHandoffModel+", prompt \"Continue change demo: read sdd/changes/demo/handoff.md first, then run /sdd-apply demo.\", and a background that names change demo, its plan sdd/changes/demo/change.sdd.md and handoff.md, and says: You replace session <id> as the root of this change; you are not a child (replace <id> with this session's own id, read with mcp__ccd_session_mgmt__get_session and session_id self). Use initiation user_asked only when the user's go-ahead for this change named starting its sessions; otherwise use own_initiative, which shows the user a card, and do not archive.",
			"2. Move the new session to top level with mcp__ccd_session_mgmt__detach_session and its session id.",
			"3. Archive this session with mcp__ccd_session_mgmt__archive_session and session_id self, only after steps 1 and 2 both succeeded and the user's go-ahead named archiving.",
			"If the move to top level is refused, do not archive: the new session works in this folder.",
			"If any step is refused or a tool is missing, say which step and why in one line; do not retry and do not work around it.",
			"If the user denies the archive's approval or does not answer, this session stays open.",
			"If the session could not be started, give the user the prompt and the launch lines below, when there are any.",
			"If this session is continued after the handoff, do no work and say in one line that the change continues in the other session.",
		)
		got := steps(t)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("steps changed:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("no steps without the toggle or outside the app", func(t *testing.T) { // S6
		for _, c := range []struct{ config, env string }{
			{"", "claude-desktop"},
			{"handoff_in_app: false\n", "claude-desktop"},
			{"handoff_in_app: true\n", "cli"},
		} {
			setup(t, c.config, c.env)
			for _, extra := range [][]string{nil, {"--json"}} {
				args := append([]string{"change", "handoff"}, extra...)
				plain, _ := mustRun(t, args...)
				got, _ := mustRun(t, append(args, "--delegate")...)
				if got != plain || strings.Contains(got, "mcp__") {
					t.Fatalf("%+v %v:\n%s\nwant\n%s", c, extra, got, plain)
				}
			}
		}
	})

	// root-starts-phases S10: with no steps the output is what it was, byte
	// for byte.
	t.Run("output without steps is pinned", func(t *testing.T) {
		const prompt = "Continue change demo: read sdd/changes/demo/handoff.md first, then run /sdd-apply demo."
		// handoff-start-clarity S1,S2 MODIFIES this: the output is what it was
		// plus the reason line and the no_steps key.
		for _, c := range []struct{ config, env, reason string }{
			{"", "claude-desktop", noStepsToggleOff},
			{"handoff_in_app: false\n", "claude-desktop", noStepsToggleOff},
			{"handoff_in_app: true\n", "cli", noStepsNotInOrca},
			{"handoff_in_app: true\n", "", noStepsNotInOrca},
		} {
			text := "wrote sdd/changes/demo/handoff.md\nFill its Notes section, then start a fresh session with this prompt:\n" +
				"  " + prompt + "\nModel: " + qrtx.DefaultHandoffModel + "\n" +
				"No start steps: " + c.reason + "\n" +
				"No agent CLI found on this machine: paste it into a new session.\n"
			js := "{\n  \"slug\": \"demo\",\n  \"path\": \"sdd/changes/demo/handoff.md\",\n  \"prompt\": \"" + prompt +
				"\",\n  \"launch\": [],\n  \"model\": \"" + qrtx.DefaultHandoffModel + "\",\n  \"no_steps\": \"" +
				c.reason + "\"\n}\n"
			setup(t, c.config, c.env)
			for _, extra := range [][]string{nil, {"--delegate"}} {
				args := append([]string{"change", "handoff"}, extra...)
				if got, _ := mustRun(t, args...); got != text {
					t.Fatalf("%+v %v:\n%q\nwant\n%q", c, extra, got, text)
				}
				if got, _ := mustRun(t, append(args, "--json")...); got != js {
					t.Fatalf("%+v %v json:\n%q\nwant\n%q", c, extra, got, js)
				}
			}
		}
	})

	t.Run("unknown role writes nothing", func(t *testing.T) { // S7
		root := setup(t, "handoff_in_app: true\n", "claude-desktop")
		_, _, err := run(t, "change", "handoff", "--delegate", "--role", "plan")
		if err == nil || !strings.Contains(err.Error(), "build") || !strings.Contains(err.Error(), "validate") {
			t.Fatalf("err=%v", err)
		}
		if exists(handoffPath(root, "demo")) {
			t.Fatal("handoff.md was written")
		}
	})
}

// handoffChildText is the child brief quoted inside the delegating steps.
func handoffChildText(steps string) string {
	_, rest, _ := strings.Cut(steps, "You are a child of session")
	text, _, _ := strings.Cut(rest, "yourself included.")
	return text
}

// handoff-session-model S1-S6: the model rides in the text, the launch lines,
// the in-app step and --json; off removes it; the handoff file never holds it.
func TestChangeHandoffModel(t *testing.T) {
	setup := func(t *testing.T, config string) string {
		root := handoffProject(t, false)
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		if config != "" {
			if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}
	const def = "claude-sonnet-5-6"
	t.Run("default names sonnet for both roles", func(t *testing.T) {
		setup(t, "handoff_in_app: true\n")
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
		for _, args := range [][]string{{"change", "handoff"}, {"change", "handoff", "--role", "validate"}} {
			out, _, err := run(t, args...)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"Model: " + def, "--model '" + def + "'", "context fresh, model " + def + ", prompt"} {
				if !strings.Contains(out, want) && !strings.Contains(out, strings.ReplaceAll(want, "'", "")) {
					t.Fatalf("%v: output lacks %q:\n%s", args, want, out)
				}
			}
			js, _, err := run(t, append(args, "--json")...)
			if err != nil {
				t.Fatal(err)
			}
			var h qrtx.Handoff
			if err := json.Unmarshal([]byte(js), &h); err != nil || h.Model != def {
				t.Fatalf("%v json model %q: %v", args, h.Model, err)
			}
		}
	})
	t.Run("config id replaces default", func(t *testing.T) {
		setup(t, "handoff_model: claude-haiku-5-5\n")
		out, _, err := run(t, "change", "handoff")
		if err != nil || !strings.Contains(out, "Model: claude-haiku-5-5") || strings.Contains(out, def) {
			t.Fatalf("%v:\n%s", err, out)
		}
	})
	t.Run("off and inherit remove it and keep the old json keys", func(t *testing.T) {
		for _, v := range []string{"off", "INHERIT"} {
			setup(t, "handoff_in_app: true\nhandoff_model: "+v+"\n")
			t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
			out, _, err := run(t, "change", "handoff")
			if err != nil || strings.Contains(out, "--model") || strings.Contains(out, "Model:") || strings.Contains(out, "model "+def) {
				t.Fatalf("%s: %v:\n%s", v, err, out)
			}
			js, _, _ := run(t, "change", "handoff", "--json")
			var m map[string]any
			if err := json.Unmarshal([]byte(js), &m); err != nil {
				t.Fatal(err)
			}
			if _, ok := m["model"]; ok {
				t.Fatalf("%s: json has a model key: %s", v, js)
			}
		}
	})
	t.Run("odd values and an unreadable config use the default", func(t *testing.T) {
		for _, body := range []string{"handoff_model: \"a;b\"\n", "handoff_model: [x]\n", "handoff_model: \"$(x)\"\n", "handoff_model: [unclosed\n"} {
			setup(t, body)
			out, _, err := run(t, "change", "handoff")
			if err != nil || !strings.Contains(out, "Model: "+def) || strings.ContainsAny(out, ";$") && strings.Contains(out, "a;b") {
				t.Fatalf("%q: %v:\n%s", body, err, out)
			}
		}
	})
	t.Run("handoff file is the same whatever the model", func(t *testing.T) {
		root := setup(t, "handoff_model: claude-haiku-5-5\n")
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		a := readHandoff(t, root, "demo")
		if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte("handoff_model: off\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := run(t, "change", "handoff"); err != nil {
			t.Fatal(err)
		}
		if b := readHandoff(t, root, "demo"); a != b || strings.Contains(a, "claude-") {
			t.Fatalf("handoff file differs or holds a model:\n%s\n---\n%s", a, b)
		}
	})
}

// lean-build-sessions S5: an unset handoff_model names claude-sonnet-5-6 in
// the text, --json, each launch line and the in-app step; a set one replaces
// it everywhere.
func TestHandoffDefaultModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stubs")
	}
	orcaName := "orca"
	if runtime.GOOS == "linux" {
		orcaName = "orca-ide"
	}
	for _, tc := range []struct{ config, model string }{
		{"handoff_in_app: true\n", "claude-sonnet-5-6"},
		{"handoff_in_app: true\nhandoff_model: claude-sonnet-5-5\n", "claude-sonnet-5-5"},
	} {
		root := handoffProject(t, false)
		bin := t.TempDir()
		for _, name := range []string{orcaName, "claude"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
		writeConfig(t, root, tc.config)
		out, _, err := run(t, "change", "handoff")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"Model: " + tc.model, "context fresh, model " + tc.model + ", prompt"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output lacks %q:\n%s", tc.model, want, out)
			}
		}
		if n := strings.Count(out, "--model "+tc.model) + strings.Count(out, "--model '"+tc.model+"'"); n != 2 {
			t.Errorf("%s: %d launch lines name it, want 2:\n%s", tc.model, n, out)
		}
		js, _, err := run(t, "change", "handoff", "--json")
		if err != nil {
			t.Fatal(err)
		}
		var h qrtx.Handoff
		if err := json.Unmarshal([]byte(js), &h); err != nil || h.Model != tc.model {
			t.Errorf("%s: json model %q: %v", tc.model, h.Model, err)
		}
	}
}

// orcaHandoff makes a handoff project whose PATH holds a fake Orca CLI and a
// fake claude, with config as .sdd.yaml, and sets the Orca session variable.
func orcaHandoff(t *testing.T, config string) string {
	t.Helper()
	root := handoffProject(t, false)
	bin := t.TempDir()
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	for _, n := range []string{name, "claude"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	prev := qrtx.OrcaBundleCLI
	qrtx.OrcaBundleCLI = filepath.Join(bin, "missing-orca")
	t.Cleanup(func() { qrtx.OrcaBundleCLI = prev })
	write(t, filepath.Join(root, qrtx.RepoConfigFile), config)
	t.Setenv("ORCA_AGENT_SESSION_ID", "sess-orca")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "orca")
	return root
}

// change-workspace S1,S4: a busy folder prints no launch line, and --here
// builds in it.
func TestChangeHandoffBusyFolder(t *testing.T) {
	root := orcaHandoff(t, "handoff_in_app: true\n")
	script := "#!/bin/sh\necho '{\"ok\":true,\"result\":{\"agents\":[{\"state\":\"working\",\"title\":\"x\"}]}}'\n"
	bin := strings.SplitN(os.Getenv("PATH"), string(os.PathListSeparator), 2)[0]
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	if runtime.GOOS == "windows" {
		t.Skip("the fake Orca CLI is a shell script")
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "checkout", "-q", "-B", "demo")
	out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--delegate")
	for _, want := range []string{"an agent is working here", "cannot move", "--delegate --here"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	for _, not := range []string{"agent launch", "claude ", "The prompt for the next session", "No agent CLI found"} {
		if strings.Contains(out, not) {
			t.Errorf("a busy folder prints %q:\n%s", not, out)
		}
	}
	out, _ = mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--delegate", "--here")
	if !strings.Contains(out, "agent launch") {
		t.Errorf("--here launches nothing:\n%s", out)
	}
	if !strings.Contains(readHandoff(t, root, "demo"), "- Build folder: "+root+"\n") {
		t.Errorf("no build folder line:\n%s", readHandoff(t, root, "demo"))
	}
}

// change-workspace S5: the command moves an uncommitted plan to the checkout on
// its branch and ends with the folder and the next command.
func TestWorkspaceMoveCommand(t *testing.T) {
	root := handoffProject(t, false)
	if _, _, err := run(t, "workspace", "move"); err == nil {
		t.Fatal("a move without a slug passed")
	}
	if _, _, err := run(t, "workspace", "move", "demo"); err == nil || !strings.Contains(err.Error(), "git already tracks") {
		t.Fatalf("a tracked plan: %v", err)
	}
	mustRun(t, "change", "new", "fresh")
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(parent, "fresh")
	gitIn(t, root, "worktree", "add", "-q", "-b", "fresh", wt)
	out, _ := mustRun(t, "workspace", "move", "fresh")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, wt) || !strings.Contains(last, "change handoff --change fresh --delegate") {
		t.Errorf("last line %q", last)
	}
	if _, err := os.Stat(filepath.Join(wt, "sdd", "changes", "fresh", "change.sdd.md")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(root, "sdd", "changes", "fresh")); !os.IsNotExist(err) {
		t.Errorf("the plan is still here: %v", err)
	}
}

// orca-native-handoff S1,S4,S7,S9: the steps inside Orca.
func TestChangeHandoffOrcaSteps(t *testing.T) {
	orcaHandoff(t, "handoff_in_app: true\n")
	out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
	flat := strings.ReplaceAll(out, "'", "")
	for _, want := range []string{
		"Steps for this session",
		"agent launch --agent claude --worktree path:",
		"--surface chat --model claude-sonnet-5-6 --prompt",
		"--json.",
		"Read the kind from result.outcome.kind and the session id from result.outcome.sessionId",
		"When the kind is structured (a chat) and there is a sessionId",
		"chat rename --session <the sessionId from step 1> --name \"demo · build\"",
		"When the kind is terminal, is any other kind, or there is no sessionId, skip this step and say why in one line",
		"3. Only when step 1 succeeded and step 2 succeeded or was skipped, close this chat: run qrtx orca close-self --handed-off",
		"do not retry, do not run the later steps",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "archive_session") || strings.Contains(out, "start_session") {
		t.Errorf("the desktop tools are named in the Orca steps:\n%s", out)
	}
	js, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--json")
	var h qrtx.Handoff
	if err := json.Unmarshal([]byte(js), &h); err != nil || h.App == nil || h.App.Host != "orca" || len(h.App.Steps) == 0 {
		t.Fatalf("json app %+v: %v", h.App, err)
	}
	// --delegate keeps this chat open as the root and launches a child of it.
	dout, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--delegate")
	for _, want := range []string{"chat rename", "You are a child of the root session orca_session_id:", "Keep this chat open"} {
		if !strings.Contains(dout, want) {
			t.Errorf("--delegate in Orca lacks %q:\n%s", want, dout)
		}
	}
	if strings.Contains(dout, "close this chat: run qrtx orca close-self --handed-off") {
		t.Errorf("--delegate closes this chat:\n%s", dout)
	}
}

// chain-chat-closes S12, S13, S14: --from-chain carries the chain's close
// sentences to a replacement, with handoff_in_app on or off.
func TestChangeHandoffFromChain(t *testing.T) {
	const (
		closes = "close-self --change demo --wait"
		onward = "add --from-chain to the change handoff --role validate command"
		asRoot = "You are the root of this change"
	)
	args := []string{"change", "handoff", "--change", "demo", "--session", "s1", "--role", "validate"}
	for _, config := range []string{"handoff_in_app: true\n", "handoff_in_app: false\n", "handoff_in_app: true\nhandoff_close: never\n"} {
		orcaHandoff(t, config)
		never := strings.Contains(config, "never")
		out, _ := mustRun(t, append(args, "--from-chain")...)
		js, _ := mustRun(t, append(args, "--from-chain", "--json")...)
		var h qrtx.Handoff
		if err := json.Unmarshal([]byte(js), &h); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{closes, onward} {
			if got := strings.Contains(h.Prompt, want); got == never {
				t.Errorf("%q: %q in the prompt is %v: %s", config, want, got, h.Prompt)
			}
			if got := strings.Contains(out, want); got == never {
				t.Errorf("%q: %q in the output is %v:\n%s", config, want, got, out)
			}
		}
		if strings.Contains(out, asRoot) || strings.Contains(out, "only the user closes") {
			t.Errorf("%q: the replacement is told to stay open:\n%s", config, out)
		}
		plain, _ := mustRun(t, args...)
		if strings.Contains(plain, closes) || strings.Contains(plain, "--from-chain") {
			t.Errorf("%q: without --from-chain:\n%s", config, plain)
		}
	}

	root := orcaHandoff(t, "handoff_in_app: true\n")
	for _, bad := range [][]string{
		{"--from-chain"},
		{"--role", "build", "--from-chain"},
		{"--role", "validate", "--delegate", "--from-chain"},
	} {
		var out, errOut strings.Builder
		err := Run(append([]string{"change", "handoff", "--change", "demo", "--session", "s1"}, bad...), &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "--from-chain goes with --role validate") {
			t.Errorf("%q: %v", bad, err)
		}
		if _, err := os.Stat(filepath.Join(root, "sdd", "changes", "demo", qrtx.HandoffFile)); !os.IsNotExist(err) {
			t.Errorf("%q wrote %s: %v", bad, qrtx.HandoffFile, err)
		}
	}
}

// handoff-closes-old-chat S2 to S4, S11: handoff_close picks the close step of
// the Orca steps. keep-root-chat S3: the replacement's prompt, in those steps
// only, says it is the root that only the user closes. A desktop handoff and the
// launch lines hold no close-self.
func TestChangeHandoffOrcaCloseMode(t *testing.T) {
	const keepRoot = "You are the root of this change, and only the user closes this chat"
	for config, want := range map[string][2]bool{ // closes, asks the go-ahead
		"handoff_in_app: true\n":                          {true, false},
		"handoff_in_app: true\nhandoff_close: always\n":   {true, false},
		"handoff_in_app: true\nhandoff_close: ask\n":      {true, true},
		"handoff_in_app: true\nhandoff_close: never\n":    {false, false},
		"handoff_in_app: true\nhandoff_close: nonsense\n": {true, false},
	} {
		orcaHandoff(t, config)
		out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
		flat := strings.ReplaceAll(out, "'", "")
		step := strings.Contains(flat, "close this chat: run qrtx orca close-self")
		asks := strings.Contains(flat, "go-ahead named archiving, close this chat")
		if step != want[0] || asks != want[1] {
			t.Errorf("%q: close step %v, go-ahead %v, want %v:\n%s", config, step, asks, want, out)
		}
		if never := strings.Contains(flat, "handoff_close is never"); never != strings.Contains(config, "never") {
			t.Errorf("%q: never line is %v", config, never)
		}
		// No step or prompt closes the root, and the replacement is told so.
		if !strings.Contains(flat, "--prompt") || !strings.Contains(flat, keepRoot) || strings.Contains(flat, "close-self --change") {
			t.Errorf("%q: the launch prompt does not keep the root open:\n%s", config, out)
		}
		// The launch lines after the steps keep the plain prompt.
		if i := strings.Index(out, "Launch lines"); i >= 0 && (strings.Contains(out[i:], "close-self") || strings.Contains(out[i:], keepRoot)) {
			t.Errorf("%q: the launch lines hold the closing text:\n%s", config, out[i:])
		}
	}
	// The desktop steps stay as they are: archive by the session tool, never close-self.
	root := handoffProject(t, false)
	noAgentCLIs(t)
	write(t, filepath.Join(root, qrtx.RepoConfigFile), "handoff_in_app: true\nhandoff_close: always\n")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
	out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
	if strings.Contains(out, "close-self") || !strings.Contains(strings.ReplaceAll(out, "'", ""), "go-ahead named archiving") {
		t.Errorf("desktop handoff:\n%s", out)
	}
}

// orca-native-handoff S2,S3,S8: when the Orca steps do not appear.
func TestChangeHandoffOrcaAbsent(t *testing.T) {
	t.Run("toggle off keeps only the launch lines, pinned to a chat", func(t *testing.T) {
		orcaHandoff(t, "")
		out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
		js, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--json")
		if strings.Contains(out, "Steps for this session") || strings.Contains(js, `"app"`) {
			t.Fatalf("steps with the toggle off:\n%s\n%s", out, js)
		}
		if !strings.Contains(out, "--surface chat") {
			t.Errorf("the Orca line does not pin a chat:\n%s", out)
		}
	})
	t.Run("no Orca session variable", func(t *testing.T) {
		orcaHandoff(t, "handoff_in_app: true\n")
		t.Setenv("ORCA_AGENT_SESSION_ID", "")
		out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
		if strings.Contains(out, "Steps for this session") {
			t.Fatalf("steps without an Orca session:\n%s", out)
		}
	})
	t.Run("no Orca CLI leaves claude only", func(t *testing.T) {
		root := handoffProject(t, false)
		noAgentCLIs(t)
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		write(t, filepath.Join(root, qrtx.RepoConfigFile), "handoff_in_app: true\n")
		t.Setenv("ORCA_AGENT_SESSION_ID", "sess-orca")
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "orca")
		js, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--json")
		var h qrtx.Handoff
		if err := json.Unmarshal([]byte(js), &h); err != nil || h.App != nil || len(h.Launch) != 1 || h.Launch[0].Host != "claude" {
			t.Fatalf("app %+v launch %+v: %v", h.App, h.Launch, err)
		}
	})
	t.Run("the desktop app wins when both are set", func(t *testing.T) {
		orcaHandoff(t, "handoff_in_app: true\n")
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
		out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
		if !strings.Contains(out, "mcp__ccd_session__start_session") || strings.Contains(out, "chat rename") {
			t.Fatalf("the desktop steps did not win:\n%s", out)
		}
	})
}

// orca-native-handoff S5: the effort follows the model.
func TestChangeHandoffOrcaEffort(t *testing.T) {
	for _, tc := range []struct {
		config string
		want   bool
	}{
		{"handoff_effort: high\n", true},
		{"handoff_effort: high\nhandoff_model: off\n", false},
		{"", false},
		{"handoff_effort: off\n", false},
		{"handoff_effort: ultra\n", false},
	} {
		orcaHandoff(t, tc.config)
		out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
		flat := strings.ReplaceAll(out, "'", "")
		if got := strings.Contains(flat, "--effort high"); got != tc.want {
			t.Errorf("%q: --effort present %v, want %v:\n%s", tc.config, got, tc.want, out)
		}
		if tc.want && strings.Count(flat, "--effort high") != 2 {
			t.Errorf("%q: both launch lines need the effort:\n%s", tc.config, out)
		}
	}
}

// orca-native-handoff S6: the worktree is linked from the validate steps only.
func TestChangeHandoffOrcaValidate(t *testing.T) {
	orcaHandoff(t, "handoff_in_app: true\n")
	build, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
	if strings.Contains(build, "worktree set") {
		t.Errorf("the build steps link the worktree:\n%s", build)
	}
	out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--role", "validate")
	flat := strings.ReplaceAll(out, "'", "")
	for _, want := range []string{
		"worktree set --worktree path:",
		"--pr <number> --display-name demo --comment \"change demo: <card url>\"",
		"demo · validate",
		"Do not run orca reference add.",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("the validate steps lack %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "reference add") != 1 {
		t.Errorf("a step runs orca reference add:\n%s", out)
	}
}

// orcaLaunchAnswer is a real `orca agent launch --json` answer for a chat,
// recorded on 2026-12-27 with Orca 1.4.304, trimmed to the fields that matter
// here (worktreeId, operationId, messageId and the receipt's detail are left out).
const orcaLaunchAnswer = `{
  "id": "74c310b7-1b05-49d5-a142-1e73deb4ff14",
  "ok": true,
  "result": {
    "outcome": {
      "kind": "structured",
      "sessionId": "299dac27-1fdb-4e97-bf1b-99608aec4d8f",
      "handle": "structured-agent-session-299dac27",
      "tabId": "structured-agent-session-299dac27"
    },
    "receipt": {"mode": "structured", "preferred": "structured", "reason": "requested"},
    "prompt": {"delivery": "submit", "outcome": "journaled"}
  }
}`

// orca-handoff-rename-kind S4: the paths the rename step names exist in a real
// launch answer, and the kind of a chat there is structured, not chat.
func TestChangeHandoffOrcaLaunchAnswer(t *testing.T) {
	orcaHandoff(t, "handoff_in_app: true\n")
	out, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1")
	var answer struct {
		Result struct {
			Outcome map[string]any `json:"outcome"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(orcaLaunchAnswer), &answer); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"result.outcome.kind", "result.outcome.sessionId"} {
		if !strings.Contains(out, path) {
			t.Errorf("the step does not name %s:\n%s", path, out)
		}
	}
	if answer.Result.Outcome["kind"] != "structured" {
		t.Errorf("recorded kind %v, want structured", answer.Result.Outcome["kind"])
	}
	if id, _ := answer.Result.Outcome["sessionId"].(string); id == "" {
		t.Error("recorded answer has no sessionId")
	}
	// S1: chat is not given as a value of the kind.
	for _, bad := range []string{"When the kind is chat", "kind is chat"} {
		if strings.Contains(out, bad) {
			t.Errorf("the step still says %q:\n%s", bad, out)
		}
	}
}

// orca-native-handoff S1: the flags these lines use still exist in the
// installed Orca CLI. Skipped without one.
func TestChangeHandoffOrcaDrift(t *testing.T) {
	cli := qrtx.OrcaBundleCLI
	if p, err := exec.LookPath("orca"); err == nil && runtime.GOOS != "linux" {
		cli = p
	}
	if runtime.GOOS == "linux" {
		p, err := exec.LookPath("orca-ide")
		if err != nil {
			t.Skip("no Orca CLI")
		}
		cli = p
	}
	if _, err := os.Stat(cli); err != nil {
		t.Skip("no Orca CLI")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, cli, "agent-context", "--json").Output()
	if err != nil {
		t.Skipf("agent-context: %v", err)
	}
	var doc any
	if json.Unmarshal(raw, &doc) != nil {
		t.Skip("agent-context is not JSON")
	}
	flags := map[string]map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, ok := x["command"].(string); ok {
				set := map[string]bool{}
				if fl, ok := x["flags"].([]any); ok {
					for _, f := range fl {
						if s, ok := f.(string); ok {
							set[s] = true
						}
					}
				}
				flags[c] = set
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(doc)
	for cmd, need := range map[string][]string{
		"agent launch": {"agent", "worktree", "surface", "model", "effort", "prompt", "json"},
		"chat rename":  {"session", "name"},
		"worktree set": {"worktree", "pr", "display-name", "comment"},
	} {
		got, ok := flags[cmd]
		if !ok {
			t.Errorf("orca agent-context lists no %q", cmd)
			continue
		}
		for _, f := range need {
			if !got[f] {
				t.Errorf("orca %s has no --%s", cmd, f)
			}
		}
	}
}

// S8 of finish-before-close.
func TestCloseSelfFlags(t *testing.T) {
	var got []string
	pRoot, pHanded, pChange, pWait := closeRoot, closeHandedOff, closeChange, closeWait
	t.Cleanup(func() { closeRoot, closeHandedOff, closeChange, closeWait = pRoot, pHanded, pChange, pWait })
	closeRoot = func() (string, error) { got = append(got, "root"); return "r", nil }
	closeHandedOff = func(io.Writer) { got = append(got, "handed-off") }
	closeChange = func(root, slug string, _ io.Writer) { got = append(got, root+" "+slug) }
	closeWait = func(root, slug string, _ io.Writer) { got = append(got, "wait "+root+" "+slug) }
	run := func(args ...string) (string, error) {
		got = nil
		var out, errOut strings.Builder
		err := Run(append([]string{"orca", "close-self"}, args...), &out, &errOut)
		return out.String() + errOut.String(), err
	}

	if _, err := run("--handed-off"); err != nil || strings.Join(got, ",") != "handed-off" {
		t.Fatalf("--handed-off: %v %q", err, got)
	}
	if _, err := run("--change", "demo"); err != nil || strings.Join(got, ",") != "root,r demo" {
		t.Fatalf("--change: %v %q", err, got)
	}
	if _, err := run("--change", "demo", "--wait"); err != nil || strings.Join(got, ",") != "root,wait r demo" {
		t.Fatalf("--wait: %v %q", err, got)
	}
	out, err := run()
	if err != nil || len(got) != 0 || strings.Count(out, "\n") != 1 || !strings.Contains(out, "--change <slug>") || !strings.Contains(out, "--handed-off") {
		t.Fatalf("bare: %v %q %q", err, got, out)
	}
	for _, args := range [][]string{
		{"--handed-off", "--change", "demo"}, {"--change", "demo", "--handed-off"}, {"--now"},
		{"--change"}, {"--change", "../x"}, {"--change", "archive"}, {"--change", " demo"},
		{"--wait"}, {"--handed-off", "--wait"}, {"--change", "../x", "--wait"},
	} {
		if out, err := run(args...); err == nil || len(got) != 0 || !strings.Contains(out, "Usage:") {
			t.Fatalf("%q: %v %q %q", args, err, got, out)
		}
	}
	closeRoot = func() (string, error) { return "", errors.New("no root") }
	if out, err := run("--change", "demo"); err != nil || len(got) != 0 || !strings.Contains(out, "no root; this chat stays open") {
		t.Fatalf("no root: %v %q %q", err, got, out)
	}
}
