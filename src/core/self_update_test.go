package qrtx

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// stubSelfGo answers `go env`, `go list` and `go install` for the self-update
// tests.
const stubSelfGo = `#!/bin/sh
case "$1" in
env) printf '%s\n%s\n' "$QRTX_STUB_GOBIN" "$QRTX_STUB_GOPATH"; exit 0;;
list) if [ "$QRTX_STUB_MODE" = listfail ]; then echo nonet >&2; exit 1; fi
  if [ "$QRTX_STUB_MODE" = stale ] && [ "$GOPROXY" != direct ]; then echo "$QRTX_STUB_STALE"; exit 0; fi
  if [ "$QRTX_STUB_MODE" = nodirect ]; then if [ "$GOPROXY" = direct ]; then echo nogit >&2; exit 1; fi; echo "$QRTX_STUB_STALE"; exit 0; fi
  echo "$QRTX_STUB_LATEST"; exit 0;;
esac
echo "$@" > "$QRTX_STUB_LOG"
env | grep -E '^(GOBIN|CGO_ENABLED|GOPROXY)=' | sort >> "$QRTX_STUB_LOG"
case "$QRTX_STUB_MODE" in
fail) echo boom >&2; exit 1;;
sleep) exec sleep 5;;
two) echo a > "$GOBIN/a"; echo b > "$GOBIN/b";;
none) ;;
badstart) printf '#!/bin/sh\nexit 3\n' > "$GOBIN/qrtx"; chmod +x "$GOBIN/qrtx";;
*) printf '#!/bin/sh\nexit 0\n' > "$GOBIN/qrtx"; chmod +x "$GOBIN/qrtx";;
esac
`

type selfEnv struct {
	installDir string // what go install writes to, and where the running qrtx sits
	exe        string
	pluginDir  string
	log        string
}

// selfUpdateErr runs SelfUpdate and keeps only the error, for the tests that
// do not look at the result.
func selfUpdateErr(w io.Writer, opts SelfUpdateOpts) error {
	_, err := SelfUpdate(w, opts)
	return err
}

const oldBinary = "#!/bin/sh\n# old qrtx\n"

