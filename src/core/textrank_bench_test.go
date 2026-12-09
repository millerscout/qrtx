package qrtx

import (
	"archive/tar"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// The measurement of the ranked-code-hits change: on the tree at each row's base
// commit, which edited files do three rankings put in their top 3?

const (
	rankBenchRows    = "testdata/fixtures/rank_bench/rows.jsonl"
	rankBenchTop     = 3
	rankBenchNeed    = 7  // rows where ranked search finds an edited file
	rankBenchMargin  = 3  // edited files ranked search finds beyond the control
	rankBenchRowsLen = 10 // the rows the earlier benches (and their verdicts) are about
)

// oldRankRows is the first rankBenchRowsLen rows of the file: the earlier
// benches read these and no others, so their verdicts stay reproducible when
// rows are added behind them.
func oldRankRows(t *testing.T) []rankRow {
	t.Helper()
	rows, err := readRankRows(rankBenchRows)
	if err != nil {
		t.Fatal(err)
	}
	return firstRankRows(t, rows, rankBenchRowsLen)
}

// firstRankRows fails the test when rows holds fewer than n rows; it returns
// the first n.
func firstRankRows(t *testing.T, rows []rankRow, n int) []rankRow {
	t.Helper()
	got, err := takeRankRows(rows, n)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// takeRankRows is the first n rows, or an error when there are fewer.
func takeRankRows(rows []rankRow, n int) ([]rankRow, error) {
	if len(rows) < n {
		return nil, fmt.Errorf("%d rows, want at least %d", len(rows), n)
	}
	return rows[:n], nil
}

type rankRow struct {
	Name    string   `json:"name"`
	Base    string   `json:"base"`
	Request string   `json:"request"`
	Edited  []string `json:"edited"`
}

type rankTop struct {
	hits  []CodeHit
	found int // edited files among the hits
	took  time.Duration
}

type rankRowResult struct {
	band                   string
	ranked, today, control rankTop
}

// rankVerdict applies the rule of the change plan.
func rankVerdict(rowsFound, rankedFiles, controlFiles int) string {
	if rowsFound >= rankBenchNeed && rankedFiles-controlFiles >= rankBenchMargin {
		return "go"
	}
	return "stop"
}

// runRankRow unpacks the tree at row.Base from the git repository at repo into
// dir and ranks it three ways. It writes only under dir.
func runRankRow(t *testing.T, repo, dir string, row rankRow) (rankRowResult, error) {
	var res rankRowResult
	if err := unpackCommit(repo, row.Base, dir); err != nil {
		return res, fmt.Errorf("row %s: %w", row.Name, err)
	}
	edited := map[string]bool{}
	for _, path := range row.Edited {
		if info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(path))); err != nil || !info.Mode().IsRegular() {
			return res, fmt.Errorf("row %s: %s is not a file at %s", row.Name, path, row.Base)
		}
		edited[path] = true
	}
	measure := func(rank func() []CodeHit) rankTop {
		start := time.Now()
		top := rankTop{hits: rank()}
		top.took = time.Since(start)
		for _, h := range top.hits {
			if edited[h.Path] {
				top.found++
			}
		}
		return top
	}
	res.ranked = measure(func() []CodeHit { return rankText(dir, row.Request, rankBenchTop) })
	res.band = proposeBand(row.Request, 0, false)
	res.today = measure(func() []CodeHit { return todayHits(t, dir, res.band, row.Request) })
	res.control = measure(func() []CodeHit { return largestFiles(dir, rankBenchTop) })
	return res, nil
}

// todayHits is the lookup as it was before ranked search: collectCodeHits with a
// TextIndex on dir, the lookups TestMain stubs put back and ranked search off.
// It restores the globals before it returns.
func todayHits(t *testing.T, dir, band, request string) []CodeHit {
	t.Helper()
	index, related, symbol, embedding, ranked := codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits
	defer func() {
		codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits = index, related, symbol, embedding, ranked
	}()
	codeIndex = TextIndex{Root: dir}
	queryRelatedHits, querySymbolHits, queryEmbeddingHits = indexRelatedHits, indexSymbolHits, indexEmbeddingHits
	queryRankedHits = func(string, string, int) []CodeHit { return nil }
	return collectCodeHits(band, "rank-bench", request)
}

