package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/skills"
)

// S11: outside Windows hookCommand is what it was; on Windows it names the
// launcher once the file exists, and never builds it.
func TestHookCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QRTX_PLUGIN_DIR", dir)
	before := hookCommand()
	if _, err := os.Stat(filepath.Join(dir, skills.HookShimName)); !os.IsNotExist(err) {
		t.Fatalf("hookCommand wrote a launcher: %v", err)
	}
	if strings.Contains(before, skills.HookShimName) {
		t.Fatalf("hookCommand names a launcher that does not exist: %s", before)
	}
	shim := filepath.Join(dir, skills.HookShimName)
	if err := os.WriteFile(shim, []byte("MZ"), 0o700); err != nil {
		t.Fatal(err)
	}
	after := hookCommand()
	if runtime.GOOS == "windows" {
		if !strings.Contains(after, skills.HookShimName) {
			t.Fatalf("hookCommand ignores the launcher: %s", after)
		}
		return
	}
	if after != before {
		t.Fatalf("hookCommand changed outside Windows: %q then %q", before, after)
	}
}

// S12: only the commands that write hooks build the launcher. A call from
// anywhere else (maintainHeal, --check, remove, skills refresh) would run
// `go build` on an ordinary command, so the call sites are pinned here.
func TestEnsureHookShimNotCalled(t *testing.T) {
	want := map[string]int{"cli.go": 2, "install.go": 1, "telemetry.go": 1}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasPrefix(f, "hookcmd_") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(string(b), "ensureHookShim("); got != want[f] {
			t.Errorf("%s calls ensureHookShim %d times, want %d", f, got, want[f])
		}
	}
}
