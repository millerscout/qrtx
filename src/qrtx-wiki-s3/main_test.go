package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
	"github.com/millerscout/qrtx/src/core/wiki/objstore/objstoretest"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// fakeS3 answers the calls the plugin makes, path-style: GetObject,
// HeadObject, PutObject with If-Match / If-None-Match, ListObjectsV2 (at most
// 1,000 keys a page).
type fakeS3 struct {
	mu   sync.Mutex
	objs map[string][]byte
	// deny makes every request fail with AccessDenied.
	deny bool
}

func etagOf(b []byte) string {
	s := md5.Sum(b)
	return `"` + hex.EncodeToString(s[:]) + `"`
}

func s3Err(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message></Error>`, code, code)
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deny {
		s3Err(w, 403, "AccessDenied")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	if bucket != "test-bucket" {
		s3Err(w, 404, "NoSuchBucket")
		return
	}
	switch {
	case r.Method == http.MethodGet && key == "":
		f.list(w, r)
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		d, ok := f.objs[key]
		if !ok {
			if r.Method == http.MethodHead {
				w.WriteHeader(404)
				return
			}
			s3Err(w, 404, "NoSuchKey")
			return
		}
		w.Header().Set("ETag", etagOf(d))
		w.Header().Set("Content-Length", fmt.Sprint(len(d)))
		if r.Method == http.MethodGet {
			w.Write(d)
		}
	case r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		cur, exists := f.objs[key]
		if inm := r.Header.Get("If-None-Match"); inm == "*" && exists {
			s3Err(w, 412, "PreconditionFailed")
			return
		}
		if im := r.Header.Get("If-Match"); im != "" {
			if !exists {
				s3Err(w, 404, "NoSuchKey")
				return
			}
			if im != etagOf(cur) {
				s3Err(w, 412, "PreconditionFailed")
				return
			}
		}
		if f.objs == nil {
			f.objs = map[string][]byte{}
		}
		f.objs[key] = body
		w.Header().Set("ETag", etagOf(body))
	default:
		s3Err(w, 405, "MethodNotAllowed")
	}
}

func (f *fakeS3) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	prefix, token := q.Get("prefix"), q.Get("continuation-token")
	var keys []string
	for k := range f.objs {
		if strings.HasPrefix(k, prefix) && k > token {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	type content struct {
		Key  string
		ETag string
	}
	res := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		Contents              []content
	}{}
	if len(keys) > 1000 {
		keys = keys[:1000]
		res.IsTruncated, res.NextContinuationToken = true, keys[999]
	}
	for _, k := range keys {
		res.Contents = append(res.Contents, content{k, etagOf(f.objs[k])})
	}
	w.Header().Set("Content-Type", "application/xml")
	xml.NewEncoder(w).Encode(res)
}

func newBucket(t *testing.T, f *fakeS3) objstore.Bucket {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_CONFIG_FILE", "/nonexistent")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nonexistent")
	b, err := openBucket(Config{Bucket: "test-bucket", Region: "us-east-1", Endpoint: srv.URL, PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// S4, S5, S6, S7, S9: the shared conformance suite, against the fake S3.
func TestConformance(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Bucket { return newBucket(t, &fakeS3{}) })
}

// S8: the config is validated before any request.
func TestParseConfig(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{``, "bucket"},
		{`{}`, "bucket"},
		{`{"bucket":"  "}`, "bucket"},
		{`{"bucket":"b","secret":"x"}`, `"secret"`},
		{`{"bucket":"b","access_key":"x"}`, `"access_key"`},
	} {
		_, err := ParseConfig(json.RawMessage(tc.raw))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v", tc.raw, err)
		}
	}
	if c, err := ParseConfig(json.RawMessage(`{"bucket":"b","prefix":"p/","region":"r","endpoint":"http://x","path_style":true}`)); err != nil || c.Bucket != "b" || !c.PathStyle {
		t.Errorf("good config: %+v %v", c, err)
	}
	called := false
	h := Handler(func(Config) (objstore.Bucket, error) { called = true; return &objstore.MemBucket{}, nil })
	if _, err := h.Handle("list_pages", json.RawMessage(`{"secret":"x"}`), nil); err == nil || called {
		t.Errorf("a bad config reached the bucket: %v called=%v", err, called)
	}
}

// S9: a rejected credential is `auth`, a missing key `not_found`.
func TestErrorMapping(t *testing.T) {
	f := &fakeS3{}
	b := newBucket(t, f)
	if _, err := b.Get("nope"); err != objstore.ErrNotFound {
		t.Errorf("missing: %v", err)
	}
	if _, err := b.Version("nope"); err != objstore.ErrNotFound {
		t.Errorf("missing head: %v", err)
	}
	f.mu.Lock()
	f.deny = true
	f.mu.Unlock()
	_, err := b.Get("x")
	ae, ok := err.(*tracker.AdapterError)
	if !ok || ae.Code != tracker.ErrCodeAuth || !strings.Contains(ae.Message, "AccessDenied") {
		t.Fatalf("denied: %#v", err)
	}
}

// TestLive runs the conformance suite against a real bucket. It writes under
// wiki/ and leaves the objects behind: use an empty throwaway bucket.
func TestLive(t *testing.T) {
	bucket := os.Getenv("QRTX_WIKI_S3_LIVE_BUCKET")
	if bucket == "" {
		t.Skip("set QRTX_WIKI_S3_LIVE_BUCKET to run against a real bucket")
	}
	objstoretest.Run(t, func(t *testing.T) objstore.Bucket {
		b, err := openBucket(Config{Bucket: bucket, Region: os.Getenv("QRTX_WIKI_S3_LIVE_REGION"), Endpoint: os.Getenv("QRTX_WIKI_S3_LIVE_ENDPOINT"), PathStyle: os.Getenv("QRTX_WIKI_S3_LIVE_ENDPOINT") != ""})
		if err != nil {
			t.Fatal(err)
		}
		return b
	})
}

// The whole plugin path: one envelope in, one response out, through kit.Serve.
func TestServeEnvelope(t *testing.T) {
	srv := httptest.NewServer(&fakeS3{})
	t.Cleanup(srv.Close)
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_CONFIG_FILE", "/nonexistent")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nonexistent")
	cfg := fmt.Sprintf(`{"bucket":"test-bucket","region":"us-east-1","endpoint":%q,"path_style":true,"prefix":"w/"}`, srv.URL)
	call := func(op, args string) (int, map[string]json.RawMessage) {
		var out strings.Builder
		code := kit.Serve(map[string]kit.Handler{wiki.Kind: Handler(openBucket)},
			strings.NewReader(fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"wiki","op":%q,"config":%s,"args":%s}`, op, cfg, args)), &out)
		var resp map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out.String()), &resp); err != nil {
			t.Fatalf("%s: %q", op, out.String())
		}
		return code, resp
	}
	if code, resp := call("put_page", `{"path":"a.md","body":"hello","base_version":""}`); code != 0 || !strings.Contains(string(resp["result"]), `"version"`) {
		t.Fatalf("put: %d %v", code, resp)
	}
	if code, resp := call("get_page", `{"path":"a.md"}`); code != 0 || !strings.Contains(string(resp["result"]), `"body":"hello"`) {
		t.Fatalf("get: %d %v", code, resp)
	}
	if code, resp := call("put_page", `{"path":"a.md","body":"again","base_version":""}`); code != 1 || !strings.Contains(string(resp["error"]), `"conflict"`) {
		t.Fatalf("second create: %d %v", code, resp)
	}
}

// S9: a bucket that does not exist is `unavailable`, never a stale-version conflict or not_found.
func TestMissingBucket(t *testing.T) {
	srv := httptest.NewServer(&fakeS3{})
	t.Cleanup(srv.Close)
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_CONFIG_FILE", "/nonexistent")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nonexistent")
	b, err := openBucket(Config{Bucket: "no-such-bucket", Region: "us-east-1", Endpoint: srv.URL, PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	code := func(err error) string {
		if ae, ok := err.(*tracker.AdapterError); ok {
			return ae.Code
		}
		return "other: " + fmt.Sprint(err)
	}
	if _, err := b.Get("k"); code(err) != tracker.ErrCodeUnavailable {
		t.Errorf("get: %v", err)
	}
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
