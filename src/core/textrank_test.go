package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func rankRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func rankPaths(hits []CodeHit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Path)
	}
	return out
}

func TestTextRankTerms(t *testing.T) {
	got := rankTerms("The StaleClaims of sync_claims2, HTTPServer: as is; ids and gas café")
	want := []string{"stale", "claim", "sync", "claims2", "httpserver", "ids", "gas", "caf"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("terms=%q want %q", got, want)
	}
	// Stop words go before the trailing s: "uses" is not a stop word, so it stays as "use".
	if got := rankTerms("uses"); !reflect.DeepEqual(got, []string{"use"}) {
		t.Fatalf("uses=%q", got)
	}
	got = rankRequestTerms("stale HTTPS://example.com/stale/other claim [x](http://a.io/zzz) claim ssh://host/repo")
	want = []string{"stale", "claim", "ssh", "host", "repo"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request terms=%q want %q", got, want)
	}
}

func TestTextRankCandidates(t *testing.T) {
	const body = "// stale claim\n"
	root := rankRepo(t, map[string]string{
		"src.go":               body,
		"src_test.go":          body,
		"tests/helper.ts":      body,
		".env":                 body,
		"stale.json":           body,
		"app.min.js":           body,
		"node_modules/a.go":    body,
		"sdd/a.go":             body,
		".hidden/a.go":         body,
		"big.go":               body + strings.Repeat("x", touchMaxFileSize),
		"web/claim.spec.js":    body,
		"scripts/test_sync.py": body,
	})
	outside := rankRepo(t, map[string]string{"out.go": body})
	if err := os.Symlink(filepath.Join(outside, "out.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	got := rankPaths(rankText(root, "stale claim", 10))
	if !reflect.DeepEqual(got, []string{"src.go"}) {
		t.Fatalf("paths=%q", got)
	}
}

func TestTextRankOrderAndLine(t *testing.T) {
	root := rankRepo(t, map[string]string{
		"sync_claims.go": "package a\n\n// sync\ntype StaleClaim struct{} // sync claim\n// stale sync claims\nfunc StaleClaim2() {}\n",
		"b.go":           "package a\n// stale\n",
		"c.go":           "package a\n// claims\n",
		"d.go":           "package a\n// sync\n",
		"e.go":           "package a\n// stale\n" + strings.Repeat("// filler words here\n", 40) + "// sync\n",
		"twin_b.go":      "package a\n// stale sync\n",
		"twin_a.go":      "package a\n// stale sync\n",
	})
	first := rankText(root, "stale sync claims", 5)
	want := []string{"sync_claims.go", "twin_a.go", "twin_b.go", "e.go"}
	if !reflect.DeepEqual(rankPaths(first), want) {
		t.Fatalf("paths=%q want %q", rankPaths(first), want)
	}
	// Line 4 is the first with all three terms; line 5 holds as many.
	if first[0].Line != 4 {
		t.Fatalf("line=%d", first[0].Line)
	}
	for i := 0; i < 20; i++ {
		if again := rankText(root, "stale sync claims", 5); !reflect.DeepEqual(again, first) {
			t.Fatalf("run %d: %v != %v", i, again, first)
		}
	}
	if got := rankText(root, "stale sync claims", 2); len(got) != 2 {
		t.Fatalf("limit: %v", got)
	}
}

func TestTextRankPathOnlyMatchIsLineOne(t *testing.T) {
	root := rankRepo(t, map[string]string{"stale_claim.go": "package a\n"})
	got := rankText(root, "stale claim", 3)
	if !reflect.DeepEqual(got, []CodeHit{{Path: "stale_claim.go", Line: 1}}) {
		t.Fatalf("hits=%v", got)
	}
}

func TestTextRankTermFloor(t *testing.T) {
	root := rankRepo(t, map[string]string{
		"github.go": "// github madhan token reducer https\n",
		"one.go":    "// stale stale stale\n",
	})
	if got := rankText(root, "https://github.com/Madhan230205/token-reducer", 3); got != nil {
		t.Fatalf("URL only: %v", got)
	}
	if got := rankText(root, "stale heartbeat", 3); got != nil {
		t.Fatalf("one distinct term: %v", got)
	}

	files := map[string]string{"rare.go": "// heartbeat common\n"}
	for i := 0; i < 8; i++ {
		files[fmt.Sprintf("f%d.go", i)] = "// common\n"
	}
	// Nine candidates: the common term still counts.
	if got := rankPaths(rankText(rankRepo(t, files), "heartbeat common", 3)); !reflect.DeepEqual(got, []string{"rare.go"}) {
		t.Fatalf("nine files: %q", got)
	}
	// Ten candidates and more than half hold it: it no longer counts.
	files["f8.go"] = "// common\n"
	if got := rankText(rankRepo(t, files), "heartbeat common", 3); got != nil {
		t.Fatalf("ten files: %v", got)
	}
	// Two counting terms pass, and the common term still adds to the score:
	// at equal length and rare terms, alt.go would win the tie by path.
	files["alt.go"] = "// heartbeat lease filler\n"
	files["rare.go"] = "// heartbeat lease common\n"
	got := rankPaths(rankText(rankRepo(t, files), "heartbeat lease common", 3))
	if !reflect.DeepEqual(got, []string{"rare.go", "alt.go"}) {
		t.Fatalf("common scores: %q", got)
	}
}

func TestTextRankReturnsNothing(t *testing.T) {
	root := rankRepo(t, map[string]string{
		"a.go": "// stale claim\n",
		"b.go": "// stale claim\n",
	})
	for _, request := range []string{"", "stale", "stale stale the of"} {
		if got := rankText(root, request, 3); got != nil {
			t.Fatalf("%q: %v", request, got)
		}
	}
	if got := rankText(root, "stale claim", 0); got != nil {
		t.Fatalf("limit 0: %v", got)
	}
	if got := rankText("", "stale claim", 3); got != nil {
		t.Fatalf("no root: %v", got)
	}

	files, bytes := rankMaxFiles, rankMaxBytes
	t.Cleanup(func() { rankMaxFiles, rankMaxBytes = files, bytes })
	rankMaxFiles = 1
	if got := rankText(root, "stale claim", 3); got != nil {
		t.Fatalf("file limit: %v", got)
	}
	rankMaxFiles, rankMaxBytes = 2, 29
	if got := rankText(root, "stale claim", 3); got != nil {
		t.Fatalf("byte limit: %v", got)
	}
	rankMaxBytes = 30
	if got := rankText(root, "stale claim", 3); len(got) != 2 {
		t.Fatalf("at the limits: %v", got)
	}
}

func TestTextRankSkipsUnreadable(t *testing.T) {
	root := rankRepo(t, map[string]string{
		"a.go": "// stale claim\n",
		"b.go": "// stale claim\n",
	})
	locked := filepath.Join(root, "a.go")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	if _, err := os.ReadFile(locked); err == nil {
		t.Skip("file is still readable (running as root, or no permissions on this system)")
	}
	if got := rankPaths(rankText(root, "stale claim", 3)); !reflect.DeepEqual(got, []string{"b.go"}) {
		t.Fatalf("paths=%q", got)
	}
}
