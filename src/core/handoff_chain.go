package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The waits of `change chain`; tests shorten them.
var (
	chainPoll    = 15 * time.Second
	chainQuiet   = 3 * time.Minute
	chainTimeout = 6 * time.Hour
	// chainLive is how recently a record must have been touched for its
	// watcher to count as running.
	chainLive = 90 * time.Second
	// chainMaxErrs is how many polls in a row may fail before the wait stops.
	chainMaxErrs = 3
)

// Seams of the chain, replaced by tests: the Orca CLI, the clock and the task
// counts.
var (
	chainOrca  = runOrca
	chainNow   = time.Now
	chainSleep = time.Sleep
	// chainMerged is nil once the change is merged (finish-before-close). Its
	// pending step names the form that waits.
	chainMerged = func(repoRoot, slug string) error {
		_, err := checkMerged(repoRoot, slug, true)
		return err
	}
	chainTasks = func(repoRoot, slug string) (done, total int, err error) {
		s, err := SummarizeChange(repoRoot, slug)
		return s.TasksDone, s.TasksTotal, err
	}
)

// The phases a chain record is in. A record in a "-launching" phase means a
// launch may have been made without its answer being read, so it is never
// repeated by --resume.
const (
	chainBuildLaunching    = "build-launching"
	chainBuilding          = "building"
	chainValidateLaunching = "validate-launching"
	// chainValidating is the wait for the report of a validate worker, whose
	// chat is released once the change is merged.
	chainValidating = "validating"
)

// ChainRecord is chain-<slug>.json in the state folder: what --resume needs.
type ChainRecord struct {
	Slug    string    `json:"slug"`
	Folder  string    `json:"folder"`
	Phase   string    `json:"phase"`
	Build   string    `json:"build_session,omitempty"`
	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`
	// Stopped is set when the wait stopped on its own: no watcher runs, so
	// --resume may go on at once and not only after the liveness window.
	Stopped bool `json:"stopped,omitempty"`
	// Keep leaves every chat open. Run is the Orca Run of the change, and
	// Workers the workers started on it, by role or phase number.
	Keep    bool                    `json:"keep,omitempty"`
	Run     string                  `json:"run_id,omitempty"`
	Workers map[string]*ChainWorker `json:"workers,omitempty"`
}

// ChainOptions are the flags of `change chain`.
type ChainOptions struct {
	Slug   string
	Resume bool
	// Keep leaves the chats open instead of releasing verified workers.
	Keep bool
	// Quiet and Timeout are the defaults when zero.
	Quiet, Timeout time.Duration
}

// ChainRecordPath is where the record of change slug lives. The state folder
// is shared by every worktree of the repository, never committed.
func ChainRecordPath(repoRoot, slug string) string {
	return filepath.Join(StateDir(repoRoot), "chain-"+slug+".json")
}

func readChainRecord(repoRoot, slug string) (*ChainRecord, error) {
	b, err := os.ReadFile(ChainRecordPath(repoRoot, slug))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r ChainRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("chain record %s is unreadable: %w; delete it to start again", ChainRecordPath(repoRoot, slug), err)
	}
	return &r, nil
}

func writeChainRecord(repoRoot string, r *ChainRecord) error {
	r.Updated = chainNow()
	path := ChainRecordPath(repoRoot, r.Slug)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(b, '\n'))
}

// createChainRecord writes the first record of a run, and fails when a record
// already exists, so that two runs started together cannot both launch.
func createChainRecord(repoRoot string, r *ChainRecord) error {
	r.Updated = chainNow()
	path := ChainRecordPath(repoRoot, r.Slug)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("a chain for %s was just started by another run (%s)", r.Slug, path)
	}
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
	}
	return werr
}

// RemoveChainRecord deletes the record of change slug; none is not an error.
func RemoveChainRecord(repoRoot, slug string) error {
	err := os.Remove(ChainRecordPath(repoRoot, slug))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// chainSession is one session Orca lists in the checkout.
type chainSession struct {
	ID, State, Title string
}

// chainSessions lists the sessions in folder except the caller's own.
func chainSessions(cli, folder, own string) ([]chainSession, error) {
	raw, err := chainOrca(cli, orcaCallTimeout, "agent", "list", "--worktree", "path:"+folder)
	if err != nil {
		return nil, err
	}
	var list struct {
		Agents []struct {
			ID    string `json:"orcaSessionId"`
			State string `json:"state"`
			Title string `json:"title"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || list.Agents == nil {
		return nil, fmt.Errorf("orca agent list: unreadable answer: %s", raw)
	}
	var out []chainSession
	for _, a := range list.Agents {
		if own != "" && a.ID == own {
			continue
		}
		out = append(out, chainSession{ID: a.ID, State: a.State, Title: a.Title})
	}
	return out, nil
}

