package qrtx

import (
	"encoding/json"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeOrcaScript records each call and answers from <verb>.json in
// $QRTX_TEST_ORCA; <verb>.exit sets the exit code, <verb>.sleep hangs and
// <verb>.sh runs first, to do what Orca would.
const fakeOrcaScript = `#!/bin/sh
dir="$QRTX_TEST_ORCA"
line=""
for a in "$@"; do line="$line$a|"; done
printf '%s\n' "$line" >> "$dir/calls"
verb="$1"
case "$2" in ""|-*) ;; *) verb="$1_$2" ;; esac
[ -f "$dir/$verb.sleep" ] && exec sleep 5
[ -f "$dir/$verb.sh" ] && sh "$dir/$verb.sh"
[ -f "$dir/$verb.json" ] && cat "$dir/$verb.json"
[ "$verb" = open ] && [ -f "$dir/status_after.json" ] && cp "$dir/status_after.json" "$dir/status.json"
[ -f "$dir/$verb.exit" ] && exit "$(cat "$dir/$verb.exit")"
exit 0
`

type fakeOrca struct {
	t   *testing.T
	dir string
	cli string
}

// newFakeOrca puts a fake Orca CLI first on PATH and as the bundle CLI, so no
// test reaches the real app. It answers ready, with root registered.
func newFakeOrca(t *testing.T, root string) fakeOrca {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Orca CLI is a shell script")
	}
	bin, dir := t.TempDir(), t.TempDir()
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	f := fakeOrca{t: t, dir: dir, cli: filepath.Join(bin, name)}
	if err := os.WriteFile(f.cli, []byte(fakeOrcaScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("QRTX_TEST_ORCA", dir)
	prev, wait, poll := OrcaBundleCLI, orcaReadyWait, orcaPoll
	OrcaBundleCLI, orcaPoll = f.cli, 10*time.Millisecond
	t.Cleanup(func() { OrcaBundleCLI, orcaReadyWait, orcaPoll = prev, wait, poll })
	f.answer("status", `{"runtime":{"state":"ready"}}`)
	f.answer("repo_list", map[string]any{"repos": []any{map[string]any{"path": root}}})
	f.answer("repo_add", `{}`)
	f.answer("repo_set", `{}`)
	f.answer("agent_list", `{"agents":[]}`)
	f.answer("agent_launch", `{"outcome":{"kind":"structured"}}`)
	f.answer("open", `{}`)
	return f
}

// answer makes verb reply ok with result, a JSON text or a value.
func (f fakeOrca) answer(verb string, result any) {
	f.t.Helper()
	if s, ok := result.(string); ok {
		result = json.RawMessage(s)
	}
	b, err := json.Marshal(map[string]any{"ok": true, "result": result})
	if err != nil {
		f.t.Fatal(err)
	}
	f.file(verb+".json", string(b))
}

func (f fakeOrca) file(name, body string) {
	f.t.Helper()
	writeAt(f.t, filepath.Join(f.dir, name), body)
}

// agents makes agent list report one agent per checkout with state.
func (f fakeOrca) agents(state string, checkouts ...string) {
	f.t.Helper()
	list := []any{}
	for _, c := range checkouts {
		list = append(list, map[string]any{"state": state, "title": "other work", "worktreeId": "id1::" + c + "::workspace:w1"})
	}
	f.answer("agent_list", map[string]any{"agents": list})
}

// calls returns the recorded calls, one "arg|arg|" line each.
func (f fakeOrca) calls() []string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls"))
	return strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' })
}

func (f fakeOrca) called(prefix string) []string {
	var out []string
	for _, c := range f.calls() {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// orca-projects-repos S1, S3, S5.
func TestOrcaListed(t *testing.T) {
	root := canonicalRoot(t.TempDir())
	f := newFakeOrca(t, root)
	if got, err := OrcaListed(f.cli, root, orcaCallTimeout); err != nil || !got {
		t.Fatalf("listed: %v %v", got, err)
	}
	if got, err := OrcaListed(f.cli, canonicalRoot(t.TempDir()), orcaCallTimeout); err != nil || got {
		t.Fatalf("not listed: %v %v", got, err)
	}
	f.answer("repo_list", `{}`)
	if _, err := OrcaListed(f.cli, root, orcaCallTimeout); err == nil {
		t.Fatal("an answer without repos is not an error")
	}
	f.file("repo_list.sleep", "")
	start := time.Now()
	_, err := OrcaListed(f.cli, root, 200*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no answer after") || time.Since(start) > 4*time.Second {
		t.Fatalf("slow Orca: %v after %s", err, time.Since(start))
	}
}

func orcaPlan(t *testing.T, checkout, status string) {
	t.Helper()
	writeAt(t, filepath.Join(checkout, "sdd", "changes", "demo", "change.sdd.md"),
		"```change\nname: demo\nstatus: "+status+"\nissues: [\"kaneo:x1\"]\n```\n")
}

func commitAll(t *testing.T, checkout string) {
	t.Helper()
	gitIn(t, checkout, "add", "-A")
	gitIn(t, checkout, "commit", "-q", "-m", "plan")
}

func planStart(t *testing.T, root, request string) (*OrcaStart, error) {
	t.Helper()
	return PlanOrcaStart(root, "demo", request, who("A"), time.Now())
}

// startOrca plans and runs, returning what was printed.
func startOrca(t *testing.T, root string) (string, error) {
	t.Helper()
	s, err := planStart(t, root, "")
	if err != nil {
		return "", err
	}
	var out strings.Builder
	err = s.Run(&out, &out)
	return out.String(), err
}

func wantErr(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one holding %q", parts)
	}
	for _, p := range parts {
		if !strings.Contains(err.Error(), p) {
			t.Fatalf("error %q lacks %q", err, p)
		}
	}
}

func TestOrcaStartCheckout(t *testing.T) {
	t.Run("S1 branch worktree", func(t *testing.T) {
		root := pickRepo(t)
		wt := pickWorktree(t, root, "demo")
		orcaPlan(t, wt, "planning")
		f := newFakeOrca(t, root)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		launch := f.called("agent|launch|")
		if len(launch) != 1 || !strings.Contains(launch[0], "--worktree|path:"+wt+"|") || !strings.Contains(launch[0], "--focus|") {
			t.Fatalf("launch calls %q", launch)
		}
		if got := f.called("worktree|"); len(got) != 0 {
			t.Fatalf("made a worktree: %q", got)
		}
	})

	t.Run("S2 one checkout with the uncommitted plan", func(t *testing.T) {
		root := pickRepo(t)
		wt := pickWorktree(t, root, "other")
		orcaPlan(t, wt, "planning")
		newFakeOrca(t, root)
		s, err := planStart(t, root, "")
		if err != nil || s.Checkout != wt {
			t.Fatalf("checkout %+v err %v", s, err)
		}
	})

	t.Run("S2 uncommitted files without a plan", func(t *testing.T) {
		root := pickRepo(t)
		wt := pickWorktree(t, root, "other")
		writeAt(t, filepath.Join(wt, "sdd", "changes", "demo", "notes.md"), "x\n")
		newFakeOrca(t, root)
		s, err := planStart(t, root, "")
		if err != nil || s.Checkout != wt || !strings.Contains(s.Prompt, "/sdd-propose demo") {
			t.Fatalf("checkout %+v err %v", s, err)
		}
	})

	t.Run("a removed plan folder holds nothing", func(t *testing.T) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		commitAll(t, root)
		wt := pickWorktree(t, root, "other")
		if err := os.RemoveAll(filepath.Join(wt, "sdd", "changes", "demo")); err != nil {
			t.Fatal(err)
		}
		newFakeOrca(t, root)
		s, err := planStart(t, root, "")
		if err != nil || s.Checkout == wt {
			t.Fatalf("checkout %+v err %v", s, err)
		}
	})

	t.Run("S2 two with the uncommitted plan", func(t *testing.T) {
		root := pickRepo(t)
		a, b := pickWorktree(t, root, "one"), pickWorktree(t, root, "two")
		orcaPlan(t, a, "planning")
		orcaPlan(t, b, "planning")
		f := newFakeOrca(t, root)
		_, err := planStart(t, root, "")
		wantErr(t, err, a, b)
		if len(f.calls()) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S2 branch without the plan, another holds it uncommitted", func(t *testing.T) {
		root := pickRepo(t)
		branch, other := pickWorktree(t, root, "demo"), pickWorktree(t, root, "two")
		orcaPlan(t, other, "planning")
		newFakeOrca(t, root)
		_, err := planStart(t, root, "")
		wantErr(t, err, branch, other)
	})

	t.Run("S3 only holder of a committed plan", func(t *testing.T) {
		root := pickRepo(t)
		wt := pickWorktree(t, root, "other")
		orcaPlan(t, wt, "planning")
		commitAll(t, wt)
		newFakeOrca(t, root)
		s, err := planStart(t, root, "")
		if err != nil || s.Checkout != wt {
			t.Fatalf("checkout %+v err %v", s, err)
		}
	})

	t.Run("S3 two holders", func(t *testing.T) {
		root := pickRepo(t)
		a := pickWorktree(t, root, "one")
		orcaPlan(t, a, "planning")
		commitAll(t, a)
		b := filepath.Join(filepath.Dir(a), "wt2")
		gitIn(t, root, "worktree", "add", "-q", "-b", "two", b, "one")
		newFakeOrca(t, root)
		_, err := planStart(t, root, "")
		wantErr(t, err, a, b)
	})

}

// created makes worktree create answer a new checkout on branch.
func (f fakeOrca) created(branch string) {
	f.t.Helper()
	f.answer("worktree_create", map[string]any{
		"worktree": map[string]any{"path": "/ws/demo", "branch": "refs/heads/" + branch},
		"launch":   map[string]any{"outcome": map[string]any{"kind": "terminal"}},
	})
}

func TestOrcaStartCreate(t *testing.T) {
	setup := func(t *testing.T) (string, fakeOrca) {
		root := pickRepo(t)
		f := newFakeOrca(t, root)
		f.created("demo")
		return root, f
	}

	t.Run("S4 nothing holds it", func(t *testing.T) {
		root, f := setup(t)
		out, err := startOrca(t, root)
		if err != nil {
			t.Fatal(err)
		}
		made := f.called("worktree|create|")
		if len(made) != 1 || len(f.called("agent|launch|")) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
		for _, want := range []string{"--repo|path:" + root + "|", "--branch|demo|", "--base-branch|main|", "--setup|run|", "--no-parent|", "--agent|claude|", "--prompt|Run /sdd-propose demo"} {
			if !strings.Contains(made[0], want) {
				t.Errorf("create %q lacks %q", made[0], want)
			}
		}
		for _, want := range []string{"setup will run", "/ws/demo", "branch demo"} {
			if !strings.Contains(out, want) {
				t.Errorf("out %q lacks %q", out, want)
			}
		}
	})

	for _, status := range []string{"planning", "applying"} {
		t.Run("S4 plan on the default branch "+status, func(t *testing.T) {
			root, _ := setup(t)
			orcaPlan(t, root, status)
			writeAt(t, filepath.Join(root, "sdd", "changes", "demo", HandoffFile), "## Notes\n")
			commitAll(t, root)
			// The main checkout need not have the default branch out.
			gitIn(t, root, "checkout", "-q", "-b", "side")
			gitIn(t, root, "rm", "-q", "-r", "sdd")
			gitIn(t, root, "commit", "-q", "-m", "without the plan")
			s, err := planStart(t, root, "")
			if err != nil {
				t.Fatal(err)
			}
			model := ""
			if status == "applying" {
				model = DefaultHandoffModel
			}
			if s.Checkout != "" || s.Model != model || !strings.Contains(s.Prompt, "change.sdd.md and sdd/changes/demo/handoff.md first") {
				t.Fatalf("start %+v", s)
			}
		})
	}

	t.Run("S4 another branch name", func(t *testing.T) {
		root, f := setup(t)
		f.created("demo-2")
		out, err := startOrca(t, root)
		wantErr(t, err, "already running", "git -C /ws/demo branch -m demo-2 demo")
		if strings.Contains(out, "started") {
			t.Fatalf("out %q", out)
		}
	})

	t.Run("no agent in the answer", func(t *testing.T) {
		root, f := setup(t)
		f.answer("worktree_create", `{"worktree":{"path":"/ws/demo","branch":"refs/heads/demo"}}`)
		_, err := startOrca(t, root)
		wantErr(t, err, "reports no agent", "orca agent list")
	})

	t.Run("S5 local branch", func(t *testing.T) {
		root, f := setup(t)
		gitIn(t, root, "branch", "demo")
		_, err := planStart(t, root, "")
		wantErr(t, err, "git worktree add", " demo")
		if len(f.calls()) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S5 origin branch", func(t *testing.T) {
		root, _ := setup(t)
		gitIn(t, root, "update-ref", "refs/remotes/origin/demo", "HEAD")
		_, err := planStart(t, root, "")
		wantErr(t, err, "git worktree add --track -b demo", "origin/demo")
	})

	archive := func(t *testing.T, checkout string) {
		writeAt(t, filepath.Join(checkout, "sdd", "changes", "archive", "2026-01-02-demo", "change.sdd.md"), "x\n")
	}

	t.Run("S6 archived in this checkout", func(t *testing.T) {
		root, f := setup(t)
		archive(t, root)
		_, err := planStart(t, root, "")
		wantErr(t, err, "archived", root)
		if len(f.calls()) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S6 archived on the default branch", func(t *testing.T) {
		root, _ := setup(t)
		archive(t, root)
		commitAll(t, root)
		gitIn(t, root, "checkout", "-q", "-b", "side")
		gitIn(t, root, "rm", "-q", "-r", "sdd")
		gitIn(t, root, "commit", "-q", "-m", "without the archive")
		_, err := planStart(t, root, "")
		wantErr(t, err, "archived on main")
	})

	t.Run("S6 archived in the checkout on the branch", func(t *testing.T) {
		root, _ := setup(t)
		wt := pickWorktree(t, root, "demo")
		archive(t, wt)
		_, err := planStart(t, root, "")
		wantErr(t, err, "archived", wt)
	})

	t.Run("S6 archived in the chosen checkout", func(t *testing.T) {
		root, _ := setup(t)
		wt := pickWorktree(t, root, "other")
		orcaPlan(t, wt, "planning")
		archive(t, wt)
		_, err := planStart(t, root, "")
		wantErr(t, err, "archived", wt)
	})

	t.Run("S6 another slug archived", func(t *testing.T) {
		root, _ := setup(t)
		writeAt(t, filepath.Join(root, "sdd", "changes", "archive", "2026-01-02-other-demo", "change.sdd.md"), "x\n")
		if _, err := planStart(t, root, ""); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("S7 request", func(t *testing.T) {
		root, _ := setup(t)
		s, err := planStart(t, root, "add a panel")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(s.Prompt, "add a panel") || s.Model != "" || slices.Contains(s.createArgs(), "--model") {
			t.Fatalf("prompt %q model %q", s.Prompt, s.Model)
		}
	})

	t.Run("S12 linked issue of a plan on the default branch", func(t *testing.T) {
		root, f := setup(t)
		orcaPlan(t, root, "planning")
		commitAll(t, root)
		gitIn(t, root, "checkout", "-q", "-b", "side")
		gitIn(t, root, "rm", "-q", "-r", "sdd")
		gitIn(t, root, "commit", "-q", "-m", "without the plan")
		if err := Claim(root, who("B"), "kaneo:x1", false, time.Now(), false); err != nil {
			t.Fatal(err)
		}
		_, err := planStart(t, root, "")
		wantErr(t, err, "B", "kaneo:x1")
		if len(f.calls()) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	for name, tc := range map[string]struct {
		file, body, want string
	}{
		"S14 ok false": {"worktree_create.json", `{"ok":false,"error":{"code":"boom","data":{"operationId":"op-7"}}}`, "op-7"},
		"S14 exit":     {"worktree_create.exit", "3", "exit status 3"},
		"S14 timeout":  {"worktree_create.sleep", "", "no answer"},
		"S14 garbage":  {"worktree_create.json", `{"ok":true,"result":{}}`, "unreadable"},
	} {
		t.Run(name, func(t *testing.T) {
			root, f := setup(t)
			f.file(tc.file, tc.body)
			if tc.file == "worktree_create.sleep" {
				prev := orcaLaunchTimeout
				orcaLaunchTimeout = 500 * time.Millisecond
				t.Cleanup(func() { orcaLaunchTimeout = prev })
			}
			out, err := startOrca(t, root)
			wantErr(t, err, tc.want, "orca agent list")
			if len(f.called("worktree|create|")) != 1 || strings.Contains(out, "started") {
				t.Fatalf("calls %q out %q", f.calls(), out)
			}
		})
	}

	t.Run("S15 dry run", func(t *testing.T) {
		root, f := setup(t)
		s, err := planStart(t, root, "")
		if err != nil {
			t.Fatal(err)
		}
		got := s.Target() + "\n" + strings.Join(s.Commands(), "\n")
		for _, want := range []string{"new Orca workspace on branch demo from main", "worktree create", "/sdd-propose demo"} {
			if !strings.Contains(got, want) {
				t.Errorf("%q lacks %q", got, want)
			}
		}
		if strings.Contains(got, "agent launch") || len(f.calls()) != 0 {
			t.Fatalf("%s\ncalls %q", got, f.calls())
		}
	})
}

func TestOrcaStartPrompt(t *testing.T) {
	const read = "read sdd/changes/demo/change.sdd.md and sdd/changes/demo/handoff.md first"
	setup := func(t *testing.T, status string, handoff bool) (root, wt string) {
		root = pickRepo(t)
		wt = pickWorktree(t, root, "demo")
		if status != "" {
			orcaPlan(t, wt, status)
		}
		if handoff {
			writeAt(t, filepath.Join(wt, "sdd", "changes", "demo", HandoffFile), "## Notes\n")
		}
		newFakeOrca(t, root)
		return root, wt
	}
	plan := func(t *testing.T, root, request string) *OrcaStart {
		s, err := planStart(t, root, request)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	// The prompt of S7 for a branch checkout with no plan.
	t.Run("no plan", func(t *testing.T) {
		root, _ := setup(t, "", false)
		s := plan(t, root, "add a panel")
		if !strings.Contains(s.Prompt, "/sdd-propose demo") || !strings.HasSuffix(s.Prompt, "add a panel") || s.Model != "" {
			t.Fatalf("prompt %q model %q", s.Prompt, s.Model)
		}
	})

	for _, status := range []string{"planning", "applying"} {
		t.Run("S8 "+status, func(t *testing.T) {
			root, _ := setup(t, status, true)
			s := plan(t, root, "")
			for _, want := range []string{read, "/sdd-apply demo", "/sdd-propose demo"} {
				if !strings.Contains(s.Prompt, want) {
					t.Errorf("prompt %q lacks %q", s.Prompt, want)
				}
			}
			model := ""
			if status == "applying" {
				model = DefaultHandoffModel
			}
			if s.Model != model {
				t.Errorf("model %q, want %q", s.Model, model)
			}
		})
	}

	t.Run("S8 planning without handoff", func(t *testing.T) {
		root, _ := setup(t, "planning", false)
		if s := plan(t, root, ""); strings.Contains(s.Prompt, HandoffFile) {
			t.Fatalf("prompt %q", s.Prompt)
		}
	})

	t.Run("S8 complete", func(t *testing.T) {
		root, _ := setup(t, "complete", true)
		want, err := HandoffPromptFor("demo", HandoffRoleValidate)
		if err != nil {
			t.Fatal(err)
		}
		if s := plan(t, root, ""); s.Prompt != want || s.Model != DefaultHandoffModel {
			t.Fatalf("prompt %q model %q", s.Prompt, s.Model)
		}
	})

	t.Run("S8 complete without handoff", func(t *testing.T) {
		root, _ := setup(t, "complete", false)
		s := plan(t, root, "")
		if strings.Contains(s.Prompt, HandoffFile) || !strings.HasPrefix(s.Prompt, "Validate and archive change demo.") || !strings.Contains(s.Prompt, "/sdd-archive demo") {
			t.Fatalf("prompt %q", s.Prompt)
		}
	})
}

func TestOrcaStartReady(t *testing.T) {
	setup := func(t *testing.T) (string, fakeOrca) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		return root, newFakeOrca(t, root)
	}

	t.Run("S9 closed", func(t *testing.T) {
		root, f := setup(t)
		f.answer("status", `{"runtime":{"state":"not_running"}}`)
		f.file("status_after.json", `{"ok":true,"result":{"runtime":{"state":"ready"}}}`)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		if len(f.called("open|")) != 1 || len(f.called("agent|launch|")) != 1 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S9 ready already", func(t *testing.T) {
		root, f := setup(t)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		if len(f.called("open|")) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S9 never ready", func(t *testing.T) {
		root, f := setup(t)
		f.answer("status", `{"runtime":{"state":"graph_not_ready"}}`)
		orcaReadyWait = 100 * time.Millisecond
		_, err := startOrca(t, root)
		wantErr(t, err, "not ready", "graph_not_ready")
		if len(f.called("repo|")) != 0 || len(f.called("agent|")) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S10 not registered", func(t *testing.T) {
		root, f := setup(t)
		f.answer("repo_list", `{"repos":[{"path":"/somewhere/else"}]}`)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		add, set := f.called("repo|add|"), f.called("repo|set|")
		if len(add) != 1 || !strings.Contains(add[0], "--path|"+root+"|--kind|git|") {
			t.Fatalf("add %q", add)
		}
		if len(set) != 1 || !strings.Contains(set[0], "--repo|path:"+root+"|--external-worktree-visibility|show|") {
			t.Fatalf("set %q", set)
		}
	})

	t.Run("S10 registered through a symlink", func(t *testing.T) {
		root, f := setup(t)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(root, link); err != nil {
			t.Skipf("symlink: %v", err)
		}
		f.answer("repo_list", map[string]any{"repos": []any{map[string]any{"path": link}}})
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		if len(f.called("repo|add|")) != 0 || len(f.called("repo|set|")) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S11 no CLI", func(t *testing.T) {
		root, f := setup(t)
		s, err := planStart(t, root, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", t.TempDir())
		OrcaBundleCLI = filepath.Join(t.TempDir(), "missing")
		before := stateBytes(t, root)
		err = s.Run(io.Discard, io.Discard)
		wantErr(t, err, "on PATH", s.Prompt)
		if runtime.GOOS == "darwin" {
			wantErr(t, err, OrcaBundleCLI)
		}
		if len(f.calls()) != 0 || !slices.Equal(before, stateBytes(t, root)) {
			t.Fatalf("something was written: %q", f.calls())
		}
	})
}

func TestOrcaStartGuards(t *testing.T) {
	setup := func(t *testing.T) (root, wt string, f fakeOrca) {
		root = pickRepo(t)
		wt = pickWorktree(t, root, "demo")
		orcaPlan(t, wt, "planning")
		return root, wt, newFakeOrca(t, root)
	}
	claim := func(t *testing.T, root, session, key string) {
		if err := Claim(root, who(session), key, false, time.Now(), false); err != nil {
			t.Fatal(err)
		}
	}

	for name, key := range map[string]string{"task": "demo/1.1", "issue": "kaneo:x1"} {
		t.Run("S12 claimed "+name, func(t *testing.T) {
			root, _, f := setup(t)
			claim(t, root, "B", key)
			_, err := planStart(t, root, "")
			wantErr(t, err, "B", key)
			if len(f.calls()) != 0 {
				t.Fatalf("calls %q", f.calls())
			}
		})
	}

	t.Run("S12 own claim and another change", func(t *testing.T) {
		root, _, _ := setup(t)
		claim(t, root, "A", "demo/1.1")
		claim(t, root, "B", "demonstration/1.1")
		if _, err := planStart(t, root, ""); err != nil {
			t.Fatal(err)
		}
	})

	for _, state := range []string{"working", "blocked", "waiting"} {
		t.Run("S13 "+state, func(t *testing.T) {
			root, wt, f := setup(t)
			f.agents(state, wt)
			_, err := startOrca(t, root)
			wantErr(t, err, state, wt)
			if len(f.called("agent|launch|")) != 0 {
				t.Fatalf("calls %q", f.calls())
			}
		})
	}

	t.Run("S13 a refused start registers nothing", func(t *testing.T) {
		root, wt, f := setup(t)
		f.answer("repo_list", `{"repos":[]}`)
		f.agents("working", wt)
		_, err := startOrca(t, root)
		wantErr(t, err, "working")
		if len(f.called("repo|add|")) != 0 || len(f.called("repo|set|")) != 0 {
			t.Fatalf("calls %q", f.calls())
		}
	})

	t.Run("S13 done and elsewhere", func(t *testing.T) {
		root, wt, f := setup(t)
		f.agents("done", wt)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		f.agents("working", root)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("S13 another checkout with the uncommitted plan", func(t *testing.T) {
		root, _, f := setup(t)
		other := pickWorktree(t, root, "two")
		orcaPlan(t, other, "planning")
		f.agents("working", other)
		_, err := startOrca(t, root)
		wantErr(t, err, other)
	})

	t.Run("live session in the checkout is named", func(t *testing.T) {
		root, wt, _ := setup(t)
		there := SessionInfo{ID: "C", Worktree: wt, Branch: "demo"}
		if _, err := Heartbeat(root, there, time.Now(), false); err != nil {
			t.Fatal(err)
		}
		s, err := planStart(t, root, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(s.Warnings, "\n"); !strings.Contains(got, "session C") {
			t.Fatalf("warnings %q", got)
		}
	})
}

func TestOrcaStartFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		file, body string
		wants      []string
	}{
		"S14 ok false": {"agent_launch.json", `{"ok":false,"error":{"code":"boom","data":{"operationId":"op-7"}}}`, []string{"boom", "op-7"}},
		"S14 exit":     {"agent_launch.exit", "3", []string{"exit status 3"}},
		"S14 timeout":  {"agent_launch.sleep", "", []string{"no answer"}},
		"S14 garbage":  {"agent_launch.json", "not json", []string{"not json"}},
		"no agent":     {"agent_launch.json", `{"ok":true,"result":{}}`, []string{"reports no agent"}},
		"unknown kind": {"agent_launch.json", `{"ok":true,"result":{"outcome":{"kind":"failed"}}}`, []string{"reports no agent"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := pickRepo(t)
			orcaPlan(t, root, "planning")
			f := newFakeOrca(t, root)
			f.file(tc.file, tc.body)
			// Only the hanging case gets a short wait, so that a loaded machine
			// cannot time out the others.
			if tc.file == "agent_launch.sleep" {
				prev := orcaLaunchTimeout
				orcaLaunchTimeout = 500 * time.Millisecond
				t.Cleanup(func() { orcaLaunchTimeout = prev })
			}
			out, err := startOrca(t, root)
			wantErr(t, err, append(tc.wants, "orca agent list")...)
			if len(f.called("agent|launch|")) != 1 || strings.Contains(out, "started") {
				t.Fatalf("calls %q out %q", f.calls(), out)
			}
		})
	}
}

// The agent always starts as a chat (S1, S2, S3, S8); a terminal answer is
// still a start and is said so (S4, S5, S6).
func TestOrcaStartSurface(t *testing.T) {
	const surface = "--surface|chat|--prompt|"
	t.Run("S1 S8 launch pins chat before the prompt", func(t *testing.T) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		f := newFakeOrca(t, root)
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		launch := f.called("agent|launch|")
		if len(launch) != 1 || !strings.Contains(launch[0], surface) || !strings.HasSuffix(launch[0], "--focus|--json|") {
			t.Fatalf("launch %q", launch)
		}
	})

	t.Run("S2 S8 create pins chat before the prompt", func(t *testing.T) {
		root := pickRepo(t)
		f := newFakeOrca(t, root)
		f.created("demo")
		if _, err := startOrca(t, root); err != nil {
			t.Fatal(err)
		}
		made := f.called("worktree|create|")
		if len(made) != 1 || !strings.Contains(made[0], "--agent|claude|") || !strings.Contains(made[0], "--setup|run|") || !strings.Contains(made[0], surface) {
			t.Fatalf("create %q", made)
		}
	})

	t.Run("S3 dry run prints the flag and calls nothing", func(t *testing.T) {
		for name, checkout := range map[string]bool{"launch": true, "create": false} {
			root := pickRepo(t)
			if checkout {
				orcaPlan(t, root, "planning")
			}
			f := newFakeOrca(t, root)
			s, err := planStart(t, root, "")
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(s.Commands(), "\n"); !strings.Contains(got, "--surface chat") {
				t.Errorf("%s: commands lack --surface chat:\n%s", name, got)
			}
			if len(f.calls()) != 0 {
				t.Errorf("%s: calls %q", name, f.calls())
			}
		}
	})

	const said = "Orca opened it in a terminal, not a chat"
	t.Run("S4 launch answers terminal", func(t *testing.T) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		f := newFakeOrca(t, root)
		f.answer("agent_launch", `{"outcome":{"kind":"terminal"}}`)
		out, err := startOrca(t, root)
		if err != nil || len(f.called("agent|launch|")) != 1 || !strings.Contains(out, "started Claude in") || !strings.Contains(out, said) {
			t.Fatalf("err %v calls %q out %q", err, f.calls(), out)
		}
	})

	t.Run("S5 create answers terminal", func(t *testing.T) {
		root := pickRepo(t)
		f := newFakeOrca(t, root)
		f.created("demo") // answers terminal
		out, err := startOrca(t, root)
		if err != nil || !strings.Contains(out, "started Claude in") || !strings.Contains(out, said) {
			t.Fatalf("err %v out %q", err, out)
		}
	})

	t.Run("S6 structured says nothing of terminals", func(t *testing.T) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		newFakeOrca(t, root) // answers structured
		out, err := startOrca(t, root)
		if err != nil || !strings.Contains(out, "started Claude in") || strings.Contains(out, said) {
			t.Fatalf("err %v out %q", err, out)
		}
	})
}

// S15: the plan of a start names the calls and makes none.
func TestOrcaStartDryRun(t *testing.T) {
	root := pickRepo(t)
	orcaPlan(t, root, "applying")
	f := newFakeOrca(t, root)
	s, err := planStart(t, root, "")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(s.Commands(), "\n")
	for _, want := range []string{"status", "repo list", "repo add", "agent list", "agent launch", "path:" + root, DefaultHandoffModel, "/sdd-apply demo"} {
		if !strings.Contains(got, want) {
			t.Errorf("commands lack %q:\n%s", want, got)
		}
	}
	// In the order Run makes them.
	if strings.Index(got, "agent list") > strings.Index(got, "repo list") {
		t.Errorf("agent list comes after repo list:\n%s", got)
	}
	if len(f.calls()) != 0 {
		t.Fatalf("calls %q", f.calls())
	}
}

// moveRepo is a repository with an uncommitted plan of demo and a fake Orca
// whose `worktree create` makes a real worktree at dest on branch.
func moveRepo(t *testing.T, branch string) (root, dest string, f fakeOrca) {
	t.Helper()
	root = pickRepo(t)
	orcaPlan(t, root, "planning")
	writeAt(t, filepath.Join(root, "sdd", "changes", "demo", "phases", "01.md"), "- [ ] 1.1 x\n")
	writeAt(t, filepath.Join(root, "other.txt"), "mine\n")
	f = newFakeOrca(t, root)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dest = filepath.Join(parent, "demo")
	f.file("worktree_create.sh", "git -C '"+root+"' worktree add -q -b "+branch+" '"+dest+"' main\n")
	f.answer("worktree_create", map[string]any{"worktree": map[string]any{"path": dest, "branch": "refs/heads/" + branch}})
	return root, dest, f
}

func moveDemo(t *testing.T, root string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := MoveWorkspace(root, "demo", who("A"), &out, &out)
	return out.String(), err
}

// namedTasks makes the tasks of demo name code.go, and doc.md in a nodiff one.
func namedTasks(t *testing.T, root string) {
	t.Helper()
	writeAt(t, filepath.Join(changeDir(root, "demo"), "phases", "01.md"),
		"- [ ] 1.1 write `code.go`\n- [ ] 1.2 read `doc.md`\n{: nodiff}\n")
}

// commitFile writes and commits one file, leaving the plan untracked.
func commitFile(t *testing.T, root, name, body string) {
	t.Helper()
	writeAt(t, filepath.Join(root, name), body)
	gitIn(t, root, "add", "--", name)
	gitIn(t, root, "commit", "-q", "-m", name)
}

// wantRefused plans the move of demo and expects a refusal that changes nothing.
func wantRefused(t *testing.T, root string, f fakeOrca, want ...string) {
	t.Helper()
	plan := demoPlan(t, root)
	_, err := moveDemo(t, root)
	wantErr(t, err, append(want, "not moved", "qrtx change handoff --change demo --delegate --here")...)
	wantPlan(t, root, plan)
	if len(f.calls()) != 0 {
		t.Errorf("calls %q", f.calls())
	}
}

// move-keeps-build S1: a named file that is not committed here.
func TestWorkspaceMoveKeepsUncommitted(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, root string){
		"untracked": func(t *testing.T, root string) { writeAt(t, filepath.Join(root, "code.go"), "x\n") },
		"untracked in a new folder": func(t *testing.T, root string) {
			writeAt(t, filepath.Join(root, "pkg", "code.go"), "x\n")
		},
		"edited": func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			writeAt(t, filepath.Join(root, "code.go"), "y\n")
		},
		"staged and put back": func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			writeAt(t, filepath.Join(root, "code.go"), "y\n")
			gitIn(t, root, "add", "code.go")
			writeAt(t, filepath.Join(root, "code.go"), "x\n")
		},
		"staged, then edited again": func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			writeAt(t, filepath.Join(root, "code.go"), "y\n")
			gitIn(t, root, "add", "code.go")
			writeAt(t, filepath.Join(root, "code.go"), "z\n")
		},
		"deleted": func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			if err := os.Remove(filepath.Join(root, "code.go")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := pickRepo(t)
			orcaPlan(t, root, "planning")
			namedTasks(t, root)
			f := newFakeOrca(t, root)
			setup(t, root)
			wantRefused(t, root, f, "uncommitted", "code.go", "git stash push -u --")
		})
	}
}

