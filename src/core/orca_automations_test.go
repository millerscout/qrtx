package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// orca-automations S10, S3, S4, S7.
func TestOrcaAutomationNames(t *testing.T) {
	root := pickRepo(t)
	f := newFakeOrca(t, root)

	// An entry as `orca automations list --json` answered after a real create
	// (Orca 1.4.304), trimmed to the fields that matter here.
	f.answer("automations_list", `{"automations":[{"id":"a825fb76-23d0-4663-b310-9ac9900dbfb5","name":"a b","agentId":"claude","enabled":false,"extraAgentArgs":"--model claude-sonnet-5-6 --effort low"},{"name":"c"}],"items":[],"orphanCount":0}`)
	got, err := OrcaAutomationNames(f.cli)
	if err != nil || strings.Join(got, "|") != "a b|c" {
		t.Fatalf("names %q err %v", got, err)
	}

	f.answer("automations_list", `{"automations":[],"items":[],"orphanCount":0}`)
	if got, err := OrcaAutomationNames(f.cli); err != nil || len(got) != 0 {
		t.Fatalf("empty list: %q %v", got, err)
	}

	for _, bad := range []string{`{"automations":[{"name":"ok"},{"id":"x"}]}`, `{"automations":[{"name":7}]}`, `{"automations":[{"name":""}]}`} {
		f.answer("automations_list", bad)
		if _, err := OrcaAutomationNames(f.cli); err == nil || !strings.Contains(err.Error(), "could not be read") {
			t.Fatalf("%s: err %v", bad, err)
		}
	}

	t.Run("apply creates only the absent and never twice", func(t *testing.T) {
		p, err := PlanOrcaAutomations(root, "")
		if err != nil {
			t.Fatal(err)
		}
		f.answer("automations_create", `{}`)
		f.answer("automations_list", map[string]any{"automations": []any{map[string]any{"name": p.Items[1].Name}}})
		var said []string
		if err := OrcaAutomationsApply(p, func(s string) { said = append(said, s) }); err != nil {
			t.Fatal(err)
		}
		if strings.Join(said, "|") != "update: created|outbox: exists|backlog: created" {
			t.Fatalf("said %q", said)
		}
		if n := len(f.called("automations|create|")); n != 2 {
			t.Fatalf("created %d", n)
		}
	})

	t.Run("an unreadable list creates nothing", func(t *testing.T) {
		p, _ := PlanOrcaAutomations(root, "")
		before := len(f.called("automations|create|"))
		f.answer("automations_list", `{"automations":[{"id":"x"}]}`)
		if err := OrcaAutomationsApply(p, func(string) {}); err == nil {
			t.Fatal("no error")
		}
		f.answer("automations_list", `{}`)
		f.file("automations_list.exit", "1")
		if err := OrcaAutomationsApply(p, func(string) {}); err == nil {
			t.Fatal("no error on a failing list")
		}
		if n := len(f.called("automations|create|")); n != before {
			t.Fatalf("created %d more", n-before)
		}
	})

	t.Run("no CLI creates nothing", func(t *testing.T) {
		p := &OrcaAutomations{CLI: "orca"}
		if err := OrcaAutomationsApply(p, func(string) {}); err == nil {
			t.Fatal("no error")
		}
	})
}

// orca-automations S1, S2, S6, S8, S11.
func TestOrcaAutomationLines(t *testing.T) {
	root := pickRepo(t)
	f := newFakeOrca(t, root)

	p, err := PlanOrcaAutomations(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 3 || !p.Found || p.Main != root {
		t.Fatalf("plan %+v", p)
	}
	proj := projectName(root, RepoConfig{})
	for i, want := range []string{"update", "outbox", "backlog"} {
		it := p.Items[i]
		if it.Recipe != want || it.Name != "qrtx "+want+" "+proj {
			t.Errorf("item %d: %+v", i, it)
		}
		for _, w := range []string{f.cli, "automations create", "--provider claude", "--workspace path:" + root, "--model " + DefaultHandoffModel} {
			if !strings.Contains(it.Line, w) {
				t.Errorf("%s lacks %q:\n%s", want, w, it.Line)
			}
		}
	}
	if len(f.calls()) != 0 {
		t.Fatalf("called Orca: %q", f.calls())
	}

	one, err := PlanOrcaAutomations(root, "outbox")
	if err != nil || len(one.Items) != 1 || one.Items[0].Recipe != "outbox" {
		t.Fatalf("one %+v %v", one, err)
	}
	_, err = PlanOrcaAutomations(root, "nope")
	wantErr(t, err, "update", "outbox", "backlog")

	t.Run("S6 prompts only report", func(t *testing.T) {
		for _, r := range OrcaRecipes {
			low := strings.ToLower(r.Prompt)
			for _, bad := range []string{"commit", "push", "tracker close", "--drop", "change archive", "archive", "delete", "edit"} {
				if strings.Contains(low, bad) {
					t.Errorf("%s prompt holds %q", r.Name, bad)
				}
			}
			if !strings.Contains(low, "report only") {
				t.Errorf("%s prompt does not say report only", r.Name)
			}
		}
	})

	t.Run("S8 model and effort", func(t *testing.T) {
		for cfg, want := range map[string][]string{
			"handoff_model: off\nhandoff_effort: high\n":      {"", ""},
			"handoff_model: inherit\n":                        {"", ""},
			"handoff_model: claude-x\nhandoff_effort: high\n": {"--model claude-x", "--effort high"},
			"handoff_model: claude-x\n":                       {"--model claude-x", ""},
		} {
			dir := pickRepo(t)
			writeAt(t, filepath.Join(dir, ".sdd.yaml"), cfg)
			q, err := PlanOrcaAutomations(dir, "")
			if err != nil {
				t.Fatal(err)
			}
			line := q.Items[0].Line
			// Orca rejects --model and --effort on a project automation.
			for _, a := range q.Items[0].Args {
				if a == "--model" || a == "--effort" {
					t.Errorf("%q: a bare %s flag:\n%s", cfg, a, line)
				}
			}
			for i, flag := range []string{"--model", "--effort"} {
				if want[i] == "" && strings.Contains(line, flag) {
					t.Errorf("%q: line has %s:\n%s", cfg, flag, line)
				}
				if want[i] != "" && !strings.Contains(line, want[i]) {
					t.Errorf("%q: line lacks %s:\n%s", cfg, want[i], line)
				}
			}
		}
	})

	t.Run("S11 linked worktree names the main checkout", func(t *testing.T) {
		wt := pickWorktree(t, root, "side")
		q, err := PlanOrcaAutomations(wt, "")
		if err != nil || q.Main != root || !strings.Contains(q.Items[0].Line, "path:"+root) {
			t.Fatalf("main %q err %v", q.Main, err)
		}
		if q.Items[0].Name != p.Items[0].Name {
			t.Fatalf("name %q from a worktree, %q from the main checkout", q.Items[0].Name, p.Items[0].Name)
		}
	})

	t.Run("no CLI uses the word orca", func(t *testing.T) {
		prev := OrcaBundleCLI
		OrcaBundleCLI = filepath.Join(t.TempDir(), "none")
		t.Cleanup(func() { OrcaBundleCLI = prev })
		git, err := exec.LookPath("git")
		if err != nil {
			t.Skip("no git")
		}
		bin := t.TempDir()
		if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		q, err := PlanOrcaAutomations(root, "")
		if err != nil || q.Found || !strings.HasPrefix(q.Items[0].Line, "orca automations create") {
			t.Fatalf("plan %+v err %v", q, err)
		}
	})
}