// chainBusy is a session in a state where it works or needs a person.
func chainBusy(s chainSession) bool {
	return s.State == "working" || s.State == "blocked" || s.State == "waiting"
}

// A chainSnapshot is what one poll saw.
type chainSnapshot struct {
	Done, Total int
	Sessions    []chainSession
	// QuietFor is how long no other session has been working.
	QuietFor time.Duration
	// Errs is how many polls in a row failed, this one included; a failed poll
	// has no Sessions and no counts.
	Errs    int
	LastErr error
	Elapsed time.Duration
	Quiet   time.Duration
	Timeout time.Duration
	// Outcome is what the build worker reported, "" when it has not.
	Outcome string
}

// chainStep is what the loop does next.
type chainStep struct {
	// Kind is "wait", "validate" or "stop".
	Kind   string
	Reason string
}

// chainDecide is the rule of the wait, without any call or clock.
func chainDecide(s chainSnapshot) chainStep {
	if s.Errs >= chainMaxErrs {
		return chainStep{"stop", fmt.Sprintf("Orca did not answer %d polls in a row: %v", s.Errs, s.LastErr)}
	}
	if s.Timeout > 0 && s.Elapsed >= s.Timeout {
		return chainStep{"stop", fmt.Sprintf("the time limit of %s passed", s.Timeout)}
	}
	if s.Errs > 0 {
		return chainStep{"wait", ""}
	}
	busy := false
	for _, o := range s.Sessions {
		if o.State == "blocked" || o.State == "waiting" {
			return chainStep{"stop", fmt.Sprintf("the session %q is %s and needs a person", o.Title, o.State)}
		}
		busy = busy || o.State == "working"
	}
	if s.Outcome == workerFailed {
		return chainStep{"stop", "the build worker reported failed; its chat stays open"}
	}
	// A report needs no quiet time, only that nobody else is at work.
	if s.Outcome != "" && !busy && s.Total > 0 && s.Done >= s.Total {
		return chainStep{"validate", ""}
	}
	if s.QuietFor < s.Quiet {
		return chainStep{"wait", ""}
	}
	if s.Total == 0 {
		return chainStep{"stop", "the change has no tasks, so there is nothing to wait for"}
	}
	if s.Done >= s.Total {
		return chainStep{"validate", ""}
	}
	return chainStep{"stop", fmt.Sprintf("no session has worked for %s and %d of %d tasks are open; run the command again with --resume if a session starts later", s.Quiet, s.Total-s.Done, s.Total)}
}

// chainLaunched is the part of an `agent launch` answer the chain reads.
type chainLaunched struct {
	Outcome struct {
		Kind      string `json:"kind"`
		SessionID string `json:"sessionId"`
	} `json:"outcome"`
}