// move-keeps-build A3: the way on never names a stash that git refuses.
func TestWorkspaceMoveKeepsStagedAndConflicted(t *testing.T) {
	for name, c := range map[string]struct {
		setup func(t *testing.T, root string)
		want  string
	}{
		"staged deletion": {func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			gitIn(t, root, "rm", "-q", "code.go")
		}, "git restore --staged --"},
		"staged rename": {func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			gitIn(t, root, "mv", "code.go", "new.go")
		}, "git restore --staged --"},
		"conflict": {func(t *testing.T, root string) {
			commitFile(t, root, "code.go", "x\n")
			gitIn(t, root, "checkout", "-q", "-b", "side")
			commitFile(t, root, "code.go", "a\n")
			gitIn(t, root, "checkout", "-q", "main")
			commitFile(t, root, "code.go", "b\n")
			// The merge stops on the conflict, so it exits non-zero.
			// It needs an identity to get that far, which a CI runner has not.
			_, _ = gitOut(root, "-c", "user.name=t", "-c", "user.email=t@example.com", "merge", "-q", "side")
		}, "resolve or abort"},
	} {
		t.Run(name, func(t *testing.T) {
			root := pickRepo(t)
			orcaPlan(t, root, "planning")
			namedTasks(t, root)
			f := newFakeOrca(t, root)
			c.setup(t, root)
			wantRefused(t, root, f, "code.go", c.want)
			_, err := moveDemo(t, root)
			if strings.Contains(err.Error(), "git stash") {
				t.Errorf("offers a stash: %v", err)
			}
			if c.want != "git restore --staged --" {
				return
			}
			// Following the two hints in turn lets the move go ahead.
			pickWorktree(t, root, "demo")
			gitIn(t, root, "restore", "--staged", "--", "code.go")
			wantRefused(t, root, f, "git stash push -u -- code.go")
			gitIn(t, root, "stash", "push", "-q", "-u", "--", "code.go")
			if out, err := moveDemo(t, root); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}

// move-keeps-build S2: a named file committed here and not on the default branch.
func TestWorkspaceMoveKeepsUnmerged(t *testing.T) {
	root := pickRepo(t)
	orcaPlan(t, root, "planning")
	namedTasks(t, root)
	f := newFakeOrca(t, root)
	gitIn(t, root, "checkout", "-q", "-b", "work")
	commitFile(t, root, "code.go", "x\n")
	wantRefused(t, root, f, "not merged into main", "code.go", "merge them")
}

// move-keeps-build S3: any live task claim, the caller's own included.
func TestWorkspaceMoveKeepsClaimed(t *testing.T) {
	root := pickRepo(t)
	orcaPlan(t, root, "planning")
	f := newFakeOrca(t, root)
	claimIn(t, root, "A", "demo/1.1")
	wantRefused(t, root, f, "session A claims demo/1.1")
}

// move-keeps-build S4: what is not a sign of a build lets the move happen.
func TestWorkspaceMoveWithoutSigns(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, root string){
		"a file no task names": func(t *testing.T, root string) { writeAt(t, filepath.Join(root, "mine.go"), "x\n") },
		"a nodiff task's file": func(t *testing.T, root string) { writeAt(t, filepath.Join(root, "doc.md"), "x\n") },
		"a change folder": func(t *testing.T, root string) {
			writeAt(t, filepath.Join(changeDir(root, "other"), "code.go"), "x\n")
		},
		"own plan and card claims": func(t *testing.T, root string) {
			claimIn(t, root, "A", "demo/plan")
			claimIn(t, root, "A", "kaneo:x1")
		},
		"squash merged": func(t *testing.T, root string) { squashed(t, root) },
		"squash merged on origin only": func(t *testing.T, root string) {
			squashed(t, root)
			gitIn(t, root, "update-ref", "refs/remotes/origin/main", "main")
			gitIn(t, root, "branch", "-q", "-f", "main", "main~1")
			// Unmerged work, so that each file is compared with both refs.
			commitFile(t, root, "after.txt", "z\n")
		},
		"squash merged, then other work": func(t *testing.T, root string) {
			squashed(t, root)
			gitIn(t, root, "checkout", "-q", "main")
			commitFile(t, root, "later.txt", "y\n")
			gitIn(t, root, "checkout", "-q", "work")
			commitFile(t, root, "after.txt", "z\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := pickRepo(t)
			orcaPlan(t, root, "planning")
			namedTasks(t, root)
			wt := pickWorktree(t, root, "demo")
			newFakeOrca(t, root)
			setup(t, root)
			want := demoPlan(t, root)
			if out, err := moveDemo(t, root); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			wantPlan(t, wt, want)
		})
	}
}

// squashed leaves root on branch work, whose code.go main holds by a squash.
func squashed(t *testing.T, root string) {
	t.Helper()
	gitIn(t, root, "checkout", "-q", "-b", "work")
	commitFile(t, root, "code.go", "x\n")
	gitIn(t, root, "checkout", "-q", "main")
	gitIn(t, root, "merge", "-q", "--squash", "work")
	gitIn(t, root, "commit", "-q", "-m", "squashed")
	gitIn(t, root, "checkout", "-q", "work")
}

// move-keeps-build S5: a build that starts while the workspace is made.
func TestWorkspaceMoveLooksAgain(t *testing.T) {
	late := func(t *testing.T, script func(root string) string, want string) {
		root, dest, f := moveRepo(t, "demo")
		namedTasks(t, root)
		f.file("worktree_create.sh", "git -C '"+root+"' worktree add -q -b demo '"+dest+"' main\n"+script(root))
		plan := demoPlan(t, root)
		_, err := moveDemo(t, root)
		wantErr(t, err, want, "the plan stays in", "the workspace "+dest+" is left behind")
		wantPlan(t, root, plan)
		if _, err := os.Stat(changeDir(dest, "demo")); !os.IsNotExist(err) {
			t.Errorf("copied anyway: %v", err)
		}
	}
	t.Run("a named file", func(t *testing.T) {
		late(t, func(root string) string { return ": > '" + root + "/code.go'\n" }, "code.go")
	})
	t.Run("a task claim", func(t *testing.T) {
		late(t, func(root string) string {
			// The claim is made and taken back, so that the script can put it in.
			state := filepath.Join(StateDir(root), syncStateFile)
			claimIn(t, root, "A", "demo/1.1")
			saved, err := os.ReadFile(state)
			if err != nil {
				t.Fatal(err)
			}
			if err := Claim(root, who("A"), "demo/1.1", true, time.Now(), false); err != nil {
				t.Fatal(err)
			}
			held := filepath.Join(t.TempDir(), "state")
			writeAt(t, held, string(saved))
			return "cp '" + held + "' '" + state + "'\n"
		}, "session A claims demo/1.1")
	})
}

// move-keeps-build S6, S7: one move of a change at a time.
func TestWorkspaceMoveOneAtATime(t *testing.T) {
	root := pickRepo(t)
	orcaPlan(t, root, "planning")
	wt := pickWorktree(t, root, "demo")
	f := newFakeOrca(t, root)
	want := demoPlan(t, root)

	release, err := lockWorkspaceMove(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	_, err = moveDemo(t, root)
	wantErr(t, err, "another `qrtx workspace move demo` is running", "nothing was changed")
	wantPlan(t, root, want)
	if len(f.calls()) != 0 {
		t.Errorf("calls %q", f.calls())
	}
	release()

	if out, err := moveDemo(t, root); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantPlan(t, wt, want)
	out, err := moveDemo(t, root)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, "again", out, "already in its workspace")
}

const moveHolderEnv = "QRTX_TEST_MOVE_HOLDER"

// The process TestWorkspaceMoveAfterDeath kills; a plain run skips it.
func TestWorkspaceMoveLockHolder(t *testing.T) {
	root := os.Getenv(moveHolderEnv)
	if root == "" {
		t.Skip("run by TestWorkspaceMoveAfterDeath")
	}
	if _, err := lockWorkspaceMove(root, "demo"); err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(root, "held"), "")
	time.Sleep(time.Minute)
}

