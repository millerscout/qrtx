package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/millerscout/qrtx/internal/testgit"
	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// testDir is this run's own temporary folder: TestMain removes it, and with it
// the binaries buildBin put inside.
var testDir string

// removeStaleTestDirs removes the folders of test runs that a panic, a timeout
// or a kill ended before their cleanup. A day is far longer than any run.
func removeStaleTestDirs() {
	for _, prefix := range []string{"qrtx-bin-", "qrtx-plugin-test-", "qrtx-telemetry-test-"} {
		dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), prefix+"*"))
		for _, dir := range dirs {
			if fi, err := os.Lstat(dir); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(dir)
			}
		}
	}
}

func TestMain(m *testing.M) {
	// In-process Run calls never start the sync daemon: os.Executable is the
	// test binary. Tests that need a daemon run the built qrtx binary and
	// clear this variable in its environment.
	os.Setenv("QRTX_NO_DAEMON", "1")
	// No `init` test asks the developer's Orca; TestInitOrca brings a fake one.
	orcaUnlisted = func(string, time.Duration) (string, string, bool) { return "", "", false }
	// No test reads the developer's tracker credentials.
	os.Setenv("QRTX_CREDENTIALS", filepath.Join(os.TempDir(), "qrtx-test-no-credentials", "credentials.yaml"))
	// No test reads the developer's tracker rules or the places kept beside them.
	os.Setenv("QRTX_TRACKERS", filepath.Join(os.TempDir(), "qrtx-test-no-trackers", "trackers.yaml"))
	// Run records commands when telemetry is enabled: never use the
	// developer's own store, and never run the test binary as the receiver.
	removeStaleTestDirs()
	dir, err := os.MkdirTemp("", "qrtx-telemetry-test-")
	if err != nil {
		panic(err)
	}
	testDir = dir
	os.Setenv(telemetry.EnvDir, filepath.Join(dir, "store"))
	// No test sees plugins the developer installed with `qrtx plugin install`.
	os.Setenv("QRTX_PLUGIN_DIR", filepath.Join(dir, "plugins"))
	// No test adds its temp projects to the developer's list of projects.
	os.Setenv("QRTX_PROJECTS_FILE", filepath.Join(dir, "projects.json"))
	// No test writes to the developer's real Claude Code config dir: `update`
	// and `install` act on this one unless a test sets another.
	os.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude"))
	// No test of `update` reaches the network or replaces a binary: the binary
	// step reports "up to date" and a hand-over is a bug unless a test fakes it.
	updateBinary = func(_ io.Writer, _ qrtx.SelfUpdateOpts) (qrtx.SelfUpdateResult, error) {
		v := qrtx.CurrentVersion()
		return qrtx.SelfUpdateResult{Old: v, New: v}, nil
	}
	handOver = func(string, []string, io.Writer, io.Writer) error {
		panic("handOver called by a test that did not replace it")
	}
	telemetry.ServeCommand = func() (string, []string, error) { return "", nil, errors.New("no receiver in this test") }
	restoreGit := testgit.Use()
	code := m.Run()
	restoreGit()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// skipOnWindows skips a test that needs a Unix-only feature.
func skipOnWindows(t testing.TB, feature string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("windows: needs %s", feature)
	}
}
