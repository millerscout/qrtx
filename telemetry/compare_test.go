package telemetry

import (
	"fmt"
	"strings"
	"testing"
)

// bed holds a store and builds runs whose usage is in it.
type bed struct {
	t      *testing.T
	events []Record
}

// runs returns one usable run per cost; passed says how many of them pass.
func (b *bed) runs(version, model string, passed int, costs ...float64) []Run {
	var out []Run
	for i, c := range costs {
		seq := len(b.events) + 1
		session := fmt.Sprintf("s%d", seq)
		b.events = append(b.events, request(seq, session, model, "sdk", "", 1, 1, 1, 1, c))
		out = append(out, Run{Format: 1, Run: fmt.Sprintf("%s-%d", version, seq), Version: version, Task: "t", SessionID: session,
			Model: model, Effort: "low", ClaudeVersion: "1", Ended: RunEnded, Passed: i < passed,
			Models: map[string]*Tokens{model: {1, 1, 1, 1}}})
	}
	return out
}

func (b *bed) compare(cal, a, other []Run) Comparison {
	b.t.Helper()
	dir := storeEvents(b.t, b.events...)
	c, err := Compare(dir, cal, append(append([]Run{}, a...), other...), "a", "b")
	if err != nil {
		b.t.Fatal(err)
	}
	return c
}

func five(c float64) []float64 { return []float64{c, c, c, c, c} }

// S6: the band, and calibration that cannot be used.
func TestTelemetryCompareVerdictBand(t *testing.T) {
	b := &bed{t: t}
	cal := b.runs("a", "m", 5, 1.0, 1.1, 1.0, 1.2, 1.0)
	a, other := b.runs("a", "m", 5, five(1)...), b.runs("b", "m", 5, five(1)...)
	got := b.compare(cal, a, other)
	if got.Band == nil || fmt.Sprintf("%.2f", *got.Band) != "0.20" || got.Verdict != NoDifference {
		t.Fatalf("%+v", got)
	}
	unusable := append([]Run{}, cal...)
	unusable[0].Ended = "timeout"
	for name, c := range map[string]struct {
		cal   []Run
		cause string
	}{
		"four":       {cal[:4], "calibration has 4"},
		"not usable": {unusable, "not usable"},
		"two failed": {b.runs("a", "m", 3, five(1)...), "2 of 5 calibration runs failed"},
		"version":    {b.runs("c", "m", 5, five(1)...), "calibration must be version a"},
		"none":       {nil, "calibration has 0"},
	} {
		got := b.compare(c.cal, a, other)
		if got.Verdict != Inconclusive || !strings.Contains(strings.Join(got.Causes, "\n"), c.cause) {
			t.Errorf("%s: %+v", name, got.Causes)
		}
	}
}

// S7, S8, S9: the verdict rule at and around the band.
func TestTelemetryCompareVerdictRule(t *testing.T) {
	for _, c := range []struct {
		name             string
		calPassed        int
		cost             float64
		passedA, passedB int
		want             string
	}{
		{"cheaper inside", 5, 0.80, 5, 5, NoDifference},
		{"equal", 5, 1.00, 5, 5, NoDifference},
		{"dearer at the band", 5, 1.20, 5, 5, NoDifference},
		{"cheaper beyond", 5, 0.79, 5, 5, Improvement},
		{"dearer beyond", 5, 1.21, 5, 5, Regression},
		{"cheaper, fewer passes", 5, 0.5, 5, 4, Regression},
		{"cheaper, shortfall allowed", 4, 0.5, 5, 4, NoDifference},
		{"cheaper, beyond the allowance", 4, 0.5, 5, 3, Regression},
		{"cheaper, more passes", 5, 0.5, 4, 5, Improvement},
		{"same cost, more passes", 5, 1.0, 4, 5, NoDifference},
	} {
		b := &bed{t: t}
		got := b.compare(b.runs("a", "m", c.calPassed, 1.0, 1.1, 1.0, 1.2, 1.0),
			b.runs("a", "m", c.passedA, five(1)...), b.runs("b", "m", c.passedB, five(c.cost)...))
		if got.Verdict != c.want || got.A.MedianCostUSD == nil || got.B.MedianCostUSD == nil || got.Band == nil || got.AllowedFailures == nil ||
			got.A.Passed != c.passedA || got.B.Passed != c.passedB {
			t.Errorf("%s: %s %v %+v", c.name, got.Verdict, got.Causes, got)
		}
	}
}

// S10: anything that makes the groups unlike is inconclusive.
func TestTelemetryCompareVerdictInconclusive(t *testing.T) {
	type groups struct{ cal, a, b []Run }
	for name, c := range map[string]struct {
		change func(*groups)
		cause  string
	}{
		"unusable b":      {func(g *groups) { g.b[0].Models = nil }, "not usable"},
		"counts":          {func(g *groups) { g.b = g.b[:4] }, "run counts differ"},
		"too few":         {func(g *groups) { g.a, g.b = g.a[:4], g.b[:4] }, "needs 5"},
		"task":            {func(g *groups) { g.b[1].Task = "u" }, "differ in task"},
		"claude version":  {func(g *groups) { g.a[1].ClaudeVersion = "2" }, "differ in Claude Code version"},
		"model within b":  {func(g *groups) { g.b[1].Model = "x" }, "version b"},
		"effort within a": {func(g *groups) { g.a[1].Effort = "high" }, "version a"},
		"calibration unlike": {func(g *groups) {
			for i := range g.cal {
				g.cal[i].Effort = "high"
			}
		}, "version a (with its calibration)"},
		"shared session": {func(g *groups) { g.b[0].SessionID = g.cal[0].SessionID }, "more than one run"},
	} {
		b := &bed{t: t}
		g := groups{b.runs("a", "m", 5, five(1)...), b.runs("a", "m", 5, five(1)...), b.runs("b", "m", 5, five(0.5)...)}
		c.change(&g)
		got := b.compare(g.cal, g.a, g.b)
		if got.Verdict != Inconclusive || got.AllowedFailures != nil || !strings.Contains(strings.Join(got.Causes, "\n"), c.cause) {
			t.Errorf("%s: %s %v", name, got.Verdict, got.Causes)
		}
	}
	// Only B using another model still gets a verdict, with both shown.
	b := &bed{t: t}
	got := b.compare(b.runs("a", "m", 5, five(1)...), b.runs("a", "m", 5, five(1)...), b.runs("b", "small", 5, five(0.5)...))
	if got.Verdict != Improvement || got.A.Models[0] != "m at low" || got.B.Models[0] != "small at low" {
		t.Fatalf("%+v", got)
	}
	if _, err := Compare(t.TempDir(), nil, nil, "a", "a"); err == nil {
		t.Fatal("same version accepted")
	}
}
