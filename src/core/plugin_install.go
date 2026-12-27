package qrtx

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

// Plugin install: `qrtx plugin install <name>` builds a first-party plugin with
// `go install` at qrtx's own version into a staging directory, moves the binary
// into the plugin directory (which pluginPath searches) and records it in
// plugins.json. Nothing here runs unless a plugin command asks for it.

// PluginModule is the module the first-party plugins are installed from.
const PluginModule = "github.com/millerscout/qrtx"

// PluginCatalog lists the first-party plugins `qrtx plugin install` can
// install, named without the qrtx- prefix. A test keeps it equal to the plugin
// directories under src/ that start with qrtx-tracker- or qrtx-wiki-.
var PluginCatalog = []string{
	"tracker-github", "tracker-jira", "tracker-kaneo", "tracker-planka",
	"wiki-gcs", "wiki-github", "wiki-http", "wiki-s3",
}

const (
	pluginManifestFile = "plugins.json"
	pluginAutoFile     = "auto-state.json"
	pluginLockFile     = "plugins.lock"
	pluginUpdateLock   = "update.lock"

	pluginLockWait     = 30 * time.Second
	pluginLockStale    = time.Minute
	pluginUpdateStale  = 30 * time.Minute
	pluginStagingStale = 30 * time.Minute
	// PluginAutoInterval is how long an auto-update attempt holds off the next.
	PluginAutoInterval = 24 * time.Hour
)

// pluginBuildLimit bounds one go install; tests shorten it.
var pluginBuildLimit = 15 * time.Minute

var releaseVersionRE = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// IsReleaseVersion reports whether v is a release tag vX.Y.Z. A development
// build, a pseudo-version or a +dirty version is not one, and go install cannot
// fetch it.
func IsReleaseVersion(v string) bool { return releaseVersionRE.MatchString(v) }

// CurrentVersion is qrtx's own module version.
func CurrentVersion() string { return currentVersion() }

// currentVersion is qrtx's own module version; tests replace it.
var currentVersion = func() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return ""
}

// readBinVersion reads the main module version out of a built Go binary; tests
// replace it.
var readBinVersion = func(path string) (string, error) {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "", err
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v, nil
	}
	return "", fmt.Errorf("no version in %s", path)
}

// PluginInstallDir is where `qrtx plugin install` puts plugins: $QRTX_PLUGIN_DIR,
// else qrtx/plugins under the user config directory ($XDG_CONFIG_HOME,
// ~/.config, or %AppData% on Windows). Empty when no directory can be found.
func PluginInstallDir() string {
	if p := strings.TrimSpace(os.Getenv("QRTX_PLUGIN_DIR")); p != "" {
		return p
	}
	dir := qrtxConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "plugins")
}

// qrtxConfigDir is qrtx/ under the user config directory ($XDG_CONFIG_HOME,
// ~/.config, or %AppData% on Windows). Empty when none can be found.
func qrtxConfigDir() string {
	var dir string
	switch x := os.Getenv("XDG_CONFIG_HOME"); {
	case runtime.GOOS == "windows":
		d, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		dir = d
	case x != "":
		dir = x
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "qrtx")
}

// catalogName maps wiki-s3, qrtx-wiki-s3 or WIKI-S3 to the catalog name.
func catalogName(name string) (string, bool) {
	n := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "qrtx-")
	for _, c := range PluginCatalog {
		if c == n {
			return c, true
		}
	}
	return "", false
}

func pluginFile(short string) string {
	f := "qrtx-" + short
	if runtime.GOOS == "windows" {
		f += ".exe"
	}
	return f
}

// installHint says how to get the plugin binary bin (qrtx-<kind>-<name>): the
// qrtx command for a first-party plugin, the go install line for any other.
func installHint(bin string) string {
	if short, ok := catalogName(bin); ok {
		return "qrtx plugin install " + short
	}
	return "go install " + pluginPackage(strings.TrimPrefix(bin, "qrtx-"), false) + "@latest"
}

func manualInstall(short, version string) string {
	return "go install " + pluginPackage(short, false) + "@" + version
}

// pluginPackage is the package path of a first-party plugin's main package:
// src/qrtx-<short> now, cmd/qrtx-<short> in a tag from before the source moved
// under src/ (old).
func pluginPackage(short string, old bool) string {
	if old {
		return PluginModule + "/cmd/qrtx-" + short
	}
	return PluginModule + "/src/qrtx-" + short
}

