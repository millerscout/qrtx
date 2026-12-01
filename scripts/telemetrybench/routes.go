package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/millerscout/qrtx"
	"github.com/millerscout/qrtx/telemetry"
)

// Statuses of a run's routing, as `routes` prints them.
const (
	followed    = "followed"
	stopped     = "stopped"
	notFollowed = "not followed"
	notJudged   = "not judged"
)

// paths collects repeated --runs flags.
type paths []string

func (p *paths) String() string     { return strings.Join(*p, ",") }
func (p *paths) Set(v string) error { *p = append(*p, v); return nil }

// routesCommand reads finished runs and shows whether each followed its side.
// It starts no Claude Code and no receiver and writes no file.
func routesCommand(args []string, out io.Writer) error {
	var taskDir, off, on string
	var files paths
	f := flag.NewFlagSet("routes", flag.ContinueOnError)
	f.SetOutput(out)
	f.StringVar(&taskDir, "task", "", "the task directory the runs used")
	f.Var(&files, "runs", "a runs.jsonl file; give it once for each file")
	f.StringVar(&off, "off", "", "name of the version that ran with routing off")
	f.StringVar(&on, "on", "", "name of the version that ran with routing on")
	if err := f.Parse(args); err != nil {
		return err
	}
	switch {
	case f.NArg() > 0:
		return fmt.Errorf("unexpected argument: %s", f.Arg(0))
	case taskDir == "" || len(files) == 0 || off == "" || on == "":
		return errors.New("give --task, --runs, --off and --on")
	case off == on:
		return errors.New("--off and --on name the same version")
	}
	slug, phases, err := taskPhases(taskDir)
	if err != nil {
		return err
	}
	store, _, err := settingsStore()
	if err != nil {
		return err
	}
	records, _, err := telemetry.ReadRouting(store)
	if err != nil {
		return err
	}
	type entry struct {
		run  telemetry.Run
		work string
		out  string
	}
	var entries []entry
	var all []telemetry.Run
	for _, file := range files {
		runs, err := telemetry.ReadRuns(file)
		if err != nil {
			return err
		}
		dir, err := filepath.Abs(filepath.Dir(file))
		if err != nil {
			return err
		}
		for _, r := range runs {
			all = append(all, r)
			if r.Version == off || r.Version == on {
				entries = append(entries, entry{r, filepath.Join(dir, r.Run, "work"), filepath.Join(dir, r.Run)})
			}
		}
	}
	if len(entries) == 0 {
		return fmt.Errorf("no run of %s or %s in the runs files", off, on)
	}
	checked, err := telemetry.CheckRuns(store, all)
	if err != nil {
		return err
	}
	usable := map[string]telemetry.CheckedRun{}
	for _, c := range checked {
		usable[c.Run.Run+"\x00"+c.SessionID] = c
	}
	fmt.Fprintf(out, "store: %s\ntask: %s (%s)\n", store, slug, strings.Join(phases, ", "))
	var bad, missing int
	count := map[string]int{}
	for _, e := range entries {
		side := "off"
		if e.run.Version == on {
			side = "on"
		}
		if info, err := os.Stat(e.work); err != nil || !info.IsDir() {
			fmt.Fprintf(out, "%s (%s): working directory %s is missing\n", e.run.Run, side, e.work)
			missing++
			continue
		}
		project := qrtx.ProjectID(e.work)
		var mine []telemetry.RoutingRecord
		for _, r := range records {
			if r.Project == project {
				mine = append(mine, r)
			}
		}
		status, reason := notJudged, "run ended: "+e.run.Ended
		var calls, subagents []string
		var session telemetry.SessionReport
		if e.run.Ended == telemetry.RunEnded {
			calls, err = agentCalls(filepath.Join(e.out, "stream.jsonl"))
			if err != nil {
				return err
			}
			session, err = telemetry.BuildSession(store, e.run.SessionID)
			if err != nil {
				return err
			}
			for _, m := range session.Models {
				if m.Agent != "" || strings.HasPrefix(m.QuerySource, "agent:") {
					subagents = append(subagents, m.Model)
				}
			}
			status, reason = follows(evidence{side: side, slug: slug, phases: phases, records: mine, calls: calls,
				subagents: subagents, stored: session.Usage != nil})
		}
		count[side+"/"+status]++
		if status == notFollowed {
			bad++
		}
		line := fmt.Sprintf("%s (%s): ended %s, passed %t: %s", e.run.Run, side, e.run.Ended, e.run.Passed, status)
		if reason != "" {
			line += " (" + reason + ")"
		}
		fmt.Fprintln(out, line)
		retries := 0
		perPhase := map[string]int{}
		for _, r := range mine {
			perPhase[r.Phase]++
		}
		for _, n := range perPhase {
			if n > 1 {
				retries += n - 1
			}
		}
		detail := fmt.Sprintf("  attempts %d, retries %d", len(mine), retries)
		if e.run.Utilization != nil {
			detail += fmt.Sprintf(", utilization %.2f", *e.run.Utilization)
		}
		if c := usable[e.run.Run+"\x00"+e.run.SessionID]; c.Usable {
			detail += fmt.Sprintf(", usable, cost %.4f USD (%s)", c.CostUSD, costByModel(session.ModelTotals))
		} else {
			detail += ", not usable: " + c.Reason + ", no cost shown"
		}
		fmt.Fprintln(out, detail)
	}
	for _, side := range []string{"off", "on"} {
		fmt.Fprintf(out, "%s: %d followed, %d stopped, %d not followed, %d not judged\n", side,
			count[side+"/"+followed], count[side+"/"+stopped], count[side+"/"+notFollowed], count[side+"/"+notJudged])
	}
	switch {
	case missing > 0 && bad > 0:
		return fmt.Errorf("%d run(s) not followed and %d without a working directory", bad, missing)
	case missing > 0:
		return fmt.Errorf("%d run(s) without a working directory", missing)
	case bad > 0:
		return fmt.Errorf("%d run(s) not followed", bad)
	}
	return nil
}

