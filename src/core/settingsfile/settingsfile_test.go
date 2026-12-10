package settingsfile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func set(key, value string) func(map[string]any) (bool, error) {
	return func(s map[string]any) (bool, error) {
		s[key] = value
		return true, nil
	}
}

func TestSettingsWriteKeepsOtherKeysAndMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"model":"sonnet","hooks":{"x":[]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, err := Update(path, Options{}, set("added", "1")); err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	for _, want := range []string{`"model": "sonnet"`, `"hooks"`, `"added": "1"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("lost %s:\n%s", want, raw)
		}
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v, want 0600", info.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temp or backup files left: %v", entries)
	}
}

func TestSettingsWriteUnchangedWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	orig := `{"b":1,"a":2}`
	_ = os.WriteFile(path, []byte(orig), 0o644)
	changed, err := Update(path, Options{Backup: true}, func(map[string]any) (bool, error) { return false, nil })
	if err != nil || changed {
		t.Fatalf("%v %v", changed, err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != orig {
		t.Fatalf("file rewritten: %s", raw)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Fatalf("backup made without a change: %v", entries)
	}
}

func TestSettingsWriteFollowsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows: needs symlinks")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "settings.json")
	_ = os.MkdirAll(filepath.Dir(target), 0o755)
	_ = os.WriteFile(target, []byte(`{"a":1}`), 0o640)
	link := filepath.Join(dir, "settings.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(link, Options{}, set("b", "2")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced: %v %v", info, err)
	}
	if raw, _ := os.ReadFile(target); !strings.Contains(string(raw), `"b": "2"`) {
		t.Fatalf("target not edited: %s", raw)
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o640 {
		t.Fatalf("target mode %v, want 0640", info.Mode().Perm())
	}
}

func TestSettingsWriteRefusesInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(path, []byte(`{nope`), 0o644)
	called := false
	changed, err := Update(path, Options{}, func(map[string]any) (bool, error) { called = true; return true, nil })
	if err == nil || changed || called {
		t.Fatalf("changed=%v called=%v err=%v", changed, called, err)
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error does not name the file: %v", err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != `{nope` {
		t.Fatalf("invalid file overwritten: %s", raw)
	}
}

func TestSettingsWriteRefusesFileChangedMeanwhile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(path, []byte(`{"a":1}`), 0o644)
	changed, err := Update(path, Options{}, func(s map[string]any) (bool, error) {
		// Another process saves while we edit.
		if err := os.WriteFile(path, []byte(`{"a":1,"orca":true}`), 0o644); err != nil {
			t.Fatal(err)
		}
		s["b"] = 2
		return true, nil
	})
	if !errors.Is(err, ErrChanged) || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "orca") || strings.Contains(string(raw), `"b"`) {
		t.Fatalf("other writer's save lost or ours applied: %s", raw)
	}
}

func TestSettingsWriteMissingFileIsCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".claude", "settings.json")
	if changed, err := Update(path, Options{Backup: true}, set("a", "1")); err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Fatalf("a new file needs no backup: %v", entries)
	}
}

func TestSettingsWriteCapsBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(path, []byte(`{}`), 0o644)
	for i := 0; i < 5; i++ {
		if _, err := Update(path, Options{Backup: true, KeepBackups: 2}, set("n", string(rune('a'+i)))); err != nil {
			t.Fatal(err)
		}
	}
	backups := 0
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if IsBackup(e.Name()) {
			backups++
		}
	}
	if backups != 2 {
		t.Fatalf("kept %d backups, want 2: %v", backups, entries)
	}
}
