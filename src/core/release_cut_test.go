package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// cutRepo is a clone of a bare origin with a changelog on main and v0.9.0.
func cutRepo(t *testing.T, top string) (*relRepo, string) {
	t.Helper()
	skipReleaseShort(t)
	bare := &relRepo{t: t, dir: t.TempDir()}
	bare.git("init", "-q", "--bare", "-b", "main")
	r := &relRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.git("remote", "add", "origin", bare.dir)
	r.commit("## v0.9.0 — 2026-11-01")
	r.git("tag", "-a", "v0.9.0", "-m", "v0.9.0")
	r.commit(top)
	r.git("push", "-q", "origin", "main")
	return r, r.git("rev-parse", "HEAD")
}

func (r *relRepo) cut(args ...string) (string, error) {
	r.t.Helper()
	script := filepath.Join(testroot.Dir(r.t), "scripts", "release-cut.sh")
	out, err := r.cmd("bash", append([]string{script}, args...)...).CombinedOutput()
	return string(out), err
}

// S1: an Unreleased entry on the tested tip is dated as the next patch.
func TestReleaseCutDatesUnreleased(t *testing.T) {
	r, sha := cutRepo(t, "## Unreleased")
	out, err := r.cut(sha)
	if err != nil || !strings.Contains(out, "cut v0.9.1") {
		t.Fatalf("cut: %v\n%s", err, out)
	}
	if !strings.Contains(r.tags(), "v0.9.1") || r.git("log", "-1", "--format=%s") != "Release v0.9.1" {
		t.Fatalf("tags %q", r.tags())
	}
	if r.git("rev-parse", "v0.9.1^{commit}") != r.git("rev-parse", "HEAD") {
		t.Fatal("tag is not on the release commit")
	}
	b, _ := os.ReadFile(filepath.Join(r.dir, "CHANGELOG.md"))
	lines := strings.Split(string(b), "\n")
	if lines[2] != "## Unreleased" || lines[3] != "" || !strings.HasPrefix(lines[4], "## v0.9.1 — ") || lines[6] != "- change" {
		t.Fatalf("changelog:\n%s", b)
	}
	// S4: a repeat finds Unreleased empty.
	r.git("push", "-q", "origin", "main")
	if out, err := r.cut(r.git("rev-parse", "HEAD")); err != nil || !strings.HasPrefix(out, "skip:") {
		t.Fatalf("repeat: %v\n%s", err, out)
	}
}

