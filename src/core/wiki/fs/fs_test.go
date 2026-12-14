package fs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func code(err error) string {
	var ae *tracker.AdapterError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestWikiPageRoundTrip(t *testing.T) {
	s := newStore(t)
	p, err := s.PutPage("docs/a.md", "hello", "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPage("docs/a.md")
	if err != nil || got.Body != "hello" || got.Version != p.Version {
		t.Fatalf("got %+v err %v", got, err)
	}
	if _, err := s.GetPage("../x"); code(err) != "invalid" {
		t.Fatalf("path escape: %v", err)
	}
	if _, err := s.GetPage("missing.md"); code(err) != "not_found" {
		t.Fatalf("missing: %v", err)
	}
}

func TestWikiAssetRoundTrip(t *testing.T) {
	s := newStore(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`)
	a, err := s.PutAsset("gen/a.svg", "image/svg+xml", svg, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetAsset("gen/a.svg")
	if err != nil || string(got.Data) != string(svg) || got.MediaType != "image/svg+xml" || got.Version != a.Version {
		t.Fatalf("got %+v err %v", got, err)
	}
	bad := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`)
	if _, err := s.PutAsset("gen/b.svg", "", bad, ""); err == nil || !strings.Contains(err.Error(), "<script>") {
		t.Fatalf("unsafe svg stored: %v", err)
	}
	if _, err := s.GetAsset("gen/b.svg"); code(err) != "not_found" {
		t.Fatal("unsafe svg left a file")
	}
}

func TestWikiConflict(t *testing.T) {
	s := newStore(t)
	p, _ := s.PutPage("a.md", "v1", "")
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = s.PutPage("a.md", "writer"+string(rune('A'+i)), p.Version)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		switch {
		case err == nil:
			ok++
		case code(err) == wiki.ErrCodeConflict:
			if !strings.Contains(err.Error(), "current version is") {
				t.Errorf("conflict does not name the version: %v", err)
			}
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d writers succeeded, want exactly 1", ok)
	}
	if _, err := s.PutPage("a.md", "x", ""); code(err) != wiki.ErrCodeConflict {
		t.Fatalf("create over existing: %v", err)
	}
}

func TestWikiAtomic(t *testing.T) {
	s := newStore(t)
	p, _ := s.PutPage("a.md", "old", "")
	s.beforeRename = func() error { return errors.New("killed") }
	if _, err := s.PutPage("a.md", "new-and-longer", p.Version); err == nil {
		t.Fatal("write should have failed")
	}
	s.beforeRename = nil
	got, err := s.GetPage("a.md")
	if err != nil || got.Body != "old" {
		t.Fatalf("page after failed write: %+v %v", got, err)
	}
	// a temp file left by a killed process is not listed and does not block a write
	if err := os.WriteFile(filepath.Join(s.Root, pagesDir, tmpPrefix+"dead"), []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListPages("")
	if len(list) != 1 || list[0].Path != "a.md" {
		t.Fatalf("list %+v", list)
	}
	if _, err := s.PutPage("a.md", "new", got.Version); err != nil {
		t.Fatal(err)
	}
}

func TestWikiAnimatedAssetRoundTrip(t *testing.T) {
	s := newStore(t)
	for path, mt := range map[string]string{"gen/a.gif": "image/gif", "gen/a.apng": "image/apng", "gen/a.webp": "image/webp"} {
		data := []byte("GIF89a\x00\x01\xff\x00 not xml <script>")
		if _, err := s.PutAsset(path, mt, data, ""); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		got, err := s.GetAsset(path)
		if err != nil || string(got.Data) != string(data) || got.MediaType != mt {
			t.Fatalf("%s: got %+v err %v", path, got, err)
		}
	}
}
