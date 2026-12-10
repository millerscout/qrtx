package qrtx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Core self-update: `qrtx self-update` builds the latest release tag with
// `go install` in a staging directory inside the go install directory, checks
// the result and replaces the running binary with it. A background check
// records the latest release in core-state.json so a command can print a
// one-line notice without touching the network. Nothing here runs unless
// src/qrtx main or a self-update command asks for it.

const (
	coreModuleCmd     = PluginModule + "/src/qrtx"
	selfUpdateLock    = "self-update.lock"
	coreStateFile     = "core-state.json"
	autoModeFile      = "auto.json"
	selfStagingPrefix = ".qrtx-update-"
	selfSmokeLimit    = 30 * time.Second
	selfLookupLimit   = 2 * time.Minute

	// NoUpdateCheckEnv, when set, stops the daily check and the notice.
	NoUpdateCheckEnv = "QRTX_NO_UPDATE_CHECK"
)

// The three auto-update modes: notify checks and prints a notice, on also
// installs in the background, off does neither.
const (
	AutoNotify = "notify"
	AutoOn     = "on"
	AutoOff    = "off"
)

// Seams the tests replace.
var (
	selfGOOS   = runtime.GOOS
	renameFile = os.Rename

	// selfExecutable is the running binary, symlinks resolved.
	selfExecutable = func() (string, error) {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(exe)
	}

	// selfBuildSettings reads CGO_ENABLED and -tags from the running binary's
	// build information.
	selfBuildSettings = func() (cgo, tags string) {
		info, ok := debug.ReadBuildInfo()
		if !ok {
			return "", ""
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "CGO_ENABLED":
				cgo = s.Value
			case "-tags":
				tags = s.Value
			}
		}
		return cgo, tags
	}

	// isSharingViolation reports a Windows ERROR_SHARING_VIOLATION (32) or
	// ERROR_LOCK_VIOLATION (33): another program has the file open.
	isSharingViolation = func(err error) bool {
		var en syscall.Errno
		return errors.As(err, &en) && (uintptr(en) == 32 || uintptr(en) == 33)
	}

	// smokeBinary starts the new binary with `help`; it must exit 0.
	smokeBinary = func(path string) error {
		ctx, cancel := context.WithTimeout(context.Background(), selfSmokeLimit)
		defer cancel()
		return exec.CommandContext(ctx, path, "help").Run()
	}

	// runSkillsRefresh runs `skills refresh` with the given binary in the
	// current directory, on the user's terminal so it can ask its questions.
	runSkillsRefresh = func(exe string, w io.Writer) error {
		cmd := exec.Command(exe, "skills", "refresh")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, w, w
		return cmd.Run()
	}

	// countBehind counts the remembered projects, other than the one at except,
	// whose skills are behind version. Tests replace it.
	countBehind = ProjectsBehind

	// runPluginUpdate runs `plugin update --quiet` with the new binary.
	runPluginUpdate = func(exe string, w io.Writer) error {
		ctx, cancel := context.WithTimeout(context.Background(), pluginUpdateStale)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "plugin", "update", "--quiet")
		cmd.Env = append(os.Environ(), "QRTX_PLUGIN_CHILD=1")
		cmd.Stdout, cmd.Stderr = w, w
		return cmd.Run()
	}
)

// SelfUpdateOpts says what a SelfUpdate call does.
type SelfUpdateOpts struct {
	Check bool // only look up the latest release and record it
	Quiet bool // no progress lines; errors are still returned
	Chain bool // after an install, run `plugin update --quiet` with the new binary
}

// coreState is core-state.json: when the last check ran, what it found, and
// whether the running binary sits where go install writes.
type coreState struct {
	LastCheck string `json:"last_check,omitempty"`
	Latest    string `json:"latest,omitempty"`
	Updatable *bool  `json:"updatable,omitempty"`
}

func readCoreState(dir string) coreState {
	var st coreState
	if b, err := os.ReadFile(filepath.Join(dir, coreStateFile)); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func writeCoreState(dir string, st coreState) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(dir, coreStateFile), st)
}

// versionTriple parses vX.Y.Z; false for anything else.
func versionTriple(v string) ([3]int, bool) {
	var t [3]int
	if !IsReleaseVersion(v) {
		return t, false
	}
	for i, p := range strings.Split(v[1:], ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return t, false
		}
		t[i] = n
	}
	return t, true
}

