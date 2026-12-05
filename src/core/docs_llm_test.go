package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

const llmScript = `#!/bin/sh
log="$1"; mode="$2"; pkg="$3"; in=$(cat); echo "$in" >> "$log"
case "$mode" in
  fail) exit 3;;
  bad) echo not json;;
  big) printf '{"text":"'; head -c 9000 /dev/zero | tr '\0' x; printf '"}';;
  marker) echo '{"text":"x <!-- qrtx:begin evil -->"}';;
  slow) sleep 5;;
  huge) head -c 2000000 /dev/zero | tr '\0' x;;
  orphan) sleep 30 & echo $! > "$log.pid"; wait;;
  *) case "$in" in
       *name_component*) echo "{\"text\":\"$pkg\"}";;
       *) echo '{"text":"Prose here."}';;
     esac;;
esac
`

// llmFixture is a module with a change whose scenarios S2 and S3 map no
// package, a fake LLM command in mode, and the log file it appends to.
func llmFixture(t *testing.T, mode, pkg string) (root, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command is a shell script")
	}
	root = fixtureModule(t, map[string]string{
		"a.go":       pkgSrc("root"),
		"cli/cli.go": pkgSrc("cli"),
		"wiki/w.go":  pkgSrc("wiki"),
	})
	dir := filepath.Join(root, "sdd", "changes", "demo")
	os.MkdirAll(filepath.Join(dir, "phases"), 0o755)
	manifest := "```change\nname: demo\n```\n\n## Scenarios\n\n" +
		"- S1 (Q1) WHEN the user runs `x` THEN two packages show\n" +
		"- S2 (Q1) WHEN nothing maps THEN a two step flow\n\n## Tasks\n"
	phase := "# Phase one\n\n- [ ] 1.1 Edit `wiki/w.go` and `cli/cli.go`.\n\n  verify: manual covers S1\n"
	os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644)
	os.WriteFile(filepath.Join(dir, "phases", "01.md"), []byte(phase), 0o644)
	script := filepath.Join(t.TempDir(), "llm.sh")
	os.WriteFile(script, []byte(llmScript), 0o755)
	log = filepath.Join(t.TempDir(), "calls.log")
	cfg := "docs:\n  llm:\n    timeout: 1\n    command: [sh, " + script + ", " + log + ", " + mode + ", " + pkg + "]\n"
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, log
}

func callCount(t *testing.T, log string) int {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

func TestLLMConfig(t *testing.T) {
	root := smallFixture(t)
	write := func(y string) { os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(y), 0o644) }
	if cmd, to, err := LLMSettings(root); err != nil || cmd != nil || to != DefaultLLMTimeout {
		t.Fatalf("defaults: %v %v %v", cmd, to, err)
	}
	write("docs:\n  llm:\n    command: [echo, hi]\n    timeout: 5\n")
	if cmd, to, err := LLMSettings(root); err != nil || len(cmd) != 2 || to != 5*time.Second {
		t.Fatalf("set: %v %v %v", cmd, to, err)
	}
	for y, key := range map[string]string{
		"docs:\n  llm:\n    command: [echo]\n    timeout: 0\n":   "docs.llm.timeout",
		"docs:\n  llm:\n    command: [echo]\n    timeout: abc\n": "docs.llm.timeout",
		"docs:\n  llm:\n    command: echo hi\n":                  "docs.llm.command",
		"docs:\n  llm:\n    command: []\n":                       "docs.llm.command",
		"docs:\n  llm:\n    command: [\"\", x]\n":                "docs.llm.command",
	} {
		write(y)
		if _, _, err := LLMSettings(root); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%q: %v", y, err)
		}
		if _, err := GenerateDocs(root, nil); err == nil {
			t.Errorf("%q: docs gen accepted it", y)
		}
	}
}

// S1, S10: nothing runs without a command, or with --no-llm.
func TestLLMOffStartsNothing(t *testing.T) {
	root, log := llmFixture(t, "ok", "cli")
	out, err := GenerateDocsWith(root, []string{"demo"}, SyntacticFinder, WithoutLLM())
	if err != nil || len(out.Prose) != 0 || callCount(t, log) != 0 {
		t.Fatalf("--no-llm: %v prose %d calls %d", err, len(out.Prose), callCount(t, log))
	}
	os.Remove(filepath.Join(root, RepoConfigFile))
	out, err = GenerateDocs(root, []string{"demo"})
	if err != nil || len(out.Prose) != 0 || callCount(t, log) != 0 {
		t.Fatalf("no config: %v prose %d calls %d", err, len(out.Prose), callCount(t, log))
	}
}

