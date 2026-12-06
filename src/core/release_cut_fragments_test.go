package qrtx

import (
	"github.com/millerscout/qrtx/src/core/testroot"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const emptyUnreleased = "# Changelog\n\n## Unreleased\n\n## v0.9.0 — 2026-11-01\n\n- old\n"

// addFragment commits changelog.d/<name> on top of main and pushes it.
func addFragment(t *testing.T, r *relRepo, name, body string) string {
	t.Helper()
	p := filepath.Join(r.dir, "changelog.d", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git("add", "changelog.d")
	r.git("commit", "-qm", "fragment "+name)
	r.git("push", "-q", "origin", "main")
	return r.git("rev-parse", "HEAD")
}

// fragRepo is a cutRepo whose Unreleased is empty and whose changelog.d holds
// README.md.
func fragRepo(t *testing.T) *relRepo {
	r, _ := cutRepo(t, "## Unreleased")
	writeCut(t, r, emptyUnreleased)
	addFragment(t, r, "README.md", "format\n")
	return r
}

// S1, S5, S15: a fragment alone releases; the section is dated, the fragment is
// deleted in the release commit and README.md stays; release-tag finds the heading.
func TestReleaseCutFragments(t *testing.T) {
	r := fragRepo(t)
	sha := addFragment(t, r, "a.md", "### Added\n\n- **A** one\n")
	if out, err := r.cut("--dry-run", sha); err != nil || !strings.Contains(out, "cut v0.9.1") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "changelog.d", "a.md")); err != nil {
		t.Fatal("the dry run removed the fragment")
	}
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "cut v0.9.1") {
		t.Fatalf("cut: %v\n%s", err, out)
	}
	got := readFile(t, filepath.Join(r.dir, "CHANGELOG.md"))
	if strings.Count(got, "- **A** one") != 1 || !strings.Contains(got, "## Unreleased\n\n## v0.9.1 — ") || !strings.Contains(got, "### Added\n\n- **A** one\n") {
		t.Errorf("changelog:\n%s", got)
	}
	if files := r.git("show", "--name-status", "--format=", "HEAD"); !strings.Contains(files, "D\tchangelog.d/a.md") || strings.Contains(files, "README.md") {
		t.Errorf("release commit:\n%s", files)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "changelog.d", "README.md")); err != nil {
		t.Error("README.md was removed")
	}
	if out, err := r.release("--dry-run", r.git("rev-parse", "HEAD")); err != nil || !strings.Contains(out, "tag v0.9.1") {
		t.Errorf("release-tag: %v\n%s", err, out)
	}
}

// S6: the push of the cut is rejected after main moved; the fragment stays on main.
func TestReleaseCutFragmentsPushRejected(t *testing.T) {
	r := fragRepo(t)
	sha := addFragment(t, r, "a.md", "### Added\n\n- one\n")
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "cut v0.9.1") {
		t.Fatalf("%v\n%s", err, out)
	}
	other := &relRepo{t: t, dir: t.TempDir()}
	other.git("clone", "-q", r.git("remote", "get-url", "origin"), ".")
	other.git("commit", "-q", "--allow-empty", "-m", "someone else")
	other.git("push", "-q", "origin", "main")
	if out, err := r.cmd("git", "push", "--atomic", "origin", "HEAD:main", "refs/tags/v0.9.1").CombinedOutput(); err == nil {
		t.Fatalf("push succeeded:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(other.dir, "changelog.d", "a.md")); err != nil {
		t.Error("the fragment is not on main")
	}
}

// S7, S8, S11: nothing to release releases nothing, with or without the heading.
func TestReleaseCutFragmentsNothingToCut(t *testing.T) {
	r := fragRepo(t)
	sha := addFragment(t, r, "notes.txt", "not a fragment\n")
	if out, err := r.cut(sha); err != nil || !strings.HasPrefix(out, "skip: Unreleased has no entry") {
		t.Fatalf("only README.md and a text file: %v\n%s", err, out)
	}
	sha = writeCut(t, r, "# Changelog\n\n## v0.9.0 — 2026-11-01\n\n- old\n")
	sha = addFragment(t, r, "a.md", "### Added\n\n- one\n")
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "no \"## Unreleased\" heading") {
		t.Fatalf("no heading: %v\n%s", err, out)
	}
}

// S9, S10: a bad fragment stops the cut, a dry run included, and nothing moves.
func TestReleaseCutFragmentsBad(t *testing.T) {
	r := fragRepo(t)
	addFragment(t, r, "good.md", "### Added\n\n- ok\n")
	sha := addFragment(t, r, "bad.md", "- no heading\n")
	for _, args := range [][]string{{sha}, {"--dry-run", sha}} {
		out, err := r.cut(args...)
		if err == nil || !strings.Contains(out, "bad.md") || strings.Contains(out, "cut v") {
			t.Errorf("%v: want an error naming bad.md, got %v\n%s", args, err, out)
		}
	}
	if strings.Contains(r.tags(), "v0.9.1") || r.git("status", "--porcelain") != "" {
		t.Errorf("something changed: tags %q status %q", r.tags(), r.git("status", "--porcelain"))
	}
}

// S14: a hand-dated release folds the fragments first; release-tag then tags
// the dated heading, and the commit carries the deletions.
func TestReleaseHandDatedWithFragments(t *testing.T) {
	r := fragRepo(t)
	addFragment(t, r, "a.md", "### Added\n\n- one\n")
	script := filepath.Join(testroot.Dir(t), "scripts", "changelog-collect.sh")
	if out, err := r.cmd("bash", script).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b := readFile(t, filepath.Join(r.dir, "CHANGELOG.md"))
	b = strings.Replace(b, "## Unreleased\n", "## Unreleased\n\n## v0.10.0 — 2026-12-01\n", 1)
	if err := os.WriteFile(filepath.Join(r.dir, "CHANGELOG.md"), []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git("add", "-A")
	r.git("commit", "-qm", "date 0.10.0")
	sha := r.git("rev-parse", "HEAD")
	if files := r.git("show", "--name-status", "--format=", "HEAD"); !strings.Contains(files, "D\tchangelog.d/a.md") {
		t.Errorf("the dating commit lacks the deletion:\n%s", files)
	}
	if out, err := r.release("--dry-run", sha); err != nil || !strings.Contains(out, "tag v0.10.0") {
		t.Errorf("release-tag: %v\n%s", err, out)
	}
}
