package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

func sessionStore(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "qrtx-2026-11-29.jsonl"),
		`{"at":"2026-11-29T12:10:00Z","name":"change status","attrs":{"project":"p","change":"a","session.id":"s1","success":true}}
{"at":"2026-11-29T12:40:00Z","name":"change status","attrs":{"project":"q","change":"b","session.id":"s2","success":false}}
{"at":"2026-11-29T12:41:00Z","name":"change status","attrs":{"project":"q","change":"b","success":true}}
`)
	write(t, filepath.Join(dir, "events-2026-11-29.jsonl"),
		`{"at":"2026-11-29T12:05:00Z","name":"api_request","attrs":{"session.id":"s1","event.sequence":1,"output_tokens":1,"cost_usd":0.5}}
{"at":"2026-11-29T12:15:00Z","name":"api_request","attrs":{"session.id":"s1","event.sequence":2,"input_tokens":2,"cache_creation_tokens":3,"cache_read_tokens":4,"output_tokens":10,"cost_usd":0.25}}
`)
	t.Setenv(telemetry.EnvDir, dir)
}

// S3: the report without --session prints what it printed before.
func TestTelemetrySessionReportUnchanged(t *testing.T) {
	sessionStore(t)
	const text = `CHANGE  PROJECT  COMMANDS  FAILED  SESSIONS  NO USAGE  REQUESTS  IN+WRITE  CACHE READ  OUT      COST USD
a       p        1         0       1         0         1         5         4           10       0.2500
b       q        2         1       1         1         missing   missing   missing     missing  missing
b: 1 command(s) had no session id
unattributed: 1 requests, 1 output tokens, 0.5000 USD
`
	const json = `{
  "changes": [
    {
      "project": "p",
      "change": "a",
      "commands": 1,
      "failures": 0,
      "sessions": 1,
      "sessions_without_usage": 0,
      "commands_without_session": 0,
      "usage": {
        "requests": 1,
        "input_tokens": 2,
        "output_tokens": 10,
        "cache_read_tokens": 4,
        "cache_write_tokens": 3,
        "cost_usd": 0.25
      }
    }
  ],
  "unattributed": {
    "requests": 1,
    "input_tokens": 0,
    "output_tokens": 1,
    "cache_read_tokens": 0,
    "cache_write_tokens": 0,
    "cost_usd": 0.5
  },
  "broken_lines": 0
}
`
	if out, _, err := run(t, "telemetry", "report"); err != nil || out != text {
		t.Fatalf("text: %v\n%q", err, out)
	}
	if out, _, err := run(t, "telemetry", "report", "--change", "a", "--json"); err != nil || out != json {
		t.Fatalf("json: %v\n%q", err, out)
	}
}

// S2, S3: the session view, its missing form and refused flags.
func TestTelemetrySessionCommand(t *testing.T) {
	sessionStore(t)
	out, _, err := run(t, "telemetry", "report", "--session", "s1")
	if err != nil || !strings.Contains(out, "total") || !strings.Contains(out, "0.7500") || !strings.Contains(out, "api errors: 0") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, _, err = run(t, "telemetry", "report", "--session", "nobody")
	if err != nil || !strings.Contains(out, "usage: missing") || strings.Contains(out, "total") {
		t.Fatalf("missing: %v\n%s", err, out)
	}
	out, _, err = run(t, "telemetry", "report", "--session", "nobody", "--json")
	if err != nil || !strings.Contains(out, `"usage": null`) {
		t.Fatalf("missing json: %v\n%s", err, out)
	}
	for _, args := range [][]string{
		{"--session", "s1", "--change", "a"},
		{"--session"},
		{"--session", ""},
		{"--session", "--json"},
	} {
		if out, _, err := run(t, append([]string{"telemetry", "report"}, args...)...); err == nil {
			t.Errorf("%v accepted:\n%s", args, out)
		}
	}
}
