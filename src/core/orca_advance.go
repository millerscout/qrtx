package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// orca-close-chat: `change advance` runs the phases of a change as Orca
// workers. qrtx owns the order and decides alone when a phase is done; Orca
// only carries the reports. Each call reads the whole inbox and rebuilds the
// state from it, so a report that arrived while the caller was busy is not
// lost, and a replacement caller goes on from the record.

// chainAdvancing marks a record whose phases `change advance` runs.
const chainAdvancing = "advancing"

// advanceWaits says which phases a phase waits for. Each waits for the one
// before it; a plan has no way yet to say otherwise.
var advanceWaits = func(n int) []int {
	if n <= 1 {
		return nil
	}
	return []int{n - 1}
}

// AdvanceOptions are the flags of `change advance`.
type AdvanceOptions struct {
	Slug  string
	Keep  bool
	Watch bool
	JSON  bool
	// Release is the phase whose worker to release; 0 is none.
	Release int
}

// AdvancePhase is one phase as `advance` sees it.
type AdvancePhase struct {
	Phase int `json:"phase"`
	// State is done, released, started, running, reported, failed, stalled,
	// blocked, gone, waits or manual.
	State   string `json:"state"`
	Session string `json:"session_id,omitempty"`
	Note    string `json:"note,omitempty"`
}

// advancePlan is one phase of the roadmap.
type advancePlan struct {
	file             string
	accepted, ticked bool
}

