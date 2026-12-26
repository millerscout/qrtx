package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// relRepo is a throwaway git repository for scripts/release-tag.sh.
type relRepo struct {
	t   *testing.T
	dir string
}

// skipReleaseShort skips a test of the release scripts with -short: they
// matter only when a script changes.
func skipReleaseShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("release scripts; skipped with -short, run: go test ./src/core -run '^TestRelease(Cut|Tag|Hand)'")
	}
}

func newRelRepo(t *testing.T) *relRepo {
	t.Helper()
	skipReleaseShort(t)
	r := &relRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *relRepo) cmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.Dir = r.dir
	c.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	return c
}

func (r *relRepo) git(args ...string) string {
	r.t.Helper()
	out, err := r.cmd("git", args...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the changelog and commits it, returning the commit.
func (r *relRepo) commit(top string) string {
	r.t.Helper()
	body := "# Changelog\n\n" + top + "\n\n- change\n\n## v0.9.0 — 2026-11-01\n\n- old\n"
	if err := os.WriteFile(filepath.Join(r.dir, "CHANGELOG.md"), []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "CHANGELOG.md")
	r.git("commit", "-q", "-m", "c: "+top)
	return r.git("rev-parse", "HEAD")
}

// release runs the script on sha, returning stdout+stderr and the error.
func (r *relRepo) release(args ...string) (string, error) {
	r.t.Helper()
	script := filepath.Join(testroot.Dir(r.t), "scripts", "release-tag.sh")
	out, err := r.cmd("bash", append([]string{script}, args...)...).CombinedOutput()
	return string(out), err
}

func (r *relRepo) tags() string { return r.git("tag", "-l") }

// withNinesTag starts a repository whose latest release is v0.9.0.
func relRepoWithRelease(t *testing.T) *relRepo {
	r := newRelRepo(t)
	r.commit("## Unreleased")
	r.git("tag", "-a", "v0.9.0", "-m", "v0.9.0")
	return r
}

// S1: the commit that dates the changelog gets an annotated tag.
func TestReleaseTagCreates(t *testing.T) {
	r := relRepoWithRelease(t)
	sha := r.commit("## v0.10.0 — 2026-12-01")
	if out, err := r.release("--dry-run", sha); err != nil || !strings.Contains(out, "tag v0.10.0") || strings.Contains(r.tags(), "v0.10.0") {
		t.Fatalf("dry run: %v\n%s\ntags %q", err, out, r.tags())
	}
	if out, err := r.release(sha); err != nil || !strings.Contains(out, "tag v0.10.0") {
		t.Fatalf("%v\n%s", err, out)
	}
	if kind := r.git("cat-file", "-t", "v0.10.0"); kind != "tag" {
		t.Fatalf("tag is a %s, not annotated", kind)
	}
	if got := r.git("rev-parse", "v0.10.0^{commit}"); got != sha {
		t.Fatalf("tag on %s, want %s", got, sha)
	}
	// S3: a repeat run neither fails nor moves the tag, though v0.10.0 is now
	// the highest tag.
	if out, err := r.release(sha); err != nil || !strings.Contains(out, "skip") {
		t.Fatalf("repeat: %v\n%s", err, out)
	}
	if got := r.git("rev-parse", "v0.10.0^{commit}"); got != sha {
		t.Fatalf("tag moved to %s", got)
	}
	// S4: a later commit under the same top heading is not tagged.
	later := r.commit("## v0.10.0 — 2026-12-01\n\n- later")
	if out, err := r.release(later); err != nil || !strings.Contains(out, "skip") {
		t.Fatalf("later: %v\n%s", err, out)
	}
}

// S2: an undated changelog makes no tag.
func TestReleaseTagUnreleased(t *testing.T) {
	r := relRepoWithRelease(t)
	sha := r.commit("## Unreleased\n\n- more")
	out, err := r.release(sha)
	if err != nil || !strings.Contains(out, "skip") || r.tags() != "v0.9.0" {
		t.Fatalf("%v\n%s\ntags %q", err, out, r.tags())
	}
}

// S6, S7: a bad heading on the commit that introduces it fails the run.
func TestReleaseTagBadHeading(t *testing.T) {
	skipReleaseShort(t) // the subtests alone would leave this one passing
	for _, c := range []struct{ name, heading string }{
		{"two parts", "## v0.10 — 2026-12-02"},
		{"hyphen", "## v0.10.1 - 2026-12-02"},
		{"bad date", "## v0.10.1 — soon"},
		{"lower than the latest tag", "## v0.8.0 — 2026-12-02"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := relRepoWithRelease(t)
			sha := r.commit(c.heading)
			out, err := r.release(sha)
			if err == nil || !strings.Contains(out, c.heading) || r.tags() != "v0.9.0" {
				t.Fatalf("err %v\n%s\ntags %q", err, out, r.tags())
			}
		})
	}
}

// S12: a bad heading left on top fails only the commit that introduced it.
func TestReleaseTagBadHeadingLater(t *testing.T) {
	r := relRepoWithRelease(t)
	bad := r.commit("## v0.10 — 2026-12-02")
	later := r.commit("## v0.10 — 2026-12-02\n\n- later")
	if _, err := r.release(bad); err == nil {
		t.Fatal("introducing commit did not fail")
	}
	if out, err := r.release(later); err != nil || !strings.Contains(out, "skip") {
		t.Fatalf("later commit: %v\n%s", err, out)
	}
}

// S11: a merge commit, not the pull request's own commits, is tagged.
func TestReleaseTagMergeCommit(t *testing.T) {
	r := relRepoWithRelease(t)
	r.git("switch", "-q", "-c", "release")
	branch := r.commit("## v0.10.0 — 2026-12-01")
	r.git("switch", "-q", "main")
	r.git("commit", "-q", "--allow-empty", "-m", "other work")
	r.git("merge", "-q", "--no-ff", "-m", "merge release", "release")
	merge := r.git("rev-parse", "HEAD")
	if out, err := r.release(branch); err != nil || !strings.Contains(out, "skip") {
		t.Fatalf("branch commit: %v\n%s", err, out)
	}
	if out, err := r.release(merge); err != nil || !strings.Contains(out, "tag v0.10.0") {
		t.Fatalf("merge commit: %v\n%s", err, out)
	}
	if got := r.git("rev-parse", "v0.10.0^{commit}"); got != merge {
		t.Fatalf("tag on %s, want the merge %s", got, merge)
	}
}

// commitBody commits a whole changelog and returns the commit.
func (r *relRepo) commitBody(body string) string {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, "CHANGELOG.md"), []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "CHANGELOG.md")
	r.git("commit", "-q", "-m", "changelog")
	return r.git("rev-parse", "HEAD")
}

