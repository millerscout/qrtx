package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const combinedLookup = "rev-parse --git-common-dir --show-toplevel"

// countedRepo is a repository with a stub git first on PATH that logs the
// arguments of every call. env is for built-binary runs; calls returns the log
// and empties it when reset is set.
func countedRepo(t *testing.T) (repo string, env []string, calls func(reset bool) []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("windows: needs a shell script")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repo, "sdd", "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "init", "-q", "-b", "main")
	mustGit(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	stub := t.TempDir()
	log := filepath.Join(stub, "calls")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(stub, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// A discovery variable makes every lookup ask git.
	for _, kv := range daemonEnv(repo) {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains([]string{"PATH", "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM"}, name) {
			env = append(env, kv)
		}
	}
	env = append(env, "PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	calls = func(reset bool) []string {
		raw, err := os.ReadFile(log)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if reset {
			_ = os.Remove(log)
		}
		return strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\n' })
	}
	return repo, env, calls
}

func TestGitCallsCommands(t *testing.T) {
	repo, env, calls := countedRepo(t)
	qrtx := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(qrtxBinary(t), args...)
		cmd.Dir = repo
		cmd.Env = append(env, "QRTX_NO_DAEMON=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("qrtx %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	qrtx("sync", "heartbeat", "--session", "A")
	qrtx("sync", "heartbeat", "--session", "B")
	qrtx("sync", "claim", "demo/1.1", "--session", "B")
	for _, c := range []struct {
		args []string
		most int
		want string // the whole output, when it is fixed
	}{
		{[]string{"sync", "inbox", "--hook", "--session", "A"}, 2,
			"Other qrtx sessions since your last prompt:\n- B claimed demo/1.1 in repo (main)\n"},
		// C was never seen, so this is not the debounced heartbeat.
		{[]string{"sync", "heartbeat", "--hook", "--session", "C"}, 2, ""},
		{[]string{"sync", "heartbeat", "--hook", "--session", "A"}, 2, ""},
		{[]string{"sync", "status"}, 2, ""},
		{[]string{"sync", "claim", "demo/1.2", "--session", "A"}, 2, ""},
		{[]string{"tracker", "list"}, 1, ""},
	} {
		calls(true)
		out := qrtx(c.args...)
		if got := calls(true); len(got) > c.most || len(got) == 0 {
			t.Errorf("qrtx %v started git %d times, want 1 to %d: %v", c.args, len(got), c.most, got)
		}
		if c.want != "" && out != c.want {
			t.Errorf("qrtx %v printed %q, want %q", c.args, out, c.want)
		}
	}
}

func TestGitCallsDaemon(t *testing.T) {
	repo, env, calls := countedRepo(t)
	fastSync(t, repo, "1m", "")
	beat := exec.Command(qrtxBinary(t), "sync", "heartbeat", "--session", "A")
	beat.Dir, beat.Env = repo, append(env, "QRTX_NO_DAEMON=1")
	if out, err := beat.CombinedOutput(); err != nil {
		t.Fatalf("heartbeat: %v\n%s", err, out)
	}
	calls(true)

	daemon := exec.Command(qrtxBinary(t), "sync", "serve")
	daemon.Dir, daemon.Env = repo, env
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- daemon.Wait() }()
	running := true
	t.Cleanup(func() {
		if running {
			_ = daemon.Process.Kill()
			<-exited
		}
	})

	count := func(lines []string, prefix string) (n int) {
		for _, l := range lines {
			if strings.HasPrefix(l, prefix) {
				n++
			}
		}
		return n
	}
	// The daemon lists worktrees again only when the files the list comes from
	// change, so touch one: each list is then a tick.
	head := filepath.Join(repo, ".git", "HEAD")
	waitFor(t, "five ticks", 30*time.Second, func() bool {
		now := time.Now()
		if err := os.Chtimes(head, now, now); err != nil {
			t.Fatal(err)
		}
		return count(calls(false), "worktree list") >= 5
	})
	got := calls(false)
	if n := count(got, combinedLookup); n > 2 {
		t.Errorf("the daemon asked where its repository is %d times:\n%s", n, strings.Join(got, "\n"))
	}
	if n := count(got, "rev-parse --git-common-dir") + count(got, "rev-parse --show-toplevel") - count(got, combinedLookup); n != 0 {
		t.Errorf("%d lookups ran one at a time:\n%s", n, strings.Join(got, "\n"))
	}

	// S11: it still exits by itself when its state folder is removed.
	waitFor(t, "daemon exit", 30*time.Second, func() bool {
		if err := os.RemoveAll(filepath.Join(repo, ".git", "sdd")); err != nil {
			t.Log(err) // a tick was writing there: try again
		}
		select {
		case <-exited:
			running = false
			return true
		case <-time.After(500 * time.Millisecond):
			return false
		}
	})
}