// S3, S4: a repeat makes no call; a changed view calls again, that view only.
func TestLLMCache(t *testing.T) {
	root, log := llmFixture(t, "ok", "cli")
	first, err := GenerateDocs(root, []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	n := callCount(t, log) // architecture, workflow, bdd prose + one component for S2
	if n != 4 {
		t.Fatalf("first run made %d calls, want 4", n)
	}
	second, err := GenerateDocs(root, []string{"demo"})
	if err != nil || callCount(t, log) != n {
		t.Fatalf("second run: %v calls %d", err, callCount(t, log))
	}
	for p, body := range first.Prose {
		if second.Prose[p] != body {
			t.Errorf("%s differs between runs", p)
		}
	}
	// a new package changes the architecture spec only
	os.MkdirAll(filepath.Join(root, "extra"), 0o755)
	os.WriteFile(filepath.Join(root, "extra", "e.go"), []byte(pkgSrc("extra")), 0o644)
	if _, err := GenerateDocs(root, []string{"demo"}); err != nil {
		t.Fatal(err)
	}
	// the architecture prose and the component request (its package list grew) are asked again
	if got := callCount(t, log) - n; got != 2 {
		t.Fatalf("after a spec change %d new calls, want 2", got)
	}
}

// S5, S6: a bad command warns and leaves the page's prose alone.
func TestLLMFailuresWarnAndKeepPage(t *testing.T) {
	for _, mode := range []string{"fail", "bad", "big", "marker", "slow"} {
		t.Run(mode, func(t *testing.T) {
			root, _ := llmFixture(t, mode, "cli")
			out, err := GenerateDocs(root, []string{"demo"})
			if err != nil {
				t.Fatalf("docs gen failed: %v", err)
			}
			if len(out.Prose) != 0 || len(out.LLMWarnings) == 0 {
				t.Fatalf("prose %v warnings %v", out.Prose, out.LLMWarnings)
			}
			store, _ := wikifs.New(t.TempDir())
			keep := chunkBegin("architecture-prose") + "\nearlier prose\n" + chunkEnd("architecture-prose") + "\n"
			store.PutPage("generated/architecture.md", keep, "")
			if _, err := PublishDocs(store, out); err != nil {
				t.Fatal(err)
			}
			p, _ := store.GetPage("generated/architecture.md")
			if !strings.Contains(p.Body, "earlier prose") {
				t.Fatalf("earlier prose lost:\n%s", p.Body)
			}
		})
	}
}

// S2, S9, S11: prose sits in its own chunk, text outside is untouched, the
// request holds spec text only, and the local HTML does not change.
func TestLLMProse(t *testing.T) {
	root, log := llmFixture(t, "ok", "cli")
	out, err := GenerateDocs(root, []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	store, _ := wikifs.New(t.TempDir())
	hand := "# Architecture\n\nBy hand, above.\n\n" + chunkBegin("architecture") + "\nold\n" + chunkEnd("architecture") + "\n\nBy hand, below.\n"
	store.PutPage("generated/architecture.md", hand, "")
	if _, err := PublishDocs(store, out); err != nil {
		t.Fatal(err)
	}
	p, _ := store.GetPage("generated/architecture.md")
	if !strings.HasPrefix(p.Body, "# Architecture\n\nBy hand, above.\n\n") || !strings.Contains(p.Body, "By hand, below.\n") ||
		!strings.Contains(p.Body, chunkBegin("architecture-prose")+"\nProse here.\n"+chunkEnd("architecture-prose")) || strings.Contains(p.Body, "\nold\n") {
		t.Fatalf("page:\n%s", p.Body)
	}
	if rep, err := PublishDocs(store, out); err != nil || rep.Pages != 0 {
		t.Fatalf("second publish wrote %+v %v", rep, err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), `"task":"prose"`) || strings.Contains(string(b), "package root") || strings.Contains(string(b), "example.com/m") {
		t.Fatalf("request: %s", b)
	}
	os.Remove(filepath.Join(root, RepoConfigFile))
	plain, err := GenerateDocs(root, []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	for name, html := range plain.HTML {
		if out.HTML[name] != html {
			t.Errorf("%s changed by the LLM command", name)
		}
	}
}

// S7, S8: a suggestion is listed in the prose chunk only for a real package.
func TestLLMSuggest(t *testing.T) {
	root, _ := llmFixture(t, "ok", "cli")
	out, err := GenerateDocs(root, []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	body := out.Prose["generated/bdd-demo.md"]
	if !strings.Contains(body, "Prose here.") || !strings.Contains(body, "Suggested component (LLM) for S2: `cli`") || strings.Contains(body, "for S1") {
		t.Fatalf("bdd prose chunk:\n%s", body)
	}
	if strings.Contains(out.Pages["generated/bdd-demo.md"], "Suggested") {
		t.Error("suggestion leaked into the generated chunk")
	}
	root, _ = llmFixture(t, "ok", "nosuchpkg")
	out, err = GenerateDocs(root, []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Prose["generated/bdd-demo.md"], "Suggested") || !strings.Contains(strings.Join(out.LLMWarnings, "\n"), "scenario S2") {
		t.Fatalf("bad package: %q %v", out.Prose["generated/bdd-demo.md"], out.LLMWarnings)
	}
}

// A command that fails or times out is tried once per run, not once per view,
// and a 2 MB reply is named as over the cap.
func TestLLMUnavailableStopsRun(t *testing.T) {
	for mode, want := range map[string]string{"fail": "command failed", "slow": "timed out", "huge": "1 MiB"} {
		t.Run(mode, func(t *testing.T) {
			root, log := llmFixture(t, mode, "cli")
			out, err := GenerateDocs(root, []string{"demo"})
			if err != nil || len(out.Prose) != 0 {
				t.Fatalf("%v prose %v", err, out.Prose)
			}
			if len(out.LLMWarnings) != 1 || !strings.Contains(out.LLMWarnings[0], want) {
				t.Fatalf("warnings %v, want one naming %q", out.LLMWarnings, want)
			}
			if n := callCount(t, log); n > 1 {
				t.Fatalf("%d calls, want 1", n)
			}
		})
	}
}

// A timed-out command's children die with it.
func TestLLMTimeoutKillsChildren(t *testing.T) {
	root, log := llmFixture(t, "orphan", "cli")
	if _, err := GenerateDocs(root, []string{"demo"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(log + ".pid")
	if err != nil {
		t.Fatalf("the command left no pid: %v", err)
	}
	pid := strings.TrimSpace(string(raw))
	for i := 0; i < 20; i++ {
		if exec.Command("kill", "-0", pid).Run() != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	exec.Command("kill", "-9", pid).Run()
	t.Fatalf("child %s still running after the timeout", pid)
}
