// Command qrtx-wiki-s3 is the wiki@v1 plugin for an S3 bucket (or an
// S3-compatible store such as MinIO). qrtx runs it once per op:
//
//	docs:
//	  wiki:
//	    driver: s3
//	    config:
//	      bucket: my-wiki        # required
//	      prefix: qrtx/          # optional key prefix
//	      region: eu-west-1      # optional; else the AWS config chain
//	      endpoint: http://localhost:9000   # optional, for S3-compatible stores
//	      path_style: true       # optional, usually with endpoint
//
// Credentials come from the AWS SDK's default chain (environment, shared
// config, roles), never from .sdd.yaml. Writes use If-None-Match and If-Match,
// so the store itself refuses a stale write. See docs/wiki-protocol.md.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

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
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	Region    string `json:"region"`
	Endpoint  string `json:"endpoint"`
	PathStyle bool   `json:"path_style"`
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
			return c, wiki.Invalidf("config key %s is not supported (credentials come from the AWS SDK chain, not from config)", rest)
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
	opts := []func(*config.LoadOptions) error{}
	if c.Region != "" {
		opts = append(opts, config.WithRegion(c.Region))
	}
	cfg, err := config.LoadDefaultConfig(context.Background(), opts...)
	if err != nil {
		return nil, &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: "loading the AWS configuration: " + err.Error()}
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
		}
		o.UsePathStyle = c.PathStyle
		// a single PutObject, no checksum trailer: the ETag stays a plain change token
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		// stores that send no checksum headers must not make every op warn on stderr
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return &Bucket{Client: client, Name: c.Bucket}, nil
}

// Bucket is an objstore.Bucket over an S3 bucket.
type Bucket struct {
	Client *s3.Client
	Name   string
}

var _ objstore.Bucket = (*Bucket)(nil)

func etag(p *string) string { return strings.Trim(aws.ToString(p), `"`) }

// mapErr turns an SDK error into the adapter errors of the contract.
func mapErr(err error, notFound, conflict, missingIsConflict bool) error {
	var re interface{ HTTPStatusCode() int }
	status := 0
	if errors.As(err, &re) {
		status = re.HTTPStatusCode()
	}
	code := ""
	var ae smithy.APIError
	if errors.As(err, &ae) {
		code = ae.ErrorCode()
	}
	switch {
	case code == "NoSuchBucket":
		return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "the bucket does not exist: " + err.Error()}
	case notFound && (status == http.StatusNotFound || code == "NoSuchKey" || code == "NotFound"):
		return objstore.ErrNotFound
	case conflict && (status == http.StatusPreconditionFailed || status == http.StatusConflict || code == "PreconditionFailed" || code == "ConditionalRequestConflict" || (missingIsConflict && code == "NoSuchKey")):
		return objstore.ErrConflict
	case status == http.StatusForbidden || status == http.StatusUnauthorized || strings.Contains(code, "AccessDenied") || strings.Contains(code, "InvalidAccessKey") || strings.Contains(code, "SignatureDoesNotMatch") || strings.Contains(code, "ExpiredToken") || strings.Contains(err.Error(), "failed to retrieve credentials") || strings.Contains(err.Error(), "NoCredentialProviders"):
		return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: err.Error()}
	}
	return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: err.Error()}
}

func (b *Bucket) Get(key string) (objstore.Object, error) {
	out, err := b.Client.GetObject(context.Background(), &s3.GetObjectInput{Bucket: &b.Name, Key: &key})
	if err != nil {
		return objstore.Object{}, mapErr(err, true, false, false)
	}
	defer out.Body.Close()
	data, err := io.ReadAll(out.Body)
	if err != nil {
		return objstore.Object{}, &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: err.Error()}
	}
	return objstore.Object{Data: data, Version: etag(out.ETag)}, nil
}

func (b *Bucket) Put(key string, data []byte, base string, create bool) (string, error) {
	in := &s3.PutObjectInput{Bucket: &b.Name, Key: &key, Body: bytes.NewReader(data)}
	if create {
		in.IfNoneMatch = aws.String("*")
	} else {
		in.IfMatch = aws.String(`"` + base + `"`)
	}
	out, err := b.Client.PutObject(context.Background(), in)
	if err != nil {
		return "", mapErr(err, false, true, !create)
	}
	return etag(out.ETag), nil
}

func (b *Bucket) Version(key string) (string, error) {
	out, err := b.Client.HeadObject(context.Background(), &s3.HeadObjectInput{Bucket: &b.Name, Key: &key})
	if err != nil {
		return "", mapErr(err, true, false, false)
	}
	return etag(out.ETag), nil
}

func (b *Bucket) List(prefix, token string) ([]wiki.Info, string, error) {
	in := &s3.ListObjectsV2Input{Bucket: &b.Name, Prefix: &prefix}
	if token != "" {
		in.ContinuationToken = &token
	}
	out, err := b.Client.ListObjectsV2(context.Background(), in)
	if err != nil {
		return nil, "", mapErr(err, false, false, false)
	}
	infos := make([]wiki.Info, 0, len(out.Contents))
	for _, o := range out.Contents {
		infos = append(infos, wiki.Info{Path: aws.ToString(o.Key), Version: etag(o.ETag)})
	}
	next := ""
	if aws.ToBool(out.IsTruncated) {
		next = aws.ToString(out.NextContinuationToken)
	}
	return infos, next, nil
}
