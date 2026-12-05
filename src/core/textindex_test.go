package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTextIndexSymbols(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("game/board.go", "package game\n\n// Board holds cells.\ntype Board struct{}\n\nfunc (b *Board) Place() {}\n")
	write("game/board_test.go", "package game\n\nfunc Place() {}\n")
	write("web/ui.ts", "export function renderBoard() {}\n")
	write("node_modules/x/index.js", "function renderBoard() {}\n")
	write("notes.md", "func Board\n")
	ix := TextIndex{Root: root}

	hits := ix.Symbols("", "Board", 5)
	if len(hits) != 1 || hits[0].Path != "game/board.go" || hits[0].Line != 4 {
		t.Fatalf("Board hits %+v", hits)
	}
	hits = ix.Symbols("", "Place", 5)
	if len(hits) != 1 || hits[0].Path != "game/board.go" || hits[0].Line != 6 {
		t.Fatalf("Place hits %+v (method def, test file skipped)", hits)
	}
	hits = ix.Symbols("", "renderBoard", 5)
	if len(hits) != 1 || hits[0].Path != "web/ui.ts" {
		t.Fatalf("renderBoard hits %+v (node_modules skipped)", hits)
	}
	if got := ix.Symbols("", "Bo.rd", 5); got != nil {
		t.Fatalf("non-identifier should not search: %+v", got)
	}
	if got := ix.Symbols("", "Board", 0); got != nil {
		t.Fatalf("limit 0: %+v", got)
	}
}

// Propose code lookups use the installed TextIndex for exact names.
func TestTextIndexFeedsProposeCodeHits(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "game"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "game", "board.go"), []byte("package game\n\ntype BoardState [9]byte\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev, prevSym := codeIndex, querySymbolHits
	SetCodeIndex(TextIndex{Root: root})
	querySymbolHits = indexSymbolHits // TestMain stubs it
	t.Cleanup(func() { codeIndex, querySymbolHits = prev, prevSym })
	hits := collectCodeHits("context", "demo", "report a winner on BoardState")
	if len(hits) != 1 || hits[0].Path != "game/board.go" || hits[0].Source != "symbol" {
		t.Fatalf("hits %+v", hits)
	}
}

// rankedFake is a CodeIndex with ranked search. It records what it was asked.
type rankedFake struct {
	plainFake
	ranked []CodeHit
}

func (f *rankedFake) Ranked(_, query string, limit int) []CodeHit {
	f.calls = append(f.calls, fmt.Sprintf("ranked %q %d", query, limit))
	if len(f.ranked) > limit {
		return f.ranked[:limit]
	}
	return f.ranked
}

// plainFake is a CodeIndex without the optional interface.
type plainFake struct {
	symbols []CodeHit
	calls   []string
}

func (f *plainFake) Related(_, query string, limit int) []CodeHit {
	f.calls = append(f.calls, fmt.Sprintf("related %q %d", query, limit))
	return nil
}

func (f *plainFake) Symbols(_, name string, limit int) []CodeHit {
	f.calls = append(f.calls, fmt.Sprintf("symbols %q %d", name, limit))
	if len(f.symbols) > limit {
		return f.symbols[:limit]
	}
	return f.symbols
}

func (f *plainFake) Semantic(_, query string, limit int) []CodeHit {
	f.calls = append(f.calls, fmt.Sprintf("semantic %q %d", query, limit))
	return nil
}

// useCodeIndex installs ci with the real lookups, which TestMain stubs.
func useCodeIndex(t *testing.T, ci CodeIndex) {
	t.Helper()
	index, related, symbol, embedding := codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits
	t.Cleanup(func() {
		codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits = index, related, symbol, embedding
	})
	SetCodeIndex(ci)
	queryRelatedHits, querySymbolHits, queryEmbeddingHits = indexRelatedHits, indexSymbolHits, indexEmbeddingHits
}

