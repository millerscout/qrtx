package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// S10: one switch sets core and plugins; plugin auto keeps controlling plugins only.
func TestAutoCommand(t *testing.T) {
	dir, _ := pluginCLIEnv(t)
	out, _, err := run(t, "auto", "status")
	if err != nil || !strings.Contains(out, "core auto-update: notify") || !strings.Contains(out, "plugin auto-update: off") {
		t.Fatalf("default: %q %v", out, err)
	}
	if out, _, err = run(t, "auto", "on"); err != nil || !strings.Contains(out, "on") {
		t.Fatalf("on: %q %v", out, err)
	}
	if out, _, _ = run(t, "auto", "status"); !strings.Contains(out, "core auto-update: on") || !strings.Contains(out, "plugin auto-update: on") {
		t.Fatalf("status: %q", out)
	}
	if out, _, _ = run(t, "plugin", "auto", "status"); !strings.Contains(out, "on") {
		t.Fatalf("plugin status: %q", out)
	}
	if _, _, err = run(t, "auto", "notify"); err != nil {
		t.Fatal(err)
	}
	if out, _, _ = run(t, "auto", "status"); !strings.Contains(out, "core auto-update: notify") || !strings.Contains(out, "plugin auto-update: on") {
		t.Fatalf("notify must leave plugins: %q", out)
	}
	if _, _, err = run(t, "auto", "off"); err != nil {
		t.Fatal(err)
	}
	if out, _, _ = run(t, "auto", "status"); !strings.Contains(out, "core auto-update: off") || !strings.Contains(out, "plugin auto-update: off") {
		t.Fatalf("off: %q", out)
	}
	for _, bad := range [][]string{{"auto"}, {"auto", "maybe"}, {"auto", "on", "off"}} {
		if _, _, err = run(t, bad...); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	// Plugin auto on alone leaves the core mode at notify (S11).
	os.Remove(filepath.Join(dir, "auto.json"))
	if _, _, err = run(t, "plugin", "auto", "on"); err != nil {
		t.Fatal(err)
	}
	if out, _, _ = run(t, "auto", "status"); !strings.Contains(out, "core auto-update: notify") {
		t.Fatalf("plugin auto on changed core: %q", out)
	}
}

// S15, S13: Maintain prints nothing and writes nothing for a build that is not
// a release, whatever the command, so the stable outputs stay stable.
func TestMaintainStartsNothingForDevBuild(t *testing.T) {
	dir, _ := pluginCLIEnv(t)
	// The skills heal reads the user's home and the repo it runs in: keep the machine's own, possibly older, skills out of both.
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	var errOut strings.Builder
	for _, args := range [][]string{{"change", "list"}, {"change", "list", "--json"}, {"self-update"}, {"auto", "on"}, {"plugin", "list"}} {
		Maintain(args, &errOut)
	}
	if errOut.Len() != 0 {
		t.Fatalf("printed %q", errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "core-state.json")); err == nil {
		t.Fatal("a development build wrote core-state.json")
	}
}

// The self-update command rejects what it does not know and answers help.
func TestSelfUpdateCommandArgs(t *testing.T) {
	pluginCLIEnv(t)
	if _, _, err := run(t, "self-update", "--force"); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("err %v", err)
	}
	out, _, err := run(t, "self-update", "--help")
	if err != nil || !strings.Contains(out, "self-update") || !strings.Contains(out, "--check") {
		t.Fatalf("help: %q %v", out, err)
	}
	// The test binary is not a release build, so there is nothing to compare.
	if _, _, err := run(t, "self-update"); err == nil || !strings.Contains(err.Error(), "not a release") {
		t.Fatalf("err %v", err)
	}
}
