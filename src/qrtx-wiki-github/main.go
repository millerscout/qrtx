// Command qrtx-wiki-github is the wiki@v1 plugin for a repository's GitHub
// Wiki. A GitHub Wiki has no API: it is a git repository, <repo>.wiki.git, so
// the plugin keeps a cached clone, writes files, commits and pushes. qrtx
// runs it once per op:
//
//	docs:
//	  wiki:
//	    driver: github
//	    config:
//	      repo: owner/name          # required unless remote is set
//	      remote: <url>             # optional: another host, or a local bare repository
//	      branch: master            # optional; default is the remote's branch
//
// Credentials are the user's own git setup (ssh agent, credential helper),
// never .sdd.yaml. The push is the compare-and-swap: a write is sent as a
// fast-forward only, so a stale write is refused by the remote itself. See
// docs/wiki-protocol.md.
package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

func main() {
	kit.Main(map[string]kit.Handler{wiki.Kind: Handler(openBucket)})
}

// Config is the plugin's config block.
type Config struct {
	Repo   string `json:"repo"`
	Remote string `json:"remote"`
	Branch string `json:"branch"`
}

var (
	repoRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	branchRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
)

// ParseConfig validates the config block. An unknown key (such as a token) is
// refused by name; a remote with a password in it is refused.
func ParseConfig(raw json.RawMessage) (Config, error) {
	var c Config
	if len(raw) == 0 {
		return c, wiki.Invalidf("config needs a repo (owner/name) or a remote")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		if rest, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return c, wiki.Invalidf("config key %s is not supported (credentials come from your git setup, never from config)", rest)
		}
		return c, wiki.Invalidf("config: %v", err)
	}
	switch {
	case c.Repo == "" && c.Remote == "":
		return c, wiki.Invalidf("config needs a repo (owner/name) or a remote")
	case c.Repo != "" && !repoRE.MatchString(c.Repo):
		return c, wiki.Invalidf("config repo %q must look like owner/name", c.Repo)
	}
	if c.Remote != "" {
		if strings.HasPrefix(c.Remote, "-") {
			return c, wiki.Invalidf("config remote %q must not start with a dash", c.Remote)
		}
		if u, err := url.Parse(c.Remote); err == nil && u.User != nil {
			if _, has := u.User.Password(); has {
				return c, wiki.Invalidf("config remote must not contain a password: use your git credential helper or an ssh key")
			}
		}
	}
	if c.Branch != "" && (!branchRE.MatchString(c.Branch) || strings.Contains(c.Branch, "..")) {
		return c, wiki.Invalidf("config branch %q is not a valid branch name", c.Branch)
	}
	return c, nil
}

// RemoteURL is where the wiki lives: the remote override, else the repo's
// wiki over ssh.
func (c Config) RemoteURL() string {
	if c.Remote != "" {
		return c.Remote
	}
	return "git@github.com:" + c.Repo + ".wiki.git"
}

// Handler serves wiki@v1 over the bucket open builds from the config.
func Handler(open func(Config) (objstore.Bucket, error)) kit.Handler {
	return kit.HandlerFunc(func(op string, config, args json.RawMessage) (any, error) {
		c, err := ParseConfig(config)
		if err != nil {
			return nil, err
		}
		b, err := open(c)
		if err != nil {
			return nil, err
		}
		var st wiki.Store = &objstore.Store{Bucket: b}
		if gb, ok := b.(*Bucket); ok {
			st = &linkStore{Store: st, b: gb}
		}
		return kit.WikiHandler(st).Handle(op, config, args)
	})
}

func openBucket(c Config) (objstore.Bucket, error) { return NewBucket(c, "") }

const (
	lockStale  = time.Minute      // a lock with no readable deadline, older than this, was left by a dead process
	syncWithin = 5 * time.Second  // a read skips the fetch when the clone is this fresh
	defTimeout = 30 * time.Second // when QRTX_WIKI_DEADLINE is unset
	maxRetries = 3
)

