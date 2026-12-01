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
	rankBenchNeed    = 7 // rows where ranked search finds an edited file
	rankBenchMargin  = 3 // edited files ranked search finds beyond the control
	rankBenchRowsLen = 10
)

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
	rows, err := readRankRows(rankBenchRows)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != rankBenchRowsLen {
		t.Fatalf("%d rows, want %d", len(rows), rankBenchRowsLen)
	}
	var rowsFound, ranked, today, control, edited int
	for _, row := range rows {
		res, err := runRankRow(t, ".", t.TempDir(), row)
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
