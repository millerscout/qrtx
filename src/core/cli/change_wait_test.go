package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// wait-for-blockers S9, S16: the command's output and its arguments.
func TestChangeWaitCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	mustRun(t, "change", "new", "alpha")

	t.Run("a change with no issue has nothing open", func(t *testing.T) {
		out, _ := mustRun(t, "change", "wait", "--change", "alpha")
		if !strings.Contains(out, "no blockers open") {
			t.Fatalf("output %q", out)
		}
	})
	t.Run("bad arguments name the command", func(t *testing.T) {
		for _, args := range [][]string{
			{"change", "wait", "--change", "alpha", "--bogus"},
			{"change", "wait", "--change", "alpha", "--timeout", "0"},
			{"change", "wait", "--change", "alpha", "--timeout", "soon"},
			{"change", "wait", "--change", "alpha", "--timeout"},
			{"change", "wait", "--change"},
		} {
			_, _, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), "qrtx change wait") {
				t.Errorf("%v: error %v", args, err)
			}
			if _, ok := qrtx.WaitExitCode(err); ok {
				t.Errorf("%v: a usage error must not carry a wait exit code", args)
			}
		}
	})
	t.Run("several changes and no --change", func(t *testing.T) {
		mustRun(t, "change", "new", "beta")
		if _, _, err := run(t, "change", "wait"); err == nil {
			t.Fatal("no error without --change")
		}
	})
	t.Run("the usage names the command", func(t *testing.T) {
		if !strings.Contains(changeUsage, "wait --change <slug> [--timeout <minutes>]") {
			t.Errorf("usage: %s", changeUsage)
		}
	})
	t.Run("wait errors carry their exit codes", func(t *testing.T) {
		for err, want := range map[error]int{
			&qrtx.WaitOpenError{Slug: "x"}:    1,
			&qrtx.WaitUnknownError{Slug: "x"}: 2,
		} {
			if got, ok := qrtx.WaitExitCode(err); !ok || got != want {
				t.Errorf("%T: got %d %v want %d", err, got, ok, want)
			}
		}
		if _, ok := qrtx.WaitExitCode(errors.New("other")); ok {
			t.Error("another error has no wait exit code")
		}
	})
}
