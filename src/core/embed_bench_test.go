package qrtx

import (
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// The measurement of local-embeddings: on the tree at each row's base commit,
// the edited files in the top 3 of collectCodeHits with embedMode off
// (ranked only, no embedder, Related stubbed to nil, graphSlots off) and with
// four arms: hash and model embedders, each in replace and fuse. The rule is
// fixed in the plan (D3, D11) and is not tuned here.

// embedVerdictRecorded is the verdict of the first run, set once from it:
// "off", "hash-replace", "hash-fuse", "model-replace" or "model-fuse". It is
// empty until the run has been made.
const embedVerdictRecorded = "off"

var embedArms = []string{"hash-replace", "hash-fuse", "model-replace", "model-fuse"} // tie-break order

const (
	embedBenchGain   = 3
	embedBenchRows   = 3
	embedBenchBuild  = 30 * time.Second
	embedBenchServer = "QRTX_EMBED_URL"
)

// embedVerdict applies D3. off and each arm hold the edited files in the top
// 3, per row; builds holds the first full build time of each embedder
// ("hash", "model"). It returns the arm to switch on, or "off".
func embedVerdict(off []int, arms map[string][]int, builds map[string]time.Duration) string {
	best, bestGain := "off", 0
	for _, name := range embedArms {
		v, ok := arms[name]
		if !ok || len(v) != len(off) {
			continue
		}
		gain, rows, lower := 0, 0, false
		for i := range v {
			if v[i] < off[i] {
				lower = true
			}
			if v[i] > off[i] {
				rows++
			}
			gain += v[i] - off[i]
		}
		embedder := strings.SplitN(name, "-", 2)[0]
		if lower || gain < embedBenchGain || rows < embedBenchRows || builds[embedder] > embedBenchBuild {
			continue
		}
		if gain > bestGain {
			best, bestGain = name, gain
		}
	}
	return best
}

// embedModeOf is the embedMode an arm name switches on.
func embedModeOf(verdict string) string {
	if verdict == "off" || verdict == "" {
		return "off"
	}
	return strings.SplitN(verdict, "-", 2)[1]
}

func TestEmbedVerdict(t *testing.T) {
	off := []int{1, 1, 0, 0, 0}
	secs := map[string]time.Duration{"hash": time.Second, "model": 5 * time.Second}
	for _, c := range []struct {
		name string
		arms map[string][]int
		b    map[string]time.Duration
		want string
	}{
		{"none", map[string][]int{"hash-replace": {1, 1, 0, 0, 0}}, secs, "off"},
		{"gain 3 on 3 rows", map[string][]int{"hash-replace": {2, 1, 1, 1, 0}}, secs, "hash-replace"},
		{"gain 3 on 2 rows", map[string][]int{"hash-replace": {3, 1, 1, 0, 0}}, secs, "off"},
		{"gain 2", map[string][]int{"hash-fuse": {2, 2, 0, 0, 0}}, secs, "off"},
		{"a row loses", map[string][]int{"hash-fuse": {0, 2, 1, 1, 1}}, secs, "off"},
		{"slow build", map[string][]int{"model-fuse": {2, 2, 1, 0, 0}}, map[string]time.Duration{"model": 31 * time.Second}, "off"},
		{"larger gain wins", map[string][]int{"hash-replace": {2, 2, 1, 0, 0}, "model-fuse": {2, 2, 1, 1, 0}}, secs, "model-fuse"},
		{"tie goes to hash then replace", map[string][]int{"model-replace": {2, 2, 1, 0, 0}, "hash-fuse": {2, 2, 1, 0, 0}, "hash-replace": {2, 2, 1, 0, 0}}, secs, "hash-replace"},
	} {
		if got := embedVerdict(off, c.arms, c.b); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if embedModeOf("hash-fuse") != "fuse" || embedModeOf("off") != "off" || embedModeOf("model-replace") != "replace" {
		t.Error("embedModeOf")
	}
}

// TestEmbedModeIsVerdict holds the shipped embedMode to the recorded verdict.
func TestEmbedModeIsVerdict(t *testing.T) {
	if embedVerdictRecorded == "" {
		t.Skip("no verdict recorded yet")
	}
	if want := embedModeOf(embedVerdictRecorded); embedMode != want {
		t.Fatalf("embedMode %q, the recorded verdict %q wants %q", embedMode, embedVerdictRecorded, want)
	}
}

// recordEmbedder counts the calls and errors of the embedder it wraps.
type recordEmbedder struct {
	Embedder
	mu    sync.Mutex
	calls int
	errs  []error
}

func (r *recordEmbedder) Embed(texts []string) ([][]float32, error) {
	vs, err := r.Embedder.Embed(texts)
	r.mu.Lock()
	r.calls++
	if err != nil {
		r.errs = append(r.errs, err)
	}
	r.mu.Unlock()
	return vs, err
}

// embedHits is collectCodeHits with a stored index on dir, embedMode set to
// mode and the embedder e (nil for off) installed for the call, graphSlots off
// and Related stubbed to nil. It restores the globals before it returns.
func embedHits(t *testing.T, ix *StoredIndex, e Embedder, mode, band, request string) []CodeHit {
	t.Helper()
	index, related, symbol, embedding, ranked, oldMode, oldSlots := codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits, embedMode, graphSlots
	defer func() {
		codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits, embedMode, graphSlots = index, related, symbol, embedding, ranked, oldMode, oldSlots
		ix.SetEmbedder(nil)
	}()
	ix.SetEmbedder(e)
	codeIndex, embedMode, graphSlots = ix, mode, "off"
	querySymbolHits, queryEmbeddingHits, queryRankedHits = indexSymbolHits, indexEmbeddingHits, indexRankedHits
	queryRelatedHits = func(_, _ string, _ int) []CodeHit { return nil }
	return collectCodeHits(band, "embed-bench", request)
}

// TestEmbedBench runs the embedding column on this repository's history.
func TestEmbedBench(t *testing.T) {
	if os.Getenv("QRTX_RANK_BENCH") != "1" {
		t.Skip("set QRTX_RANK_BENCH=1 to run the embedding measurement (needs a full clone and, for the model arms, " + embedBenchServer + ")")
	}
	server := os.Getenv(embedBenchServer)
	if server == "" {
		t.Fatalf("%s must name the local embedding server: all four arms must run or there is no verdict", embedBenchServer)
	}
	model := os.Getenv("QRTX_EMBED_MODEL")
	if model == "" {
		model = "bge-small-en-v1.5"
	}
	rows, err := readRankRows(rankBenchRows)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != rankBenchRowsLen {
		t.Fatalf("%d rows, want %d", len(rows), rankBenchRowsLen)
	}
	off := []int{}
	arms := map[string][]int{}
	builds := map[string]time.Duration{}
	var recorders []*recordEmbedder
	var edited int
	for _, row := range rows {
		dir := t.TempDir()
		if err := unpackCommit("../..", row.Base, dir); err != nil {
			t.Fatalf("row %s: %v", row.Name, err)
		}
		want := map[string]bool{}
		for _, p := range row.Edited {
			want[p] = true
		}
		ix := NewIndex(dir, io.Discard)
		ix.refreshEvery = 0
		ix.Symbols("", "EmbedBenchWarmUp", 1) // builds the index
		band := proposeBand(row.Request, 0, false)
		count := func(hits []CodeHit) int {
			n := 0
			for _, h := range hits {
				if want[h.Path] {
					n++
				}
			}
			return n
		}
		hits := embedHits(t, ix, nil, "off", band, row.Request)
		o := count(hits)
		off = append(off, o)
		t.Logf("row %s band %s edited %d: off %d  %s", row.Name, band, len(row.Edited), o, describeHits(hits))
		hashE := &recordEmbedder{Embedder: newHashEmbedder()}
		modelE, err := newHTTPEmbedder(server, model)
		if err != nil {
			t.Fatal(err)
		}
		modelR := &recordEmbedder{Embedder: modelE}
		recorders = append(recorders, hashE, modelR)
		for _, g := range []struct {
			name string
			e    Embedder
		}{{"hash", hashE}, {"model", modelR}} {
			if g.e.ID() == "" {
				t.Fatalf("the %s embedder is unusable, so there is no verdict (repair and rerun)", g.name)
			}
			start := time.Now()
			ix.SetEmbedder(g.e)
			ix.Semantic("", row.Request, 3) // builds the vectors
			ix.SetEmbedder(nil)
			if took := time.Since(start); took > builds[g.name] {
				builds[g.name] = took
			}
			var size int64
			if fi, err := os.Stat(ix.file()); err == nil {
				size = fi.Size()
			}
			t.Logf("  %s vectors: first build %s, index file %d bytes", g.name, time.Since(start).Round(time.Millisecond), size)
			for _, mode := range []string{"replace", "fuse"} {
				name := g.name + "-" + mode
				hits := embedHits(t, ix, g.e, mode, band, row.Request)
				n := count(hits)
				arms[name] = append(arms[name], n)
				t.Logf("  %-13s %d  %s", name, n, describeHits(hits))
			}
		}
		edited += len(row.Edited)
	}
	for _, r := range recorders {
		if len(r.errs) > 0 {
			t.Fatalf("embedder error during the run, so there is no verdict (repair and rerun): %v", r.errs[0])
		}
	}
	sum := func(xs []int) (n int) {
		for _, x := range xs {
			n += x
		}
		return n
	}
	t.Logf("totals: edited files in the top %d: off %d of %d edited", rankBenchTop, sum(off), edited)
	for _, name := range embedArms {
		t.Logf("  %-13s %d", name, sum(arms[name]))
	}
	t.Logf("first build, slowest row: hash %s, model %s", builds["hash"].Round(time.Millisecond), builds["model"].Round(time.Millisecond))
	t.Logf("verdict: %s", embedVerdict(off, arms, builds))
}
