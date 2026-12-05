package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

func TestAssetHeaders(t *testing.T) {
	s, err := wikifs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(s))
	defer srv.Close()
	put := `{"protocol":"sdd.adapter/v1","kind":"wiki","op":"put_asset","args":{"path":"a.svg","data":"` +
		"PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciPjxyZWN0Lz48L3N2Zz4=" + `"}}`
	resp, err := http.Post(srv.URL+"/rpc", "application/json", strings.NewReader(put))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("put: %v %v", resp, err)
	}
	resp, err = http.Get(srv.URL + "/asset/a.svg")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("get: %v %v", resp, err)
	}
	if got := resp.Header.Get("Content-Security-Policy"); got != "sandbox" {
		t.Errorf("CSP = %q", got)
	}
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("nosniff = %q", got)
	}
	if got := resp.Header.Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("content type = %q", got)
	}
	// unsafe svg over HTTP is refused and not stored
	bad := `{"protocol":"sdd.adapter/v1","kind":"wiki","op":"put_asset","args":{"path":"b.svg","data":"PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIG9ubG9hZD0ieCgpIj48L3N2Zz4="}}`
	resp, _ = http.Post(srv.URL+"/rpc", "application/json", strings.NewReader(bad))
	if resp.StatusCode != 400 {
		t.Errorf("unsafe svg status = %d", resp.StatusCode)
	}
}
