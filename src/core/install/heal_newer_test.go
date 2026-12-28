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

// staleSkillsBy installs, then leaves sdd-apply as an older text that the stamp
// says the qrtx stampVersion wrote, and makes e the binary of that version.
func staleSkillsBy(t *testing.T, stampVersion, running string) (Env, string) {
	t.Helper()
	e := installed(t)
	dir := e.skillsDir()
	old := []byte("old text\n")
	if err := os.WriteFile(filepath.Join(dir, "sdd-apply", "SKILL.md"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(old)
	stamp, _ := json.Marshal(map[string]any{"version": stampVersion, "skills": map[string]string{"sdd-apply": hex.EncodeToString(sum[:])}})
	if err := os.WriteFile(filepath.Join(dir, skills.StampFile), stamp, 0o644); err != nil {
		t.Fatal(err)
	}
	e.Version = running
	return e, dir
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// S1: an older binary leaves skills a newer qrtx wrote alone, and the stamp too,
// and says why once.
func TestHealKeepsNewerSkills(t *testing.T) {
	e, dir := staleSkillsBy(t, "v0.11.111", "v0.11.110")
	stampBefore := fileText(t, filepath.Join(dir, skills.StampFile))

	msg, err := Heal(at(e, time.Minute), HealSkills)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"v0.11.111", "v0.11.110", "left as they are", "qrtx install"} {
		if !strings.Contains(msg, want) {
			t.Errorf("notice %q lacks %q", msg, want)
		}
	}
	if got := fileText(t, filepath.Join(dir, "sdd-apply", "SKILL.md")); got != "old text\n" {
		t.Errorf("skill was rewritten: %q", got)
	}
	if got := fileText(t, filepath.Join(dir, skills.StampFile)); got != stampBefore {
		t.Errorf("stamp was rewritten: %q", got)
	}
	if msg, err := Heal(at(e, 2*time.Hour), HealSkills); err != nil || msg != "" {
		t.Errorf("notice came twice in a day: %q %v", msg, err)
	}
}

// S2, S3: a stamp that is older, equal, empty or not a version still refreshes.
func TestHealRefreshesWhenStampIsNotNewer(t *testing.T) {
	for _, stamp := range []string{"v0.11.100", "v0.11.110", "", "dev"} {
		e, dir := staleSkillsBy(t, stamp, "v0.11.110")
		msg, err := Heal(at(e, time.Minute), HealSkills)
		if err != nil || !strings.Contains(msg, "refreshed the skills") {
			t.Fatalf("stamp %q: %q %v", stamp, msg, err)
		}
		want, _ := skills.Read("sdd-apply")
		if got := fileText(t, filepath.Join(dir, "sdd-apply", "SKILL.md")); got != string(want) {
			t.Errorf("stamp %q: skill not refreshed", stamp)
		}
	}
}

// S5: a pseudo-version stamp counts by its base.
func TestHealPseudoVersionStamp(t *testing.T) {
	const pseudo = "v0.11.101-0.20261228165712-a629551deede+dirty"
	e, dir := staleSkillsBy(t, pseudo, "v0.11.100")
	if _, err := Heal(at(e, time.Minute), HealSkills); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, filepath.Join(dir, "sdd-apply", "SKILL.md")); got != "old text\n" {
		t.Errorf("older binary rewrote the skill: %q", got)
	}

	e, dir = staleSkillsBy(t, pseudo, "v0.11.101")
	if msg, err := Heal(at(e, time.Minute), HealSkills); err != nil || !strings.Contains(msg, "refreshed the skills") {
		t.Fatalf("same base: %q %v", msg, err)
	}
}

// S6: the all-mode repair still repairs the hooks, and leaves the skills, the
// stamp and the agent file alone.
func TestHealAllKeepsNewerSkills(t *testing.T) {
	e, dir := staleSkillsBy(t, "v0.11.111", "v0.11.110")
	stampBefore := fileText(t, filepath.Join(dir, skills.StampFile))
	if err := os.WriteFile(e.settingsPath(), []byte(`{"model":"sonnet"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	agentBefore := fileText(t, skills.AgentPath(e.ConfigDir))

	msg, err := Heal(at(e, time.Minute), HealAll)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(msg, "remains") || strings.Contains(msg, "older qrtx") {
		t.Errorf("repair message blames a skill: %q", msg)
	}
	if hooksOf(t, e) == 0 {
		t.Error("hooks were not repaired")
	}
	if got := fileText(t, filepath.Join(dir, "sdd-apply", "SKILL.md")); got != "old text\n" {
		t.Errorf("skill was rewritten: %q", got)
	}
	if got := fileText(t, filepath.Join(dir, skills.StampFile)); got != stampBefore {
		t.Errorf("stamp was rewritten: %q", got)
	}
	if got := fileText(t, skills.AgentPath(e.ConfigDir)); got != agentBefore {
		t.Error("agent file was rewritten")
	}
}

// S4: an explicit install by an older binary still writes what it is asked to.
func TestInstallStillDowngrades(t *testing.T) {
	e, dir := staleSkillsBy(t, "v0.11.111", "v0.11.110")
	if _, err := InstallClaude(at(e, time.Minute)); err != nil {
		t.Fatal(err)
	}
	want, _ := skills.Read("sdd-apply")
	if got := fileText(t, filepath.Join(dir, "sdd-apply", "SKILL.md")); got != string(want) {
		t.Errorf("explicit install did not write the bundle: %q", got)
	}
	if v := skills.StampVersion(dir); v != "v0.11.110" {
		t.Errorf("stamp version = %q, want v0.11.110", v)
	}
}
