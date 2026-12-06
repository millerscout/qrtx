package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type spawnRec struct{ calls [][]string }

func (s *spawnRec) spawn(args ...string) error {
	s.calls = append(s.calls, args)
	return nil
}

func writeState(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, coreStateFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// S9: the notice comes from the recorded check only.
func TestSelfUpdateAutoNotice(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	recent := time.Now().UTC().Format(time.RFC3339)
	for _, tc := range []struct {
		name, state string
		want        bool
	}{
		{"newer", `{"last_check":"` + recent + `","latest":"v0.12.0"}`, true},
		{"same", `{"last_check":"` + recent + `","latest":"v0.11.0"}`, false},
		{"older", `{"last_check":"` + recent + `","latest":"v0.10.0"}`, false},
		{"unreadable", `{not json`, false},
		{"not updatable", `{"last_check":"` + recent + `","latest":"v0.12.0","updatable":false}`, false},
		{"updatable", `{"last_check":"` + recent + `","latest":"v0.12.0","updatable":true}`, true},
	} {
		writeState(t, e.pluginDir, tc.state)
		var rec spawnRec
		note, _ := CoreMaintenance(time.Now(), rec.spawn)
		if tc.want {
			if !strings.Contains(note, "v0.12.0") || !strings.Contains(note, "v0.11.0") || !strings.Contains(note, "qrtx self-update") || strings.Count(note, "\n") != 0 {
				t.Errorf("%s: notice %q", tc.name, note)
			}
		} else if note != "" {
			t.Errorf("%s: unexpected notice %q", tc.name, note)
		}
	}
}

// S7, S8: one detached check a day, none while a lock is held, and the
// foreground never runs go itself.
func TestSelfUpdateAutoCheckThrottle(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	var rec spawnRec
	if note, spawned := CoreMaintenance(now, rec.spawn); note != "" || spawned {
		t.Fatalf("first run: %q %v", note, spawned)
	}
	if len(rec.calls) != 1 || strings.Join(rec.calls[0], " ") != "self-update --check --quiet" {
		t.Fatalf("calls %v", rec.calls)
	}
	if e.stubLog(t) != "" {
		t.Fatal("the foreground ran go")
	}
	if st := readCoreState(e.pluginDir); st.LastCheck == "" {
		t.Fatal("attempt not recorded")
	}
	CoreMaintenance(now.Add(23*time.Hour), rec.spawn)
	if len(rec.calls) != 1 {
		t.Fatalf("started a second check inside 24 hours: %v", rec.calls)
	}
	lock := filepath.Join(e.pluginDir, selfUpdateLock)
	if err := os.WriteFile(lock, []byte("1 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	CoreMaintenance(now.Add(25*time.Hour), rec.spawn)
	if len(rec.calls) != 1 {
		t.Fatalf("started a check while self-update.lock was held: %v", rec.calls)
	}
	os.Remove(lock)
	CoreMaintenance(now.Add(25*time.Hour), rec.spawn)
	if len(rec.calls) != 2 {
		t.Fatalf("no check after 24 hours: %v", rec.calls)
	}
}

// S10, S13: off, the environment switch and a development build start nothing.
func TestSelfUpdateAutoStaysQuiet(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	recent := time.Now().UTC().Format(time.RFC3339)
	writeState(t, e.pluginDir, `{"last_check":"2020-01-01T00:00:00Z","latest":"v0.12.0"}`)
	_ = recent
	check := func(name string) {
		t.Helper()
		var rec spawnRec
		note, spawned := CoreMaintenance(time.Now(), rec.spawn)
		if note != "" || spawned || len(rec.calls) != 0 {
			t.Errorf("%s: note %q spawned %v calls %v", name, note, spawned, rec.calls)
		}
	}
	if err := SetAutoMode(AutoOff); err != nil {
		t.Fatal(err)
	}
	check("off")
	if err := SetAutoMode(AutoNotify); err != nil {
		t.Fatal(err)
	}
	t.Setenv(NoUpdateCheckEnv, "1")
	check("QRTX_NO_UPDATE_CHECK")
	t.Setenv(NoUpdateCheckEnv, "")
	for _, v := range []string{"(devel)", "v0.11.1-0.20261204-abc123", "v0.11.0+dirty", ""} {
		currentVersion = func() string { return v }
		check("version " + v)
	}
}

// S12: on mode starts the installing child, prints no notice, and tells the
// caller so it leaves the plugins to that child.
func TestSelfUpdateAutoOnStartsInstall(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	writeState(t, e.pluginDir, `{"last_check":"2020-01-01T00:00:00Z","latest":"v0.12.0"}`)
	if err := SetAutoMode(AutoOn); err != nil {
		t.Fatal(err)
	}
	var rec spawnRec
	note, spawned := CoreMaintenance(time.Now(), rec.spawn)
	if note != "" || !spawned || len(rec.calls) != 1 || strings.Join(rec.calls[0], " ") != "self-update --auto --quiet" {
		t.Fatalf("note %q spawned %v calls %v", note, spawned, rec.calls)
	}
}

// S7: the check child records the latest release and installs nothing.
func TestSelfUpdateAutoCheckRecords(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	if err := SelfUpdate(&bytes.Buffer{}, SelfUpdateOpts{Check: true, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	st := readCoreState(e.pluginDir)
	if st.Latest != "v0.12.0" || st.LastCheck == "" || st.Updatable == nil || !*st.Updatable {
		t.Fatalf("state %+v", st)
	}
	if e.exeBytes(t) != oldBinary || strings.Contains(e.stubLog(t), "install") {
		t.Fatal("a check installed something")
	}

	// A binary elsewhere: the check still succeeds and records updatable false,
	// which silences the notice (S6, S9).
	other := filepath.Join(t.TempDir(), "qrtx")
	selfExecutable = func() (string, error) { return other, nil }
	if err := SelfUpdate(&bytes.Buffer{}, SelfUpdateOpts{Check: true, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if st := readCoreState(e.pluginDir); st.Updatable == nil || *st.Updatable {
		t.Fatalf("state %+v", st)
	}
	if note, _ := CoreMaintenance(time.Now().Add(48*time.Hour), (&spawnRec{}).spawn); note != "" {
		t.Fatalf("notice for a binary that cannot be updated: %q", note)
	}
}

// S10, S11: the shared switch and the plugin flag.
func TestSelfUpdateAutoModes(t *testing.T) {
	e := newSelfEnv(t, "v0.11.0", "v0.12.0")
	if mode, plugins, err := AutoStatus(); err != nil || mode != AutoNotify || plugins {
		t.Fatalf("default: %s %v %v", mode, plugins, err)
	}
	if err := SetAutoMode(AutoOn); err != nil {
		t.Fatal(err)
	}
	if mode, plugins, _ := AutoStatus(); mode != AutoOn || !plugins || !PluginAutoUpdate() {
		t.Fatalf("on: %s %v", mode, plugins)
	}
	if err := SetAutoMode(AutoNotify); err != nil {
		t.Fatal(err)
	}
	if mode, plugins, _ := AutoStatus(); mode != AutoNotify || !plugins {
		t.Fatalf("notify must leave the plugin flag: %s %v", mode, plugins)
	}
	if err := SetAutoMode(AutoOff); err != nil {
		t.Fatal(err)
	}
	if mode, plugins, _ := AutoStatus(); mode != AutoOff || plugins || PluginAutoUpdate() {
		t.Fatalf("off: %s %v", mode, plugins)
	}
	if err := SetAutoMode("maybe"); err == nil {
		t.Fatal("bad mode accepted")
	}

	// A user who only ran `plugin auto on` is not given core installs (S11).
	os.Remove(filepath.Join(e.pluginDir, autoModeFile))
	if err := SetPluginAutoUpdate(true); err != nil {
		t.Fatal(err)
	}
	if mode, plugins, _ := AutoStatus(); mode != AutoNotify || !plugins {
		t.Fatalf("plugin auto on changed the core mode: %s %v", mode, plugins)
	}
	// An unreadable auto.json is the default, not an install.
	if err := os.WriteFile(filepath.Join(e.pluginDir, autoModeFile), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if CoreAutoMode() != AutoNotify {
		t.Fatal("a corrupt auto.json must read as notify")
	}
	// A corrupt plugins.json fails the switch before auto.json is written.
	os.Remove(filepath.Join(e.pluginDir, autoModeFile))
	if err := os.WriteFile(filepath.Join(e.pluginDir, pluginManifestFile), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetAutoMode(AutoOn); err == nil {
		t.Fatal("a corrupt plugins.json was written over")
	}
	if _, err := os.Stat(filepath.Join(e.pluginDir, autoModeFile)); err == nil {
		t.Fatal("auto.json written although plugins.json could not be read")
	}
}