// Bucket is an objstore.Bucket over a cached clone of the wiki repository.
// Keys are pages/<path> and assets/<path>; a page is the file <path> at the
// wiki root (so it shows in the GitHub UI) and an asset is assets/<path>. The
// version is the git blob id of the file.
type Bucket struct {
	cfg       Config
	dir       string // the clone
	keyPrefix string // stripped from every key (the conformance suite uses one)
	deadline  time.Time
	branch    string
	ident     *bool // whether git has a user.email of its own
}

var _ objstore.Bucket = (*Bucket)(nil)

// NewBucket opens the cached clone's place; no git runs until an op does.
// keyPrefix is stripped from keys and added back to listed ones.
func NewBucket(c Config, keyPrefix string) (*Bucket, error) {
	root := os.Getenv("QRTX_WIKI_GITHUB_CACHE")
	if root == "" {
		cd, err := os.UserCacheDir()
		if err != nil {
			return nil, &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "no cache directory for the wiki clone: " + err.Error()}
		}
		root = filepath.Join(cd, "qrtx", "wiki-github")
	}
	sum := sha256.Sum256([]byte(c.RemoteURL() + "\x00" + c.Branch))
	b := &Bucket{cfg: c, dir: filepath.Join(root, hex.EncodeToString(sum[:8])), keyPrefix: keyPrefix, branch: c.Branch}
	b.deadline = time.Now().Add(defTimeout)
	if v := os.Getenv("QRTX_WIKI_DEADLINE"); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			b.deadline = t
		}
	}
	return b, nil
}

func unavailable(format string, a ...any) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: fmt.Sprintf(format, a...)}
}

// fileOf maps a key to the slash path of its file inside the clone's worktree.
func (b *Bucket) fileOf(key string) (string, error) {
	k := strings.TrimPrefix(key, b.keyPrefix)
	var rel string
	switch {
	case strings.HasPrefix(k, "pages/"):
		rel = strings.TrimPrefix(k, "pages/")
		if rel == "assets" || strings.HasPrefix(rel, "assets/") {
			return "", wiki.Invalidf("a page path may not start with assets/ in a GitHub wiki (that folder holds the assets)")
		}
	case strings.HasPrefix(k, "assets/"):
		rel = k
	default:
		return "", wiki.Invalidf("key %q is not a page or an asset", key)
	}
	if rel == "" || strings.HasSuffix(rel, "/") {
		return "", wiki.Invalidf("key %q is not a file", key)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.EqualFold(seg, ".git") {
			return "", wiki.Invalidf("key %q has an invalid path segment", key)
		}
	}
	return rel, nil
}

func (b *Bucket) abs(rel string) string { return filepath.Join(b.dir, filepath.FromSlash(rel)) }

// blobID is the id git gives a blob with these bytes.
func blobID(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func (b *Bucket) ctx() (context.Context, context.CancelFunc) {
	return context.WithDeadline(context.Background(), b.deadline)
}

// run runs git in the clone (or in dir when it is set) and returns its output.
func (b *Bucket) run(dir string, args ...string) (string, error) {
	ctx, cancel := b.ctx()
	defer cancel()
	base := []string{
		"-c", "core.autocrlf=false", "-c", "core.hooksPath=" + filepath.Join(b.dir, ".qrtx-no-hooks"),
		"-c", "commit.gpgsign=false", "-c", "gc.auto=0",
	}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0")
	if !b.hasIdentity(dir) {
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_NAME=qrtx", "GIT_AUTHOR_EMAIL=qrtx@users.noreply.github.com",
			"GIT_COMMITTER_NAME=qrtx", "GIT_COMMITTER_EMAIL=qrtx@users.noreply.github.com")
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.String(), unavailable("git %s: timed out", args[0])
	}
	return out.String(), err
}

func (b *Bucket) hasIdentity(dir string) bool {
	if b.ident != nil {
		return *b.ident
	}
	cmd := exec.Command("git", "config", "user.email")
	cmd.Dir = dir
	out, err := cmd.Output()
	ok := err == nil && strings.TrimSpace(string(out)) != ""
	b.ident = &ok
	return ok
}

