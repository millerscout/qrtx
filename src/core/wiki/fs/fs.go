// Package fs is the built-in wiki engine: one file per page and asset under a
// root directory, a content-hash version, atomic writes, and conditional
// writes guarded by a lock file.
package fs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/wiki"
)

const (
	pagesDir  = "pages"
	assetsDir = "assets"
	lockDir   = ".locks"
	tmpPrefix = ".tmp-"
	lockWait  = 5 * time.Second
	lockStale = 30 * time.Second
)

// Store is a wiki.Store rooted at a directory.
type Store struct {
	Root string
	// beforeRename runs after the temp file is written and before it replaces
	// the target; a test sets it to fail a write midway.
	beforeRename func() error
}

var _ wiki.Store = (*Store)(nil)

// New returns a store rooted at root, creating the directories.
func New(root string) (*Store, error) {
	if root == "" {
		return nil, wiki.Invalidf("wiki root is empty")
	}
	for _, d := range []string{pagesDir, assetsDir, lockDir} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{Root: root}, nil
}

// Version is the version of content.
func Version(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:8])
}

func (s *Store) file(kind, p string) (string, error) {
	clean, err := wiki.CleanPath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.Root, kind, filepath.FromSlash(clean)), nil
}

func (s *Store) GetPage(p string) (wiki.Page, error) {
	f, err := s.file(pagesDir, p)
	if err != nil {
		return wiki.Page{}, err
	}
	b, err := os.ReadFile(f)
	if errors.Is(err, iofs.ErrNotExist) {
		return wiki.Page{}, wiki.NotFoundf("page %q does not exist", p)
	}
	if err != nil {
		return wiki.Page{}, err
	}
	return wiki.Page{Path: p, Body: string(b), Version: Version(b)}, nil
}

func (s *Store) PutPage(p, body, base string) (wiki.Page, error) {
	f, err := s.file(pagesDir, p)
	if err != nil {
		return wiki.Page{}, err
	}
	v, err := s.put(f, []byte(body), base)
	if err != nil {
		return wiki.Page{}, err
	}
	return wiki.Page{Path: p, Body: body, Version: v}, nil
}

func (s *Store) ListPages(prefix string) ([]wiki.Info, error) { return s.list(pagesDir, prefix) }

func (s *Store) ListAssets(prefix string) ([]wiki.Info, error) { return s.list(assetsDir, prefix) }

func (s *Store) GetAsset(p string) (wiki.Asset, error) {
	f, err := s.file(assetsDir, p)
	if err != nil {
		return wiki.Asset{}, err
	}
	b, err := os.ReadFile(f)
	if errors.Is(err, iofs.ErrNotExist) {
		return wiki.Asset{}, wiki.NotFoundf("asset %q does not exist", p)
	}
	if err != nil {
		return wiki.Asset{}, err
	}
	return wiki.Asset{Path: p, MediaType: wiki.MediaTypeFor(p), Data: b, Version: Version(b)}, nil
}

// PutAsset stores bytes. The media type comes from the extension; an SVG must
// pass wiki.CheckSVG.
func (s *Store) PutAsset(p, mediaType string, data []byte, base string) (wiki.Asset, error) {
	f, err := s.file(assetsDir, p)
	if err != nil {
		return wiki.Asset{}, err
	}
	mt := wiki.MediaTypeFor(p)
	if mediaType != "" && mediaType != mt {
		return wiki.Asset{}, wiki.Invalidf("media type %q does not match the extension of %q (%s)", mediaType, p, mt)
	}
	if mt == "image/svg+xml" {
		if err := wiki.CheckSVG(data); err != nil {
			return wiki.Asset{}, err
		}
	}
	v, err := s.put(f, data, base)
	if err != nil {
		return wiki.Asset{}, err
	}
	return wiki.Asset{Path: p, MediaType: mt, Data: data, Version: v}, nil
}

func (s *Store) list(kind, prefix string) ([]wiki.Info, error) {
	base := filepath.Join(s.Root, kind)
	var out []wiki.Info
	err := filepath.WalkDir(base, func(path string, d iofs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasPrefix(d.Name(), tmpPrefix) {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, prefix) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, wiki.Info{Path: rel, Version: Version(b)})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// put writes content to target when base matches the current version.
func (s *Store) put(target string, content []byte, base string) (string, error) {
	unlock, err := s.lock(target)
	if err != nil {
		return "", err
	}
	defer unlock()
	cur, err := os.ReadFile(target)
	switch {
	case errors.Is(err, iofs.ErrNotExist):
		if base != "" {
			return "", wiki.Conflictf("", "base version %q given but the file does not exist", base)
		}
	case err != nil:
		return "", err
	default:
		if got := Version(cur); base != got {
			if base == "" {
				return "", wiki.Conflictf(got, "file exists and no base version was given")
			}
			return "", wiki.Conflictf(got, "base version %q is stale", base)
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), tmpPrefix+"*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if s.beforeRename != nil {
		if err := s.beforeRename(); err != nil {
			return "", err
		}
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return "", err
	}
	return Version(content), nil
}

// lock takes an exclusive lock file for target, waiting up to lockWait and
// breaking one older than lockStale (a writer that died).
func (s *Store) lock(target string) (func(), error) {
	sum := sha256.Sum256([]byte(target))
	lf := filepath.Join(s.Root, lockDir, hex.EncodeToString(sum[:8]))
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(lf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(lf) }, nil
		}
		if !errors.Is(err, iofs.ErrExist) {
			return nil, err
		}
		if st, serr := os.Stat(lf); serr == nil && time.Since(st.ModTime()) > lockStale {
			_ = os.Remove(lf)
			continue
		}
		if time.Now().After(deadline) {
			return nil, wiki.Invalidf("wiki is busy: could not lock %s", filepath.Base(target))
		}
		time.Sleep(5 * time.Millisecond)
	}
}
