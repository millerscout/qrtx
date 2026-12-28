package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// release swaps the bundle for one where sdd-apply ships these references.
func release(t *testing.T, core string, refs map[string]string) {
	t.Helper()
	m := fstest.MapFS{}
	for _, name := range Names {
		m[name+"/SKILL.md"] = &fstest.MapFile{Data: []byte(core + " " + name + "\n")}
	}
	for file, body := range refs {
		m["sdd-apply/references/"+file] = &fstest.MapFile{Data: []byte(body)}
	}
	old := bundle
	bundle = m
	t.Cleanup(func() { bundle = old })
}

func put(t *testing.T, p, body string) {
	t.Helper()
	if err := writeFile(p, []byte(body)); err != nil {
		t.Fatal(err)
	}
}

func wantFile(t *testing.T, p, body string) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil || string(got) != body {
		t.Errorf("%s: got %q %v, want %q", p, got, err, body)
	}
}

func stampKeys(t *testing.T, dir string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, StampFile))
	if err != nil {
		t.Fatal(err)
	}
	var st stamp
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	return st.Skills
}

func stateNamed(dir, name string) State {
	for _, s := range States(dir, "v2") {
		if s.Name == name {
			return s
		}
	}
	return State{}
}

// slim-skills S4: the bundle holds each skill's references.
func TestSkillRefsBundled(t *testing.T) {
	for name, want := range map[string][]string{
		"sdd-propose": {"SKILL.md", "references/handoff.md"},
		"sdd-apply":   {"SKILL.md", "references/handoff.md"},
		"sdd-archive": {"SKILL.md"},
	} {
		got, err := Files(name)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("Files(%s) = %v %v, want %v", name, got, err, want)
		}
		for _, rel := range got {
			if b, err := ReadFile(name, rel); err != nil || len(b) == 0 {
				t.Errorf("ReadFile(%s, %s): %d B %v", name, rel, len(b), err)
			}
		}
	}
}

