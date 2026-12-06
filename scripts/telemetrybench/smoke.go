package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// advisorMain is the main model of the advisor run: not every model can
// consult an advisor.
const advisorMain = "sonnet"

type bench struct {
	options
	store, dir string
	receiver   func() error

	started bool
	last    *float64 // utilization of the last finished start
	costUSD float64
	stopped string // why no further run starts
}

// batch starts runs together, as one start. An error means nothing was started,
// or, with results, that they cannot be trusted; later starts are then refused.
func (b *bench) batch(ctx context.Context, requests ...request) ([]result, error) {
	switch {
	case b.stopped != "":
	case ctx.Err() != nil:
		b.stopped = "interrupted"
	case !b.started:
		// Nothing has reported utilization yet.
	case b.last == nil:
		b.stopped = "the last run reported no utilization"
	case *b.last >= b.maxUtilization:
		b.stopped = fmt.Sprintf("utilization %.2f is at or above the limit %.2f", *b.last, b.maxUtilization)
	}
	if b.stopped == "" {
		if err := b.receiver(); err != nil {
			b.stopped = "before the run: " + err.Error()
		}
	}
	if b.stopped != "" {
		return nil, errors.New(b.stopped)
	}
	b.started = true
	results := make([]result, len(requests))
	errs := make([]error, len(requests))
	var wg sync.WaitGroup
	for i, r := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = b.start(ctx, r)
		}()
	}
	wg.Wait()
	// The highest report counts, and one silent run makes it unknown.
	b.last = results[0].utilization
	for _, r := range results {
		b.costUSD += r.costUSD
		if b.last != nil && (r.utilization == nil || *r.utilization > *b.last) {
			b.last = r.utilization
		}
	}
	if err := errors.Join(errs...); err != nil {
		b.stopped = err.Error()
		return nil, err
	}
	if err := b.receiver(); err != nil {
		// The results are returned so the run can still be recorded.
		b.stopped = "after the run: " + err.Error()
		return results, errors.New(b.stopped)
	}
	return results, nil
}