// classify turns a failed git call into an adapter error.
func classify(what, out string, err error) error {
	low := strings.ToLower(out)
	msg := strings.TrimSpace(out)
	if msg == "" {
		msg = err.Error()
	}
	switch {
	case strings.Contains(low, "permission denied"), strings.Contains(low, "authentication failed"),
		strings.Contains(low, "could not read username"), strings.Contains(low, "invalid credentials"),
		strings.Contains(low, "publickey"), strings.Contains(low, "returned error: 403"):
		return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: what + ": " + msg}
	case strings.Contains(low, "repository not found"), strings.Contains(low, "does not appear to be a git repository"), strings.Contains(low, "does not exist"):
		return unavailable("%s: the wiki repository was not found: create the first page in the wiki's web UI (GitHub makes the wiki repository then) and check access: %s", what, msg)
	}
	return unavailable("%s: %s", what, msg)
}

// withLock serialises ops on one clone across goroutines and processes.
func (b *Bucket) withLock(fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(b.dir), 0o755); err != nil {
		return unavailable("wiki clone directory: %v", err)
	}
	lock := b.dir + ".lock"
	for {
		err := os.Mkdir(lock, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return unavailable("wiki lock: %v", err)
		}
		if lockExpired(lock) {
			os.RemoveAll(lock)
			continue
		}
		if time.Now().After(b.deadline) {
			return unavailable("wiki clone is busy (lock %s)", lock)
		}
		time.Sleep(25 * time.Millisecond)
	}
	defer os.RemoveAll(lock)
	// the holder's deadline tells a waiter when a lock is left by a killed process
	os.WriteFile(filepath.Join(lock, "deadline"), []byte(b.deadline.UTC().Format(time.RFC3339Nano)), 0o644)
	return fn()
}

// lockExpired reports whether the process holding lock must be dead: its
// deadline has passed, or, with no readable deadline, the lock is old.
func lockExpired(lock string) bool {
	if raw, err := os.ReadFile(filepath.Join(lock, "deadline")); err == nil {
		if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(raw))); err == nil {
			return time.Now().After(t.Add(2 * time.Second))
		}
	}
	st, err := os.Stat(lock)
	return err == nil && time.Since(st.ModTime()) > lockStale
}

func (b *Bucket) stamp() string { return filepath.Join(b.dir, ".git", "qrtx-synced") }

// ensure clones when there is no clone, and brings the worktree to the
// remote's state unless it was synced within syncWithin (force overrides).
func (b *Bucket) ensure(force bool) error {
	if _, err := os.Stat(filepath.Join(b.dir, ".git")); err != nil {
		if err := os.RemoveAll(b.dir); err != nil {
			return unavailable("wiki clone directory: %v", err)
		}
		if out, err := b.run(filepath.Dir(b.dir), "clone", "--quiet", "--", b.cfg.RemoteURL(), b.dir); err != nil {
			os.RemoveAll(b.dir)
			return classify("git clone", out, err)
		}
		if br := b.cfg.Branch; br != "" {
			// a wiki's first branch may not exist yet (an empty remote): then the
			// first push creates it
			if _, err := b.run(b.dir, "rev-parse", "--verify", "-q", "refs/remotes/origin/"+br); err == nil {
				if out, err := b.run(b.dir, "checkout", "--quiet", "-B", br, "origin/"+br); err != nil {
					return classify("git checkout", out, err)
				}
			} else if out, err := b.run(b.dir, "symbolic-ref", "HEAD", "refs/heads/"+br); err != nil {
				return classify("git symbolic-ref", out, err)
			}
		}
		os.WriteFile(b.stamp(), nil, 0o644)
		return b.detectBranch()
	}
	if err := b.detectBranch(); err != nil {
		return err
	}
	if st, err := os.Stat(b.stamp()); !force && err == nil && time.Since(st.ModTime()) < syncWithin {
		return nil
	}
	if out, err := b.run(b.dir, "fetch", "--quiet", "origin"); err != nil {
		return classify("git fetch", out, err)
	}
	if err := b.resetToRemote(); err != nil {
		return err
	}
	return os.WriteFile(b.stamp(), nil, 0o644)
}

