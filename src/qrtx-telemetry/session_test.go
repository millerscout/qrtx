package telemetry

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var sessionBase = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func event(seq int, name, session string, attrs map[string]any) Record {
	a := map[string]any{"session.id": session, "event.sequence": seq}
	for k, v := range attrs {
		a[k] = v
	}
	return Record{At: sessionBase.Add(time.Duration(seq) * time.Second), Name: name, Attrs: a}
}

func request(seq int, session, model, source, agent string, in, out, read, write int, cost float64) Record {
	return event(seq, "api_request", session, map[string]any{"model": model, "query_source": source, "agent.name": agent,
		"input_tokens": in, "output_tokens": out, "cache_read_tokens": read, "cache_creation_tokens": write, "cost_usd": cost})
}

func storeEvents(t *testing.T, events ...Record) string {
	t.Helper()
	dir := enabledDir(t)
	if err := Append(dir, sourceEvents, sessionBase, events); err != nil {
		t.Fatal(err)
	}
	if err := Append(dir, sourceMetrics, sessionBase, metricsOf(events)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// S1: each group once, with a repeated export counted once.
func TestTelemetrySessionGroups(t *testing.T) {
	main1 := request(1, "s", "big", "main", "", 1, 2, 3, 4, 0.5)
	tool := event(4, "tool_result", "s", map[string]any{"tool_name": "Bash", "success": "true", "tool_result_size_bytes": "34"})
	dir := storeEvents(t, main1,
		request(2, "s", "big", "main", "", 10, 20, 30, 40, 0.25),
		request(3, "s", "small", "subagent", "Explore", 5, 6, 7, 8, 0.125),
		tool,
		event(5, "tool_result", "s", map[string]any{"tool_name": "Bash", "success": false, "tool_result_size_bytes": 6}),
		event(6, "api_error", "s", nil),
		request(7, "other", "big", "main", "", 100, 100, 100, 100, 9),
		main1, tool)
	r, err := BuildSession(dir, "s")
	if err != nil {
		t.Fatal(err)
	}
	want := Usage{Requests: 3, InputTokens: 16, OutputTokens: 28, CacheReadTokens: 40, CacheWriteTokens: 52, CostUSD: 0.875}
	if r.Usage == nil || *r.Usage != want {
		t.Fatalf("usage %+v", r.Usage)
	}
	if len(r.Models) != 2 || r.Models[0].Requests != 2 || r.Models[0].OutputTokens != 22 || r.Models[1].Agent != "Explore" || r.Models[1].QuerySource != "subagent" {
		t.Fatalf("models %+v", r.Models)
	}
	if len(r.Tools) != 1 || r.Tools[0] != (ToolUse{Tool: "Bash", Calls: 2, Failures: 1, ResultBytes: 40}) || r.APIErrors != 1 {
		t.Fatalf("tools %+v errors %d", r.Tools, r.APIErrors)
	}
}

// S2: no request is missing, not zero.
func TestTelemetrySessionMissing(t *testing.T) {
	dir := storeEvents(t, event(1, "tool_result", "s", map[string]any{"tool_name": "Read"}))
	for _, id := range []string{"s", "absent", ""} {
		r, err := BuildSession(dir, id)
		if err != nil || r.Usage != nil {
			t.Fatalf("%q: %v %+v", id, err, r.Usage)
		}
		raw, _ := json.Marshal(r)
		if !strings.Contains(string(raw), `"usage":null`) || !strings.Contains(string(raw), `"models":[]`) || !strings.Contains(string(raw), `"model_totals":[]`) {
			t.Fatalf("%q: %s", id, raw)
		}
	}
}

// metricsOf returns the metric points a session sends for its requests, once
// per request however often the event was exported.
func metricsOf(events []Record) []Record {
	var out []Record
	seen := map[string]bool{}
	for _, e := range events {
		if e.Name != "api_request" {
			continue
		}
		session, _ := e.Attrs["session.id"].(string)
		if key := eventKey(session, e); !seen[key] {
			seen[key] = true
		} else {
			continue
		}
		point := func(name, kind, attr string) {
			v := number64(toFloat(e.Attrs[attr]))
			out = append(out, Record{At: e.At, Name: name, Value: &v, Attrs: map[string]any{"session.id": session, "model": e.Attrs["model"], "type": kind}})
		}
		point(tokenMetric, "input", "input_tokens")
		point(tokenMetric, "output", "output_tokens")
		point(tokenMetric, "cacheRead", "cache_read_tokens")
		point(tokenMetric, "cacheCreation", "cache_creation_tokens")
		point(costMetric, "", "cost_usd")
	}
	return out
}

func toFloat(v any) any {
	if n, ok := v.(int); ok {
		return float64(n)
	}
	return v
}