// S2: a heading with no bullet changes nothing.
func TestReleaseCutNoEntry(t *testing.T) {
	r, sha := cutRepo(t, "## Unreleased")
	os.WriteFile(filepath.Join(r.dir, "CHANGELOG.md"), []byte("# Changelog\n\n## Unreleased\n\n### Added\n\n## v0.9.0 — 2026-11-01\n\n- old\n"), 0o644)
	r.git("commit", "-qam", "empty")
	r.git("push", "-q", "origin", "main")
	sha = r.git("rev-parse", "HEAD")
	if out, err := r.cut(sha); err != nil || !strings.HasPrefix(out, "skip:") || strings.Contains(r.tags(), "v0.9.1") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// S3: main moved past the tested sha.
func TestReleaseCutMainMoved(t *testing.T) {
	r, sha := cutRepo(t, "## Unreleased")
	r.git("commit", "-q", "--allow-empty", "-m", "later")
	r.git("push", "-q", "origin", "main")
	if out, err := r.cut(sha); err != nil || !strings.HasPrefix(out, "skip: main has moved") || strings.Contains(r.tags(), "v0.9.1") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// S5: a hand-dated commit is the release-tag path; the cut does nothing.
// S9: with no Unreleased heading the cut skips too.
func TestReleaseCutHandDatedAndNoHeading(t *testing.T) {
	r, _ := cutRepo(t, "## v0.10.0 — 2026-12-01")
	sha := r.git("rev-parse", "HEAD")
	out, err := r.cut(sha)
	if err != nil || !strings.Contains(out, "no \"## Unreleased\" heading") || strings.Contains(r.tags(), "v0.10.1") {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := r.releaseTagOn(sha); err != nil || !strings.Contains(out, "tag v0.10.0") {
		t.Fatalf("release-tag: %v\n%s", err, out)
	}
}

func (r *relRepo) releaseTagOn(sha string) (string, error) { return r.release("--dry-run", sha) }

// S8: no version tag and no version heading: nothing to count from.
func TestReleaseCutNoVersion(t *testing.T) {
	r := newRelRepo(t)
	bare := &relRepo{t: t, dir: t.TempDir()}
	bare.git("init", "-q", "--bare", "-b", "main")
	r.git("remote", "add", "origin", bare.dir)
	os.WriteFile(filepath.Join(r.dir, "CHANGELOG.md"), []byte("# Changelog\n\n## Unreleased\n\n- x\n"), 0o644)
	r.git("add", "CHANGELOG.md")
	r.git("commit", "-qm", "c")
	r.git("push", "-q", "origin", "main")
	out, err := r.cut(r.git("rev-parse", "HEAD"))
	if err != nil || !strings.Contains(out, "skip: no version tag") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// writeCut commits a changelog body on top of cutRepo's main and pushes it.
func writeCut(t *testing.T, r *relRepo, body string) string {
	t.Helper()
	os.WriteFile(filepath.Join(r.dir, "CHANGELOG.md"), []byte(body), 0o644)
	r.git("commit", "-qam", "w")
	r.git("push", "-q", "origin", "main")
	return r.git("rev-parse", "HEAD")
}

// A CRLF changelog, trailing spaces and `* ` bullets still cut; the inserted
// lines keep the file's line ending.
func TestReleaseCutLineEndingsAndBullets(t *testing.T) {
	r, _ := cutRepo(t, "## Unreleased")
	sha := writeCut(t, r, "# Changelog\r\n\r\n## Unreleased  \r\n\r\n* a\r\n\r\n## v0.9.0 — 2026-11-01\r\n\r\n- old\r\n")
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "cut v0.9.1") {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(r.dir, "CHANGELOG.md"))
	if strings.Count(string(b), "\r\n") != strings.Count(string(b), "\n") {
		t.Fatalf("mixed line endings: %q", b)
	}
}

// A dated heading above the latest tag is release-tag's to tag first.
func TestReleaseCutUntaggedHeading(t *testing.T) {
	r, _ := cutRepo(t, "## Unreleased")
	sha := writeCut(t, r, "# Changelog\n\n## Unreleased\n\n- a\n\n## v0.10.0 — 2026-12-01\n\n- old\n")
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "has no tag yet") || strings.Contains(r.tags(), "v0.10.1") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// A commit that release-tag already tagged is not cut again.
func TestReleaseCutAlreadyTagged(t *testing.T) {
	r, sha := cutRepo(t, "## Unreleased")
	r.git("tag", "-a", "v0.9.1", "-m", "v0.9.1")
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "already tagged") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// S6: the workflow's atomic push moves nothing when main moved after the cut.
func TestReleaseCutAtomicPushRejected(t *testing.T) {
	r, sha := cutRepo(t, "## Unreleased")
	if out, err := r.cut(sha); err != nil || !strings.Contains(out, "cut v0.9.1") {
		t.Fatalf("%v\n%s", err, out)
	}
	other := &relRepo{t: t, dir: t.TempDir()}
	other.git("clone", "-q", r.git("remote", "get-url", "origin"), ".")
	other.git("commit", "-q", "--allow-empty", "-m", "someone else")
	other.git("push", "-q", "origin", "main")
	c := r.cmd("git", "push", "--atomic", "origin", "HEAD:main", "refs/tags/v0.9.1")
	if out, err := c.CombinedOutput(); err == nil {
		t.Fatalf("push succeeded:\n%s", out)
	}
	if got := other.git("ls-remote", "--tags", "origin", "v0.9.1"); got != "" {
		t.Fatalf("tag reached origin: %s", got)
	}
}