func (b *Bucket) detectBranch() error {
	if b.branch != "" {
		return nil
	}
	out, err := b.run(b.dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return classify("git symbolic-ref", out, err)
	}
	b.branch = strings.TrimSpace(out)
	return nil
}

// resetToRemote makes the worktree equal to origin/<branch>, dropping any
// unpushed commit and stray file. A remote with no commit yet leaves it empty.
func (b *Bucket) resetToRemote() error {
	if _, err := b.run(b.dir, "rev-parse", "--verify", "-q", "refs/remotes/origin/"+b.branch); err == nil {
		if out, err := b.run(b.dir, "reset", "--hard", "--quiet", "origin/"+b.branch); err != nil {
			return classify("git reset", out, err)
		}
	} else {
		b.run(b.dir, "update-ref", "-d", "HEAD")
		b.run(b.dir, "read-tree", "--empty")
	}
	if out, err := b.run(b.dir, "clean", "-fdxq"); err != nil {
		return classify("git clean", out, err)
	}
	return nil
}

// current is the version of rel in the worktree, ok false when it is absent.
func (b *Bucket) current(rel string) (string, bool, error) {
	data, err := os.ReadFile(b.abs(rel))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		// a directory in the way is a file that does not exist as far as the wiki goes
		if st, serr := os.Stat(b.abs(rel)); serr == nil && st.IsDir() {
			return "", false, nil
		}
		return "", false, unavailable("reading %s: %v", rel, err)
	}
	return blobID(data), true, nil
}

func (b *Bucket) Get(key string) (objstore.Object, error) {
	rel, err := b.fileOf(key)
	if err != nil {
		return objstore.Object{}, err
	}
	var obj objstore.Object
	err = b.withLock(func() error {
		if err := b.ensure(false); err != nil {
			return err
		}
		data, rerr := os.ReadFile(b.abs(rel))
		if rerr != nil {
			if errors.Is(rerr, fs.ErrNotExist) {
				return objstore.ErrNotFound
			}
			if st, serr := os.Stat(b.abs(rel)); serr == nil && st.IsDir() {
				return objstore.ErrNotFound
			}
			return unavailable("reading %s: %v", rel, rerr)
		}
		obj = objstore.Object{Data: data, Version: blobID(data)}
		return nil
	})
	return obj, err
}

func (b *Bucket) Version(key string) (string, error) {
	rel, err := b.fileOf(key)
	if err != nil {
		return "", err
	}
	var v string
	err = b.withLock(func() error {
		if err := b.ensure(true); err != nil {
			return err
		}
		cur, ok, err := b.current(rel)
		if err != nil {
			return err
		}
		if !ok {
			return objstore.ErrNotFound
		}
		v = cur
		return nil
	})
	return v, err
}

func (b *Bucket) Put(key string, data []byte, base string, create bool) (string, error) {
	rel, err := b.fileOf(key)
	if err != nil {
		return "", err
	}
	var version string
	err = b.withLock(func() error {
		if err := b.ensure(false); err != nil {
			return err
		}
		for attempt := 0; attempt < maxRetries; attempt++ {
			cur, exists, err := b.current(rel)
			if err != nil {
				return err
			}
			if create && exists || !create && (!exists || cur != base) {
				return objstore.ErrConflict
			}
			want := blobID(data)
			if exists && cur == want {
				version = cur
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(b.abs(rel)), 0o755); err != nil {
				return unavailable("writing %s: %v", rel, err)
			}
			if err := os.WriteFile(b.abs(rel), data, 0o644); err != nil {
				return unavailable("writing %s: %v", rel, err)
			}
			if out, err := b.run(b.dir, "add", "--", rel); err != nil {
				return classify("git add", out, err)
			}
			if out, err := b.run(b.dir, "commit", "--quiet", "--no-verify", "-m", "qrtx: update "+rel); err != nil {
				return classify("git commit", out, err)
			}
			out, perr := b.run(b.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+b.branch)
			if perr == nil {
				version = want
				os.WriteFile(b.stamp(), nil, 0o644)
				return nil
			}
			low := strings.ToLower(out)
			rejected := strings.Contains(low, "[rejected]") || strings.Contains(low, "non-fast-forward") || strings.Contains(low, "fetch first")
			if !rejected {
				b.resetLocal()
				return classify("git push", out, perr)
			}
			// someone else pushed first: take their state and judge again
			if out, err := b.run(b.dir, "fetch", "--quiet", "origin"); err != nil {
				b.resetLocal()
				return classify("git fetch", out, err)
			}
			if err := b.resetToRemote(); err != nil {
				return err
			}
		}
		return objstore.ErrConflict
	})
	return version, err
}

