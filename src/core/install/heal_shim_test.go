package install

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// S12, R10: heal asks for plain `qrtx` while the hooks call the launcher. The
// launcher hooks count as installed, so heal reports nothing and writes
// nothing; only `install --heal` ever rewrites settings, and it has no reason
// to here.
func TestHealKeepsShimHooks(t *testing.T) {
	shim := filepath.Join(t.TempDir(), "qrtx-hook.exe")
	if err := os.WriteFile(shim, []byte("MZ"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := at(env(t), 0)
	e.QrtxCmd = `"` + shim + `"`
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(e.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	times := modTimes(t, e.ConfigDir)
	time.Sleep(20 * time.Millisecond)

	live := at(e, time.Hour)
	live.QrtxCmd = "qrtx"
	for _, mode := range []HealMode{HealNotice, HealSkills, HealAll} {
		if msg, err := Heal(live, mode); err != nil || msg != "" {
			t.Fatalf("heal mode %d: %q %v", mode, msg, err)
		}
	}
	after, _ := os.ReadFile(e.settingsPath())
	if string(after) != string(before) {
		t.Fatalf("heal rewrote the launcher hooks:\n%s", after)
	}
	if !sameTimes(times, modTimes(t, e.ConfigDir)) {
		t.Fatal("a healthy heal wrote a file")
	}
	if got := hooksOf(t, live); got != 8 {
		t.Fatalf("launcher hooks counted as %d of 8", got)
	}
}