// largestFiles is the control: the candidate files with the most bytes.
func largestFiles(dir string, limit int) []CodeHit {
	files := rankCandidates(dir)
	sort.Slice(files, func(i, j int) bool {
		if files[i].size != files[j].size {
			return files[i].size > files[j].size
		}
		return files[i].path < files[j].path
	})
	var hits []CodeHit
	for _, f := range files {
		if len(hits) == limit {
			break
		}
		hits = append(hits, CodeHit{Path: f.path, Line: 1})
	}
	return hits
}

func unpackCommit(repo, commit, dir string) error {
	cmd := exec.Command("git", "archive", "--format=tar", commit)
	cmd.Dir = repo
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git archive %s: %v: %s", commit, err, strings.TrimSpace(stderr.String()))
	}
	files := tar.NewReader(&out)
	for {
		h, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeSymlink {
			continue
		}
		name := filepath.FromSlash(h.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe path %q in %s", h.Name, commit)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if h.Typeflag == tar.TypeSymlink {
			if err := os.Symlink(h.Linkname, path); err != nil {
				return err
			}
			continue
		}
		b, err := io.ReadAll(files)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			return err
		}
	}
}

func readRankRows(path string) ([]rankRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []rankRow
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var row rankRow
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			return nil, err
		}
		if row.Name == "" || row.Base == "" || row.Request == "" || len(row.Edited) == 0 {
			return nil, fmt.Errorf("incomplete row %d", len(rows)+1)
		}
		rows = append(rows, row)
	}
	return rows, sc.Err()
}

func describeHits(hits []CodeHit) string {
	if len(hits) == 0 {
		return "(none)"
	}
	var out []string
	for _, h := range hits {
		out = append(out, fmt.Sprintf("%s:%d", h.Path, h.Line))
	}
	return strings.Join(out, ", ")
}

// TestRankBench runs the measurement on this repository's history.
func TestRankBench(t *testing.T) {
	if os.Getenv("QRTX_RANK_BENCH") != "1" {
		t.Skip("set QRTX_RANK_BENCH=1 to run the ranked search measurement (needs a full clone)")
	}
	rows := oldRankRows(t)
	var rowsFound, ranked, today, control, edited int
	for _, row := range rows {
		// The repository root: git archive run inside src/core archives only that
		// directory, which an old commit before the move does not have.
		res, err := runRankRow(t, "../..", t.TempDir(), row)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("row %s base %s band %s edited %d", row.Name, row.Base, res.band, len(row.Edited))
		for _, r := range []struct {
			name string
			top  rankTop
		}{{"ranked", res.ranked}, {"today", res.today}, {"largest", res.control}} {
			t.Logf("  %-7s found %d in %s: %s", r.name, r.top.found, r.top.took.Round(time.Millisecond), describeHits(r.top.hits))
		}
		if res.ranked.found > 0 {
			rowsFound++
		}
		ranked += res.ranked.found
		today += res.today.found
		control += res.control.found
		edited += len(row.Edited)
	}
	t.Logf("totals: ranked found an edited file on %d of %d rows; edited files in the top %d: ranked %d, today %d, largest %d, of %d edited",
		rowsFound, len(rows), rankBenchTop, ranked, today, control, edited)
	t.Logf("verdict: %s", rankVerdict(rowsFound, ranked, control))
}

func TestRankVerdict(t *testing.T) {
	for _, c := range []struct {
		rows, ranked, control int
		want                  string
	}{
		{7, 10, 7, "go"},
		{10, 20, 5, "go"},
		{6, 20, 5, "stop"},
		{7, 9, 7, "stop"},
		{10, 5, 9, "stop"},
	} {
		if got := rankVerdict(c.rows, c.ranked, c.control); got != c.want {
			t.Errorf("rankVerdict(%d, %d, %d)=%s want %s", c.rows, c.ranked, c.control, got, c.want)
		}
	}
}

