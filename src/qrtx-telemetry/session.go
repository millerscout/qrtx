package telemetry

import (
	"fmt"
	"sort"
)

const (
	tokenMetric = "claude_code.token.usage"
	costMetric  = "claude_code.cost.usage"
)

// SessionModel is the usage of one model in a session, per query source and
// agent name, so subagent and advisor requests stay visible.
type SessionModel struct {
	Model       string `json:"model"`
	QuerySource string `json:"query_source"`
	Agent       string `json:"agent"`
	Usage
}

// ModelTotal is what the stored metrics hold about one model of a session.
// It includes models that send no request event, such as an advisor, whose
// event cost is counted under the model that consulted it.
type ModelTotal struct {
	Model string `json:"model"`
	Tokens
	CostUSD float64 `json:"cost_usd"`
}

// ToolUse sums the tool_result events of one tool.
type ToolUse struct {
	Tool        string `json:"tool"`
	Calls       int    `json:"calls"`
	Failures    int    `json:"failures"`
	ResultBytes int64  `json:"result_bytes"`
}

// SessionReport is what the store holds about one Claude Code session.
type SessionReport struct {
	Session string `json:"session"`
	// Usage is nil when no request was stored, which differs from zero.
	Usage  *Usage         `json:"usage"`
	Models []SessionModel `json:"models"`
	// ModelTotals comes from the metrics; empty when none was stored.
	ModelTotals []ModelTotal `json:"model_totals"`
	Tools       []ToolUse    `json:"tools"`
	APIErrors   int          `json:"api_errors"`
	BrokenLines int          `json:"broken_lines"`
}

// eventKey identifies an event, because a retried export repeats events.
func eventKey(session string, e Record) string {
	return fmt.Sprintf("%s/%s/%v/%d", session, e.Name, e.Attrs["event.sequence"], e.At.UnixNano())
}

// BuildSession sums the stored events of one session.
func BuildSession(dir, session string) (SessionReport, error) {
	events, broken, err := Read(dir, sourceEvents)
	if err != nil {
		return SessionReport{}, err
	}
	metrics, brokenMetrics, err := Read(dir, sourceMetrics)
	if err != nil {
		return SessionReport{}, err
	}
	out := sessionReport(events, session)
	out.ModelTotals = modelTotals(metrics, session)
	out.BrokenLines = broken + brokenMetrics
	return out, nil
}

func sessionReport(events []Record, session string) SessionReport {
	out := SessionReport{Session: session, Models: []SessionModel{}, ModelTotals: []ModelTotal{}, Tools: []ToolUse{}}
	type group struct{ model, source, agent string }
	models := map[group]*Usage{}
	tools := map[string]*ToolUse{}
	seen := map[string]bool{}
	for _, e := range events {
		if s, _ := e.Attrs["session.id"].(string); s != session || session == "" {
			continue
		}
		key := eventKey(session, e)
		if seen[key] {
			continue
		}
		seen[key] = true
		text := func(k string) string { s, _ := e.Attrs[k].(string); return s }
		switch e.Name {
		case "api_request":
			g := group{text("model"), text("query_source"), text("agent.name")}
			if models[g] == nil {
				models[g] = &Usage{}
			}
			models[g].add(e.Attrs)
			if out.Usage == nil {
				out.Usage = &Usage{}
			}
			out.Usage.add(e.Attrs)
		case "api_error":
			out.APIErrors++
		case "tool_result":
			name := text("tool_name")
			t := tools[name]
			if t == nil {
				t = &ToolUse{Tool: name}
				tools[name] = t
			}
			t.Calls++
			// Claude Code sends these as strings; accept either form.
			if fmt.Sprint(e.Attrs["success"]) == "false" {
				t.Failures++
			}
			t.ResultBytes += int64(number64(e.Attrs["tool_result_size_bytes"]))
		}
	}
	for g, u := range models {
		out.Models = append(out.Models, SessionModel{g.model, g.source, g.agent, *u})
	}
	sort.Slice(out.Models, func(i, j int) bool {
		a, b := out.Models[i], out.Models[j]
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		if a.QuerySource != b.QuerySource {
			return a.QuerySource < b.QuerySource
		}
		return a.Agent < b.Agent
	})
	for _, t := range tools {
		out.Tools = append(out.Tools, *t)
	}
	sort.Slice(out.Tools, func(i, j int) bool { return out.Tools[i].Tool < out.Tools[j].Tool })
	return out
}

// modelTotals sums the token and cost metrics of one session per model.
//
// Points are added as stored. Claude Code sends the change since its last
// export, and two series can look identical once unlisted attributes are
// dropped, so removing repeats would lose usage. A repeated export therefore
// counts twice, and the run then fails to match what was reported.
func modelTotals(metrics []Record, session string) []ModelTotal {
	totals := map[string]*ModelTotal{}
	for _, m := range metrics {
		id, _ := m.Attrs["session.id"].(string)
		if id != session || session == "" || m.Value == nil || m.Name != tokenMetric && m.Name != costMetric {
			continue
		}
		model, _ := m.Attrs["model"].(string)
		t := totals[model]
		if t == nil {
			t = &ModelTotal{Model: model}
			totals[model] = t
		}
		if m.Name == costMetric {
			t.CostUSD += *m.Value
			continue
		}
		n := int64(*m.Value)
		switch kind, _ := m.Attrs["type"].(string); kind {
		case "input":
			t.Input += n
		case "output":
			t.Output += n
		case "cacheRead":
			t.CacheRead += n
		case "cacheCreation":
			t.CacheWrite += n
		}
	}
	out := []ModelTotal{}
	for _, t := range totals {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Model < out[j].Model })
	return out
}
