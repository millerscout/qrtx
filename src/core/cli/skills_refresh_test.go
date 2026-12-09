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

func TestSkillsRefreshBlankAnswerTakesDefaultAndEOFLeavesUnset(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	withTerminal(t, "\n")
	if _, _, err := run(t, "skills", "refresh"); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := qrtx.LoadRepoConfig(root); cfg.PRMode != "change" {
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
	if err != nil || !strings.Contains(out, "new option not set") {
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
