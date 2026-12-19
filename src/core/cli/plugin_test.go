package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const cliStubGo = `#!/bin/sh
echo "$@" > "$QRTX_STUB_LOG"
pkg="$2"; name="${pkg##*/}"; name="${name%@*}"
printf '#!/bin/sh\n' > "$GOBIN/$name"; chmod +x "$GOBIN/$name"
`

// pluginCLIEnv puts a stub go on PATH and gives the test its own plugin
// directory; it returns the directory and the stub's log path.
func pluginCLIEnv(t *testing.T) (dir, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("windows: the stub go is a shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(cliStubGo), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	dir = filepath.Join(t.TempDir(), "plugins")
	log = filepath.Join(t.TempDir(), "stub.log")
	t.Setenv("QRTX_PLUGIN_DIR", dir)
	t.Setenv("QRTX_STUB_LOG", log)
	return dir, log
}

func TestPluginCommandInstallListUpdate(t *testing.T) {
	dir, log := pluginCLIEnv(t)

	// This test binary is not a release, so a bare install is refused.
	_, _, err := run(t, "plugin", "install", "wiki-s3")
	if err == nil || !strings.Contains(err.Error(), "--version") {
		t.Fatalf("bare install: %v", err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("go ran for a refused install")
	}
	if _, _, err := run(t, "plugin", "update"); err == nil {
		t.Fatal("update ran in a build that is not a release")
	}
	if _, _, err := run(t, "plugin", "install", "nope", "--version", "v1.0.0"); err == nil || !strings.Contains(err.Error(), "wiki-s3") {
		t.Fatalf("bad name: %v", err)
	}

	out, _, err := run(t, "plugin", "install", "qrtx-wiki-s3", "--version", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, filepath.Join(dir, "qrtx-wiki-s3")) || !strings.Contains(out, "pinned") {
		t.Fatalf("install output: %q", out)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "install github.com/millerscout/qrtx/src/qrtx-wiki-s3@v1.0.0") {
		t.Fatalf("stub log: %s", b)
	}

	out, _, err = run(t, "plugin", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "wiki-s3") || !strings.Contains(out, "v1.0.0 pinned") || !strings.Contains(out, "tracker-jira     not installed") {
		t.Fatalf("list:\n%s", out)
	}
	out, _, err = run(t, "plugin", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 8 {
		t.Fatalf("list --json: %v\n%s", err, out)
	}
}

func TestPluginCommandAuto(t *testing.T) {
	pluginCLIEnv(t)
	out, _, err := run(t, "plugin", "auto", "status")
	if err != nil || !strings.Contains(out, "off") {
		t.Fatalf("default: %q %v", out, err)
	}
	if out, _, err = run(t, "plugin", "auto", "on"); err != nil || !strings.Contains(out, "on") {
		t.Fatalf("on: %q %v", out, err)
	}
	if out, _, _ = run(t, "plugin", "auto", "status"); !strings.Contains(out, "on") {
		t.Fatalf("status: %q", out)
	}
	if _, _, err = run(t, "plugin", "auto", "maybe"); err == nil {
		t.Fatal("bad argument accepted")
	}
	if _, _, err = run(t, "plugin"); err == nil {
		t.Fatal("missing subcommand accepted")
	}
}

func TestPluginAutoSkipMaintenance(t *testing.T) {
	for _, args := range [][]string{
		nil, {"plugin", "list"}, {"sync", "begin"}, {"help"}, {"--help"},
		{"self-update"}, {"update", "--check", "--quiet"}, {"update", "--auto", "--quiet"}, {"auto", "on"}, {"auto", "status"},
		{"change", "list", "--json"}, {"telemetry", "start", "--hook"}, {"docs", "gen", "-h"},
	} {
		if !skipMaintenance(args) {
			t.Errorf("%v should skip", args)
		}
	}
	for _, args := range [][]string{{"change", "list"}, {"docs", "gen"}, {"tracker", "list"}} {
		if skipMaintenance(args) {
			t.Errorf("%v should not skip", args)
		}
	}
	t.Setenv(pluginChildEnv, "1")
	if !skipMaintenance([]string{"change", "list"}) {
		t.Error("the background child must skip")
	}
}
