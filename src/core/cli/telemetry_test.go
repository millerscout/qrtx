package cli

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

type telemetryEnv struct {
	store, config, settings, bin, port string
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// newTelemetryEnv isolates the store, the Claude settings and the receiver.
func newTelemetryEnv(t *testing.T) telemetryEnv {
	t.Helper()
	bin := qrtxBinary(t)
	clearRepoEnv(t)
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "OTEL_") || k == "CLAUDE_CODE_ENABLE_TELEMETRY" {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}
	}
	e := telemetryEnv{store: filepath.Join(t.TempDir(), "store"), config: t.TempDir(), bin: bin, port: freePort(t)}
	e.settings = filepath.Join(e.config, "settings.json")
	t.Setenv(telemetry.EnvDir, e.store)
	t.Setenv("CLAUDE_CONFIG_DIR", e.config)
	t.Setenv("CLAUDE_ENV_FILE", "")
	t.Setenv("QRTX_SESSION", "")
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := telemetry.ServeCommand
	telemetry.ServeCommand = func() (string, []string, error) { return bin, []string{"telemetry", "serve"}, nil }
	t.Cleanup(func() {
		_, _ = telemetry.Stop(e.store)
		telemetry.ServeCommand = old
	})
	return e
}

func (e telemetryEnv) enable(t *testing.T) string {
	t.Helper()
	out, _, err := run(t, "telemetry", "enable", "--port", e.port)
	if err != nil {
		t.Fatalf("enable: %v\n%s", err, out)
	}
	return out
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const ownSettings = `{"env":{"KEEP":"a<b&c"},"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"mine"}]}]},"n":12345678901234567890}`

// S1, S2.
func TestTelemetryEnable(t *testing.T) {
	e := newTelemetryEnv(t)
	write(t, e.settings, "{not json")
	if _, _, err := run(t, "telemetry", "enable", "--port", e.port); err == nil {
		t.Fatal("enable accepted invalid JSON")
	}
	if got := readFile(t, e.settings); got != "{not json" || exists(e.store) {
		t.Fatalf("changed: %q", got)
	}
	write(t, e.settings, ownSettings)
	out := e.enable(t)
	got := readFile(t, e.settings)
	for _, want := range []string{`"KEEP": "a<b&c"`, `"command": "mine"`, "12345678901234567890", `"command": "qrtx telemetry start --hook"`,
		`"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://127.0.0.1:` + e.port + `/v1/logs"`} {
		if !strings.Contains(got, want) {
			t.Errorf("settings miss %s:\n%s", want, got)
		}
	}
	if !strings.Contains(out, "added env OTEL_METRICS_EXPORTER=otlp") || !strings.Contains(out, "every project") {
		t.Errorf("output: %s", out)
	}
	if strings.Contains(got, "OTEL_LOG_") {
		t.Error("enable turned on content logging")
	}
	if out := e.enable(t); !strings.Contains(out, "unchanged") || readFile(t, e.settings) != got {
		t.Errorf("second run: %s", out)
	}
}

// An older qrtx first on PATH would break the session hook.
func TestTelemetryEnableOldBinary(t *testing.T) {
	skipOnWindows(t, "a shell-script stand-in for qrtx")
	e := newTelemetryEnv(t)
	write(t, e.settings, "{}")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "qrtx"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, _, err := run(t, "telemetry", "enable", "--port", e.port)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(bin, "qrtx")) {
		t.Fatalf("err %v", err)
	}
	if readFile(t, e.settings) != "{}" || exists(e.store) {
		t.Fatal("something changed")
	}
}

// S3, S19.
func TestTelemetryEnableRefuses(t *testing.T) {
	for name, tc := range map[string]struct{ settings, key, value string }{
		"endpoint": {`{"env":{"OTEL_EXPORTER_OTLP_ENDPOINT":"https://secret.example"}}`, "", ""},
		"headers":  {`{"env":{"OTEL_EXPORTER_OTLP_HEADERS":"secret.example"}}`, "", ""},
		"disabled": {`{"env":{"CLAUDE_CODE_ENABLE_TELEMETRY":"0"}}`, "", ""},
		"env":      {`{}`, "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "https://secret.example"},
		"port":     {`{}`, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTelemetryEnv(t)
			write(t, e.settings, tc.settings)
			if tc.key != "" {
				t.Setenv(tc.key, tc.value)
			}
			if name == "port" {
				l, err := net.Listen("tcp", "127.0.0.1:"+e.port)
				if err != nil {
					t.Fatal(err)
				}
				defer l.Close()
				go func() {
					for {
						c, err := l.Accept()
						if err != nil {
							return
						}
						c.Close()
					}
				}()
			}
			_, _, err := run(t, "telemetry", "enable", "--port", e.port)
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("err %v", err)
			}
			if readFile(t, e.settings) != tc.settings || exists(e.store) {
				t.Fatal("something changed")
			}
		})
	}
}

