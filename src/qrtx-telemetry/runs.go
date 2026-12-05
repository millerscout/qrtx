package telemetry

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// RunsFormat is the runs file format this version reads.
const RunsFormat = 1

// RunEnded is the Ended value of a run that finished normally.
const RunEnded = "ok"

// Tokens are the totals Claude Code reported for one model in one run.
type Tokens struct {
	Input      int64 `json:"input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheRead  int64 `json:"cache_read_tokens"`
	CacheWrite int64 `json:"cache_write_tokens"`
}

// Run is one line of a runs file, written by a harness.
type Run struct {
	Format        int    `json:"format"`
	Run           string `json:"run"`
	Version       string `json:"version"`
	Task          string `json:"task"`
	SessionID     string `json:"session_id"`
	Model         string `json:"model"`
	Effort        string `json:"effort"`
	ClaudeVersion string `json:"claude_version"`
	// Ended is "ok", or how the run was cut short, such as "timeout".
	Ended  string `json:"ended"`
	Passed bool   `json:"passed"`
	// Models is nil when the run reported no result.
	Models map[string]*Tokens `json:"models"`
	// Utilization is the share of the five-hour window the run reported, when
	// it reported one. It is shown and never judged: the window counts all of
	// the user's use.
	Utilization *float64 `json:"utilization,omitempty"`
}

// CheckedRun is a run matched against the store.
type CheckedRun struct {
	Run
	Usable bool `json:"usable"`
	// Reason says why the run is not usable.
	Reason string `json:"reason,omitempty"`
	// CostUSD is the stored cost of the session; set only when usable.
	CostUSD float64 `json:"cost_usd"`
}

// ReadRuns reads a runs file. A line that cannot be read is an error, so no
// run is silently left out.
func ReadRuns(path string) ([]Run, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Run
	r := bufio.NewReader(f)
	for n := 1; ; n++ {
		line, err := r.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		if len(bytes.TrimSpace(line)) > 0 {
			run, perr := parseRun(line)
			if perr != nil {
				return nil, fmt.Errorf("%s: line %d: %w", path, n, perr)
			}
			out = append(out, run)
		}
		if err == io.EOF {
			return out, nil
		}
	}
}

func parseRun(line []byte) (Run, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(line, &keys); err != nil {
		return Run{}, fmt.Errorf("not a JSON object: %w", err)
	}
	has := func(k string) bool {
		v := strings.TrimSpace(string(keys[k]))
		return v != "" && v != "null" && v != `""`
	}
	// The format comes first: a newer one may have other fields.
	var format int
	if !has("format") || json.Unmarshal(keys["format"], &format) != nil || format < 1 {
		return Run{}, fmt.Errorf("missing or invalid format")
	}
	if format > RunsFormat {
		return Run{}, fmt.Errorf("format %d is newer than %d", format, RunsFormat)
	}
	var missing []string
	for _, k := range []string{"run", "version", "task", "session_id", "model", "effort", "claude_version", "ended", "passed"} {
		if !has(k) {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return Run{}, fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}
	var run Run
	if err := json.Unmarshal(line, &run); err != nil {
		return Run{}, err
	}
	return run, nil
}

// CheckRuns matches each run with its stored session. Pass every run of a
// comparison at once, so a session id used twice is seen.
func CheckRuns(dir string, runs []Run) ([]CheckedRun, error) {
	metrics, _, err := Read(dir, sourceMetrics)
	if err != nil {
		return nil, err
	}
	bySession := map[string][]Record{}
	for _, e := range metrics {
		s, _ := e.Attrs["session.id"].(string)
		bySession[s] = append(bySession[s], e)
	}
	uses := map[string]int{}
	for _, r := range runs {
		uses[r.SessionID]++
	}
	out := make([]CheckedRun, 0, len(runs))
	for _, r := range runs {
		c := CheckedRun{Run: r}
		totals := modelTotals(bySession[r.SessionID], r.SessionID)
		var cost float64
		for _, t := range totals {
			cost += t.CostUSD
		}
		switch {
		case uses[r.SessionID] > 1:
			c.Reason = "session id is used by more than one run"
		case r.Ended != RunEnded:
			c.Reason = "run ended: " + r.Ended
		case len(r.Models) == 0:
			c.Reason = "no per-model totals"
		case len(totals) == 0:
			c.Reason = "no stored metrics for the session"
		default:
			c.Reason = mismatch(r.Models, totals)
			if c.Reason == "" && !(cost > 0) {
				c.Reason = "stored cost is zero"
			}
		}
		if c.Reason == "" {
			c.Usable, c.CostUSD = true, cost
		}
		out = append(out, c)
	}
	return out, nil
}

// mismatch names the first difference between the reported and the stored
// tokens of each model, or is empty when they are equal.
func mismatch(reported map[string]*Tokens, stored []ModelTotal) string {
	sums := map[string]Tokens{}
	for _, m := range stored {
		sums[m.Model] = m.Tokens
	}
	names := make([]string, 0, len(reported)+len(sums))
	for name := range reported {
		names = append(names, name)
	}
	for name := range sums {
		if _, ok := reported[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		want := reported[name]
		got, ok := sums[name]
		switch {
		case want == nil:
			return fmt.Sprintf("model %q is stored but not reported", name)
		case !ok:
			return fmt.Sprintf("model %q is reported but not stored", name)
		case *want != got:
			return fmt.Sprintf("model %q: stored input/output/cache read/cache write %d/%d/%d/%d, reported %d/%d/%d/%d",
				name, got.Input, got.Output, got.CacheRead, got.CacheWrite, want.Input, want.Output, want.CacheRead, want.CacheWrite)
		}
	}
	return ""
}
