package qrtx

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The measurement of rank-bench-wider: on the tree at each row's base commit,
// how do seven arms compare with ranked-only on the edited files in the top 3
// and on what the agent reads next? The rule is fixed in the plan (D3) before
// the first run and is not tuned here.

const wideRowsMin = 40 // the 10 old rows plus at least 30 built from archived changes

// wideOldNames are the first rows of the file, in order: the earlier verdicts
// are about them.
var wideOldNames = []string{
	"propose-grounded-any-layout", "tracker-standard", "tracker-providers", "tracker-sync",
	"global-session-hooks", "no-legacy-sdd", "sync-hardening", "sync-marks",
	"tracker-precedence", "tracker-review-fixes",
}

// wideArms is the order arms are printed in; "ranked-only" is the baseline.
var wideArms = []string{"graph", "fill", "replace", "hash-replace", "hash-fuse", "model-replace", "model-fuse"}

// wideResult is one arm over all rows: edited files found in the top 3 per row,
// and the words and bytes of the files those hits point at.
type wideResult struct {
	found []int
	words int
	bytes int
}

// wideTop3 cuts a hit list to the first rankBenchTop hits.
func wideTop3(hits []CodeHit) []CodeHit {
	if len(hits) > rankBenchTop {
		return hits[:rankBenchTop]
	}
	return hits
}

// wideFound counts the edited files among the top 3 hits.
func wideFound(hits []CodeHit, edited map[string]bool) int {
	n := 0
	for _, h := range wideTop3(hits) {
		if edited[h.Path] {
			n++
		}
	}
	return n
}

// wideCost is the words and bytes of the files the top 3 hits point at, read
// from dir: what the agent reads next. A file that cannot be read counts 0.
func wideCost(dir string, hits []CodeHit) (words, size int) {
	for _, h := range wideTop3(hits) {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(h.Path)))
		if err != nil {
			continue
		}
		words += len(strings.Fields(string(b)))
		size += len(b)
	}
	return words, size
}

// wideVerdict applies D3: go when the arm finds at least 3 more edited files
// than the baseline in total, is lower on at most 1 row, and its words satisfy
// arm*100 <= base*110 on integers.
func wideVerdict(base, arm wideResult) string {
	gain, lost := 0, 0
	for i := range arm.found {
		gain += arm.found[i] - base.found[i]
		if arm.found[i] < base.found[i] {
			lost++
		}
	}
	if gain >= 3 && lost <= 1 && arm.words*100 <= base.words*110 {
		return "go"
	}
	return "off"
}

