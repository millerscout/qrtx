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

func TestPluginPathInstallDir(t *testing.T) {
	const name = "qrtx-wiki-s3"
	host, installed, onPath := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", onPath)
	t.Setenv("QRTX_PLUGIN_DIR", installed)
	stubPluginDirs(t, host)

	// A miss for a first-party plugin names the install command and names the
	// plugin directory among the places searched.
	_, err := pluginPath(name)
	if adapterCode(err) != ErrCodeUnavailable || !strings.Contains(err.Error(), "qrtx plugin install wiki-s3") || !strings.Contains(err.Error(), installed) {
		t.Fatalf("miss: %v", err)
	}
	// A third-party plugin keeps the go install line.
	if _, err := pluginPath("qrtx-wiki-fakeplug"); err == nil || !strings.Contains(err.Error(), "go install github.com/millerscout/qrtx/src/qrtx-wiki-fakeplug@latest") {
		t.Fatalf("third-party miss: %v", err)
	}

	// The plugin directory comes after the host's directories and before PATH.
	writeExecutable(t, onPath, name)
	want := writeExecutable(t, installed, name)
	if got, err := pluginPath(name); err != nil || got != want {
		t.Fatalf("installed dir before PATH: %q, %v", got, err)
	}
	// A host that replaced pluginDirs with directories lacking the plugin still
	// finds the installed one.
	SetPluginDirs(func() []string { return []string{t.TempDir()} })
	if got, err := pluginPath(name); err != nil || got != want {
		t.Fatalf("after SetPluginDirs: %q, %v", got, err)
	}
	// A copy in a host directory wins over the installed one.
	next := writeExecutable(t, host, name)
	SetPluginDirs(func() []string { return []string{host} })
	if got, err := pluginPath(name); err != nil || got != next {
		t.Fatalf("host dir first: %q, %v", got, err)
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
