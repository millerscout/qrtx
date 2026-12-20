package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// orcaSpec describes one member of a fake Orca task folder.
type orcaSpec struct {
	name, kind, origin string
	noRepo             bool // the source path does not exist
}

// orcaTask builds a task folder holding a .orca-task-folder.json with unknown
// fields, and one real git repository per git member. It returns the task
// folder and the members' source paths.
func orcaTask(t *testing.T, specs ...orcaSpec) (task string, sources []string) {
	t.Helper()
	task = t.TempDir()
	srcRoot := t.TempDir()
	var members []map[string]any
	for _, s := range specs {
		src := filepath.Join(srcRoot, s.name)
		if !s.noRepo {
			if err := os.MkdirAll(src, 0o755); err != nil {
				t.Fatal(err)
			}
			if s.kind == "git" {
				gitIn(t, src, "init", "-q")
				if s.origin != "" {
					gitIn(t, src, "remote", "add", "origin", s.origin)
				}
			}
		}
		sources = append(sources, src)
		members = append(members, map[string]any{
			"memberId":       "member_" + s.name,
			"displayName":    s.name,
			"kind":           s.kind,
			"sourcePath":     src,
			"checkoutPath":   filepath.Join(task, s.name), // never created: a stale checkout
			"relativePath":   s.name,
			"branch":         "Task",
			"gitMarkerInode": "1:2",
			"futureField":    []int{1, 2},
		})
	}
	doc := map[string]any{"id": "abc", "taskRootPath": task, "members": members, "unknownTop": true}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(task, ".orca-task-folder.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return task, sources
}

func importYAML(t *testing.T, dir string) (string, []string) {
	t.Helper()
	imp, warns, err := ImportOrcaTaskFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := imp.YAML()
	if err != nil {
		t.Fatal(err)
	}
	return string(out), warns
}

// S9: three members in file order, portable fields only.
func TestOrcaImportManifest(t *testing.T) {
	task, _ := orcaTask(t,
		orcaSpec{name: "api", kind: "git", origin: "https://example.com/acme/api.git"},
		orcaSpec{name: "web", kind: "git", origin: "git@example.com:acme/web.git"},
		orcaSpec{name: "notes", kind: "folder"},
	)
	out, warns := importYAML(t, task)
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	var doc struct {
		Repos []map[string]string `yaml:"repos"`
	}
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := []map[string]string{
		{"name": "api", "path": "api", "kind": "git", "remote": "https://example.com/acme/api.git"},
		{"name": "web", "path": "web", "kind": "git", "remote": "git@example.com:acme/web.git"},
		{"name": "notes", "path": "notes", "kind": "folder", "remote": ""},
	}
	if len(doc.Repos) != 3 {
		t.Fatalf("repos = %v", doc.Repos)
	}
	for i, w := range want {
		if len(doc.Repos[i]) != 4 {
			t.Errorf("entry %d has keys %v, want name path kind remote", i, doc.Repos[i])
		}
		for k, v := range w {
			if doc.Repos[i][k] != v {
				t.Errorf("entry %d %s = %q, want %q", i, k, doc.Repos[i][k], v)
			}
		}
	}
	for _, bad := range []string{"sourcePath", "checkoutPath", "gitdirPath", "gitMarkerInode", "memberId", "id:", task} {
		if strings.Contains(out, bad) {
			t.Errorf("output holds %q:\n%s", bad, out)
		}
	}
	for _, r := range doc.Repos {
		for k, v := range r {
			if strings.HasPrefix(v, "/") {
				t.Errorf("%s = %q starts with /", k, v)
			}
		}
	}
}

// S10, S12: credentials, local paths and absent sources.
func TestOrcaImportRemote(t *testing.T) {
	t.Run("user information is removed", func(t *testing.T) {
		task, _ := orcaTask(t, orcaSpec{name: "app", kind: "git", origin: "https://someone:fake-token@example.com/acme/app.git"})
		out, _ := importYAML(t, task)
		if !strings.Contains(out, "https://example.com/acme/app.git") || strings.Contains(out, "fake-token") || strings.Contains(out, "someone") {
			t.Fatalf("output:\n%s", out)
		}
	})
	t.Run("a credential in any other shape blanks the remote", func(t *testing.T) {
		for _, origin := range []string{
			"user:fake-pw@example.com:acme/app.git",
			"https://fake-tok#en@example.com/acme/app.git",
			"https://example.com/acme/app.git?token=fake-abc",
		} {
			task, _ := orcaTask(t, orcaSpec{name: "app", kind: "git", origin: origin})
			out, warns := importYAML(t, task)
			if strings.Contains(out, "fake") || !strings.Contains(out, `remote: ""`) || len(warns) != 1 {
				t.Errorf("%s: warnings %v\n%s", origin, warns, out)
			}
		}
	})
	t.Run("an absolute relativePath is not printed", func(t *testing.T) {
		task := t.TempDir()
		body := `{"members":[{"displayName":"x","kind":"folder","relativePath":"/abs/four"},{"kind":"folder"}]}`
		if err := os.WriteFile(filepath.Join(task, ".orca-task-folder.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		out, warns := importYAML(t, task)
		if strings.Contains(out, "/abs") || len(warns) != 2 {
			t.Fatalf("warnings %v\n%s", warns, out)
		}
	})
	t.Run("a local path remote is dropped with a warning", func(t *testing.T) {
		for _, origin := range []string{"/srv/git/app.git", "file:///srv/git/app.git"} {
			task, _ := orcaTask(t, orcaSpec{name: "app", kind: "git", origin: origin})
			out, warns := importYAML(t, task)
			if strings.Contains(out, "/srv") || !strings.Contains(out, `remote: ""`) {
				t.Errorf("%s: output:\n%s", origin, out)
			}
			if len(warns) != 1 || !strings.Contains(warns[0], "app") {
				t.Errorf("%s: warnings %v", origin, warns)
			}
		}
	})
	t.Run("no origin and a missing source give an empty remote", func(t *testing.T) {
		task, _ := orcaTask(t,
			orcaSpec{name: "bare", kind: "git"},
			orcaSpec{name: "gone", kind: "git", noRepo: true},
		)
		out, warns := importYAML(t, task)
		if strings.Count(out, `remote: ""`) != 2 || len(warns) != 2 {
			t.Fatalf("warnings %v\n%s", warns, out)
		}
		if !strings.Contains(warns[0], "bare") || !strings.Contains(warns[1], "gone") {
			t.Errorf("warnings do not name the members: %v", warns)
		}
	})
	t.Run("git absent from PATH gives an empty remote", func(t *testing.T) {
		task, _ := orcaTask(t, orcaSpec{name: "app", kind: "git", origin: "https://example.com/acme/app.git"})
		t.Setenv("PATH", t.TempDir())
		out, warns := importYAML(t, task)
		if !strings.Contains(out, `remote: ""`) || len(warns) != 1 {
			t.Fatalf("warnings %v\n%s", warns, out)
		}
	})
	t.Run("a stale checkoutPath keeps the remote", func(t *testing.T) {
		task, _ := orcaTask(t, orcaSpec{name: "sdd", kind: "git", origin: "https://example.com/acme/sdd.git"})
		out, warns := importYAML(t, task)
		if !strings.Contains(out, "https://example.com/acme/sdd.git") || len(warns) != 0 {
			t.Fatalf("warnings %v\n%s", warns, out)
		}
	})
}

// S11: no file, bad JSON, no members.
func TestOrcaImportErrors(t *testing.T) {
	empty := t.TempDir()
	if _, _, err := ImportOrcaTaskFolder(empty); err == nil || !strings.Contains(err.Error(), empty) {
		t.Errorf("no file: err = %v, want one naming %s", err, empty)
	}
	for name, body := range map[string]string{"not json": "{nope", "no members": `{"id":"x"}`, "members not a list": `{"members": 3}`} {
		dir := t.TempDir()
		file := filepath.Join(dir, ".orca-task-folder.json")
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ImportOrcaTaskFolder(dir); err == nil || !strings.Contains(err.Error(), file) {
			t.Errorf("%s: err = %v, want one naming %s", name, err, file)
		}
	}
}

// S13: same bytes twice, one run from a member's subfolder.
func TestOrcaImportStable(t *testing.T) {
	task, _ := orcaTask(t,
		orcaSpec{name: "api", kind: "git", origin: "https://example.com/acme/api.git"},
		orcaSpec{name: "notes", kind: "folder"},
	)
	sub := filepath.Join(task, "api", "src", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	a, _ := importYAML(t, task)
	b, _ := importYAML(t, sub)
	if a != b || a == "" {
		t.Fatalf("outputs differ:\n%s\n---\n%s", a, b)
	}
}

// S14, S15: --out checks.
func TestOrcaImportOut(t *testing.T) {
	task, sources := orcaTask(t, orcaSpec{name: "api", kind: "git", origin: "https://example.com/acme/api.git"})
	imp, _, err := ImportOrcaTaskFolder(task)
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := OutsideOrcaFolder(imp, filepath.Join(outside, "m.yaml")); err != nil {
		t.Fatalf("a file outside the folders was refused: %v", err)
	}
	for _, bad := range []string{
		filepath.Join(task, "m.yaml"),
		filepath.Join(task, "api", "m.yaml"),
		filepath.Join(sources[0], "m.yaml"),
		filepath.Join(sources[0], "sub", "m.yaml"),
	} {
		if err := OutsideOrcaFolder(imp, bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	// a link into the task folder does not get round the check
	link := filepath.Join(outside, "link")
	if err := os.Symlink(task, link); err == nil {
		if err := OutsideOrcaFolder(imp, filepath.Join(link, "m.yaml")); err == nil {
			t.Error("a path through a symlink into the task folder was accepted")
		}
	}

	file := filepath.Join(outside, "m.yaml")
	data := []byte("repos: []\n")
	if err := WriteOrcaImport(file, data, false); err != nil {
		t.Fatal(err)
	}
	if err := WriteOrcaImport(file, []byte("other\n"), false); err == nil {
		t.Error("an existing file was overwritten without force")
	}
	if got, _ := os.ReadFile(file); string(got) != string(data) {
		t.Errorf("file changed: %q", got)
	}
	if err := WriteOrcaImport(file, []byte("other\n"), true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != "other\n" {
		t.Errorf("force did not replace: %q", got)
	}
	// a failing write leaves nothing behind
	missing := filepath.Join(outside, "no", "such", "m.yaml")
	if err := WriteOrcaImport(missing, data, false); err == nil {
		t.Error("write into a missing folder succeeded")
	}
	entries, _ := os.ReadDir(outside)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Errorf("left %s behind", e.Name())
		}
	}
}
