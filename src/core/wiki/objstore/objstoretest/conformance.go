// Package objstoretest is the conformance suite every wiki object-store
// Bucket must pass: the checks the contract's conditional writes, listing and
// SVG rules need.
package objstoretest

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
)

// Options tunes the suite for a bucket that is slow per write or cannot hold
// every key a flat object store can.
type Options struct {
	// Pages is how many pages the listing case writes (default 2500, enough to
	// cross every store's listing page size; a bucket with a small page size, or
	// one write per commit, can use fewer).
	Pages int
	// NoForeignKeys leaves out the keys that are not valid wiki paths (a key
	// ending in "/" and ".bad"), for a bucket backed by a file system.
	NoForeignKeys bool
}

// Run runs the suite. open returns an empty bucket for each case.
func Run(t *testing.T, open func(t *testing.T) objstore.Bucket) {
	RunWith(t, open, Options{})
}

// RunWith is Run with options.
func RunWith(t *testing.T, open func(t *testing.T) objstore.Bucket, opt Options) {
	if opt.Pages <= 0 {
		opt.Pages = 2500
	}
	store := func(t *testing.T) (*objstore.Store, objstore.Bucket) {
		b := open(t)
		return &objstore.Store{Bucket: b, Prefix: "wiki/"}, b
	}
	code := func(err error) string {
		var ae *tracker.AdapterError
		if e, ok := err.(*tracker.AdapterError); ok {
			ae = e
		}
		if ae == nil {
			return ""
		}
		return ae.Code
	}

	t.Run("create over existing conflicts and keeps the object", func(t *testing.T) {
		s, _ := store(t)
		p, err := s.PutPage("a.md", "one", "")
		if err != nil || p.Version == "" {
			t.Fatalf("create: %+v %v", p, err)
		}
		_, err = s.PutPage("a.md", "two", "")
		if code(err) != wiki.ErrCodeConflict || !strings.Contains(err.Error(), p.Version) {
			t.Fatalf("second create: %v", err)
		}
		if got, _ := s.GetPage("a.md"); got.Body != "one" {
			t.Errorf("object changed: %q", got.Body)
		}
	})

	t.Run("stale base conflicts, current base succeeds", func(t *testing.T) {
		s, _ := store(t)
		p, _ := s.PutPage("a.md", "one", "")
		q, err := s.PutPage("a.md", "two", p.Version)
		if err != nil || q.Version == p.Version {
			t.Fatalf("update: %+v %v", q, err)
		}
		if _, err := s.PutPage("a.md", "three", p.Version); code(err) != wiki.ErrCodeConflict {
			t.Fatalf("stale: %v", err)
		}
	})

	t.Run("two writers on one version: one wins", func(t *testing.T) {
		s, _ := store(t)
		p, _ := s.PutPage("a.md", "one", "")
		var wg sync.WaitGroup
		results := make([]error, 8)
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, results[i] = s.PutPage("a.md", fmt.Sprintf("w%d", i), p.Version)
			}()
		}
		wg.Wait()
		ok := 0
		for _, err := range results {
			if err == nil {
				ok++
			} else if code(err) != wiki.ErrCodeConflict {
				t.Errorf("unexpected: %v", err)
			}
		}
		if ok != 1 {
			t.Errorf("%d writers succeeded", ok)
		}
	})

	t.Run("update of a vanished object conflicts, a read is not_found", func(t *testing.T) {
		s, _ := store(t)
		if _, err := s.PutPage("gone.md", "x", "v1"); code(err) != wiki.ErrCodeConflict {
			t.Fatalf("update of missing: %v", err)
		}
		if _, err := s.GetPage("gone.md"); code(err) != tracker.ErrCodeNotFound {
			t.Fatalf("get missing: %v", err)
		}
		if _, err := s.GetAsset("gone.svg"); code(err) != tracker.ErrCodeNotFound {
			t.Fatalf("get missing asset: %v", err)
		}
	})

	t.Run("an SVG with a script is refused and nothing is stored", func(t *testing.T) {
		s, _ := store(t)
		_, err := s.PutAsset("a.svg", "", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>`), "")
		if err == nil || !strings.Contains(err.Error(), "script") {
			t.Fatalf("%v", err)
		}
		if l, _ := s.ListAssets(""); len(l) != 0 {
			t.Errorf("stored: %+v", l)
		}
		if _, err := s.PutAsset("a.svg", "text/plain", []byte("<svg/>"), ""); code(err) != tracker.ErrCodeInvalid {
			t.Errorf("media type: %v", err)
		}
		a, err := s.PutAsset("ok.svg", "", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "")
		if err != nil || a.MediaType != "image/svg+xml" {
			t.Fatalf("ok svg: %+v %v", a, err)
		}
		if g, err := s.GetAsset("ok.svg"); err != nil || string(g.Data) != string(a.Data) {
			t.Fatalf("round trip: %+v %v", g, err)
		}
	})

	t.Run("listing follows every page and skips foreign keys", func(t *testing.T) {
		s, b := store(t)
		for i := 0; i < opt.Pages; i++ {
			if _, err := b.Put(fmt.Sprintf("wiki/pages/generated/p%04d.md", i), []byte("x"), "", true); err != nil {
				t.Fatal(err)
			}
		}
		foreign := []string{"wiki/pages/generated/", "wiki/pages/generated/.bad", "wiki/pages/other/z.md"}
		if opt.NoForeignKeys {
			foreign = foreign[2:]
		}
		for _, k := range foreign {
			if _, err := b.Put(k, []byte("x"), "", true); err != nil {
				t.Fatal(err)
			}
		}
		l, err := s.ListPages("generated/")
		if err != nil || len(l) != opt.Pages {
			t.Fatalf("%d pages, %v", len(l), err)
		}
		for i := 1; i < len(l); i++ {
			if l[i-1].Path >= l[i].Path {
				t.Fatalf("not sorted at %d", i)
			}
		}
		if !strings.HasPrefix(l[0].Path, "generated/") {
			t.Errorf("path not relative: %q", l[0].Path)
		}
		if all, _ := s.ListPages(""); len(all) != opt.Pages+1 {
			t.Errorf("all pages: %d", len(all))
		}
	})

	t.Run("pages and assets do not mix", func(t *testing.T) {
		s, _ := store(t)
		s.PutPage("x.md", "page", "")
		s.PutAsset("x.png", "", []byte("png"), "")
		if l, _ := s.ListPages(""); len(l) != 1 || l[0].Path != "x.md" {
			t.Errorf("pages: %+v", l)
		}
		if l, _ := s.ListAssets(""); len(l) != 1 || l[0].Path != "x.png" {
			t.Errorf("assets: %+v", l)
		}
	})
}
