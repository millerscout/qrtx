package telemetry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// exportKey matches settings that decide where telemetry goes.
var exportKey = regexp.MustCompile(`^(OTEL_EXPORTER_.*(ENDPOINT|PROTOCOL|HEADERS)|OTEL_EXPORTER_OTLP_.*|OTEL_(METRICS|LOGS|TRACES)_EXPORTER|BETA_TRACING_ENDPOINT)$`)

// wanted is every settings env key enable writes.
func wanted(dir string, port int) map[string]string {
	base := "http://" + address(port)
	return map[string]string{
		"CLAUDE_CODE_ENABLE_TELEMETRY":        "1",
		"OTEL_METRICS_EXPORTER":               "otlp",
		"OTEL_LOGS_EXPORTER":                  "otlp",
		"OTEL_EXPORTER_OTLP_PROTOCOL":         "http/json",
		"OTEL_EXPORTER_OTLP_ENDPOINT":         base,
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": base + "/v1/metrics",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":    base + "/v1/logs",
		EnvDir:                                dir,
	}
}

type settings struct {
	path string
	mode os.FileMode
	all  map[string]any
}

// resolve follows symlinks in path, also while the file or its directory does
// not exist yet, so a settings file keeps one name in the state before and
// after it is created. Writing then goes through a linked file instead of
// replacing the link.
func resolve(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolve(parent), filepath.Base(path))
}

// readSettings loads a Claude Code settings file; a missing one is empty.
func readSettings(path string) (*settings, error) {
	path = resolve(path)
	s := &settings{path: path, mode: 0o600, all: map[string]any{}}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	s.mode = info.Mode().Perm()
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return s, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&s.all); err != nil || d.More() || s.all == nil {
		return nil, fmt.Errorf("%s is not a JSON object; nothing changed", path)
	}
	for _, key := range []string{"env", "hooks"} {
		if v, ok := s.all[key]; ok {
			if _, isMap := v.(map[string]any); !isMap {
				return nil, fmt.Errorf("%s: %q is not an object; nothing changed", path, key)
			}
		}
	}
	return s, nil
}

func (s *settings) env() map[string]any {
	m, _ := s.all["env"].(map[string]any)
	return m
}

func (s *settings) save() error {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(s.all); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	return writeFile(s.path, buf.Bytes(), s.mode)
}

// hookArgs ends every telemetry SessionStart hook command.
const hookArgs = " telemetry start --hook"