// versionNewer reports whether latest is a higher release than cur. Anything
// that is not a release on either side is false, so it never downgrades.
func versionNewer(cur, latest string) bool {
	a, ok1 := versionTriple(cur)
	b, ok2 := versionTriple(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return b[i] > a[i]
		}
	}
	return false
}

// goInstallDir is the directory go install writes to: GOBIN, else the first
// GOPATH entry's bin. It asks go with the user's own environment.
func goInstallDir(goPath string) (string, error) {
	out, err := exec.Command(goPath, "env", "GOBIN", "GOPATH").Output()
	if err != nil {
		return "", fmt.Errorf("go env: %v", err)
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	if len(lines) < 2 {
		return "", fmt.Errorf("go env printed %q", strings.TrimSpace(string(out)))
	}
	if b := strings.TrimSpace(lines[0]); b != "" {
		return b, nil
	}
	list := filepath.SplitList(strings.TrimSpace(lines[1]))
	if len(list) == 0 || list[0] == "" {
		return "", fmt.Errorf("go env GOPATH is empty")
	}
	return filepath.Join(list[0], "bin"), nil
}

// sameDir compares two directories after resolving symlinks.
func sameDir(a, b string) bool {
	norm := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		return filepath.Clean(p)
	}
	x, y := norm(a), norm(b)
	if selfGOOS == "windows" {
		return strings.EqualFold(x, y)
	}
	return x == y
}

// latestCoreVersion looks up the latest release of qrtx. It asks the module's
// origin first (GOPROXY=direct), because the public proxy caches @latest and
// lags a fresh tag by ten minutes or so; if the origin cannot be reached (no
// git, no route to the host) it falls back to the user's own proxy setting.
// direct reports whether the origin answered, so the install can use the same
// route: a tag the origin shows may not be in the proxy yet.
func latestCoreVersion(goPath string) (v string, direct bool, err error) {
	if v, err := lookupCoreVersion(goPath, "GOPROXY=direct"); err == nil {
		return v, true, nil
	}
	v, err = lookupCoreVersion(goPath)
	return v, false, err
}

