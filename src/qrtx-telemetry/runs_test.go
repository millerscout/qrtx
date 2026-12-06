package telemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

const goodLine = `{"format":1,"run":"a-1","version":"a","task":"t","session_id":"s1","model":"m","effort":"low","claude_version":"1","ended":"ok","passed":false,"models":{"big":{"input_tokens":11,"output_tokens":22,"cache_read_tokens":33,"cache_write_tokens":44}}}`

func runsFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// S4: every way a run can disagree with the store is named.
func TestTelemetryCompareRunsReconcile(t *testing.T) {
	dir := storeEvents(t,
		request(1, "s1", "big", "main", "", 1, 2, 3, 4, 0.5),
		request(2, "s1", "big", "subagent", "x", 10, 20, 30, 40, 0.25),
		request(3, "free", "big", "main", "", 11, 22, 33, 44, 0),
		request(4, "two", "big", "main", "", 11, 22, 33, 44, 1),
		request(5, "two", "small", "main", "", 1, 1, 1, 1, 1))
	base, err := ReadRuns(runsFile(t, goodLine, ""))
	if err != nil || len(base) != 1 || base[0].Passed {
		t.Fatalf("%v %+v", err, base)
	}
	with := func(change func(*Run)) Run {
		r := base[0]
		tokens := *r.Models["big"]
		r.Models = map[string]*Tokens{"big": &tokens}
		change(&r)
		return r
	}
	check := func(runs ...Run) []CheckedRun {
		out, err := CheckRuns(dir, runs)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := check(base[0])[0]; !got.Usable || got.Reason != "" || got.CostUSD != 0.75 {
		t.Fatalf("matching run: %+v", got)
	}
	cases := []struct {
		name, reason string
		change       func(*Run)
	}{
		{"timeout", "ended: timeout", func(r *Run) { r.Ended, r.Models = "timeout", nil }},
		{"error", "ended: error", func(r *Run) { r.Ended = "error" }},
		{"null totals", "no per-model totals", func(r *Run) { r.Models = nil }},
		{"one request lost", "stored input/output", func(r *Run) { r.Models["big"].Output++ }},
		{"model not reported", `"small" is stored but not reported`, func(r *Run) { r.SessionID = "two" }},
		{"model not stored", `"other" is reported but not stored`, func(r *Run) { r.Models["other"] = &Tokens{} }},
		{"no metrics", "no stored metrics", func(r *Run) { r.SessionID = "absent" }},
		{"zero cost", "stored cost is zero", func(r *Run) { r.SessionID = "free" }},
	}
	for _, c := range cases {
		got := check(with(c.change))[0]
		if got.Usable || !strings.Contains(got.Reason, c.reason) || got.CostUSD != 0 {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	for _, got := range check(base[0], with(func(r *Run) { r.Run = "a-2" })) {
		if got.Usable || !strings.Contains(got.Reason, "more than one run") {
			t.Errorf("shared session: %+v", got)
		}
	}
}

// S5: a line that cannot be trusted stops the whole file, naming the line.
func TestTelemetryCompareRunsRefused(t *testing.T) {
	bad := map[string]string{
		"broken":        `{"format":1,`,
		"not an object": `[1]`,
		"no format":     strings.Replace(goodLine, `"format":1,`, "", 1),
		"newer format":  `{"format":2}`,
		"wrong type":    strings.Replace(goodLine, `"passed":false`, `"passed":"no"`, 1),
	}
	for _, k := range []string{`"run":"a-1",`, `"version":"a",`, `"task":"t",`, `"session_id":"s1",`, `"model":"m",`, `"effort":"low",`, `"claude_version":"1",`, `"ended":"ok",`, `"passed":false,`} {
		bad["without "+k] = strings.Replace(goodLine, k, "", 1)
	}
	for name, line := range bad {
		runs, err := ReadRuns(runsFile(t, goodLine, line))
		if err == nil || !strings.Contains(err.Error(), "line 2") || runs != nil {
			t.Errorf("%s: %v %+v", name, err, runs)
		}
	}
	// Null totals are a run without a result, not a broken line.
	null := goodLine[:strings.Index(goodLine, `"models"`)] + `"models":null}`
	if runs, err := ReadRuns(runsFile(t, null)); err != nil || len(runs) != 1 || runs[0].Models != nil {
		t.Fatalf("null totals: %v %+v", err, runs)
	}
}

// The example in the documentation is a line compare accepts.
func TestTelemetryCompareRunsDocumented(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join(testroot.Dir(t), "docs", "telemetry.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(doc), "```json\n{\"format\"")
	if !ok {
		t.Fatal("no example line in docs/telemetry.md")
	}
	line, _, _ := strings.Cut(rest, "\n")
	runs, err := ReadRuns(runsFile(t, `{"format"`+line))
	if err != nil || len(runs) != 1 || len(runs[0].Models) != 1 {
		t.Fatalf("%v %+v", err, runs)
	}
}

// An advisor's usage is only in the metrics, and identical points are two
// series, not a repeat.
func TestTelemetryCompareRunsFromMetrics(t *testing.T) {
	// The event counts the advisor's cost under the model that consulted it.
	dir := storeEvents(t, request(1, "s", "main", "sdk", "", 4, 30, 6, 3, 0.75))
	var extra []Record
	point := func(name, kind string, v float64) {
		extra = append(extra, Record{At: sessionBase, Name: name, Value: &v, Attrs: map[string]any{"session.id": "s", "model": "advisor", "type": kind}})
	}
	point(tokenMetric, "input", 100)
	point(tokenMetric, "input", 100)
	point(costMetric, "", 0.5)
	main := -0.5 // the main model's own cost is 0.25 of the event's 0.75
	extra = append(extra, Record{At: sessionBase, Name: costMetric, Value: &main, Attrs: map[string]any{"session.id": "s", "model": "main"}})
	if err := Append(dir, sourceMetrics, sessionBase, extra); err != nil {
		t.Fatal(err)
	}
	run := Run{SessionID: "s", Ended: RunEnded, Models: map[string]*Tokens{"main": {4, 30, 6, 3}, "advisor": {Input: 200}}}
	got, err := CheckRuns(dir, []Run{run})
	if err != nil || !got[0].Usable || got[0].CostUSD != 0.75 {
		t.Fatalf("%v %+v", err, got)
	}
	report, err := BuildSession(dir, "s")
	if err != nil || len(report.Models) != 1 || len(report.ModelTotals) != 2 || report.ModelTotals[0].Input != 200 {
		t.Fatalf("%v %+v", err, report)
	}
}