// qrtxProgram reports whether prog, as written in a hook command, runs qrtx:
// plain, by path (either separator, quoted or not) or through the Windows hook
// launcher.
func qrtxProgram(prog string) bool {
	prog = strings.Trim(prog, `"`)
	if i := strings.LastIndexAny(prog, `/\`); i >= 0 {
		prog = prog[i+1:]
	}
	return prog == "qrtx" || prog == "qrtx.exe" || prog == "qrtx-hook.exe"
}

// sameHook reports whether the settings command cmd is the telemetry hook
// want, in the same form or in another form of the program: the hook written
// before the launcher existed, and the one written after, are one hook.
func sameHook(cmd, want string) bool {
	if cmd == want {
		return true
	}
	a, okA := strings.CutSuffix(cmd, hookArgs)
	b, okB := strings.CutSuffix(want, hookArgs)
	return okA && okB && qrtxProgram(a) && qrtxProgram(b)
}

// hasHook reports whether the SessionStart hook command is in the settings, in
// any form of the qrtx program.
func (s *settings) hasHook(command string) bool {
	hooks, _ := s.all["hooks"].(map[string]any)
	groups, _ := hooks["SessionStart"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		list, _ := gm["hooks"].([]any)
		for _, h := range list {
			if hm, _ := h.(map[string]any); sameHook(fmt.Sprint(hm["command"]), command) {
				return true
			}
		}
	}
	return false
}

// addHook adds the SessionStart hook command. A hook that is already there in
// another form of the program is rewritten in place, so enable after a launcher
// install leaves one hook; it reports whether anything changed.
func (s *settings) addHook(command string) bool {
	hooks, _ := s.all["hooks"].(map[string]any)
	if s.hasHook(command) {
		changed := false
		groups, _ := hooks["SessionStart"].([]any)
		for _, g := range groups {
			gm, _ := g.(map[string]any)
			list, _ := gm["hooks"].([]any)
			for _, h := range list {
				if hm, _ := h.(map[string]any); hm["command"] != command && sameHook(fmt.Sprint(hm["command"]), command) {
					hm["command"] = command
					changed = true
				}
			}
		}
		return changed
	}
	if hooks == nil {
		hooks = map[string]any{}
		s.all["hooks"] = hooks
	}
	groups, _ := hooks["SessionStart"].([]any)
	hooks["SessionStart"] = append(groups, map[string]any{
		"hooks": []any{map[string]any{"type": "command", "command": command}},
	})
	return true
}

// removeHook drops command, and any group, event or hooks object left empty.
func (s *settings) removeHook(command string) bool {
	if !s.hasHook(command) {
		return false
	}
	hooks := s.all["hooks"].(map[string]any)
	var groups []any
	for _, g := range hooks["SessionStart"].([]any) {
		gm, _ := g.(map[string]any)
		list, _ := gm["hooks"].([]any)
		var keep []any
		for _, h := range list {
			if hm, _ := h.(map[string]any); !sameHook(fmt.Sprint(hm["command"]), command) {
				keep = append(keep, h)
			}
		}
		if len(keep) == len(list) {
			groups = append(groups, g)
		} else if len(keep) > 0 {
			gm["hooks"] = keep
			groups = append(groups, gm)
		}
	}
	if len(groups) > 0 {
		hooks["SessionStart"] = groups
	} else {
		delete(hooks, "SessionStart")
	}
	if len(hooks) == 0 {
		delete(s.all, "hooks")
	}
	return true
}

// conflicts names the keys in env that would send telemetry elsewhere or that
// hold another value than enable writes. Values are never included.
func conflicts(env map[string]string, want map[string]string, ignoreDir bool) []string {
	var out []string
	for k, v := range env {
		if ignoreDir && k == EnvDir {
			continue
		}
		if w, ok := want[k]; ok {
			if v != w {
				out = append(out, k)
			}
		} else if exportKey.MatchString(k) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func stringEnv(m map[string]any) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = fmt.Sprint(v)
	}
	return out
}

func processEnv() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

// Change is one thing enable or disable did.
type Change struct {
	Action string
	What   string
}

// Enable points Claude Code's export in settingsPath at the receiver for dir.
// port 0 keeps the stored port, else DefaultPort. Every check runs before
// anything is written.
func Enable(dir, settingsPath, hook string, port int) ([]Change, error) {
	st, err := LoadState(dir)
	if err != nil {
		return nil, err
	}
	s, err := readSettings(settingsPath)
	if err != nil {
		return nil, err
	}
	old, had := st.Installs[s.path]
	if port == 0 {
		port = st.Port
	}
	if port == 0 {
		port = DefaultPort
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("port %d is out of range", port)
	}
	if len(st.Installs) > 0 && port != st.Port {
		return nil, fmt.Errorf("telemetry already uses port %d; disable it first to change the port", st.Port)
	}
	want := wanted(dir, port)
	// The shell's store variable already decided dir, so it cannot conflict.
	for _, layer := range []struct {
		name string
		keys []string
	}{
		{s.path, conflicts(stringEnv(s.env()), want, false)},
		{"this environment", conflicts(processEnv(), want, true)},
	} {
		if len(layer.keys) > 0 {
			return nil, fmt.Errorf("%s already sets %s differently; nothing changed", layer.name, strings.Join(layer.keys, ", "))
		}
	}
	if probe(dir, port) == Foreign {
		return nil, fmt.Errorf("port %d is held by another program; pass --port or stop it; nothing changed", port)
	}

	env := s.env()
	if env == nil {
		env = map[string]any{}
	}
	added := map[string]string{}
	if had {
		for k, v := range old.Added {
			added[k] = v
		}
	}
	var changes []Change
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := env[k]; !ok {
			env[k], added[k] = want[k], want[k]
			changes = append(changes, Change{"added", "env " + k + "=" + want[k]})
		}
	}
	s.all["env"] = env
	if s.addHook(hook) {
		changes = append(changes, Change{"added", "SessionStart hook: " + hook})
	}
	if len(changes) == 0 && had {
		return nil, nil
	}
	if st.Token == "" {
		if st.Token, err = newToken(); err != nil {
			return nil, err
		}
	}
	st.Port = port
	st.Installs[s.path] = Install{Added: added, Hook: hook}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// State first: if writing the settings fails, disable still knows what to undo.
	if err := saveState(dir, st); err != nil {
		return nil, err
	}
	if err := s.save(); err != nil {
		return nil, err
	}
	return changes, nil
}

// Disable removes what Enable added to settingsPath, keeping keys edited
// since, and with purgeData deletes the stored data.
func Disable(dir, settingsPath string, purgeData bool) ([]Change, error) {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotEnabled
	}
	st, err := LoadState(dir)
	if err != nil {
		return nil, err
	}
	s, err := readSettings(settingsPath)
	if err != nil {
		return nil, err
	}
	in, installed := st.Installs[s.path]
	others := len(st.Installs)
	if installed {
		others--
	}
	if purgeData && others > 0 {
		return nil, fmt.Errorf("--purge refused: %d other settings file(s) still use this store; disable them first", others)
	}
	if !installed && !purgeData {
		return nil, fmt.Errorf("%w for %s", ErrNotEnabled, s.path)
	}
	var changes []Change
	if installed {
		env := s.env()
		keys := make([]string, 0, len(in.Added))
		for k := range in.Added {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		dirty := false
		for _, k := range keys {
			switch v, ok := env[k]; {
			case !ok:
			case fmt.Sprint(v) == in.Added[k]:
				delete(env, k)
				dirty = true
				changes = append(changes, Change{"removed", "env " + k})
			default:
				changes = append(changes, Change{"kept", "env " + k + " (edited since enable)"})
			}
		}
		if env != nil && len(env) == 0 {
			delete(s.all, "env")
		}
		if s.removeHook(in.Hook) {
			dirty = true
			changes = append(changes, Change{"removed", "SessionStart hook"})
		}
		if dirty {
			if err := s.save(); err != nil {
				return nil, err
			}
		}
		// Stop while the token is still on disk.
		if others == 0 {
			stopped, err := Stop(dir)
			if err != nil {
				return changes, err
			}
			if stopped {
				changes = append(changes, Change{"stopped", "receiver"})
			}
		}
		delete(st.Installs, s.path)
		if err := saveState(dir, st); err != nil {
			return changes, err
		}
	}
	if purgeData {
		if err := purge(dir); err != nil {
			return changes, err
		}
		changes = append(changes, Change{"deleted", "stored data in " + dir})
	}
	return changes, nil
}

// StatusReport is what status shows.
type StatusReport struct {
	Enabled    bool              `json:"enabled"`
	Store      string            `json:"store"`
	Settings   string            `json:"settings"`
	Keys       map[string]string `json:"keys,omitempty"` // present, changed or missing
	Hook       bool              `json:"hook"`
	Receiver   string            `json:"receiver"`
	Port       int               `json:"port,omitempty"`
	StartError string            `json:"start_error,omitempty"`
	LastData   map[string]string `json:"last_data,omitempty"`
	Bytes      int64             `json:"bytes"`
	Conflicts  []string          `json:"conflicts,omitempty"`
	NotChecked []string          `json:"not_checked"`
}

// Status inspects the store and settingsPath without creating anything.
func Status(dir, settingsPath string) (StatusReport, error) {
	r := StatusReport{Store: dir, Settings: settingsPath, Receiver: Stopped, NotChecked: []string{
		"managed settings", "project and local settings", "--settings files", "other sessions' environments",
	}}
	st, err := LoadState(dir)
	if err != nil {
		return r, err
	}
	s, err := readSettings(settingsPath)
	if err != nil {
		return r, err
	}
	in, installed := st.Installs[s.path]
	r.Enabled, r.Port = installed, st.Port
	port := st.Port
	if port == 0 {
		port = DefaultPort
	}
	want := wanted(dir, port)
	env := stringEnv(s.env())
	if installed {
		r.Keys = map[string]string{}
		for k, w := range want {
			switch v, ok := env[k]; {
			case !ok:
				r.Keys[k] = "missing"
			case v != w:
				r.Keys[k] = "changed"
			default:
				r.Keys[k] = "present"
			}
		}
		r.Hook = s.hasHook(in.Hook)
		r.Receiver = probe(dir, st.Port)
		if raw, err := os.ReadFile(startErrorPath(dir)); err == nil && r.Receiver != Running {
			r.StartError = strings.TrimSpace(string(raw))
		}
	}
	for _, k := range conflicts(env, want, false) {
		r.Conflicts = append(r.Conflicts, "settings: "+k)
	}
	for _, k := range conflicts(processEnv(), want, true) {
		r.Conflicts = append(r.Conflicts, "environment: "+k)
	}
	for _, source := range ownedPrefixes {
		files := sourceFiles(dir, source)
		var last time.Time
		for _, f := range files {
			if info, err := os.Stat(f); err == nil {
				r.Bytes += info.Size()
				if info.ModTime().After(last) {
					last = info.ModTime()
				}
			}
		}
		if !last.IsZero() {
			if r.LastData == nil {
				r.LastData = map[string]string{}
			}
			r.LastData[source] = last.UTC().Format(time.RFC3339)
		}
	}
	return r, nil
}

// PortArg parses a --port value.
func PortArg(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("--port needs a number from 1 to 65535")
	}
	return n, nil
}
