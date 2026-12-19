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
	for _, args := range [][]string{{"change", "list"}, {"change", "list", "--json"}, {"self-update"}, {"update", "--check", "--quiet"}, {"auto", "on"}, {"plugin", "list"}} {
		Maintain(args, &errOut)
	}
	if errOut.Len() != 0 {
		t.Fatalf("printed %q", errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "core-state.json")); err == nil {
		t.Fatal("a development build wrote core-state.json")
	}
}

// S12: self-update was removed: any arguments give the pointer and a non-zero
// status, and the help no longer lists it.
func TestSelfUpdateRemoved(t *testing.T) {
	pluginCLIEnv(t)
	for _, args := range [][]string{{"self-update"}, {"self-update", "--check"}, {"self-update", "--force"}, {"self-update", "--help"}} {
		out, _, err := run(t, args...)
		if err == nil || err.Error() != "self-update was removed; run: qrtx update" || strings.Contains(out, "Usage") {
			t.Fatalf("%v: out %q err %v", args, out, err)
		}
	}
	out, errOut, _ := run(t, "help")
	if strings.Contains(out+errOut, "self-update") {
		t.Fatalf("help lists self-update:\n%s%s", out, errOut)
	}
	if !strings.Contains(topUsage, "update") || strings.Contains(topUsage, "self-update") {
		t.Fatalf("topUsage %q", topUsage)
	}
}