// move-keeps-build S7: the lock of a killed move does not stay.
func TestWorkspaceMoveAfterDeath(t *testing.T) {
	root := pickRepo(t)
	orcaPlan(t, root, "planning")
	wt := pickWorktree(t, root, "demo")
	newFakeOrca(t, root)
	want := demoPlan(t, root)
	child := exec.Command(os.Args[0], "-test.run=^TestWorkspaceMoveLockHolder$")
	child.Env = append(os.Environ(), moveHolderEnv+"="+root)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	}
	defer stop()
	for until := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(root, "held")); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("the holder did not take the lock")
		}
	}
	_, err := moveDemo(t, root)
	wantErr(t, err, "is running")
	stop()
	if out, err := moveDemo(t, root); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantPlan(t, wt, want)
}

// move-keeps-build D4: the lock is refreshed until it is released.
func TestWorkspaceMoveLockRefreshed(t *testing.T) {
	root := pickRepo(t)
	beat, refresh := moveLockBeat, moveLockRefresh
	defer func() { moveLockBeat, moveLockRefresh = beat, refresh }()
	beats := make(chan string, 100)
	moveLockBeat = time.Millisecond
	moveLockRefresh = func(path string) {
		select {
		case beats <- path:
		default:
		}
	}
	release, err := lockWorkspaceMove(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		select {
		case path := <-beats:
			if filepath.Base(path) != "move-demo.lock" {
				t.Errorf("refreshed %s", path)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("not refreshed")
		}
	}
	release()
	for len(beats) > 0 {
		<-beats
	}
	time.Sleep(20 * time.Millisecond)
	if len(beats) != 0 {
		t.Error("refreshed after release")
	}
}

func wantPlan(t *testing.T, dir string, want map[string]planEntry) {
	t.Helper()
	got, err := planSnapshot(changeDir(dir, "demo"))
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("plan in %s: %v %v, want %v", dir, got, err, want)
	}
}

