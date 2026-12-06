package telemetry

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	maxBody      = 4 << 20
	maxPlain     = 16 << 20
	maxValue     = 200
	serviceName  = "qrtx-telemetry"
	tokenHeader  = "X-Qrtx-Token"
	pollInterval = 2 * time.Second
)

// allowed lists every attribute that is stored. Anything else, including
// personal attributes, prompts, replies and log bodies, is dropped.
var allowed = map[string]bool{}

func init() {
	for _, k := range []string{
		"session.id", "event.sequence", "model", "type", "effort", "query_source", "speed",
		"start_type", "decision", "source", "tool_name", "tool_source", "success",
		"duration_ms", "ttft_ms", "input_tokens", "output_tokens", "cache_read_tokens",
		"cache_creation_tokens", "cache_creation_1h_tokens", "cache_creation_5m_tokens",
		"cost_usd", "prompt_length", "response_length", "tool_input_size_bytes",
		"tool_result_size_bytes", "status_code", "attempt", "skill.name", "agent.name",
	} {
		allowed[k] = true
	}
}

var nameRE = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,80}$`)

type anyValue struct {
	String *string         `json:"stringValue"`
	Bool   *bool           `json:"boolValue"`
	Int    json.RawMessage `json:"intValue"` // a string or a number
	Double *float64        `json:"doubleValue"`
}

type keyValue struct {
	Key   string   `json:"key"`
	Value anyValue `json:"value"`
}

type logsRequest struct {
	ResourceLogs []struct {
		ScopeLogs []struct {
			LogRecords []struct {
				TimeUnixNano json.RawMessage `json:"timeUnixNano"`
				Attributes   []keyValue      `json:"attributes"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
}

type point struct {
	TimeUnixNano json.RawMessage `json:"timeUnixNano"`
	AsDouble     *float64        `json:"asDouble"`
	AsInt        json.RawMessage `json:"asInt"`
	Attributes   []keyValue      `json:"attributes"`
}

type metricsRequest struct {
	ResourceMetrics []struct {
		ScopeMetrics []struct {
			Metrics []struct {
				Name string `json:"name"`
				Sum  *struct {
					DataPoints []point `json:"dataPoints"`
				} `json:"sum"`
				Gauge *struct {
					DataPoints []point `json:"dataPoints"`
				} `json:"gauge"`
			} `json:"metrics"`
		} `json:"scopeMetrics"`
	} `json:"resourceMetrics"`
}