// chainStartSession launches a Claude chat in folder once, checks the answer
// and names the chat when it can. A launch is never repeated.
func chainStartSession(cli, folder, prompt, model, effort, slug, role string, out io.Writer) (string, error) {
	const check = "the session may have started: check `orca agent list` before running this again"
	raw, err := chainOrca(cli, orcaLaunchTimeout, orcaLaunchArgs(folder, prompt, model, effort)...)
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, check)
	}
	var got chainLaunched
	if err := json.Unmarshal(raw, &got); err != nil || (got.Outcome.Kind != "structured" && got.Outcome.Kind != "terminal") {
		return "", fmt.Errorf("orca agent launch: the answer reports no session: %s\n%s", raw, check)
	}
	id := got.Outcome.SessionID
	fmt.Fprintf(out, "chain: started the %s session %s\n", role, orElse(id, "(no id)"))
	if got.Outcome.Kind != "structured" || id == "" {
		fmt.Fprintf(out, "chain: not renaming the %s session: the rename takes a chat session id and this one is a %s with no usable id\n", role, got.Outcome.Kind)
		return id, nil
	}
	if _, err := chainOrca(cli, orcaCallTimeout, "chat", "rename", "--session", id, "--name", slug+" · "+role); err != nil {
		fmt.Fprintf(out, "chain: could not rename the %s session: %v\n", role, err)
	} else {
		fmt.Fprintf(out, "chain: named it %s · %s\n", slug, role)
	}
	return id, nil
}

