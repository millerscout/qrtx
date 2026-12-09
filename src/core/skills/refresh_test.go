package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func actions(res []Result) map[string]string {
	m := map[string]string{}
	for _, r := range res {
		m[r.Name] = r.Action
	}
	return m
}

func TestRefreshStampedStaleEditedSymlinkAbsent(t *testing.T) {
	dir := t.TempDir()
	// Installed by an older qrtx: the stamp holds the hash of what it wrote.
	old := write(t, dir, "sdd-propose", "old propose\n")
	edited := write(t, dir, "sdd-apply", "old apply\n")
	st := stamp{Version: "v0.1.0", Skills: map[string]string{
		"sdd-propose": hashOf([]byte("old propose\n")),
		"sdd-apply":   hashOf([]byte("old apply\n")),
	}}
	if err := os.WriteFile(edited, []byte("old apply\nmy local rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeStampFile(dir, st); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, "sdd-archive")); err != nil {
		t.Fatal(err)
	}
	res, err := Refresh(dir, "v0.2.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	a := actions(res)
	if a["sdd-propose"] != "updated" || a["sdd-apply"] != "skipped" || a["sdd-archive"] != "skipped" {
		t.Fatalf("actions %v", a)
	}
	want, _ := Read("sdd-propose")
	if got, _ := os.ReadFile(old); string(got) != string(want) {
		t.Fatal("stale skill not updated")
	}
	if got, _ := os.ReadFile(edited); string(got) != "old apply\nmy local rule\n" {
		t.Fatal("edited skill was overwritten")
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Fatal("wrote through a symlink")
	}
	if got := readStamp(dir); got.Version != "v0.2.0" || got.Skills["sdd-propose"] != hashOf(want) {
		t.Fatalf("stamp %+v", got)
	}
}

func TestRefreshUnstampedAsksAndNeverCreates(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "sdd-propose", "pre-stamp copy\n")
	res, err := Refresh(dir, "v0.2.0", nil)
	if err != nil || actions(res)["sdd-propose"] != "skipped" {
		t.Fatalf("nil ask: %v %v", res, err)
	}
	var asked []string
	res, err = Refresh(dir, "v0.2.0", func(name, _ string) Answer { asked = append(asked, name); return Replace })
	if err != nil || actions(res)["sdd-propose"] != "updated" || len(asked) != 1 {
		t.Fatalf("yes: %v %v %v", res, err, asked)
	}
	want, _ := Read("sdd-propose")
	if got, _ := os.ReadFile(p); string(got) != string(want) {
		t.Fatal("not replaced after yes")
	}
	for _, n := range []string{"sdd-apply", "sdd-archive"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			t.Fatalf("created absent skill %s", n)
		}
	}
}

func writeStampFile(dir string, st stamp) error {
	raw, _ := json.Marshal(st)
	return os.WriteFile(filepath.Join(dir, StampFile), raw, 0o644)
}

// No answer (input ended) skips the skill without recording a choice, so the
// next run asks again.
func TestRefreshNoAnswerRecordsNothing(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "sdd-propose", "customised\n")
	if res, err := Refresh(dir, "v0.2.0", func(string, string) Answer { return NoAnswer }); err != nil || actions(res)["sdd-propose"] != "skipped" {
		t.Fatalf("eof: %v %v", res, err)
	}
	if got := readStamp(dir).Skills["sdd-propose"]; got != "" {
		t.Fatalf("recorded %q for an unanswered skill", got)
	}
	asked := false
	if _, err := Refresh(dir, "v0.3.0", func(string, string) Answer { asked = true; return NoAnswer }); err != nil || !asked {
		t.Fatalf("not asked again: %v %v", asked, err)
	}
}

// A skill directory that is real but whose SKILL.md is a symlink is never
// written through.
func TestRefreshSkipsSymlinkedSkillFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "target.md")
	if err := os.WriteFile(target, []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sdd-apply"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "sdd-apply", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := writeStampFile(dir, stamp{Version: "v0.1.0", Skills: map[string]string{"sdd-apply": hashOf([]byte("outside\n"))}}); err != nil {
		t.Fatal(err)
	}
	res, err := Refresh(dir, "v0.2.0", nil)
	if err != nil || actions(res)["sdd-apply"] != "skipped" {
		t.Fatalf("%v %v", res, err)
	}
	if got, _ := os.ReadFile(target); string(got) != "outside\n" {
		t.Fatalf("wrote through the link: %q", got)
	}
}

func TestRefreshRemembersNo(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "sdd-propose", "customised\n")
	if res, err := Refresh(dir, "v0.2.0", func(string, string) Answer { return Keep }); err != nil || actions(res)["sdd-propose"] != "skipped" {
		t.Fatalf("no: %v %v", res, err)
	}
	res, err := Refresh(dir, "v0.3.0", func(name, _ string) Answer { t.Fatalf("asked again about %s", name); return Replace })
	if err != nil || actions(res)["sdd-propose"] != "skipped" {
		t.Fatalf("second run: %v %v", res, err)
	}
	if got, _ := os.ReadFile(p); string(got) != "customised\n" {
		t.Fatal("kept skill was changed")
	}
}
