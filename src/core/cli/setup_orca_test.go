package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// initOrcaScript records each call. An add makes the next list hold the added
// path; repo_<verb>.exit makes that verb fail.
const initOrcaScript = `#!/bin/sh
dir="$QRTX_TEST_ORCA"
line=""
for a in "$@"; do line="$line$a|"; done
printf '%s\n' "$line" >> "$dir/calls"
[ -f "$dir/$1_$2.exit" ] && exit 1
if [ "$1" = status ]; then
	state=ready; [ -f "$dir/state" ] && state=$(cat "$dir/state")
	printf '{"ok":true,"result":{"runtime":{"state":"%s"}}}' "$state"; exit 0
fi
case "$2" in
list) if [ -f "$dir/listed" ]; then printf '{"ok":true,"result":{"repos":[{"path":"%s"}]}}' "$(cat "$dir/listed")"
	else printf '{"ok":true,"result":{"repos":[]}}'; fi ;;
add) printf '%s' "$4" > "$dir/listed"; printf '{"ok":true,"result":{}}' ;;
*) printf '{"ok":true,"result":{}}' ;;
esac
`

type initOrca struct {
	t                    *testing.T
	root, dir, cli, name string
}

// orcaRig makes a git project that a fake Orca does not list.
func orcaRig(t *testing.T) initOrca {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Orca CLI is a shell script")
	}
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitInit(t, root)
	bin, dir := t.TempDir(), t.TempDir()
	o := initOrca{t: t, root: root, dir: dir, cli: filepath.Join(bin, name), name: name}
	if err := os.WriteFile(o.cli, []byte(initOrcaScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("QRTX_TEST_ORCA", dir)
	t.Setenv(qrtx.EnvRepo, root)
	prev, prevBundle := orcaUnlisted, qrtx.OrcaBundleCLI
	orcaUnlisted, qrtx.OrcaBundleCLI = qrtx.OrcaUnlisted, o.cli
	t.Cleanup(func() { orcaUnlisted, qrtx.OrcaBundleCLI = prev, prevBundle })
	return o
}

func (o initOrca) calls() string {
	b, _ := os.ReadFile(filepath.Join(o.dir, "calls"))
	return string(b)
}

// writes returns the calls that change Orca.
func (o initOrca) writes() []string {
	var out []string
	for _, c := range strings.Split(o.calls(), "\n") {
		if c != "" && !strings.HasPrefix(c, "repo|list|") && !strings.HasPrefix(c, "status|") {
			out = append(out, c)
		}
	}
	return out
}

// init runs init with every option given, so the Orca question is the only one.
func (o initOrca) init() string {
	o.t.Helper()
	out, _ := mustRun(o.t, append([]string{"init", "--no-skills", "--no-constitution"}, allSets()...)...)
	return out
}

func (o initOrca) terminal(input string) {
	o.t.Helper()
	terminalIn(o.t, input)
	prev := stdinIsNull
	stdinIsNull = func() bool { return false }
	o.t.Cleanup(func() { stdinIsNull = prev })
}

// S1, S2, S7.
func TestInitOrcaYes(t *testing.T) {
	o := orcaRig(t)
	o.terminal("y\ny\n")
	out := o.init()
	for _, want := range []string{"Add " + o.root + " to Orca? [y/N]", "added " + o.root + " to Orca"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
	want := []string{
		"repo|add|--path|" + o.root + "|--kind|git|--json|",
		"repo|set|--repo|path:" + o.root + "|--external-worktree-visibility|show|--json|",
	}
	if got := o.writes(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls %q", got)
	}
	if again := o.init(); strings.Contains(again, "Orca") || len(o.writes()) != 2 {
		t.Fatalf("second run %q, calls %q", again, o.writes())
	}
}

// S2.
func TestInitOrcaNo(t *testing.T) {
	for _, input := range []string{"n\n", "\n", "", "yep\n"} {
		o := orcaRig(t)
		o.terminal(input)
		if out := o.init(); !strings.Contains(out, "to Orca? [y/N]") || len(o.writes()) != 0 {
			t.Fatalf("%q: %q, calls %q", input, out, o.writes())
		}
	}
}

// S4.
func TestInitOrcaNoTerminal(t *testing.T) {
	o := orcaRig(t)
	prev := isTerminal
	isTerminal = func() bool { return false }
	t.Cleanup(func() { isTerminal = prev })
	out := o.init()
	if !strings.Contains(out, o.name+" repo add --path "+o.root+" --kind git") || strings.Contains(out, "[y/N]") || len(o.writes()) != 0 {
		t.Fatalf("%q, calls %q", out, o.writes())
	}
}

// S3, S5, S9: nothing is asked or printed.
func TestInitOrcaSilent(t *testing.T) {
	for name, arrange := range map[string]func(t *testing.T, o initOrca){
		"listed":  func(t *testing.T, o initOrca) { write(t, filepath.Join(o.dir, "listed"), o.root) },
		"failing": func(t *testing.T, o initOrca) { write(t, filepath.Join(o.dir, "repo_list.exit"), "") },
		// The list would still answer, so only the status check keeps it quiet.
		"not ready": func(t *testing.T, o initOrca) { write(t, filepath.Join(o.dir, "state"), "not_running") },
		"no CLI": func(t *testing.T, o initOrca) {
			if err := os.Remove(o.cli); err != nil {
				t.Fatal(err)
			}
			git, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
		},
		"not git": func(t *testing.T, o initOrca) { t.Setenv(qrtx.EnvRepo, t.TempDir()) },
		"subdirectory": func(t *testing.T, o initOrca) {
			sub := filepath.Join(o.root, "sub")
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv(qrtx.EnvRepo, sub)
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := orcaRig(t)
			arrange(t, o)
			o.terminal("y\n")
			if out := o.init(); strings.Contains(out, "Orca") || len(o.writes()) != 0 {
				t.Fatalf("%q, calls %q", out, o.writes())
			}
		})
	}
}

// S6.
func TestInitOrcaFailure(t *testing.T) {
	o := orcaRig(t)
	write(t, filepath.Join(o.dir, "repo_add.exit"), "")
	o.terminal("y\n")
	out := o.init()
	if !strings.Contains(out, "warning: not added to Orca") || !strings.Contains(out, "retry: "+o.name+" repo add --path "+o.root+" --kind git") {
		t.Fatalf("add: %q", out)
	}

	o = orcaRig(t)
	write(t, filepath.Join(o.dir, "repo_set.exit"), "")
	o.terminal("y\n")
	out = o.init()
	if !strings.Contains(out, "added "+o.root+" to Orca") || !strings.Contains(out, "warning: checkouts made outside Orca may stay hidden there") {
		t.Fatalf("set: %q", out)
	}
}

// S10.
func TestInitOrcaWorktree(t *testing.T) {
	o := orcaRig(t)
	gitIn(t, o.root, "commit", "-q", "--allow-empty", "-m", "start")
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, o.root, "worktree", "add", "-q", linked)
	t.Setenv(qrtx.EnvRepo, linked)
	o.terminal("n\n")
	if out := o.init(); !strings.Contains(out, "Add "+o.root+" to Orca?") {
		t.Fatalf("%q", out)
	}
}