// S4, S5.
func TestTelemetryDisable(t *testing.T) {
	e := newTelemetryEnv(t)
	write(t, e.settings, ownSettings)
	e.enable(t)
	data := filepath.Join(e.store, "events-2026-11-29.jsonl")
	write(t, data, "")
	write(t, filepath.Join(e.store, "mine.txt"), "x")
	// S4: a routing file written by an earlier version is still purged.
	write(t, filepath.Join(e.store, "routing-2026-11-29.jsonl"), "{}\n")
	edited := strings.Replace(readFile(t, e.settings), `"OTEL_LOGS_EXPORTER": "otlp"`, `"OTEL_LOGS_EXPORTER": "none"`, 1)
	write(t, e.settings, edited)
	out, _, err := run(t, "telemetry", "disable")
	if err != nil {
		t.Fatal(err)
	}
	got := readFile(t, e.settings)
	if !strings.Contains(out, "kept env OTEL_LOGS_EXPORTER") || !strings.Contains(got, `"OTEL_LOGS_EXPORTER": "none"`) ||
		strings.Contains(got, "OTLP") || strings.Contains(got, "telemetry start") || !strings.Contains(got, `"mine"`) || !exists(data) {
		t.Fatalf("out %s\n%s", out, got)
	}
	if _, _, err := run(t, "telemetry", "disable", "--purge"); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(e.store)
	if len(left) != 1 || left[0].Name() != "mine.txt" || readFile(t, e.settings) != got {
		t.Fatalf("left %v", left)
	}
}

