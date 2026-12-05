package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// TestHelpWritesNothing runs the built qrtx with -h or --help in an empty
// folder that is no qrtx project: each run prints usage on stdout, exits 0,
// and creates no file there or under HOME.
func TestHelpWritesNothing(t *testing.T) {
	bin := qrtxBinary(t)
	cases := [][]string{
		{"--help"}, {"-h"}, {"help"},
		{"init", "--help"}, {"init", "-h"},
		{"verify-ast", "--help"}, {"graph", "--help"}, {"graph", "-h"},
		{"sync-from-code", "--help"}, {"mutate", "--help"},
		{"change", "--help"}, {"change", "new", "--help"}, {"change", "new", "x", "-h"},
		{"skills", "--help"}, {"skills", "install", "--help"},
		{"constitution", "--help"}, {"constitution", "init", "--help"}, {"constitution", "accept", "--help"},
		{"tracker", "--help"}, {"tracker", "init", "--help"}, {"tracker", "add", "x", "--help"},
		{"tracker", "setup", "github", "--help"},
		{"domain", "--help"}, {"domain", "propose", "-h"},
		{"sync", "--help"}, {"sync", "begin", "--help"}, {"sync", "serve", "--help"}, {"sync", "-h"},
		{"telemetry", "--help"}, {"telemetry", "enable", "--help"}, {"telemetry", "serve", "-h"},
		{"plugin", "--help"}, {"plugin", "install", "-h"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, code, dirs := runInEmptyDir(t, bin, args...)
			if code != 0 {
				t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
			}
			if !strings.Contains(stdout, "Usage: qrtx") {
				t.Fatalf("no usage on stdout: %q (stderr %q)", stdout, stderr)
			}
			if args[0] == "init" && !strings.Contains(stdout, "--no-skills") {
				t.Fatalf("init usage lists no flags: %q", stdout)
			}
			for _, d := range dirs {
				assertEmpty(t, d)
			}
		})
	}
}

func TestHelpUnknownSubcommand(t *testing.T) {
	stdout, stderr, code, dirs := runInEmptyDir(t, qrtxBinary(t), "nope", "--help")
	if code != 1 || !strings.Contains(stderr, "Usage:") || !strings.Contains(stderr, "unknown subcommand") || stdout != "" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, stdout, stderr)
	}
	for _, d := range dirs {
		assertEmpty(t, d)
	}
}

func TestHelpRequested(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"new", "x"}, false},
		{[]string{"--help"}, true},
		{[]string{"add", "x", "-h"}, true},
		{[]string{"add", "--", "--help"}, false},
		{[]string{"add", "--description", "d", "--help"}, true},
	} {
		if got := helpRequested(tc.args); got != tc.want {
			t.Errorf("helpRequested(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
	if got := positionals([]string{"--json", "--", "--help", "x"}); strings.Join(got, " ") != "--help x" {
		t.Errorf("positionals after --: %q", got)
	}
}

// runInEmptyDir runs bin in a fresh empty working directory with QRTX_REPO
// unset and HOME and CLAUDE_CONFIG_DIR in a second empty directory. It
// returns both directories so callers can check nothing was written.
func runInEmptyDir(t *testing.T, bin string, args ...string) (string, string, int, []string) {
	t.Helper()
	work, home := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = work
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case qrtx.EnvRepo, "HOME", "CLAUDE_CONFIG_DIR", "QRTX_SESSION", "XDG_CONFIG_HOME":
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "HOME="+home, "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".claude"),
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "QRTX_NO_DAEMON=1")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("timed out (help ran the command?)\nstdout: %s\nstderr: %s", out.String(), errOut.String())
	}
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), code, []string{work, home}
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && p != dir {
			t.Errorf("created %s", p)
		}
		return nil
	})
}
