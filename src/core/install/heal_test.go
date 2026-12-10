package install

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/skills"
)

var t0 = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func at(e Env, d time.Duration) Env {
	e.Now = func() time.Time { return t0.Add(d) }
	return e
}

func modTimes(t *testing.T, dir string) map[string]time.Time {
	t.Helper()
	out := map[string]time.Time{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			info, _ := d.Info()
			out[p] = info.ModTime()
		}
		return nil
	})
	return out
}

func sameTimes(a, b map[string]time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !b[k].Equal(v) {
			return false
		}
	}
	return true
}

func hooksOf(t *testing.T, e Env) int {
	t.Helper()
	have, _, err := skills.CountSyncHooks(e.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	return have
}

func installed(t *testing.T) Env {
	t.Helper()
	e := at(env(t), 0)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	return e
}

// S8: a reset settings file is repaired, the repair says so once, and a healthy
// install is then left alone.
func TestHealRepairsResetSettings(t *testing.T) {
	e := installed(t)
	if err := os.WriteFile(e.settingsPath(), []byte(`{"model":"sonnet"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := Heal(at(e, time.Minute), HealAll)
	if err != nil || !strings.Contains(msg, "repaired") || !strings.Contains(msg, "next session") {
		t.Fatalf("heal: %q %v", msg, err)
	}
	if hooksOf(t, e) != 5 {
		t.Fatalf("hooks after repair: %d", hooksOf(t, e))
	}
	if m := settings(t, e); m["model"] != "sonnet" {
		t.Fatalf("other keys lost: %v", m)
	}
	before := modTimes(t, e.ConfigDir)
	time.Sleep(20 * time.Millisecond)
	if msg, err := Heal(at(e, time.Hour), HealAll); err != nil || msg != "" {
		t.Fatalf("healthy heal: %q %v", msg, err)
	}
	if !sameTimes(before, modTimes(t, e.ConfigDir)) {
		t.Fatal("a healthy heal wrote a file")
	}
}

// S8: a hook that points at a binary that is gone is replaced, not duplicated.
func TestHealReplacesDeadBinaryPath(t *testing.T) {
	e := at(env(t), 0)
	dead := filepath.Join(t.TempDir(), "gone", "qrtx")
	e.QrtxCmd = `"` + dead + `"`
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	live := at(e, time.Minute)
	live.QrtxCmd = "qrtx"
	msg, err := Heal(live, HealAll)
	if err != nil || !strings.Contains(msg, "which is gone") {
		t.Fatalf("heal: %q %v", msg, err)
	}
	raw, _ := os.ReadFile(live.settingsPath())
	if strings.Contains(string(raw), dead) {
		t.Fatalf("dead path left:\n%s", raw)
	}
	if hooksOf(t, live) != 5 || strings.Count(string(raw), "qrtx sync begin --hook") != 1 {
		t.Fatalf("hooks not replaced one for one:\n%s", raw)
	}
}

// S8: skills left from an older qrtx are refreshed.
func TestHealRefreshesStaleSkills(t *testing.T) {
	e := installed(t)
	dir := e.skillsDir()
	old := []byte("old text\n")
	if err := os.WriteFile(filepath.Join(dir, "sdd-apply", "SKILL.md"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(old)
	stamp, _ := json.Marshal(map[string]any{"version": "v-old", "skills": map[string]string{"sdd-apply": hex.EncodeToString(sum[:])}})
	if err := os.WriteFile(filepath.Join(dir, skills.StampFile), stamp, 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := Heal(at(e, time.Minute), HealAll)
	if err != nil || !strings.Contains(msg, "sdd-apply") {
		t.Fatalf("heal: %q %v", msg, err)
	}
	want, _ := skills.Read("sdd-apply")
	if got, _ := os.ReadFile(filepath.Join(dir, "sdd-apply", "SKILL.md")); string(got) != string(want) {
		t.Fatalf("skill not refreshed: %q", got)
	}
}

// S9: one skill deleted by hand is reported and not recreated, once a day.
func TestHealOnlyReportsHandRemovedSkill(t *testing.T) {
	e := installed(t)
	gone := filepath.Join(e.skillsDir(), "sdd-archive")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	msg, err := Heal(at(e, time.Minute), HealAll)
	if err != nil || !strings.Contains(msg, "sdd-archive") || !strings.Contains(msg, "qrtx install") {
		t.Fatalf("heal: %q %v", msg, err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("heal recreated a skill the user removed")
	}
	if msg, _ := Heal(at(e, time.Hour), HealAll); msg != "" {
		t.Fatalf("repeated within a day: %q", msg)
	}
	if msg, _ := Heal(at(e, 25*time.Hour), HealAll); msg == "" {
		t.Fatal("no reminder after a day")
	}
}

// S16: some hooks missing is a report; all of them missing is a repair.
func TestHealPartialHooksOnlyReported(t *testing.T) {
	e := installed(t)
	m := settings(t, e)
	hooks := m["hooks"].(map[string]any)
	delete(hooks, "SessionEnd")
	delete(hooks, "SessionStart")
	raw, _ := json.Marshal(m)
	_ = os.WriteFile(e.settingsPath(), raw, 0o644)
	msg, err := Heal(at(e, time.Minute), HealAll)
	if err != nil || !strings.Contains(msg, "3 of 5 sync hooks") || strings.Contains(msg, "repaired") {
		t.Fatalf("heal: %q %v", msg, err)
	}
	if hooksOf(t, e) != 3 {
		t.Fatalf("hooks changed: %d", hooksOf(t, e))
	}
}

// S10: after remove, heal restores nothing.
func TestHealRespectsRemove(t *testing.T) {
	e := installed(t)
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	before := modTimes(t, e.ConfigDir)
	time.Sleep(20 * time.Millisecond)
	if msg, err := Heal(at(e, time.Hour), HealAll); err != nil || msg != "" {
		t.Fatalf("heal after remove: %q %v", msg, err)
	}
	if !sameTimes(before, modTimes(t, e.ConfigDir)) {
		t.Fatal("heal wrote after remove")
	}
	if hooksOf(t, e) != 0 {
		t.Fatal("heal reinstalled hooks after remove")
	}
}

// Nothing is installed: heal creates nothing.
func TestHealNothingInstalled(t *testing.T) {
	e := at(env(t), 0)
	if msg, err := Heal(e, HealAll); err != nil || msg != "" {
		t.Fatalf("%q %v", msg, err)
	}
	if _, err := os.Stat(e.ConfigDir); err == nil {
		t.Fatal("heal created the config dir")
	}
}

// S12: an install made before the manifest existed is adopted, and remove then
// takes everything out.
func TestAdoptInstallWithoutManifest(t *testing.T) {
	e := at(env(t), 0)
	_ = os.MkdirAll(e.ConfigDir, 0o755)
	if _, err := skills.InstallHooks(e.settingsPath(), "qrtx"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.ConfigDir, ManifestFile)); err == nil {
		t.Fatal("setup: manifest exists")
	}
	if _, err := Heal(at(e, time.Minute), HealAll); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(e.ConfigDir)
	if err != nil || !m.Tools[ToolClaude].Installed {
		t.Fatalf("not adopted: %+v %v", m, err)
	}
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	if hooksOf(t, e) != 0 {
		t.Fatal("remove left hooks")
	}
}

// At a session start only stale skills are refreshed; a reset settings file is
// reported and left to `qrtx install`.
func TestHealSkillsModeRepairsOnlySkills(t *testing.T) {
	e := installed(t)
	dir := e.skillsDir()
	old := []byte("old text\n")
	_ = os.WriteFile(filepath.Join(dir, "sdd-apply", "SKILL.md"), old, 0o644)
	sum := sha256.Sum256(old)
	stamp, _ := json.Marshal(map[string]any{"version": "v-old", "skills": map[string]string{"sdd-apply": hex.EncodeToString(sum[:])}})
	_ = os.WriteFile(filepath.Join(dir, skills.StampFile), stamp, 0o644)
	_ = os.WriteFile(e.settingsPath(), []byte(`{"model":"sonnet"}`), 0o644)

	msg, err := Heal(at(e, time.Minute), HealSkills)
	if err != nil || !strings.Contains(msg, "refreshed the skills") {
		t.Fatalf("heal: %q %v", msg, err)
	}
	want, _ := skills.Read("sdd-apply")
	if got, _ := os.ReadFile(filepath.Join(dir, "sdd-apply", "SKILL.md")); string(got) != string(want) {
		t.Fatal("stale skill not refreshed")
	}
	if hooksOf(t, e) != 0 {
		t.Fatal("a session-start heal rewrote the settings file")
	}
	// The reset file is still reported, by the notice path, once.
	if msg, err := Heal(at(e, 2*time.Hour), HealSkills); err != nil || !strings.Contains(msg, "run `qrtx install`") {
		t.Fatalf("reset file not reported: %q %v", msg, err)
	}
}

// A settings file that is not valid JSON is reported and left alone.
func TestHealInvalidJSONUntouched(t *testing.T) {
	e := installed(t)
	if err := os.WriteFile(e.settingsPath(), []byte(`{nope`), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := Heal(at(e, time.Minute), HealAll)
	if err == nil || msg != "" || !strings.Contains(err.Error(), e.settingsPath()) {
		t.Fatalf("%q %v", msg, err)
	}
	if raw, _ := os.ReadFile(e.settingsPath()); string(raw) != `{nope` {
		t.Fatalf("file overwritten: %s", raw)
	}
}

// S17: a notice-only run (any other qrtx command, even in plan mode) changes
// nothing under the config dir, adopting nothing and stamping nothing there, on
// a broken install with no manifest too.
func TestHealNoticeOnlyWritesNothingInConfigDir(t *testing.T) {
	e := at(env(t), 0)
	_ = os.MkdirAll(e.ConfigDir, 0o755)
	if _, err := skills.InstallHooks(e.settingsPath(), "qrtx"); err != nil {
		t.Fatal(err)
	}
	// Break it: three hooks gone and a dead binary path on the rest.
	m := settings(t, e)
	hooks := m["hooks"].(map[string]any)
	delete(hooks, "SessionEnd")
	raw, _ := json.Marshal(m)
	_ = os.WriteFile(e.settingsPath(), []byte(strings.ReplaceAll(string(raw), `"qrtx sync`, `"/gone/qrtx sync`)), 0o644)
	before := modTimes(t, e.ConfigDir)
	time.Sleep(20 * time.Millisecond)
	msg, err := Heal(at(e, time.Minute), HealNotice)
	if err != nil || !strings.Contains(msg, "run `qrtx install`") {
		t.Fatalf("notice: %q %v", msg, err)
	}
	if !sameTimes(before, modTimes(t, e.ConfigDir)) {
		t.Fatalf("a notice-only run wrote under the config dir: %v", modTimes(t, e.ConfigDir))
	}
	if _, err := os.Stat(filepath.Join(e.ConfigDir, ManifestFile)); err == nil {
		t.Fatal("a notice-only run adopted the install")
	}
}

// After a qrtx upgrade a skill the user edited is not stale: remove keeps it
// and heal claims no repair for it.
func TestEditedSkillSurvivesUpgrade(t *testing.T) {
	e := installed(t)
	edited := filepath.Join(e.skillsDir(), "sdd-apply", "SKILL.md")
	if err := os.WriteFile(edited, []byte("my own version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	upgraded := at(e, time.Minute)
	upgraded.Version = "v-next"
	if msg, err := Heal(upgraded, HealAll); err != nil || msg != "" {
		t.Fatalf("heal on an edited skill: %q %v", msg, err)
	}
	if _, err := RemoveClaude(upgraded); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(edited); err != nil || string(got) != "my own version\n" {
		t.Fatalf("remove deleted an edited skill: %q %v", got, err)
	}
	if _, ok, err := CheckClaude(installedAfterEdit(t)); err != nil || !ok {
		t.Fatalf("an edited skill must not fail --check: %v %v", ok, err)
	}
}

func installedAfterEdit(t *testing.T) Env {
	t.Helper()
	e := installed(t)
	if err := os.WriteFile(filepath.Join(e.skillsDir(), "sdd-apply", "SKILL.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

// A machine that only ran `skills install --hooks --global` has hooks and no
// skills, block or rules: heal does not nag about parts it never had.
func TestAdoptedHooksOnlyInstallIsNotNagged(t *testing.T) {
	e := at(env(t), 0)
	_ = os.MkdirAll(e.ConfigDir, 0o755)
	if _, err := skills.InstallHooks(e.settingsPath(), "qrtx"); err != nil {
		t.Fatal(err)
	}
	if msg, err := Heal(at(e, time.Minute), HealAll); err != nil || msg != "" {
		t.Fatalf("heal on a hooks-only install: %q %v", msg, err)
	}
	m, _ := ReadManifest(e.ConfigDir)
	if got := m.Tools[ToolClaude].Parts; len(got) != 1 || got[0] != "hooks" {
		t.Fatalf("adopted parts: %v", got)
	}
	if msg, err := Heal(at(e, 48*time.Hour), HealNotice); err != nil || msg != "" {
		t.Fatalf("nagging later: %q %v", msg, err)
	}
	if _, err := os.Stat(filepath.Join(e.skillsDir(), "sdd-apply")); err == nil {
		t.Fatal("heal installed skills that were never there")
	}
}

// Without repair (any other qrtx command) heal only tells, even for clear breakage.
func TestHealNoticeOnly(t *testing.T) {
	e := installed(t)
	_ = os.WriteFile(e.settingsPath(), []byte(`{}`), 0o644)
	msg, err := Heal(at(e, time.Minute), HealNotice)
	if err != nil || !strings.Contains(msg, "run `qrtx install`") {
		t.Fatalf("%q %v", msg, err)
	}
	if hooksOf(t, e) != 0 {
		t.Fatal("a notice-only heal repaired")
	}
}
