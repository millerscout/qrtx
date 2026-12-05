// Command qrtx-wiki-gcs is the wiki@v1 plugin for a Google Cloud Storage
// bucket. qrtx runs it once per op:
//
//	docs:
//	  wiki:
//	    driver: gcs
//	    config:
//	      bucket: my-wiki        # required
//	      prefix: qrtx/          # optional object name prefix
//	      endpoint: localhost:4443   # optional: a storage emulator, no authentication
//
// Credentials come from Google application default credentials, never from
// .sdd.yaml. Writes use generation preconditions, so the store itself refuses
// a stale write. See docs/wiki-protocol.md.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/iterator"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

func main() {
	kit.Main(map[string]kit.Handler{wiki.Kind: Handler(openBucket)})
}

// Config is the plugin's config block.
type Config struct {
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix"`
	Endpoint string `json:"endpoint"`
}

// ParseConfig validates the config block: a bucket is required and an unknown
// key (such as a secret) is refused by name.
func ParseConfig(raw json.RawMessage) (Config, error) {
	var c Config
	if len(raw) == 0 {
		return c, wiki.Invalidf("config needs a bucket")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		if rest, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return c, wiki.Invalidf("config key %s is not supported (credentials come from application default credentials, not from config)", rest)
		}
		return c, wiki.Invalidf("config: %v", err)
	}
	if strings.TrimSpace(c.Bucket) == "" {
		return c, wiki.Invalidf("config needs a bucket")
	}
	if c.Prefix != "" && !strings.HasSuffix(c.Prefix, "/") {
		c.Prefix += "/"
	}
	return c, nil
}

// Handler serves wiki@v1 over the bucket open builds from the config.
func Handler(open func(Config) (objstore.Bucket, error)) kit.Handler {
	return kit.HandlerFunc(func(op string, config, args json.RawMessage) (any, error) {
		c, err := ParseConfig(config)
		if err != nil {
			return nil, err
		}
		b, err := open(c)
		if err != nil {
			return nil, err
		}
		return kit.WikiHandler(&objstore.Store{Bucket: b, Prefix: c.Prefix}).Handle(op, config, args)
	})
}

func openBucket(c Config) (objstore.Bucket, error) {
	if c.Endpoint != "" {
		// the client's own switch for an emulator: plain HTTP, no credentials
		os.Setenv("STORAGE_EMULATOR_HOST", c.Endpoint)
	}
	client, err := storage.NewClient(context.Background())
	if err != nil {
		return nil, &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: "creating the storage client: " + err.Error()}
	}
	return &Bucket{h: client.Bucket(c.Bucket)}, nil
}

// Bucket is an objstore.Bucket over a GCS bucket; the version is the object's
// generation.
type Bucket struct {
	h *storage.BucketHandle
}

var _ objstore.Bucket = (*Bucket)(nil)

// mapErr turns a client error into the adapter errors of the contract.
func mapErr(err error, notFound, conflict, missingIsConflict bool) error {
	if errors.Is(err, storage.ErrBucketNotExist) || (strings.Contains(strings.ToLower(err.Error()), "bucket") && strings.Contains(err.Error(), "404")) {
		return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "the bucket does not exist: " + err.Error()}
	}
	if errors.Is(err, storage.ErrObjectNotExist) && notFound {
		return objstore.ErrNotFound
	}
	status := 0
	var ge *googleapi.Error
	if errors.As(err, &ge) {
		status = ge.Code
	}
	switch {
	case notFound && status == http.StatusNotFound:
		return objstore.ErrNotFound
	case conflict && (status == http.StatusPreconditionFailed || status == http.StatusConflict || (missingIsConflict && status == http.StatusNotFound)):
		return objstore.ErrConflict
	case status == http.StatusUnauthorized || status == http.StatusForbidden || strings.Contains(err.Error(), "could not find default credentials") || strings.Contains(err.Error(), "invalid_grant"):
		return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: err.Error()}
	}
	return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: err.Error()}
}

func (b *Bucket) Get(key string) (objstore.Object, error) {
	r, err := b.h.Object(key).NewReader(context.Background())
	if err != nil {
		return objstore.Object{}, mapErr(err, true, false, false)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		return objstore.Object{}, mapErr(err, true, false, false)
	}
	return objstore.Object{Data: data, Version: strconv.FormatInt(r.Attrs.Generation, 10)}, nil
}

func (b *Bucket) Put(key string, data []byte, base string, create bool) (string, error) {
	o := b.h.Object(key)
	if create {
		o = o.If(storage.Conditions{DoesNotExist: true})
	} else {
		gen, err := strconv.ParseInt(base, 10, 64)
		if err != nil || gen <= 0 {
			return "", objstore.ErrConflict
		}
		o = o.If(storage.Conditions{GenerationMatch: gen})
	}
	w := o.NewWriter(context.Background())
	if _, err := w.Write(data); err != nil {
		w.Close()
		return "", mapErr(err, false, true, !create)
	}
	if err := w.Close(); err != nil {
		return "", mapErr(err, false, true, !create)
	}
	return strconv.FormatInt(w.Attrs().Generation, 10), nil
}

func (b *Bucket) Version(key string) (string, error) {
	a, err := b.h.Object(key).Attrs(context.Background())
	if err != nil {
		return "", mapErr(err, true, false, false)
	}
	return strconv.FormatInt(a.Generation, 10), nil
}

func (b *Bucket) List(prefix, token string) ([]wiki.Info, string, error) {
	it := b.h.Objects(context.Background(), &storage.Query{Prefix: prefix})
	var attrs []*storage.ObjectAttrs
	next, err := iterator.NewPager(it, 1000, token).NextPage(&attrs)
	if err != nil {
		return nil, "", mapErr(err, false, false, false)
	}
	infos := make([]wiki.Info, 0, len(attrs))
	for _, a := range attrs {
		infos = append(infos, wiki.Info{Path: a.Name, Version: strconv.FormatInt(a.Generation, 10)})
	}
	return infos, next, nil
}
