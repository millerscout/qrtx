package qrtx

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeIdxTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// parityTree has files of every kind either lookup treats differently.
func parityTree() map[string]string {
	return map[string]string{
		"a/board.go":          "package a\n\n// Board holds the ferry board cells.\ntype Board struct{}\n\nfunc (b *Board) Place() {}\nfunc Render() {}\n",
		"a-c.go":              "package a\n\nfunc Render() {}\n\n// ferry board render\n",
		"a/zeta.go":           "package a\n\nfunc Zeta() {}\n// ferry board ferry board render cells\n",
		"a/board_test.go":     "package a\n\nfunc Place() {}\n// ferry board\n",
		"web/ui.ts":           "export function renderBoard() {}\n// ferry board render\n",
		"web/test_x.py":       "def renderBoard():\n    pass\n# ferry board\n",
		"web/foo.spec.ts":     "function renderBoard() {}\n",
		"vendor/v/v.go":       "package v\n\nfunc Place() {}\n",
		"node_modules/n/n.js": "function Place() {}\n",
		"testdata/t.go":       "package t\n\nfunc Place() {}\n// ferry board render cells\n",
		"sdd/changes/c.go":    "package c\n\nfunc Place() {}\n",
		".hidden/h.go":        "package h\n\nfunc Place() {}\n",
		"notes.md":            "func Place\nferry board\n",
		"deep/one/two/x.rs":   "pub fn render_board() {}\nstruct Ferry {}\n// board cells ferry\n",
		"def fn.py":           "def fn foo():\n    pass\n",
	}
}

func newTestIndex(root string) *StoredIndex {
	ix := NewIndex(root, io.Discard)
	ix.refreshEvery = 0
	return ix
}

func TestStoredIndexParity(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	ix := newTestIndex(root)
	text := TextIndex{Root: root}
	for _, name := range []string{"Board", "Place", "Render", "Zeta", "renderBoard", "foo", "fn", "render_board", "Ferry", "Missing"} {
		for _, limit := range []int{1, 2, 5} {
			want := text.Symbols("", name, limit)
			got := ix.Symbols("", name, limit)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Symbols(%q,%d) = %+v, want %+v", name, limit, got, want)
			}
		}
	}
	for _, req := range []string{
		"ferry board render cells",
		"render the ferry board",
		"Board Place Render",
		"cells ferry",
		"nothing matches this xylophone request",
		"ferry",
	} {
		for _, limit := range []int{1, 3, 10} {
			want := text.Ranked("", req, limit)
			got := ix.Ranked("", req, limit)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Ranked(%q,%d) = %+v, want %+v", req, limit, got, want)
			}
		}
	}
	if len(text.Ranked("", "ferry board render cells", 3)) == 0 {
		t.Fatal("fixture must produce ranked hits")
	}
}

// S2: Symbols keeps today's eligibility, which differs from ranked search.
func TestStoredIndexSymbolsEligibility(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	ix := newTestIndex(root)
	got := ix.Symbols("", "Place", 10)
	var paths []string
	for _, h := range got {
		paths = append(paths, h.Path)
	}
	// board_test.go, vendor, node_modules, hidden are out; testdata, sdd are in.
	want := []string{"a/board.go", "sdd/changes/c.go", "testdata/t.go"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("Place in %v, want %v", paths, want)
	}
	if hs := ix.Symbols("", "renderBoard", 10); len(hs) != 3 {
		t.Fatalf("renderBoard hits %+v: test_x.py and foo.spec.ts count for Symbols as today", hs)
	}
}

