// Command qrtx-wiki-http serves a wiki@v1 store over HTTP.
//
//	POST /rpc          one sdd.adapter/v1 request, as qrtx sends it to a plugin
//	GET  /asset/<path> the asset bytes, with sandbox headers
//
// It stores and serves bytes; it is not a wiki viewer. See docs/wiki-protocol.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

func main() {
	root := flag.String("root", "", "wiki root directory (required)")
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	flag.Parse()
	if *root == "" {
		fmt.Fprintln(os.Stderr, "qrtx-wiki-http: --root is required")
		os.Exit(2)
	}
	s, err := wikifs.New(*root)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("qrtx-wiki-http serving %s on %s", *root, *addr)
	log.Fatal(http.ListenAndServe(*addr, Handler(s)))
}

// Handler returns the HTTP handler for s.
func Handler(s wiki.Store) http.Handler {
	h := kit.WikiHandler(s)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /rpc", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, tracker.AdapterResponse{Error: &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: err.Error()}})
			return
		}
		var req tracker.AdapterRequest
		if err := json.Unmarshal(raw, &req); err != nil || req.Protocol != tracker.AdapterProtocol || req.Kind != wiki.Kind {
			writeJSON(w, http.StatusBadRequest, tracker.AdapterResponse{Error: &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: "not a wiki@v1 request"}})
			return
		}
		res, err := h.Handle(req.Op, req.Config, req.Args)
		if err != nil {
			var ae *tracker.AdapterError
			if !errors.As(err, &ae) {
				ae = &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: err.Error()}
			}
			writeJSON(w, statusFor(ae.Code), tracker.AdapterResponse{Error: ae})
			return
		}
		b, _ := json.Marshal(res)
		writeJSON(w, http.StatusOK, tracker.AdapterResponse{Result: b})
	})
	mux.HandleFunc("GET /asset/{path...}", func(w http.ResponseWriter, r *http.Request) {
		a, err := s.GetAsset(strings.TrimPrefix(r.PathValue("path"), "/"))
		if err != nil {
			var ae *tracker.AdapterError
			code := http.StatusBadRequest
			if errors.As(err, &ae) {
				code = statusFor(ae.Code)
			}
			http.Error(w, err.Error(), code)
			return
		}
		AssetHeaders(w.Header(), a.MediaType)
		_, _ = w.Write(a.Data)
	})
	return mux
}

// AssetHeaders sets the headers every asset response carries: the content type
// from the extension, a sandbox policy so a viewer cannot run script from an
// SVG, and no content sniffing.
func AssetHeaders(h http.Header, mediaType string) {
	h.Set("Content-Type", mediaType)
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
}

func statusFor(code string) int {
	switch code {
	case tracker.ErrCodeNotFound:
		return http.StatusNotFound
	case wiki.ErrCodeConflict:
		return http.StatusConflict
	case tracker.ErrCodeUnavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusBadRequest
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