// lookupCoreVersion runs go list for the latest release with extraEnv added to
// the child environment.
func lookupCoreVersion(goPath string, extraEnv ...string) (string, error) {
	scratch, err := os.MkdirTemp("", "qrtx-latest-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	ctx, cancel := context.WithTimeout(context.Background(), selfLookupLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, goPath, "list", "-m", "-f", "{{.Version}}", PluginModule+"@latest")
	cmd.Dir = scratch
	cmd.Env = append(childEnv(scratch), extraEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if ctx.Err() != nil {
			msg = "timed out after " + selfLookupLimit.String()
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(string(out)), nil
}

// SelfUpdate looks up the latest qrtx release and, unless opts.Check is set,
// installs it over the running binary when it is newer.
func SelfUpdate(w io.Writer, opts SelfUpdateOpts) error {
	say := func(format string, a ...any) {
		if !opts.Quiet {
			fmt.Fprintf(w, format+"\n", a...)
		}
	}
	latestManual := "go install " + coreModuleCmd + "@latest"
	cur := currentVersion()
	if !IsReleaseVersion(cur) {
		return fmt.Errorf("self-update: this qrtx is a build that is not a release (%s), so there is nothing to compare; install a release with: %s", orUnknown(cur), latestManual)
	}
	goPath, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("self-update: go is not on PATH; install Go, or run: %s", latestManual)
	}
	dir := PluginInstallDir()
	if dir == "" {
		return fmt.Errorf("self-update: no state directory; set QRTX_PLUGIN_DIR")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("self-update: %v", err)
	}
	unlock, err := takePluginLock(filepath.Join(dir, selfUpdateLock), 0, pluginUpdateStale)
	if err != nil {
		return fmt.Errorf("self-update: another update is running")
	}
	defer unlock()

	exe, exeErr := selfExecutable()
	installDir, dirErr := goInstallDir(goPath)
	updatable := exeErr == nil && dirErr == nil && sameDir(filepath.Dir(exe), installDir)
	if !opts.Check && !updatable {
		switch {
		case exeErr != nil:
			return fmt.Errorf("self-update: cannot find the running binary: %v", exeErr)
		case dirErr != nil:
			return fmt.Errorf("self-update: cannot find the go install directory: %v", dirErr)
		}
		return fmt.Errorf("self-update: %s is not in the go install directory %s, so it is not replaced; update by hand: %s", exe, installDir, latestManual)
	}

	latest, direct, err := latestCoreVersion(goPath)
	if err != nil {
		return fmt.Errorf("self-update: could not find the latest release: %v", err)
	}
	if !IsReleaseVersion(latest) {
		return fmt.Errorf("self-update: the latest version %q is not a release", latest)
	}
	_ = writeCoreState(dir, coreState{LastCheck: time.Now().UTC().Format(time.RFC3339), Latest: latest, Updatable: &updatable})
	newer := versionNewer(cur, latest)
	if opts.Check {
		if newer {
			say("qrtx %s is available (you have %s)", latest, cur)
		} else {
			say("qrtx %s is up to date", cur)
		}
		return nil
	}
	// Leftovers of an earlier update go whether or not there is a newer release.
	clearStaleStaging(installDir, selfStagingPrefix)
	_ = os.Remove(exe + ".old")
	refreshSkills := func(bin, version string) {
		// Only a foreground run refreshes: a background one (--auto, --quiet)
		// must not ask questions or write into whatever directory it started in.
		if opts.Quiet || opts.Chain {
			return
		}
		if err := runSkillsRefresh(bin, w); err != nil {
			fmt.Fprintf(w, "self-update: skills refresh failed: %v (run: qrtx skills refresh)\n", err)
		}
		// The other remembered projects are only counted, never refreshed here.
		here, _ := RepoRoot()
		if n := countBehind(here, version); n > 0 {
			noun := "projects have"
			if n == 1 {
				noun = "project has"
			}
			fmt.Fprintf(w, "%d other %s older sdd skills; run: qrtx update --all\n", n, noun)
		}
	}
	if !newer {
		say("qrtx %s is up to date", cur)
		refreshSkills(exe, cur)
		return nil
	}

	manual := "go install " + coreModuleCmd + "@" + latest
	fail := func(format string, a ...any) error {
		return fmt.Errorf("self-update: %s\nrun by hand: %s", fmt.Sprintf(format, a...), manual)
	}
	staging, err := os.MkdirTemp(installDir, selfStagingPrefix)
	if err != nil {
		return fail("cannot write to %s: %v", installDir, err)
	}
	defer os.RemoveAll(staging)
	bin := filepath.Join(staging, "bin")
	work := filepath.Join(staging, "work")
	for _, d := range []string{bin, work} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fail("%v", err)
		}
	}

	cgo, tags := selfBuildSettings()
	args := []string{"install"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, coreModuleCmd+"@"+latest)
	ctx, cancel := context.WithTimeout(context.Background(), pluginBuildLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, goPath, args...)
	cmd.Dir = work
	env := childEnv(bin)
	if cgo != "" {
		env = append(env, "CGO_ENABLED="+cgo)
	}
	if direct {
		env = append(env, "GOPROXY=direct")
	}
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if ctx.Err() != nil {
			msg = "timed out after " + pluginBuildLimit.String()
		}
		if msg == "" {
			msg = err.Error()
		}
		return fail("go install failed: %s", msg)
	}

	built, _ := os.ReadDir(bin)
	var files []string
	for _, e := range built {
		if e.Type().IsRegular() {
			files = append(files, e.Name())
		}
	}
	if len(files) != 1 {
		return fail("go install produced %d files, want 1", len(files))
	}
	src := filepath.Join(bin, files[0])
	if got, err := readBinVersion(src); err != nil || got != latest {
		if err != nil {
			return fail("the new binary has no readable version: %v", err)
		}
		return fail("the new binary reports %s, want %s", got, latest)
	}
	if err := smokeBinary(src); err != nil {
		return fail("the new binary did not start: %v", err)
	}
	_ = os.Chmod(src, 0o755)

	replaceFail := func(err error) error {
		if selfGOOS == "windows" && isSharingViolation(err) {
			return fail("could not replace %s (close any program that is using it); the old one is kept: %v", exe, err)
		}
		return fail("could not replace %s: %v; the old one is kept", exe, err)
	}
	if selfGOOS == "windows" {
		// A running exe cannot be overwritten, but it can be renamed.
		old := exe + ".old"
		_ = os.Remove(old)
		if err := renameFile(exe, old); err != nil {
			return replaceFail(err)
		}
		if err := renameFile(src, exe); err != nil {
			_ = renameFile(old, exe)
			return replaceFail(err)
		}
	} else if err := renameFile(src, exe); err != nil {
		return replaceFail(err)
	}
	say("qrtx updated %s -> %s at %s", cur, latest, exe)
	// The running process still holds the old skills and options, so the new
	// binary does the refresh.
	refreshSkills(exe, latest)

	if opts.Chain {
		if err := runPluginUpdate(exe, w); err != nil {
			fmt.Fprintf(w, "self-update: plugin update with the new qrtx failed: %v\n", err)
		}
	}
	return nil
}