// S5 and D15: a store shared by two settings directories is not purged early.
func TestTelemetryDisableShared(t *testing.T) {
	e := newTelemetryEnv(t)
	e.enable(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e.enable(t)
	if _, _, err := run(t, "telemetry", "disable", "--purge"); err == nil || !telemetry.Enabled(e.store) {
		t.Fatalf("purge not refused: %v", err)
	}
}

// S14 and the status half of S10.
func TestTelemetryStatus(t *testing.T) {
	e := newTelemetryEnv(t)
	e.enable(t)
	out, _, err := run(t, "telemetry", "status")
	if err != nil || !strings.Contains(out, "none has arrived") || !strings.Contains(out, "restart") ||
		!strings.Contains(out, "receiver: running") || !strings.Contains(out, "managed settings") {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, _, err := run(t, "telemetry", "stop"); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+e.port)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, errOut, err := run(t, "telemetry", "start", "--hook")
	if err != nil || !strings.Contains(errOut, "held by another program") {
		t.Fatalf("hook: %v %s", err, errOut)
	}
	out, _, _ = run(t, "telemetry", "status", "--json")
	var st telemetry.StatusReport
	if err := json.Unmarshal([]byte(out), &st); err != nil || st.Receiver != telemetry.Foreign || !strings.Contains(st.StartError, "held by") {
		t.Fatalf("%v %s", err, out)
	}
}

// S13, S18.
func TestTelemetryOff(t *testing.T) {
	e := newTelemetryEnv(t)
	for _, args := range [][]string{{"serve"}, {"start"}, {"start", "--hook"}, {"stop"}, {"status"}, {"report"}, {"disable"}, {"disable", "--purge"}} {
		_, _, _ = run(t, append([]string{"telemetry"}, args...)...)
	}
	proj := t.TempDir()
	_ = os.MkdirAll(filepath.Join(proj, "sdd", "changes"), 0o755)
	chdir(t, proj)
	_, _, _ = run(t, "change", "list")
	if exists(e.store) || exists(e.settings) {
		t.Fatal("a file was created while not enabled")
	}
}

// S9, S17.
func TestTelemetryStart(t *testing.T) {
	skipOnWindows(t, "a process check")
	e := newTelemetryEnv(t)
	e.enable(t)
	if _, _, err := run(t, "telemetry", "stop"); err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(t.TempDir(), "env")
	var wg sync.WaitGroup
	outs := make([]string, 2)
	errs := make([]error, 2)
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(e.bin, "telemetry", "start", "--hook")
			cmd.Dir = t.TempDir() // not a qrtx project, and no sync hooks
			cmd.Env = append(os.Environ(), "CLAUDE_ENV_FILE="+envFile)
			cmd.Stdin = strings.NewReader(`{"session_id":"sess-1"}`)
			b, err := cmd.CombinedOutput()
			outs[i], errs[i] = string(b), err
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || outs[0]+outs[1] != "" {
		t.Fatalf("%v %q", errs, outs)
	}
	if got := readFile(t, envFile); !strings.Contains(got, "export QRTX_SESSION=sess-1\n") {
		t.Fatalf("env file %q", got)
	}
	st, err := telemetry.Status(e.store, e.settings)
	if err != nil || st.Receiver != telemetry.Running {
		t.Fatalf("%v %+v", err, st)
	}
	if stopped, err := telemetry.Stop(e.store); err != nil || !stopped {
		t.Fatalf("stop %v %v", stopped, err)
	}
	// A second receiver would still answer.
	if st, _ := telemetry.Status(e.store, e.settings); st.Receiver != telemetry.Stopped {
		t.Fatalf("after one stop: %s", st.Receiver)
	}
}

// S11, S12.
func TestTelemetryRecord(t *testing.T) {
	e := newTelemetryEnv(t)
	proj := t.TempDir()
	gitInit(t, proj)
	_ = os.MkdirAll(filepath.Join(proj, "sdd", "changes"), 0o755)
	chdir(t, proj)
	e.enable(t)
	t.Setenv("QRTX_SESSION", "sess-9")
	_, _, failure := run(t, "change", "finish-propose", "--change", "x")
	if failure == nil {
		t.Fatal("expected a failure")
	}
	_, _, _ = run(t, "change", "new", "private words here")
	_, _, _ = run(t, "change", "private-words")
	_, _, _ = run(t, "sync", "heartbeat", "--hook")
	_, _, _ = run(t, "telemetry", "status")
	recs, _, err := telemetry.Read(e.store, "qrtx")
	if err != nil || len(recs) != 2 {
		t.Fatalf("%v %+v", err, recs)
	}
	r := recs[0]
	if r.Name != "change finish-propose" || r.Attrs["change"] != "x" || r.Attrs["success"] != false || r.Attrs["session.id"] != "sess-9" || r.Attrs["duration_ms"] == nil ||
		!strings.HasPrefix(r.Attrs["project"].(string), filepath.Base(proj)+"-") {
		t.Fatalf("%+v", r)
	}
	raw, _ := json.Marshal(recs)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), failure.Error()) {
		t.Fatalf("stored argument or output text: %s", raw)
	}
	// S11: an unwritable store changes neither output nor result.
	list := func() (string, error) { out, _, err := run(t, "change", "list"); return out, err }
	files, _ := filepath.Glob(filepath.Join(e.store, "qrtx-*.jsonl"))
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(files[0], 0o700); err != nil {
		t.Fatal(err)
	}
	onOut, onErr := list()
	t.Setenv(telemetry.EnvDir, filepath.Join(t.TempDir(), "off"))
	offOut, offErr := list()
	t.Setenv(telemetry.EnvDir, e.store)
	if onOut != offOut || (onErr == nil) != (offErr == nil) {
		t.Fatalf("%q %v / %q %v", onOut, onErr, offOut, offErr)
	}
}

// The settings file keeps one identity through a symlinked directory, before
// and after it exists, and a linked file stays a link.
func TestTelemetryEnableSymlink(t *testing.T) {
	skipOnWindows(t, "symlinks")
	e := newTelemetryEnv(t)
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "cfg")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", link)
	e.enable(t)
	if out, _, err := run(t, "telemetry", "status"); err != nil || !strings.Contains(out, "enabled:  yes") {
		t.Fatalf("%v %s", err, out)
	}
	if _, _, err := run(t, "telemetry", "disable"); err != nil || telemetry.Enabled(e.store) {
		t.Fatalf("disable: %v", err)
	}
	target := filepath.Join(t.TempDir(), "real.json")
	write(t, target, "{}")
	if err := os.Remove(filepath.Join(real, "settings.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(real, "settings.json")); err != nil {
		t.Fatal(err)
	}
	e.enable(t)
	info, err := os.Lstat(filepath.Join(real, "settings.json"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 || !strings.Contains(readFile(t, target), "OTEL_") {
		t.Fatalf("link replaced: %v", err)
	}
}
