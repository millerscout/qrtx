package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/core/skills"
)

func skillLine(t *testing.T, items []Item, name string) Item {
	t.Helper()
	for _, it := range items {
		if it.Name == "skills" && (it.Note == name || len(it.Note) > len(name) && it.Note[:len(name)+1] == name+" ") {
			return it
		}
	}
	t.Fatalf("no item for %s in %+v", name, items)
	return Item{}
}

// slim-skills S4, S7, S8: a missing reference fails the check and install
// writes it again.
func TestSkillRefsCheckMissing(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(e.skillsDir(), "sdd-apply", "references", "handoff.md")
	if err := os.Remove(ref); err != nil {
		t.Fatalf("install wrote no reference: %v", err)
	}
	items, ok, err := CheckClaude(e)
	if err != nil || ok || skillLine(t, items, "sdd-apply").Action != "stale" {
		t.Fatalf("check: %+v %v %v", items, ok, err)
	}
	items, err = InstallClaude(e)
	if err != nil || skillLine(t, items, "sdd-apply").Action == "unchanged" {
		t.Fatalf("install: %+v %v", items, err)
	}
	if _, err := os.Stat(ref); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := CheckClaude(e); err != nil || !ok {
		t.Fatalf("check after install: %v %v", ok, err)
	}
}

// slim-skills A3: remove takes the references qrtx wrote out of a skill that
// lost its SKILL.md.
func TestSkillRefsRemoveWithoutCore(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(e.skillsDir(), "sdd-apply", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.skillsDir()); !os.IsNotExist(err) {
		t.Error("something qrtx wrote stayed:", err)
	}
}

// slim-skills S6, S11: remove keeps an edited reference, its folder and the
// stamp, takes what qrtx wrote, and says kept.
func TestSkillRefsRemoveKeepsEdit(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(e.skillsDir(), "sdd-apply")
	ref := filepath.Join(skillDir, "references", "handoff.md")
	if err := os.WriteFile(ref, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := InstallClaude(e)
	if got := skillLine(t, items, "sdd-apply"); err != nil || got.Action != "kept" || got.Path != ref {
		t.Fatalf("install over an edit: %+v %v", got, err)
	}
	items, err = RemoveClaude(e)
	if err != nil || skillLine(t, items, "sdd-apply").Action != "kept" {
		t.Fatalf("remove: %+v %v", items, err)
	}
	if got, err := os.ReadFile(ref); err != nil || string(got) != "mine\n" {
		t.Fatalf("edited reference: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(skillDir, "SKILL.md")); !os.IsNotExist(err) {
		t.Error("the untouched SKILL.md stayed")
	}
	if _, err := os.Stat(filepath.Join(e.skillsDir(), skills.StampFile)); err != nil {
		t.Error("the stamp is gone:", err)
	}
	if _, err := os.Stat(filepath.Join(e.skillsDir(), "sdd-propose")); !os.IsNotExist(err) {
		t.Error("an untouched skill stayed")
	}
}