// newSelfEnv puts a stub go on PATH, a running qrtx in the go install
// directory, and makes qrtx report cur while go reports latest.
func newSelfEnv(t *testing.T, cur, latest string) selfEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("windows: the stub go is a shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(stubSelfGo), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	e := selfEnv{
		installDir: t.TempDir(),
		pluginDir:  filepath.Join(t.TempDir(), "plugins"),
		log:        filepath.Join(t.TempDir(), "stub.log"),
	}
	e.exe = filepath.Join(e.installDir, "qrtx")
	if err := os.WriteFile(e.exe, []byte(oldBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_PLUGIN_DIR", e.pluginDir)
	t.Setenv(NoUpdateCheckEnv, "")
	t.Setenv("QRTX_STUB_LOG", e.log)
	t.Setenv("QRTX_STUB_MODE", "")
	t.Setenv("QRTX_STUB_GOBIN", e.installDir)
	t.Setenv("QRTX_STUB_GOPATH", "")
	t.Setenv("QRTX_STUB_LATEST", latest)

	prevVer, prevBin, prevExe, prevSet := currentVersion, readBinVersion, selfExecutable, selfBuildSettings
	prevGOOS, prevRename, prevLimit := selfGOOS, renameFile, pluginBuildLimit
	currentVersion = func() string { return cur }
	readBinVersion = func(string) (string, error) { return latest, nil }
	selfExecutable = func() (string, error) { return e.exe, nil }
	selfBuildSettings = func() (string, string) { return "", "" }
	t.Cleanup(func() {
		currentVersion, readBinVersion, selfExecutable, selfBuildSettings = prevVer, prevBin, prevExe, prevSet
		selfGOOS, renameFile, pluginBuildLimit = prevGOOS, prevRename, prevLimit
	})
	return e
}

func (e selfEnv) exeBytes(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(e.exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e selfEnv) stubLog(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(e.log)
	return string(b)
}

// leftovers lists staging directories and stray files in the install directory.
func (e selfEnv) leftovers(t *testing.T) []string {
	t.Helper()
	ents, _ := os.ReadDir(e.installDir)
	var out []string
	for _, x := range ents {
		if x.Name() != "qrtx" {
			out = append(out, x.Name())
		}
	}
	return out
}

// S1: the binary is replaced and the output names both versions.
func TestSelfUpdateReplacesBinary(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	var out bytes.Buffer
	res, err := SelfUpdate(&out, SelfUpdateOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Replaced || res.Old != "v0.11.0" || res.New != "v0.12.0" || out.Len() != 0 {
		t.Fatalf("result %+v output %q", res, out.String())
	}
	if got := e.exeBytes(t); got == oldBinary || !strings.Contains(got, "exit 0") {
		t.Fatalf("binary not replaced: %q", got)
	}
	if st, _ := os.Stat(e.exe); st.Mode()&0o111 == 0 {
		t.Fatalf("not executable: %v", st.Mode())
	}
	if !strings.Contains(e.stubLog(t), "install github.com/millerscout/qrtx/src/qrtx@v0.12.0") {
		t.Fatalf("stub log %q", e.stubLog(t))
	}
	if l := e.leftovers(t); len(l) != 0 {
		t.Fatalf("left behind: %v", l)
	}
}

// S2: nothing newer, nothing touched.
func TestSelfUpdateUpToDate(t *testing.T) {
	for _, latest := range []string{"v0.11.0", "v0.10.9"} {
		e := newSelfEnv(t, "v0.11.0", latest)
		var out bytes.Buffer
		res, err := SelfUpdate(&out, SelfUpdateOpts{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Replaced || res.Old != "v0.11.0" {
			t.Fatalf("latest %s: result %+v", latest, res)
		}
		if e.exeBytes(t) != oldBinary || len(e.leftovers(t)) != 0 {
			t.Fatalf("latest %s: touched the install directory", latest)
		}
	}
}

// The public proxy caches @latest and lags a fresh tag: the lookup must ask the
// origin (GOPROXY=direct) first, and only use the proxy when the origin fails.
func TestSelfUpdateCheckBypassesProxyCache(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"stale", "v0.11.2 is available"},    // direct sees the fresh tag
		{"nodirect", "v0.11.1 is available"}, // direct fails, proxy answer is used
	} {
		newSelfEnv(t, "v0.11.0", "v0.11.2")
		t.Setenv("QRTX_STUB_MODE", tc.mode)
		t.Setenv("QRTX_STUB_STALE", "v0.11.1")
		var out bytes.Buffer
		if err := selfUpdateErr(&out, SelfUpdateOpts{Check: true}); err != nil {
			t.Fatalf("%s: %v", tc.mode, err)
		}
		if !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%s: output %q, want %q", tc.mode, out.String(), tc.want)
		}
	}
}

// The install follows the route the lookup used: a tag the origin shows may not
// be in the proxy yet, so go install must not go through it either.
func TestSelfUpdateInstallUsesLookupRoute(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		direct bool
	}{{"stale", true}, {"nodirect", false}} {
		e := newSelfEnv(t, "v0.11.0", "v0.11.2")
		t.Setenv("QRTX_STUB_MODE", tc.mode)
		t.Setenv("QRTX_STUB_STALE", "v0.11.1")
		t.Setenv("GOPROXY", "https://proxy.golang.org,direct")
		readBinVersion = func(string) (string, error) {
			if tc.direct {
				return "v0.11.2", nil
			}
			return "v0.11.1", nil
		}
		if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
			t.Fatalf("%s: %v", tc.mode, err)
		}
		if got := strings.Contains(e.stubLog(t), "GOPROXY=direct"); got != tc.direct {
			t.Fatalf("%s: GOPROXY=direct in install env = %v, want %v: %q", tc.mode, got, tc.direct, e.stubLog(t))
		}
	}
}

