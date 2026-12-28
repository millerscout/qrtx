package qrtx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func gitT(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeT(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newGitRepoT(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	initRepoT(t, root)
	return root
}

// initRepoT makes root a repository with one commit on main.
func initRepoT(t *testing.T, root string) {
	t.Helper()
	gitT(t, root, "init", "-q", "-b", "main")
	writeT(t, root, "base.go", "package x\n")
	gitT(t, root, "add", ".")
	gitT(t, root, "commit", "-q", "-m", "base")
}

func TestTouchedFiles(t *testing.T) {
	root := newGitRepoT(t)
	gitT(t, root, "checkout", "-q", "-b", "feature")
	writeT(t, root, "committed.go", "package x\n")
	gitT(t, root, "add", ".")
	gitT(t, root, "commit", "-q", "-m", "c")
	writeT(t, root, "base.go", "package x\n// edited\n")
	writeT(t, root, "new/dir/untracked.go", "package y\n")

	want := []string{"base.go", "committed.go", "new/dir/untracked.go"}
	got, skip := touchedFiles(root)
	if skip != "" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v skip %q, want %v", got, skip, want)
	}

	// S1: a linked worktree on the same branch point finds the same kind of files.
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, root, "worktree", "add", "-q", "-b", "other", wt, "main")
	writeT(t, wt, "wt.go", "package w\n")
	got, skip = touchedFiles(wt)
	if skip != "" || !reflect.DeepEqual(got, []string{"wt.go"}) {
		t.Fatalf("worktree: got %v skip %q", got, skip)
	}

	// S2: on the default branch with a clean tree nothing is touched.
	clean := newGitRepoT(t)
	if got, skip := touchedFiles(clean); got != nil || !strings.Contains(skip, "no changes") {
		t.Fatalf("clean: got %v skip %q", got, skip)
	}

	// S9: not a repository, and no default branch.
	if got, skip := touchedFiles(t.TempDir()); got != nil || skip != "not a git repository" {
		t.Fatalf("non-git: got %v skip %q", got, skip)
	}
	noDef := t.TempDir()
	gitT(t, noDef, "init", "-q", "-b", "trunk")
	writeT(t, noDef, "a.go", "package a\n")
	gitT(t, noDef, "add", ".")
	gitT(t, noDef, "commit", "-q", "-m", "c")
	if got, skip := touchedFiles(noDef); got != nil || !strings.Contains(skip, "no default branch") {
		t.Fatalf("no default: got %v skip %q", got, skip)
	}
}

func TestTouchedFilesSubdirectory(t *testing.T) {
	root := newGitRepoT(t)
	gitT(t, root, "checkout", "-q", "-b", "feature")
	writeT(t, root, "sub/in.go", "package s\n")
	writeT(t, root, "out.go", "package o\n")
	got, skip := touchedFiles(filepath.Join(root, "sub"))
	if skip != "" || !reflect.DeepEqual(got, []string{"in.go"}) {
		t.Fatalf("got %v skip %q", got, skip)
	}
}

