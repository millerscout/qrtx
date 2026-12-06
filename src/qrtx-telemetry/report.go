package telemetry

import (
	"fmt"
	"sort"
	"time"
)

// Command is one recorded qrtx command.
type Command struct {
	At       time.Time
	Command  string
	Change   string
	Project  string
	Session  string
	Version  string
	OK       bool
	Duration time.Duration
}

// RecordCommand stores c. It does nothing unless telemetry is enabled.
func RecordCommand(dir string, c Command) error {
	if !Enabled(dir) {
		return nil
	}
	attrs := map[string]any{
		"project": c.Project, "session.id": c.Session, "version": c.Version,
		"success": c.OK, "duration_ms": c.Duration.Milliseconds(),
	}
	if c.Change != "" {
		attrs["change"] = c.Change
	}
	return Append(dir, sourceQrtx, c.At, []Record{{At: c.At.UTC(), Name: c.Command, Attrs: attrs}})
}

// Usage sums api_request events.
type Usage struct {
	Requests         int     `json:"requests"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	CostUSD          float64 `json:"cost_usd"`
}

func (u *Usage) add(a map[string]any) {
	num := func(k string) float64 { return number64(a[k]) }
	u.Requests++
	u.InputTokens += int64(num("input_tokens"))
	u.OutputTokens += int64(num("output_tokens"))
	u.CacheReadTokens += int64(num("cache_read_tokens"))
	u.CacheWriteTokens += int64(num("cache_creation_tokens"))
	u.CostUSD += num("cost_usd")
}

// number64 reads an attribute stored as a number or as text.
func number64(v any) float64 {
	switch v := v.(type) {
	case float64:
		return v
	case string:
		var f float64
		_, _ = fmt.Sscan(v, &f)
		return f
	}
	return 0
}

// ChangeReport is one change of one project.
type ChangeReport struct {
	Project  string `json:"project"`
	Change   string `json:"change"`
	Commands int    `json:"commands"`
	Failures int    `json:"failures"`
	Sessions int    `json:"sessions"`
	// SessionsWithoutUsage counts sessions that sent no usage at all.
	SessionsWithoutUsage int `json:"sessions_without_usage"`
	CommandsNoSession    int `json:"commands_without_session"`
	// Usage is nil when it is missing, which differs from zero.
	Usage *Usage `json:"usage"`
}

// Report joins qrtx commands with Claude Code usage.
type Report struct {
	Changes      []ChangeReport `json:"changes"`
	Unattributed *Usage         `json:"unattributed"`
	BrokenLines  int            `json:"broken_lines"`
}

type changeID struct{ project, change string }

// BuildReport attributes each api_request to the change of the latest earlier
// command, naming a change, in the same session. only limits the report to one
// change slug, and its unattributed usage to that change's sessions.
func BuildReport(dir, only string) (Report, error) {
	out := Report{Changes: []ChangeReport{}}
	commands, b1, err := Read(dir, sourceQrtx)
	if err != nil {
		return out, err
	}
	events, b2, err := Read(dir, sourceEvents)
	if err != nil {
		return out, err
	}
	_, b3, err := Read(dir, sourceMetrics)
	if err != nil {
		return out, err
	}
	out.BrokenLines = b1 + b2 + b3
	sort.SliceStable(commands, func(i, j int) bool { return commands[i].At.Before(commands[j].At) })

	text := func(r Record, k string) string { s, _ := r.Attrs[k].(string); return s }
	changes := map[changeID]*ChangeReport{}
	sessions := map[changeID]map[string]bool{}
	type mark struct {
		at time.Time
		id changeID
	}
	marks := map[string][]mark{}
	for _, c := range commands {
		id := changeID{text(c, "project"), text(c, "change")}
		if id.change == "" {
			continue
		}
		cr := changes[id]
		if cr == nil {
			cr = &ChangeReport{Project: id.project, Change: id.change}
			changes[id], sessions[id] = cr, map[string]bool{}
		}
		cr.Commands++
		if ok, _ := c.Attrs["success"].(bool); !ok {
			cr.Failures++
		}
		if s := text(c, "session.id"); s != "" {
			sessions[id][s] = true
			marks[s] = append(marks[s], mark{c.At, id})
		} else {
			cr.CommandsNoSession++
		}
	}
	wanted := map[string]bool{}
	for id, set := range sessions {
		if only == "" || id.change == only {
			for s := range set {
				wanted[s] = true
			}
		}
	}
	seen := map[string]bool{}
	hasUsage := map[string]bool{}
	for _, e := range events {
		if e.Name != "api_request" {
			continue
		}
		session := text(e, "session.id")
		key := eventKey(session, e)
		if seen[key] {
			continue
		}
		seen[key] = true
		hasUsage[session] = true
		var current *changeID
		for i := range marks[session] {
			if !marks[session][i].at.After(e.At) {
				current = &marks[session][i].id
			}
		}
		if current != nil {
			cr := changes[*current]
			if cr.Usage == nil {
				cr.Usage = &Usage{}
			}
			cr.Usage.add(e.Attrs)
		} else if only == "" || wanted[session] {
			if out.Unattributed == nil {
				out.Unattributed = &Usage{}
			}
			out.Unattributed.add(e.Attrs)
		}
	}
	for id, cr := range changes {
		if only != "" && id.change != only {
			continue
		}
		cr.Sessions = len(sessions[id])
		for s := range sessions[id] {
			if !hasUsage[s] {
				cr.SessionsWithoutUsage++
			}
		}
		out.Changes = append(out.Changes, *cr)
	}
	sort.Slice(out.Changes, func(i, j int) bool {
		a, b := out.Changes[i], out.Changes[j]
		return a.Change < b.Change || a.Change == b.Change && a.Project < b.Project
	})
	return out, nil
}