// S10: a bare repository has no main checkout to add.
func TestInitOrcaBare(t *testing.T) {
	o := orcaRig(t)
	gitIn(t, o.root, "commit", "-q", "--allow-empty", "-m", "start")
	bare := filepath.Join(t.TempDir(), "bare.git")
	gitIn(t, o.root, "clone", "-q", "--bare", o.root, bare)
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, bare, "worktree", "add", "-q", linked)
	t.Setenv(qrtx.EnvRepo, linked)
	o.terminal("y\n")
	if out := o.init(); strings.Contains(out, "to Orca") || len(o.writes()) != 0 {
		t.Fatalf("%q, calls %q", out, o.writes())
	}
}

// S8.
func TestInitOrcaSummary(t *testing.T) {
	for _, yes := range []bool{true, false} {
		o := orcaRig(t)
		keys, want := kEnter, 0
		if yes {
			keys, want = kDown+kEnter, 2
		}
		raw := wizardKeys(t, kEnter+keys+kEnter) // tracker, Orca, summary
		out := o.init()
		if raw.asked != 3 || raw.on || strings.Contains(out, "[y/N]") {
			t.Fatalf("%d questions:\n%s", raw.asked, out)
		}
		if strings.Contains(out, "add "+o.root+" to Orca") != yes || len(o.writes()) != want {
			t.Fatalf("yes %v: calls %q\n%s", yes, o.writes(), out)
		}
	}
}

// S12.
func TestInitUsageOrca(t *testing.T) {
	out, _ := mustRun(t, "init", "--help")
	if !strings.Contains(out, "asks to add it") || !strings.Contains(out, "Orca") {
		t.Fatalf("%q", out)
	}
}