func demoPlan(t *testing.T, root string) map[string]planEntry {
	t.Helper()
	got, err := planSnapshot(changeDir(root, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// change-workspace S5, S9, S10.
func TestWorkspaceMove(t *testing.T) {
	root, dest, f := moveRepo(t, "demo")
	want := demoPlan(t, root)
	writeAt(t, filepath.Join(root, RepoConfigFile), "handoff_in_app: true\n")
	out, err := moveDemo(t, root)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	create := f.called("worktree|create|")
	if len(create) != 1 {
		t.Fatalf("create %q", create)
	}
	wantAll(t, "create", create[0], "--branch|demo|", "--base-branch|main|", "--setup|run|", "--no-parent|")
	if strings.Contains(create[0], "--agent") {
		t.Errorf("created with an agent: %q", create[0])
	}
	wantPlan(t, dest, want)
	if _, err := os.Stat(changeDir(root, "demo")); !os.IsNotExist(err) {
		t.Errorf("the plan is still in the old folder: %v", err)
	}
	for _, dir := range []string{root, dest} {
		if left, _ := filepath.Glob(filepath.Join(dir, "sdd", ".move-*")); len(left) != 0 {
			t.Errorf("left %q", left)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "other.txt")); string(b) != "mine\n" {
		t.Errorf("other file %q", b)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	wantAll(t, "last line", lines[len(lines)-1], dest, "qrtx change handoff --change demo --delegate")
	wantAll(t, "output", out, RepoConfigFile+" differs")

	// A second run says it is done, from the old folder.
	out, err = moveDemo(t, root)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, "again", out, "already in its workspace", dest)
	if got := f.called("worktree|create|"); len(got) != 1 {
		t.Errorf("created again: %q", got)
	}
}

// change-workspace S9: a rerun reuses the workspace on the branch.
func TestWorkspaceMoveRerun(t *testing.T) {
	t.Run("reuses and finishes", func(t *testing.T) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		writeAt(t, filepath.Join(changeDir(root, "demo"), HandoffFile), "new notes\n")
		wt := pickWorktree(t, root, "demo")
		orcaPlan(t, wt, "planning")
		writeAt(t, filepath.Join(changeDir(wt, "demo"), HandoffFile), "old notes\n")
		f := newFakeOrca(t, root)
		want := demoPlan(t, root)
		if out, err := moveDemo(t, root); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		wantPlan(t, wt, want)
		if _, err := os.Stat(changeDir(root, "demo")); !os.IsNotExist(err) {
			t.Errorf("the plan is still in the old folder: %v", err)
		}
		if got := f.called("worktree|"); len(got) != 0 {
			t.Errorf("made a worktree: %q", got)
		}
	})
	t.Run("a different plan there refuses", func(t *testing.T) {
		root := pickRepo(t)
		orcaPlan(t, root, "planning")
		wt := pickWorktree(t, root, "demo")
		orcaPlan(t, wt, "complete")
		newFakeOrca(t, root)
		want, theirs := demoPlan(t, root), demoPlan(t, wt)
		_, err := moveDemo(t, root)
		wantErr(t, err, "different plan")
		wantPlan(t, root, want)
		wantPlan(t, wt, theirs)
	})
}

// change-workspace S6, S7: a refusal changes nothing.
func TestWorkspaceMoveRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		setup func(t *testing.T, root string)
		want  []string
	}{
		"S6 local branch":              {func(t *testing.T, root string) { gitIn(t, root, "branch", "demo") }, []string{"branch demo exists", "git branch -m demo demo-old"}},
		"S6 origin branch":             {func(t *testing.T, root string) { gitIn(t, root, "update-ref", "refs/remotes/origin/demo", "HEAD") }, []string{"origin/demo exists", "Free the name"}},
		"this folder is on the branch": {func(t *testing.T, root string) { gitIn(t, root, "checkout", "-q", "-b", "demo") }, []string{"this folder is on branch demo"}},
		"S7 tracked file":              {func(t *testing.T, root string) { gitIn(t, root, "add", "sdd/changes/demo/change.sdd.md") }, []string{"git already tracks", "build in this folder"}},
		"a build under way": {func(t *testing.T, root string) {
			writeAt(t, filepath.Join(changeDir(root, "demo"), HandoffFile), "# Handoff\n\n"+handoffBuildFolderPrefix+"/w\n\n## Open tasks\n")
		}, []string{"not moved", "/w"}},
		"another session builds it": {func(t *testing.T, root string) {
			claimIn(t, root, "A", "kaneo:other")
			claimIn(t, root, "A", "demo/1.1")
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := pickRepo(t)
			orcaPlan(t, root, "planning")
			f := newFakeOrca(t, root)
			c.setup(t, root)
			want := demoPlan(t, root)
			caller := "A"
			if c.want == nil {
				caller, c.want = "B", []string{"session A claims demo/1.1"}
			}
			_, err := PlanWorkspaceMove(root, "demo", who(caller), time.Now())
			wantErr(t, err, c.want...)
			wantPlan(t, root, want)
			if len(f.calls()) != 0 {
				t.Errorf("calls %q", f.calls())
			}
		})
	}
}

