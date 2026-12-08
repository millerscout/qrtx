package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
	"github.com/millerscout/qrtx/src/core/wiki/objstore/objstoretest"
)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// bareRemote makes an empty bare repository; seeded, it has one page on master.
func bareRemote(t *testing.T, seeded bool) string {
	t.Helper()
	needGit(t)
	remote := filepath.Join(t.TempDir(), "wiki.git")
	git(t, "", "init", "--bare", "--quiet", "--initial-branch=master", remote)
	if seeded {
		work := t.TempDir()
		git(t, work, "clone", "--quiet", remote, ".")
		os.WriteFile(filepath.Join(work, "Home.md"), []byte("hand written\n"), 0o644)
		git(t, work, "add", ".")
		git(t, work, "commit", "--quiet", "-m", "first page")
		git(t, work, "push", "--quiet", "origin", "HEAD:refs/heads/master")
	}
	return remote
}

func newBucket(t *testing.T, remote string) *Bucket {
	t.Helper()
	t.Setenv("QRTX_WIKI_GITHUB_CACHE", t.TempDir())
	c, err := ParseConfig(mustJSON(map[string]string{"remote": remote, "branch": "master"}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBucket(c, "wiki/")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func code(err error) string {
	if ae, ok := err.(*tracker.AdapterError); ok {
		return ae.Code
	}
	return ""
}

func TestConformance(t *testing.T) {
	// a wiki that has no page yet; one that has Home.md is covered below
	objstoretest.RunWith(t, func(t *testing.T) objstore.Bucket {
		return newBucket(t, bareRemote(t, false))
	}, objstoretest.Options{Pages: 25, NoForeignKeys: true})
}

// the seeded hand-written page is never listed over the wrong prefix or touched
func TestHandWrittenPageUntouched(t *testing.T) {
	remote := bareRemote(t, true)
	b := newBucket(t, remote)
	s := &objstore.Store{Bucket: b, Prefix: "wiki/"}
	if _, err := s.PutPage("generated/architecture.md", "body\n", ""); err != nil {
		t.Fatal(err)
	}
	check := t.TempDir()
	git(t, check, "clone", "--quiet", remote, ".")
	if got, _ := os.ReadFile(filepath.Join(check, "Home.md")); string(got) != "hand written\n" {
		t.Errorf("Home.md = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(check, "generated", "architecture.md")); string(got) != "body\n" {
		t.Errorf("page = %q", got)
	}
	// Home.md is a page the wiki holds, and it lists as one
	l, _ := s.ListPages("")
	if len(l) != 2 {
		t.Errorf("pages: %+v", l)
	}
}

// two clones of one remote: a writer holding a stale base loses at the push.
func TestPushIsTheCompareAndSwap(t *testing.T) {
	remote := bareRemote(t, true)
	a := &objstore.Store{Bucket: newBucket(t, remote), Prefix: "wiki/"}
	b := &objstore.Store{Bucket: newBucket(t, remote), Prefix: "wiki/"}
	p, err := a.PutPage("x.md", "one", "")
	if err != nil {
		t.Fatal(err)
	}
	// b reads (its clone catches up), a then updates, b writes on the version it read
	got, err := b.GetPage("x.md")
	if err != nil || got.Version != p.Version {
		t.Fatalf("b read: %+v %v", got, err)
	}
	if _, err := a.PutPage("x.md", "two", p.Version); err != nil {
		t.Fatal(err)
	}
	_, err = b.PutPage("x.md", "three", got.Version)
	if code(err) != wiki.ErrCodeConflict {
		t.Fatalf("stale writer: %v", err)
	}
	// an unrelated page pushed in between does not conflict
	if _, err := a.PutPage("y.md", "y", ""); err != nil {
		t.Fatal(err)
	}
	cur, _ := b.GetPage("x.md")
	if _, err := b.PutPage("x.md", "four", cur.Version); err != nil {
		t.Fatalf("after an unrelated push: %v", err)
	}
}

func TestPageUnderAssetsRefused(t *testing.T) {
	s := &objstore.Store{Bucket: newBucket(t, bareRemote(t, true)), Prefix: "wiki/"}
	if _, err := s.PutPage("assets/a.md", "x", ""); code(err) != tracker.ErrCodeInvalid {
		t.Fatalf("got %v", err)
	}
}

func TestParseConfig(t *testing.T) {
	bad := map[string]string{
		`{}`:                               "needs a repo",
		`{"repo":"nope"}`:                  "owner/name",
		`{"repo":"a/b","token":"x"}`:       "token",
		`{"remote":"https://u:p@h/x.git"}`: "password",
		`{"remote":"--upload-pack=x"}`:     "dash",
		`{"repo":"a/b","dir":"x"}`:         "dir",
		`{"repo":"a/b","branch":"-x"}`:     "branch",
	}
	for in, want := range bad {
		_, err := ParseConfig(json.RawMessage(in))
		if err == nil || !strings.Contains(err.Error(), want) || code(err) != tracker.ErrCodeInvalid {
			t.Errorf("%s: %v (want invalid naming %q)", in, err, want)
		}
	}
	c, err := ParseConfig(json.RawMessage(`{"repo":"acme/shop"}`))
	if err != nil || c.RemoteURL() != "git@github.com:acme/shop.wiki.git" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := ParseConfig(json.RawMessage(`{"remote":"https://user@example.com/x.wiki.git"}`)); err != nil {
		t.Errorf("a user without a password is fine: %v", err)
	}
}

func TestMissingRemote(t *testing.T) {
	needGit(t)
	b := newBucket(t, filepath.Join(t.TempDir(), "nope.git"))
	_, err := b.Get("wiki/pages/a.md")
	if code(err) != tracker.ErrCodeUnavailable || !strings.Contains(err.Error(), "first page") {
		t.Fatalf("got %v", err)
	}
}

func TestBlobID(t *testing.T) {
	needGit(t)
	f := filepath.Join(t.TempDir(), "f")
	os.WriteFile(f, []byte("hello\n"), 0o644)
	want := strings.TrimSpace(git(t, "", "hash-object", f))
	if got := blobID([]byte("hello\n")); got != want {
		t.Errorf("%s != %s", got, want)
	}
}

// the built plugin speaks the wiki envelope, with the kind of environment qrtx gives it
func TestBinaryEnvelope(t *testing.T) {
	needGit(t)
	bin := filepath.Join(t.TempDir(), "qrtx-wiki-github")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	remote := bareRemote(t, true)
	cache := t.TempDir()
	call := func(op string, args map[string]any) (map[string]any, error) {
		req, _ := json.Marshal(map[string]any{"protocol": "sdd.adapter/v1", "kind": "wiki", "op": op,
			"config": map[string]string{"remote": remote, "branch": "master"}, "args": args})
		cmd := exec.Command(bin, op)
		cmd.Stdin = bytes.NewReader(req)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "QRTX_WIKI_GITHUB_CACHE=" + cache}
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Run()
		var resp struct {
			Result map[string]any `json:"result"`
			Error  *struct{ Code, Message string }
		}
		if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
			t.Fatalf("%s: %q: %v", op, out.String(), err)
		}
		if resp.Error != nil {
			return nil, &tracker.AdapterError{Code: resp.Error.Code, Message: resp.Error.Message}
		}
		return resp.Result, nil
	}
	r, err := call("put_page", map[string]any{"path": "generated/w.md", "body": "hi\n", "base_version": ""})
	if err != nil || r["version"] == "" {
		t.Fatalf("put: %v %v", r, err)
	}
	if _, err := call("put_page", map[string]any{"path": "generated/w.md", "body": "again", "base_version": "stale"}); code(err) != wiki.ErrCodeConflict {
		t.Fatalf("stale: %v", err)
	}
	g, err := call("get_page", map[string]any{"path": "generated/w.md"})
	if err != nil || g["body"] != "hi\n" {
		t.Fatalf("get: %v %v", g, err)
	}
}

func TestConcurrentWritersOneWins(t *testing.T) {
	remote := bareRemote(t, true)
	b := newBucket(t, remote)
	s := &objstore.Store{Bucket: b, Prefix: "wiki/"}
	p, _ := s.PutPage("a.md", "one", "")
	var wg sync.WaitGroup
	res := make([]error, 4)
	for i := range res {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res[i] = s.PutPage("a.md", strings.Repeat("w", i+1), p.Version)
		}()
	}
	wg.Wait()
	wins := 0
	for _, e := range res {
		if e == nil {
			wins++
		} else if code(e) != wiki.ErrCodeConflict {
			t.Errorf("unexpected: %v", e)
		}
	}
	if wins != 1 {
		t.Errorf("%d writers won", wins)
	}
}

// a lock left by a killed process is taken over once its deadline has passed
func TestStaleLockTakenOver(t *testing.T) {
	b := newBucket(t, bareRemote(t, true))
	lock := b.dir + ".lock"
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(lock, "deadline"), []byte(time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)), 0o644)
	if _, err := (&objstore.Store{Bucket: b, Prefix: "wiki/"}).PutPage("a.md", "x", ""); err != nil {
		t.Fatalf("a dead holder's lock blocked the write: %v", err)
	}
}