func costByModel(totals []telemetry.ModelTotal) string {
	var parts []string
	for _, t := range totals {
		parts = append(parts, fmt.Sprintf("%s %.4f", t.Model, t.CostUSD))
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// taskPhases reads the change the task starts with: its slug and the phase ids
// of its roadmap, in order.
func taskPhases(dir string) (string, []string, error) {
	root := filepath.Join(dir, "start")
	entries, err := os.ReadDir(filepath.Join(root, "sdd", "changes"))
	if err != nil {
		return "", nil, fmt.Errorf("task: %w", err)
	}
	var slugs []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "archive" {
			slugs = append(slugs, e.Name())
		}
	}
	if len(slugs) != 1 {
		return "", nil, fmt.Errorf("task: start/sdd/changes holds %d changes; it needs exactly one", len(slugs))
	}
	report, err := qrtx.RouteChange(root, slugs[0])
	if err != nil {
		return "", nil, fmt.Errorf("task: %w", err)
	}
	var ids []string
	for _, p := range report.Phases {
		if p.ID == "" {
			return "", nil, errors.New("task: a phase of its roadmap has no id")
		}
		ids = append(ids, p.ID)
	}
	if len(ids) == 0 {
		return "", nil, errors.New("task: its change has no phases")
	}
	return slugs[0], ids, nil
}

// agentCalls returns the model each Agent call in a stream asked for, empty
// when it named none.
func agentCalls(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var models []string
	seen := map[string]bool{}
	br := bufio.NewReader(bytes.NewReader(raw))
	for {
		line, err := br.ReadBytes('\n')
		var e struct {
			Message *struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &e) == nil && e.Message != nil {
			var blocks []struct {
				Type  string `json:"type"`
				ID    string `json:"id"`
				Name  string `json:"name"`
				Input struct {
					Model string `json:"model"`
				} `json:"input"`
			}
			_ = json.Unmarshal(e.Message.Content, &blocks)
			for _, c := range blocks {
				if strings.HasSuffix(c.Type, "tool_use") && (c.Name == "Agent" || c.Name == "Task") && (c.ID == "" || !seen[c.ID]) {
					seen[c.ID] = true
					models = append(models, c.Input.Model)
				}
			}
		}
		if err != nil {
			return models, nil
		}
	}
}

// evidence is what one finished run left behind.
type evidence struct {
	side, slug string
	phases     []string
	records    []telemetry.RoutingRecord
	calls      []string // model of each Agent call in the stream
	subagents  []string // models of the stored subagent requests
	stored     bool     // the store holds requests of the session
}

// sameModel reports whether two model names are the same or one holds the other.
func sameModel(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a))
}

