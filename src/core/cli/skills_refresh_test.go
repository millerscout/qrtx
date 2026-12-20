package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
)

func withTerminal(t *testing.T, input string) {
	t.Helper()
	prev, prevIn := isTerminal, promptIn
	isTerminal = func() bool { return true }
	promptIn, promptReader = strings.NewReader(input), nil
	t.Cleanup(func() { isTerminal, promptIn, promptReader = prev, prevIn, nil })
}

func TestSkillsRefreshAsksForNewOptionOnTerminal(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(root, qrtx.RepoConfigFile)
	if err := os.WriteFile(cfg, []byte("# mine\nproject: p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withTerminal(t, "phase\n")
	out, _, err := run(t, "skills", "refresh")
	if err != nil || !strings.Contains(out, "set pr_mode: phase") {
		t.Fatalf("refresh: %q %v", out, err)
	}
	got, _ := os.ReadFile(cfg)
	if string(got) != "# mine\nproject: p\npr_mode: phase\n" {
		t.Fatalf("config %q", got)
	}
	// Asked once: the key is present now.
	withTerminal(t, "")
	if out, _, err := run(t, "skills", "refresh"); err != nil || strings.Contains(out, "pr_mode") {
		t.Fatalf("asked again: %q %v", out, err)
	}
}

func TestSkillsRefreshAsksAboutPRSync(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(root, qrtx.RepoConfigFile)
	if err := os.WriteFile(cfg, []byte("# mine\npr_mode: change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// S3: an answer outside off, rebase and merge is refused and the key stays unset.
	withTerminal(t, "squash\n")
	out, _, err := run(t, "skills", "refresh")
	if err != nil || !strings.Contains(out, "pr_sync must be off or rebase or merge") || !strings.Contains(out, "pr_sync left unset") {
		t.Fatalf("bad answer: %q %v", out, err)
	}
	if got, _ := os.ReadFile(cfg); string(got) != "# mine\npr_mode: change\n" {
		t.Fatalf("config changed: %q", got)
	}
	// S1: a good answer is appended after every earlier byte.
	withTerminal(t, "merge\n")
	out, _, err = run(t, "skills", "refresh")
	if err != nil || !strings.Contains(out, "set pr_sync: merge in .sdd.yaml") {
		t.Fatalf("refresh: %q %v", out, err)
	}
	if got, _ := os.ReadFile(cfg); string(got) != "# mine\npr_mode: change\npr_sync: merge\n" {
		t.Fatalf("config %q", got)
	}
	// S4: asked once; the key is present now.
	withTerminal(t, "rebase\n")
	if out, _, err := run(t, "skills", "refresh"); err != nil || strings.Contains(out, "pr_sync") {
		t.Fatalf("asked again: %q %v", out, err)
	}
	if got, _ := os.ReadFile(cfg); string(got) != "# mine\npr_mode: change\npr_sync: merge\n" {
		t.Fatalf("config changed after the key was set: %q", got)
	}
}

func TestSkillsRefreshBlankAnswerTakesDefaultAndEOFLeavesUnset(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	withTerminal(t, "\n\n")
	if _, _, err := run(t, "skills", "refresh"); err != nil {
		t.Fatal(err)
	}
	// S2: a blank answer takes each default, pr_sync's being off.
	if cfg, _ := qrtx.LoadRepoConfig(root); cfg.PRMode != "change" || cfg.PRSync != "off" {
		t.Fatalf("blank answer: %+v", cfg)
	}
	os.Remove(filepath.Join(root, qrtx.RepoConfigFile))
	withTerminal(t, "")
	if out, _, err := run(t, "skills", "refresh"); err != nil || !strings.Contains(out, "left unset") {
		t.Fatalf("eof: %q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(root, qrtx.RepoConfigFile)); err == nil {
		t.Fatal("wrote config on EOF")
	}
}

func TestSkillsRefreshNeverWritesConfigWithoutTerminalOrWithNoPrompt(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	noTerminal(t)
	out, _, err := run(t, "skills", "refresh")
	// S5: both keys are listed, neither is asked about.
	if err != nil || !strings.Contains(out, "new option not set") || !strings.Contains(out, "pr_sync") {
		t.Fatalf("no terminal: %q %v", out, err)
	}
	withTerminal(t, "phase\n")
	if _, _, err := run(t, "skills", "refresh", "--no-prompt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, qrtx.RepoConfigFile)); err == nil {
		t.Fatal("wrote config without a prompt")
	}
}

// End of input on the replace question records nothing, so the next run asks
// again; an unwritable .sdd.yaml is listed, not asked about.
func TestSkillsRefreshEOFAndUnwritableConfig(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(root, ".claude", "skills", "sdd-propose", "SKILL.md")
	if err := os.WriteFile(skill, []byte("old copy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stampPath := filepath.Join(root, ".claude", "skills", ".qrtx-skills.json")
	os.Remove(stampPath)
	cfg := filepath.Join(root, qrtx.RepoConfigFile)
	if err := os.WriteFile(cfg, []byte("{project: x}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withTerminal(t, "")
	out, _, err := run(t, "skills", "refresh")
	if err != nil || !strings.Contains(out, "by hand") {
		t.Fatalf("unwritable config: %q %v", out, err)
	}
	if raw, _ := os.ReadFile(stampPath); strings.Contains(string(raw), `"kept"`) {
		t.Fatalf("EOF recorded a choice: %s", raw)
	}
	if got, _ := os.ReadFile(cfg); string(got) != "{project: x}\n" {
		t.Fatalf("config changed: %q", got)
	}
}

func TestSkillsRefreshWithoutSkillsDoesNothing(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	noTerminal(t)
	out, _, err := run(t, "skills", "refresh")
	if err != nil || !strings.Contains(out, "no sdd skills installed") {
		t.Fatalf("%q %v", out, err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("wrote %v", entries)
	}
}

func TestStaleSkillsNote(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if staleSkillsNote() != "" {
		t.Fatal("note without skills")
	}
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	if n := staleSkillsNote(); n != "" {
		t.Fatalf("note right after install: %q", n)
	}
	os.Remove(filepath.Join(root, ".claude", "skills", ".qrtx-skills.json"))
	if n := staleSkillsNote(); !strings.Contains(n, "skills refresh") {
		t.Fatalf("no note without a stamp: %q", n)
	}
	noTerminal(t)
	if _, _, err := run(t, "skills", "refresh"); err != nil {
		t.Fatal(err)
	}
	if n := staleSkillsNote(); n != "" {
		t.Fatalf("note after refresh: %q", n)
	}
}

// S5: skills install and init both write the stamp with the version and one
// hash per skill.
func TestStampWritten(t *testing.T) {
	for _, args := range [][]string{{"skills", "install"}, {"init", "--no-constitution"}} {
		root := t.TempDir()
		t.Setenv(qrtx.EnvRepo, root)
		if _, _, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		raw, err := os.ReadFile(filepath.Join(root, ".claude", "skills", ".qrtx-skills.json"))
		if err != nil {
			t.Fatalf("%v: no stamp: %v", args, err)
		}
		var st struct {
			Version string
			Skills  map[string]string
		}
		if err := json.Unmarshal(raw, &st); err != nil {
			t.Fatal(err)
		}
		if st.Version != qrtx.CurrentVersion() || len(st.Skills) != len(skills.Names) {
			t.Fatalf("%v: stamp %+v", args, st)
		}
		for _, name := range skills.Names {
			if len(st.Skills[name]) != 64 {
				t.Fatalf("%v: %s hash %q", args, name, st.Skills[name])
			}
		}
	}
}

// skills-refresh-home S1 to S7: the root whose .claude/skills is the global
// skills directory is no project for skills refresh, init and skills install.
func TestHomeIsNoProject(t *testing.T) {
	setup := func(t *testing.T) string {
		projectsFile(t)
		tempCreds(t)
		home := staleProject(t, false)
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
		t.Setenv(qrtx.EnvRepo, home)
		return home
	}
	same := func(t *testing.T, home string, snap map[string]string) {
		t.Helper()
		now := tree(t, home)
		if len(now) != len(snap) {
			t.Fatalf("files under the home directory changed: %d -> %d", len(snap), len(now))
		}
		for p, h := range snap {
			if now[p] != h {
				t.Fatalf("%s changed", p)
			}
		}
	}

	t.Run("skills refresh", func(t *testing.T) {
		home := setup(t)
		withTerminal(t, "") // a question would find no answer
		snap := tree(t, home)
		out, _, err := run(t, "skills", "refresh")
		if err != nil || !strings.Contains(out, home+": not a project") || !strings.Contains(out, "qrtx update") {
			t.Fatalf("%v\n%s", err, out)
		}
		if strings.Contains(out, "?") {
			t.Fatalf("a question was asked:\n%s", out)
		}
		same(t, home, snap)
	})

	t.Run("init and skills install refuse", func(t *testing.T) {
		home := setup(t)
		noTerminal(t)
		snap := tree(t, home)
		for _, args := range [][]string{
			{"init"},
			{"init", "--no-skills"},
			{"init", "--tracker", "file"},
			{"skills", "install"},
			{"skills", "install", "--force"},
			{"skills", "install", "--hooks"},
		} {
			out, _, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), "not a project") || !strings.Contains(err.Error(), "qrtx install") {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
			same(t, home, snap)
		}
		if got, _ := qrtx.Projects(); len(got) != 0 {
			t.Fatalf("remembered %v", got)
		}
	})

	t.Run("named directory and global hooks still work", func(t *testing.T) {
		setup(t)
		noTerminal(t)
		fakeQrtxOnPath(t)
		dir := filepath.Join(t.TempDir(), "skills")
		if out, _, err := run(t, "skills", "install", "--dir", dir); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "sdd-propose", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		if out, _, err := run(t, "skills", "install", "--hooks", "--global"); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})

	t.Run("config dir elsewhere", func(t *testing.T) {
		home := setup(t)
		noTerminal(t)
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude"))
		if out, _, err := run(t, "skills", "refresh"); err != nil || strings.Contains(out, "not a project") {
			t.Fatalf("%v\n%s", err, out)
		}
		bundled, _ := skills.Read("sdd-apply")
		if skillText(t, home, "sdd-apply") != string(bundled) {
			t.Fatal("skills refresh did not refresh the project")
		}
		if out, _, err := run(t, "skills", "install", "--force"); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if out, _, err := run(t, "init"); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})

	t.Run("stale note", func(t *testing.T) {
		setup(t)
		if note := staleSkillsNote(); note != "" {
			t.Fatalf("note in the home directory: %s", note)
		}
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude"))
		if note := staleSkillsNote(); !strings.Contains(note, "skills refresh") {
			t.Fatalf("no note in a project: %q", note)
		}
	})
}
