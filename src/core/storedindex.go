package qrtx

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// StoredIndex is a CodeIndex that keeps what TextIndex re-reads on every call
// in a SQLite file under Root/.qrtx, and refreshes it by file stat and hash.
// It returns the hits TextIndex returns. When the file cannot be used it
// falls back to TextIndex and says so once on stderr. Related returns nothing
// unless the graph is on, and Semantic returns nothing until SetEmbedder.
type StoredIndex struct {
	Root string

	fallback     TextIndex
	stderr       io.Writer
	busyMS       int           // SQLite busy timeout in milliseconds
	refreshEvery time.Duration // minimum time between refreshes

	mu          sync.Mutex
	db          *sql.DB
	broken      bool // a failure that fallback covers; do not retry in this process
	lastRefresh time.Time
	warned      bool

	embedder    Embedder // installed by SetEmbedder; nil means Semantic returns nothing
	embedWarned bool
	vecDB       *sql.DB // the handle on which the vecs table is known to exist

	// Counters for tests and the measurement in the change notes.
	indexedReads int // files read to (re)index
	lineReads    int // hit files re-read for their line
}

const (
	storedSchemaVersion = 2
	storedBusyMS        = 2000
	storedRefreshEvery  = 2 * time.Second
)

// NewIndex returns the stored index for the repository at root. stderr gets
// the one warning printed when the index cannot be used.
func NewIndex(root string, stderr io.Writer) *StoredIndex {
	if stderr == nil {
		stderr = io.Discard
	}
	return &StoredIndex{
		Root:         root,
		fallback:     TextIndex{Root: root},
		stderr:       stderr,
		busyMS:       storedBusyMS,
		refreshEvery: storedRefreshEvery,
	}
}

// Symbols returns the definitions of name, one per file, in walk order.
func (ix *StoredIndex) Symbols(project, name string, limit int) []CodeHit {
	name = strings.TrimSpace(name)
	if ix.Root == "" || name == "" || limit <= 0 || !identRE.MatchString(name) {
		return nil
	}
	hits, ok := ix.storedSymbols(name, limit)
	if !ok {
		return ix.fallback.Symbols(project, name, limit)
	}
	return hits
}

// Ranked returns the files that best match the request, each with its line.
func (ix *StoredIndex) Ranked(project, request string, limit int) []CodeHit {
	terms := rankRequestTerms(request)
	if ix.Root == "" || limit <= 0 || len(terms) < 2 {
		return nil
	}
	hits, ok := ix.storedRanked(terms, limit)
	if !ok {
		return ix.fallback.Ranked(project, request, limit)
	}
	return hits
}

// ---- queries --------------------------------------------------------------

func (ix *StoredIndex) storedSymbols(name string, limit int) ([]CodeHit, bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for attempt := 0; ; attempt++ {
		hits, err := ix.querySymbols(name, limit)
		if err == nil {
			return hits, true
		}
		if attempt == 0 && ix.recover(err) {
			continue
		}
		ix.fail(err)
		return nil, false
	}
}

var errStoredUnavailable = errors.New("index unavailable")

// recover rebuilds a database that reports corruption while being queried.
func (ix *StoredIndex) recover(err error) bool {
	if !isCorrupt(err) || ix.rebuild() != nil {
		return false
	}
	if err := ix.refresh(); err != nil {
		return false
	}
	ix.lastRefresh = time.Now()
	return true
}

