package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

func TestMain(m *testing.M) {
	// In-process Run calls never start the sync daemon: os.Executable is the
	// test binary. Tests that need a daemon run the built qrtx binary and
	// clear this variable in its environment.
	os.Setenv("QRTX_NO_DAEMON", "1")
	// No test reads the developer's tracker credentials.
	os.Setenv("QRTX_CREDENTIALS", filepath.Join(os.TempDir(), "qrtx-test-no-credentials", "credentials.yaml"))
	// Run records commands when telemetry is enabled: never use the
	// developer's own store, and never run the test binary as the receiver.
	dir, err := os.MkdirTemp("", "qrtx-telemetry-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv(telemetry.EnvDir, filepath.Join(dir, "store"))
	// No test sees plugins the developer installed with `qrtx plugin install`.
	os.Setenv("QRTX_PLUGIN_DIR", filepath.Join(dir, "plugins"))
	// No test adds its temp projects to the developer's list of projects.
	os.Setenv("QRTX_PROJECTS_FILE", filepath.Join(dir, "projects.json"))
	telemetry.ServeCommand = func() (string, []string, error) { return "", nil, errors.New("no receiver in this test") }
	code := m.Run()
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
