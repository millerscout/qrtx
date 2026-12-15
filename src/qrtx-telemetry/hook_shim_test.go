package telemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	plainHook = `qrtx telemetry start --hook`
	shimHook  = `"C:\\Users\\me\\.qrtx\\plugins\\qrtx-hook.exe" telemetry start --hook`
)

func startHooks(t *testing.T, path string) []string {
	t.Helper()
	s, err := readSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	hooks, _ := s.all["hooks"].(map[string]any)
	groups, _ := hooks["SessionStart"].([]any)
	for _, g := range groups {
		list, _ := g.(map[string]any)["hooks"].([]any)
		for _, h := range list {
			c, _ := h.(map[string]any)["command"].(string)
			out = append(out, c)
		}
	}
	return out
}

// S13: enable after a plain enable swaps the telemetry hook to the launcher
// form in place, a second enable changes nothing, and disable removes it.
func TestTelemetryEnableShim(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	settings := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(settings, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Enable(store, settings, plainHook, 4318); err != nil {
		t.Fatal(err)
	}
	if got := startHooks(t, settings); len(got) != 1 || got[0] != plainHook {
		t.Fatalf("after first enable: %v", got)
	}
	if _, err := Enable(store, settings, shimHook, 4318); err != nil {
		t.Fatal(err)
	}
	if got := startHooks(t, settings); len(got) != 1 || got[0] != shimHook {
		t.Fatalf("hook not swapped to the launcher in place: %v", got)
	}
	changes, err := Enable(store, settings, shimHook, 4318)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("second enable changed things: %v", changes)
	}
	if _, err := Disable(store, settings, false); err != nil {
		t.Fatal(err)
	}
	if got := startHooks(t, settings); len(got) != 0 {
		t.Fatalf("hook left after disable: %v", got)
	}
}

// S13: disable removes the hook whether settings hold the plain or the
// launcher form, so none is orphaned.
func TestTelemetryDisableEitherForm(t *testing.T) {
	for name, edited := range map[string]string{"launcher over plain": shimHook, "plain over launcher": plainHook} {
		t.Run(name, func(t *testing.T) {
			store := filepath.Join(t.TempDir(), "store")
			settings := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(settings, []byte("{}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			enabled := plainHook
			if edited == plainHook {
				enabled = shimHook
			}
			if _, err := Enable(store, settings, enabled, 4318); err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(settings)
			swapped := strings.Replace(string(raw), jsonString(enabled), jsonString(edited), 1)
			if swapped == string(raw) {
				t.Fatalf("settings do not hold %q:\n%s", enabled, raw)
			}
			if err := os.WriteFile(settings, []byte(swapped), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Disable(store, settings, false); err != nil {
				t.Fatal(err)
			}
			if got := startHooks(t, settings); len(got) != 0 {
				t.Fatalf("hook orphaned after disable: %v", got)
			}
		})
	}
}

// jsonString is s as it is written inside a JSON file.
func jsonString(s string) string {
	b := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
	return `"` + b + `"`
}