func TestCollectCodeHitsRanked(t *testing.T) {
	text := func(path string, line int) CodeHit { return CodeHit{Path: path, Line: line, Source: "text"} }
	ranked := []CodeHit{{Path: "a.go", Line: 1}, {Path: "b.go", Line: 2}, {Path: "c.go", Line: 3}}

	t.Run("every band, raw request, three hits", func(t *testing.T) {
		const request = "stale claims at https://example.com/a_b"
		for _, band := range []string{"simple", "context", "goldfish"} {
			f := &rankedFake{ranked: ranked}
			useCodeIndex(t, f)
			got := collectCodeHits(band, "demo", request)
			want := []CodeHit{text("a.go", 1), text("b.go", 2), text("c.go", 3)}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: hits %+v", band, got)
			}
			if calls := []string{fmt.Sprintf("ranked %q 3", request)}; !reflect.DeepEqual(f.calls, calls) {
				t.Fatalf("%s: calls %q", band, f.calls)
			}
		}
	})
	t.Run("simple skips the exact lookups", func(t *testing.T) {
		f := &rankedFake{ranked: ranked[:1]}
		useCodeIndex(t, f)
		got := collectCodeHits("simple", "demo", "fix BoardState")
		if !reflect.DeepEqual(got, []CodeHit{text("a.go", 1)}) || !reflect.DeepEqual(f.calls, []string{`ranked "fix BoardState" 3`}) {
			t.Fatalf("hits %+v calls %q", got, f.calls)
		}
	})
	t.Run("exact hits fill every slot", func(t *testing.T) {
		f := &rankedFake{ranked: ranked}
		f.symbols = []CodeHit{{Path: "x.go"}, {Path: "y.go"}, {Path: "z.go"}}
		useCodeIndex(t, f)
		for _, h := range collectCodeHits("context", "demo", "fix BoardState") {
			if h.Source != "symbol" {
				t.Fatalf("hit %+v", h)
			}
		}
		if !reflect.DeepEqual(f.calls, []string{`symbols "BoardState" 3`}) {
			t.Fatalf("calls %q", f.calls)
		}
	})
	t.Run("one free slot, top file already listed", func(t *testing.T) {
		f := &rankedFake{ranked: ranked}
		f.symbols = []CodeHit{{Path: "a.go", Line: 9}, {Path: "y.go", Line: 4}}
		useCodeIndex(t, f)
		got := collectCodeHits("context", "demo", "fix BoardState")
		want := []CodeHit{{Path: "a.go", Line: 9, Source: "symbol"}, {Path: "y.go", Line: 4, Source: "symbol"}, text("b.go", 2)}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("hits %+v", got)
		}
		calls := []string{`symbols "BoardState" 3`, `related "BoardState" 1`, `semantic "BoardState" 1`, `ranked "fix BoardState" 3`}
		if !reflect.DeepEqual(f.calls, calls) {
			t.Fatalf("calls %q", f.calls)
		}
	})
	t.Run("index without ranked search", func(t *testing.T) {
		for _, c := range []struct {
			band, request string
			calls         []string
		}{
			{"context", "stale claims stay open", nil},
			{"simple", "fix BoardState", nil},
			{"context", "fix BoardState", []string{`symbols "BoardState" 3`, `related "BoardState" 3`, `semantic "BoardState" 3`}},
		} {
			f := &plainFake{}
			useCodeIndex(t, f)
			if got := collectCodeHits(c.band, "demo", c.request); got != nil || !reflect.DeepEqual(f.calls, c.calls) {
				t.Fatalf("%s %q: hits %+v calls %q", c.band, c.request, got, f.calls)
			}
		}
	})
	t.Run("no index", func(t *testing.T) {
		useCodeIndex(t, nil)
		if got := collectCodeHits("context", "demo", "stale claims"); got != nil {
			t.Fatalf("hits %+v", got)
		}
	})
}

func TestTextIndexRanked(t *testing.T) {
	root := rankRepo(t, map[string]string{"sync/claims.go": "package sync\n\n// A stale claim expires.\n"})
	useCodeIndex(t, TextIndex{Root: root})
	got := collectCodeHits("context", "demo", "stale claims stay open")
	if want := []CodeHit{{Path: "sync/claims.go", Line: 3, Source: "text"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("hits %+v", got)
	}
}
