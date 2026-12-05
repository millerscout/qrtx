package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// compareFiles writes a store and the two runs files; version b costs half.
func compareFiles(t *testing.T) (store, runs, calibration string) {
	t.Helper()
	store, dir := t.TempDir(), t.TempDir()
	var events, metrics strings.Builder
	file := func(name string, versions ...string) string {
		var lines strings.Builder
		for i := 0; i < 5; i++ {
			for _, v := range versions {
				id := fmt.Sprintf("%s-%s-%d", name, v, i)
				cost := map[string]float64{"a": 1, "b": 0.5}[v]
				fmt.Fprintf(&events, `{"at":"2026-11-29T12:00:00Z","name":"api_request","attrs":{"session.id":%q,"event.sequence":1,"model":"m","output_tokens":2,"cost_usd":%v}}`+"\n", id, cost)
				fmt.Fprintf(&metrics, `{"at":"2026-11-29T12:00:00Z","name":"claude_code.token.usage","value":2,"attrs":{"session.id":%q,"model":"m","type":"output"}}`+"\n", id)
				fmt.Fprintf(&metrics, `{"at":"2026-11-29T12:00:00Z","name":"claude_code.cost.usage","value":%v,"attrs":{"session.id":%q,"model":"m"}}`+"\n", cost, id)
				fmt.Fprintf(&lines, `{"format":1,"run":%q,"version":%q,"task":"t","session_id":%q,"model":"m","effort":"low","claude_version":"1","ended":"ok","passed":true,"models":{"m":{"output_tokens":2}}}`+"\n", id, v, id)
			}
		}
		path := filepath.Join(dir, name+".jsonl")
		write(t, path, lines.String())
		return path
	}
	runs, calibration = file("runs", "a", "b"), file("cal", "a")
	write(t, filepath.Join(store, "events-2026-11-29.jsonl"), events.String())
	write(t, filepath.Join(store, "metrics-2026-11-29.jsonl"), metrics.String())
	t.Setenv(telemetry.EnvDir, store)
	return store, runs, calibration
}

// S8, S11: the command shows the numbers behind its verdict, only reading,
// with telemetry stopped and nothing on PATH.
func TestTelemetryCompareVerdictCommand(t *testing.T) {
	store, runs, calibration := compareFiles(t)
	snapshot := func() string {
		files, _ := filepath.Glob(filepath.Join(store, "*"))
		out := strings.Join(files, "\n")
		for _, f := range files {
			out += readFile(t, f)
		}
		return out
	}
	before := snapshot()
	t.Setenv("PATH", "")
	args := []string{"telemetry", "compare", "--runs", runs, "--calibration", calibration, "--a", "a", "--b", "b"}
	out, _, err := run(t, args...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"verdict: improvement", "1.0000", "0.5000", "5/5", "noise band: 0.0%", "change: -50.0%", "allowed failures: 0"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	out, _, err = run(t, append(args, "--json")...)
	var got telemetry.Comparison
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.Verdict != telemetry.Improvement {
		t.Fatalf("%v\n%s", err, out)
	}
	if snapshot() != before {
		t.Error("the store changed")
	}
	// S5 through the command: a bad line gives an error and no verdict.
	f, err := os.OpenFile(runs, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{\n")
	f.Close()
	out, _, err = run(t, args...)
	if err == nil || !strings.Contains(err.Error(), "line 11") || strings.Contains(out, "verdict") {
		t.Fatalf("bad line: %v\n%s", err, out)
	}
	for _, bad := range [][]string{args[:4], {"telemetry", "compare", "--runs", calibration, "--calibration", calibration, "--a", "a", "--b", "a"}} {
		if _, _, err := run(t, bad...); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