// S2/D7: v0.9.0 is lower than v0.10.0.
func TestSelfUpdateVersionOrder(t *testing.T) {
	if !versionNewer("v0.9.0", "v0.10.0") || versionNewer("v0.10.0", "v0.9.0") || versionNewer("v1.2.3", "v1.2.3") {
		t.Fatal("versionNewer compares as strings")
	}
	if versionNewer("(devel)", "v1.0.0") || versionNewer("v1.0.0", "v1.0.1-0.2026+dirty") {
		t.Fatal("a non-release must never compare as newer")
	}
}

// S3: every failed build leaves the binary and no staging directory.
func TestSelfUpdateFailureKeepsOld(t *testing.T) {
	for _, mode := range []string{"fail", "two", "none", "badstart", "sleep"} {
		t.Run(mode, func(t *testing.T) {
			e := newSelfEnv(t, "v0.11.0", "v0.12.0")
			t.Setenv("QRTX_STUB_MODE", mode)
			if mode == "sleep" {
				pluginBuildLimit = 150 * time.Millisecond
			}
			res, err := SelfUpdate(&bytes.Buffer{}, SelfUpdateOpts{})
			if err == nil {
				t.Fatal("want an error")
			}
			if !strings.Contains(res.Manual, "go install github.com/millerscout/qrtx/src/qrtx@v0.12.0") {
				t.Fatalf("no manual command: %+v", res)
			}
			if mode == "sleep" && !strings.Contains(err.Error(), "timed out") {
				t.Fatalf("want a timeout: %v", err)
			}
			if e.exeBytes(t) != oldBinary || len(e.leftovers(t)) != 0 {
				t.Fatalf("binary or directory changed: %v", e.leftovers(t))
			}
		})
	}
}

// S3: a binary that reports another version is not installed.
func TestSelfUpdateWrongVersionKeepsOld(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	readBinVersion = func(string) (string, error) { return "v0.11.5", nil }
	err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{})
	if err == nil || !strings.Contains(err.Error(), "reports v0.11.5") {
		t.Fatalf("err %v", err)
	}
	if e.exeBytes(t) != oldBinary || len(e.leftovers(t)) != 0 {
		t.Fatal("binary or directory changed")
	}
}

// S4: a failed replace leaves the old binary and says what happened.
func TestSelfUpdateReplaceFailure(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	renameFile = func(string, string) error { return errors.New("denied") }
	err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{})
	if err == nil || !strings.Contains(err.Error(), "denied") || strings.Contains(err.Error(), "close any program") {
		t.Fatalf("err %v", err)
	}
	if e.exeBytes(t) != oldBinary || len(e.leftovers(t)) != 0 {
		t.Fatal("binary or directory changed")
	}
}

// S16 and S4 on Windows: the running exe is renamed aside; a failed second
// rename puts it back.
func TestSelfUpdateWindowsRenamesAside(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	selfGOOS = "windows"
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(e.exe + ".old"); err != nil || string(b) != oldBinary {
		t.Fatalf(".old = %q, %v", b, err)
	}
	if e.exeBytes(t) == oldBinary {
		t.Fatal("new binary not in place")
	}

	// The next update removes the .old file; and a failed second rename restores.
	t2 := newSelfEnv(t, "v0.11.0", "v0.12.0")
	selfGOOS = "windows"
	calls := 0
	renameFile = func(a, b string) error {
		calls++
		if calls == 2 {
			return errors.New("locked")
		}
		return os.Rename(a, b)
	}
	err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{})
	if err == nil || !strings.Contains(err.Error(), "locked") || strings.Contains(err.Error(), "close any program") {
		t.Fatalf("a non-sharing error must not blame another program: %v", err)
	}
	if t2.exeBytes(t) != oldBinary {
		t.Fatal("old binary not put back")
	}
	if _, err := os.Stat(t2.exe + ".old"); err == nil {
		t.Fatal(".old left behind")
	}

	// A sharing violation gets the hint.
	t3 := newSelfEnv(t, "v0.11.0", "v0.12.0")
	selfGOOS = "windows"
	prev := isSharingViolation
	isSharingViolation = func(error) bool { return true }
	defer func() { isSharingViolation = prev }()
	renameFile = func(a, b string) error {
		if strings.HasSuffix(b, ".old") || strings.HasSuffix(a, ".old") {
			return os.Rename(a, b)
		}
		return errors.New("in use")
	}
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err == nil || !strings.Contains(err.Error(), "close any program") {
		t.Fatalf("err %v", err)
	}
	if t3.exeBytes(t) != oldBinary {
		t.Fatal("old binary not put back")
	}
}

