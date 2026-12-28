package skills

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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

// stampedStale installs an old, untouched copy of every bundled skill under
// dir, with a stamp that says qrtx wrote it.
func stampedStale(t *testing.T, dir string) {
	t.Helper()
	st := stamp{Version: "v0.1.0", Skills: map[string]string{}}
	for _, name := range Names {
		write(t, dir, name, "old "+name+"\n")
		st.Skills[name] = hashOf([]byte("old " + name + "\n"))
	}
	if err := writeStampFile(dir, st); err != nil {
		t.Fatal(err)
	}
}

// S9: a skill reached through a link that stays inside the project is updated
// where it really lives; links that leave the project, or lead nowhere, are
// skipped with a reason.
func TestRefreshWritesThroughInProjectSymlink(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".claude", "skills")
	stampedStale(t, dir)

	real := filepath.Join(root, ".agents", "skills", "sdd-apply")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	realFile := filepath.Join(real, "SKILL.md")
	if err := os.WriteFile(realFile, []byte("old sdd-apply\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "sdd-apply")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "sdd-apply")); err != nil { // directory link
		t.Fatal(err)
	}

	outside := t.TempDir()
	outFile := filepath.Join(outside, "SKILL.md")
	if err := os.WriteFile(outFile, []byte("old sdd-propose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "sdd-propose", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outFile, filepath.Join(dir, "sdd-propose", "SKILL.md")); err != nil { // file link, leaves the project
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(dir, "sdd-archive", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing.md"), filepath.Join(dir, "sdd-archive", "SKILL.md")); err != nil { // dangling
		t.Fatal(err)
	}

	res, err := RefreshWith(dir, RefreshOptions{Root: root, Version: "v0.2.0"})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]RefreshResult{}
	for _, r := range res {
		by[r.Name] = r
	}
	if by["sdd-apply"].Action != "updated" {
		t.Fatalf("in-project link: %+v", by["sdd-apply"])
	}
	want, _ := Read("sdd-apply")
	if got, _ := os.ReadFile(realFile); !bytes.Equal(got, want) {
		t.Fatal("link target was not updated")
	}
	if r := by["sdd-propose"]; r.Action != "skipped" || !strings.Contains(r.Note, "outside the project") {
		t.Fatalf("outside link: %+v", r)
	}
	if got, _ := os.ReadFile(outFile); string(got) != "old sdd-propose\n" {
		t.Fatalf("wrote outside the project: %q", got)
	}
	if r := by["sdd-archive"]; r.Action != "skipped" || r.Note != "dangling symlink" {
		t.Fatalf("dangling link: %+v", r)
	}
	// The stamp holds the updated hash, so the next run sees it as current.
	if got := readStamp(dir).Skills["sdd-apply"]; got != hashOf(want) {
		t.Fatalf("stamp hash = %q", got)
	}
}

// S2: a run that changes nothing leaves the skill files and the stamp alone;
// an older stamp version is the only thing rewritten.
func TestRefreshWritesStampOnlyWhenChanged(t *testing.T) {
	dir := t.TempDir()
	if _, err := Install(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := RecordStamp(dir, "v0.2.0"); err != nil {
		t.Fatal(err)
	}
	stampPath := filepath.Join(dir, StampFile)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stampPath, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshWith(dir, RefreshOptions{Version: "v0.2.0"}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(stampPath); fi.ModTime().After(old.Add(time.Minute)) {
		t.Fatalf("stamp rewritten with nothing changed: %v", fi.ModTime())
	}
	if _, err := RefreshWith(dir, RefreshOptions{Version: "v0.3.0"}); err != nil {
		t.Fatal(err)
	}
	if v := StampVersion(dir); v != "v0.3.0" {
		t.Fatalf("version = %q", v)
	}
}

// S15: a dry run reports what it would do and writes nothing.
func TestRefreshDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	stampedStale(t, dir)
	edited := filepath.Join(dir, "sdd-apply", "SKILL.md")
	if err := os.WriteFile(edited, []byte("my local rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	res, err := RefreshWith(dir, RefreshOptions{DryRun: true, Version: "v0.2.0"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range res {
		got[r.Name] = r.Action
	}
	if got["sdd-propose"] != "would update" || got["sdd-apply"] != "would keep" {
		t.Fatalf("actions = %v", got)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("dry run changed files:\n%v\n%v", before, after)
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			out[p] = hashOf(b)
		}
		return nil
	})
	return out
}

// S3, S5: a version counts by its vMAJOR.MINOR.PATCH base; anything without one
// is never newer, so the repair runs as before.
func TestNewerThan(t *testing.T) {
	const pseudo = "v0.11.101-0.20261228165712-a629551deede+dirty"
	for _, c := range []struct {
		stamp, running string
		want           bool
	}{
		{"v0.11.111", "v0.11.110", true},
		{"v0.11.110", "v0.11.110", false},
		{"v0.11.100", "v0.11.110", false},
		{"v1.0.0", "v0.99.99", true},
		{pseudo, "v0.11.100", true},
		{pseudo, "v0.11.101", false},
		{"v0.11.111", pseudo, true},
		{"", "v0.11.110", false},
		{"dev", "v0.11.110", false},
		{"v0.11.111", "", false},
		{"v0.11", "v0.10.0", false},
		{"v0.11.x", "v0.10.0", false},
	} {
		if got := NewerThan(c.stamp, c.running); got != c.want {
			t.Errorf("NewerThan(%q, %q) = %v, want %v", c.stamp, c.running, got, c.want)
		}
	}
	if tr, ok := BaseVersion(pseudo); !ok || tr != [3]int{0, 11, 101} {
		t.Errorf("BaseVersion(%q) = %v, %v", pseudo, tr, ok)
	}
}