func TestTaskClaims(t *testing.T) {
	text := "### Phase x\n" +
		"{: id=\"phase-01\" file=\"phases/01.md\"}\n\n" +
		"- [x] 1.1 Edit `a/b.go`, then docs/c.md:12-30 and ./d.go.\n" +
		"  See also `e.go` here.\n" +
		"{: nodiff}\n" +
		"- [ ] 1.2 Plain text names f.go and the version 0.9.0, e.g. tracker.mirror.\n" +
		"Unindented prose names g.go and ends the item.\n" +
		"- [X] 1.3 Names nothing\n"
	got := parseTaskClaims(text)
	want := []diffClaim{
		{Task: "1.1", Paths: []string{"a/b.go", "docs/c.md", "d.go", "e.go"}, Done: true, NoDiff: true},
		{Task: "1.2", Paths: []string{"f.go"}},
		{Task: "1.3", Done: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestTaskClaimsReadsPhaseFiles(t *testing.T) {
	root := t.TempDir()
	writeT(t, root, "sdd/changes/demo/change.sdd.md", "```change\nname: demo\nstatus: planning\npackages: []\n```\n\n## Tasks\n\n- [x] 1.1 Edit `m.go`\n\n## Validate\n")
	writeT(t, root, "sdd/changes/demo/phases/01.md", "- [ ] 2.1 Edit `p.go`\n")
	got, err := taskClaims(root, "demo")
	if err != nil || len(got) != 2 || got[0].Paths[0] != "m.go" || got[1].Paths[0] != "p.go" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestDiffCompare(t *testing.T) {
	claims := []diffClaim{
		{Task: "1.1", Paths: []string{"a.go"}, Done: true},
		{Task: "1.2", Paths: []string{"gone.go"}, Done: true},
		{Task: "1.3", Paths: []string{"later.go"}},
		{Task: "1.4", Paths: []string{"quiet.go"}, Done: true, NoDiff: true},
		{Task: "1.5", Paths: []string{"c.go"}, NoDiff: true},
		{Task: "1.6", Paths: []string{"main.go"}, Done: true},
	}
	touched := []string{
		"a.go", "a_test.go", "b.go", "b_test.go", "c.go", "later.go", "cmd/x/main.go",
		"sdd/changes/x/change.sdd.md", "pkg/contract.sdd.md", "CHANGELOG.md", "go.sum", "testdata/g.json", "sub/testdata/h.json",
	}
	got := compareDiff(claims, touched)
	// S8: the nodiff task 1.4 is not checked as claimed.
	wantC := []claimedFinding{{Task: "1.2", Path: "gone.go"}}
	if !reflect.DeepEqual(got.ClaimedUntouched, wantC) {
		t.Fatalf("claimed: got %+v want %+v", got.ClaimedUntouched, wantC)
	}
	// S5/S6: b.go and b_test.go are unclaimed; a_test.go rides on a.go; excluded files are silent.
	if want := []string{"b.go", "b_test.go"}; !reflect.DeepEqual(got.Unclaimed, want) {
		t.Fatalf("unclaimed: got %v want %v", got.Unclaimed, want)
	}
	// S4: an unticked task is not reported even when untouched.
	for _, c := range got.ClaimedUntouched {
		if c.Task == "1.3" {
			t.Fatal("unticked task reported")
		}
	}
	if got.count() != 3 {
		t.Fatalf("count %d", got.count())
	}
}

// A path written relative to a folder, as "measure/results.md" for a file of
// the change, matches the touched file that ends in it.
func TestDiffCompareSuffixPath(t *testing.T) {
	claims := []diffClaim{
		{Task: "1.1", Paths: []string{"measure/results.md"}, Done: true},
		{Task: "1.2", Paths: []string{"telemetrybench/compare.go"}, Done: true},
		{Task: "1.3", Paths: []string{"a.go"}, Done: true},
	}
	touched := []string{"sdd/changes/x/measure/results.md", "scripts/telemetrybench/compare.go", "data.go"}
	got := compareDiff(claims, touched)
	if want := []claimedFinding{{Task: "1.3", Path: "a.go"}}; !reflect.DeepEqual(got.ClaimedUntouched, want) {
		t.Fatalf("claimed: got %+v want %+v", got.ClaimedUntouched, want)
	}
	if len(got.Unclaimed) != 1 || got.Unclaimed[0] != "data.go" {
		t.Fatalf("unclaimed: %v", got.Unclaimed)
	}
}

func TestDiffCompareTestRidingOnClaimedFileIsSilent(t *testing.T) {
	// Agent-written tests are mostly welcome (arXiv 2611.34875), so a test
	// riding on a claimed .go file is not reported at all.
	claims := []diffClaim{{Task: "1.1", Paths: []string{"a.go"}, Done: true}}
	got := compareDiff(claims, []string{"a.go", "a_test.go"})
	if got.count() != 0 || len(got.Unclaimed) != 0 {
		t.Fatalf("a test riding on a claimed .go must not be reported: %+v", got)
	}
}

func TestCheckDiffFailModeSkipFails(t *testing.T) {
	root := t.TempDir() // not a git repository
	var stderr bytes.Buffer
	err := checkDiff(root, "demo", RepoConfig{DiffCheck: diffCheckFail}, &stderr)
	if err == nil || !strings.Contains(err.Error(), "could not run") {
		t.Fatalf("fail mode must error when the check cannot run: %v", err)
	}
	if err := checkDiff(root, "demo", RepoConfig{DiffCheck: diffCheckWarn}, &stderr); err != nil {
		t.Fatalf("warn mode stays silent on a skip: %v", err)
	}
}