// S16: an update that finds nothing newer still removes the leftover .old file,
// a check does not, and a check prints what it found.
func TestSelfUpdateRemovesLeftovers(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.11.0")
	old := e.exe + ".old"
	if err := os.WriteFile(old, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := selfUpdateErr(&out, SelfUpdateOpts{Check: true}); err != nil || !strings.Contains(out.String(), "up to date") {
		t.Fatalf("check: %q %v", out.String(), err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("a check removed the .old file")
	}
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal(".old kept by an up-to-date update")
	}
	t.Setenv("QRTX_STUB_LATEST", "v0.12.0")
	out.Reset()
	if err := selfUpdateErr(&out, SelfUpdateOpts{Check: true}); err != nil || !strings.Contains(out.String(), "v0.12.0 is available") {
		t.Fatalf("check: %q %v", out.String(), err)
	}
}

// S5: the build keeps the running binary's cgo setting and tags.
func TestSelfUpdateKeepsBuildMode(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	selfBuildSettings = func() (string, string) { return "0", "x,y" }
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatal(err)
	}
	log := e.stubLog(t)
	if !strings.Contains(log, "-tags x,y") || !strings.Contains(log, "CGO_ENABLED=0") {
		t.Fatalf("stub log %q", log)
	}
}

// S6: a binary outside the go install directory is never replaced.
func TestSelfUpdateRefusesOtherDirectory(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	other := filepath.Join(t.TempDir(), "qrtx")
	if err := os.WriteFile(other, []byte(oldBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	selfExecutable = func() (string, error) { return other, nil }
	err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{})
	if err == nil || !strings.Contains(err.Error(), e.installDir) || !strings.Contains(err.Error(), "go install github.com/millerscout/qrtx/src/qrtx@latest") {
		t.Fatalf("err %v", err)
	}
	if e.stubLog(t) != "" {
		t.Fatalf("go install ran: %q", e.stubLog(t))
	}
	if b, _ := os.ReadFile(other); string(b) != oldBinary {
		t.Fatal("binary changed")
	}
}

// S6: a symlink into the go install directory counts as outside; a directory
// that is the same after resolving symlinks counts as inside.
func TestSelfUpdateSymlinkedInstallDir(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	link := filepath.Join(t.TempDir(), "gobin")
	if err := os.Symlink(e.installDir, link); err != nil {
		t.Skip("no symlinks")
	}
	t.Setenv("QRTX_STUB_GOBIN", link)
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatal(err)
	}
	if e.exeBytes(t) == oldBinary {
		t.Fatal("not replaced through a symlinked GOBIN")
	}
}

// GOBIN empty: the first GOPATH entry's bin is the install directory.
func TestSelfUpdateUsesGOPATH(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	gopath := t.TempDir()
	bin := filepath.Join(gopath, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "qrtx"), []byte(oldBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_STUB_GOBIN", "")
	t.Setenv("QRTX_STUB_GOPATH", gopath+string(os.PathListSeparator)+"/elsewhere")
	selfExecutable = func() (string, error) { return filepath.Join(bin, "qrtx"), nil }
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "qrtx")); string(b) == oldBinary {
		t.Fatal("not replaced")
	}
	_ = e
}