// S3 and S12: only changed files are re-read.
func TestStoredIndexRefreshReadsChangedFilesOnly(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{}
	for i := 0; i < 50; i++ {
		files[fmt.Sprintf("pkg/f%02d.go", i)] = fmt.Sprintf("package pkg\n\nfunc Name%02d() {}\n// ferry board render %d\n", i, i)
	}
	writeIdxTree(t, root, files)
	ix := newTestIndex(root)
	if hs := ix.Symbols("", "Name07", 3); len(hs) != 1 {
		t.Fatalf("first lookup %+v", hs)
	}
	if ix.indexedReads != 50 {
		t.Fatalf("first lookup read %d files, want 50", ix.indexedReads)
	}
	ix.indexedReads = 0
	ix.Symbols("", "Name07", 3)
	if ix.indexedReads != 0 {
		t.Fatalf("unchanged tree re-read %d files", ix.indexedReads)
	}
	// Edit one file (different size, so stat changes).
	p := filepath.Join(root, "pkg/f07.go")
	if err := os.WriteFile(p, []byte("package pkg\n\nfunc Renamed07() {}\n// ferry board render changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if hs := ix.Symbols("", "Renamed07", 3); len(hs) != 1 || hs[0].Path != "pkg/f07.go" {
		t.Fatalf("edited file hits %+v", hs)
	}
	if ix.indexedReads != 1 {
		t.Fatalf("edit re-read %d files, want 1", ix.indexedReads)
	}
	if hs := ix.Symbols("", "Name07", 3); len(hs) != 0 {
		t.Fatalf("old definition still found: %+v", hs)
	}
	// Ranked line reads only the returned hits.
	ix.lineReads = 0
	want := TextIndex{Root: root}.Ranked("", "renamed07 changed", 3)
	hits := ix.Ranked("", "renamed07 changed", 3)
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("ranked %+v want %+v", hits, want)
	}
	if len(hits) == 0 || ix.lineReads != len(hits) || ix.lineReads > 3 {
		t.Fatalf("ranked hits %+v line reads %d", hits, ix.lineReads)
	}
	// S12: touched with identical content: re-read, row kept.
	ix.indexedReads = 0
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	ix.Symbols("", "Renamed07", 3)
	if ix.indexedReads != 1 {
		t.Fatalf("touched file read %d times, want 1", ix.indexedReads)
	}
	ix.indexedReads = 0
	ix.Symbols("", "Renamed07", 3)
	if ix.indexedReads != 0 {
		t.Fatalf("stat was not updated after the touch: %d reads", ix.indexedReads)
	}
}

// S4: a same-size, same-mtime edit stays stale, the documented exception.
func TestStoredIndexSameStatEditStaysStale(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "a.go")
	writeIdxTree(t, root, map[string]string{"a.go": "package a\n\nfunc Alpha() {}\n"})
	info, _ := os.Stat(p)
	ix := newTestIndex(root)
	if hs := ix.Symbols("", "Alpha", 3); len(hs) != 1 {
		t.Fatalf("setup %+v", hs)
	}
	if err := os.WriteFile(p, []byte("package a\n\nfunc Bravo() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if hs := ix.Symbols("", "Alpha", 3); len(hs) != 1 {
		t.Fatalf("stale hit expected, got %+v", hs)
	}
	if hs := ix.Symbols("", "Bravo", 3); len(hs) != 0 {
		t.Fatalf("new definition should not be visible yet: %+v", hs)
	}
}

// S5: deleted and newly ineligible files lose their rows.
func TestStoredIndexDropsDeletedAndIneligible(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, map[string]string{
		"a.go": "package a\n\nfunc Alpha() {}\n// ferry board render cells\n",
		"b.go": "package a\n\nfunc Beta() {}\n// ferry board render cells\n",
		"c.go": "package a\n\nfunc Gamma() {}\n// ferry board render cells\n",
	})
	ix := newTestIndex(root)
	if len(ix.Ranked("", "ferry board render cells", 10)) != 3 {
		t.Fatal("setup: want 3 ranked files")
	}
	os.Remove(filepath.Join(root, "a.go"))
	os.Rename(filepath.Join(root, "b.go"), filepath.Join(root, "b_test.go"))
	big := strings.Repeat("// ferry board render cells\n", touchMaxFileSize/20)
	os.WriteFile(filepath.Join(root, "c.go"), []byte("package a\n\nfunc Gamma() {}\n"+big), 0o644)
	hits := ix.Ranked("", "ferry board render cells", 10)
	if len(hits) != 0 {
		t.Fatalf("ranked hits after changes: %+v", hits)
	}
	if hs := ix.Symbols("", "Alpha", 3); len(hs) != 0 {
		t.Fatalf("deleted file still defines Alpha: %+v", hs)
	}
	if hs := ix.Symbols("", "Beta", 3); len(hs) != 0 {
		t.Fatalf("_test. file still defines Beta: %+v", hs)
	}
	// Both lookups share the 1 MiB limit, so the grown file is gone from each.
	if hs := ix.Symbols("", "Gamma", 3); len(hs) != 0 {
		t.Fatalf("file over the size limit still defines Gamma: %+v", hs)
	}
}