// follows says whether a run did what its side asks, and why not.
func follows(e evidence) (status, reason string) {
	fail := func(format string, args ...any) (string, string) { return notFollowed, fmt.Sprintf(format, args...) }
	known := map[string]bool{}
	for _, p := range e.phases {
		known[p] = true
	}
	byPhase := map[string][]telemetry.RoutingRecord{}
	for _, r := range e.records {
		switch {
		case r.Slug != e.slug:
			return fail("a record names the change %q", r.Slug)
		case !known[r.Phase]:
			return fail("a record names the phase %q, which the task does not have", r.Phase)
		}
		byPhase[r.Phase] = append(byPhase[r.Phase], r)
	}
	if !e.stored {
		return fail("the store holds no request of the session")
	}
	on := e.side == "on"
	var attempts []telemetry.RoutingRecord
	halted := ""
	for _, p := range e.phases {
		recs := byPhase[p]
		sort.SliceStable(recs, func(i, j int) bool { return recs[i].Attempt < recs[j].Attempt })
		if halted != "" {
			if len(recs) > 0 {
				return fail("%s is recorded after %s failed", p, halted)
			}
			continue
		}
		if len(recs) == 0 {
			return fail("no record of %s", p)
		}
		for i, r := range recs {
			if r.Attempt != i+1 {
				return fail("%s has attempt %d where %d was expected", p, r.Attempt, i+1)
			}
			if r.Enabled != on {
				return fail("%s attempt %d says enabled %t on an %s run", p, r.Attempt, r.Enabled, e.side)
			}
		}
		last := recs[len(recs)-1]
		switch {
		case !on && len(recs) > 1:
			return fail("%s has a second attempt on an off run", p)
		case !on && recs[0].Model != "":
			return fail("%s names the model %q on an off run", p, recs[0].Model)
		case on && !strings.Contains(strings.ToLower(recs[0].Model), "sonnet"):
			return fail("%s attempt 1 used %q, not sonnet", p, recs[0].Model)
		case on && len(recs) > 2:
			return fail("%s has %d attempts", p, len(recs))
		case on && len(recs) == 2 && (recs[0].Result != "fail" || !strings.Contains(strings.ToLower(recs[1].Model), "opus")):
			return fail("%s attempt 2 is not an opus retry after a failure", p)
		}
		attempts = append(attempts, recs...)
		if last.Result == "fail" {
			halted = p
		}
	}
	if !on {
		switch {
		case len(e.calls) > 0:
			return fail("an off run made %d Agent call(s)", len(e.calls))
		case len(e.subagents) > 0:
			return fail("an off run has a stored subagent request")
		}
	} else {
		unused := append([]string(nil), e.calls...)
		for _, a := range attempts {
			i := indexModel(unused, a.Model)
			if i < 0 {
				return fail("%s attempt %d on %q has no Agent call", a.Phase, a.Attempt, a.Model)
			}
			unused = append(unused[:i], unused[i+1:]...)
			if indexModel(e.subagents, a.Model) < 0 {
				return fail("%s attempt %d on %q has no stored subagent request", a.Phase, a.Attempt, a.Model)
			}
		}
		if len(unused) > 0 {
			return fail("%d Agent call(s) that no attempt accounts for", len(unused))
		}
		if len(e.subagents) == 0 {
			return fail("an on run has no stored subagent request")
		}
	}
	if halted != "" {
		return stopped, halted + " failed; later phases were not attempted"
	}
	return followed, ""
}

func indexModel(models []string, want string) int {
	for i, m := range models {
		if sameModel(m, want) {
			return i
		}
	}
	return -1
}