// resetLocal drops an unpushed commit after a failed push, without the network.
func (b *Bucket) resetLocal() {
	b.resetToRemote()
}

func (b *Bucket) List(prefix, token string) ([]wiki.Info, string, error) {
	p := strings.TrimPrefix(prefix, b.keyPrefix)
	kind := "pages/"
	if strings.HasPrefix(p, "assets/") {
		kind = "assets/"
	} else if !strings.HasPrefix(p, "pages/") {
		return nil, "", wiki.Invalidf("list prefix %q is not under pages/ or assets/", prefix)
	}
	var infos []wiki.Info
	err := b.withLock(func() error {
		if err := b.ensure(false); err != nil {
			return err
		}
		root := b.dir
		return filepath.WalkDir(root, func(fp string, d fs.DirEntry, werr error) error {
			if werr != nil {
				if errors.Is(werr, fs.ErrNotExist) && fp == root {
					return fs.SkipAll // the wiki has no such folder yet
				}
				return werr
			}
			relOS, _ := filepath.Rel(root, fp)
			rel := filepath.ToSlash(relOS)
			if d.IsDir() {
				if rel == ".git" {
					return fs.SkipDir
				}
				if kind == "pages/" && rel == "assets" {
					return fs.SkipDir
				}
				return nil
			}
			var k string
			if kind == "pages/" {
				if !strings.HasSuffix(rel, ".md") {
					return nil
				}
				k = "pages/" + rel
			} else {
				if !strings.HasPrefix(rel, "assets/") {
					return nil
				}
				k = rel
			}
			if !strings.HasPrefix(k, p) {
				return nil
			}
			data, rerr := os.ReadFile(fp)
			if rerr != nil {
				return rerr
			}
			infos = append(infos, wiki.Info{Path: b.keyPrefix + k, Version: blobID(data)})
			return nil
		})
	})
	if err != nil {
		return nil, "", err
	}
	return infos, "", nil
}

// GitHub flattens wiki pages: generated/architecture.md is served at
// /wiki/architecture, and a link to generated/architecture.md opens the raw
// file. qrtx writes page links as generated/<name>.md#anchor, so the plugin
// stores them as <name>#anchor and puts the generated/ form back when a page
// is read, which keeps what qrtx reads equal to what it wrote.
var (
	linkOut = regexp.MustCompile(`\]\(generated/([A-Za-z0-9][A-Za-z0-9._-]*)\.md(#[^)\s]*)?\)`)
	linkIn  = regexp.MustCompile(`\]\(([A-Za-z0-9][A-Za-z0-9._-]*)(#[^)\s]*)?\)`)
)

// linkStore is a wiki.Store that rewrites links between generated pages.
type linkStore struct {
	wiki.Store
	b *Bucket
}

func (l *linkStore) PutPage(p, body, base string) (wiki.Page, error) {
	pg, err := l.Store.PutPage(p, linkOut.ReplaceAllString(body, "]($1$2)"), base)
	if err == nil {
		pg.Body = body
	}
	return pg, err
}

func (l *linkStore) GetPage(p string) (wiki.Page, error) {
	pg, err := l.Store.GetPage(p)
	if err != nil {
		return pg, err
	}
	pg.Body = linkIn.ReplaceAllStringFunc(pg.Body, func(m string) string {
		sub := linkIn.FindStringSubmatch(m)
		if _, err := os.Stat(l.b.abs("generated/" + sub[1] + ".md")); err != nil {
			return m
		}
		return "](generated/" + sub[1] + ".md" + sub[2] + ")"
	})
	return pg, nil
}
