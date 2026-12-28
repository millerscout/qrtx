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
}

// ChainOptions are the flags of `change chain`.
type ChainOptions struct {
	Slug   string
	Resume bool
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
	for _, o := range s.Sessions {
		if o.State == "blocked" || o.State == "waiting" {
			return chainStep{"stop", fmt.Sprintf("the session %q is %s and needs a person", o.Title, o.State)}
		}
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

// orcaLaunchAnswer reads what `agent launch` answered; ok is false when it
// reports no session.
func orcaLaunchAnswer(raw json.RawMessage) (id, kind string, ok bool) {
	var got struct {
		Outcome struct {
			Kind      string `json:"kind"`
			SessionID string `json:"sessionId"`
		} `json:"outcome"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return "", "", false
	}
	kind = got.Outcome.Kind
	return got.Outcome.SessionID, kind, kind == "structured" || kind == "terminal"
}

// chainStartSession launches a Claude chat in folder once, checks the answer
// and names the chat when it can. A launch is never repeated. tag starts each
// line it prints.
func chainStartSession(cli, folder, prompt, model, effort, slug, role, tag string, out io.Writer) (string, error) {
	const check = "the session may have started: check `orca agent list` before running this again"
	raw, err := chainOrca(cli, orcaLaunchTimeout, orcaLaunchArgs(folder, prompt, model, effort)...)
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, check)
	}
	id, kind, ok := orcaLaunchAnswer(raw)
	if !ok {
		return "", fmt.Errorf("orca agent launch: the answer reports no session: %s\n%s", raw, check)
	}
	fmt.Fprintf(out, "%s: started the %s session %s\n", tag, role, orElse(id, "(no id)"))
	if kind != "structured" || id == "" {
		fmt.Fprintf(out, "%s: not renaming the %s session: the rename takes a chat session id and this one is a %s with no usable id\n", tag, role, kind)
		return id, nil
	}
	if _, err := chainOrca(cli, orcaCallTimeout, "chat", "rename", "--session", id, "--name", slug+" · "+role); err != nil {
		fmt.Fprintf(out, "%s: could not rename the %s session: %v\n", tag, role, err)
	} else {
		fmt.Fprintf(out, "%s: named it %s · %s\n", tag, slug, role)
	}
	return id, nil
}

func orElse(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

// RunChain starts the build session of change opt.Slug in this checkout, waits
// until its tasks are done and no other session is at work, and starts the
// validate session. It returns nil only when the validate session started; any
// stop is an error that says why and what to do. It closes no session.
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
		// Created before anything is checked or launched, and only when none
		// exists, so that two runs started together cannot both go on.
		rec = &ChainRecord{Slug: slug, Folder: folder, Phase: chainBuildLaunching, Started: chainNow()}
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
		id, err := chainStartSession(cli, folder, buildPrompt, model, effort, slug, HandoffRoleBuild, "chain", out)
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
		if err := writeChainRecord(repoRoot, rec); err != nil {
			return err
		}
		fmt.Fprintf(out, "chain: waiting again for %s from the record of %s\n", slug, rec.Started.Format(time.RFC3339))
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
			return chainStartValidate(repoRoot, cli, rec, own, model, effort, out)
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

// chainStartValidate starts the validate session once and removes the record.
func chainStartValidate(repoRoot, cli string, rec *ChainRecord, own, model, effort string, out io.Writer) error {
	slug := rec.Slug
	h, err := WriteHandoffRole(repoRoot, slug, own, HandoffRoleValidate, false, chainNow())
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
	id, err := chainStartSession(cli, rec.Folder, h.Prompt, model, effort, slug, HandoffRoleValidate, "chain", out)
	if err != nil {
		return fmt.Errorf("stopped: %w; the record %s is kept", err, ChainRecordPath(repoRoot, slug))
	}
	if err := RemoveChainRecord(repoRoot, slug); err != nil {
		fmt.Fprintf(out, "chain: could not remove the record: %v\n", err)
	}
	fmt.Fprintf(out, "chain: done: the validate session %s started for %s\n", orElse(id, "(no id)"), slug)
	return nil
}
