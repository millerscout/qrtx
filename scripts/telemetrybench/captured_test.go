package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// Output captured from Claude Code, cut to the lines parseStream reads, with
// the records its session left in the store. Session ids and the utilization
// are replaced.
func TestSmokeCaptured(t *testing.T) {
	captured := filepath.Join(testroot.Dir(t), "src", "qrtx-telemetry", "testdata", "smoke")
	for _, c := range []struct {
		name, tool string
		models     int
	}{{"subagent", "Agent", 1}, {"advisor", "advisor", 2}} {
		f, err := os.Open(filepath.Join(captured, c.name+".stream.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		res := parseStream(f)
		f.Close()
		if res.ended != "ok" || res.session == "" || len(res.models) != c.models || res.calls[c.tool] != 1 ||
			res.utilization == nil || *res.utilization != 0.25 || res.costUSD <= 0 {
			t.Fatalf("%s: %+v", c.name, res)
		}
		store := t.TempDir()
		for _, source := range []string{"events", "metrics"} {
			raw, err := os.ReadFile(filepath.Join(captured, c.name+"."+source+".jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(store, source+"-2026-11-30.jsonl"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := telemetry.CheckRuns(store, []telemetry.Run{{SessionID: res.session, Ended: res.ended, Models: res.models}})
		if err != nil || !got[0].Usable || got[0].CostUSD-res.costUSD > 1e-9 || res.costUSD-got[0].CostUSD > 1e-9 {
			t.Fatalf("%s: %v %+v (reported %v)", c.name, err, got, res.costUSD)
		}
		report, err := telemetry.BuildSession(store, res.session)
		if err != nil || len(report.ModelTotals) != c.models {
			t.Fatalf("%s: %v %+v", c.name, err, report)
		}
		// The advisor sends no request event, but its cost is in the events.
		if len(report.Models) == 0 || report.Usage.CostUSD-res.costUSD > 1e-9 || res.costUSD-report.Usage.CostUSD > 1e-9 {
			t.Fatalf("%s: events %+v", c.name, report.Usage)
		}
		for _, m := range report.Models {
			if c.name == "advisor" && m.Model != "claude-sonnet-5-5" {
				t.Fatalf("unexpected event model %s", m.Model)
			}
		}
	}
}