func advancePhases(repoRoot, slug string) ([]advancePlan, error) {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return nil, fmt.Errorf("no active change %q", slug)
	}
	var out []advancePlan
	for _, p := range parseRoadmap(sectionMarkdown(string(raw), "Tasks")) {
		if p.File == "" {
			continue
		}
		body, err := os.ReadFile(filepath.Join(changeDir(repoRoot, slug), filepath.FromSlash(p.File)))
		if err != nil {
			return nil, err
		}
		s := string(body)
		out = append(out, advancePlan{
			file:     changesDirName + "/" + slug + "/" + p.File,
			accepted: p.Status == "accepted",
			ticked:   strings.Contains(s, "- [x]") && !strings.Contains(s, "- [ ]"),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("change %s has no phase files", slug)
	}
	return out, nil
}

// builtHere reports a worker the caller takes over from: it failed, or it was
// seen stalled or gone.
func builtHere(w *ChainWorker) bool {
	return w.Outcome == workerFailed || w.Outcome == "" && w.Lost
}

// settledPhase reports a phase with nothing left to release or to watch.
func settledPhase(ph AdvancePhase, w *ChainWorker, keep bool) bool {
	return ph.State == "released" || ph.State == "done" && (w == nil || keep || builtHere(w))
}

// phaseDone is qrtx's own check: ticked, and the worker's branch merged. A
// phase with no worker, or whose worker the caller took over from, was built
// by the caller.
func phaseDone(folder string, p advancePlan, w *ChainWorker) bool {
	if !p.ticked {
		return false
	}
	if w == nil || w.State == workerReleased || builtHere(w) {
		return true
	}
	if w.Branch == "" {
		return false
	}
	_, err := gitOut(folder, "merge-base", "--is-ancestor", w.Branch, "HEAD")
	return err == nil
}

type listedSession struct {
	State, Workspace string
}

// orcaSessionsByID lists the sessions of every workspace, idle ones included.
func orcaSessionsByID(cli string) (map[string]listedSession, error) {
	raw, err := chainOrca(cli, orcaCallTimeout, "agent", "list")
	if err != nil {
		return nil, err
	}
	var list struct {
		Agents []struct {
			ID        string `json:"orcaSessionId"`
			State     string `json:"state"`
			Workspace string `json:"workspace"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || list.Agents == nil {
		return nil, fmt.Errorf("orca agent list: unreadable answer: %s", raw)
	}
	out := map[string]listedSession{}
	for _, a := range list.Agents {
		out[a.ID] = listedSession{a.State, a.Workspace}
	}
	return out, nil
}

// observePhases reads the reports and the sessions, updates the workers of rec
// and returns every phase. It starts and releases nothing.
func observePhases(cli string, rec *ChainRecord, plans []advancePlan) ([]AdvancePhase, error) {
	var reports map[string]string
	if rec.Run != "" {
		var err error
		if reports, err = orcaReports(cli, rec.Run); err != nil {
			return nil, err
		}
	}
	agents, err := orcaSessionsByID(cli)
	if err != nil {
		return nil, err
	}
	done := make([]bool, len(plans)+1)
	out := make([]AdvancePhase, 0, len(plans))
	for i, p := range plans {
		n := i + 1
		w := rec.Workers[strconv.Itoa(n)]
		ph := AdvancePhase{Phase: n}
		if w != nil && w.Dispatch != "" {
			if o := reports[w.Dispatch]; o != "" && w.State != workerReleased {
				w.Outcome, w.State = o, workerReported
			}
			if w.Session == "" {
				w.Session = orcaWorkerSession(cli, rec.Run, w.Dispatch)
			}
			// Its worktree holds only the worker, so the workspace names it too.
			for id, a := range agents {
				if w.Session == "" && a.Workspace == phaseName(rec.Slug, n) {
					w.Session = id
				}
			}
			ph.Session = w.Session
		}
		done[n] = phaseDone(rec.Folder, p, w)
		switch {
		case w != nil && w.State == workerReleased:
			ph.State = "released"
		case done[n]:
			ph.State = "done"
		case w == nil:
			ph.State = "waits"
			var open []string
			for _, d := range advanceWaits(n) {
				if !done[d] {
					open = append(open, strconv.Itoa(d))
				}
			}
			if !p.accepted {
				ph.Note = "not accepted on the roadmap"
			} else if len(open) > 0 {
				ph.Note = "for phase " + strings.Join(open, ", ")
			} else {
				ph.State = "ready"
			}
		case w.Outcome == workerFailed:
			ph.State, ph.Note = "failed", "build it in this session"
		case w.State == workerReported:
			ph.State, ph.Note = "reported", "merge "+orElse(w.Branch, "its branch")+", test and tick it, then run --release"
		case w.State == workerLaunching:
			ph.State, ph.Note = "manual", "a start had no readable answer: check `orca agent list`"
		default:
			ph.State = "running"
			a, listed := agents[w.Session]
			switch {
			case !listed:
				w.Lost = true
				ph.State, ph.Note = "gone", "its session is not listed and it did not report; build it in this session"
			case a.State == "working":
				w.Idle, w.Lost = time.Time{}, false
			default:
				if w.Idle.IsZero() {
					w.Idle = chainNow()
				}
				if a.State == "blocked" || a.State == "waiting" {
					ph.State, ph.Note = "blocked", "it needs a person"
				} else if chainNow().Sub(w.Idle) >= chainQuiet {
					w.Lost = true
					ph.State, ph.Note = "stalled", fmt.Sprintf("idle for %s with no report", chainQuiet)
				}
			}
		}
		out = append(out, ph)
	}
	return out, nil
}

func lockAdvance(repoRoot, slug string) (func(), error) {
	path := ChainRecordPath(repoRoot, slug) + ".lock"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return lockFile(path)
}

// RunAdvance starts every phase that became ready, or releases one, or
// watches the running workers.
func RunAdvance(repoRoot string, opt AdvanceOptions, out io.Writer) error {
	slug := strings.TrimSpace(opt.Slug)
	if !ValidChangeSlug(slug) {
		return fmt.Errorf("invalid change slug %q", slug)
	}
	cli, looked := findOrcaCLI()
	if cli == "" {
		return fmt.Errorf("no Orca CLI found (looked for %s); build the phases in this session", strings.Join(looked, ", "))
	}
	if opt.Watch {
		return watchPhases(repoRoot, cli, slug, out)
	}
	// Held from the check to the start, so that two calls start a phase once.
	unlock, err := lockAdvance(repoRoot, slug)
	if err != nil {
		return err
	}
	defer unlock()
	plans, err := advancePhases(repoRoot, slug)
	if err != nil {
		return err
	}
	rec, err := readChainRecord(repoRoot, slug)
	if err != nil {
		return err
	}
	if rec != nil && rec.Phase != chainAdvancing {
		return fmt.Errorf("a chain for %s holds %s: finish it with `%s change chain --change %s --resume`, or delete it", slug, ChainRecordPath(repoRoot, slug), CLIName, slug)
	}
	folder := gitToplevel(repoRoot)
	if folder == "" {
		folder = repoRoot
	}
	if rec == nil {
		rec = &ChainRecord{Slug: slug, Folder: folder, Phase: chainAdvancing, Started: chainNow()}
	} else if rec.Run != "" {
		if _, err := chainOrca(cli, orcaCallTimeout, orcaRunUseArgs(rec.Run)...); err != nil {
			return fmt.Errorf("could not join the run %s: %w", rec.Run, err)
		}
	}
	rec.Keep = rec.Keep || opt.Keep
	if rec.Workers == nil {
		rec.Workers = map[string]*ChainWorker{}
	}
	own := os.Getenv(orcaSessionEnv)

	phases, err := observePhases(cli, rec, plans)
	if err != nil {
		return err
	}
	if opt.Release > 0 {
		if err := releasePhase(cli, rec, phases, own, opt.Release, out); err != nil {
			return err
		}
		return writeChainRecord(repoRoot, rec)
	}
	if err := writeChainRecord(repoRoot, rec); err != nil {
		return err
	}
	for i := range phases {
		ph := &phases[i]
		// A launching state left by a call that died is looked for, then
		// started again.
		if ph.State == "manual" && !startedInOrca(cli, slug, ph.Phase) {
			delete(rec.Workers, strconv.Itoa(ph.Phase))
			ph.State, ph.Note = "ready", ""
		}
		if ph.State == "ready" {
			if err := startPhase(repoRoot, cli, rec, plans[i], ph, out); err != nil {
				return err
			}
		}
	}
	if err := writeChainRecord(repoRoot, rec); err != nil {
		return err
	}
	if opt.JSON {
		return json.NewEncoder(out).Encode(map[string]any{"run_id": rec.Run, "phases": phases})
	}
	finished := true
	for _, ph := range phases {
		fmt.Fprintf(out, "advance: phase %d: %s", ph.Phase, ph.State)
		if ph.Note != "" {
			fmt.Fprintf(out, " (%s)", ph.Note)
		}
		fmt.Fprintln(out)
		w := rec.Workers[strconv.Itoa(ph.Phase)]
		finished = finished && settledPhase(ph, w, rec.Keep)
	}
	if finished {
		fmt.Fprintln(out, "advance: every phase is done; the record is removed")
		return RemoveChainRecord(repoRoot, slug)
	}
	return nil
}

func releasePhase(cli string, rec *ChainRecord, phases []AdvancePhase, own string, n int, out io.Writer) error {
	if n > len(phases) {
		return fmt.Errorf("no phase %d: the change has %d", n, len(phases))
	}
	label := fmt.Sprintf("advance: phase %d", n)
	if s := phases[n-1].State; s != "done" && s != "released" {
		fmt.Fprintf(out, "%s: the chat stays open: the phase is not merged and ticked (%s)\n", label, s)
		return nil
	}
	releaseWorker(cli, rec.Workers[strconv.Itoa(n)], own, label, rec.Keep, out)
	return nil
}

func phaseName(slug string, n int) string { return slug + "-p" + strconv.Itoa(n) }

// startedInOrca reports whether a session sits in the workspace of phase n,
// and true when Orca cannot say.
func startedInOrca(cli, slug string, n int) bool {
	agents, err := orcaSessionsByID(cli)
	if err != nil {
		return true
	}
	for _, a := range agents {
		if a.Workspace == phaseName(slug, n) {
			return true
		}
	}
	return false
}

// startPhase starts the worker of one ready phase in a new worktree cut from
// the current branch, which holds only what is committed.
func startPhase(repoRoot, cli string, rec *ChainRecord, p advancePlan, ph *AdvancePhase, out io.Writer) error {
	branch, err := gitOut(rec.Folder, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return errors.New("HEAD is detached: check out the change branch first")
	}
	branch = strings.TrimSpace(branch)
	for _, f := range []string{changesDirName + "/" + rec.Slug + "/change.sdd.md", p.file} {
		if _, err := gitOut(rec.Folder, "cat-file", "-e", "HEAD:"+f); err != nil {
			return fmt.Errorf("%s is not committed on %s: a new worktree would not hold it; commit the change locally first", f, branch)
		}
	}
	key, name := strconv.Itoa(ph.Phase), phaseName(rec.Slug, ph.Phase)
	noWorker := func(why error) {
		ph.State, ph.Note = "manual", fmt.Sprintf("no worker (%v): build it in this session", why)
	}
	if rec.Run == "" {
		run, err := createOrcaRun(cli, rec.Slug)
		if err != nil {
			noWorker(err)
			return nil
		}
		rec.Run = run
	}
	w := &ChainWorker{State: workerLaunching}
	rec.Workers[key] = w
	if err := writeChainRecord(repoRoot, rec); err != nil {
		return err
	}
	cfg, cfgErr := LoadRepoConfig(repoRoot)
	model, effort := handoffModelEffort(cfg, cfgErr)
	prompt := fmt.Sprintf("Continue change %[1]s: run /sdd-apply %[1]s. You are the worker of phase %[2]d: build only %[3]s. Leave its task boxes unticked: the coordinator ticks them after it merged and tested your branch. Commit your work on this branch; do not push, open a PR or start sessions. Then report.", rec.Slug, ph.Phase, p.file)
	args := append(orcaWorkerStartArgs(rec.Run, "new-child", rec.Slug+" · phase "+key, prompt, model, effort), "--name", name, "--base-branch", branch)
	// Without --repo Orca makes the worktree in the repository of the calling
	// chat, which need not be this one.
	list, err := listWorktrees(rec.Folder)
	if err != nil || len(list) == 0 {
		delete(rec.Workers, key)
		return fmt.Errorf("cannot name the main checkout of %s: %v", rec.Folder, err)
	}
	args = append(args, "--repo", "path:"+canonicalRoot(list[0].Path))
	task, dispatch, workspace, err := startOrcaWorker(cli, args)
	if err != nil {
		if startedInOrca(cli, rec.Slug, ph.Phase) {
			ph.State, ph.Note = "manual", fmt.Sprintf("the start failed (%v) but may have run: check `orca agent list`", err)
			return nil
		}
		delete(rec.Workers, key)
		noWorker(err)
		return nil
	}
	w.Task, w.Dispatch, w.State, w.Branch = task, dispatch, workerStarted, name
	// Orca may prefix the branch it makes: ask the new worktree.
	if _, path, ok := strings.Cut(workspace, "::"); ok {
		if b, err := gitOut(path, "symbolic-ref", "--short", "HEAD"); err == nil {
			w.Branch = strings.TrimSpace(b)
		}
	}
	w.Session = orcaWorkerSession(cli, rec.Run, dispatch)
	ph.State, ph.Session = "started", w.Session
	fmt.Fprintf(out, "advance: started the worker of phase %d in %s\n", ph.Phase, name)
	return writeChainRecord(repoRoot, rec)
}

// watchPhases is the watchdog: it returns an error naming the phase when a
// worker stalls, needs a person or is gone, and nil when no worker is left to
// release. It starts and releases nothing.
func watchPhases(repoRoot, cli, slug string, out io.Writer) error {
	start := chainNow()
	errs := 0
	for {
		phases, finished, err := watchOnce(repoRoot, cli, slug)
		switch {
		case err != nil:
			errs++
			if errs >= chainMaxErrs {
				return fmt.Errorf("the watch stopped after %d failed polls: %w", errs, err)
			}
		case finished:
			fmt.Fprintln(out, "advance: no worker is left to watch")
			return nil
		default:
			errs = 0
			for _, ph := range phases {
				switch ph.State {
				case "stalled", "blocked", "gone", "failed":
					return fmt.Errorf("phase %d is %s: %s", ph.Phase, ph.State, ph.Note)
				}
			}
		}
		if chainNow().Sub(start) >= chainTimeout {
			return fmt.Errorf("the time limit of %s passed", chainTimeout)
		}
		chainSleep(chainPoll)
	}
}

func watchOnce(repoRoot, cli, slug string) ([]AdvancePhase, bool, error) {
	unlock, err := lockAdvance(repoRoot, slug)
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	rec, err := readChainRecord(repoRoot, slug)
	if err != nil || rec == nil {
		return nil, err == nil, err
	}
	plans, err := advancePhases(repoRoot, slug)
	if err != nil {
		return nil, false, err
	}
	phases, err := observePhases(cli, rec, plans)
	if err != nil {
		return nil, false, err
	}
	finished := true
	for _, ph := range phases {
		finished = finished && settledPhase(ph, rec.Workers[strconv.Itoa(ph.Phase)], rec.Keep)
	}
	return phases, finished, writeChainRecord(repoRoot, rec)
}
