package main

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
	"github.com/millerscout/qrtx/src/core/wiki/objstore/objstoretest"
)

type fakeObj struct {
	data []byte
	gen  int64
}

// fakeGCS answers the calls the storage client makes against an emulator
// endpoint: object metadata, download, multipart upload with generation
// preconditions, and a listing of at most 1,000 names a page.
type fakeGCS struct {
	mu   sync.Mutex
	objs map[string]fakeObj
	gen  int64
	deny bool
	log  func(string)
}

func gerr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	fmt.Fprintf(w, `{"error":{"code":%d,"message":%q}}`, code, msg)
}

func (f *fakeGCS) resource(name string, o fakeObj) map[string]any {
	return map[string]any{"kind": "storage#object", "name": name, "bucket": "test-bucket", "generation": strconv.FormatInt(o.gen, 10), "size": strconv.Itoa(len(o.data))}
}

func (f *fakeGCS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.log != nil {
		f.log(r.Method + " " + r.URL.String())
	}
	if f.deny {
		gerr(w, 403, "forbidden")
		return
	}
	p := r.URL.Path
	q := r.URL.Query()
	switch {
	case r.Method == http.MethodPost && strings.HasPrefix(p, "/upload/storage/v1/b/test-bucket/o"):
		f.upload(w, r)
	case r.Method == http.MethodGet && p == "/storage/v1/b/test-bucket/o":
		f.list(w, q)
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/storage/v1/b/test-bucket/o/"):
		name := strings.TrimPrefix(p, "/storage/v1/b/test-bucket/o/")
		o, ok := f.objs[name]
		if !ok {
			gerr(w, 404, "No such object")
			return
		}
		if q.Get("alt") == "media" {
			f.download(w, o)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(f.resource(name, o))
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/test-bucket/"):
		name := strings.TrimPrefix(p, "/test-bucket/")
		o, ok := f.objs[name]
		if !ok {
			gerr(w, 404, "No such object")
			return
		}
		f.download(w, o)
	default:
		gerr(w, 404, "The specified bucket does not exist ("+r.Method+" "+p+")")
	}
}

func (f *fakeGCS) download(w http.ResponseWriter, o fakeObj) {
	w.Header().Set("X-Goog-Generation", strconv.FormatInt(o.gen, 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(o.data)))
	w.Write(o.data)
}

func (f *fakeGCS) upload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		gerr(w, 400, "bad content type")
		return
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	var meta struct{ Name string }
	var data []byte
	for i := 0; ; i++ {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		body, _ := io.ReadAll(part)
		if i == 0 {
			json.Unmarshal(body, &meta)
		} else {
			data = body
		}
	}
	name := meta.Name
	if name == "" {
		name = q.Get("name")
	}
	cur, exists := f.objs[name]
	if m := q.Get("ifGenerationMatch"); m != "" {
		want, _ := strconv.ParseInt(m, 10, 64)
		if (want == 0 && exists) || (want != 0 && (!exists || cur.gen != want)) {
			gerr(w, 412, "Precondition Failed")
			return
		}
	}
	if f.objs == nil {
		f.objs = map[string]fakeObj{}
	}
	f.gen++
	o := fakeObj{data: data, gen: f.gen}
	f.objs[name] = o
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(f.resource(name, o))
}

func (f *fakeGCS) list(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	prefix, token := get("prefix"), get("pageToken")
	var names []string
	for n := range f.objs {
		if strings.HasPrefix(n, prefix) && n > token {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	res := map[string]any{"kind": "storage#objects"}
	if len(names) > 1000 {
		names = names[:1000]
		res["nextPageToken"] = names[999]
	}
	items := []map[string]any{}
	for _, n := range names {
		items = append(items, f.resource(n, f.objs[n]))
	}
	res["items"] = items
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func newBucket(t *testing.T, f *fakeGCS) objstore.Bucket {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	b, err := openBucket(Config{Bucket: "test-bucket", Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// S4, S5, S6, S7, S9: the shared conformance suite, against the fake GCS.
func TestConformance(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Bucket { return newBucket(t, &fakeGCS{}) })
}

// S8: the config is validated before any request.
func TestParseConfig(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{``, "bucket"},
		{`{}`, "bucket"},
		{`{"bucket":"b","secret":"x"}`, `"secret"`},
		{`{"bucket":"b","credentials":"x"}`, `"credentials"`},
	} {
		_, err := ParseConfig(json.RawMessage(tc.raw))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v", tc.raw, err)
		}
	}
	called := false
	h := Handler(func(Config) (objstore.Bucket, error) { called = true; return &objstore.MemBucket{}, nil })
	if _, err := h.Handle("list_pages", json.RawMessage(`{"secret":"x"}`), nil); err == nil || called {
		t.Errorf("a bad config reached the bucket: %v called=%v", err, called)
	}
}

// S9: a rejected credential is `auth`, a missing object `not_found`.
func TestErrorMapping(t *testing.T) {
	f := &fakeGCS{}
	b := newBucket(t, f)
	if _, err := b.Get("nope"); err != objstore.ErrNotFound {
		t.Errorf("missing: %v", err)
	}
	if _, err := b.Version("nope"); err != objstore.ErrNotFound {
		t.Errorf("missing attrs: %v", err)
	}
	f.mu.Lock()
	f.deny = true
	f.mu.Unlock()
	_, err := b.Get("x")
	ae, ok := err.(*tracker.AdapterError)
	if !ok || ae.Code != tracker.ErrCodeAuth {
		t.Fatalf("denied: %#v", err)
	}
}

// TestLive runs the conformance suite against a real bucket. It writes under
// wiki/ and leaves the objects behind: use an empty throwaway bucket.
func TestLive(t *testing.T) {
	bucket := os.Getenv("QRTX_WIKI_GCS_LIVE_BUCKET")
	if bucket == "" {
		t.Skip("set QRTX_WIKI_GCS_LIVE_BUCKET to run against a real bucket")
	}
	objstoretest.Run(t, func(t *testing.T) objstore.Bucket {
		b, err := openBucket(Config{Bucket: bucket})
		if err != nil {
			t.Fatal(err)
		}
		return b
	})
}

// S9: a write to a bucket that does not exist is `unavailable`, never a stale-version conflict.
func TestMissingBucket(t *testing.T) {
	srv := httptest.NewServer(&fakeGCS{})
	t.Cleanup(srv.Close)
	b, err := openBucket(Config{Bucket: "no-such-bucket", Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	code := func(err error) string {
		if ae, ok := err.(*tracker.AdapterError); ok {
			return ae.Code
		}
		return "other: " + fmt.Sprint(err)
	}
	// the client reports a missing bucket on a download as a missing object;
	// the write that follows names the bucket
	if _, err := b.Put("k", []byte("x"), "", true); code(err) != tracker.ErrCodeUnavailable {
		t.Errorf("create: %v", err)
	}
	if _, err := b.Put("k", []byte("x"), "5", false); code(err) != tracker.ErrCodeUnavailable {
		t.Errorf("update: %v", err)
	}
}

// The prefix always ends in a slash, so `qrtx` and `qrtx/` are one wiki.
func TestPrefixNormalised(t *testing.T) {
	for in, want := range map[string]string{"": "", "qrtx": "qrtx/", "qrtx/": "qrtx/", "a/b": "a/b/"} {
		c, err := ParseConfig(json.RawMessage(`{"bucket":"b","prefix":` + fmt.Sprintf("%q", in) + `}`))
		if err != nil || c.Prefix != want {
			t.Errorf("%q: %q %v", in, c.Prefix, err)
		}
	}
}