func TestWideVerdict(t *testing.T) {
	base := wideResult{found: []int{1, 1, 0, 0}, words: 1000}
	for _, c := range []struct {
		name string
		arm  wideResult
		want string
	}{
		{"gain 3", wideResult{[]int{2, 2, 1, 0}, 1000, 0}, "go"},
		{"gain 2", wideResult{[]int{2, 2, 0, 0}, 1000, 0}, "off"},
		{"one row lost", wideResult{[]int{0, 3, 1, 1}, 1000, 0}, "go"},
		{"two rows lost", wideResult{[]int{0, 0, 3, 3}, 1000, 0}, "off"},
		{"cost 110 percent", wideResult{[]int{2, 2, 1, 0}, 1100, 0}, "go"},
		{"cost 111 percent", wideResult{[]int{2, 2, 1, 0}, 1101, 0}, "off"},
		{"no change", base, "off"},
	} {
		if got := wideVerdict(base, c.arm); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWideCost(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"a.go": "one two three", "b.go": "four five", "c.go": "six", "d.go": "seven eight nine ten"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	small := []CodeHit{{Path: "a.go"}, {Path: "b.go"}}
	big := []CodeHit{{Path: "a.go"}, {Path: "d.go"}, {Path: "b.go"}, {Path: "c.go"}}
	sw, _ := wideCost(dir, small)
	bw, bb := wideCost(dir, big)
	if sw != 5 || bw != 3+4+2 || bb != len("one two three")+len("seven eight nine ten")+len("four five") {
		t.Fatalf("words %d and %d, bytes %d", sw, bw, bb)
	}
	if wideFound(big, map[string]bool{"c.go": true, "a.go": true}) != 1 {
		t.Fatal("a hit past the top 3 was counted")
	}
	if w, _ := wideCost(dir, []CodeHit{{Path: "missing.go"}}); w != 0 {
		t.Fatal("an unreadable file has a cost")
	}
}

// TestTakeRankRows is the boundary of the count floors (S2).
func TestTakeRankRows(t *testing.T) {
	for _, c := range []struct {
		have, need int
		ok         bool
	}{{9, rankBenchRowsLen, false}, {10, rankBenchRowsLen, true}, {52, rankBenchRowsLen, true}, {39, wideRowsMin, false}, {40, wideRowsMin, true}} {
		got, err := takeRankRows(make([]rankRow, c.have), c.need)
		if (err == nil) != c.ok || (c.ok && len(got) != c.need) {
			t.Errorf("%d rows, floor %d: got %d rows, err %v", c.have, c.need, len(got), err)
		}
	}
}

// TestRankRowsFile holds the rows file to Q1 and Q2: the old rows first, in
// order, and enough rows behind them.
func TestRankRowsFile(t *testing.T) {
	rows, err := readRankRows(rankBenchRows)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < wideRowsMin {
		t.Fatalf("%d rows, want at least %d", len(rows), wideRowsMin)
	}
	for i, name := range wideOldNames {
		if rows[i].Name != name {
			t.Fatalf("row %d is %s, want %s", i+1, rows[i].Name, name)
		}
	}
	seen := map[string]bool{}
	for i, row := range rows {
		if seen[row.Name] {
			t.Fatalf("duplicate row %s", row.Name)
		}
		seen[row.Name] = true
		if i >= rankBenchRowsLen && (len(row.Edited) < 2 || len(row.Edited) > 20 || row.Name == "" || row.Base == "" || len(row.Request) < 80) {
			t.Fatalf("row %s: %d edited files (want 2 to 20), base %q, request of %d bytes (want 80 or more)", row.Name, len(row.Edited), row.Base, len(row.Request))
		}
	}
	if got := len(oldRankRows(t)); got != rankBenchRowsLen {
		t.Fatalf("oldRankRows returned %d rows", got)
	}
}

// TestWiderBench runs the seven arms on this repository's history.
func TestWiderBench(t *testing.T) {
	if os.Getenv("QRTX_RANK_BENCH") != "1" {
		t.Skip("set QRTX_RANK_BENCH=1 to run the wider measurement (needs a full clone)")
	}
	rows, err := readRankRows(rankBenchRows)
	if err != nil {
		t.Fatal(err)
	}
	firstRankRows(t, rows, wideRowsMin) // the floor check; the bench reads every row
	// Whether the model arms run is decided once, before row 1 (D5).
	server := os.Getenv(embedBenchServer)
	model := os.Getenv("QRTX_EMBED_MODEL")
	if model == "" {
		model = "bge-small-en-v1.5"
	}
	arms := map[string]*wideResult{"ranked-only": {}}
	for _, name := range wideArms {
		if server == "" && strings.HasPrefix(name, "model-") {
			continue
		}
		arms[name] = &wideResult{}
	}
	hashE := &recordEmbedder{Embedder: newHashEmbedder()}
	recorders := []*recordEmbedder{hashE}
	var modelE *recordEmbedder
	if server != "" {
		e, err := newHTTPEmbedder(server, model)
		if err != nil {
			t.Fatal(err)
		}
		modelE = &recordEmbedder{Embedder: e}
		recorders = append(recorders, modelE)
		if modelE.ID() == "" {
			t.Fatal("the model embedder is unusable, so there is no verdict (repair and rerun)")
		}
	}
	var edited int
	for _, row := range rows {
		dir := t.TempDir()
		if err := unpackCommit("../..", row.Base, dir); err != nil {
			t.Fatalf("row %s: %v", row.Name, err)
		}
		want := map[string]bool{}
		for _, p := range row.Edited {
			if info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err != nil || !info.Mode().IsRegular() {
				t.Fatalf("row %s: %s is not a file at %s", row.Name, p, row.Base)
			}
			want[p] = true
		}
		ix := NewIndex(dir, io.Discard)
		ix.refreshEvery = 0
		ix.Symbols("", "WiderBenchWarmUp", 1) // builds the index
		band := proposeBand(row.Request, 0, false)
		hitsOf := map[string][]CodeHit{
			"ranked-only":  graphHits(t, ix, band, row.Request, "off"),
			"graph":        graphHits(t, ix, band, row.Request, "on"),
			"fill":         slotsHits(t, ix, band, row.Request, "fill"),
			"replace":      slotsHits(t, ix, band, row.Request, "replace"),
			"hash-replace": embedHits(t, ix, hashE, "replace", band, row.Request),
			"hash-fuse":    embedHits(t, ix, hashE, "fuse", band, row.Request),
		}
		if modelE != nil {
			hitsOf["model-replace"] = embedHits(t, ix, modelE, "replace", band, row.Request)
			hitsOf["model-fuse"] = embedHits(t, ix, modelE, "fuse", band, row.Request)
		}
		t.Logf("row %s band %s edited %d", row.Name, band, len(row.Edited))
		for _, name := range append([]string{"ranked-only"}, wideArms...) {
			res, ok := arms[name]
			if !ok {
				continue
			}
			hits := hitsOf[name]
			n := wideFound(hits, want)
			words, size := wideCost(dir, hits)
			res.found = append(res.found, n)
			res.words += words
			res.bytes += size
			t.Logf("  %-13s found %d words %d bytes %d  %s", name, n, words, size, describeHits(wideTop3(hits)))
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
	base := arms["ranked-only"]
	t.Logf("totals over %d rows (%d edited files): ranked-only found %d, words %d, bytes %d", len(rows), edited, sum(base.found), base.words, base.bytes)
	for _, name := range wideArms {
		res, ok := arms[name]
		if !ok {
			t.Logf("verdict %-13s not measured (%s is unset)", name, embedBenchServer)
			continue
		}
		lost := 0
		for i := range res.found {
			if res.found[i] < base.found[i] {
				lost++
			}
		}
		t.Logf("verdict %-13s %s: found %d (%+d), rows lost %d, words %d (%d%% of ranked-only), bytes %d",
			name, wideVerdict(*base, *res), sum(res.found), sum(res.found)-sum(base.found), lost, res.words, res.words*100/max(base.words, 1), res.bytes)
	}
}
