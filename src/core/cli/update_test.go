package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/install"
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
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude"))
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
	if _, _, err := run(t, "update", "--check", stale); err == nil {
		t.Fatal("--check with a directory accepted")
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

// update-list-no-skills-label S1, S3: a project that holds none of the sdd
// skills is listed as global, never behind or current, next to one that has
// them, and --list still writes nothing.
func TestUpdateListNoSkills(t *testing.T) {
	projectsFile(t)
	a := staleProject(t, true)
	bare := qrtx.CanonicalPath(t.TempDir())
	if err := os.WriteFile(filepath.Join(bare, ".sdd.yaml"), []byte("project: p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := qrtx.RememberProject(bare); err != nil {
		t.Fatal(err)
	}
	beforeA, beforeBare := tree(t, a), tree(t, bare)
	release(t, "v0.12.0")
	out, _, err := run(t, "update", "--list")
	if err != nil || !strings.Contains(out, bare+" - global\n") || strings.Contains(out, bare+" - behind") || strings.Contains(out, bare+" - current") {
		t.Fatalf("%v %q", err, out)
	}
	if !strings.Contains(out, a+" v0.1.0 behind\n") {
		t.Fatalf("the project with skills lost its label: %q", out)
	}
	// A leftover stamp file with no skill folder still prints the dash.
	stampOnly := qrtx.CanonicalPath(t.TempDir())
	if err := os.MkdirAll(filepath.Join(stampOnly, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stampOnly, ".claude", "skills", skills.StampFile), []byte(`{"version":"v0.1.0","skills":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := qrtx.RememberProject(stampOnly); err != nil {
		t.Fatal(err)
	}
	// A remembered folder that is gone is not a project on the global skills.
	gone := qrtx.CanonicalPath(t.TempDir())
	if err := qrtx.RememberProject(gone); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	out, _, err = run(t, "update", "--list")
	if err != nil || !strings.Contains(out, stampOnly+" - global\n") || strings.Contains(out, gone+" - global") || !strings.Contains(out, gone+" - behind\n") {
		t.Fatalf("%v %q", err, out)
	}
	if !reflect.DeepEqual(beforeA, tree(t, a)) || !reflect.DeepEqual(beforeBare, tree(t, bare)) {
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
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude")) // empty: no install to refresh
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
	binary := fakeBinary(t, qrtx.SelfUpdateResult{Old: "v0.11.0", New: "v0.12.0", Available: true}, nil)
	out, _, err := run(t, "update", "--all", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if len(*binary) != 1 || !(*binary)[0].Check {
		t.Fatalf("a dry run must only look the release up: %+v", *binary)
	}
	for _, want := range []string{"qrtx: would update v0.11.0 -> v0.12.0", "global install: none in", "would update", "would keep", "would set option pr_mode", "would run: qrtx plugin update", gone + ": gone (would be removed from the list)"} {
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

// fakeBinary replaces the binary step with a fixed answer for one test.
func fakeBinary(t *testing.T, res qrtx.SelfUpdateResult, err error) *[]qrtx.SelfUpdateOpts {
	t.Helper()
	var calls []qrtx.SelfUpdateOpts
	prev := updateBinary
	updateBinary = func(_ io.Writer, o qrtx.SelfUpdateOpts) (qrtx.SelfUpdateResult, error) {
		calls = append(calls, o)
		return res, err
	}
	t.Cleanup(func() { updateBinary = prev })
	return &calls
}

type handOverCall struct {
	exe  string
	args []string
}

// fakeHandOver replaces handOver with fn for one test and records its calls.
func fakeHandOver(t *testing.T, fn func() error) *[]handOverCall {
	t.Helper()
	var calls []handOverCall
	prev := handOver
	handOver = func(exe string, args []string, _, _ io.Writer) error {
		calls = append(calls, handOverCall{exe, args})
		return fn()
	}
	t.Cleanup(func() { handOver = prev })
	return &calls
}

// fakePlugins replaces the plugin step with one that prints a line.
func fakePlugins(t *testing.T) *int {
	t.Helper()
	calls := 0
	prev := updatePlugins
	updatePlugins = func(_ string, w io.Writer) error { calls++; _, _ = io.WriteString(w, "plugins: done\n"); return nil }
	t.Cleanup(func() { updatePlugins = prev })
	return &calls
}

// S1, S3, S4, S5: the lines come in the order qrtx, global install, project,
// plugins; a skip exits 0 and a failure exits non-zero, and neither stops the
// later steps; an up-to-date binary starts no other binary.
func TestUpdateBinaryStep(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude")) // empty: no install to refresh
	plugins := fakePlugins(t)
	root := staleProject(t, false)

	fakeBinary(t, qrtx.SelfUpdateResult{Old: "v0.12.0", New: "v0.12.0"}, nil)
	out, _, err := run(t, "update", "--no-prompt", root)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	order := []string{"qrtx v0.12.0 is up to date", "global install: none in", root + ": updated", "plugins: done"}
	last := -1
	for _, want := range order {
		i := strings.Index(out, want)
		if i < 0 || i < last {
			t.Fatalf("%q missing or out of order in:\n%s", want, out)
		}
		last = i
	}

	fakeBinary(t, qrtx.SelfUpdateResult{}, notUpdatableErr("this qrtx is a build that is not a release (devel)"))
	out, _, err = run(t, "update", "--no-prompt", root)
	if err != nil || !strings.Contains(out, "qrtx: not updated, this qrtx is a build that is not a release (devel)\n") || !strings.Contains(out, "plugins: done") {
		t.Fatalf("skip: %v\n%s", err, out)
	}

	before := *plugins
	fakeBinary(t, qrtx.SelfUpdateResult{Manual: "go install x@v1"}, errors.New("could not find the latest release: nonet"))
	out, _, err = run(t, "update", "--no-prompt", root)
	if err == nil || !strings.Contains(out, "qrtx: failed: could not find the latest release: nonet") || *plugins != before+1 || !strings.Contains(out, "global install:") {
		t.Fatalf("failure: %v\n%s", err, out)
	}

	calls := fakeBinary(t, qrtx.SelfUpdateResult{}, nil)
	if _, _, err := run(t, "update", "--no-prompt", "--no-binary", root); err != nil || len(*calls) != 0 {
		t.Fatalf("--no-binary ran the binary step: %v %v", err, *calls)
	}
}

// notUpdatableErr builds an error that matches qrtx.ErrNotUpdatable, as the
// real step returns for a build it cannot replace.
func notUpdatableErr(reason string) error { return notUpdatable{reason} }

type notUpdatable struct{ reason string }

func (e notUpdatable) Error() string        { return e.reason }
func (e notUpdatable) Is(target error) bool { return target == qrtx.ErrNotUpdatable }

// S2: after a replace the new binary runs `update --no-binary` with the
// caller's arguments, the old process runs no later step, and the run fails
// exactly when the new binary did or could not start.
func TestUpdateHandsOver(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	plugins := fakePlugins(t)
	root := staleProject(t, false)
	fakeBinary(t, qrtx.SelfUpdateResult{Replaced: true, Old: "v0.11.0", New: "v0.12.0", Path: "/bin/qrtx"}, nil)

	calls := fakeHandOver(t, func() error { return nil })
	out, _, err := run(t, "update", "--no-prompt", "--no-plugins", root)
	if err != nil || len(*calls) != 1 {
		t.Fatalf("%v %v\n%s", err, *calls, out)
	}
	c := (*calls)[0]
	if c.exe != "/bin/qrtx" || !reflect.DeepEqual(c.args, []string{"update", "--no-binary", "--no-prompt", "--no-plugins", root}) {
		t.Fatalf("hand-over %+v", c)
	}
	if !strings.Contains(out, "qrtx updated v0.11.0 -> v0.12.0") || strings.Contains(out, "global install") || strings.Contains(out, root+":") || *plugins != 0 {
		t.Fatalf("the old process ran a later step:\n%s", out)
	}
	if skillText(t, root, "sdd-apply") != "old sdd-apply\n" {
		t.Fatal("the old process refreshed the project")
	}

	fakeHandOver(t, func() error { return &exec.ExitError{} })
	if _, _, err := run(t, "update", "--no-prompt", root); err == nil {
		t.Fatal("the new binary failed and update succeeded")
	}
	fakeHandOver(t, func() error { return errors.New("exec format error") })
	out, _, err = run(t, "update", "--no-prompt", root)
	if err == nil || !strings.Contains(out, "run: qrtx update --no-binary") {
		t.Fatalf("could not start: %v\n%s", err, out)
	}
}

// completeInstall installs qrtx into a fresh config dir the way `qrtx install`
// does, after writing settings with another tool's hooks.
func completeInstall(t *testing.T) string {
	t.Helper()
	cfg := installSetup(t)
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(settingsOrca), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "install", "--plan-writes"); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// syncHooks counts the qrtx sync hooks in a settings file.
func syncHooks(t *testing.T, cfg string) int {
	t.Helper()
	n := 0
	hooks, _ := readJSON(t, filepath.Join(cfg, "settings.json"))["hooks"].(map[string]any)
	for _, groups := range hooks {
		for _, g := range groups.([]any) {
			for _, h := range g.(map[string]any)["hooks"].([]any) {
				if strings.Contains(h.(map[string]any)["command"].(string), "qrtx sync ") {
					n++
				}
			}
		}
	}
	return n
}

// S6, S7, S15: a complete install with seven of eight hooks gets eight, keeps
// plan_writes and every other tool's hooks, and a second run is unchanged;
// every other config dir stays byte-identical; a temporary build is a skip; a
// settings.json that is not valid JSON fails the step and not the others.
func TestUpdateGlobalInstall(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	plugins := fakePlugins(t)
	cfg := completeInstall(t)
	root := staleProject(t, false)

	m := readJSON(t, filepath.Join(cfg, "settings.json"))
	other := m["hooks"].(map[string]any)["PostToolUse"]
	if syncHooks(t, cfg) != 8 {
		t.Fatalf("installed %d sync hooks, want 8", syncHooks(t, cfg))
	}
	delete(m["hooks"].(map[string]any), "SessionEnd")
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if syncHooks(t, cfg) != 7 {
		t.Fatalf("setup left %d sync hooks, want 7", syncHooks(t, cfg))
	}

	out, _, err := run(t, "update", "--no-prompt", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: updated hooks") || !strings.Contains(out, "load the new hooks") {
		t.Fatalf("%v\n%s", err, out)
	}
	if syncHooks(t, cfg) != 8 {
		t.Fatalf("%d sync hooks after update, want 8", syncHooks(t, cfg))
	}
	if !reflect.DeepEqual(readJSON(t, filepath.Join(cfg, "settings.json"))["hooks"].(map[string]any)["PostToolUse"], other) {
		t.Fatal("another tool's hooks changed")
	}
	man := readJSON(t, filepath.Join(cfg, "qrtx-install.json"))
	if man["tools"].(map[string]any)["claude"].(map[string]any)["plan_writes"] != true {
		t.Fatalf("plan_writes lost: %v", man)
	}
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: unchanged") || strings.Contains(out, "load the new hooks") {
		t.Fatalf("second run: %v\n%s", err, out)
	}
	if *plugins != 2 {
		t.Fatalf("plugin step ran %d times, want 2", *plugins)
	}

	// --no-install leaves the step out.
	if out, _, _ := run(t, "update", "--no-prompt", "--no-binary", "--no-install", root); strings.Contains(out, "global install") {
		t.Fatalf("--no-install printed a line:\n%s", out)
	}

	// Dry run: says what it would do, writes nothing.
	m = readJSON(t, filepath.Join(cfg, "settings.json"))
	delete(m["hooks"].(map[string]any), "SessionEnd")
	raw, _ = json.Marshal(m)
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	snap := tree(t, cfg)
	out, _, err = run(t, "update", "--dry-run", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: would update hooks") || !reflect.DeepEqual(snap, tree(t, cfg)) {
		t.Fatalf("dry run: %v\n%s", err, out)
	}

	// An opted-out install is left alone; a manifest that is missing or lists
	// fewer parts, with every file whole, is adopted and recorded as complete.
	cfg = completeInstall(t)
	if _, _, err := run(t, "remove"); err != nil {
		t.Fatal(err)
	}
	snap = tree(t, cfg)
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: left alone") || !strings.Contains(out, "run: qrtx install to add it back") || !reflect.DeepEqual(snap, tree(t, cfg)) {
		t.Fatalf("opted out: %v\n%s", err, out)
	}
	adopt := func(name string, prepare func(cfg string)) {
		t.Helper()
		cfg := completeInstall(t)
		prepare(cfg)
		out, _, err := run(t, "update", "--no-prompt", "--no-binary", root)
		if err != nil || !strings.Contains(out, "recording the install found in") || !strings.Contains(out, "global install: updated manifest, checked") {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		claude := readJSON(t, filepath.Join(cfg, "qrtx-install.json"))["tools"].(map[string]any)["claude"].(map[string]any)
		if parts, _ := claude["parts"].([]any); len(parts) != 4 || claude["plan_writes"] != true {
			t.Fatalf("%s: manifest %v", name, claude)
		}
	}
	adopt("no manifest", func(cfg string) {
		if err := os.Remove(filepath.Join(cfg, "qrtx-install.json")); err != nil {
			t.Fatal(err)
		}
	})
	adopt("some parts", func(cfg string) {
		p := filepath.Join(cfg, "qrtx-install.json")
		man := readJSON(t, p)
		man["tools"].(map[string]any)["claude"].(map[string]any)["parts"] = []string{"skills", "hooks"}
		raw, _ := json.Marshal(man)
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	})

	// A temporary build (qrtx is not on PATH) is a skip with a reason.
	cfg = completeInstall(t)
	t.Setenv("PATH", t.TempDir())
	snap = tree(t, cfg)
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: not updated, this qrtx is a temporary build") || !reflect.DeepEqual(snap, tree(t, cfg)) {
		t.Fatalf("temporary build: %v\n%s", err, out)
	}

	// A settings.json that is not valid JSON fails the step; the others run.
	cfg = completeInstall(t)
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := *plugins
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	if err == nil || !strings.Contains(out, "global install: failed:") || !strings.Contains(out, root+":") || *plugins != before+1 {
		t.Fatalf("invalid settings: %v\n%s", err, out)
	}
}

// S1-S4 of update-runs-install-check: after the refresh `update` runs the
// check `install --check` runs; a pass says so on the line, a failed or
// unreadable check fails the step and not the later ones, and nothing is
// checked when the step is left alone, skipped or a dry run.
func TestUpdateInstallCheck(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	plugins := fakePlugins(t)
	cfg := completeInstall(t)
	root := staleProject(t, false)

	m := readJSON(t, filepath.Join(cfg, "settings.json"))
	delete(m["hooks"].(map[string]any), "SessionEnd")
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "update", "--no-prompt", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: updated hooks, checked (") {
		t.Fatalf("S1 first run: %v\n%s", err, out)
	}
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	if err != nil || !strings.Contains(out, "global install: unchanged, checked (") {
		t.Fatalf("S1 second run: %v\n%s", err, out)
	}
	if _, _, err := run(t, "install", "--check"); err != nil {
		t.Fatalf("install --check disagrees: %v", err)
	}

	calls := 0
	fake := func(items []install.Item, ok bool, err error) {
		prev := checkInstall
		checkInstall = func(install.Env) ([]install.Item, bool, error) { calls++; return items, ok, err }
		t.Cleanup(func() { checkInstall = prev })
	}

	before := *plugins
	fake([]install.Item{{Name: "skills", Action: "ok"}, {Name: "hooks", Action: "missing", Note: "4 of 6"}, {Name: "block", Action: "stale"}}, false, nil)
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	want := "global install: failed: still not whole after the update: hooks missing (4 of 6), block stale; run: qrtx install --check"
	if err == nil || !strings.Contains(out, want) || !strings.Contains(out, root+":") || *plugins != before+1 {
		t.Fatalf("S2: %v\n%s", err, out)
	}

	before = *plugins
	fake(nil, false, errors.New("settings.json: unreadable"))
	out, _, err = run(t, "update", "--no-prompt", "--no-binary", root)
	if err == nil || !strings.Contains(out, "global install: failed: settings.json: unreadable") || *plugins != before+1 {
		t.Fatalf("S3: %v\n%s", err, out)
	}

	// S4: left alone, temporary build and dry run never call the check.
	calls = 0
	snap := tree(t, cfg)
	if _, _, err := run(t, "update", "--dry-run", "--no-binary", root); err != nil || calls != 0 || !reflect.DeepEqual(snap, tree(t, cfg)) {
		t.Fatalf("S4 dry run: %v, %d calls", err, calls)
	}
	t.Setenv("PATH", t.TempDir())
	if out, _, err := run(t, "update", "--no-prompt", "--no-binary", root); err != nil || calls != 0 || !strings.Contains(out, "temporary build") || !reflect.DeepEqual(snap, tree(t, cfg)) {
		t.Fatalf("S4 temporary build: %v, %d calls\n%s", err, calls, out)
	}
	if err := os.Remove(filepath.Join(cfg, "qrtx-install.json")); err != nil {
		t.Fatal(err)
	}
	snap = tree(t, cfg)
	// No manifest, every part whole: adoption writes hook commands, so a
	// temporary build leaves it alone with its reason (D7).
	if out, _, err := run(t, "update", "--no-prompt", "--no-binary", root); err != nil || calls != 0 || !strings.Contains(out, "temporary build") || !reflect.DeepEqual(snap, tree(t, cfg)) {
		t.Fatalf("S4 adoption on a temporary build: %v, %d calls\n%s", err, calls, out)
	}
}

// S8: a bare update outside a project says there is nothing to refresh and
// succeeds; a directory named as an argument still fails.
func TestUpdateOutsideProject(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	fakePlugins(t)
	empty := qrtx.CanonicalPath(t.TempDir())
	t.Setenv(qrtx.EnvRepo, empty)
	out, _, err := run(t, "update", "--no-prompt", "--no-binary", "--no-install")
	if err != nil || !strings.Contains(out, "nothing to refresh") {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, _ := qrtx.Projects(); len(got) != 0 {
		t.Fatalf("remembered %v", got)
	}
	if _, _, err := run(t, "update", "--no-prompt", "--no-binary", "--no-install", empty); err == nil {
		t.Fatal("an explicit directory with no skills was not a failure")
	}
}

// S8: the directory whose .claude/skills is the global skills directory is no
// project: nothing is asked, no .sdd.yaml is written, it is not remembered.
func TestUpdateHomeDirectory(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	fakePlugins(t)
	home := qrtx.CanonicalPath(t.TempDir())
	cfg := filepath.Join(home, ".claude")
	if err := os.MkdirAll(filepath.Join(cfg, "skills", "sdd-propose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "skills", "sdd-propose", "SKILL.md"), []byte("global\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv(qrtx.EnvRepo, home)
	withTerminal(t, "") // a question would find no answer
	snap := tree(t, home)
	out, _, err := run(t, "update", "--no-binary", "--no-install")
	if err != nil || !strings.Contains(out, "not a project") {
		t.Fatalf("%v\n%s", err, out)
	}
	if !reflect.DeepEqual(snap, tree(t, home)) {
		t.Fatal("the home directory changed")
	}
	if _, err := os.Stat(filepath.Join(home, ".sdd.yaml")); err == nil {
		t.Fatal(".sdd.yaml written in the home directory")
	}
	if got, _ := qrtx.Projects(); len(got) != 0 {
		t.Fatalf("remembered %v", got)
	}
}

// home-not-remembered S1, S2, S3, S5, S6: a remembered root whose .claude/skills
// is the global skills directory is no project in any mode and leaves the list.
func TestUpdateHomeRemembered(t *testing.T) {
	const why = ": not a project (its .claude is the global Claude Code config dir)"
	setup := func(t *testing.T) (home, proj string) {
		projectsFile(t)
		release(t, "v0.12.0")
		fakePlugins(t)
		home, proj = staleProject(t, true), staleProject(t, true)
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
		withTerminal(t, "") // a question would find no answer
		return home, proj
	}
	list := func(t *testing.T) []string {
		got, err := qrtx.Projects()
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	t.Run("all", func(t *testing.T) {
		home, proj := setup(t)
		snap := tree(t, home)
		out, _, err := run(t, "update", "--all", "--no-prompt", "--no-binary", "--no-install")
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if n := strings.Count(out, home+why+"; removed from the list"); n != 1 {
			t.Fatalf("removed line printed %d times:\n%s", n, out)
		}
		if !strings.Contains(out, proj+": updated 3") || strings.Contains(out, home+": updated") {
			t.Fatalf("wrong project lines:\n%s", out)
		}
		if !reflect.DeepEqual(snap, tree(t, home)) {
			t.Fatal("the home directory changed")
		}
		if got := list(t); !reflect.DeepEqual(got, []string{proj}) {
			t.Fatalf("list = %v", got)
		}
	})

	t.Run("dry run", func(t *testing.T) {
		home, _ := setup(t)
		snap := tree(t, home)
		out, _, err := run(t, "update", "--all", "--dry-run", "--no-binary", "--no-install")
		if err != nil || !strings.Contains(out, home+why+"; would be removed from the list") {
			t.Fatalf("%v\n%s", err, out)
		}
		if strings.Contains(out, home+": would update") {
			t.Fatalf("the home directory was treated as a project:\n%s", out)
		}
		if !reflect.DeepEqual(snap, tree(t, home)) {
			t.Fatal("the home directory changed")
		}
		if got := list(t); len(got) != 2 {
			t.Fatalf("list = %v", got)
		}
	})

	t.Run("bare run elsewhere", func(t *testing.T) {
		home, proj := setup(t)
		t.Setenv(qrtx.EnvRepo, proj)
		out, _, err := run(t, "update", "--no-prompt", "--no-binary", "--no-install")
		if err != nil || !strings.Contains(out, home+why+"; removed from the list") {
			t.Fatalf("%v\n%s", err, out)
		}
		if strings.Contains(out, "older sdd skills") {
			t.Fatalf("the home directory was counted as behind:\n%s", out)
		}
		if got := list(t); !reflect.DeepEqual(got, []string{proj}) {
			t.Fatalf("list = %v", got)
		}
	})

	t.Run("named", func(t *testing.T) {
		home, proj := setup(t)
		snap := tree(t, home)
		out, _, err := run(t, "update", home, "--no-prompt", "--no-binary", "--no-install")
		if err == nil || !strings.Contains(out, home+": failed"+why) {
			t.Fatalf("%v\n%s", err, out)
		}
		if !reflect.DeepEqual(snap, tree(t, home)) {
			t.Fatal("the home directory changed")
		}
		if got := list(t); !reflect.DeepEqual(got, []string{proj}) {
			t.Fatalf("list = %v", got)
		}
	})

	t.Run("config dir elsewhere", func(t *testing.T) {
		home, _ := setup(t)
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude"))
		out, _, err := run(t, "update", "--all", "--no-prompt", "--no-binary", "--no-install")
		if err != nil || !strings.Contains(out, home+": updated 3") || strings.Contains(out, "not a project") {
			t.Fatalf("%v\n%s", err, out)
		}
		if got := list(t); len(got) != 2 {
			t.Fatalf("list = %v", got)
		}
	})
}

// home-not-remembered S4: the remembering helper refuses the global skills root.
func TestRememberSkipsHome(t *testing.T) {
	projectsFile(t)
	home := qrtx.CanonicalPath(t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	var buf strings.Builder
	rememberProject(home, &buf)
	if got, _ := qrtx.Projects(); len(got) != 0 || buf.Len() != 0 {
		t.Fatalf("remembered %v, printed %q", got, buf.String())
	}
	other := qrtx.CanonicalPath(t.TempDir())
	rememberProject(other, &buf)
	if got, _ := qrtx.Projects(); !reflect.DeepEqual(got, []string{other}) {
		t.Fatalf("list = %v", got)
	}
}

// S9: other remembered projects that are behind are counted, not refreshed.
func TestUpdateBehindLine(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	fakePlugins(t)
	here := staleProject(t, true)
	a, b := staleProject(t, true), staleProject(t, true)
	t.Setenv(qrtx.EnvRepo, here)
	out, _, err := run(t, "update", "--no-prompt", "--no-binary", "--no-install")
	if err != nil || !strings.Contains(out, "2 other projects have older sdd skills; run: qrtx update --all") {
		t.Fatalf("%v\n%s", err, out)
	}
	if skillText(t, a, "sdd-apply") != "old sdd-apply\n" || skillText(t, b, "sdd-apply") != "old sdd-apply\n" {
		t.Fatal("another project was refreshed")
	}
	if out, _, _ := run(t, "update", "--no-prompt", "--no-binary", "--no-install", "--all"); strings.Contains(out, "older sdd skills") {
		t.Fatalf("--all still says projects are behind:\n%s", out)
	}
}

// S11, S13: --check only looks up the release; --auto installs the binary and
// chains the plugins and nothing else; neither hands over; each refuses a
// directory, --all, --list and --dry-run.
func TestUpdateCheckAndAuto(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	fakePlugins(t)
	root := staleProject(t, false)
	t.Setenv(qrtx.EnvRepo, root)
	handed := fakeHandOver(t, func() error { return nil })
	snap := tree(t, root)

	calls := fakeBinary(t, qrtx.SelfUpdateResult{Replaced: true, Old: "v0.11.0", New: "v0.12.0", Path: "/bin/qrtx"}, nil)
	out, _, err := run(t, "update", "--check", "--quiet")
	if err != nil || out != "" || len(*calls) != 1 || !(*calls)[0].Check || !(*calls)[0].Quiet || (*calls)[0].Chain {
		t.Fatalf("--check: %v %q %+v", err, out, *calls)
	}
	out, _, err = run(t, "update", "--auto", "--quiet")
	if err != nil || out != "" || len(*calls) != 2 || (*calls)[1].Check || !(*calls)[1].Chain {
		t.Fatalf("--auto: %v %q %+v", err, out, *calls)
	}
	if len(*handed) != 0 || !reflect.DeepEqual(snap, tree(t, root)) {
		t.Fatal("--check or --auto handed over or wrote into the project")
	}
	if got, _ := qrtx.Projects(); len(got) != 0 {
		t.Fatalf("remembered %v", got)
	}

	fakeBinary(t, qrtx.SelfUpdateResult{}, notUpdatableErr("not a release"))
	if out, _, err := run(t, "update", "--check"); err != nil || !strings.Contains(out, "qrtx: not updated, not a release") {
		t.Fatalf("skip: %v %q", err, out)
	}
	if out, _, err := run(t, "update", "--check", "--quiet"); err != nil || out != "" {
		t.Fatalf("quiet skip: %v %q", err, out)
	}
	fakeBinary(t, qrtx.SelfUpdateResult{}, errors.New("nonet"))
	if out, _, err := run(t, "update", "--check"); err == nil || !strings.Contains(out, "qrtx: failed: nonet") {
		t.Fatalf("failure: %v %q", err, out)
	}

	for _, bad := range [][]string{
		{"--check", root}, {"--auto", root}, {"--check", "--all"}, {"--auto", "--all"},
		{"--check", "--list"}, {"--auto", "--list"}, {"--check", "--dry-run"}, {"--auto", "--dry-run"},
		{"--check", "--auto"}, {"--quiet"}, {"--quiet", root},
	} {
		if out, _, err := run(t, append([]string{"update"}, bad...)...); err == nil {
			t.Fatalf("update %v accepted:\n%s", bad, out)
		}
	}
}

// S16: update is not a command that prints the "run qrtx install" notice
// before its steps.
func TestUpdateNoHealNotice(t *testing.T) {
	cfg := completeInstall(t)
	m := readJSON(t, filepath.Join(cfg, "settings.json"))
	delete(m["hooks"].(map[string]any), "SessionEnd")
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	maintainHeal([]string{"update", "--no-binary"}, &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("notice before update: %q", stderr.String())
	}
	maintainHeal([]string{"change", "list"}, &stderr)
	if stderr.Len() == 0 {
		t.Skipf("%s: the notice does not fire in this setup (once a day), so the check above proves nothing", runtime.GOOS)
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

// stampOld makes the global skill name an untouched copy of an older bundle:
// the file holds old text and the stamp holds its hash.
func stampOld(t *testing.T, cfg, name string) {
	t.Helper()
	body := []byte("old " + name + "\n")
	if err := os.WriteFile(filepath.Join(cfg, "skills", name, "SKILL.md"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(cfg, "skills", skills.StampFile)
	st := readJSON(t, p)
	st["skills"].(map[string]any)[name] = sha(body)
	raw, _ := json.Marshal(st)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// setParts rewrites the parts the manifest lists.
func setParts(t *testing.T, cfg string, parts ...string) {
	t.Helper()
	p := filepath.Join(cfg, "qrtx-install.json")
	man := readJSON(t, p)
	man["tools"].(map[string]any)["claude"].(map[string]any)["parts"] = parts
	raw, _ := json.Marshal(man)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// dropSyncHooks removes every qrtx sync hook and keeps another tool's.
func dropSyncHooks(t *testing.T, cfg string) {
	t.Helper()
	p := filepath.Join(cfg, "settings.json")
	m := readJSON(t, p)
	hooks := m["hooks"].(map[string]any)
	for ev, groups := range hooks {
		var keep []any
		for _, g := range groups.([]any) {
			if !strings.Contains(fmt.Sprint(g), "qrtx sync ") {
				keep = append(keep, g)
			}
		}
		if len(keep) == 0 {
			delete(hooks, ev)
		} else {
			hooks[ev] = keep
		}
	}
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// S1-S13 of update-partial-install: what update does with a global install
// that is complete, whole on disk, partial, empty or opted out.
func TestUpdatePartialInstall(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	plugins := fakePlugins(t)
	root := staleProject(t, false)
	update := func(t *testing.T, extra ...string) (string, error) {
		t.Helper()
		out, _, err := run(t, append([]string{"update", "--no-binary"}, append(extra, root)...)...)
		return out, err
	}
	same := func(t *testing.T, cfg string, snap map[string]string) {
		t.Helper()
		if !reflect.DeepEqual(snap, tree(t, cfg)) {
			t.Fatalf("the config dir changed")
		}
	}
	read := func(t *testing.T, p string) string {
		t.Helper()
		b, _ := os.ReadFile(p)
		return string(b)
	}
	// partialS6 is the state of S6: hooks and skills listed, no CLAUDE.md block,
	// sdd-apply an untouched older copy.
	partialS6 := func(t *testing.T) string {
		cfg := completeInstall(t)
		setParts(t, cfg, "hooks", "skills")
		if err := os.Remove(filepath.Join(cfg, "CLAUDE.md")); err != nil {
			t.Fatal(err)
		}
		stampOld(t, cfg, "sdd-apply")
		return cfg
	}
	hooksOnly := func(t *testing.T) string {
		cfg := installSetup(t)
		if _, _, err := run(t, "skills", "install", "--hooks", "--global"); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	s1 := func(t *testing.T) string {
		cfg := completeInstall(t)
		if err := os.RemoveAll(filepath.Join(cfg, "skills", "sdd-archive")); err != nil {
			t.Fatal(err)
		}
		dropSyncHooks(t, cfg)
		return cfg
	}
	s2 := func(t *testing.T) string {
		cfg := completeInstall(t)
		if err := os.Remove(filepath.Join(cfg, "qrtx-install.json")); err != nil {
			t.Fatal(err)
		}
		return cfg
	}

	t.Run("S1 restored line", func(t *testing.T) {
		cfg := s1(t)
		out, err := update(t, "--no-prompt")
		_, want, _ := skills.CountSyncHooks(filepath.Join(cfg, "settings.json"))
		if err != nil || !strings.Contains(out, fmt.Sprintf("global install: updated skills, hooks, checked (%s)\nglobal install: restored skill sdd-archive, %d of %d sync hooks\n", cfg, want, want)) {
			t.Fatalf("%v\n%s", err, out)
		}
		if _, _, err := run(t, "install", "--check"); err != nil {
			t.Fatalf("install --check after update: %v", err)
		}
	})
	t.Run("S2 adopted without a manifest", func(t *testing.T) {
		cfg := s2(t)
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "global install: no manifest held all four parts; recording the install found in "+cfg+"\nglobal install: updated manifest, checked ("+cfg+")") {
			t.Fatalf("%v\n%s", err, out)
		}
		claude := readJSON(t, filepath.Join(cfg, "qrtx-install.json"))["tools"].(map[string]any)["claude"].(map[string]any)
		if parts, _ := claude["parts"].([]any); len(parts) != 4 {
			t.Fatalf("manifest %v", claude)
		}
		out, err = update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "global install: unchanged, checked ("+cfg+")\n") || strings.Contains(out, "recording") {
			t.Fatalf("second run: %v\n%s", err, out)
		}
	})
	t.Run("S3 subset manifest keeps plan_writes", func(t *testing.T) {
		cfg := completeInstall(t)
		setParts(t, cfg, "hooks", "skills")
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "recording the install found in") {
			t.Fatalf("%v\n%s", err, out)
		}
		claude := readJSON(t, filepath.Join(cfg, "qrtx-install.json"))["tools"].(map[string]any)["claude"].(map[string]any)
		if parts, _ := claude["parts"].([]any); len(parts) != 4 || claude["plan_writes"] != true {
			t.Fatalf("manifest %v", claude)
		}
	})
	t.Run("S4 hooks only", func(t *testing.T) {
		cfg := hooksOnly(t)
		snap := tree(t, cfg)
		out, err := update(t, "--no-prompt")
		want := "global install: partial in " + cfg + ": has hooks; missing CLAUDE.md block, permission rules, skills; run: qrtx install\n"
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("%v\n%s", err, out)
		}
		same(t, cfg, snap)
	})
	t.Run("S5 a held skill that is gone stays gone", func(t *testing.T) {
		cfg := completeInstall(t)
		setParts(t, cfg, "hooks", "skills")
		if err := os.RemoveAll(filepath.Join(cfg, "skills", "sdd-archive")); err != nil {
			t.Fatal(err)
		}
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "; missing skill sdd-archive; run: qrtx install") {
			t.Fatalf("%v\n%s", err, out)
		}
		if _, err := os.Stat(filepath.Join(cfg, "skills", "sdd-archive")); err == nil {
			t.Fatal("sdd-archive was recreated")
		}
	})
	t.Run("S6 stale held skill refreshed", func(t *testing.T) {
		cfg := partialS6(t)
		snap := tree(t, cfg)
		out, err := update(t, "--no-prompt")
		want := "global install: partial in " + cfg + ": has hooks, permissions, skills; refreshed skill sdd-apply; missing CLAUDE.md block; run: qrtx install\n"
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("%v\n%s", err, out)
		}
		bundled, _ := skills.Read("sdd-apply")
		if read(t, filepath.Join(cfg, "skills", "sdd-apply", "SKILL.md")) != string(bundled) {
			t.Fatal("sdd-apply not refreshed")
		}
		after := tree(t, cfg)
		for _, name := range []string{"settings.json", "qrtx-install.json"} {
			p := filepath.Join(cfg, name)
			if after[p] != snap[p] {
				t.Fatalf("%s changed", name)
			}
		}
		if _, ok := after[filepath.Join(cfg, "CLAUDE.md")]; ok {
			t.Fatal("CLAUDE.md was written")
		}
		check, _, _ := run(t, "install", "--check")
		if !strings.Contains(check, "ok "+filepath.Join(cfg, "skills", "sdd-apply", "SKILL.md")) {
			t.Fatalf("sdd-apply not ok:\n%s", check)
		}
	})
	t.Run("S7 skills only", func(t *testing.T) {
		cfg := completeInstall(t)
		for _, f := range []string{"settings.json", "CLAUDE.md", "qrtx-install.json"} {
			if err := os.Remove(filepath.Join(cfg, f)); err != nil {
				t.Fatal(err)
			}
		}
		stampOld(t, cfg, "sdd-apply")
		edited := filepath.Join(cfg, "skills", "sdd-propose", "SKILL.md")
		if err := os.WriteFile(edited, []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "has skills; refreshed skill sdd-apply; missing CLAUDE.md block, sync hooks, permission rules; run: qrtx install") {
			t.Fatalf("%v\n%s", err, out)
		}
		bundled, _ := skills.Read("sdd-apply")
		if read(t, filepath.Join(cfg, "skills", "sdd-apply", "SKILL.md")) != string(bundled) || read(t, edited) != "mine\n" {
			t.Fatal("the stale skill was not refreshed, or the edited one changed")
		}
		for _, f := range []string{"settings.json", "CLAUDE.md", "qrtx-install.json"} {
			if _, err := os.Stat(filepath.Join(cfg, f)); err == nil {
				t.Fatalf("%s was created", f)
			}
		}
	})
	t.Run("S8 opted out", func(t *testing.T) {
		cfg := completeInstall(t)
		if _, _, err := run(t, "remove"); err != nil {
			t.Fatal(err)
		}
		snap := tree(t, cfg)
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "global install: left alone, qrtx was removed from "+cfg+" with qrtx remove; run: qrtx install to add it back\n") {
			t.Fatalf("%v\n%s", err, out)
		}
		same(t, cfg, snap)
	})
	t.Run("S9 another tool's settings only", func(t *testing.T) {
		cfg := installSetup(t)
		if err := os.MkdirAll(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(settingsOrca), 0o644); err != nil {
			t.Fatal(err)
		}
		snap := tree(t, cfg)
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "global install: none in "+cfg+"; run: qrtx install\n") {
			t.Fatalf("%v\n%s", err, out)
		}
		same(t, cfg, snap)
	})
	t.Run("invalid settings.json on a non-complete install exits 0", func(t *testing.T) {
		optedOut := func(t *testing.T) string {
			cfg := completeInstall(t)
			if _, _, err := run(t, "remove"); err != nil {
				t.Fatal(err)
			}
			return cfg
		}
		skillsOnly := func(t *testing.T) string {
			cfg := completeInstall(t)
			if err := os.Remove(filepath.Join(cfg, "qrtx-install.json")); err != nil {
				t.Fatal(err)
			}
			return cfg
		}
		for _, c := range []struct {
			name  string
			setup func(*testing.T) string
			want  string
		}{
			{"opted out", optedOut, "global install: left alone, qrtx was removed from "},
			{"skills only", skillsOnly, "global install: left alone, cannot read the install in "},
		} {
			t.Run(c.name, func(t *testing.T) {
				cfg := c.setup(t)
				if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte("{bad"), 0o644); err != nil {
					t.Fatal(err)
				}
				snap := tree(t, cfg)
				out, err := update(t, "--no-prompt")
				if err != nil || !strings.Contains(out, c.want) || strings.Contains(out, "global install: failed") {
					t.Fatalf("%v\n%s", err, out)
				}
				same(t, cfg, snap)
			})
		}
	})
	t.Run("S10 dry run writes nothing", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			setup func(*testing.T) string
			want  string
		}{
			{"S1", s1, "global install: would update"},
			{"S2", s2, "would record the install found in"},
			{"S4", hooksOnly, "global install: partial in"},
			{"S6", partialS6, "refreshed skill sdd-apply"},
		} {
			cfg := c.setup(t)
			snap := tree(t, cfg)
			out, err := update(t, "--dry-run")
			want := c.want
			if c.name == "S6" {
				want = "would refresh skill sdd-apply"
			}
			if err != nil || !strings.Contains(out, want) {
				t.Fatalf("%s: %v\n%s", c.name, err, out)
			}
			same(t, cfg, snap)
		}
	})
	t.Run("S11 a failed refresh fails the step only", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root writes a read-only file")
		}
		cfg := partialS6(t)
		if err := os.Chmod(filepath.Join(cfg, "skills", "sdd-apply", "SKILL.md"), 0o444); err != nil {
			t.Fatal(err)
		}
		before := *plugins
		out, err := update(t, "--no-prompt")
		if err == nil || !strings.Contains(out, "global install: failed: ") || !strings.Contains(out, root+":") || *plugins != before+1 {
			t.Fatalf("%v\n%s", err, out)
		}
	})
	t.Run("S13 a healthy install prints one unchanged line", func(t *testing.T) {
		cfg := completeInstall(t)
		if _, err := update(t, "--no-prompt"); err != nil {
			t.Fatal(err)
		}
		snap := tree(t, cfg)
		out, err := update(t, "--no-prompt")
		if err != nil || !strings.Contains(out, "global install: unchanged, checked ("+cfg+")\n") {
			t.Fatalf("%v\n%s", err, out)
		}
		for _, bad := range []string{"restored", "partial", "recording"} {
			if strings.Contains(out, bad) {
				t.Fatalf("unexpected %q:\n%s", bad, out)
			}
		}
		same(t, cfg, snap)
	})
}