type autoFile struct {
	Mode string `json:"mode"`
}

func validAutoMode(m string) bool { return m == AutoNotify || m == AutoOn || m == AutoOff }

// CoreAutoMode is the auto-update mode: notify unless auto.json says on or off.
func CoreAutoMode() string {
	dir := PluginInstallDir()
	if dir == "" {
		return AutoNotify
	}
	b, err := os.ReadFile(filepath.Join(dir, autoModeFile))
	if err != nil {
		return AutoNotify
	}
	var f autoFile
	if json.Unmarshal(b, &f) != nil || !validAutoMode(f.Mode) {
		return AutoNotify
	}
	return f.Mode
}

// AutoStatus reports the core mode and the plugin auto-update flag, each as it
// is stored.
func AutoStatus() (mode string, plugins bool, err error) {
	plugins, err = PluginAutoStatus()
	return CoreAutoMode(), plugins, err
}

// SetAutoMode sets the mode. on and off also set the plugin flag; notify leaves
// it. Both writes happen under plugins.lock, auto.json first.
func SetAutoMode(mode string) error {
	if !validAutoMode(mode) {
		return fmt.Errorf("qrtx auto: pass notify, on, off or status")
	}
	dir := PluginInstallDir()
	if dir == "" {
		return fmt.Errorf("no plugin directory; set QRTX_PLUGIN_DIR")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	unlock, err := takePluginLock(filepath.Join(dir, pluginLockFile), pluginLockWait, pluginLockStale)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := readPluginManifest(dir)
	if err != nil {
		return err
	}
	if err := writeJSONAtomic(filepath.Join(dir, autoModeFile), autoFile{Mode: mode}); err != nil {
		return err
	}
	if mode == AutoNotify {
		return nil
	}
	m.AutoUpdate = mode == AutoOn
	return writeJSONAtomic(filepath.Join(dir, pluginManifestFile), m)
}

// CoreMaintenance decides, for a qrtx command about to run, what to do about
// a newer qrtx release. It returns the one-line notice to print (from the
// result of an earlier check, never from the network) and whether it started a
// background child. In notify mode the child is `self-update --check --quiet`;
// in on mode it is `self-update --auto --quiet`, which also installs. It starts
// at most one child per PluginAutoInterval and never while self-update.lock is
// held. It does nothing for a build that is not a release, with the mode off,
// or with QRTX_NO_UPDATE_CHECK set. Errors are never returned.
func CoreMaintenance(now time.Time, spawn func(args ...string) error) (notice string, spawned bool) {
	if os.Getenv(NoUpdateCheckEnv) != "" {
		return "", false
	}
	cur := currentVersion()
	dir := PluginInstallDir()
	if dir == "" || !IsReleaseVersion(cur) {
		return "", false
	}
	mode := CoreAutoMode()
	if mode == AutoOff {
		return "", false
	}
	st := readCoreState(dir)
	if mode == AutoNotify && versionNewer(cur, st.Latest) && (st.Updatable == nil || *st.Updatable) {
		notice = fmt.Sprintf("note: qrtx %s is available (you have %s); run: qrtx self-update", st.Latest, cur)
	}
	if t, err := time.Parse(time.RFC3339, st.LastCheck); err == nil && now.Sub(t) < PluginAutoInterval {
		return notice, false
	}
	if lockHeld(filepath.Join(dir, selfUpdateLock), pluginUpdateStale) {
		return notice, false
	}
	st.LastCheck = now.UTC().Format(time.RFC3339)
	if err := writeCoreState(dir, st); err != nil {
		return notice, false
	}
	args := []string{"self-update", "--check", "--quiet"}
	if mode == AutoOn {
		args = []string{"self-update", "--auto", "--quiet"}
	}
	if err := spawn(args...); err != nil {
		return notice, false
	}
	return notice, mode == AutoOn
}