// pluginRecord is what plugins.json remembers about one installed plugin.
type pluginRecord struct {
	Version     string `json:"version"`
	Pinned      bool   `json:"pinned,omitempty"`
	InstalledAt string `json:"installed_at"`
}

type pluginManifest struct {
	AutoUpdate bool                    `json:"auto_update,omitempty"`
	Plugins    map[string]pluginRecord `json:"plugins"`
}

func readPluginManifest(dir string) (pluginManifest, error) {
	m := pluginManifest{Plugins: map[string]pluginRecord{}}
	b, err := os.ReadFile(filepath.Join(dir, pluginManifestFile))
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("%s: %w", filepath.Join(dir, pluginManifestFile), err)
	}
	if m.Plugins == nil {
		m.Plugins = map[string]pluginRecord{}
	}
	return m, nil
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// pluginLockGuardWait bounds how long a release or refresh waits for the guard.
const pluginLockGuardWait = time.Second

// pluginLockBeforeRemove, when set by a test, runs between the check that says a
// lock file may be removed and the removal.
var pluginLockBeforeRemove func()

// underPluginLockGuard runs fn holding the guard of the lock file path. ran is
// false when another holder has the guard. Every removal or refresh of a lock
// file goes through here, so the file fn looks at is the file it changes: a new
// lock can only be created after that file is gone. The guard file stays on disk,
// since deleting it would let two runs lock different files of one name.
func underPluginLockGuard(path string, fn func()) (ran bool, err error) {
	unlock, ok, err := tryLockGuard(path + ".guard")
	if err != nil || !ok {
		return false, err
	}
	defer unlock()
	fn()
	return true, nil
}

// removePluginLockIf removes the lock file path if match still holds under the guard.
func removePluginLockIf(path string, match func() bool) (removed bool, err error) {
	if pluginLockBeforeRemove != nil {
		pluginLockBeforeRemove()
	}
	_, err = underPluginLockGuard(path, func() {
		removed = match() && os.Remove(path) == nil
	})
	return removed, err
}

