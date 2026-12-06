package qrtx

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Embedding search over the stored index: one vector per file for the
// installed Embedder, in the table vecs of the index file. The table is cache
// like the others; it is created on first use and the schema version is the
// same with or without it.

const embedBatch = 16

// SetEmbedder installs the embedder Semantic uses. Without one, Semantic
// returns nothing. Call it before the first lookup.
func (ix *StoredIndex) SetEmbedder(e Embedder) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	ix.embedder = e
}

type vecCandidate struct {
	path, hash string
}

// Semantic returns the files whose embedding is nearest to the query, best
// first, each with its most relevant line. It returns nothing without an
// embedder, over the ranked-search limits, or when the embedder or the vector
// table fails; none of those marks the index broken.
func (ix *StoredIndex) Semantic(project, query string, limit int) []CodeHit {
	ix.mu.Lock()
	e := ix.embedder
	ix.mu.Unlock()
	query = strings.TrimSpace(query)
	if e == nil || ix.Root == "" || limit <= 0 || query == "" {
		return nil
	}
	id := e.ID()
	if id == "" {
		ix.warnEmbed(fmt.Errorf("embedder is unusable"))
		return nil
	}
	qv, err := e.Embed([]string{cutText(query, e.MaxBytes())})
	if err != nil || len(qv) != 1 {
		ix.warnEmbed(err)
		return nil
	}
	dim := len(qv[0])

	// Read what is stale under the lock, embed with no lock and no transaction
	// open, then write and score under the lock again.
	ix.mu.Lock()
	stale, ok := ix.staleVectors(id, dim)
	ix.mu.Unlock()
	if !ok {
		return nil
	}
	fresh, err := embedFiles(ix.Root, e, stale)
	if err != nil {
		ix.warnEmbed(err)
		return nil
	}

	ix.mu.Lock()
	defer ix.mu.Unlock()
	if ix.broken || ix.db == nil {
		return nil
	}
	if err := ix.storeVectors(id, fresh); err != nil {
		return nil
	}
	scored, err := ix.scoreVectors(id, qv[0], limit+rankSlack)
	if err != nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, t := range rankRequestTerms(query) {
		wanted[t] = true
	}
	var hits []CodeHit
	for _, s := range scored {
		if len(hits) == limit {
			break
		}
		doc, ok := readRankDoc(ix.Root, s, wanted)
		if !ok {
			continue
		}
		hits = append(hits, CodeHit{Path: s, Line: doc.line})
	}
	return hits
}

func (ix *StoredIndex) warnEmbed(err error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if ix.embedWarned {
		return
	}
	ix.embedWarned = true
	if err != nil {
		fmt.Fprintf(ix.stderr, "qrtx: embedding search unavailable: %v\n", err)
	}
}

// staleVectors refreshes the index, makes sure vecs exists and returns the
// eligible files with no valid vector. ok is false when the index cannot
// serve, the table cannot be used or the repository is over the limits.
func (ix *StoredIndex) staleVectors(id string, dim int) ([]vecCandidate, bool) {
	db := ix.ready()
	if db == nil {
		return nil, false
	}
	if ix.vecDB != db {
		if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS vecs (path TEXT NOT NULL, hash TEXT NOT NULL, model TEXT NOT NULL, vec BLOB NOT NULL,
	PRIMARY KEY (path, model)) WITHOUT ROWID`); err != nil {
			return nil, false
		}
		ix.vecDB = db
	}
	rows, err := db.Query(`SELECT f.path, f.hash, v.hash, length(v.vec) FROM files f
		LEFT JOIN vecs v ON v.path = f.path AND v.model = ?
		WHERE f.rank_ok = 1 AND f.ranked = 1 AND f.gen = 0 ORDER BY f.path`, id)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var stale []vecCandidate
	for rows.Next() {
		var path, hash string
		var vhash sql.NullString
		var vlen sql.NullInt64
		if err := rows.Scan(&path, &hash, &vhash, &vlen); err != nil {
			return nil, false
		}
		if !vhash.Valid || vhash.String != hash || int(vlen.Int64) != 4*dim {
			stale = append(stale, vecCandidate{path, hash})
		}
	}
	if rows.Err() != nil {
		return nil, false
	}
	return stale, true
}

type freshVector struct {
	path, hash string
	vec        []float32
}

// embedFiles embeds the text of each file whose content still has the hash the
// index holds; a file that changed or vanished since is left for the next
// refresh.
func embedFiles(root string, e Embedder, files []vecCandidate) ([]freshVector, error) {
	var out []freshVector
	for start := 0; start < len(files); start += embedBatch {
		end := start + embedBatch
		if end > len(files) {
			end = len(files)
		}
		var texts []string
		var batch []vecCandidate
		for _, f := range files[start:end] {
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.path)))
			if err != nil {
				continue
			}
			sum := sha256.Sum256(b)
			if hex.EncodeToString(sum[:]) != f.hash {
				continue
			}
			texts = append(texts, cutText(f.path+"\n"+string(b), e.MaxBytes()))
			batch = append(batch, f)
		}
		if len(texts) == 0 {
			continue
		}
		vecs, err := e.Embed(texts)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(batch) {
			return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(batch))
		}
		for i, f := range batch {
			out = append(out, freshVector{f.path, f.hash, vecs[i]})
		}
	}
	return out, nil
}

// cutText keeps the first n bytes of s, ending on a rune boundary.
func cutText(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// storeVectors writes fresh vectors and deletes the rows of other embedders in
// one short transaction, then trims the log.
func (ix *StoredIndex) storeVectors(id string, fresh []freshVector) error {
	tx, err := ix.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM vecs WHERE model <> ?`, id); err != nil {
		return err
	}
	for _, f := range fresh {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO vecs (path, hash, model, vec) VALUES (?,?,?,?)`, f.path, f.hash, id, encodeVec(f.vec)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if len(fresh) > 0 {
		ix.trimWAL(ix.db)
	}
	return nil
}

// scoreVectors returns the paths of the best want vectors for the query, best
// first, among files whose vector matches their stored hash.
func (ix *StoredIndex) scoreVectors(id string, q []float32, want int) ([]string, error) {
	rows, err := ix.db.Query(`SELECT v.path, v.vec FROM vecs v JOIN files f ON f.path = v.path AND f.hash = v.hash
		WHERE v.model = ? AND f.rank_ok = 1 AND f.ranked = 1 AND f.gen = 0`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type scored struct {
		path  string
		score float32
	}
	var all []scored
	for rows.Next() {
		var path string
		var blob []byte
		if err := rows.Scan(&path, &blob); err != nil {
			return nil, err
		}
		v, ok := decodeVec(blob, len(q))
		if !ok {
			continue
		}
		all = append(all, scored{path, dot(q, v)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return all[i].path < all[j].path
	})
	if len(all) > want {
		all = all[:want]
	}
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = s.path
	}
	return out, nil
}

func encodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func decodeVec(b []byte, dim int) ([]float32, bool) {
	if len(b) != 4*dim {
		return nil, false
	}
	v := make([]float32, dim)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v, true
}