func TestRankRow(t *testing.T) {
	repo := rankRepo(t, map[string]string{
		"sync/lease.go":  "package sync\n\n// stale heartbeat lease\n",
		"big.go":         "package a\n" + strings.Repeat("// filler\n", 50),
		"mid_b.go":       "package a\n" + strings.Repeat("// filler\n", 10),
		"mid_a.go":       "package a\n" + strings.Repeat("// filler\n", 10),
		"small.go":       "package a\n",
		"lease_test.go":  "package a\n" + strings.Repeat("// stale heartbeat lease\n", 90),
		"docs/notes.txt": "stale heartbeat lease\n",
	})
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=bench", "-c", "user.email=bench@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	row := rankRow{Name: "demo", Base: git("rev-parse", "HEAD"), Request: "a stale heartbeat lease", Edited: []string{"sync/lease.go", "mid_a.go"}}
	// A later change must not be seen: the row ranks the base tree.
	if err := os.WriteFile(filepath.Join(repo, "later.go"), []byte("// stale heartbeat lease\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := git("status", "--porcelain")
	index := codeIndex

	res, err := runRankRow(t, repo, t.TempDir(), row)
	if err != nil {
		t.Fatal(err)
	}
	if want := []CodeHit{{Path: "sync/lease.go", Line: 3}}; !reflect.DeepEqual(res.ranked.hits, want) || res.ranked.found != 1 {
		t.Fatalf("ranked %+v", res.ranked)
	}
	if got, want := rankPaths(res.control.hits), []string{"big.go", "mid_a.go", "mid_b.go"}; !reflect.DeepEqual(got, want) || res.control.found != 1 {
		t.Fatalf("control %+v", res.control)
	}
	if res.band != "context" || len(res.today.hits) != 0 {
		t.Fatalf("band %s today %+v", res.band, res.today)
	}
	if codeIndex != index || querySymbolHits("", "x", 1) != nil {
		t.Fatal("lookup globals were not put back")
	}
	if after := git("status", "--porcelain"); after != before {
		t.Fatalf("repository changed: %q -> %q", before, after)
	}

	unknown := row
	unknown.Base = "0000000000000000000000000000000000000000"
	if _, err := runRankRow(t, repo, t.TempDir(), unknown); err == nil || !strings.Contains(err.Error(), "row demo") {
		t.Fatalf("unknown commit: %v", err)
	}
	missing := row
	missing.Edited = []string{"later.go"}
	if _, err := runRankRow(t, repo, t.TempDir(), missing); err == nil || !strings.Contains(err.Error(), "row demo") || !strings.Contains(err.Error(), "later.go") {
		t.Fatalf("missing file: %v", err)
	}
}

// The measurement of the file-symbol-graph change: on the tree at each row's
// base commit, how many edited files are in the top 3 of collectCodeHits with
// a stored index whose Related is off, on (one hop) and on with two hops.
// The rule is fixed in the plan (D7) and is not tuned here.

type graphRowResult struct {
	band          string
	off, on, hops rankTop
	build         time.Duration
	dbBytes       int64
}

// graphVerdict applies D7: go when the edited files found with the graph on
// exceed those found without it by at least graphBenchMargin over all rows and
// no row finds fewer.
func graphVerdict(on, off []int) string {
	const graphBenchMargin = 2
	gain := 0
	for i := range on {
		if on[i] < off[i] {
			return "stop"
		}
		gain += on[i] - off[i]
	}
	if gain >= graphBenchMargin {
		return "go"
	}
	return "stop"
}

// graphHits is collectCodeHits with a stored index on dir; mode is "off"
// (Related returns nothing), "on" (one hop) or "two" (two hops). It restores
// the lookup globals before it returns.
func graphHits(t *testing.T, ix *StoredIndex, band, request, mode string) []CodeHit {
	t.Helper()
	index, related, symbol, embedding, ranked := codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits
	defer func() {
		codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits = index, related, symbol, embedding, ranked
	}()
	codeIndex = ix
	querySymbolHits, queryEmbeddingHits, queryRankedHits = indexSymbolHits, indexEmbeddingHits, indexRankedHits
	queryRelatedHits = func(_, query string, limit int) []CodeHit {
		switch mode {
		case "on":
			return withSource(ix.relatedGraph(query, limit, 1), sourceGraph)
		case "two":
			return withSource(ix.relatedGraph(query, limit, 2), sourceGraph)
		}
		return nil
	}
	return collectCodeHits(band, "graph-bench", request)
}

func runGraphRow(t *testing.T, repo, dir string, row rankRow) (graphRowResult, error) {
	var res graphRowResult
	if err := unpackCommit(repo, row.Base, dir); err != nil {
		return res, fmt.Errorf("row %s: %w", row.Name, err)
	}
	edited := map[string]bool{}
	for _, path := range row.Edited {
		edited[path] = true
	}
	ix := NewIndex(dir, io.Discard)
	ix.refreshEvery = 0
	start := time.Now()
	ix.Symbols("", "GraphBenchWarmUp", 1) // builds the index
	res.build = time.Since(start)
	if fi, err := os.Stat(ix.file()); err == nil {
		res.dbBytes = fi.Size()
	}
	res.band = proposeBand(row.Request, 0, false)
	measure := func(mode string) rankTop {
		start := time.Now()
		top := rankTop{hits: graphHits(t, ix, res.band, row.Request, mode)}
		top.took = time.Since(start)
		for _, h := range top.hits {
			if edited[h.Path] {
				top.found++
			}
		}
		return top
	}
	res.off, res.on, res.hops = measure("off"), measure("on"), measure("two")
	return res, nil
}

// TestStoredGraphBench runs the graph column on this repository's history.
func TestStoredGraphBench(t *testing.T) {
	if os.Getenv("QRTX_RANK_BENCH") != "1" {
		t.Skip("set QRTX_RANK_BENCH=1 to run the graph measurement (needs a full clone)")
	}
	rows := oldRankRows(t)
	var on, off, two []int
	var edited int
	for _, row := range rows {
		res, err := runGraphRow(t, "../..", t.TempDir(), row)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("row %s band %s edited %d; index build %s, %d bytes", row.Name, res.band, len(row.Edited), res.build.Round(time.Millisecond), res.dbBytes)
		for _, r := range []struct {
			name string
			top  rankTop
		}{{"off", res.off}, {"on", res.on}, {"two-hop", res.hops}} {
			t.Logf("  %-7s found %d in %s: %s", r.name, r.top.found, r.top.took.Round(time.Millisecond), describeHits(r.top.hits))
		}
		off, on, two = append(off, res.off.found), append(on, res.on.found), append(two, res.hops.found)
		edited += len(row.Edited)
	}
	sum := func(xs []int) (n int) {
		for _, x := range xs {
			n += x
		}
		return n
	}
	t.Logf("totals: edited files in the top %d: off %d, on %d, two-hop %d, of %d edited", rankBenchTop, sum(off), sum(on), sum(two), edited)
	t.Logf("verdict: %s", graphVerdict(on, off))
}

func TestGraphVerdict(t *testing.T) {
	for _, c := range []struct {
		on, off []int
		want    string
	}{
		{[]int{1, 2, 1}, []int{1, 1, 0}, "go"},
		{[]int{1, 1, 1}, []int{1, 1, 0}, "stop"},
		{[]int{3, 0, 2}, []int{1, 1, 0}, "stop"},
		{[]int{0, 0}, []int{0, 0}, "stop"},
	} {
		if got := graphVerdict(c.on, c.off); got != c.want {
			t.Errorf("graphVerdict(%v, %v)=%s want %s", c.on, c.off, got, c.want)
		}
	}
}

// The measurement of graph-reachable-from-propose: on the tree at each row's
// base commit, the edited files in the top 3 of collectCodeHits with graphSlots
// off (ranked only, Related stubbed to nil), fill and replace. The rule is
// fixed in the plan (D3, D9) and is not tuned here.

// slotsVerdict applies D3: a variant is go when it finds at least 2 more
// edited files than off over all rows and no row finds fewer; both go: the
// larger total, a tie to fill; neither: off.
func slotsVerdict(off, fill, replace []int) string {
	good := func(v []int) (bool, int) {
		gain := 0
		for i := range v {
			if v[i] < off[i] {
				return false, 0
			}
			gain += v[i] - off[i]
		}
		return gain >= 2, gain
	}
	fOK, fGain := good(fill)
	rOK, rGain := good(replace)
	switch {
	case fOK && rOK && rGain > fGain:
		return "replace"
	case fOK:
		return "fill"
	case rOK:
		return "replace"
	}
	return "off"
}

// slotsHits is collectCodeHits with a stored index on dir and graphSlots set
// to slots for the call.
func slotsHits(t *testing.T, ix *StoredIndex, band, request, slots string) []CodeHit {
	t.Helper()
	index, related, symbol, embedding, ranked, old := codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits, graphSlots
	defer func() {
		codeIndex, queryRelatedHits, querySymbolHits, queryEmbeddingHits, queryRankedHits, graphSlots = index, related, symbol, embedding, ranked, old
	}()
	codeIndex, graphSlots = ix, slots
	querySymbolHits, queryEmbeddingHits, queryRankedHits = indexSymbolHits, indexEmbeddingHits, indexRankedHits
	queryRelatedHits = func(_, _ string, _ int) []CodeHit { return nil }
	return collectCodeHits(band, "graph-bench", request)
}

func TestSlotsVerdict(t *testing.T) {
	for _, c := range []struct {
		off, fill, replace []int
		want               string
	}{
		{[]int{1, 1, 0}, []int{1, 1, 0}, []int{1, 1, 0}, "off"},
		{[]int{1, 1, 0}, []int{2, 2, 0}, []int{1, 1, 0}, "fill"},
		{[]int{1, 1, 0}, []int{1, 1, 0}, []int{2, 1, 1}, "replace"},
		{[]int{1, 1, 0}, []int{2, 2, 0}, []int{2, 2, 1}, "replace"},
		{[]int{1, 1, 0}, []int{2, 2, 0}, []int{2, 2, 0}, "fill"},
		{[]int{1, 1, 0}, []int{1, 1, 0}, []int{3, 0, 1}, "off"},
	} {
		if got := slotsVerdict(c.off, c.fill, c.replace); got != c.want {
			t.Errorf("slotsVerdict(%v, %v, %v)=%s want %s", c.off, c.fill, c.replace, got, c.want)
		}
	}
}

// TestGraphSlotsBench runs the slots column on this repository's history.
func TestGraphSlotsBench(t *testing.T) {
	if os.Getenv("QRTX_RANK_BENCH") != "1" {
		t.Skip("set QRTX_RANK_BENCH=1 to run the slots measurement (needs a full clone)")
	}
	rows := oldRankRows(t)
	var off, fill, replace []int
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
		ix.Symbols("", "SlotsBenchWarmUp", 1) // builds the index
		band := proposeBand(row.Request, 0, false)
		count := func(slots string) (int, []CodeHit) {
			hits := slotsHits(t, ix, band, row.Request, slots)
			n := 0
			for _, h := range hits {
				if want[h.Path] {
					n++
				}
			}
			return n, hits
		}
		o, oh := count("off")
		f, fh := count("fill")
		r, rh := count("replace")
		t.Logf("row %s band %s edited %d: off %d, fill %d, replace %d", row.Name, band, len(row.Edited), o, f, r)
		t.Logf("  off     %s", describeHits(oh))
		t.Logf("  fill    %s", describeHits(fh))
		t.Logf("  replace %s", describeHits(rh))
		off, fill, replace = append(off, o), append(fill, f), append(replace, r)
		edited += len(row.Edited)
	}
	sum := func(xs []int) (n int) {
		for _, x := range xs {
			n += x
		}
		return n
	}
	t.Logf("totals: edited files in the top %d: off %d, fill %d, replace %d, of %d edited", rankBenchTop, sum(off), sum(fill), sum(replace), edited)
	t.Logf("verdict: %s", slotsVerdict(off, fill, replace))
}