// S6: the index is disposable.
func TestStoredIndexRebuildsAfterDelete(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	ix := newTestIndex(root)
	want := ix.Ranked("", "ferry board render cells", 3)
	if len(want) == 0 {
		t.Fatal("setup")
	}
	gi, err := os.ReadFile(filepath.Join(root, ".qrtx", ".gitignore"))
	if err != nil || strings.TrimSpace(string(gi)) != "*" {
		t.Fatalf(".qrtx/.gitignore = %q, %v", gi, err)
	}
	for _, only := range []bool{false, true} {
		ix2 := newTestIndex(root)
		if only {
			os.Remove(filepath.Join(root, ".qrtx", "index.db")) // sidecars stay
		} else {
			for _, s := range []string{"", "-wal", "-shm"} {
				os.Remove(filepath.Join(root, ".qrtx", "index.db"+s))
			}
		}
		if got := ix2.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, want) {
			t.Fatalf("after delete (only db=%v) = %+v, want %+v", only, got, want)
		}
	}
}

// S10: over the candidate limit, Ranked returns nothing and writes no rank rows.
func TestStoredIndexRankLimit(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	prev := rankMaxFiles
	rankMaxFiles = 2
	t.Cleanup(func() { rankMaxFiles = prev })
	ix := newTestIndex(root)
	if got := ix.Ranked("", "ferry board render cells", 3); got != nil {
		t.Fatalf("over limit: %+v", got)
	}
	if hs := ix.Symbols("", "Board", 3); len(hs) != 1 {
		t.Fatalf("Symbols over the rank limit: %+v", hs)
	}
	var n int
	if err := ix.db.QueryRow(`SELECT COUNT(*) FROM terms`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rank rows over limit: %d %v", n, err)
	}
	rankMaxFiles = prev
	want := TextIndex{Root: root}.Ranked("", "ferry board render cells", 3)
	if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("back under the limit = %+v, want %+v", got, want)
	}
}

