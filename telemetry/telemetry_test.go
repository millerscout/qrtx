package telemetry

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func enabledDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	st := State{Port: 1, Token: "tok", Installs: map[string]Install{"s": {}}}
	if err := saveState(dir, st); err != nil {
		t.Fatal(err)
	}
	return dir
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "telemetry", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func stored(t *testing.T, dir string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	var all strings.Builder
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(raw)
	}
	return all.String()
}

func post(h http.Handler, path, host, contentType, encoding string, body []byte) int {
	r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	r.Host = host
	r.Header.Set("Content-Type", contentType)
	if encoding != "" {
		r.Header.Set("Content-Encoding", encoding)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func zipped(b []byte) []byte {
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	_, _ = z.Write(b)
	_ = z.Close()
	return out.Bytes()
}

// S7: nothing personal or textual from a real export is stored.
func TestTelemetryReceiverStoresOnlyAllowed(t *testing.T) {
	dir := enabledDir(t)
	h := Handler(dir, func() {})
	logs := fixture(t, "logs.json")
	extra := strings.Replace(string(logs), `"attributes": [`, `"body": {"stringValue": "FAKE BODY TEXT"}, "attributes": [{"key": "surprise", "value": {"stringValue": "FAKE UNKNOWN"}},`, 1)
	if code := post(h, "/v1/logs", "127.0.0.1:1", "application/json", "", []byte(extra)); code != 200 {
		t.Fatalf("logs: %d", code)
	}
	if code := post(h, "/v1/metrics", "localhost:1", "application/json; charset=utf-8", "gzip", zipped(fixture(t, "metrics.json"))); code != 200 {
		t.Fatalf("metrics: %d", code)
	}
	got := stored(t, dir)
	for _, bad := range []string{"FAKE", "example.invalid", "user.", "organization", `"prompt":`, `"prompt_text":`, `"response":`} {
		if strings.Contains(got, bad) {
			t.Errorf("stored %q", bad)
		}
	}
	events, _, _ := Read(dir, sourceEvents)
	metrics, _, _ := Read(dir, sourceMetrics)
	if len(events) != 5 || len(metrics) == 0 || metrics[0].Value == nil {
		t.Fatalf("events %d metrics %+v", len(events), metrics)
	}
	for _, e := range events {
		if e.Name == "api_request" && (e.Attrs["input_tokens"] == nil || e.Attrs["session.id"] == nil || e.Attrs["event.sequence"] == nil) {
			t.Fatalf("api_request lost fields: %v", e.Attrs)
		}
	}
}

// S6.
func TestTelemetryReceiverRefuses(t *testing.T) {
	dir := enabledDir(t)
	h := Handler(dir, func() {})
	ok := fixture(t, "logs.json")
	big := append([]byte(`{"x":"`), append(bytes.Repeat([]byte("a"), maxBody), '"', '}')...)
	bomb := zipped(bytes.Repeat([]byte(" "), maxPlain+10))
	for name, code := range map[string]int{
		"host":     post(h, "/v1/logs", "evil.example:1", "application/json", "", ok),
		"type":     post(h, "/v1/logs", "127.0.0.1:1", "text/plain", "", ok),
		"size":     post(h, "/v1/logs", "127.0.0.1:1", "application/json", "", big),
		"bomb":     post(h, "/v1/logs", "127.0.0.1:1", "application/json", "gzip", bomb),
		"encoding": post(h, "/v1/logs", "127.0.0.1:1", "application/json", "br", ok),
		"json":     post(h, "/v1/logs", "127.0.0.1:1", "application/json", "", []byte("{")),
		"shutdown": post(h, "/shutdown", "127.0.0.1:1", "application/json", "", nil),
	} {
		if code < 400 || code > 499 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if got := stored(t, dir); got != "" {
		t.Fatalf("stored %q", got)
	}
}

// S8 and D12.
func TestTelemetryStore(t *testing.T) {
	dir := enabledDir(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, "events-2026-11-29.jsonl")
	if err := os.WriteFile(path, []byte(`{"name":"api_request","at":"2026-11-29T11:00:00Z"}`+"\n"+`{"name":"cut`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Append(dir, sourceEvents, now, []Record{{At: now, Name: "after"}}); err != nil {
		t.Fatal(err)
	}
	recs, broken, err := Read(dir, sourceEvents)
	if err != nil || broken != 1 || len(recs) != 2 || recs[1].Name != "after" {
		t.Fatalf("%v %d %+v", err, broken, recs)
	}
	missing := filepath.Join(dir, "none")
	if err := Append(missing, sourceEvents, now, []Record{{Name: "x"}}); err == nil {
		t.Fatal("append created a store")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("directory exists")
	}
}

func TestTelemetryReport(t *testing.T) {
	dir := enabledDir(t)
	base := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	cmd := func(m int, project, change, session string, ok bool) {
		if err := RecordCommand(dir, Command{At: at(m), Command: "change status", Project: project, Change: change, Session: session, OK: ok}); err != nil {
			t.Fatal(err)
		}
	}
	var events []Record
	use := func(m int, session string, out int) {
		events = append(events, Record{At: at(m), Name: "api_request", Attrs: map[string]any{
			"session.id": session, "event.sequence": m, "output_tokens": out, "cost_usd": 0.5}})
	}
	// S15: one session, change a, then b, then a again.
	cmd(10, "p", "a", "s1", true)
	cmd(20, "p", "b", "s1", false)
	cmd(25, "p", "", "s1", true) // names no change: closes nothing
	cmd(30, "p", "a", "s1", true)
	use(5, "s1", 1)
	use(15, "s1", 10)
	use(27, "s1", 100)
	use(35, "s1", 1000)
	events = append(events, events[1]) // a retried export
	// S16 and S20: same slug in another project, with no usage.
	cmd(40, "q", "a", "s2", true)
	cmd(41, "q", "a", "", true)
	if err := Append(dir, sourceEvents, base, events); err != nil {
		t.Fatal(err)
	}
	r, err := BuildReport(dir, "")
	if err != nil || len(r.Changes) != 3 {
		t.Fatalf("%v %+v", err, r)
	}
	a, other, b := r.Changes[0], r.Changes[1], r.Changes[2]
	if a.Project != "p" || a.Usage.OutputTokens != 1010 || b.Usage.OutputTokens != 100 || b.Failures != 1 || r.Unattributed.OutputTokens != 1 {
		t.Fatalf("a %+v %+v b %+v %+v un %+v", a, a.Usage, b, b.Usage, r.Unattributed)
	}
	if other.Project != "q" || other.Usage != nil || other.SessionsWithoutUsage != 1 || other.CommandsNoSession != 1 {
		t.Fatalf("other %+v", other)
	}
	only, _ := BuildReport(dir, "b")
	if len(only.Changes) != 1 || only.Unattributed.OutputTokens != 1 {
		t.Fatalf("only %+v", only)
	}
}
