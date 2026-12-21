package qrtx

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/testroot"
)

const stubGo = `#!/bin/sh
echo "$@" > "$QRTX_STUB_LOG"
echo "$2" >> "$QRTX_STUB_LOG.calls"
env| grep -E '^(GOWORK|GOFLAGS|GOTOOLCHAIN|GOOS|GOARCH|GOEXE)=' | sort >> "$QRTX_STUB_LOG"
case "$QRTX_STUB_MODE" in
fail) echo boom >&2; exit 1;;
moved) case "$2" in */src/*) echo "go: module github.com/millerscout/qrtx@v1.0.0 found (v1.0.0), but does not contain package ${2%@*}" >&2; exit 1;; esac
  pkg="$2"; name="${pkg##*/}"; name="${name%@*}"; printf '#!/bin/sh\n' > "$GOBIN/$name"; chmod +x "$GOBIN/$name";;
missing) echo "go: module github.com/millerscout/qrtx@v1.2.3 found (v1.2.3), but does not contain package ${2%@*}" >&2; exit 1;;
neterr) echo "dial tcp: lookup proxy.golang.org: no such host" >&2; exit 1;;
two) echo a > "$GOBIN/a"; echo b > "$GOBIN/b";;
none) ;;
*) pkg="$2"; name="${pkg##*/}"; name="${name%@*}"; printf '#!/bin/sh\n' > "$GOBIN/$name"; chmod +x "$GOBIN/$name";;
esac
`

type pluginEnv struct {
	dir string // the plugin directory
	log string // what the stub go was called with
}

// newPluginEnv puts a stub go on PATH, gives the test its own plugin directory
// and empty pluginDirs, and makes qrtx report version.
func newPluginEnv(t *testing.T, version string) pluginEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("windows: the stub go is a shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(stubGo), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	e := pluginEnv{dir: filepath.Join(t.TempDir(), "plugins"), log: filepath.Join(t.TempDir(), "stub.log")}
	t.Setenv("QRTX_PLUGIN_DIR", e.dir)
	t.Setenv("QRTX_STUB_LOG", e.log)
	t.Setenv("QRTX_STUB_MODE", "")
	stubPluginDirs(t, t.TempDir())
	prev := currentVersion
	currentVersion = func() string { return version }
	t.Cleanup(func() { currentVersion = prev })
	return e
}