func (ix *StoredIndex) querySymbols(name string, limit int) ([]CodeHit, error) {
	db := ix.ready()
	if db == nil {
		return nil, errStoredUnavailable
	}
	rows, err := db.Query(`SELECT d.path, d.line FROM defs d JOIN files f ON f.path = d.path
		WHERE d.ident = ? AND f.sym_ok = 1 ORDER BY f.seq LIMIT ?`, name, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []CodeHit
	for rows.Next() {
		var h CodeHit
		if err := rows.Scan(&h.Path, &h.Line); err != nil {
			return nil, err
		}
		// A file deleted since the last refresh is not a hit.
		if _, err := os.Stat(filepath.Join(ix.Root, filepath.FromSlash(h.Path))); err != nil {
			continue
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

func (ix *StoredIndex) storedRanked(terms []string, limit int) ([]CodeHit, bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for attempt := 0; ; attempt++ {
		hits, err := ix.queryRanked(terms, limit)
		if err == nil {
			return hits, true
		}
		if attempt == 0 && ix.recover(err) {
			continue
		}
		ix.fail(err)
		return nil, false
	}
}

func (ix *StoredIndex) queryRanked(terms []string, limit int) ([]CodeHit, error) {
	db := ix.ready()
	if db == nil {
		return nil, errStoredUnavailable
	}
	// Take a few more than limit so a file deleted since the last refresh can
	// be dropped without leaving the answer short.
	docs, err := rankedDocs(db, terms, limit+rankSlack)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, t := range terms {
		wanted[t] = true
	}
	var hits []CodeHit
	for _, d := range docs {
		if len(hits) == limit {
			break
		}
		// The line depends on the request, so only returned files are re-read.
		ix.lineReads++
		doc, ok := readRankDoc(ix.Root, d.path, wanted)
		if !ok {
			continue
		}
		hits = append(hits, CodeHit{Path: d.path, Line: doc.line})
	}
	return hits, nil
}

// rankedDocs scores the stored files against the terms with the ranker's own
// selection and returns the best `want`, reading no file. It returns nothing when
// the repository is over the ranked-search limits.
func rankedDocs(db *sql.DB, terms []string, want int) ([]rankDoc, error) {
	var count int
	var size int64
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(size), 0) FROM files WHERE rank_ok = 1`).Scan(&count, &size); err != nil {
		return nil, err
	}
	if count > rankMaxFiles || size > rankMaxBytes {
		return nil, nil
	}
	docs := map[string]*rankDoc{}
	total := 0
	rows, err := db.Query(`SELECT path, length FROM files WHERE rank_ok = 1 AND ranked = 1`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d rankDoc
		if err := rows.Scan(&d.path, &d.length); err != nil {
			rows.Close()
			return nil, err
		}
		d.freq = map[string]int{}
		docs[d.path] = &d
		total += d.length
	}
	rows.Close()
	if len(docs) == 0 {
		return nil, nil
	}
	holders := map[string]int{}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(terms)), ",")
	args := make([]any, len(terms))
	for i, t := range terms {
		args[i] = t
	}
	trows, err := db.Query(`SELECT path, term, n FROM terms WHERE term IN (`+marks+`)`, args...)
	if err != nil {
		return nil, err
	}
	for trows.Next() {
		var path, term string
		var n int
		if err := trows.Scan(&path, &term, &n); err != nil {
			trows.Close()
			return nil, err
		}
		if d := docs[path]; d != nil {
			d.freq[term] = n
			holders[term]++
		}
	}
	trows.Close()
	all := make([]rankDoc, 0, len(docs))
	for _, d := range docs {
		all = append(all, *d)
	}
	return rankSelect(terms, all, holders, total, want), nil
}

// rankSlack is how many extra candidates are read so a deleted file leaves no gap.
const rankSlack = 3

// ---- opening and failure --------------------------------------------------

// ready opens the database, builds it or refreshes it, and returns it. It
// returns nil when the caller should fall back. Callers hold ix.mu.
func (ix *StoredIndex) ready() *sql.DB {
	if ix.broken {
		return nil
	}
	if ix.db == nil {
		db, err := ix.open()
		if err != nil {
			ix.fail(err)
			return nil
		}
		ix.db = db
	}
	if ix.lastRefresh.IsZero() || time.Since(ix.lastRefresh) >= ix.refreshEvery {
		if err := ix.refresh(); err != nil {
			if isCorrupt(err) && ix.rebuild() == nil {
				if err = ix.refresh(); err == nil {
					ix.lastRefresh = time.Now()
					return ix.db
				}
			}
			ix.fail(err)
			return nil
		}
		ix.lastRefresh = time.Now()
	}
	return ix.db
}

// fail records why the index cannot serve this process and warns once.
func (ix *StoredIndex) fail(err error) {
	ix.broken = true
	if ix.db != nil {
		ix.db.Close()
		ix.db = nil
	}
	if !ix.warned {
		ix.warned = true
		fmt.Fprintf(ix.stderr, "qrtx: code index unavailable (%v); scanning files instead\n", err)
	}
}

func isCorrupt(err error) bool {
	if err == nil {
		return false
	}
	m := err.Error()
	return strings.Contains(m, "not a database") || strings.Contains(m, "malformed")
}

func (ix *StoredIndex) dir() string  { return filepath.Join(ix.Root, ".qrtx") }
func (ix *StoredIndex) file() string { return filepath.Join(ix.dir(), "index.db") }

// open opens the database, creating it when absent. A file that is not a
// database is deleted and rebuilt once; every other error is returned.
func (ix *StoredIndex) open() (*sql.DB, error) {
	if err := os.MkdirAll(ix.dir(), 0o755); err != nil {
		return nil, err
	}
	// Keep the index out of git whatever the repository's own ignore rules say.
	if _, err := os.Stat(filepath.Join(ix.dir(), ".gitignore")); err != nil {
		_ = os.WriteFile(filepath.Join(ix.dir(), ".gitignore"), []byte("*\n"), 0o644)
	}
	db, err := ix.connect()
	if err == nil {
		return db, nil
	}
	if !isCorrupt(err) {
		return nil, err
	}
	if err := ix.removeFiles(); err != nil {
		return nil, err
	}
	return ix.connect()
}

// rebuild deletes the database files and opens a fresh one.
func (ix *StoredIndex) rebuild() error {
	if ix.db != nil {
		ix.db.Close()
		ix.db = nil
	}
	if err := ix.removeFiles(); err != nil {
		return err
	}
	db, err := ix.connect()
	if err != nil {
		return err
	}
	ix.db = db
	return nil
}

func (ix *StoredIndex) removeFiles() error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(ix.file() + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (ix *StoredIndex) connect() (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: ix.file()}
	q := url.Values{}
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", ix.busyMS))
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", fmt.Sprintf("journal_size_limit(%d)", journalSizeLimit))
	q.Add("_txlock", "immediate")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := ix.ensureSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (ix *StoredIndex) ensureSchema(db *sql.DB) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > storedSchemaVersion {
		return fmt.Errorf("schema version %d is newer than this qrtx understands", version)
	}
	if version == storedSchemaVersion {
		return nil
	}
	// The index is a cache. An older version is dropped and rebuilt rather than
	// migrated, inside one write transaction so two processes upgrading at once
	// take turns (the second sees the current version and stops).
	tx, err := db.Begin() // _txlock=immediate
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == storedSchemaVersion {
		return nil
	}
	if version > storedSchemaVersion {
		return fmt.Errorf("schema version %d is newer than this qrtx understands", version)
	}
	// Version 0 is dropped too: an older qrtx created its tables with a
	// multi-statement Exec that was not one transaction, so an interrupted
	// setup can leave tables of an older shape behind a version of 0.
	for _, t := range []string{"vecs", "refs", "defs", "terms", "files", "meta"} {
		if _, err := tx.Exec(`DROP TABLE IF EXISTS ` + t); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS files (
	path TEXT PRIMARY KEY, seq INTEGER NOT NULL, size INTEGER NOT NULL, mtime INTEGER NOT NULL,
	hash TEXT NOT NULL, rank_ok INTEGER NOT NULL, sym_ok INTEGER NOT NULL,
	ranked INTEGER NOT NULL, length INTEGER NOT NULL, gen INTEGER NOT NULL DEFAULT 0) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS terms (path TEXT NOT NULL, term TEXT NOT NULL, n INTEGER NOT NULL,
	PRIMARY KEY (term, path)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS defs (path TEXT NOT NULL, ident TEXT NOT NULL, line INTEGER NOT NULL,
	PRIMARY KEY (ident, path)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS refs (path TEXT NOT NULL, ident TEXT NOT NULL, scope TEXT NOT NULL, line INTEGER NOT NULL,
	PRIMARY KEY (ident, path, scope)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS terms_path ON terms (path);
CREATE INDEX IF NOT EXISTS defs_path ON defs (path);
CREATE INDEX IF NOT EXISTS refs_path ON refs (path);`); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, storedSchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- refresh --------------------------------------------------------------

type storedEntry struct {
	path        string
	seq         int
	size, mtime int64
	rank, sym   bool
}

type storedRow struct {
	seq         int
	size, mtime int64
	hash        string
	rank, sym   bool
	ranked      bool
}

// rankerSignature changes with anything that decides which terms a file has,
// so stored counts built by an older ranker are dropped.
// rankerRules is bumped by hand when rankTerms' code (trimming, length floor)
// changes, which the hash below cannot see.
const rankerRules = "1"

func rankerSignature() string {
	words := make([]string, 0, len(rankStopWords))
	for w := range rankStopWords {
		words = append(words, w)
	}
	sort.Strings(words)
	h := sha256.New()
	fmt.Fprint(h, strings.Join(words, ","), "|", rankWordRE.String(), "|", rankCaseRE.String(), "|", storedKeywordRE.String(), "|", storedSchemaVersion, "|", rankerRules)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// walkEntries lists the files either lookup can return, in the order
// filepath.WalkDir visits them, with the flags each lookup would give them.
func (ix *StoredIndex) walkEntries() []storedEntry {
	var out []storedEntry
	seq := 0
	root := ix.Root
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (strings.HasPrefix(n, ".") || n == "vendor" || n == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		seq++
		if !touchExts[filepath.Ext(p)] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		e := storedEntry{path: rel, seq: seq, size: info.Size(), mtime: info.ModTime().UnixNano()}
		e.sym = !strings.Contains(d.Name(), "_test.") && info.Size() <= textIndexMaxFileBytes
		if d.Type()&fs.ModeSymlink != 0 {
			// TextIndex reads through a link, so the target's stat decides
			// freshness; eligibility keeps the link's own size, as TextIndex does.
			target, err := os.Stat(p)
			if err != nil || target.IsDir() {
				return nil
			}
			e.size, e.mtime = target.Size(), target.ModTime().UnixNano()
		}
		e.rank = d.Type().IsRegular() && !generatedBundleRE.MatchString(d.Name()) &&
			info.Size() <= touchMaxFileSize && !rankSkippedDir(rel) && !isTestSource(rel)
		if e.sym || e.rank {
			out = append(out, e)
		}
		return nil
	})
	return out
}

// rankSkippedDir reports whether a directory of the path is one ranked search skips.
func rankSkippedDir(rel string) bool {
	dir := filepath.ToSlash(filepath.Dir(rel))
	if dir == "." {
		return false
	}
	for _, part := range strings.Split(dir, "/") {
		if touchSkip[part] || strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func (ix *StoredIndex) refresh() error {
	db := ix.db
	entries := ix.walkEntries()

	// Candidate limits are those of ranked search: all rank-eligible files.
	var candidates int
	var candBytes int64
	for _, e := range entries {
		if e.rank {
			candidates++
			candBytes += e.size
		}
	}
	over := candidates > rankMaxFiles || candBytes > rankMaxBytes

	rows := map[string]storedRow{}
	rs, err := db.Query(`SELECT path, seq, size, mtime, hash, rank_ok, sym_ok, ranked FROM files`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var path string
		var r storedRow
		var rk, sy, rd int
		if err := rs.Scan(&path, &r.seq, &r.size, &r.mtime, &r.hash, &rk, &sy, &rd); err != nil {
			rs.Close()
			return err
		}
		r.rank, r.sym, r.ranked = rk == 1, sy == 1, rd == 1
		rows[path] = r
	}
	if err := rs.Err(); err != nil {
		rs.Close()
		return err
	}
	rs.Close()
	var sig string
	_ = db.QueryRow(`SELECT value FROM meta WHERE key = 'ranker'`).Scan(&sig)
	resetAll := sig != rankerSignature()

	// Work out what changes before taking the write lock, so a repository that
	// has not changed costs reads only.
	type change struct {
		e        storedEntry
		hash     string
		defs     map[string]int
		terms    map[string]int
		refs     map[refKey]int
		gen      bool
		length   int
		statOnly bool
		seqOnly  bool
	}
	var changes []change
	seen := map[string]bool{}
	for _, e := range entries {
		want := e.rank && !over
		old, had := rows[e.path]
		if had && !resetAll && old.size == e.size && old.mtime == e.mtime && old.rank == e.rank && old.sym == e.sym && old.ranked == want {
			seen[e.path] = true
			if old.seq != e.seq {
				changes = append(changes, change{e: e, seqOnly: true})
			}
			continue
		}
		b, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(e.path)))
		if err != nil {
			continue // an unreadable file is not indexed, so it is dropped below
		}
		seen[e.path] = true
		ix.indexedReads++
		sum := sha256.Sum256(b)
		c := change{e: e, hash: hex.EncodeToString(sum[:])}
		if had && !resetAll && old.hash == c.hash && old.rank == e.rank && old.sym == e.sym && old.ranked == want {
			c.statOnly = true
			changes = append(changes, c)
			continue
		}
		if e.sym {
			c.defs = storedDefs(b)
		}
		if want {
			c.terms, c.length = storedTerms(e.path, b)
		}
		c.gen = isGeneratedSource(b)
		if !c.gen && langFamily(e.path) != "" {
			c.refs = extractRefs(e.path, b)
		}
		changes = append(changes, c)
	}
	var gone []string
	for path := range rows {
		if !seen[path] {
			gone = append(gone, path)
		}
	}
	if len(changes) == 0 && len(gone) == 0 && !resetAll && !(over && hasRanked(rows)) {
		return nil
	}

	tx, err := db.Begin() // _txlock=immediate: take the write lock now, within the busy timeout
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if resetAll {
		for _, q := range []string{`DELETE FROM terms`, `DELETE FROM defs`, `DELETE FROM refs`, `DELETE FROM files`} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES ('ranker', ?)`, rankerSignature()); err != nil {
			return err
		}
	}
	if over {
		if _, err := tx.Exec(`DELETE FROM terms`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE files SET ranked = 0`); err != nil {
			return err
		}
	}
	for _, path := range gone {
		if err := dropFile(tx, path); err != nil {
			return err
		}
	}
	refStmt, err := tx.Prepare(`INSERT INTO refs (path, ident, scope, line) VALUES (?,?,?,?)`)
	if err != nil {
		return err
	}
	defer refStmt.Close()
	defStmt, err := tx.Prepare(`INSERT INTO defs (path, ident, line) VALUES (?,?,?)`)
	if err != nil {
		return err
	}
	defer defStmt.Close()
	termStmt, err := tx.Prepare(`INSERT INTO terms (path, term, n) VALUES (?,?,?)`)
	if err != nil {
		return err
	}
	defer termStmt.Close()
	for _, c := range changes {
		e := c.e
		switch {
		case c.seqOnly:
			if _, err := tx.Exec(`UPDATE files SET seq = ? WHERE path = ?`, e.seq, e.path); err != nil {
				return err
			}
		case c.statOnly:
			if _, err := tx.Exec(`UPDATE files SET seq = ?, size = ?, mtime = ? WHERE path = ?`, e.seq, e.size, e.mtime, e.path); err != nil {
				return err
			}
		default:
			if err := dropFile(tx, e.path); err != nil {
				return err
			}
			ranked := e.rank && !over
			if _, err := tx.Exec(`INSERT INTO files (path, seq, size, mtime, hash, rank_ok, sym_ok, ranked, length, gen) VALUES (?,?,?,?,?,?,?,?,?,?)`,
				e.path, e.seq, e.size, e.mtime, c.hash, b2i(e.rank), b2i(e.sym), b2i(ranked), c.length, b2i(c.gen)); err != nil {
				return err
			}
			for k, line := range c.refs {
				if _, err := refStmt.Exec(e.path, k.ident, k.scope, line); err != nil {
					return err
				}
			}
			for ident, line := range c.defs {
				if _, err := defStmt.Exec(e.path, ident, line); err != nil {
					return err
				}
			}
			for term, n := range c.terms {
				if _, err := termStmt.Exec(e.path, term, n); err != nil {
					return err
				}
			}
		}
	}
	if resetAll || sig == "" {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES ('ranker', ?)`, rankerSignature()); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	ix.trimWAL(db)
	return nil
}

// walLimit is the log size above which a refresh truncates the log. It is also
// the bound the log keeps, plus one refresh's own writes, when no other process
// holds a read. journalSizeLimit is the backstop SQLite applies on a reset.
const (
	walLimit         int64 = 1 << 20
	journalSizeLimit int64 = 4 << 20
	checkpointWaitMS       = 200
)

// trimWAL truncates the write-ahead log when it is above walLimit. It is best
// effort: a held read in another process makes the checkpoint report busy, and
// the next refresh that writes tries again. It runs under ix.mu, so the wait for
// readers is short and the configured timeout is restored afterwards.
func (ix *StoredIndex) trimWAL(db *sql.DB) {
	fi, err := os.Stat(ix.file() + "-wal")
	if err != nil || fi.Size() <= walLimit {
		return
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.ExecContext(ctx, fmt.Sprintf("PRAGMA busy_timeout(%d)", checkpointWaitMS))
	_, _ = conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	_, _ = conn.ExecContext(ctx, fmt.Sprintf("PRAGMA busy_timeout(%d)", ix.busyMS))
}

func hasRanked(rows map[string]storedRow) bool {
	for _, r := range rows {
		if r.ranked {
			return true
		}
	}
	return false
}

func dropFile(tx *sql.Tx, path string) error {
	for _, q := range []string{`DELETE FROM terms WHERE path = ?`, `DELETE FROM defs WHERE path = ?`, `DELETE FROM refs WHERE path = ?`, `DELETE FROM files WHERE path = ?`} {
		if _, err := tx.Exec(q, path); err != nil {
			return err
		}
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- extraction -----------------------------------------------------------

// storedKeywordRE finds a definition keyword and the space after it. Matches
// cannot overlap a following keyword, so "def fn foo" yields both.
var storedKeywordRE = regexp.MustCompile(`\b(?:func|def|fn|function|class|struct|enum|trait|interface|type|protocol)\s+`)

var (
	storedReceiverRE = regexp.MustCompile(`^\([^)]*\)\s*`)
	storedIdentRE    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)
)

// storedDefs returns the first line that defines each identifier, the lines
// Symbols would report for that name.
func storedDefs(src []byte) map[string]int {
	out := map[string]int{}
	sc := bufio.NewScanner(strings.NewReader(string(src)))
	sc.Buffer(make([]byte, 0, 64*1024), textIndexMaxFileBytes)
	for line := 1; sc.Scan(); line++ {
		text := sc.Text()
		for _, loc := range storedKeywordRE.FindAllStringIndex(text, -1) {
			rest := text[loc[1]:]
			if m := storedReceiverRE.FindString(rest); m != "" {
				rest = rest[len(m):]
			}
			id := storedIdentRE.FindString(rest)
			if id == "" {
				continue
			}
			// \b after the name: the identifier run must end the word.
			if _, seen := out[id]; !seen {
				out[id] = line
			}
		}
	}
	return out
}

// storedTerms counts every term of the path and text, and their total, the
// same way readRankDoc counts the request's terms.
func storedTerms(path string, src []byte) (map[string]int, int) {
	counts := map[string]int{}
	length := 0
	add := func(text string) {
		for _, term := range rankTerms(text) {
			length++
			counts[term]++
		}
	}
	add(path)
	for _, line := range strings.Split(string(src), "\n") {
		add(line)
	}
	return counts, length
}
