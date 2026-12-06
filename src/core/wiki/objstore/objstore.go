// Package objstore is a wiki.Store over an object store. A Bucket does the
// four calls an object store offers (get, conditional put, version, one page
// of a listing); Store adds the wiki@v1 rules: paths, media types, SVG checks,
// the pages/ and assets/ key layout, paged listing and conflict messages. The
// s3 and gcs plugins implement Bucket and nothing else.
package objstore

import (
	"errors"
	"sort"
	"strings"

	"github.com/millerscout/qrtx/src/core/wiki"
)

// ErrNotFound is what a Bucket returns for a missing object.
var ErrNotFound = errors.New("object not found")

// ErrConflict is what a Bucket returns when a write's precondition fails: the
// object exists on a create, its version differs, or it is gone on an update.
var ErrConflict = errors.New("precondition failed")

// Object is stored content and its version.
type Object struct {
	Data    []byte
	Version string
}

// Bucket is the object store. Version is the store's own token that changes
// with the content (an ETag, a generation). Any other error a Bucket returns
// should be an *tracker.AdapterError so its code reaches the caller.
type Bucket interface {
	// Get returns the object, or ErrNotFound.
	Get(key string) (Object, error)
	// Put writes data. With create it must fail with ErrConflict when the key
	// exists; otherwise base must equal the current version, or ErrConflict. The
	// check and the write are one call to the store. It returns the new version.
	Put(key string, data []byte, base string, create bool) (string, error)
	// Version returns the current version, or ErrNotFound.
	Version(key string) (string, error)
	// List returns one page of keys under prefix and the token of the next page
	// ("" at the end).
	List(prefix, token string) (keys []wiki.Info, next string, err error)
}

// Store is a wiki.Store over a Bucket; keys are <Prefix>pages/<path> and
// <Prefix>assets/<path>.
type Store struct {
	Bucket Bucket
	Prefix string
}

var _ wiki.Store = (*Store)(nil)

const (
	pagesDir  = "pages/"
	assetsDir = "assets/"
)

func (s *Store) key(kind, p string) (string, error) {
	clean, err := wiki.CleanPath(p)
	if err != nil {
		return "", err
	}
	return s.Prefix + kind + clean, nil
}

func (s *Store) GetPage(p string) (wiki.Page, error) {
	k, err := s.key(pagesDir, p)
	if err != nil {
		return wiki.Page{}, err
	}
	o, err := s.Bucket.Get(k)
	if errors.Is(err, ErrNotFound) {
		return wiki.Page{}, wiki.NotFoundf("page %q does not exist", p)
	}
	if err != nil {
		return wiki.Page{}, err
	}
	return wiki.Page{Path: p, Body: string(o.Data), Version: o.Version}, nil
}

func (s *Store) PutPage(p, body, base string) (wiki.Page, error) {
	k, err := s.key(pagesDir, p)
	if err != nil {
		return wiki.Page{}, err
	}
	v, err := s.put(k, []byte(body), base)
	if err != nil {
		return wiki.Page{}, err
	}
	return wiki.Page{Path: p, Body: body, Version: v}, nil
}

func (s *Store) GetAsset(p string) (wiki.Asset, error) {
	k, err := s.key(assetsDir, p)
	if err != nil {
		return wiki.Asset{}, err
	}
	o, err := s.Bucket.Get(k)
	if errors.Is(err, ErrNotFound) {
		return wiki.Asset{}, wiki.NotFoundf("asset %q does not exist", p)
	}
	if err != nil {
		return wiki.Asset{}, err
	}
	return wiki.Asset{Path: p, MediaType: wiki.MediaTypeFor(p), Data: o.Data, Version: o.Version}, nil
}

// PutAsset stores bytes. The media type comes from the extension; an SVG must
// pass wiki.CheckSVG.
func (s *Store) PutAsset(p, mediaType string, data []byte, base string) (wiki.Asset, error) {
	k, err := s.key(assetsDir, p)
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
	v, err := s.put(k, data, base)
	if err != nil {
		return wiki.Asset{}, err
	}
	return wiki.Asset{Path: p, MediaType: mt, Data: data, Version: v}, nil
}

func (s *Store) ListPages(prefix string) ([]wiki.Info, error) { return s.list(pagesDir, prefix) }

func (s *Store) ListAssets(prefix string) ([]wiki.Info, error) { return s.list(assetsDir, prefix) }

// put writes with the precondition the store checks itself. A failed
// precondition becomes a conflict naming the current version, read after the
// failure; when that read fails the version is reported as unknown.
func (s *Store) put(key string, data []byte, base string) (string, error) {
	v, err := s.Bucket.Put(key, data, base, base == "")
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, ErrConflict) {
		return "", err
	}
	cur, verr := s.Bucket.Version(key)
	switch {
	case verr == nil:
	case errors.Is(verr, ErrNotFound):
		cur = ""
	default:
		cur = "unknown"
	}
	if base == "" {
		return "", wiki.Conflictf(cur, "file exists and no base version was given")
	}
	return "", wiki.Conflictf(cur, "base version %q is stale or the file is gone", base)
}

// list follows every page of the store's listing and returns the pages or
// assets under prefix, sorted, skipping keys that are not valid wiki paths.
func (s *Store) list(kind, prefix string) ([]wiki.Info, error) {
	base := s.Prefix + kind
	var out []wiki.Info
	token := ""
	for {
		keys, next, err := s.Bucket.List(base+prefix, token)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			rel := strings.TrimPrefix(k.Path, base)
			if rel == k.Path || strings.HasSuffix(rel, "/") {
				continue
			}
			if _, err := wiki.CleanPath(rel); err != nil {
				continue
			}
			out = append(out, wiki.Info{Path: rel, Version: k.Version})
		}
		if next == "" {
			break
		}
		token = next
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}