// S13: a development build, a missing go and a failed lookup say why and fail.
func TestSelfUpdateSkipsWhatItCannotUpdate(t *testing.T) {
	for _, cur := range []string{"(devel)", "v0.11.1-0.20261204-abc123", "v0.11.0+dirty", ""} {
		e := newSelfEnv(t, cur, "v0.12.0")
		err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{})
		if err == nil || !strings.Contains(err.Error(), "not a release") {
			t.Fatalf("version %q: err %v", cur, err)
		}
		if e.stubLog(t) != "" || e.exeBytes(t) != oldBinary {
			t.Fatalf("version %q: did something", cur)
		}
	}
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	t.Setenv("PATH", t.TempDir())
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err == nil || !strings.Contains(err.Error(), "go is not on PATH") {
		t.Fatalf("err %v", err)
	}
	e2 := newSelfEnv(t, "v0.11.0", "v0.12.0")
	t.Setenv("QRTX_STUB_MODE", "listfail")
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err == nil || !strings.Contains(err.Error(), "latest release") {
		t.Fatalf("err %v", err)
	}
	if e2.exeBytes(t) != oldBinary {
		t.Fatal("binary changed")
	}
	_ = e
}

// S14: a second run while one holds the lock does not build.
func TestSelfUpdateSecondRunWaitsForNone(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	if err := os.MkdirAll(e.pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(e.pluginDir, selfUpdateLock)
	if err := os.WriteFile(lock, []byte("1 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{})
	if err == nil || !strings.Contains(err.Error(), "another update is running") {
		t.Fatalf("err %v", err)
	}
	if e.stubLog(t) != "" {
		t.Fatal("built while the lock was held")
	}
	// A lock older than 30 minutes is taken over.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatalf("stale lock not taken over: %v", err)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Fatal("lock left behind")
	}
}

// S17: the staging directory lives in the go install directory, even when the
// plugin directory is elsewhere, and a stale one is swept.
func TestSelfUpdateStagesInInstallDir(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	stale := filepath.Join(e.installDir, selfStagingPrefix+"old")
	if err := os.Mkdir(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(e.installDir, selfStagingPrefix+"fresh")
	if err := os.Mkdir(fresh, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.stubLog(t), "GOBIN="+e.installDir+string(os.PathSeparator)+selfStagingPrefix) {
		t.Fatalf("GOBIN not inside the install directory: %q", e.stubLog(t))
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("stale staging directory kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("a fresh staging directory was removed")
	}
}

// S18: an unwritable go install directory fails before building.
func TestSelfUpdateUnwritableInstallDir(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	if err := os.Chmod(e.installDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(e.installDir, 0o755)
	if f, err := os.CreateTemp(e.installDir, "probe"); err == nil {
		f.Close()
		t.Skip("directory stays writable (running as root)")
	}
	res, err := SelfUpdate(&bytes.Buffer{}, SelfUpdateOpts{})
	if err == nil || !strings.Contains(err.Error(), "cannot write to") || !strings.Contains(res.Manual, "go install github.com/millerscout/qrtx/src/qrtx@v0.12.0") {
		t.Fatalf("err %v", err)
	}
	if e.stubLog(t) != "" {
		t.Fatal("built into an unwritable directory")
	}
	if e.exeBytes(t) != oldBinary {
		t.Fatal("binary changed")
	}
}

// S12: with Chain the new binary runs plugin update; a failure there is
// reported but does not fail the update.
func TestSelfUpdateChainsPluginUpdate(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	var ran string
	prev := runPluginUpdate
	runPluginUpdate = func(exe string, w io.Writer) error {
		ran = exe
		return errors.New("boom")
	}
	defer func() { runPluginUpdate = prev }()
	var out bytes.Buffer
	if err := selfUpdateErr(&out, SelfUpdateOpts{Chain: true, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if ran != e.exe {
		t.Fatalf("plugin update ran %q, want %q", ran, e.exe)
	}
	if !strings.Contains(out.String(), "plugin update with the new qrtx failed") || strings.Contains(out.String(), "->") {
		t.Fatalf("output %q", out.String())
	}
	ran = ""
	e2 := newSelfEnv(t, "v0.11.0", "v0.12.0")
	runPluginUpdate = func(string, io.Writer) error { ran = "x"; return nil }
	_ = e2
	if err := selfUpdateErr(&bytes.Buffer{}, SelfUpdateOpts{}); err != nil || ran != "" {
		t.Fatalf("a manual update chained plugins: %v %q", err, ran)
	}
}

// The result says whether the binary was replaced, with both versions and the
// path of the running binary; an up-to-date run reports no replace; every
// cannot-update case is ErrNotUpdatable and every error is one line; a run
// without Check prints nothing.
func TestSelfUpdateResult(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	var out bytes.Buffer
	res, err := SelfUpdate(&out, SelfUpdateOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Replaced || res.Old != "v0.11.0" || res.New != "v0.12.0" || res.Path != e.exe {
		t.Fatalf("result %+v", res)
	}
	if out.Len() != 0 {
		t.Fatalf("printed %q", out.String())
	}

	e = newSelfEnv(t, "v0.11.0", "v0.11.0")
	res, err = SelfUpdate(&out, SelfUpdateOpts{})
	if err != nil || res.Replaced || res.Old != "v0.11.0" || res.New != "v0.11.0" || res.Path != e.exe || out.Len() != 0 {
		t.Fatalf("up to date: %+v %v %q", res, err, out.String())
	}

	oneLine := func(name string, err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), "\n") || strings.HasPrefix(err.Error(), "self-update") {
			t.Fatalf("%s: error %v", name, err)
		}
	}
	notUpdatable := func(name string, err error) {
		t.Helper()
		oneLine(name, err)
		if !errors.Is(err, ErrNotUpdatable) {
			t.Fatalf("%s: not ErrNotUpdatable: %v", name, err)
		}
	}

	newSelfEnv(t, "(devel)", "v0.12.0")
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("devel build", err)

	newSelfEnv(t, "v0.11.0", "v0.12.0")
	t.Setenv("PATH", t.TempDir())
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("no go", err)

	e = newSelfEnv(t, "v0.11.0", "v0.12.0")
	other := filepath.Join(t.TempDir(), "qrtx")
	selfExecutable = func() (string, error) { return other, nil }
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("other directory", err)

	newSelfEnv(t, "v0.11.0", "v0.12.0")
	selfExecutable = func() (string, error) { return "", errors.New("gone") }
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("no running binary", err)

	e = newSelfEnv(t, "v0.11.0", "v0.12.0")
	t.Setenv("QRTX_STUB_GOBIN", "")
	t.Setenv("QRTX_STUB_GOPATH", "")
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("no install directory", err)

	newSelfEnv(t, "v0.11.0", "v0.12.0")
	// No state directory: with HOME and XDG_CONFIG_HOME empty nothing resolves,
	// so the real config directory is never touched.
	t.Setenv("QRTX_PLUGIN_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if PluginInstallDir() != "" {
		t.Skip("this platform still finds a state directory")
	}
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("no state directory", err)

	e = newSelfEnv(t, "v0.11.0", "v0.12.0")
	if err := os.MkdirAll(e.pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.pluginDir, selfUpdateLock), []byte("1 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	notUpdatable("lock held", err)

	newSelfEnv(t, "v0.11.0", "v0.12.0")
	t.Setenv("QRTX_STUB_MODE", "listfail")
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	oneLine("lookup", err)
	if errors.Is(err, ErrNotUpdatable) {
		t.Fatalf("a failed lookup is a failure: %v", err)
	}

	e = newSelfEnv(t, "v0.11.0", "v0.12.0")
	t.Setenv("QRTX_STUB_MODE", "fail")
	res, err = SelfUpdate(&out, SelfUpdateOpts{})
	oneLine("go install", err)
	if errors.Is(err, ErrNotUpdatable) || !strings.Contains(res.Manual, "go install github.com/millerscout/qrtx/src/qrtx@v0.12.0") {
		t.Fatalf("go install failure: %v %+v", err, res)
	}

	e = newSelfEnv(t, "v0.11.0", "v0.12.0")
	if err := os.Chmod(e.installDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(e.installDir, 0o755)
	if f, err := os.CreateTemp(e.installDir, "probe"); err == nil {
		f.Close()
		return // running as root: the directory stays writable
	}
	_, err = SelfUpdate(&out, SelfUpdateOpts{})
	oneLine("unwritable", err)
	if errors.Is(err, ErrNotUpdatable) {
		t.Fatalf("an unwritable install directory is a failure: %v", err)
	}
}