const relOld = "## v0.9.0 — 2026-11-01\n\n- old\n"

// A dated heading beneath a fresh Unreleased is tagged once, on its commit.
func TestReleaseTagUnderUnreleased(t *testing.T) {
	r := relRepoWithRelease(t)
	sha := r.commitBody("# Changelog\n\n## Unreleased\n\n## v0.10.0 — 2026-12-01\n\n- new\n\n" + relOld)
	if out, err := r.release(sha); err != nil || !strings.Contains(out, "tag v0.10.0") || !strings.Contains(r.tags(), "v0.10.0") {
		t.Fatalf("%v\n%s\ntags %q", err, out, r.tags())
	}
	// S2: a later bullet under Unreleased does not tag again.
	later := r.commitBody("# Changelog\n\n## Unreleased\n\n- more\n\n## v0.10.0 — 2026-12-01\n\n- new\n\n" + relOld)
	if out, err := r.release(later); err != nil || !strings.Contains(out, "skip") {
		t.Fatalf("later: %v\n%s", err, out)
	}
}

// S3, S4: Unreleased over tagged headings, or alone, makes no tag.
func TestReleaseTagUnreleasedOnlyOrOverTagged(t *testing.T) {
	r := relRepoWithRelease(t)
	over := r.commitBody("# Changelog\n\n## Unreleased\n\n- x\n\n" + relOld)
	alone := r.commitBody("# Changelog\n\n## Unreleased\n\n- x\n")
	for _, sha := range []string{over, alone} {
		if out, err := r.release(sha); err != nil || !strings.Contains(out, "skip") || r.tags() != "v0.9.0" {
			t.Fatalf("%v\n%s\ntags %q", err, out, r.tags())
		}
	}
}

// S5: a malformed heading beneath Unreleased fails the introducing commit.
func TestReleaseTagBadHeadingUnderUnreleased(t *testing.T) {
	r := relRepoWithRelease(t)
	sha := r.commitBody("# Changelog\n\n## Unreleased\n\n## v0.10 — 2026-12-02\n\n- x\n\n" + relOld)
	if out, err := r.release(sha); err == nil || !strings.Contains(out, "## v0.10 — 2026-12-02") || r.tags() != "v0.9.0" {
		t.Fatalf("err %v\n%s\ntags %q", err, out, r.tags())
	}
}

// S7: trailing spaces after Unreleased do not hide the dated heading.
func TestReleaseTagUnreleasedTrailingSpace(t *testing.T) {
	r := relRepoWithRelease(t)
	sha := r.commitBody("# Changelog\n\n## Unreleased  \n\n## v0.10.0 — 2026-12-01\n\n- new\n\n" + relOld)
	if out, err := r.release(sha); err != nil || !strings.Contains(out, "tag v0.10.0") {
		t.Fatalf("%v\n%s", err, out)
	}
}
