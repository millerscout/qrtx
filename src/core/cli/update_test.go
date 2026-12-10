package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
)

func sha(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// staleProject is a project whose skills are an old, untouched copy that an
// older qrtx stamped, with a .sdd.yaml that sets no option. It is remembered
// in the projects file when remember is set.
func staleProject(t *testing.T, remember bool) string {
	t.Helper()
	root := qrtx.CanonicalPath(t.TempDir())
	if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("project: p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".claude", "skills")
	st := map[string]any{"version": "v0.1.0", "skills": map[string]string{}}
	for _, name := range skills.Names {
		body := []byte("old " + name + "\n")
		p := filepath.Join(dir, name, "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
		st["skills"].(map[string]string)[name] = sha(body)
	}
	raw, _ := json.Marshal(st)
	if err := os.WriteFile(filepath.Join(dir, skills.StampFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if remember {
		if err := qrtx.RememberProject(root); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func projectsFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "projects.json")
	t.Setenv("QRTX_PROJECTS_FILE", p)
	return p
}

func release(t *testing.T, v string) {
	t.Helper()
	prev := runningVersion
	runningVersion = func() string { return v }
	t.Cleanup(func() { runningVersion = prev })
}

func skillText(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, ".claude", "skills", name, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// S1, S4: update --all brings each remembered project up to date, reports one
// that is gone and drops it from the list.
func TestUpdateAllSummaryAndGone(t *testing.T) {
	file := projectsFile(t)
	release(t, "v0.12.0")
	a, b, c := staleProject(t, true), staleProject(t, true), staleProject(t, true)
	if err := os.RemoveAll(b); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "update", "--all", "--no-prompt", "--no-plugins")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, root := range []string{a, c} {
		want := root + ": updated 3, unchanged 0, kept 0, options set 0, unset 2"
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
		bundled, _ := skills.Read("sdd-apply")
		if skillText(t, root, "sdd-apply") != string(bundled) {
			t.Fatalf("%s: skill not updated", root)
		}
	}
	if !strings.Contains(out, b+": gone (removed from the list)") {
		t.Fatalf("no gone line:\n%s", out)
	}
	got, _ := qrtx.Projects()
	if !reflect.DeepEqual(got, sorted(a, c)) {
		t.Fatalf("list = %v", got)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	// Nothing was committed or staged anywhere: no git run, so no .git appears.
	if _, err := os.Stat(filepath.Join(a, ".git")); !os.IsNotExist(err) {
		t.Fatalf("update touched git: %v", err)
	}
	if !strings.Contains(out, "changed files are uncommitted; review with git status") {
		t.Fatalf("no review hint:\n%s", out)
	}
}

func sorted(a, b string) []string {
	if a > b {
		a, b = b, a
	}
	return []string{a, b}
}

// S3: an edited skill is kept and counted, and the file is not touched.
func TestUpdateKeepsEditedSkill(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	root := staleProject(t, false)
	p := filepath.Join(root, ".claude", "skills", "sdd-apply", "SKILL.md")
	if err := os.WriteFile(p, []byte("my local rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "update", "--no-prompt", "--no-plugins", root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, root+": updated 2, unchanged 0, kept 1,") || !strings.Contains(out, "(local edits; kept)") {
		t.Fatalf("%s", out)
	}
	if skillText(t, root, "sdd-apply") != "my local rule\n" {
		t.Fatal("edited skill was changed")
	}
}

// S5: one project that cannot be written does not stop the others, and the exit
// code is non-zero.
func TestUpdateContinuesAfterFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write a read-only file")
	}
	projectsFile(t)
	release(t, "v0.12.0")
	a, c := staleProject(t, true), staleProject(t, true)
	locked := filepath.Join(a, ".claude", "skills", "sdd-propose", "SKILL.md")
	if err := os.Chmod(locked, 0o444); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "update", "--all", "--no-prompt", "--no-plugins")
	if err == nil {
		t.Fatalf("expected a failure:\n%s", out)
	}
	if !strings.Contains(out, a+": failed:") {
		t.Fatalf("no failure line for %s:\n%s", a, out)
	}
	bundled, _ := skills.Read("sdd-apply")
	if skillText(t, c, "sdd-apply") != string(bundled) {
		t.Fatal("the other project was not updated")
	}
}

// S6: the plugins are updated once for all projects, skipped by --no-plugins,
// and skipped with a reason, without failing, on a build that is not a release.
func TestUpdatePluginsOnce(t *testing.T) {
	projectsFile(t)
	calls := 0
	prev := updatePlugins
	updatePlugins = func(string, io.Writer) error { calls++; return nil }
	t.Cleanup(func() { updatePlugins = prev })

	staleProject(t, true)
	staleProject(t, true)

	release(t, "v0.12.0")
	if _, _, err := run(t, "update", "--all", "--no-prompt"); err != nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
	if _, _, err := run(t, "update", "--all", "--no-prompt", "--no-plugins"); err != nil || calls != 1 {
		t.Fatalf("--no-plugins ran the update: calls = %d, err = %v", calls, err)
	}
	release(t, "(devel)")
	out, _, err := run(t, "update", "--all", "--no-prompt")
	if err != nil || calls != 1 || !strings.Contains(out, "not a release") {
		t.Fatalf("dev build: calls = %d, err = %v\n%s", calls, err, out)
	}
	out, _, err = run(t, "update", "--all", "--dry-run")
	if err != nil || !strings.Contains(out, "not a release") || strings.Contains(out, "would run: qrtx plugin update") {
		t.Fatalf("dry run on a dev build promised a step the real run skips: %v\n%s", err, out)
	}
}

// S7: init-time commands remember the project once; plain commands do not
// create the list.
func TestUpdateRemembers(t *testing.T) {
	file := projectsFile(t)
	root := qrtx.CanonicalPath(t.TempDir())
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "change", "list"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("a plain command wrote the list: %v", err)
	}
	if _, _, err := run(t, "skills", "install"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"skills", "refresh", "--no-prompt"}, {"update", "--no-prompt", "--no-plugins"}} {
		if _, _, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	got, _ := qrtx.Projects()
	if !reflect.DeepEqual(got, []string{root}) {
		t.Fatalf("list = %v, want [%s]", got, root)
	}
}

// S7: one project reached by two paths is one entry, and update does not run it twice.
func TestUpdateOneEntryPerProject(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	root := staleProject(t, false)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	for _, d := range []string{link, root} {
		if _, _, err := run(t, "update", "--no-prompt", "--no-plugins", d); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := qrtx.Projects(); !reflect.DeepEqual(got, []string{root}) {
		t.Fatalf("list = %v, want [%s]", got, root)
	}
	out, _, err := run(t, "update", "--no-prompt", "--no-plugins", link, root)
	if err != nil || strings.Count(out, "unchanged 3") != 1 {
		t.Fatalf("the project ran twice: %v\n%s", err, out)
	}
	if n := qrtx.ProjectsBehind(link, "v9.0.0"); n != 0 {
		t.Fatalf("the current project (by another path) was counted as another: %d", n)
	}
}

// S8: a missing list is an empty one; an invalid one is left alone and
// reported by update --all, and a writer command only notes it.
func TestUpdateListFileStates(t *testing.T) {
	file := projectsFile(t)
	out, _, err := run(t, "update", "--all")
	if err != nil || !strings.Contains(out, "no remembered projects") {
		t.Fatalf("missing: %v %q", err, out)
	}
	if err := os.WriteFile(file, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "update", "--all"); err == nil {
		t.Fatal("update --all accepted an invalid list")
	}
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	out, _, err = run(t, "skills", "install")
	if err != nil || !strings.Contains(out, "left as it was") {
		t.Fatalf("writer: %v %q", err, out)
	}
	if b, _ := os.ReadFile(file); string(b) != "{nope" {
		t.Fatalf("invalid list was changed: %q", b)
	}
}

// S11: update does not run git; S13: a directory with no sdd skills, and an
// unknown flag, fail without touching anything.
func TestUpdateRejectsBadInput(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	empty := t.TempDir()
	out, _, err := run(t, "update", "--no-plugins", empty)
	if err == nil || !strings.Contains(out, empty+": no sdd skills installed; run: qrtx init") {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, _ := qrtx.Projects(); len(got) != 0 {
		t.Fatalf("remembered a directory with no skills: %v", got)
	}
	stale := staleProject(t, false)
	if _, _, err := run(t, "update", "--bogus", stale); err == nil {
		t.Fatal("unknown flag accepted")
	}
	bundled, _ := skills.Read("sdd-apply")
	if skillText(t, stale, "sdd-apply") == string(bundled) {
		t.Fatal("a project was touched before the flag error")
	}
}

// S12, S17: --list shows each project's stamp and whether it is behind, and
// writes nothing; a dev build shows none as behind.
func TestUpdateList(t *testing.T) {
	projectsFile(t)
	a := staleProject(t, true)
	before := tree(t, a)
	release(t, "v0.12.0")
	out, _, err := run(t, "update", "--list")
	if err != nil || !strings.Contains(out, a+" v0.1.0 behind") {
		t.Fatalf("%v %q", err, out)
	}
	release(t, "(devel)")
	out, _, _ = run(t, "update", "--list")
	if !strings.Contains(out, a+" v0.1.0 current") {
		t.Fatalf("dev build: %q", out)
	}
	if !reflect.DeepEqual(before, tree(t, a)) {
		t.Fatal("--list changed files")
	}
}

func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			out[p] = sha(b)
		}
		return nil
	})
	return out
}

// S14: update is not a command that triggers the stale note or background checks.
func TestUpdateNoMaintenance(t *testing.T) {
	if !skipMaintenance([]string{"update", "--all"}) {
		t.Fatal("Maintain would run before `qrtx update`")
	}
}

// S15: a dry run writes nothing, asks nothing, and names what it would do.
func TestUpdateDryRun(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	calls := 0
	prev := updatePlugins
	updatePlugins = func(string, io.Writer) error { calls++; return nil }
	t.Cleanup(func() { updatePlugins = prev })

	stale := staleProject(t, true)
	edited := staleProject(t, true)
	if err := os.WriteFile(filepath.Join(edited, ".claude", "skills", "sdd-apply", "SKILL.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := staleProject(t, true)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	listFile := os.Getenv("QRTX_PROJECTS_FILE")
	before, listBefore := map[string]map[string]string{stale: tree(t, stale), edited: tree(t, edited)}, tree(t, filepath.Dir(listFile))
	withTerminal(t, "")
	out, _, err := run(t, "update", "--all", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"would update", "would keep", "would set option pr_mode", "would run: qrtx plugin update", gone + ": gone (would be removed from the list)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if calls != 0 {
		t.Fatal("dry run updated plugins")
	}
	for root, snap := range before {
		if !reflect.DeepEqual(snap, tree(t, root)) {
			t.Fatalf("%s changed", root)
		}
	}
	if !reflect.DeepEqual(listBefore, tree(t, filepath.Dir(listFile))) {
		t.Fatal("dry run changed the list")
	}
}

// S16: a skills directory that leads outside the project skips the project; a
// linked worktree is updated by name and remembered.
func TestUpdateSkillsDirOutsideAndWorktree(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	outside := staleProject(t, false) // owns the skills the link points at
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, ".claude", "skills"), filepath.Join(root, ".claude", "skills")); err != nil {
		t.Fatal(err)
	}
	before := tree(t, outside)
	out, _, err := run(t, "update", "--no-prompt", "--no-plugins", root)
	if err != nil || !strings.Contains(out, "skills directory resolves outside the project") {
		t.Fatalf("%v\n%s", err, out)
	}
	if !reflect.DeepEqual(before, tree(t, outside)) {
		t.Fatal("wrote outside the project")
	}

	wt := staleProject(t, false)
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "update", "--no-prompt", "--no-plugins", wt); err != nil {
		t.Fatal(err)
	}
	bundled, _ := skills.Read("sdd-apply")
	if skillText(t, wt, "sdd-apply") != string(bundled) {
		t.Fatal("worktree was not updated")
	}
	if got, _ := qrtx.Projects(); !reflect.DeepEqual(got, []string{wt}) {
		t.Fatalf("a linked worktree is remembered once: got %v, want [%s]", got, wt)
	}
}