func (e pluginEnv) manifest(t *testing.T) pluginManifest {
	t.Helper()
	m, err := readPluginManifest(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (e pluginEnv) stagingLeft(t *testing.T) []string {
	t.Helper()
	ents, _ := os.ReadDir(e.dir)
	var out []string
	for _, x := range ents {
		if strings.HasPrefix(x.Name(), "staging-") {
			out = append(out, x.Name())
		}
	}
	return out
}

func TestPluginInstallRecords(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	t.Setenv("GOOS", "plan9")
	t.Setenv("GOFLAGS", "-mod=vendor")
	for _, name := range []string{"wiki-s3", "qrtx-wiki-s3", "WIKI-S3"} {
		var out bytes.Buffer
		if err := InstallPlugin(name, "", &out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(out.String(), filepath.Join(e.dir, "qrtx-wiki-s3")) {
			t.Fatalf("%s: output does not name the path: %q", name, out.String())
		}
	}
	st, err := os.Stat(filepath.Join(e.dir, "qrtx-wiki-s3"))
	if err != nil || st.Mode()&0o111 == 0 {
		t.Fatalf("binary: %v %v", st, err)
	}
	rec := e.manifest(t).Plugins["wiki-s3"]
	if rec.Version != "v1.2.3" || rec.Pinned || rec.InstalledAt == "" {
		t.Fatalf("record: %+v", rec)
	}
	log, _ := os.ReadFile(e.log)
	for _, want := range []string{"install github.com/millerscout/qrtx/src/qrtx-wiki-s3@v1.2.3", "GOWORK=off", "GOFLAGS=\n", "GOTOOLCHAIN=auto"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("stub log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(string(log), "GOOS=") || strings.Contains(string(log), "GOARCH=") || strings.Contains(string(log), "mod=vendor") {
		t.Errorf("child kept a variable it must drop:\n%s", log)
	}
	if left := e.stagingLeft(t); len(left) != 0 {
		t.Errorf("staging left: %v", left)
	}
}

func TestPluginInstallBadNames(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	for _, name := range []string{"tracker-nope", "wiki-../x", ""} {
		err := InstallPlugin(name, "", &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "wiki-s3") {
			t.Errorf("%q: want an error listing the first-party names, got %v", name, err)
		}
	}
	if _, err := os.Stat(e.log); err == nil {
		t.Error("go ran for a bad name")
	}
}

func TestPluginInstallStubShapes(t *testing.T) {
	for _, mode := range []string{"two", "none"} {
		e := newPluginEnv(t, "v1.2.3")
		t.Setenv("QRTX_STUB_MODE", mode)
		if err := InstallPlugin("wiki-s3", "", &bytes.Buffer{}); err == nil {
			t.Fatalf("%s: want an error", mode)
		}
		if _, err := os.Stat(filepath.Join(e.dir, "qrtx-wiki-s3")); err == nil {
			t.Errorf("%s: installed something", mode)
		}
		if left := e.stagingLeft(t); len(left) != 0 {
			t.Errorf("%s: staging left: %v", mode, left)
		}
	}
}

func TestPluginInstallFailureKeepsOld(t *testing.T) {
	e := newPluginEnv(t, "v1.2.2")
	if err := InstallPlugin("wiki-s3", "", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	manifest, _ := os.ReadFile(filepath.Join(e.dir, pluginManifestFile))
	binary, _ := os.ReadFile(filepath.Join(e.dir, "qrtx-wiki-s3"))
	currentVersion = func() string { return "v1.2.3" }

	t.Setenv("QRTX_STUB_MODE", "fail")
	err := InstallPlugin("wiki-s3", "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "boom") || !strings.Contains(err.Error(), "go install github.com/millerscout/qrtx/src/qrtx-wiki-s3@v1.2.3") {
		t.Fatalf("want the cause and the manual line, got %v", err)
	}
	t.Setenv("PATH", t.TempDir()) // no go at all
	err = InstallPlugin("wiki-s3", "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "go is not on PATH") || !strings.Contains(err.Error(), "@v1.2.3") {
		t.Fatalf("no go: %v", err)
	}
	m2, _ := os.ReadFile(filepath.Join(e.dir, pluginManifestFile))
	b2, _ := os.ReadFile(filepath.Join(e.dir, "qrtx-wiki-s3"))
	if !bytes.Equal(manifest, m2) || !bytes.Equal(binary, b2) {
		t.Error("a failed install changed what was installed")
	}
	if left := e.stagingLeft(t); len(left) != 0 {
		t.Errorf("staging left: %v", left)
	}
}

func TestPluginInstallCorruptManifest(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, pluginManifestFile), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := InstallPlugin("wiki-s3", "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "fix or delete it") || !strings.Contains(err.Error(), "run by hand: go install") {
		t.Fatalf("want a manifest error with the manual line, got %v", err)
	}
	if _, serr := os.Stat(e.log); serr == nil {
		t.Error("go ran although plugins.json is unreadable")
	}
	if _, err := PluginAutoStatus(); err == nil {
		t.Error("auto status must report the unreadable file")
	}
}

func TestPluginUpdateQuietKeepsCauses(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	writeAutoManifest(t, e, false, map[string]pluginRecord{"wiki-s3": {Version: "v1.2.2"}})
	t.Setenv("QRTX_STUB_MODE", "fail")
	err := UpdatePlugins("", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("the cause must be in the returned error: %v", err)
	}
}

func TestPluginLockReleaseOnlyOwn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := takePluginLock(path, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// Another run took over: its lock must survive our release.
	if err := os.WriteFile(path, []byte("other 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	release()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("release removed a lock it no longer owned")
	}
}

func TestPluginInstallNotRelease(t *testing.T) {
	for _, v := range []string{"(devel)", "", "v1.2.4-0.20261204-abc123+dirty", "v0.0.0-20261204000000-abcdef123456", "v1.2.3-rc1"} {
		e := newPluginEnv(t, v)
		err := InstallPlugin("wiki-s3", "", &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "--version") {
			t.Errorf("%q: want a refusal naming --version, got %v", v, err)
		}
		if err := UpdatePlugins("", &bytes.Buffer{}); err == nil {
			t.Errorf("%q: update ran", v)
		}
		if _, err := os.Stat(e.log); err == nil {
			t.Errorf("%q: go ran", v)
		}
		if err := InstallPlugin("wiki-s3", "latest", &bytes.Buffer{}); err != nil {
			t.Errorf("%q: --version latest: %v", v, err)
		}
		log, _ := os.ReadFile(e.log)
		if !strings.Contains(string(log), "qrtx-wiki-s3@latest") {
			t.Errorf("%q: log %s", v, log)
		}
		rec := e.manifest(t).Plugins["wiki-s3"]
		if !rec.Pinned {
			t.Errorf("%q: a given version must pin: %+v", v, rec)
		}
	}
}

func TestPluginInstallRecordsBuiltVersion(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	prev := readBinVersion
	readBinVersion = func(string) (string, error) { return "v1.9.0", nil }
	t.Cleanup(func() { readBinVersion = prev })
	if err := InstallPlugin("wiki-s3", "latest", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if rec := e.manifest(t).Plugins["wiki-s3"]; rec.Version != "v1.9.0" || !rec.Pinned {
		t.Fatalf("record: %+v", rec)
	}
}

func TestPluginInstallWarnsOtherCopies(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	next, onPath := t.TempDir(), t.TempDir()
	writeExecutable(t, next, "qrtx-wiki-s3")
	writeExecutable(t, onPath, "qrtx-wiki-s3")
	stubPluginDirs(t, next)
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+onPath)
	var out bytes.Buffer
	if err := InstallPlugin("wiki-s3", "", &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "next to qrtx is used before") || !strings.Contains(s, "is on PATH; the plugin directory copy is found first") {
		t.Errorf("warnings missing:\n%s", s)
	}
	_ = e
}

func TestPluginInstallConcurrentAndStale(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	lock := filepath.Join(e.dir, pluginLockFile)
	if err := os.WriteFile(lock, []byte("999 x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(e.dir, "staging-dead")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, name := range []string{"wiki-s3", "wiki-gcs"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = InstallPlugin(name, "", &bytes.Buffer{})
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("install %d: %v", i, err)
		}
	}
	m := e.manifest(t)
	if _, ok := m.Plugins["wiki-s3"]; !ok {
		t.Errorf("manifest lost wiki-s3: %+v", m)
	}
	if _, ok := m.Plugins["wiki-gcs"]; !ok {
		t.Errorf("manifest lost wiki-gcs: %+v", m)
	}
	if left := e.stagingLeft(t); len(left) != 0 {
		t.Errorf("staging left: %v", left)
	}
}

func TestPluginListUpdate(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// wiki-s3 old, wiki-gcs pinned, wiki-http unlisted in the manifest,
	// tracker-github on PATH only, tracker-jira nowhere.
	for _, n := range []string{"wiki-s3", "wiki-gcs", "wiki-http"} {
		writeExecutable(t, e.dir, "qrtx-"+n)
	}
	m := pluginManifest{Plugins: map[string]pluginRecord{
		"wiki-s3":  {Version: "v1.2.2"},
		"wiki-gcs": {Version: "v1.0.0", Pinned: true},
	}}
	if err := writeJSONAtomic(filepath.Join(e.dir, pluginManifestFile), m); err != nil {
		t.Fatal(err)
	}
	onPath := t.TempDir()
	writeExecutable(t, onPath, "qrtx-tracker-github")
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+onPath)

	rows, err := ListPlugins()
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]PluginInfo{}
	for _, r := range rows {
		by[r.Name] = r
	}
	if r := by["wiki-s3"]; !r.Installed || r.Version != "v1.2.2" || !r.Outdated {
		t.Errorf("wiki-s3: %+v", r)
	}
	if r := by["wiki-gcs"]; !r.Pinned || r.Outdated {
		t.Errorf("wiki-gcs: %+v", r)
	}
	if r := by["wiki-http"]; !r.Installed || r.Version != "unknown" || r.Outdated {
		t.Errorf("wiki-http: %+v", r)
	}
	if r := by["tracker-github"]; r.Installed || r.OnPath == "" {
		t.Errorf("tracker-github: %+v", r)
	}
	if r := by["tracker-jira"]; r.Installed || r.OnPath != "" {
		t.Errorf("tracker-jira: %+v", r)
	}

	var out bytes.Buffer
	if err := UpdatePlugins("", &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	log, _ := os.ReadFile(e.log)
	if !strings.Contains(string(log), "qrtx-wiki-s3@v1.2.3") || strings.Contains(string(log), "wiki-gcs") {
		t.Errorf("update must reinstall wiki-s3 only:\n%s", log)
	}
	if rec := e.manifest(t).Plugins["wiki-s3"]; rec.Version != "v1.2.3" {
		t.Errorf("wiki-s3 not updated: %+v", rec)
	}
	if !strings.Contains(out.String(), "wiki-gcs is pinned") {
		t.Errorf("pin not reported:\n%s", out.String())
	}

	// Not installed: fetch nothing, point at install.
	_ = os.Remove(e.log)
	err = UpdatePlugins("tracker-jira", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "qrtx plugin install tracker-jira") {
		t.Errorf("update of a missing plugin: %v", err)
	}
	if _, err := os.Stat(e.log); err == nil {
		t.Error("go ran for a plugin that is not installed")
	}
	// Installing again without --version unpins.
	if err := InstallPlugin("wiki-gcs", "", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if rec := e.manifest(t).Plugins["wiki-gcs"]; rec.Pinned || rec.Version != "v1.2.3" {
		t.Errorf("wiki-gcs not unpinned: %+v", rec)
	}
}

func TestPluginUpdateRefusesWhenLocked(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, pluginUpdateLock), []byte("1 x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := UpdatePlugins("", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "another update") {
		t.Fatalf("want a refusal, got %v", err)
	}
}

func TestPluginInstallFallsBackToOldPath(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	t.Setenv("QRTX_STUB_MODE", "moved")
	var out bytes.Buffer
	if err := InstallPlugin("wiki-s3", "", &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	calls, _ := os.ReadFile(e.log + ".calls")
	want := "github.com/millerscout/qrtx/src/qrtx-wiki-s3@v1.2.3\ngithub.com/millerscout/qrtx/cmd/qrtx-wiki-s3@v1.2.3\n"
	if string(calls) != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", calls, want)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "qrtx-wiki-s3")); err != nil {
		t.Fatal(err)
	}
}

func TestPluginInstallNoFallbackOnOtherErrors(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	t.Setenv("QRTX_STUB_MODE", "neterr")
	err := InstallPlugin("wiki-s3", "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no such host") {
		t.Fatalf("want the network error, got %v", err)
	}
	calls, _ := os.ReadFile(e.log + ".calls")
	if strings.Count(string(calls), "\n") != 1 {
		t.Fatalf("a network error must not retry:\n%s", calls)
	}
	// Both paths missing: the error names both attempts and installs nothing.
	t.Setenv("QRTX_STUB_MODE", "")
	_ = os.Remove(e.log + ".calls")
}

func TestPluginInstallBothPathsMissing(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	t.Setenv("QRTX_STUB_MODE", "missing")
	err := InstallPlugin("wiki-s3", "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "/src/qrtx-wiki-s3@v1.2.3") || !strings.Contains(err.Error(), "/cmd/qrtx-wiki-s3@v1.2.3") {
		t.Fatalf("want both attempts named, got %v", err)
	}
	if _, serr := os.Stat(filepath.Join(e.dir, "qrtx-wiki-s3")); serr == nil {
		t.Error("installed something")
	}
}

func TestPluginCatalogMatchesCmd(t *testing.T) {
	ents, err := os.ReadDir(filepath.Join(testroot.Dir(t), "src"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() && (strings.HasPrefix(n, "qrtx-tracker-") || strings.HasPrefix(n, "qrtx-wiki-")) {
			want = append(want, strings.TrimPrefix(n, "qrtx-"))
		}
	}
	got := append([]string(nil), PluginCatalog...)
	if len(got) != len(want) {
		t.Fatalf("catalog %v, cmd/ has %v", got, want)
	}
	have := map[string]bool{}
	for _, g := range got {
		have[g] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("cmd/qrtx-%s is not in PluginCatalog", w)
		}
	}
}

func TestPluginInstallHint(t *testing.T) {
	if got := installHint("qrtx-wiki-s3"); got != "qrtx plugin install wiki-s3" {
		t.Errorf("first-party: %q", got)
	}
	if got := installHint("qrtx-tracker-fakeplug"); !strings.HasPrefix(got, "go install github.com/millerscout/qrtx/src/qrtx-tracker-fakeplug@") {
		t.Errorf("third-party: %q", got)
	}
}

func writeAutoManifest(t *testing.T, e pluginEnv, auto bool, recs map[string]pluginRecord) {
	t.Helper()
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for n := range recs {
		writeExecutable(t, e.dir, "qrtx-"+n)
	}
	if err := writeJSONAtomic(filepath.Join(e.dir, pluginManifestFile), pluginManifest{AutoUpdate: auto, Plugins: recs}); err != nil {
		t.Fatal(err)
	}
}

func TestPluginAutoNoticeWhenOff(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	writeAutoManifest(t, e, false, map[string]pluginRecord{"wiki-s3": {Version: "v1.2.2"}})
	spawned := false
	note := AutoUpdatePlugins(time.Now(), func() error { spawned = true; return nil })
	if spawned || !strings.Contains(note, "qrtx plugin update") || !strings.Contains(note, "wiki-s3") {
		t.Fatalf("spawned=%v note=%q", spawned, note)
	}
	if _, err := os.Stat(filepath.Join(e.dir, pluginAutoFile)); err == nil {
		t.Error("off must not record an attempt")
	}
}

func TestPluginAutoSpawnsOnceAndThrottles(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	writeAutoManifest(t, e, true, map[string]pluginRecord{"wiki-s3": {Version: "v1.2.2"}})
	n := 0
	spawn := func() error { n++; return nil }
	now := time.Now()
	if note := AutoUpdatePlugins(now, spawn); note != "" || n != 1 {
		t.Fatalf("first: note=%q spawned=%d", note, n)
	}
	AutoUpdatePlugins(now.Add(time.Hour), spawn)
	if n != 1 {
		t.Fatalf("inside 24h: spawned=%d", n)
	}
	AutoUpdatePlugins(now.Add(25*time.Hour), spawn)
	if n != 2 {
		t.Fatalf("after 24h: spawned=%d", n)
	}
	var st pluginAutoState
	b, _ := os.ReadFile(filepath.Join(e.dir, pluginAutoFile))
	if err := json.Unmarshal(b, &st); err != nil || st.LastAttempt == "" {
		t.Fatalf("auto-state: %s %v", b, err)
	}
	m, _ := os.ReadFile(filepath.Join(e.dir, pluginManifestFile))
	if strings.Contains(string(m), "last_attempt") {
		t.Error("the attempt time must not be in plugins.json")
	}
}

func TestPluginAutoLockAndStaleLock(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	writeAutoManifest(t, e, true, map[string]pluginRecord{"wiki-s3": {Version: "v1.2.2"}})
	lock := filepath.Join(e.dir, pluginUpdateLock)
	if err := os.WriteFile(lock, []byte("1 x"), 0o600); err != nil {
		t.Fatal(err)
	}
	n := 0
	spawn := func() error { n++; return nil }
	AutoUpdatePlugins(time.Now(), spawn)
	if n != 0 {
		t.Fatalf("held lock: spawned=%d", n)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	AutoUpdatePlugins(time.Now(), spawn)
	if n != 1 {
		t.Fatalf("stale lock: spawned=%d", n)
	}
}

func TestPluginAutoQuietCases(t *testing.T) {
	spawn := func() error { t.Error("spawned"); return nil }
	// Nothing installed, everything current or pinned.
	e := newPluginEnv(t, "v1.2.3")
	if note := AutoUpdatePlugins(time.Now(), spawn); note != "" {
		t.Errorf("empty: %q", note)
	}
	writeAutoManifest(t, e, true, map[string]pluginRecord{
		"wiki-s3":  {Version: "v1.2.3"},
		"wiki-gcs": {Version: "v1.0.0", Pinned: true},
	})
	if note := AutoUpdatePlugins(time.Now(), spawn); note != "" {
		t.Errorf("current or pinned: %q", note)
	}
	// A build that is not a release: no notice and no update.
	writeAutoManifest(t, e, true, map[string]pluginRecord{"wiki-s3": {Version: "v1.2.2"}})
	currentVersion = func() string { return "v1.2.4-0.20261204-abc+dirty" }
	if note := AutoUpdatePlugins(time.Now(), spawn); note != "" {
		t.Errorf("not a release: %q", note)
	}
	rows, err := ListPlugins()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Outdated {
			t.Errorf("%s marked outdated by a build that is not a release", r.Name)
		}
	}
}

func TestPluginAutoFlag(t *testing.T) {
	newPluginEnv(t, "v1.2.3")
	if PluginAutoUpdate() {
		t.Fatal("auto-update must be off by default")
	}
	if err := SetPluginAutoUpdate(true); err != nil {
		t.Fatal(err)
	}
	if !PluginAutoUpdate() {
		t.Fatal("not on")
	}
	if err := SetPluginAutoUpdate(false); err != nil {
		t.Fatal(err)
	}
	if PluginAutoUpdate() {
		t.Fatal("not off")
	}
}

// S12: a plugin that plugins.json records and whose binary is gone is named
// with the command that installs it; it is no failure, and the outdated
// installed plugins are still updated.
func TestPluginUpdateNamesMissingBinary(t *testing.T) {
	e := newPluginEnv(t, "v1.2.3")
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, e.dir, "qrtx-wiki-s3")
	m := pluginManifest{Plugins: map[string]pluginRecord{
		"wiki-s3":       {Version: "v1.2.2"},
		"tracker-kaneo": {Version: "v0.11.50"},
	}}
	if err := writeJSONAtomic(filepath.Join(e.dir, pluginManifestFile), m); err != nil {
		t.Fatal(err)
	}
	before, _ := ListPlugins()

	var out bytes.Buffer
	if err := UpdatePlugins("", &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	want := "tracker-kaneo: recorded at v0.11.50 but " + filepath.Join(e.dir, pluginFile("tracker-kaneo")) + " is gone; run: qrtx plugin install tracker-kaneo\n"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("missing line %q in:\n%s", want, out.String())
	}
	if strings.Count(out.String(), "is gone") != 1 {
		t.Fatalf("a plugin with no record was named:\n%s", out.String())
	}
	if log, _ := os.ReadFile(e.log); !strings.Contains(string(log), "qrtx-wiki-s3@v1.2.3") || strings.Contains(string(log), "kaneo") {
		t.Fatalf("update must reinstall wiki-s3 only:\n%s", log)
	}
	// With io.Discard (plugin update --quiet) nothing is written and nothing fails.
	if err := UpdatePlugins("", io.Discard); err != nil {
		t.Fatal(err)
	}
	// plugin list is unchanged: the plugin is still a row that is not installed.
	after, _ := ListPlugins()
	for i, r := range before {
		if r.Name == "tracker-kaneo" && (r.Installed || after[i] != r) {
			t.Fatalf("list row: before %+v, after %+v", r, after[i])
		}
	}
}