func number(raw json.RawMessage) (float64, bool) {
	s := string(raw)
	if u, err := strconv.Unquote(s); err == nil {
		s = u
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func stamp(raw json.RawMessage, now time.Time) time.Time {
	s := string(raw)
	if u, err := strconv.Unquote(s); err == nil {
		s = u
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		return time.Unix(0, n).UTC()
	}
	return now.UTC()
}

func filter(attrs []keyValue) map[string]any {
	out := map[string]any{}
	for _, a := range attrs {
		if !allowed[a.Key] {
			continue
		}
		switch v := a.Value; {
		case v.String != nil:
			s := *v.String
			if len(s) > maxValue {
				s = s[:maxValue]
			}
			out[a.Key] = s
		case v.Bool != nil:
			out[a.Key] = *v.Bool
		case v.Double != nil:
			out[a.Key] = *v.Double
		case v.Int != nil:
			if n, ok := number(v.Int); ok {
				out[a.Key] = n
			}
		}
	}
	return out
}

func parseLogs(body []byte, now time.Time) ([]Record, error) {
	var req logsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	var out []Record
	for _, r := range req.ResourceLogs {
		for _, s := range r.ScopeLogs {
			for _, l := range s.LogRecords {
				name := ""
				for _, a := range l.Attributes {
					if a.Key == "event.name" && a.Value.String != nil {
						name = *a.Value.String
					}
				}
				if nameRE.MatchString(name) {
					out = append(out, Record{At: stamp(l.TimeUnixNano, now), Name: name, Attrs: filter(l.Attributes)})
				}
			}
		}
	}
	return out, nil
}

func parseMetrics(body []byte, now time.Time) ([]Record, error) {
	var req metricsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	var out []Record
	for _, r := range req.ResourceMetrics {
		for _, s := range r.ScopeMetrics {
			for _, m := range s.Metrics {
				var points []point
				if m.Sum != nil {
					points = append(points, m.Sum.DataPoints...)
				}
				if m.Gauge != nil {
					points = append(points, m.Gauge.DataPoints...)
				}
				if !nameRE.MatchString(m.Name) {
					continue
				}
				for _, p := range points {
					rec := Record{At: stamp(p.TimeUnixNano, now), Name: m.Name, Value: p.AsDouble, Attrs: filter(p.Attributes)}
					if n, ok := number(p.AsInt); rec.Value == nil && ok {
						rec.Value = &n
					}
					out = append(out, rec)
				}
			}
		}
	}
	return out, nil
}

type health struct {
	Service string `json:"service"`
	Dir     string `json:"dir"`
}

// Handler serves the receiver for the store in dir. stop is called on an
// authorized shutdown request.
func Handler(dir string, stop func()) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(health{serviceName, dir})
	})
	mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
		st, err := LoadState(dir)
		if err != nil || st.Token == "" || r.Header.Get(tokenHeader) != st.Token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		// Send the reply before the server closes this connection.
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go stop()
	})
	receive := func(source string, parse func([]byte, time.Time) ([]Record, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
				http.Error(w, "only application/json", http.StatusUnsupportedMediaType)
				return
			}
			var body io.Reader = http.MaxBytesReader(w, r.Body, maxBody)
			switch r.Header.Get("Content-Encoding") {
			case "", "identity":
			case "gzip":
				z, err := gzip.NewReader(body)
				if err != nil {
					http.Error(w, "bad gzip", http.StatusBadRequest)
					return
				}
				body = z
			default:
				http.Error(w, "unknown encoding", http.StatusUnsupportedMediaType)
				return
			}
			raw, err := io.ReadAll(io.LimitReader(body, maxPlain+1))
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) || len(raw) > maxPlain {
				http.Error(w, "too large", http.StatusRequestEntityTooLarge)
				return
			}
			if err != nil {
				http.Error(w, "unreadable body", http.StatusBadRequest)
				return
			}
			now := time.Now()
			records, err := parse(raw, now)
			if err != nil {
				http.Error(w, "bad JSON", http.StatusBadRequest)
				return
			}
			if !Enabled(dir) {
				http.Error(w, "not enabled", http.StatusServiceUnavailable)
				return
			}
			if err := Append(dir, source, now, records); err != nil {
				http.Error(w, "store unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "{}")
		}
	}
	mux.HandleFunc("POST /v1/logs", receive(sourceEvents, parseLogs))
	mux.HandleFunc("POST /v1/metrics", receive(sourceMetrics, parseMetrics))
	// A foreign Host header means a web page reached us through another name.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// shutdownGrace is how long a stop waits for open requests before it closes them.
var shutdownGrace = time.Second

// Serve runs the receiver on loopback until it is stopped or telemetry is no
// longer enabled. While not enabled it returns at once and creates nothing.
func Serve(dir string) error {
	st, err := LoadState(dir)
	if err != nil {
		return err
	}
	if len(st.Installs) == 0 {
		return ErrNotEnabled
	}
	l, err := net.Listen("tcp", address(st.Port))
	if err != nil {
		if p := probe(dir, st.Port); p == Running {
			return nil // another receiver for this store won the port
		}
		return err
	}
	_ = os.Remove(startErrorPath(dir))
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	// Serve returns as soon as Shutdown starts, but requests still being
	// handled finish only when Shutdown returns, so Serve waits for it.
	var stopping atomic.Bool
	stopped := make(chan struct{})
	srv.Handler = Handler(dir, func() {
		if !stopping.CompareAndSwap(false, true) {
			return // a second request while the first is shutting down
		}
		defer close(stopped)
		// Let the reply to the shutdown request finish, then close what is left.
		ctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if srv.Shutdown(ctx) != nil {
			_ = srv.Close()
		}
	})
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(pollInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if s, err := LoadState(dir); err == nil && (len(s.Installs) == 0 || s.Port != st.Port) {
					_ = srv.Close()
					return
				}
			}
		}
	}()
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if stopping.Load() {
		<-stopped
	}
	return nil
}
