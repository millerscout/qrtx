package qrtx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stubGH = `#!/bin/sh
# stub gh: PR state lives in $QRTX_STUB_DIR/prs/<branch with / as _>
echo "$@" >> "$QRTX_STUB_DIR/log"
if [ "$1 $2" = "pr list" ]; then
  while [ $# -gt 0 ]; do [ "$1" = "--head" ] && b="$2"; shift; done
  f="$QRTX_STUB_DIR/prs/$(echo "$b" | tr / _)"
  if [ -f "$f" ]; then cat "$f"; else echo "[]"; fi
  exit 0
fi
if [ "$1 $2" = "pr create" ]; then
  while [ $# -gt 0 ]; do [ "$1" = "--head" ] && b="$2"; [ "$1" = "--title" ] && t="$2"; shift; done
  n=$(ls "$QRTX_STUB_DIR/prs" | wc -l | tr -d ' ')
  url="https://example.test/pr/$((n+1))"
  echo "[{\"url\":\"$url\",\"state\":\"OPEN\",\"title\":\"$t\"}]" > "$QRTX_STUB_DIR/prs/$(echo "$b" | tr / _)"
  echo "$url"
  exit 0
fi
exit 1
`

func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// prRepo makes a git repo with a bare origin, a main branch, a stub gh on
// PATH and a .sdd.yaml in pr mode with a tracked wiki root.
func prRepo(t *testing.T, yaml string) (repo, remote, stub string) {
	t.Helper()
	base := t.TempDir()
	repo, remote, stub = filepath.Join(base, "repo"), filepath.Join(base, "remote.git"), filepath.Join(base, "stub")
	for _, d := range []string{repo, remote, filepath.Join(stub, "prs"), filepath.Join(stub, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(stub, "bin", "gh"), []byte(stubGH), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_STUB_DIR", stub)
	t.Setenv("PATH", filepath.Join(stub, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	sh(t, remote, "git", "init", "-q", "--bare", "-b", "main")
	sh(t, repo, "git", "init", "-q", "-b", "main")
	sh(t, repo, "git", "config", "user.email", "t@example.test")
	sh(t, repo, "git", "config", "user.name", "t")
	if yaml == "" {
		yaml = "docs:\n  wiki:\n    root: wikidocs\n    mode: pr\n    base: main\n"
	}
	if err := os.WriteFile(filepath.Join(repo, RepoConfigFile), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("/docs/wiki/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sh(t, repo, "git", "add", ".")
	sh(t, repo, "git", "commit", "-q", "-m", "init")
	sh(t, repo, "git", "remote", "add", "origin", remote)
	sh(t, repo, "git", "push", "-q", "origin", "main")
	return repo, remote, stub
}

func pagesOut(body string) DocsOutput {
	return DocsOutput{Pages: map[string]string{"generated/x.md": body}, Assets: map[string][]byte{"generated/x.svg": []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>")}}
}

func remoteBranches(t *testing.T, remote string) string {
	return sh(t, remote, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads")
}

func TestDocsPRLifecycle(t *testing.T) {
	repo, remote, stub := prRepo(t, "")
	branchBefore := sh(t, repo, "git", "branch", "--show-current")
	var w bytes.Buffer

	// S1, S12: first publish into a root with no tracked file
	res, err := PublishDocsPR(repo, "demo", pagesOut("v1"), &w)
	if err != nil || res.URL != "https://example.test/pr/1" || res.Branch != "docs/demo" {
		t.Fatalf("first: %+v %v", res, err)
	}
	files := sh(t, remote, "git", "diff", "--name-only", "main..docs/demo")
	for _, f := range strings.Fields(files) {
		if !strings.HasPrefix(f, "wikidocs/") {
			t.Errorf("commit touches %s outside the wiki root", f)
		}
	}
	if !strings.Contains(files, "wikidocs/pages/generated/x.md") || !strings.Contains(files, "wikidocs/assets/generated/x.svg") {
		t.Errorf("files: %s", files)
	}
	if n := sh(t, remote, "git", "rev-list", "--count", "main..docs/demo"); n != "1" {
		t.Errorf("commits: %s", n)
	}
	if sh(t, repo, "git", "branch", "--show-current") != branchBefore || sh(t, repo, "git", "status", "--porcelain") != "" {
		t.Error("checkout changed")
	}
	if wt := sh(t, repo, "git", "worktree", "list"); strings.Count(wt, "\n") != 0 {
		t.Errorf("worktree left: %s", wt)
	}
	if lb := sh(t, repo, "git", "branch", "--list", "docs/*"); lb != "" {
		t.Errorf("local branch left: %s", lb)
	}
	if _, err := os.Stat(filepath.Join(repo, "wikidocs")); err == nil {
		t.Error("the wiki root was written in the checkout")
	}

	// S7: same content again, nothing pushed, same URL
	res, err = PublishDocsPR(repo, "demo", pagesOut("v1"), &w)
	if err != nil || res.URL != "https://example.test/pr/1" || res.Pages+res.Assets != 0 {
		t.Fatalf("same: %+v %v", res, err)
	}
	if n := sh(t, remote, "git", "rev-list", "--count", "main..docs/demo"); n != "1" {
		t.Errorf("a commit was pushed for the same content: %s", n)
	}

	// S6: changed content adds a normal commit to the same pull request
	res, err = PublishDocsPR(repo, "demo", pagesOut("v2"), &w)
	if err != nil || res.URL != "https://example.test/pr/1" || res.Pages != 1 {
		t.Fatalf("changed: %+v %v", res, err)
	}
	if n := sh(t, remote, "git", "rev-list", "--count", "main..docs/demo"); n != "2" {
		t.Errorf("commits: %s", n)
	}
	if entries, _ := os.ReadDir(filepath.Join(stub, "prs")); len(entries) != 1 {
		t.Errorf("a second pull request was created: %v", entries)
	}

	// S13: the pull request was merged; the next publish cuts docs/demo-2
	if err := os.WriteFile(filepath.Join(stub, "prs", "docs_demo"), []byte(`[{"url":"https://example.test/pr/1","state":"MERGED","title":"docs: generated docs for demo"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = PublishDocsPR(repo, "demo", pagesOut("v3"), &w)
	if err != nil || res.Branch != "docs/demo-2" || res.URL != "https://example.test/pr/2" {
		t.Fatalf("merged: %+v %v", res, err)
	}
	if bs := strings.Fields(remoteBranches(t, remote)); len(bs) != 3 {
		t.Errorf("want main, docs/demo and docs/demo-2: %v", bs)
	}

	// S14: branch on the remote with this content, no pull request
	if err := os.Remove(filepath.Join(stub, "prs", "docs_demo-2")); err != nil {
		t.Fatal(err)
	}
	res, err = PublishDocsPR(repo, "demo", pagesOut("v3"), &w)
	if err != nil || res.Branch != "docs/demo-2" || res.URL == "" || res.Pages+res.Assets != 0 {
		t.Fatalf("no pr: %+v %v", res, err)
	}
	if n := sh(t, remote, "git", "rev-list", "--count", "main..docs/demo-2"); n != "1" {
		t.Errorf("commits on docs/demo-2: %s", n)
	}
}

// S2: content equal to the base makes no branch and no pull request.
func TestDocsPRUpToDate(t *testing.T) {
	repo, remote, stub := prRepo(t, "")
	sh(t, repo, "mkdir", "-p", "wikidocs/pages/generated", "wikidocs/assets/generated")
	if err := os.WriteFile(filepath.Join(repo, "wikidocs/pages/generated/x.md"), []byte("<!-- qrtx:begin x -->\nv1\n<!-- qrtx:end x -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "wikidocs/assets/generated/x.svg"), pagesOut("").Assets["generated/x.svg"], 0o644); err != nil {
		t.Fatal(err)
	}
	sh(t, repo, "git", "add", ".")
	sh(t, repo, "git", "commit", "-q", "-m", "wiki")
	sh(t, repo, "git", "push", "-q", "origin", "main")
	res, err := PublishDocsPR(repo, "demo", pagesOut("v1"), &bytes.Buffer{})
	if err != nil || !res.UpToDate || res.URL != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if b := remoteBranches(t, remote); b != "main" {
		t.Errorf("a branch was pushed: %s", b)
	}
	if _, err := os.Stat(filepath.Join(stub, "log")); err == nil {
		raw, _ := os.ReadFile(filepath.Join(stub, "log"))
		if strings.Contains(string(raw), "pr create") {
			t.Error("a pull request was opened")
		}
	}
}

// S3, S4: a refused configuration writes nothing.
func TestDocsPRRefusals(t *testing.T) {
	repo, remote, _ := prRepo(t, "docs:\n  wiki:\n    root: docs/wiki\n    mode: pr\n    base: main\n")
	_, err := PublishDocsPR(repo, "demo", pagesOut("v1"), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "docs.wiki.root") || !strings.Contains(err.Error(), "docs.wiki.mode") {
		t.Fatalf("ignored root: %v", err)
	}
	if b := remoteBranches(t, remote); b != "main" {
		t.Errorf("pushed: %s", b)
	}
	if err := os.WriteFile(filepath.Join(repo, RepoConfigFile), []byte("docs:\n  wiki:\n    mode: pr\n    base: main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishDocsPR(repo, "demo", pagesOut("v1"), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "docs.wiki.root") {
		t.Fatalf("unset root: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, RepoConfigFile), []byte("docs:\n  wiki:\n    root: wikidocs\n    mode: draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := WikiMode(repo); err == nil || !strings.Contains(err.Error(), "docs.wiki.mode") || !strings.Contains(err.Error(), "pr") {
		t.Fatalf("mode: %v", err)
	}
}

// S5, S9, S2: the queue keeps an entry on failure and ticks after the pull request.
func TestDocsPRQueue(t *testing.T) {
	repo, remote, _ := prRepo(t, "")
	dir := filepath.Join(repo, "sdd", "changes", "archive", "2026-01-01-demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: demo\n```\n\n## Wiki\n\n- [ ] publish\n"
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := QueueDocsPublish(repo, "demo"); err != nil {
		t.Fatal(err)
	}
	// push fails: the remote is gone
	sh(t, repo, "git", "remote", "set-url", "origin", filepath.Join(repo, "nowhere.git"))
	var w bytes.Buffer
	res, err := RetryDocsQueue(repo, &w)
	if err != nil || res.Remaining != 1 || res.Sent != 0 {
		t.Fatalf("failure: %+v %v", res, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "change.sdd.md")); strings.Contains(string(raw), "[x]") {
		t.Error("ticked although no pull request exists")
	}
	if wt := sh(t, repo, "git", "worktree", "list"); strings.Count(wt, "\n") != 0 {
		t.Errorf("worktree left: %s", wt)
	}
	// the remote is back: a pull request opens, the box is ticked, the entry goes
	sh(t, repo, "git", "remote", "set-url", "origin", remote)
	w.Reset()
	res, err = RetryDocsQueue(repo, &w)
	if err != nil || res.Sent != 1 || res.Remaining != 0 || !strings.Contains(w.String(), "draft pull request https://example.test/pr/1") {
		t.Fatalf("success: %+v %v\n%s", res, err, w.String())
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "change.sdd.md")); !strings.Contains(string(raw), "- [x] publish") {
		t.Error("## Wiki not ticked")
	}
	if q, _ := ListDocsQueue(repo); len(q) != 0 {
		t.Errorf("queue: %+v", q)
	}
}

// S5: a missing gh leaves the publish queued and writes nothing.
func TestDocsPRNoGH(t *testing.T) {
	repo, remote, _ := prRepo(t, "")
	t.Setenv("PATH", filepath.Dir(mustLookPath(t, "git")))
	if _, err := exec.LookPath("gh"); err == nil {
		t.Skip("gh is on the same directory as git")
	}
	archiveDemo(t, repo)
	if err := QueueDocsPublish(repo, "demo"); err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	res, err := RetryDocsQueue(repo, &w)
	if err != nil || res.Remaining != 1 || !strings.Contains(w.String(), "gh is not on PATH") {
		t.Fatalf("%+v %v %s", res, err, w.String())
	}
	if b := remoteBranches(t, remote); b != "main" {
		t.Errorf("pushed: %s", b)
	}
}

func archiveDemo(t *testing.T, repo string) {
	t.Helper()
	dir := filepath.Join(repo, "sdd", "changes", "archive", "2026-01-01-demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte("```change\nname: demo\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustLookPath(t *testing.T, name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skip(name + " not found")
	}
	return p
}

// S8: direct mode starts no gh and needs no git.
func TestDocsPRDirectMode(t *testing.T) {
	root := t.TempDir()
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, "gh"), []byte("#!/bin/sh\necho called >> "+filepath.Join(stub, "log")+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("docs:\n  wiki:\n    root: wiki\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archiveDemo(t, root)
	if err := QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	if res, err := RetryDocsQueue(root, &w); err != nil || res.Sent != 1 {
		t.Fatalf("%+v %v %s", res, err, w.String())
	}
	if _, err := os.Stat(filepath.Join(root, "wiki", "pages", "generated", "workflow.md")); err != nil {
		t.Errorf("direct write missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stub, "log")); err == nil {
		t.Error("gh was started in direct mode")
	}
}

// A branch name that another slug's pull request owns, or a branch with foreign
// content, is never adopted.
func TestDocsPRForeignBranches(t *testing.T) {
	repo, remote, _ := prRepo(t, "")
	var w bytes.Buffer
	if _, err := PublishDocsPR(repo, "demo", pagesOut("v1"), &w); err != nil {
		t.Fatal(err)
	}
	sh(t, remote, "git", "branch", "-m", "docs/demo", "docs/demo-2") // demo's PR now sits on docs/demo-2 from demo
	res, err := PublishDocsPR(repo, "demo-2", pagesOut("v1"), &w)
	if err != nil || res.Branch != "docs/demo-2-2" || res.URL == "https://example.test/pr/1" {
		t.Fatalf("slug collision: %+v %v", res, err)
	}
	// a PR-less docs/other branch holding a README is not adopted
	sh(t, repo, "git", "checkout", "-q", "-b", "scratch", "main")
	if err := os.WriteFile(filepath.Join(repo, "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sh(t, repo, "git", "add", ".")
	sh(t, repo, "git", "commit", "-q", "-m", "docs: update generated docs for other")
	sh(t, repo, "git", "push", "-q", "origin", "scratch:docs/other")
	sh(t, repo, "git", "checkout", "-q", "main")
	res, err = PublishDocsPR(repo, "other", pagesOut("v1"), &w)
	if err != nil || res.Branch != "docs/other-2" {
		t.Fatalf("foreign content: %+v %v", res, err)
	}
}

// A worktree left by a killed run does not block the next publish, and a
// local branch of the user's own is left alone.
func TestDocsPRStaleWorktreeAndLocalBranch(t *testing.T) {
	repo, _, _ := prRepo(t, "")
	sh(t, repo, "git", "branch", "docs/demo", "main")
	stale := filepath.Join(t.TempDir(), "qrtx-docs-pr-dead")
	sh(t, repo, "git", "worktree", "add", "--detach", stale, "main")
	if _, err := PublishDocsPR(repo, "demo", pagesOut("v1"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if sh(t, repo, "git", "branch", "--list", "docs/demo") == "" {
		t.Error("the user's local branch was deleted")
	}
	if wt := sh(t, repo, "git", "worktree", "list"); strings.Count(wt, "\n") != 0 {
		t.Errorf("worktrees: %s", wt)
	}
}