func orElse(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

// chainStartWorker starts the session of role as a worker of the change's Run.
// When Orca cannot, the session is launched as before and the chain does not
// release it: at once when no worker-start was sent, and otherwise only after a
// launching state was recorded and Orca lists no session that the call may have
// made. Either way the prompt says when the session closes its own chat, unless
// the chain keeps the chats.
func chainStartWorker(repoRoot, cli string, rec *ChainRecord, own, role, prompt, model, effort string, out io.Writer) (string, error) {
	if !rec.Keep {
		cfg, _ := LoadRepoConfig(repoRoot)
		prompt += handoffChainCloseSentence(rec.Slug, role, cfg.HandoffCloseMode())
	}
	fallback := func(why error) (string, error) {
		fmt.Fprintf(out, "chain: no worker for the %s session (%v); starting it as before; its chat stays open: the chain does not release it\n", role, why)
		return chainStartSession(cli, rec.Folder, prompt, model, effort, rec.Slug, role, out)
	}
	if rec.Run == "" {
		run, err := createOrcaRun(cli, rec.Slug)
		if err != nil {
			return fallback(err)
		}
		rec.Run = run
	}
	before, err := chainSessions(cli, rec.Folder, own)
	if err != nil {
		return "", err
	}
	w := &ChainWorker{State: workerLaunching}
	if rec.Workers == nil {
		rec.Workers = map[string]*ChainWorker{}
	}
	rec.Workers[role] = w
	if err := writeChainRecord(repoRoot, rec); err != nil {
		return "", err
	}
	title := rec.Slug + " · " + role
	task, dispatch, _, startErr := startOrcaWorker(cli, orcaWorkerStartArgs(rec.Run, "path:"+rec.Folder, title, prompt, model, effort))
	if startErr != nil {
		const check = "the worker may have started: check `orca agent list` before running this again"
		after, err := chainSessions(cli, rec.Folder, own)
		if err != nil {
			return "", fmt.Errorf("%w\n%s (%v)", startErr, check, err)
		}
		known := map[string]bool{}
		for _, s := range before {
			known[s.ID] = true
		}
		for _, s := range after {
			if !known[s.ID] {
				return "", fmt.Errorf("%w\n%s: the session %q appeared", startErr, check, s.Title)
			}
		}
		delete(rec.Workers, role)
		return fallback(startErr)
	}
	w.Task, w.Dispatch, w.State = task, dispatch, workerStarted
	w.Session = orcaWorkerSession(cli, rec.Run, dispatch)
	fmt.Fprintf(out, "chain: started the %s worker %s\n", role, orElse(w.Session, dispatch))
	if w.Session != "" {
		if _, err := chainOrca(cli, orcaCallTimeout, "chat", "rename", "--session", w.Session, "--name", title); err != nil {
			fmt.Fprintf(out, "chain: could not rename the %s session: %v\n", role, err)
		}
	}
	return w.Session, writeChainRecord(repoRoot, rec)
}

// chainReport reads whether the worker of role reported and returns its
// outcome. An inbox that cannot be read is not an error: the poll of
// `agent list` still sees the end of the work.
func chainReport(cli string, rec *ChainRecord, role string) string {
	w := rec.Workers[role]
	if w == nil || w.Dispatch == "" {
		return ""
	}
	if w.Outcome == "" {
		reports, err := orcaReports(cli, rec.Run)
		if err != nil || reports[w.Dispatch] == "" {
			return ""
		}
		w.Outcome, w.State = reports[w.Dispatch], workerReported
	}
	return w.Outcome
}

// chainOthers drops the chats of workers that finished: they are kept open
// and are not at work in the checkout.
func chainOthers(sessions []chainSession, rec *ChainRecord) []chainSession {
	finished := map[string]bool{}
	for _, w := range rec.Workers {
		if w.Session != "" && (w.State == workerReported || w.State == workerReleased) {
			finished[w.Session] = true
		}
	}
	var out []chainSession
	for _, s := range sessions {
		if !finished[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

// RunChain starts the build session of change opt.Slug in this checkout, waits
// until its tasks are done and no other session is at work, and starts the
// validate session. In Orca both are workers, released once their work is
// verified unless opt.Keep is set, so the run also waits for the report of the
// validate worker. It returns nil only when the validate session started and,
// for a worker to release, reported; any stop is an error that says why and
// what to do. It never closes the caller's session.
func RunChain(repoRoot string, opt ChainOptions, out io.Writer) error {
	slug := strings.TrimSpace(opt.Slug)
	cfg, cfgErr := LoadRepoConfig(repoRoot)
	if cfgErr != nil || !cfg.HandoffChainOn() {
		return fmt.Errorf("handoff_chain is not on in %s: run `%s config set handoff_chain on` to use the chain", RepoConfigFile, CLIName)
	}
	if !ValidChangeSlug(slug) {
		return fmt.Errorf("invalid change slug %q", slug)
	}
	if _, err := os.Stat(changeFilePath(repoRoot, slug)); err != nil {
		return fmt.Errorf("no active change %q", slug)
	}
	quiet, limit := opt.Quiet, opt.Timeout
	if quiet <= 0 {
		quiet = chainQuiet
	}
	if limit <= 0 {
		limit = chainTimeout
	}
	folder := gitToplevel(repoRoot)
	if folder == "" {
		folder = repoRoot
	}
	model, effort := handoffModelEffort(cfg, cfgErr)

	rec, err := readChainRecord(repoRoot, slug)
	if err != nil {
		return err
	}
	if rec != nil && !rec.Stopped && chainNow().Sub(rec.Updated) < chainLive {
		return fmt.Errorf("a chain for %s is running: its record was touched %s ago (%s)", slug, chainNow().Sub(rec.Updated).Round(time.Second), ChainRecordPath(repoRoot, slug))
	}
	switch {
	case opt.Resume && rec == nil:
		return fmt.Errorf("nothing to resume: no chain record for %s; run without --resume", slug)
	case !opt.Resume && rec != nil:
		return fmt.Errorf("an earlier chain for %s left %s: run with --resume to go on, or delete it to start again", slug, ChainRecordPath(repoRoot, slug))
	case rec != nil && rec.Phase == chainAdvancing:
		return fmt.Errorf("the phases of %s are run by `%s change advance --change %s` (%s)", slug, CLIName, slug, ChainRecordPath(repoRoot, slug))
	case rec != nil && rec.Phase == chainValidateLaunching:
		validatePrompt, _ := HandoffPromptFor(slug, HandoffRoleValidate)
		return fmt.Errorf("an earlier chain for %s may have started the validate session without a readable answer: check `orca agent list`; when there is none, start one yourself in %s with this prompt, then delete %s (running the chain again would start a build session):\n%s", slug, rec.Folder, ChainRecordPath(repoRoot, slug), validatePrompt)
	case rec != nil && rec.Phase == chainBuildLaunching:
		return fmt.Errorf("an earlier chain for %s may have launched a build session without a readable answer: check `orca agent list`, then delete %s to start again", slug, ChainRecordPath(repoRoot, slug))
	}

	buildPrompt, err := HandoffPromptFor(slug, HandoffRoleBuild)
	if err != nil {
		return err
	}
	cli, looked := findOrcaCLI()
	if cli == "" {
		return chainNoOrca(fmt.Sprintf("no Orca CLI found (looked for %s)", strings.Join(looked, ", ")), folder, buildPrompt, model, effort)
	}
	if err := orcaReady(cli); err != nil {
		return chainNoOrca(err.Error(), folder, buildPrompt, model, effort)
	}
	own := os.Getenv(orcaSessionEnv)
	if own == "" {
		fmt.Fprintln(out, "chain: this session's id is not known, so it may be counted as a session at work")
	}

	if !opt.Resume {
		// A blocker of the change that has not landed holds the build back. The
		// wait comes before the record exists, so there is nothing to go stale
		// while it lasts, and it does not count against the chain's own limit.
		if _, err := WaitForBlockers(repoRoot, slug, WaitOptions{Timeout: limit}, out); err != nil {
			return err
		}
		// Created before anything is checked or launched, and only when none
		// exists, so that two runs started together cannot both go on.
		rec = &ChainRecord{Slug: slug, Folder: folder, Phase: chainBuildLaunching, Started: chainNow(), Keep: opt.Keep}
		if err := createChainRecord(repoRoot, rec); err != nil {
			return err
		}
		others, err := chainSessions(cli, folder, own)
		if err != nil {
			_ = RemoveChainRecord(repoRoot, slug)
			return err
		}
		for _, o := range others {
			if chainBusy(o) {
				_ = RemoveChainRecord(repoRoot, slug)
				return fmt.Errorf("a session is %s in %s (%q); not starting a second writer", o.State, folder, o.Title)
			}
		}
		id, err := chainStartWorker(repoRoot, cli, rec, own, HandoffRoleBuild, buildPrompt, model, effort, out)
		if err != nil {
			// No watcher runs; the launching phase is what keeps a rerun out.
			rec.Stopped = true
			_ = writeChainRecord(repoRoot, rec)
			return err
		}
		rec.Phase, rec.Build = chainBuilding, id
		if err := writeChainRecord(repoRoot, rec); err != nil {
			return err
		}
	} else {
		// Touched at once, so that a second --resume sees a watcher.
		rec.Stopped = false
		rec.Keep = rec.Keep || opt.Keep
		if err := writeChainRecord(repoRoot, rec); err != nil {
			return err
		}
		fmt.Fprintf(out, "chain: waiting again for %s from the record of %s\n", slug, rec.Started.Format(time.RFC3339))
		// A replacement caller has no Run bound: join the recorded one.
		if rec.Run != "" {
			if _, err := chainOrca(cli, orcaCallTimeout, orcaRunUseArgs(rec.Run)...); err != nil {
				fmt.Fprintf(out, "chain: could not join the run %s: %v\n", rec.Run, err)
			}
		}
	}
	if rec.Phase == chainValidating {
		return chainWaitValidate(repoRoot, cli, rec, own, quiet, limit, out)
	}
	return chainWait(repoRoot, cli, rec, own, quiet, limit, model, effort, out)
}

// chainNoOrca is the answer when no session can be started: the prompt and
// the claude line, and nothing launched.
func chainNoOrca(why, folder, prompt, model, effort string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s; nothing was started. Start the build session yourself in %s with this prompt:\n%s", why, folder, prompt)
	for _, l := range handoffLaunch(folder, prompt, model, effort) {
		if l.Host == "claude" {
			fmt.Fprintf(&b, "\n%s", l.Command)
		}
	}
	return errors.New(b.String())
}

// chainWait polls until the validate session starts or the wait stops.
func chainWait(repoRoot, cli string, rec *ChainRecord, own string, quiet, limit time.Duration, model, effort string, out io.Writer) error {
	slug := rec.Slug
	start := chainNow()
	lastBusy := start
	errs := 0
	for {
		now := chainNow()
		snap := chainSnapshot{Elapsed: now.Sub(start), Quiet: quiet, Timeout: limit}
		sessions, listErr := chainSessions(cli, rec.Folder, own)
		done, total, taskErr := chainTasks(repoRoot, slug)
		if taskErr != nil && chainArchived(repoRoot, slug) {
			// A build session that does the whole change, archive included,
			// leaves nothing to validate; that is not a failed poll.
			chainReport(cli, rec, HandoffRoleBuild)
			if rec.Workers[HandoffRoleBuild] != nil {
				chainReleaseFinished(repoRoot, cli, rec, rec.Workers[HandoffRoleBuild], own, "the build session archived "+slug, out)
			}
			_ = RemoveChainRecord(repoRoot, slug)
			return fmt.Errorf("stopped: the change %s is archived, so the build session finished it and there is no validate session to start; the record is removed", slug)
		}
		if listErr == nil {
			listErr = taskErr
		}
		if listErr != nil {
			errs++
			// What happened meanwhile is unknown: count it as work.
			lastBusy = now
			snap.Errs, snap.LastErr = errs, listErr
		} else {
			errs = 0
			snap.Outcome = chainReport(cli, rec, HandoffRoleBuild)
			sessions = chainOthers(sessions, rec)
			for _, s := range sessions {
				if s.State == "working" {
					lastBusy = now
				}
			}
			snap.Done, snap.Total, snap.Sessions = done, total, sessions
		}
		snap.QuietFor = now.Sub(lastBusy)
		step := chainDecide(snap)
		switch step.Kind {
		case "stop":
			rec.Stopped = true
			if err := writeChainRecord(repoRoot, rec); err != nil {
				return fmt.Errorf("stopped: %s (and the record could not be written: %v)", step.Reason, err)
			}
			return fmt.Errorf("stopped: %s; the record %s is kept", step.Reason, ChainRecordPath(repoRoot, slug))
		case "validate":
			// Every task is ticked: the build work is verified.
			if rec.Workers[HandoffRoleBuild] != nil {
				releaseWorker(cli, rec.Workers[HandoffRoleBuild], own, "chain", rec.Keep, out)
			}
			if err := chainStartValidate(repoRoot, cli, rec, own, model, effort, out); err != nil {
				return err
			}
			if rec.Phase != chainValidating {
				return nil
			}
			return chainWaitValidate(repoRoot, cli, rec, own, quiet, limit, out)
		}
		if err := writeChainRecord(repoRoot, rec); err != nil {
			return err
		}
		chainSleep(chainPoll)
	}
}

// chainArchived reports that change slug is no longer active and sits in the
// archive: its manifest is gone and a dated folder for it is there.
func chainArchived(repoRoot, slug string) bool {
	if _, err := os.Stat(changeFilePath(repoRoot, slug)); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	hits, _ := filepath.Glob(filepath.Join(changesRoot(repoRoot), archiveDirName, "*-"+slug))
	return len(hits) > 0
}

// chainReleaseFinished releases the worker that finished the change only once
// it is merged. Otherwise the chat stays open, and since the chain ends here,
// the line names the step that closes it later.
func chainReleaseFinished(repoRoot, cli string, rec *ChainRecord, w *ChainWorker, own, what string, out io.Writer) {
	if !rec.Keep {
		if err := chainMerged(repoRoot, rec.Slug); err != nil {
			fmt.Fprintf(out, "chain: the chat stays open: %s and %v; the chain is done with it, so close it from that chat (`%s orca close-self --change %s --wait`)\n", what, err, CLIName, rec.Slug)
			return
		}
	}
	releaseWorker(cli, w, own, "chain", rec.Keep, out)
}

// chainWaitValidate waits for the report of the validate worker and releases
// its chat once the change is merged. Every other end leaves it open.
func chainWaitValidate(repoRoot, cli string, rec *ChainRecord, own string, quiet, limit time.Duration, out io.Writer) error {
	slug := rec.Slug
	w := rec.Workers[HandoffRoleValidate]
	start := chainNow()
	lastBusy := start
	errs := 0
	stop := func(reason string) error {
		rec.Stopped = true
		if err := writeChainRecord(repoRoot, rec); err != nil {
			return fmt.Errorf("stopped: %s (and the record could not be written: %v)", reason, err)
		}
		return fmt.Errorf("stopped: %s; the validate chat stays open and the record %s is kept", reason, ChainRecordPath(repoRoot, slug))
	}
	for {
		now := chainNow()
		if outcome := chainReport(cli, rec, HandoffRoleValidate); outcome != "" {
			if outcome == workerFailed {
				return stop("the validate worker reported failed")
			}
			chainReleaseFinished(repoRoot, cli, rec, w, own, "the validate worker reported", out)
			return RemoveChainRecord(repoRoot, slug)
		}
		sessions, err := chainSessions(cli, rec.Folder, own)
		if err != nil {
			errs++
			lastBusy = now
			if errs >= chainMaxErrs {
				return stop(fmt.Sprintf("Orca did not answer %d polls in a row: %v", errs, err))
			}
		} else {
			errs = 0
			if w != nil && w.Session == "" {
				w.Session = orcaWorkerSession(cli, rec.Run, w.Dispatch)
			}
			for _, s := range sessions {
				// Without its id, any session at work here may be the worker.
				if w != nil && w.Session != "" && s.ID != w.Session {
					continue
				}
				switch s.State {
				case "working":
					lastBusy = now
				case "blocked", "waiting":
					return stop(fmt.Sprintf("the session %q is %s and needs a person", s.Title, s.State))
				}
			}
		}
		if now.Sub(lastBusy) >= quiet {
			return stop(fmt.Sprintf("the validate worker has not worked for %s and has not reported", quiet))
		}
		if now.Sub(start) >= limit {
			return stop(fmt.Sprintf("the time limit of %s passed", limit))
		}
		if err := writeChainRecord(repoRoot, rec); err != nil {
			return err
		}
		chainSleep(chainPoll)
	}
}

// chainStartValidate starts the validate session once. It removes the record,
// except for a worker to release later: then the record moves to
// chainValidating.
func chainStartValidate(repoRoot, cli string, rec *ChainRecord, own, model, effort string, out io.Writer) error {
	slug := rec.Slug
	// Not --from-chain: chainStartWorker adds those sentences itself.
	h, err := WriteHandoffRole(repoRoot, slug, own, HandoffRoleValidate, false, false, chainNow())
	// Whatever goes wrong from here, no watcher runs: --resume may go on at
	// once, and the launching phase alone keeps a possible launch from being
	// repeated.
	rec.Stopped = true
	if err != nil {
		_ = writeChainRecord(repoRoot, rec)
		return fmt.Errorf("stopped: writing the validate handoff: %w; the record %s is kept", err, ChainRecordPath(repoRoot, slug))
	}
	rec.Phase = chainValidateLaunching
	if err := writeChainRecord(repoRoot, rec); err != nil {
		return err
	}
	id, err := chainStartWorker(repoRoot, cli, rec, own, HandoffRoleValidate, h.Prompt, model, effort, out)
	if err != nil {
		_ = writeChainRecord(repoRoot, rec)
		return fmt.Errorf("stopped: %w; the record %s is kept", err, ChainRecordPath(repoRoot, slug))
	}
	fmt.Fprintf(out, "chain: done: the validate session %s started for %s\n", orElse(id, "(no id)"), slug)
	if rec.Workers[HandoffRoleValidate] != nil && !rec.Keep {
		rec.Phase, rec.Stopped = chainValidating, false
		return writeChainRecord(repoRoot, rec)
	}
	if rec.Keep && rec.Workers[HandoffRoleValidate] != nil {
		fmt.Fprintln(out, "chain: the chat stays open: --keep was given")
	}
	if err := RemoveChainRecord(repoRoot, slug); err != nil {
		fmt.Fprintf(out, "chain: could not remove the record: %v\n", err)
	}
	return nil
}
