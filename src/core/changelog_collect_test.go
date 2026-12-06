package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// collectDir is a folder holding CHANGELOG.md and the named fragments.
func collectDir(t *testing.T, changelog string, frags map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "changelog.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range frags {
		if err := os.WriteFile(filepath.Join(dir, "changelog.d", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runCollect(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	script := filepath.Join(testroot.Dir(t), "scripts", "changelog-collect.sh")
	c := exec.Command("bash", append([]string{script}, args...)...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	return string(out), err
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const collectBase = "# Changelog\n\n## Unreleased\n\n## v0.9.0 — 2026-11-01\n\n- old\n"

// S2: one section per heading, entries in file-name order, the others after.
func TestChangelogCollect(t *testing.T) {
	dir := collectDir(t, collectBase, map[string]string{
		"a.md":      "### Added\n\n- **A** one\n",
		"b.md":      "### Fixed\n\n- **B** fix\n\n### Added\n\n- **B** two\n",
		"README.md": "how to write a fragment\n",
		"notes.txt": "not a fragment\n",
	})
	if out, err := runCollect(t, dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := "# Changelog\n\n## Unreleased\n\n### Added\n\n- **A** one\n\n- **B** two\n\n### Fixed\n\n- **B** fix\n\n## v0.9.0 — 2026-11-01\n\n- old\n"
	if got := readFile(t, filepath.Join(dir, "CHANGELOG.md")); got != want {
		t.Errorf("changelog:\n%s\nwant:\n%s", got, want)
	}
	// S11: README.md and other files are not fragments and stay
	for _, name := range []string{"README.md", "notes.txt"} {
		if _, err := os.Stat(filepath.Join(dir, "changelog.d", name)); err != nil {
			t.Errorf("%s was removed", name)
		}
	}
	for _, name := range []string{"a.md", "b.md"} {
		if _, err := os.Stat(filepath.Join(dir, "changelog.d", name)); err == nil {
			t.Errorf("%s was not removed", name)
		}
	}
}

// S3, S4: the existing body is merged, headingless lines stay on top, and a
// heading with a trailing space or CR is the same heading.
func TestChangelogCollectMergesLegacyAndHeadings(t *testing.T) {
	legacy := "# Changelog\n\n## Unreleased\n\nA note.\n\n### Changed\n\n- old change\n\n## v0.9.0 — 2026-11-01\n\n- old\n"
	dir := collectDir(t, legacy, map[string]string{
		"a.md": "### Added \n\n- first\n",
		"b.md": "### Added\r\n\r\n- second\r\n",
		"c.md": "### Changed\n\n- new change\n",
	})
	if out, err := runCollect(t, dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := "# Changelog\n\n## Unreleased\n\nA note.\n\n### Added\n\n- first\n\n- second\n\n### Changed\n\n- old change\n\n- new change\n\n## v0.9.0 — 2026-11-01\n\n- old\n"
	if got := readFile(t, filepath.Join(dir, "CHANGELOG.md")); got != want {
		t.Errorf("changelog:\n%q\nwant:\n%q", got, want)
	}
}

// S9: a bad fragment stops everything, naming the file, and changes nothing;
// --check validates without writing.
func TestChangelogCollectBadFragment(t *testing.T) {
	for name, body := range map[string]string{
		"bad.md":    "- no heading\n",
		"empty.md":  "\n \n",
		"nobody.md": "### Added\n",
		"blank.md":  "###   \n\n- x\n",
		"twolvl.md": "### Added\n\n- a\n\n## Oops\n\n- b\n",
	} {
		dir := collectDir(t, collectBase, map[string]string{"good.md": "### Added\n\n- ok\n", name: body})
		for _, args := range [][]string{nil, {"--check"}} {
			out, err := runCollect(t, dir, args...)
			if err == nil || !strings.Contains(out, name) {
				t.Errorf("%s %v: want an error naming the file, got %v\n%s", name, args, err, out)
			}
			if readFile(t, filepath.Join(dir, "CHANGELOG.md")) != collectBase {
				t.Errorf("%s: the changelog changed", name)
			}
			if _, err := os.Stat(filepath.Join(dir, "changelog.d", "good.md")); err != nil {
				t.Errorf("%s: a fragment was removed", name)
			}
		}
	}
	dir := collectDir(t, collectBase, map[string]string{"good.md": "### Added\n\n- ok\n"})
	if out, err := runCollect(t, dir, "--check"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "changelog.d", "good.md")); err != nil {
		t.Error("--check removed a fragment")
	}
}

// S3, S4: --check passes when the folder holds only README.md or does not
// exist, and it leaves every fragment and the changelog as they were, whether
// the fragments are valid or not.
func TestChangelogCheckPassesWithoutFragments(t *testing.T) {
	dir := collectDir(t, collectBase, map[string]string{"README.md": "# Fragments\n\nno heading, no bullet\n"})
	if out, err := runCollect(t, dir, "--check"); err != nil {
		t.Errorf("README.md only: %v\n%s", err, out)
	}
	if err := os.RemoveAll(filepath.Join(dir, "changelog.d")); err != nil {
		t.Fatal(err)
	}
	if out, err := runCollect(t, dir, "--check"); err != nil {
		t.Errorf("no changelog.d: %v\n%s", err, out)
	}
	frags := map[string]string{"a.md": "### Added\n\n- one\n", "b.md": "- no heading\n"}
	dir = collectDir(t, collectBase, frags)
	if _, err := runCollect(t, dir, "--check"); err == nil {
		t.Error("an invalid fragment passed")
	}
	for name, body := range frags {
		if got := readFile(t, filepath.Join(dir, "changelog.d", name)); got != body {
			t.Errorf("%s changed: %q", name, got)
		}
	}
	if readFile(t, filepath.Join(dir, "CHANGELOG.md")) != collectBase {
		t.Error("the changelog changed")
	}
}

// S13, and the no-fragment case: CRLF is kept, a run is repeatable, and a
// folder with no fragment leaves the changelog byte for byte.
func TestChangelogCollectLineEndingsAndNoFragment(t *testing.T) {
	crlf := strings.ReplaceAll(collectBase, "\n", "\r\n")
	run := func() string {
		dir := collectDir(t, crlf, map[string]string{"a.md": "### Added\n\n- one\n"})
		if out, err := runCollect(t, dir); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return readFile(t, filepath.Join(dir, "CHANGELOG.md"))
	}
	got := run()
	if strings.Count(got, "\r\n") != strings.Count(got, "\n") || !strings.Contains(got, "### Added\r\n\r\n- one\r\n") {
		t.Errorf("line endings: %q", got)
	}
	if run() != got {
		t.Error("two runs differ")
	}
	dir := collectDir(t, collectBase, map[string]string{"README.md": "x\n"})
	if out, err := runCollect(t, dir); err != nil || readFile(t, filepath.Join(dir, "CHANGELOG.md")) != collectBase {
		t.Errorf("no fragment must change nothing: %v\n%s", err, out)
	}
}
