package telemetry

import (
	"fmt"
	"slices"
	"sort"
)

// Verdicts of Compare.
const (
	Regression   = "regression"
	Improvement  = "improvement"
	NoDifference = "no difference"
	Inconclusive = "inconclusive"
)

const (
	minRuns = 5
	// bandSlack keeps a difference equal to the band inside it despite
	// floating point.
	bandSlack = 1e-9
)

// VersionSummary sums the runs of one version.
type VersionSummary struct {
	Version string `json:"version"`
	Runs    int    `json:"runs"`
	Usable  int    `json:"usable"`
	Passed  int    `json:"passed"`
	// MedianCostUSD is nil unless every run is usable.
	MedianCostUSD *float64 `json:"median_cost_usd"`
	Models        []string `json:"models"`
}

// Comparison is the result of comparing two versions on one task.
type Comparison struct {
	Verdict string `json:"verdict"`
	// Causes says why the verdict is inconclusive.
	Causes      []string       `json:"causes"`
	Calibration VersionSummary `json:"calibration"`
	A           VersionSummary `json:"a"`
	B           VersionSummary `json:"b"`
	// Band is the calibration spread, (highest - lowest) / median cost.
	Band *float64 `json:"band"`
	// Change is (median B - median A) / median A.
	Change          *float64     `json:"change"`
	AllowedFailures *int         `json:"allowed_failures"`
	NotUsable       []CheckedRun `json:"not_usable"`
}

// Compare judges version b against version a. calibration holds repeated runs
// of a, separate from the compared ones. Runs of other versions in runs are
// ignored. It only reads the store.
//
// The rule is fixed; changing it is a new change.
func Compare(dir string, calibration, runs []Run, a, b string) (Comparison, error) {
	if a == "" || b == "" || a == b {
		return Comparison{}, fmt.Errorf("compare needs two different versions")
	}
	all := slices.Clone(calibration)
	nCal := len(all)
	for _, r := range runs {
		if r.Version == a || r.Version == b {
			all = append(all, r)
		}
	}
	checked, err := CheckRuns(dir, all)
	if err != nil {
		return Comparison{}, err
	}
	cal := checked[:nCal]
	var runsA, runsB []CheckedRun
	for _, r := range checked[nCal:] {
		if r.Version == a {
			runsA = append(runsA, r)
		} else {
			runsB = append(runsB, r)
		}
	}
	out := Comparison{Causes: []string{}, NotUsable: []CheckedRun{},
		Calibration: summary(a, cal), A: summary(a, runsA), B: summary(b, runsB)}
	cause := func(format string, args ...any) { out.Causes = append(out.Causes, fmt.Sprintf(format, args...)) }
	for _, r := range checked {
		if !r.Usable {
			out.NotUsable = append(out.NotUsable, r)
			cause("run %s of version %s is not usable: %s", r.Run.Run, r.Version, r.Reason)
		}
	}

	if len(cal) < minRuns {
		cause("calibration has %d run(s), needs %d", len(cal), minRuns)
	}
	if other := distinct(cal, func(r CheckedRun) string { return r.Version }); slices.ContainsFunc(other, func(v string) bool { return v != a }) {
		cause("calibration must be version %s only, found %v", a, other)
	}
	calFailed := len(cal) - out.Calibration.Passed
	if calFailed*5 > len(cal) {
		cause("%d of %d calibration runs failed, more than 1 in 5", calFailed, len(cal))
	}
	for _, v := range []VersionSummary{out.A, out.B} {
		if v.Runs < minRuns {
			cause("version %s has %d run(s), needs %d", v.Version, v.Runs, minRuns)
		}
	}
	if out.A.Runs != out.B.Runs {
		cause("run counts differ: %d of %s, %d of %s", out.A.Runs, a, out.B.Runs, b)
	}
	for _, f := range []struct {
		name string
		of   func(CheckedRun) string
	}{{"task", func(r CheckedRun) string { return r.Task }}, {"Claude Code version", func(r CheckedRun) string { return r.ClaudeVersion }}} {
		if got := distinct(checked, f.of); len(got) > 1 {
			cause("runs differ in %s: %v", f.name, got)
		}
	}
	setup := func(r CheckedRun) string { return r.Model + " at " + r.Effort }
	for _, g := range []struct {
		name string
		runs []CheckedRun
	}{{"version " + a, append(slices.Clone(cal), runsA...)}, {"version " + b, runsB}} {
		if got := distinct(g.runs, setup); len(got) > 1 {
			cause("%s (with its calibration) uses more than one model and effort: %v", g.name, got)
		}
	}

	if c := out.Calibration.MedianCostUSD; c != nil && *c > 0 {
		low, high := cal[0].CostUSD, cal[0].CostUSD
		for _, r := range cal {
			low, high = min(low, r.CostUSD), max(high, r.CostUSD)
		}
		band := (high - low) / *c
		out.Band = &band
	}
	if x, y := out.A.MedianCostUSD, out.B.MedianCostUSD; x != nil && y != nil && *x > 0 {
		change := (*y - *x) / *x
		out.Change = &change
	}
	if len(out.Causes) > 0 || out.Band == nil || out.Change == nil {
		out.Verdict = Inconclusive
		return out, nil
	}
	allowed := calFailed * out.A.Runs / len(cal)
	out.AllowedFailures = &allowed
	switch {
	case out.A.Passed-out.B.Passed > allowed || *out.Change > *out.Band+bandSlack:
		out.Verdict = Regression
	case *out.Change < -*out.Band-bandSlack && out.B.Passed >= out.A.Passed:
		out.Verdict = Improvement
	default:
		out.Verdict = NoDifference
	}
	return out, nil
}

func summary(version string, runs []CheckedRun) VersionSummary {
	s := VersionSummary{Version: version, Runs: len(runs), Models: distinct(runs, func(r CheckedRun) string { return r.Model + " at " + r.Effort })}
	var costs []float64
	for _, r := range runs {
		if r.Passed {
			s.Passed++
		}
		if r.Usable {
			s.Usable++
			costs = append(costs, r.CostUSD)
		}
	}
	// A median over some of the runs could hide the expensive ones.
	if len(costs) == len(runs) && len(costs) > 0 {
		sort.Float64s(costs)
		m := costs[len(costs)/2]
		if len(costs)%2 == 0 {
			m = (costs[len(costs)/2-1] + m) / 2
		}
		s.MedianCostUSD = &m
	}
	return s
}

// distinct returns the different values of runs, sorted.
func distinct(runs []CheckedRun, of func(CheckedRun) string) []string {
	out := []string{}
	for _, r := range runs {
		out = append(out, of(r))
	}
	slices.Sort(out)
	return slices.Compact(out)
}
