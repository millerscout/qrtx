package qrtx

import (
	"reflect"
	"testing"
)

// stubEmbed is a CodeIndex with a Ranked lookup and a Semantic lookup that
// records the limits it was asked for.
type stubEmbed struct {
	ranked, sem []CodeHit
	semLimits   *[]int
}

func (stubEmbed) Related(_, _ string, _ int) []CodeHit { return nil }
func (stubEmbed) Symbols(_, _ string, _ int) []CodeHit { return nil }
func (s stubEmbed) Semantic(_, _ string, limit int) []CodeHit {
	if s.semLimits != nil {
		*s.semLimits = append(*s.semLimits, limit)
	}
	if limit < len(s.sem) {
		return s.sem[:limit]
	}
	return s.sem
}
func (s stubEmbed) Ranked(_, _ string, limit int) []CodeHit {
	if limit < len(s.ranked) {
		return s.ranked[:limit]
	}
	return s.ranked
}

func hitList(ps ...string) []CodeHit {
	var out []CodeHit
	for _, p := range ps {
		out = append(out, CodeHit{Path: p, Line: 1})
	}
	return out
}

func embedModeHits(t *testing.T, ci CodeIndex, mode, band, request string) []CodeHit {
	t.Helper()
	oldIndex, oldMode, oldEmbed, oldSlots := codeIndex, embedMode, queryEmbeddingHits, graphSlots
	defer func() { codeIndex, embedMode, queryEmbeddingHits, graphSlots = oldIndex, oldMode, oldEmbed, oldSlots }()
	codeIndex, embedMode, graphSlots = ci, mode, "off"
	queryEmbeddingHits = indexEmbeddingHits
	return collectCodeHits(band, "p", request)
}

// S7: replace fills empty slots and replaces only the third hit.
func TestCollectCodeHitsEmbedModeReplace(t *testing.T) {
	eq := func(t *testing.T, got []CodeHit, want ...string) {
		t.Helper()
		if g := hitPaths(got); !reflect.DeepEqual(g, want) {
			t.Fatalf("got %v want %v", g, want)
		}
	}
	// fewer than 3: fill, no duplicates
	got := embedModeHits(t, stubEmbed{ranked: hitList("a.go", "b.go"), sem: hitList("a.go", "e.go", "f.go")}, "replace", "simple", "request text")
	eq(t, got, "a.go", "b.go", "e.go")
	if got[2].Source != "embedding" {
		t.Fatalf("source %q", got[2].Source)
	}
	// exactly 3: the best unlisted embedding hit takes the third slot
	got = embedModeHits(t, stubEmbed{ranked: hitList("a.go", "b.go", "c.go"), sem: hitList("a.go", "e.go", "f.go")}, "replace", "simple", "request text")
	eq(t, got, "a.go", "b.go", "e.go")
	// every embedding hit already listed: unchanged
	got = embedModeHits(t, stubEmbed{ranked: hitList("a.go", "b.go", "c.go"), sem: hitList("a.go", "b.go", "c.go")}, "replace", "simple", "request text")
	eq(t, got, "a.go", "b.go", "c.go")
	// nothing ranked: embedding hits fill
	got = embedModeHits(t, stubEmbed{sem: hitList("e.go", "f.go")}, "replace", "simple", "request text")
	eq(t, got, "e.go", "f.go")
}

// S8: fuse ranks a file in both lists above a file in one, never repeats a
// file, and without embedding hits keeps the ranked order.
func TestCollectCodeHitsEmbedModeFuse(t *testing.T) {
	eq := func(t *testing.T, got []CodeHit, want ...string) {
		t.Helper()
		if g := hitPaths(got); !reflect.DeepEqual(g, want) {
			t.Fatalf("got %v want %v", g, want)
		}
	}
	got := embedModeHits(t, stubEmbed{ranked: hitList("a.go", "b.go", "c.go", "d.go"), sem: hitList("d.go", "e.go", "a.go")}, "fuse", "simple", "request text")
	eq(t, got, "a.go", "d.go", "b.go")
	got = embedModeHits(t, stubEmbed{ranked: hitList("a.go", "b.go", "c.go", "d.go")}, "fuse", "simple", "request text")
	eq(t, got, "a.go", "b.go", "c.go")
}

func TestFuse(t *testing.T) {
	a, b := hitList("a", "b", "c"), hitList("c", "d")
	if got := hitPaths(fuseHits(a, b)); !reflect.DeepEqual(got, []string{"c", "a", "b", "d"}) {
		t.Fatalf("got %v", got)
	}
	if got := hitPaths(fuseHits(a, nil)); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("one list: %v", got)
	}
	if got := hitPaths(fuseHits(nil, b)); !reflect.DeepEqual(got, []string{"c", "d"}) {
		t.Fatalf("other list: %v", got)
	}
	if got := fuseHits(nil, nil); len(got) != 0 {
		t.Fatalf("empty: %v", got)
	}
}

// S9: embedMode off returns what the function returned before, with an
// embedder-bearing index too; replace and fuse return the same list on an
// index whose Semantic returns nothing.
func TestCollectCodeHitsEmbedModeOffUnchanged(t *testing.T) {
	plain := stubEmbed{ranked: hitList("a.go", "b.go", "c.go"), sem: hitList("e.go", "f.go")}
	for _, c := range []struct{ band, request string }{
		{"simple", "ferry board render cells"},
		{"context", "fix the RenderBoard handler"},
		{"simple", "x"},
	} {
		off := embedModeHits(t, plain, "off", c.band, c.request)
		// before this change: Ranked asked for 3, nothing else without tokens
		if c.request != "fix the RenderBoard handler" {
			if g := hitPaths(off); !reflect.DeepEqual(g, []string{"a.go", "b.go", "c.go"}) {
				t.Fatalf("%q off: %v", c.request, g)
			}
		}
		silent := stubEmbed{ranked: plain.ranked}
		for _, mode := range []string{"replace", "fuse"} {
			got := embedModeHits(t, silent, mode, c.band, c.request)
			want := embedModeHits(t, silent, "off", c.band, c.request)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%q %s: %v want %v", c.request, mode, hitPaths(got), hitPaths(want))
			}
		}
	}
	// TextIndex has no semantic hits and no embedding step.
	root := t.TempDir()
	writeIdxTree(t, root, semanticTree())
	ti := TextIndex{Root: root}
	want := embedModeHits(t, ti, "off", "simple", "sync marks notice session")
	for _, mode := range []string{"replace", "fuse"} {
		if got := embedModeHits(t, ti, mode, "simple", "sync marks notice session"); !reflect.DeepEqual(got, want) {
			t.Fatalf("TextIndex %s: %v want %v", mode, got, want)
		}
	}
}

// S11: the lookup runs once; with off the token-branch call stays.
func TestCollectCodeHitsEmbedModeLookupOnce(t *testing.T) {
	request := "fix the RenderBoard handler for ferry board cells"
	for _, c := range []struct {
		mode string
		want []int
	}{
		{"off", []int{3}},
		{"replace", []int{6}},
		{"fuse", []int{fuseAsk}},
	} {
		var limits []int
		ci := stubEmbed{semLimits: &limits}
		got := embedModeHits(t, ci, c.mode, "context", request)
		if len(got) != 0 {
			t.Fatalf("%s: %v", c.mode, got)
		}
		if !reflect.DeepEqual(limits, c.want) {
			t.Fatalf("%s: Semantic asked with %v, want %v", c.mode, limits, c.want)
		}
	}
}
