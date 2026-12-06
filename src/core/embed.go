package qrtx

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Embedder turns texts into unit-length vectors of one fixed length. It is the
// producer of the vectors StoredIndex.Semantic searches. It may change in any
// v0 release.
type Embedder interface {
	// ID names the vectors this embedder makes; it changes whenever they would.
	// An empty ID means the embedder is unusable.
	ID() string
	// MaxBytes is how much of a file's text is embedded.
	MaxBytes() int
	// Embed returns one vector per text, or an error.
	Embed(texts []string) ([][]float32, error)
}

// ---- hashed embedder ------------------------------------------------------

const (
	hashDim      = 256
	hashMaxBytes = 16 << 10
	hashVersion  = "hash1"
)

// hashEmbedder is signed feature hashing of the ranker's terms and their
// character trigrams. It is a fuzzy lexical match, not a model of meaning.
type hashEmbedder struct{}

func newHashEmbedder() hashEmbedder { return hashEmbedder{} }

func (hashEmbedder) ID() string {
	return fmt.Sprintf("%s/%d/%d/%s", hashVersion, hashDim, hashMaxBytes, rankerSignature())
}

func (hashEmbedder) MaxBytes() int { return hashMaxBytes }

func (h hashEmbedder) Embed(texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = h.vector(t)
	}
	return out, nil
}

func (hashEmbedder) vector(text string) []float32 {
	v := make([]float32, hashDim)
	counts := map[string]int{}
	for _, term := range rankTerms(text) {
		counts[term]++
	}
	terms := make([]string, 0, len(counts))
	for t := range counts {
		terms = append(terms, t)
	}
	sort.Strings(terms)
	add := func(feature string, w float32) {
		f := fnv.New64a()
		f.Write([]byte(feature))
		s := f.Sum64()
		if s>>63 == 1 {
			w = -w
		}
		v[s%hashDim] += w
	}
	for _, t := range terms {
		w := float32(1 + math.Log(float64(counts[t])))
		add(t, w)
		if len(t) >= 4 {
			b := "<" + t + ">"
			for i := 0; i+3 <= len(b); i++ {
				add("t:"+b[i:i+3], 0.5*w)
			}
		}
	}
	normalize(v)
	return v
}

// normalize scales v to unit length; a zero vector stays zero.
func normalize(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return
	}
	n := float32(1 / math.Sqrt(sum))
	for i := range v {
		v[i] *= n
	}
}

func dot(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// ---- local server embedder ------------------------------------------------

const (
	httpMaxBytes = 1000
	httpTimeout  = 30 * time.Second
	httpProbe    = "qrtx embedding probe"
)

// httpEmbedder calls the OpenAI-compatible /v1/embeddings endpoint of a
// server on this machine (llama-server, Ollama). It refuses any other host.
type httpEmbedder struct {
	endpoint string
	model    string
	max      int
	client   *http.Client

	mu     sync.Mutex
	id     string
	probed bool
	failed bool
}

// newHTTPEmbedder returns an embedder for the server at rawURL, which must be
// http(s) on a literal loopback address or localhost.
func newHTTPEmbedder(rawURL, model string) (*httpEmbedder, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("embedding server %q is not an http(s) URL", rawURL)
	}
	if !isLoopbackHost(u.Hostname()) {
		return nil, fmt.Errorf("embedding server host %q is not a loopback address", u.Hostname())
	}
	if strings.TrimSpace(model) == "" {
		model = "default"
	}
	return &httpEmbedder{
		endpoint: strings.TrimRight(u.String(), "/") + "/v1/embeddings",
		model:    model,
		max:      httpMaxBytes,
		client: &http.Client{
			Timeout:       httpTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (h *httpEmbedder) MaxBytes() int { return h.max }

// ID is the model name, the vector length and a checksum of the vector the
// server returns for a fixed probe, so another model file under the same name
// gets another ID. It is empty when the probe fails.
func (h *httpEmbedder) ID() string {
	h.mu.Lock()
	if h.probed {
		defer h.mu.Unlock()
		return h.id
	}
	h.mu.Unlock()
	vecs, err := h.Embed([]string{httpProbe})
	h.mu.Lock()
	defer h.mu.Unlock()
	h.probed = true
	if err != nil {
		return ""
	}
	b, _ := json.Marshal(vecs[0])
	sum := sha256.Sum256(b)
	h.id = fmt.Sprintf("http/%s/%d/%s", h.model, len(vecs[0]), hex.EncodeToString(sum[:])[:12])
	return h.id
}

// Embed asks the server for one vector per text. After one failure it fails at
// once, so a server that is down costs one timeout, not one per call.
func (h *httpEmbedder) Embed(texts []string) ([][]float32, error) {
	h.mu.Lock()
	failed := h.failed
	h.mu.Unlock()
	if failed {
		return nil, errors.New("embedding server unusable after an earlier error")
	}
	vecs, err := h.post(texts)
	if err != nil {
		h.mu.Lock()
		h.failed = true
		h.mu.Unlock()
		return nil, err
	}
	return vecs, nil
}

func (h *httpEmbedder) post(texts []string) ([][]float32, error) {
	body, _ := json.Marshal(map[string]any{"model": h.model, "input": texts})
	req, err := http.NewRequest(http.MethodPost, h.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return nil, fmt.Errorf("embedding server answered %s", resp.Status)
	}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("embedding server answer: %w", err)
	}
	if len(out.Data) != len(texts) {
		return nil, fmt.Errorf("embedding server returned %d vectors for %d texts", len(out.Data), len(texts))
	}
	sort.SliceStable(out.Data, func(i, j int) bool { return out.Data[i].Index < out.Data[j].Index })
	vecs := make([][]float32, len(texts))
	for i, d := range out.Data {
		if len(d.Embedding) == 0 || (i > 0 && len(d.Embedding) != len(out.Data[0].Embedding)) {
			return nil, errors.New("embedding server returned vectors of different lengths")
		}
		normalize(d.Embedding)
		vecs[i] = d.Embedding
	}
	return vecs, nil
}

// embedderFromEnv returns the embedder QRTX_EMBED_URL names, or nil when it is
// not set. QRTX_EMBED_MODEL names the model and QRTX_EMBED_MAX the bytes of a
// file that are embedded.
func embedderFromEnv() (Embedder, error) {
	raw := os.Getenv("QRTX_EMBED_URL")
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	e, err := newHTTPEmbedder(raw, os.Getenv("QRTX_EMBED_MODEL"))
	if err != nil {
		return nil, err
	}
	if n, err := strconv.Atoi(os.Getenv("QRTX_EMBED_MAX")); err == nil && n > 0 {
		e.max = n
	}
	return e, nil
}

// DefaultEmbedder is the embedder the qrtx binary installs for the verdict of
// local-embeddings: nil while embedMode is off.
func DefaultEmbedder(stderr io.Writer) Embedder {
	switch embedMode {
	case "off", "":
		return nil
	}
	if e, err := embedderFromEnv(); err != nil {
		if stderr != nil {
			fmt.Fprintf(stderr, "qrtx: embeddings off: %v\n", err)
		}
	} else if e != nil {
		return e
	}
	return nil
}