// slim-skills S4, S6: install writes and hashes every file and keeps an edit.
func TestSkillRefsInstall(t *testing.T) {
	dir := t.TempDir()
	if _, err := Install(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := RecordStamp(dir, "v1"); err != nil {
		t.Fatal(err)
	}
	keys := stampKeys(t, dir)
	n := 0
	for _, name := range Names {
		rels, _ := Files(name)
		for _, rel := range rels {
			n++
			want, _ := ReadFile(name, rel)
			wantFile(t, filePath(dir, name, rel), string(want))
			if keys[stampKey(name, rel)] != hashOf(want) {
				t.Errorf("no hash for %s", stampKey(name, rel))
			}
		}
	}
	if len(keys) != n {
		t.Errorf("%d stamp keys for %d files: %v", len(keys), n, keys)
	}

	ref := filepath.Join(dir, "sdd-apply", "references", "handoff.md")
	put(t, ref, "mine\n")
	res, err := InstallKeep(dir)
	if err != nil || res[1].Action != "skipped" || res[1].Path != ref {
		t.Fatalf("InstallKeep: %+v %v", res, err)
	}
	rr, err := RefreshWith(dir, RefreshOptions{Version: "v2"})
	if got := Summary(rr)["sdd-apply"]; err != nil || got.Action != "skipped" || got.Path != ref {
		t.Fatalf("refresh: %+v %v", rr, err)
	}
	wantFile(t, ref, "mine\n")
	if s := stateNamed(dir, "sdd-apply"); s.State != "edited" || s.CoreEdited {
		t.Fatalf("state %+v", s)
	}
	if _, err := Install(dir, false); err == nil {
		t.Error("install replaced an edited reference without --force")
	}
	if _, err := Install(dir, true); err != nil {
		t.Fatal(err)
	}
	want, _ := ReadFile("sdd-apply", "references/handoff.md")
	wantFile(t, ref, string(want))

	outside := t.TempDir()
	linked := t.TempDir()
	if err := os.MkdirAll(filepath.Join(linked, "sdd-propose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linked, "sdd-propose", "references")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if _, err := Install(linked, true); err == nil {
		t.Error("install wrote through a linked references folder")
	}
	if _, err := InstallKeep(linked); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(linked, "v2", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadDir(outside); len(got) != 0 {
		t.Errorf("wrote outside through the link: %v", got)
	}
}

// slim-skills S5, S6: an untouched reference follows the bundle, also out of
// it; an edited one stays.
func TestSkillRefsRefresh(t *testing.T) {
	dir := t.TempDir()
	release(t, "v1", map[string]string{"handoff.md": "one\n", "old.md": "old\n", "mine.md": "theirs\n"})
	if _, err := Install(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := RecordStamp(dir, "v1"); err != nil {
		t.Fatal(err)
	}
	refs := filepath.Join(dir, "sdd-apply", "references")
	put(t, filepath.Join(refs, "mine.md"), "edited\n")
	release(t, "v1", map[string]string{"handoff.md": "two\n"})

	dry, err := RefreshWith(dir, RefreshOptions{Version: "v2", DryRun: true})
	if err != nil || Summary(dry)["sdd-apply"].Action != "would keep" {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
	wantFile(t, filepath.Join(refs, "handoff.md"), "one\n")
	wantFile(t, filepath.Join(refs, "old.md"), "old\n")

	if _, err := Refresh(dir, "v2", nil); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(refs, "handoff.md"), "two\n")
	wantFile(t, filepath.Join(refs, "mine.md"), "edited\n")
	if _, err := os.Lstat(filepath.Join(refs, "old.md")); !os.IsNotExist(err) {
		t.Error("the dropped reference stayed")
	}
	keys := stampKeys(t, dir)
	if _, ok := keys["sdd-apply/references/old.md"]; ok {
		t.Error("the removed reference keeps its stamp key")
	}
	if _, ok := keys["sdd-apply/references/mine.md"]; !ok {
		t.Error("the kept reference lost its stamp key")
	}
	if s := stateNamed(dir, "sdd-apply"); s.State != "edited" {
		t.Errorf("state %+v", s)
	}

	// The last references go and leave no empty folder.
	if err := os.Remove(filepath.Join(refs, "mine.md")); err != nil {
		t.Fatal(err)
	}
	release(t, "v1", nil)
	if s := stateNamed(dir, "sdd-apply"); s.State != "stale" {
		t.Errorf("state before removal %+v", s)
	}
	rr, err := RefreshWith(dir, RefreshOptions{Version: "v3"})
	if err != nil || Summary(rr)["sdd-apply"].Action != "updated" {
		t.Fatalf("removal: %+v %v", rr, err)
	}
	if _, err := os.Lstat(refs); !os.IsNotExist(err) {
		t.Error("an empty references folder stayed")
	}

	// A stamp that came with a repository cannot name another file to remove.
	victim := filepath.Join(dir, "victim.md")
	put(t, victim, "keep me\n")
	st := readStamp(dir)
	for _, key := range []string{"sdd-apply/references/../../victim.md", "sdd-apply/../victim.md"} {
		st.Skills[key] = hashOf([]byte("keep me\n"))
	}
	if err := writeStampFile(dir, st); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(dir, "v4", nil); err != nil {
		t.Fatal(err)
	}
	wantFile(t, victim, "keep me\n")
}

// slim-skills A3, S8: a SKILL.md that is a link is not written through, and
// its missing reference is still written.
func TestSkillRefsLinkedCore(t *testing.T) {
	dir := t.TempDir()
	if _, err := Install(dir, false); err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(dir, "sdd-apply", "SKILL.md")
	outside := filepath.Join(t.TempDir(), "SKILL.md")
	want, _ := Read("sdd-apply")
	put(t, outside, string(want))
	ref := filepath.Join(dir, "sdd-apply", "references", "handoff.md")
	for _, p := range []string{core, ref} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, core); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if _, err := Refresh(dir, "v2", nil); err != nil {
		t.Fatal(err)
	}
	if s := stateNamed(dir, "sdd-apply"); s.State != "ok" {
		t.Fatalf("after refresh: %+v", s)
	}
}

// slim-skills S7, S8: an older install (SKILL.md only, no reference keys) is
// stale and gains the references; extra keys survive.
func TestSkillRefsOldStamp(t *testing.T) {
	dir := t.TempDir()
	stampedStale(t, dir)
	st := readStamp(dir)
	st.Skills["sdd-later/references/x.md"] = "abc"
	if err := writeStampFile(dir, st); err != nil {
		t.Fatal(err)
	}
	if s := stateNamed(dir, "sdd-apply"); s.State != "stale" {
		t.Fatalf("older install: %+v", s)
	}
	rr, err := RefreshWith(dir, RefreshOptions{Version: "v2"})
	if err != nil || len(rr) != len(Names) {
		t.Fatalf("one result per skill: %+v %v", rr, err)
	}
	keys := stampKeys(t, dir)
	ref := filepath.Join(dir, "sdd-apply", "references", "handoff.md")
	want, _ := ReadFile("sdd-apply", "references/handoff.md")
	wantFile(t, ref, string(want))
	if keys["sdd-apply/references/handoff.md"] != hashOf(want) || keys["sdd-later/references/x.md"] != "abc" {
		t.Fatalf("stamp %v", keys)
	}

	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}
	if s := stateNamed(dir, "sdd-apply"); s.State != "stale" {
		t.Fatalf("missing reference: %+v", s)
	}
	if _, err := Refresh(dir, "v2", nil); err != nil {
		t.Fatal(err)
	}
	wantFile(t, ref, string(want))
	if s := stateNamed(dir, "sdd-apply"); s.State != "ok" {
		t.Fatalf("after refresh: %+v", s)
	}
}