// refreshPluginLock touches the lock file path while it still names this process,
// so a long run is not taken over.
func refreshPluginLock(path string) {
	deadline := time.Now().Add(pluginLockGuardWait)
	for {
		ran, err := underPluginLockGuard(path, func() {
			b, err := os.ReadFile(path)
			if err == nil && strings.HasPrefix(string(b), fmt.Sprintf("%d ", os.Getpid())) {
				now := time.Now()
				_ = os.Chtimes(path, now, now)
			}
		})
		if ran || err != nil || time.Now().After(deadline) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// takePluginLock takes the lock file path, waiting up to wait for another holder. A
// lock older than stale is taken over. It returns the release function.
func takePluginLock(path string, wait, stale time.Duration) (func(), error) {
	deadline := time.Now().Add(wait)
	isStale := func() bool {
		st, err := os.Stat(path)
		return err == nil && time.Since(st.ModTime()) > stale
	}
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			token := fmt.Sprintf("%d %d\n", os.Getpid(), time.Now().UnixNano())
			f.WriteString(token)
			f.Close()
			// Release only a lock still ours: a stale one may have been taken over.
			owns := func() bool {
				b, err := os.ReadFile(path)
				return err == nil && string(b) == token
			}
			return func() {
				until := time.Now().Add(pluginLockGuardWait)
				for owns() {
					removed, err := removePluginLockIf(path, owns)
					if removed || err != nil || time.Now().After(until) {
						return
					}
					time.Sleep(5 * time.Millisecond)
				}
			}, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if isStale() {
			removed, err := removePluginLockIf(path, isStale)
			if err != nil {
				return nil, err
			}
			if removed {
				continue
			}
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("%s is held by another qrtx run", filepath.Base(path))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// lockHeld reports whether a fresh lock file exists.
func lockHeld(path string, stale time.Duration) bool {
	st, err := os.Stat(path)
	return err == nil && time.Since(st.ModTime()) <= stale
}

// clearStaleStaging removes staging directories in dir whose name starts with
// prefix that a killed run left behind.
func clearStaleStaging(dir, prefix string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > pluginStagingStale {
				os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
}

// childEnvAllow names what a go list or go install child may inherit (D17):
// paths, Go and module-proxy settings, proxies and certificates. Anything else,
// such as another service's key, stays out of build tooling.
var childEnvAllow = map[string]bool{
	"PATH": true, "HOME": true, "USERPROFILE": true, "TMPDIR": true, "TEMP": true, "TMP": true, "SYSTEMROOT": true,
	"GOPATH": true, "GOMODCACHE": true, "GOCACHE": true, "GOPROXY": true, "GOSUMDB": true, "GONOSUMDB": true,
	"GOPRIVATE": true, "GONOPROXY": true, "GOINSECURE": true, "GOENV": true, "GOROOT": true,
	"XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true, "APPDATA": true, "LOCALAPPDATA": true,
	"CGO_ENABLED": true, "HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true,
	"SSL_CERT_FILE": true, "SSL_CERT_DIR": true, "LANG": true,
}

// childEnv is the environment of the go install child: the allowlisted part of
// the user's, then the variables that fix what and where it builds.
func childEnv(gobin string) []string {
	var env []string
	for _, kv := range os.Environ() {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			continue
		}
		name := strings.ToUpper(kv[:i])
		if childEnvAllow[name] || strings.HasPrefix(name, "LC_") || strings.HasPrefix(name, "QRTX_") {
			env = append(env, kv)
		}
	}
	return append(env, "GOBIN="+gobin, "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=auto")
}

func catalogList() string { return strings.Join(PluginCatalog, ", ") }

// InstallPlugin builds the first-party plugin name at version (qrtx's own
// release version when empty; a given version pins the plugin) and installs it.
func InstallPlugin(name, version string, w io.Writer) error {
	short, ok := catalogName(name)
	if !ok {
		return fmt.Errorf("plugin install: %q is not a first-party plugin; choose one of %s", name, catalogList())
	}
	pinned := strings.TrimSpace(version) != ""
	version = strings.TrimSpace(version)
	if !pinned {
		cur := currentVersion()
		if !IsReleaseVersion(cur) {
			return fmt.Errorf("plugin install: this qrtx is a build that is not a release (%s), so it has no plugin version to match; pass --version (for example --version latest)", orUnknown(cur))
		}
		version = cur
	}
	manual := manualInstall(short, version)
	// Every failure after this point ends with the manual line.
	fail := func(format string, a ...any) error {
		return fmt.Errorf("plugin install %s: %s\nrun by hand: %s", short, fmt.Sprintf(format, a...), manual)
	}
	goPath, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("plugin install: go is not on PATH; install Go, or run: %s", manual)
	}
	dir := PluginInstallDir()
	if dir == "" {
		return fail("no plugin directory; set QRTX_PLUGIN_DIR")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail("%v", err)
	}
	// A manifest that cannot be read fails now, before a build that could take minutes.
	if _, err := readPluginManifest(dir); err != nil {
		return fail("%v (fix or delete it)", err)
	}
	clearStaleStaging(dir, "staging-")
	warnOtherCopies(short, dir, w)

	staging, err := os.MkdirTemp(dir, "staging-")
	if err != nil {
		return fail("%v", err)
	}
	defer os.RemoveAll(staging)
	bin := filepath.Join(staging, "bin")
	work := filepath.Join(staging, "work")
	for _, d := range []string{bin, work} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fail("%v", err)
		}
	}
	// Try the current package path; a tag from before the source moved under
	// src/ lacks it, and only that answer makes a second try with the old path.
	var failures []string
	for i, old := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), pluginBuildLimit)
		cmd := exec.CommandContext(ctx, goPath, "install", pluginPackage(short, old)+"@"+version)
		cmd.Dir = work
		cmd.Env = childEnv(bin)
		out, err := cmd.CombinedOutput()
		timedOut := ctx.Err() != nil
		cancel()
		if err == nil {
			failures = nil
			break
		}
		msg := strings.TrimSpace(string(out))
		if timedOut {
			msg = "timed out after " + pluginBuildLimit.String()
		}
		if msg == "" {
			msg = err.Error()
		}
		failures = append(failures, fmt.Sprintf("go install %s@%s: %s", pluginPackage(short, old), version, msg))
		if i == 0 && !timedOut && strings.Contains(string(out), "does not contain package") {
			continue
		}
		break
	}
	if len(failures) > 0 {
		return fail("go install failed: %s", strings.Join(failures, "\n"))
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
	got := version
	if v, err := readBinVersion(src); err == nil {
		got = v
	}
	dest := filepath.Join(dir, pluginFile(short))

	unlock, err := takePluginLock(filepath.Join(dir, pluginLockFile), pluginLockWait, pluginLockStale)
	if err != nil {
		return fail("%v", err)
	}
	defer unlock()
	m, err := readPluginManifest(dir)
	if err != nil {
		return fail("%v (fix or delete it)", err)
	}
	// Keep the old binary aside until the manifest is written, so a failure
	// puts everything back as it was.
	backup := filepath.Join(staging, "previous")
	_, statErr := os.Stat(dest)
	existed := statErr == nil
	hadOld := existed && os.Rename(dest, backup) == nil
	restore := func() {
		switch {
		case hadOld:
			_ = os.Rename(backup, dest)
		case !existed:
			_ = os.Remove(dest)
		}
	}
	if err := os.Rename(src, dest); err != nil {
		restore()
		return fail("could not replace %s (close any program that is using it); the old one is kept: %v", dest, err)
	}
	m.Plugins[short] = pluginRecord{Version: got, Pinned: pinned, InstalledAt: time.Now().UTC().Format(time.RFC3339)}
	if err := writeJSONAtomic(filepath.Join(dir, pluginManifestFile), m); err != nil {
		if hadOld {
			_ = os.Remove(dest)
		}
		restore()
		return fail("could not record the install, so the old state is back: %v", err)
	}
	pin := ""
	if pinned {
		pin = " (pinned)"
	}
	fmt.Fprintf(w, "installed %s %s%s at %s\n", pluginFile(short), got, pin, dest)
	return nil
}