// match waits until the stored usage of every session equals what it reported,
// and returns the first difference that remains.
func (b *bench) match(ctx context.Context, results []result) error {
	runs := make([]telemetry.Run, len(results))
	for i, r := range results {
		if r.ended != "ok" {
			return fmt.Errorf("run ended: %s", r.ended)
		}
		if r.session == "" {
			return errors.New("the run reported no session id")
		}
		runs[i] = telemetry.Run{SessionID: r.session, Ended: r.ended, Models: r.models}
	}
	for deadline := time.Now().Add(matchWait); ; {
		checked, err := telemetry.CheckRuns(b.store, runs)
		if err != nil {
			return err
		}
		var reason []string
		for _, c := range checked {
			if !c.Usable {
				reason = append(reason, c.Reason)
			}
		}
		if reason == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return errors.New(strings.Join(reason, "; "))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

type check struct {
	name string
	run  func(context.Context) (started bool, err error)
}

// single starts one run, matches it and then asks evidence whether the store
// shows what the check is about.
func (b *bench) single(ctx context.Context, r request, evidence func(result) error) (bool, error) {
	results, err := b.batch(ctx, r)
	if err != nil {
		return false, err
	}
	if err := b.match(ctx, results); err != nil {
		return true, err
	}
	if evidence == nil {
		return true, nil
	}
	return true, evidence(results[0])
}

func (b *bench) session(id string) (telemetry.SessionReport, error) {
	return telemetry.BuildSession(b.store, id)
}

func (b *bench) checks() []check {
	plain := func(ctx context.Context) (bool, error) {
		return b.single(ctx, request{name: "plain", prompt: "Reply with only the word ok.", settings: b.settings}, nil)
	}
	subagent := func(ctx context.Context) (bool, error) {
		r := request{name: "subagent", tools: "Agent", allowed: []string{"Agent"}, settings: b.settings,
			prompt: "Use the Agent tool exactly once, with subagent_type general-purpose, asking it to reply with only the word ok. Wait for its answer, then reply ok."}
		return b.single(ctx, r, func(res result) error {
			s, err := b.session(res.session)
			if err != nil {
				return err
			}
			for _, m := range s.Models {
				if m.Agent != "" || strings.HasPrefix(m.QuerySource, "agent:") {
					return nil
				}
			}
			n := res.calls["Agent"] + res.calls["Task"]
			if n == 0 {
				return errors.New("the Agent tool was never called, so no subagent request is stored")
			}
			return fmt.Errorf("the Agent tool was called %d time(s), but no subagent request is stored", n)
		})
	}
	parallel := func(ctx context.Context) (bool, error) {
		const prompt = "Write the numbers from 1 to 100, one per line."
		results, err := b.batch(ctx,
			request{name: "parallel-1", prompt: prompt, settings: b.settings},
			request{name: "parallel-2", prompt: prompt, settings: b.settings})
		if err != nil {
			return false, err
		}
		if err := b.match(ctx, results); err != nil {
			return true, err
		}
		return true, b.overlap(results[0].session, results[1].session)
	}
	change := func(ctx context.Context) (bool, error) {
		project := filepath.Join(b.dir, "change-project")
		slug := "telemetry-smoke-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		if err := os.MkdirAll(filepath.Join(project, "sdd", "changes"), 0o700); err != nil {
			return false, err
		}
		git := exec.Command("git", "init", "-q", project)
		git.Env = cleanEnv(os.Environ(), "GIT_DIR", "GIT_WORK_TREE")
		if out, err := git.CombinedOutput(); err != nil {
			return false, fmt.Errorf("git init: %w: %s", err, out)
		}
		command := "qrtx change status --change " + slug
		r := request{name: "change", dir: project, tools: "Bash", allowed: []string{"Bash(qrtx change status:*)"}, settings: b.settings,
			prompt: "Run the command `" + command + "` exactly once with the Bash tool. It is expected to fail. Then reply ok."}
		return b.single(ctx, r, func(res result) error {
			return b.attributed(qrtx.ProjectID(project), slug, res.session)
		})
	}
	advisor := func(ctx context.Context) (bool, error) {
		r := request{name: "advisor", advisor: true, model: advisorMain, settings: `{"advisorModel":"` + b.advisorModel + `"}`,
			prompt: "Consult the advisor tool exactly once about how to greet someone, then reply ok."}
		return b.single(ctx, r, func(res result) error {
			s, err := b.session(res.session)
			if err != nil {
				return err
			}
			// An advisor sends no request event; its usage is in the metrics.
			for _, m := range s.ModelTotals {
				if strings.Contains(m.Model, b.advisorModel) && !strings.Contains(m.Model, advisorMain) {
					return nil
				}
			}
			if n := res.calls["advisor"]; n > 0 {
				return fmt.Errorf("the advisor was called %d time(s), but no usage of the advisor model %q is stored", n, b.advisorModel)
			}
			return fmt.Errorf("the advisor was never called, so no usage of the advisor model %q is stored", b.advisorModel)
		})
	}
	list := []check{{"plain", plain}, {"subagent", subagent}, {"parallel", parallel}, {"change", change}}
	if b.advisor {
		list = append(list, check{"advisor", advisor})
	}
	return list
}

// overlap reports whether the stored requests of two sessions ran at the same
// time.
func (b *bench) overlap(first, second string) error {
	if first == second {
		return errors.New("both runs reported the same session id")
	}
	events, _, err := telemetry.Read(b.store, "events")
	if err != nil {
		return err
	}
	span := func(id string) (from, to time.Time) {
		for _, e := range events {
			if s, _ := e.Attrs["session.id"].(string); s != id || e.Name != "api_request" {
				continue
			}
			var ms float64
			_, _ = fmt.Sscan(fmt.Sprint(e.Attrs["duration_ms"]), &ms)
			begin := e.At.Add(-time.Duration(ms) * time.Millisecond)
			if from.IsZero() || begin.Before(from) {
				from = begin
			}
			if e.At.After(to) {
				to = e.At
			}
		}
		return from, to
	}
	a, z := span(first)
	c, d := span(second)
	if a.Before(d) && c.Before(z) {
		return nil
	}
	return errors.New("the two runs' requests did not overlap in time")
}

// attributed reports whether the session's command naming slug was recorded and
// the report credits usage to it.
func (b *bench) attributed(project, slug, session string) error {
	commands, _, err := telemetry.Read(b.store, "qrtx")
	if err != nil {
		return err
	}
	found := false
	for _, c := range commands {
		if c.Attrs["change"] == slug && c.Attrs["session.id"] == session && c.Attrs["project"] == project {
			found = true
		}
	}
	if !found {
		return errors.New("no command record of this session names the change")
	}
	rep, err := telemetry.BuildReport(b.store, slug)
	if err != nil {
		return err
	}
	for _, c := range rep.Changes {
		if c.Project == project && c.Usage != nil && c.Usage.Requests > 0 {
			return nil
		}
	}
	return errors.New("the report credits no request to the change")
}

// smoke runs each check and fails unless every requested one passes.
func (b *bench) smoke(ctx context.Context, out io.Writer) error {
	failed := 0
	for _, c := range b.checks() {
		started, err := c.run(ctx)
		switch {
		case err == nil:
			fmt.Fprintf(out, "%s: pass\n", c.name)
			if c.name == "change" {
				fmt.Fprintln(out, "  its telemetry-smoke- row stays in the store")
			}
		case started:
			failed++
			fmt.Fprintf(out, "%s: fail (%v)\n", c.name, err)
		default:
			failed++
			fmt.Fprintf(out, "%s: not run (%v)\n", c.name, err)
		}
	}
	if !b.advisor {
		fmt.Fprintln(out, "advisor: not run (add --advisor)")
	}
	fmt.Fprintf(out, "cost reported by the runs: %.4f USD (estimate at API prices)\n", b.costUSD)
	if failed > 0 {
		return fmt.Errorf("%d requested check(s) did not pass", failed)
	}
	return nil
}
