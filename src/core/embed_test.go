package qrtx

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// S1: the hashed embedder is deterministic, unit length, and puts texts that
// share identifier parts nearer than unrelated ones.
func TestHashEmbedder(t *testing.T) {
	e := newHashEmbedder()
	vs, err := e.Embed([]string{"func SyncMarks() {}", "func SyncMarks() {}", "sync_marks notice", "ferry board cells render"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs[0]) != hashDim {
		t.Fatalf("length %d", len(vs[0]))
	}
	for i := range vs[0] {
		if vs[0][i] != vs[1][i] {
			t.Fatal("same text, different vectors")
		}
	}
	if n := dot(vs[0], vs[0]); math.Abs(float64(n)-1) > 1e-4 {
		t.Fatalf("norm^2 = %v", n)
	}
	if near, far := dot(vs[0], vs[2]), dot(vs[0], vs[3]); near <= far {
		t.Fatalf("related %v not nearer than unrelated %v", near, far)
	}
	if e.ID() == "" || e.MaxBytes() != hashMaxBytes {
		t.Fatalf("id %q max %d", e.ID(), e.MaxBytes())
	}
	empty, _ := e.Embed([]string{""})
	if len(empty[0]) != hashDim {
		t.Fatal("empty text must still give a vector")
	}
}

func embedServer(t *testing.T, handler http.HandlerFunc) *httpEmbedder {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	e, err := newHTTPEmbedder(srv.URL, "m")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func okEmbeddings(vecs ...[]float32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&in)
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		var out struct {
			Data []item `json:"data"`
		}
		for i := range in.Input {
			out.Data = append(out.Data, item{i, vecs[i%len(vecs)]})
		}
		json.NewEncoder(w).Encode(out)
	}
}

// S2: only loopback servers, and every failure is an error.
func TestHTTPEmbedder(t *testing.T) {
	for _, bad := range []string{"http://example.com", "http://10.0.0.5:8080", "http://[2001:db8::1]/", "ftp://127.0.0.1", "127.0.0.1:8080", ""} {
		if _, err := newHTTPEmbedder(bad, "m"); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, good := range []string{"http://127.0.0.1:1", "http://localhost:1", "http://[::1]:1", "https://127.0.0.2"} {
		if _, err := newHTTPEmbedder(good, "m"); err != nil {
			t.Errorf("%q refused: %v", good, err)
		}
	}

	e := embedServer(t, okEmbeddings([]float32{3, 4}, []float32{0, 2}))
	vs, err := e.Embed([]string{"a", "b"})
	if err != nil || len(vs) != 2 || math.Abs(float64(dot(vs[0], vs[0]))-1) > 1e-5 || vs[0][0] != 0.6 {
		t.Fatalf("vectors %v err %v (want unit length)", vs, err)
	}
	id := e.ID()
	if !strings.HasPrefix(id, "http/m/2/") {
		t.Fatalf("id %q", id)
	}
	other := embedServer(t, okEmbeddings([]float32{1, 1}))
	if other.ID() == id {
		t.Fatal("another model file under the same name kept the id")
	}

	status := embedServer(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) })
	if _, err := status.Embed([]string{"a"}); err == nil {
		t.Fatal("500 accepted")
	}
	if _, err := status.Embed([]string{"a"}); err == nil || !strings.Contains(err.Error(), "unusable") {
		t.Fatalf("a failed embedder must fail at once: %v", err)
	}
	if status.ID() != "" {
		t.Fatal("a failed embedder has no id")
	}

	short := embedServer(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"index": 0, "embedding": []float32{1}}}})
	})
	if _, err := short.Embed([]string{"a", "b"}); err == nil {
		t.Fatal("1 vector for 2 texts accepted")
	}
	ragged := embedServer(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"index": 0, "embedding": []float32{1}}, {"index": 1, "embedding": []float32{1, 2}}}})
	})
	if _, err := ragged.Embed([]string{"a", "b"}); err == nil {
		t.Fatal("vectors of different lengths accepted")
	}

	slow := embedServer(t, func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) })
	slow.client.Timeout = 50 * time.Millisecond
	if _, err := slow.Embed([]string{"a"}); err == nil {
		t.Fatal("timeout not an error")
	}
}

// S2: a redirect to another host is not followed.
func TestHTTPEmbedderNoRedirect(t *testing.T) {
	hit := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer elsewhere.Close()
	e := embedServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusFound)
	})
	if _, err := e.Embed([]string{"a"}); err == nil {
		t.Fatal("302 accepted")
	}
	if hit {
		t.Fatal("redirect followed")
	}
}

func TestEmbedderFromEnv(t *testing.T) {
	t.Setenv("QRTX_EMBED_URL", "")
	if e, err := embedderFromEnv(); e != nil || err != nil {
		t.Fatalf("unset: %v %v", e, err)
	}
	t.Setenv("QRTX_EMBED_URL", "http://example.com")
	if _, err := embedderFromEnv(); err == nil {
		t.Fatal("non-loopback accepted")
	}
	t.Setenv("QRTX_EMBED_URL", "http://127.0.0.1:9")
	t.Setenv("QRTX_EMBED_MAX", "700")
	e, err := embedderFromEnv()
	if err != nil || e.MaxBytes() != 700 {
		t.Fatalf("%v %v", e, err)
	}
}
