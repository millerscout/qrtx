package qrtx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeExecutable creates an executable file named like a plugin binary.
func writeExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func stubPluginDirs(t *testing.T, dirs ...string) {
	t.Helper()
	old := pluginDirs
	SetPluginDirs(func() []string { return dirs })
	t.Cleanup(func() { pluginDirs = old })
}

func TestPluginPath(t *testing.T) {
	const name = "qrtx-tracker-lookup"
	first, second, onPath := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", onPath)
	stubPluginDirs(t, first, second)

	_, err := pluginPath(name)
	if adapterCode(err) != ErrCodeUnavailable {
		t.Fatalf("miss: %v", err)
	}
	for _, place := range []string{name, first, second, "PATH"} {
		if !strings.Contains(err.Error(), place) {
			t.Errorf("miss does not name %q: %v", place, err)
		}
	}

	check := func(want string) {
		t.Helper()
		if got, err := pluginPath(name); err != nil || got != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	// Found on PATH only, then in a plugin directory, which comes first.
	check(writeExecutable(t, onPath, name))
	check(writeExecutable(t, second, name))
	check(writeExecutable(t, first, name))
	if got, err := FindPlugin("lookup"); err != nil || filepath.Dir(got) != first {
		t.Fatalf("FindPlugin: %q, %v", got, err)
	}

	// A file that cannot be executed is not a plugin.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(first, name), 0o644); err != nil {
			t.Fatal(err)
		}
		check(filepath.Join(second, name))
	}
}

func TestPluginPathDefaultDirs(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if dirs := executableDirs(); len(dirs) == 0 || dirs[0] != filepath.Dir(exe) {
		t.Fatalf("dirs %v, executable %s", dirs, exe)
	}
}