func orUnknown(v string) string {
	if v == "" {
		return "unknown version"
	}
	return v
}

// warnOtherCopies says which copy of the plugin the lookup uses when one
// already exists next to qrtx or on PATH.
func warnOtherCopies(short, dir string, w io.Writer) {
	file := pluginFile(short)
	for _, d := range pluginDirs() {
		if p, err := exec.LookPath(filepath.Join(d, file)); err == nil {
			fmt.Fprintf(w, "warning: %s already exists; the copy next to qrtx is used before the plugin directory\n", p)
		}
	}
	if p, err := exec.LookPath(file); err == nil && filepath.Dir(p) != filepath.Clean(dir) {
		fmt.Fprintf(w, "warning: %s is on PATH; the plugin directory copy is found first\n", p)
	}
}

// PluginInfo is one row of `qrtx plugin list`.
type PluginInfo struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
	Path      string `json:"path,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
	Outdated  bool   `json:"outdated,omitempty"`
	// OnPath is a copy outside the plugin directory when none is installed.
	OnPath string `json:"on_path,omitempty"`
}

// ListPlugins reports every catalog plugin.
func ListPlugins() ([]PluginInfo, error) {
	dir := PluginInstallDir()
	m := pluginManifest{Plugins: map[string]pluginRecord{}}
	if dir != "" {
		var err error
		if m, err = readPluginManifest(dir); err != nil {
			return nil, err
		}
	}
	cur := currentVersion()
	var rows []PluginInfo
	for _, short := range PluginCatalog {
		row := PluginInfo{Name: short}
		path := filepath.Join(dir, pluginFile(short))
		if dir != "" {
			if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
				row.Installed, row.Path = true, path
			}
		}
		if row.Installed {
			rec, known := m.Plugins[short]
			row.Version = "unknown"
			if known {
				row.Version, row.Pinned = rec.Version, rec.Pinned
				row.Outdated = IsReleaseVersion(cur) && !rec.Pinned && rec.Version != cur
			}
		} else if p, err := pluginPath("qrtx-" + short); err == nil {
			row.OnPath = p
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// UpdatePlugins reinstalls outdated, unpinned installed plugins at qrtx's
// version: the one named, or every one.
func UpdatePlugins(name string, w io.Writer) error {
	cur := currentVersion()
	if !IsReleaseVersion(cur) {
		return fmt.Errorf("plugin update: this qrtx is a build that is not a release (%s), so it has no plugin version to match; use plugin install --version", orUnknown(cur))
	}
	rows, err := ListPlugins()
	if err != nil {
		return err
	}
	var short string
	if strings.TrimSpace(name) != "" {
		var ok bool
		if short, ok = catalogName(name); !ok {
			return fmt.Errorf("plugin update: %q is not a first-party plugin; choose one of %s", name, catalogList())
		}
	}
	dir := PluginInstallDir()
	if dir == "" {
		return fmt.Errorf("plugin update: no plugin directory; set QRTX_PLUGIN_DIR")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("plugin update: %w", err)
	}
	unlock, err := takePluginLock(filepath.Join(dir, pluginUpdateLock), 0, pluginUpdateStale)
	if err != nil {
		return fmt.Errorf("plugin update: another update is running (%w)", err)
	}
	defer unlock()
	lockPath := filepath.Join(dir, pluginUpdateLock)
	var failed []string
	var causes []string
	did := false
	records, err := readPluginManifest(dir)
	if err != nil {
		return fmt.Errorf("plugin update: %w", err)
	}
	for _, r := range rows {
		if short != "" && r.Name != short {
			continue
		}
		switch {
		case !r.Installed:
			if short != "" {
				return fmt.Errorf("plugin update: %s is not installed; run: qrtx plugin install %s", r.Name, r.Name)
			}
			// Recorded, binary gone: say so. It may have been deleted on purpose, so no reinstall.
			if rec, ok := records.Plugins[r.Name]; ok {
				fmt.Fprintf(w, "%s: recorded at %s but %s is gone; run: qrtx plugin install %s\n", r.Name, rec.Version, filepath.Join(dir, pluginFile(r.Name)), r.Name)
			}
		case r.Pinned:
			fmt.Fprintf(w, "%s is pinned at %s; left alone (qrtx plugin install %s unpins it)\n", r.Name, r.Version, r.Name)
		case !r.Outdated:
			if short != "" {
				fmt.Fprintf(w, "%s is current (%s)\n", r.Name, r.Version)
			}
		default:
			did = true
			// A long update keeps its lock fresh between builds.
			refreshPluginLock(lockPath)
			if err := InstallPlugin(r.Name, "", w); err != nil {
				failed = append(failed, r.Name)
				causes = append(causes, err.Error())
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("plugin update: failed for %s:\n%s", strings.Join(failed, ", "), strings.Join(causes, "\n"))
	}
	if !did && short == "" {
		fmt.Fprintln(w, "all installed plugins are current")
	}
	return nil
}

// PluginAutoUpdate reports the auto-update flag.
func PluginAutoUpdate() bool {
	on, err := PluginAutoStatus()
	return err == nil && on
}

// PluginAutoStatus is PluginAutoUpdate, with the error of an unreadable
// plugins.json instead of a quiet off.
func PluginAutoStatus() (bool, error) {
	dir := PluginInstallDir()
	if dir == "" {
		return false, nil
	}
	m, err := readPluginManifest(dir)
	if err != nil {
		return false, fmt.Errorf("%w (fix or delete it)", err)
	}
	return m.AutoUpdate, nil
}

// SetPluginAutoUpdate turns the auto-update flag on or off.
func SetPluginAutoUpdate(on bool) error {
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
	m.AutoUpdate = on
	return writeJSONAtomic(filepath.Join(dir, pluginManifestFile), m)
}

type pluginAutoState struct {
	LastAttempt string `json:"last_attempt"`
}

// AutoUpdatePlugins decides, for a qrtx command about to run, what to do about
// outdated installed plugins. It does nothing when qrtx is not a release build
// or no unpinned installed plugin is outdated. With auto-update off it returns
// a one-line notice. With it on, it records the attempt and calls spawn (which
// must not wait for the update), at most once per PluginAutoInterval and never
// while an update holds update.lock. Errors are never returned: it must not
// fail the command.
func AutoUpdatePlugins(now time.Time, spawn func() error) (notice string) {
	cur := currentVersion()
	dir := PluginInstallDir()
	if dir == "" || !IsReleaseVersion(cur) {
		return ""
	}
	m, err := readPluginManifest(dir)
	if err != nil {
		return ""
	}
	var stale []string
	for short, rec := range m.Plugins {
		if rec.Pinned || rec.Version == cur {
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, pluginFile(short))); err == nil && st.Mode().IsRegular() {
			stale = append(stale, short)
		}
	}
	if len(stale) == 0 {
		return ""
	}
	sort.Strings(stale)
	if !m.AutoUpdate {
		return fmt.Sprintf("note: plugin %s is older than qrtx %s; run: qrtx plugin update", strings.Join(stale, ", "), cur)
	}
	statePath := filepath.Join(dir, pluginAutoFile)
	if b, err := os.ReadFile(statePath); err == nil {
		var st pluginAutoState
		if json.Unmarshal(b, &st) == nil {
			if t, err := time.Parse(time.RFC3339, st.LastAttempt); err == nil && now.Sub(t) < PluginAutoInterval {
				return ""
			}
		}
	}
	if lockHeld(filepath.Join(dir, pluginUpdateLock), pluginUpdateStale) {
		return ""
	}
	if err := writeJSONAtomic(statePath, pluginAutoState{LastAttempt: now.UTC().Format(time.RFC3339)}); err != nil {
		return ""
	}
	_ = spawn()
	return ""
}