// links between generated pages are stored in the form GitHub routes, and read back as written
func TestGeneratedLinksRoundTrip(t *testing.T) {
	b := newBucket(t, bareRemote(t, true))
	ls := &linkStore{Store: &objstore.Store{Bucket: b, Prefix: "wiki/"}, b: b}
	body := "see [A](generated/architecture.md#top) and [B](generated/workflow.md) and [img](assets/generated/x.svg) and [web](https://example.com/generated/a.md)\n"
	if _, err := ls.PutPage("generated/architecture.md", body, ""); err != nil {
		t.Fatal(err)
	}
	raw, _ := ls.Store.GetPage("generated/architecture.md")
	want := "see [A](architecture#top) and [B](workflow) and [img](assets/generated/x.svg) and [web](https://example.com/generated/a.md)\n"
	if raw.Body != want {
		t.Errorf("stored %q", raw.Body)
	}
	if _, err := ls.PutPage("generated/workflow.md", "w\n", ""); err != nil {
		t.Fatal(err)
	}
	got, _ := ls.GetPage("generated/architecture.md")
	if got.Body != body {
		t.Errorf("read back %q", got.Body)
	}
}

// a failed git call becomes the adapter code the caller can act on
func TestClassify(t *testing.T) {
	cases := []struct {
		out, code, in string
	}{
		{"git@github.com: Permission denied (publickey).", tracker.ErrCodeAuth, ""},
		{"fatal: Authentication failed for 'https://github.com/a/b.wiki.git/'", tracker.ErrCodeAuth, ""},
		{"fatal: could not read Username for 'https://github.com'", tracker.ErrCodeAuth, ""},
		{"remote: Invalid credentials", tracker.ErrCodeAuth, ""},
		{"The requested URL returned error: 403", tracker.ErrCodeAuth, ""},
		{"remote: Repository not found.", tracker.ErrCodeUnavailable, "first page"},
		{"fatal: '/x' does not appear to be a git repository", tracker.ErrCodeUnavailable, "first page"},
		{"fatal: unable to access: Could not resolve host", tracker.ErrCodeUnavailable, "Could not resolve host"},
	}
	for _, c := range cases {
		err := classify("clone", c.out, os.ErrInvalid)
		if code(err) != c.code || !strings.Contains(err.Error(), c.in) {
			t.Errorf("%q: %v (want %s containing %q)", c.out, err, c.code, c.in)
		}
	}
	if err := classify("clone", "", os.ErrInvalid); code(err) != tracker.ErrCodeUnavailable {
		t.Errorf("empty output: %v", err)
	}
}

// writers on different files all land: only a writer on a changed file loses
func TestWritersOnDistinctFiles(t *testing.T) {
	remote := bareRemote(t, true)
	b := newBucket(t, remote)
	s := &objstore.Store{Bucket: b, Prefix: "wiki/"}
	const n = 8
	var wg sync.WaitGroup
	res := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res[i] = s.PutPage("p"+string(rune('a'+i))+".md", "body "+string(rune('a'+i)), "")
		}()
	}
	wg.Wait()
	for i, e := range res {
		if e != nil {
			t.Errorf("writer %d: %v", i, e)
		}
	}
	check := t.TempDir()
	git(t, check, "clone", "--quiet", remote, ".")
	for i := 0; i < n; i++ {
		name := "p" + string(rune('a'+i)) + ".md"
		if got, _ := os.ReadFile(filepath.Join(check, name)); string(got) != "body "+string(rune('a'+i)) {
			t.Errorf("%s = %q", name, got)
		}
	}
}