// change-workspace S8: a copy set aside is kept while no workspace holds the plan.
func TestWorkspaceMoveKeepsLastCopy(t *testing.T) {
	root := pickRepo(t)
	newFakeOrca(t, root)
	kept := filepath.Join(moveAside(root, "demo"), "change.sdd.md")
	writeAt(t, kept, "plan\n")
	_, err := PlanWorkspaceMove(root, "demo", who("A"), time.Now())
	wantErr(t, err, "no active change", "left a copy", ".move-demo")
	if b, err := os.ReadFile(kept); err != nil || string(b) != "plan\n" {
		t.Errorf("copy set aside: %q %v", b, err)
	}
}

// change-workspace S8: a failed move keeps the plan and names what is left.
func TestWorkspaceMoveFails(t *testing.T) {
	t.Run("Orca refuses", func(t *testing.T) {
		root, _, f := moveRepo(t, "demo")
		f.file("worktree_create.sh", "")
		f.file("worktree_create.exit", "1")
		want := demoPlan(t, root)
		_, err := moveDemo(t, root)
		wantErr(t, err, "the plan stays in "+root, "no workspace was made")
		wantPlan(t, root, want)
	})
	t.Run("another branch", func(t *testing.T) {
		root, dest, _ := moveRepo(t, "demo-2")
		want := demoPlan(t, root)
		_, err := moveDemo(t, root)
		wantErr(t, err, dest, "on branch demo-2, not demo", "the plan stays in")
		wantPlan(t, root, want)
		if _, err := os.Stat(changeDir(dest, "demo")); !os.IsNotExist(err) {
			t.Errorf("copied anyway: %v", err)
		}
	})
	t.Run("the copy fails, then a rerun finishes", func(t *testing.T) {
		root, dest, f := moveRepo(t, "demo")
		// A file where sdd/changes should go makes the copy fail.
		f.file("worktree_create.sh", "git -C '"+root+"' worktree add -q -b demo '"+dest+"' main\n: > '"+dest+"/sdd'\n")
		want := demoPlan(t, root)
		_, err := moveDemo(t, root)
		wantErr(t, err, "the plan stays in", "the workspace "+dest+" is left behind")
		wantPlan(t, root, want)
		if err := os.Remove(filepath.Join(dest, "sdd")); err != nil {
			t.Fatal(err)
		}
		if out, err := moveDemo(t, root); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		wantPlan(t, dest, want)
	})
}