// S8: failures fall back, with today's hits and one warning.
func TestStoredIndexFallback(t *testing.T) {
	want := func(root string) ([]CodeHit, []CodeHit) {
		return TextIndex{Root: root}.Symbols("", "Board", 3), TextIndex{Root: root}.Ranked("", "ferry board render cells", 3)
	}
	t.Run("garbage is replaced", func(t *testing.T) {
		root := t.TempDir()
		writeIdxTree(t, root, parityTree())
		os.MkdirAll(filepath.Join(root, ".qrtx"), 0o755)
		os.WriteFile(filepath.Join(root, ".qrtx", "index.db"), []byte(strings.Repeat("not sqlite at all ", 400)), 0o644)
		var warn bytes.Buffer
		ix := NewIndex(root, &warn)
		ix.refreshEvery = 0
		ws, wr := want(root)
		if got := ix.Symbols("", "Board", 3); !reflect.DeepEqual(got, ws) {
			t.Fatalf("symbols %+v want %+v", got, ws)
		}
		if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, wr) {
			t.Fatalf("ranked %+v want %+v", got, wr)
		}
		if ix.db == nil || ix.broken {
			t.Fatalf("garbage should be rebuilt, not fall back; warned %q", warn.String())
		}
	})
	t.Run("newer schema falls back and is kept", func(t *testing.T) {
		root := t.TempDir()
		writeIdxTree(t, root, parityTree())
		os.MkdirAll(filepath.Join(root, ".qrtx"), 0o755)
		db, err := sql.Open("sqlite", filepath.Join(root, ".qrtx", "index.db"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE keep (x); PRAGMA user_version = 9`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		var warn bytes.Buffer
		ix := NewIndex(root, &warn)
		ix.refreshEvery = 0
		ws, wr := want(root)
		for i := 0; i < 3; i++ {
			if got := ix.Symbols("", "Board", 3); !reflect.DeepEqual(got, ws) {
				t.Fatalf("symbols %+v want %+v", got, ws)
			}
			if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, wr) {
				t.Fatalf("ranked %+v want %+v", got, wr)
			}
		}
		if n := strings.Count(warn.String(), "\n"); n != 1 {
			t.Fatalf("want one warning line per process, got %d: %q", n, warn.String())
		}
		db, _ = sql.Open("sqlite", filepath.Join(root, ".qrtx", "index.db"))
		defer db.Close()
		var v int
		if err := db.QueryRow(`SELECT COUNT(*) FROM keep`).Scan(&v); err != nil {
			t.Fatalf("newer-schema file was destroyed: %v", err)
		}
	})
	t.Run("read-only directory", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root ignores directory modes")
		}
		root := t.TempDir()
		writeIdxTree(t, root, parityTree())
		os.MkdirAll(filepath.Join(root, ".qrtx"), 0o755)
		os.Chmod(filepath.Join(root, ".qrtx"), 0o555)
		t.Cleanup(func() { os.Chmod(filepath.Join(root, ".qrtx"), 0o755) })
		var warn bytes.Buffer
		ix := NewIndex(root, &warn)
		ws, wr := want(root)
		if got := ix.Symbols("", "Board", 3); !reflect.DeepEqual(got, ws) {
			t.Fatalf("symbols %+v want %+v", got, ws)
		}
		if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, wr) {
			t.Fatalf("ranked %+v want %+v", got, wr)
		}
		if warn.Len() == 0 {
			t.Fatal("expected a warning")
		}
	})
}

// S9: a held write lock does not make a lookup wait past the timeout.
func TestStoredIndexLockedFallsBack(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	first := newTestIndex(root)
	first.Symbols("", "Board", 3) // creates the database
	locker, err := sql.Open("sqlite", filepath.Join(root, ".qrtx", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Close()
	conn, err := locker.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), `BEGIN IMMEDIATE`); err != nil {
		t.Fatal(err)
	}
	// A change forces a write.
	writeIdxTree(t, root, map[string]string{"new.go": "package a\n\nfunc Brandnew() {}\n"})
	var warn bytes.Buffer
	ix := NewIndex(root, &warn)
	ix.refreshEvery = 0
	ix.busyMS = 200
	start := time.Now()
	got := ix.Symbols("", "Brandnew", 3)
	if time.Since(start) > 3*time.Second {
		t.Fatalf("lookup waited %v", time.Since(start))
	}
	if len(got) != 1 || got[0].Path != "new.go" {
		t.Fatalf("fallback hits %+v", got)
	}
	if warn.Len() == 0 {
		t.Fatal("expected a warning")
	}
}

// S7: several processes on a repository with no index at once.
func TestStoredIndexConcurrent(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	wantS := TextIndex{Root: root}.Symbols("", "Board", 3)
	wantR := TextIndex{Root: root}.Ranked("", "ferry board render cells", 3)
	var wg sync.WaitGroup
	errs := make(chan string, 16)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ix := NewIndex(root, io.Discard)
			ix.refreshEvery = 0
			if got := ix.Symbols("", "Board", 3); !reflect.DeepEqual(got, wantS) {
				errs <- fmt.Sprintf("symbols %+v", got)
			}
			if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, wantR) {
				errs <- fmt.Sprintf("ranked %+v", got)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, ".qrtx", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var res string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		t.Fatalf("integrity_check = %q, %v", res, err)
	}
}

// The ranker signature drops counts built by an older ranker.
func TestStoredIndexRankerVersionRebuilds(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	ix := newTestIndex(root)
	ix.Ranked("", "ferry board render cells", 3)
	if _, err := ix.db.Exec(`UPDATE meta SET value = 'old' WHERE key = 'ranker'`); err != nil {
		t.Fatal(err)
	}
	ix.indexedReads = 0
	want := TextIndex{Root: root}.Ranked("", "ferry board render cells", 3)
	if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("after version change %+v want %+v", got, want)
	}
	if ix.indexedReads == 0 {
		t.Fatal("a ranker change must rebuild the rows")
	}
}

// TestStoredIndexParityRankBench runs the ten rank_bench rows through the
// stored index and the in-memory ranker. Each row's hits must be identical, so
// the verdict of the ranked-code-hits measurement cannot move. Opt in with
// QRTX_RANK_BENCH=1 in a full clone.
func TestStoredIndexParityRankBench(t *testing.T) {
	if os.Getenv("QRTX_RANK_BENCH") != "1" {
		t.Skip("set QRTX_RANK_BENCH=1 to compare the stored index on the rank_bench rows (needs a full clone)")
	}
	rows, err := readRankRows(rankBenchRows)
	if err != nil {
		t.Fatal(err)
	}
	var rowsFound, ranked, control int
	for _, row := range rows {
		dir := t.TempDir()
		if err := unpackCommit("../..", row.Base, dir); err != nil {
			t.Fatalf("row %s: %v", row.Name, err)
		}
		ix := newTestIndex(dir)
		want := rankText(dir, row.Request, rankBenchTop)
		got := ix.Ranked("", row.Request, rankBenchTop)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("row %s: stored %+v, in-memory %+v", row.Name, got, want)
		}
		again := ix.Ranked("", row.Request, rankBenchTop) // second lookup, rows already stored
		if !reflect.DeepEqual(again, want) {
			t.Fatalf("row %s: second lookup %+v, want %+v", row.Name, again, want)
		}
		edited := map[string]bool{}
		for _, p := range row.Edited {
			edited[p] = true
		}
		found := 0
		for _, h := range got {
			if edited[h.Path] {
				found++
			}
		}
		if found > 0 {
			rowsFound++
		}
		ranked += found
		for _, h := range largestFiles(dir, rankBenchTop) {
			if edited[h.Path] {
				control++
			}
		}
		t.Logf("row %s: %d hits identical, edited found %d", row.Name, len(got), found)
	}
	t.Logf("verdict with the stored index: %s (rows %d, ranked %d, control %d)", rankVerdict(rowsFound, ranked, control), rowsFound, ranked, control)
	if v := rankVerdict(rowsFound, ranked, control); v != "go" {
		t.Fatalf("verdict %s, want go", v)
	}
}

// F1: a symlinked source file is read through the link, so the target's stat
// decides freshness.
func TestStoredIndexSymlinkTargetEdits(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "real.go")
	os.WriteFile(target, []byte("package a\n\nfunc Place() {}\n"), 0o644)
	writeIdxTree(t, root, map[string]string{"a.go": "package a\n\nfunc Other() {}\n"})
	if err := os.Symlink(target, filepath.Join(root, "link.go")); err != nil {
		t.Skip(err)
	}
	ix := newTestIndex(root)
	text := TextIndex{Root: root}
	same := func(name string) {
		t.Helper()
		if got, want := ix.Symbols("", name, 5), text.Symbols("", name, 5); !reflect.DeepEqual(got, want) {
			t.Fatalf("Symbols(%q) = %+v, want %+v", name, got, want)
		}
	}
	same("Place")
	os.WriteFile(target, []byte("package a\n\nfunc Plxce() {}\nfunc Longer() {}\n"), 0o644)
	later := time.Now().Add(time.Hour)
	os.Chtimes(target, later, later)
	same("Place")
	same("Plxce")
	same("Longer")
	os.Remove(target) // dangling link
	same("Longer")
}

// F2: within the refresh throttle a deleted file is not a hit.
func TestStoredIndexDeletedWithinThrottle(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, map[string]string{
		"a.go": "package a\n\nfunc Alpha() {}\n// ferry board render cells\n",
		"b.go": "package a\n\nfunc Beta() {}\n// ferry board render cells\n",
	})
	ix := NewIndex(root, io.Discard) // default throttle
	if len(ix.Ranked("", "ferry board render cells", 3)) != 2 || len(ix.Symbols("", "Alpha", 3)) != 1 {
		t.Fatal("setup")
	}
	os.Remove(filepath.Join(root, "a.go"))
	want := TextIndex{Root: root}.Ranked("", "ferry board render cells", 3)
	if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("Ranked after delete %+v, want %+v", got, want)
	}
	if got := ix.Symbols("", "Alpha", 3); len(got) != 0 {
		t.Fatalf("Symbols after delete %+v", got)
	}
}

// F3: a file whose pages are damaged after a valid header is rebuilt.
func TestStoredIndexMalformedIsRebuilt(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	first := newTestIndex(root)
	want := first.Ranked("", "ferry board render cells", 3)
	first.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	first.db.Close()
	path := filepath.Join(root, ".qrtx", "index.db")
	b, _ := os.ReadFile(path)
	for i := 4096; i < len(b); i++ {
		b[i] = 0xAB
	}
	os.WriteFile(path, b, 0o644)
	var warn bytes.Buffer
	ix := NewIndex(root, &warn)
	ix.refreshEvery = 0
	for i := 0; i < 2; i++ {
		if got := ix.Ranked("", "ferry board render cells", 3); !reflect.DeepEqual(got, want) {
			t.Fatalf("after damage %+v, want %+v (warning %q)", got, want, warn.String())
		}
	}
	if ix.broken {
		t.Fatalf("damage should be rebuilt, not fall back: %q", warn.String())
	}
}

// walSize is the size of the write-ahead log next to the index, 0 when absent.
func walSize(t *testing.T, root string) int64 {
	t.Helper()
	fi, err := os.Stat(filepath.Join(root, ".qrtx", "index.db-wal"))
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatal(err)
	}
	return fi.Size()
}

// churnTree rewrites n files with content that differs on every round.
func churnTree(t *testing.T, root string, n, round int) {
	t.Helper()
	files := map[string]string{}
	for i := 0; i < n; i++ {
		var b strings.Builder
		fmt.Fprintf(&b, "package churn\n\nfunc Fn%d_%d() {}\n", i, round)
		for w := 0; w < 250; w++ {
			fmt.Fprintf(&b, "// word%d_%d_%d token%d\n", i, round, w, w%37)
		}
		files[fmt.Sprintf("churn/f%02d.go", i)] = b.String()
	}
	writeIdxTree(t, root, files)
}

// S1: the log stays bounded and the database stops growing under churn.
func TestStoredIndexWALBounded(t *testing.T) {
	root := t.TempDir()
	churnTree(t, root, 30, 0)
	ix := newTestIndex(root)
	ix.Symbols("", "Fn0_0", 3) // builds the database
	initial := walSize(t, root)
	bound := walLimit + initial // one full-tree refresh is the most a refresh writes here
	var peak, dbAt10, dbAt40 int64
	for round := 1; round <= 40; round++ {
		churnTree(t, root, 30, round)
		ix.Symbols("", fmt.Sprintf("Fn0_%d", round), 3)
		w := walSize(t, root)
		if w > peak {
			peak = w
		}
		if w > bound {
			t.Fatalf("round %d: wal %d bytes exceeds bound %d (initial build %d)", round, w, bound, initial)
		}
		fi, err := os.Stat(filepath.Join(root, ".qrtx", "index.db"))
		if err != nil {
			t.Fatal(err)
		}
		switch round {
		case 10:
			dbAt10 = fi.Size()
		case 40:
			dbAt40 = fi.Size()
		}
	}
	t.Logf("initial wal %d, peak wal %d, bound %d, db at 10 %d, db at 40 %d", initial, peak, bound, dbAt10, dbAt40)
	if dbAt40 > dbAt10 {
		t.Fatalf("database grew from %d to %d between rounds 10 and 40", dbAt10, dbAt40)
	}
}

// S2, S3, S4: a held read blocks the checkpoint without failing the refresh; a
// refresh that writes nothing leaves the log alone; the next write truncates it.
func TestStoredIndexWALHeldRead(t *testing.T) {
	root := t.TempDir()
	churnTree(t, root, 30, 0)
	var warn bytes.Buffer
	ix := NewIndex(root, &warn)
	ix.refreshEvery = 0
	ix.Symbols("", "Fn0_0", 3)

	reader, err := sql.Open("sqlite", filepath.Join(root, ".qrtx", "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	conn, err := reader.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), `BEGIN`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRowContext(t.Context(), `SELECT count(*) FROM files`).Scan(&n); err != nil {
		t.Fatal(err)
	}

	for round := 1; round <= 4; round++ {
		churnTree(t, root, 30, round)
		got := ix.Symbols("", fmt.Sprintf("Fn0_%d", round), 3)
		if len(got) != 1 {
			t.Fatalf("round %d: hits %+v", round, got)
		}
	}
	if warn.Len() != 0 {
		t.Fatalf("held read produced a warning: %q", warn.String())
	}
	held := walSize(t, root)
	if held <= walLimit {
		t.Fatalf("expected the log above %d while a read is held, got %d", walLimit, held)
	}

	if _, err := conn.ExecContext(t.Context(), `COMMIT`); err != nil {
		t.Fatal(err)
	}
	ix.Symbols("", "Fn0_4", 3) // nothing changed: no checkpoint
	if after := walSize(t, root); after != held {
		t.Fatalf("a refresh that wrote nothing changed the log: %d -> %d", held, after)
	}
	churnTree(t, root, 30, 5)
	ix.Symbols("", "Fn0_5", 3)
	if after := walSize(t, root); after > walLimit {
		t.Fatalf("next write left the log at %d, above %d", after, walLimit)
	}
	if warn.Len() != 0 {
		t.Fatalf("warning: %q", warn.String())
	}
}

// S5: an index written before this change opens without a rebuild.
func TestStoredIndexWALKeepsExistingDatabase(t *testing.T) {
	root := t.TempDir()
	writeIdxTree(t, root, parityTree())
	first := newTestIndex(root)
	first.Symbols("", "Board", 3)
	if _, err := first.db.Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES ('marker', 'kept')`); err != nil {
		t.Fatal(err)
	}
	var files int
	if err := first.db.QueryRow(`SELECT count(*) FROM files`).Scan(&files); err != nil {
		t.Fatal(err)
	}
	first.db.Close()

	var warn bytes.Buffer
	second := NewIndex(root, &warn)
	second.refreshEvery = 0
	if got := second.Symbols("", "Board", 3); len(got) == 0 {
		t.Fatal("no hits from the existing database")
	}
	var marker string
	if err := second.db.QueryRow(`SELECT value FROM meta WHERE key='marker'`).Scan(&marker); err != nil || marker != "kept" {
		t.Fatalf("database was rebuilt: marker %q, err %v", marker, err)
	}
	var after, version int
	if err := second.db.QueryRow(`SELECT count(*) FROM files`).Scan(&after); err != nil || after != files {
		t.Fatalf("files %d -> %d, err %v", files, after, err)
	}
	if err := second.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != storedSchemaVersion {
		t.Fatalf("user_version %d, err %v", version, err)
	}
	if warn.Len() != 0 {
		t.Fatalf("warning: %q", warn.String())
	}
}
