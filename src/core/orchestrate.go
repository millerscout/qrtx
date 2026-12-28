package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// The orchestrator schedules whole-change sessions in Orca. Its run lives in
// orchestrate-run.json in the state folder, shared by every worktree, so a new
// orchestrator session goes on where the last one stopped. Unstable until v1.

const (
	OrchestrateRunFile  = "orchestrate-run.json"
	orchestrateLockName = "orchestrate.lock"
)

// The levels of a run.
const (
	OrchestrateAsk  = "ask"
	OrchestrateAuto = "auto"
	OrchestrateStop = "stop"
)

// The states of a launch record.
const (
	// launchLaunching and launchUnknown both mean a session may run: neither is
	// ever repeated.
	launchLaunching = "launching"
	launchStarted   = "started"
	launchUnknown   = "unknown"
	launchRefused   = "refused"
)

// OrchestrateRecord is one launch, or the last refused one of a change and
// role.
type OrchestrateRecord struct {
	Change   string    `json:"change"`
	Role     string    `json:"role"`
	Session  string    `json:"session,omitempty"`
	Approved bool      `json:"approved"`
	State    string    `json:"state"`
	Reason   string    `json:"reason,omitempty"`
	At       time.Time `json:"at"`
}

// OrchestrateRun is orchestrate-run.json.
type OrchestrateRun struct {
	Level string `json:"level"`
	Cap   int    `json:"cap,omitempty"`
	// Used counts the launches since the last `level auto`, started or unknown.
	Used     int                 `json:"used"`
	Launches []OrchestrateRecord `json:"launches,omitempty"`
	// Seq is the last event `wait` has returned or passed over.
	Seq int64 `json:"seq"`
	// ChangeSeq is the same for `wait --change`, which leaves the events of the
	// other changes to be returned.
	ChangeSeq map[string]int64 `json:"change_seq,omitempty"`
}

// RequireOrchestrator refuses every orchestrate command while the key is off.
func RequireOrchestrator(repoRoot string) error {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return err
	}
	if !cfg.Orchestrator() {
		return fmt.Errorf("orchestrator is not on in %s: run `%s config set orchestrator on` to use it", RepoConfigFile, CLIName)
	}
	return nil
}

func orchestrateRunPath(repoRoot string) string {
	return filepath.Join(StateDir(repoRoot), OrchestrateRunFile)
}

// ReadOrchestrateRun reads the run, without creating one. With no file it is a
// new run in the ask level.
func ReadOrchestrateRun(repoRoot string) (OrchestrateRun, error) {
	run := OrchestrateRun{Level: OrchestrateAsk}
	b, err := os.ReadFile(orchestrateRunPath(repoRoot))
	if errors.Is(err, fs.ErrNotExist) {
		return run, nil
	}
	if err != nil {
		return run, err
	}
	if err := json.Unmarshal(b, &run); err != nil {
		return run, fmt.Errorf("%s is unreadable: %w; delete it to start a new run", orchestrateRunPath(repoRoot), err)
	}
	return run, nil
}

// updateOrchestrateRun lets fn change the run under its lock and writes it. An
// error from fn writes nothing. A new run starts after the events already
// logged.
func updateOrchestrateRun(repoRoot string, fn func(*OrchestrateRun) error) (OrchestrateRun, error) {
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		return OrchestrateRun{}, err
	}
	unlock, err := lockFile(filepath.Join(dir, orchestrateLockName))
	if err != nil {
		return OrchestrateRun{}, err
	}
	defer unlock()
	run, err := ReadOrchestrateRun(repoRoot)
	if err != nil {
		return run, err
	}
	if _, err := os.Stat(orchestrateRunPath(repoRoot)); errors.Is(err, fs.ErrNotExist) {
		if run.Seq, err = lastEventSeq(dir); err != nil {
			return run, err
		}
	}
	if err := fn(&run); err != nil {
		return run, err
	}
	b, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return run, err
	}
	return run, writeFileAtomic(orchestrateRunPath(repoRoot), append(b, '\n'))
}

// SetOrchestrateLevel changes the level and nothing else, but that `auto`
// starts its count again. cap is for auto only.
func SetOrchestrateLevel(repoRoot, level string, cap int) (OrchestrateRun, error) {
	if err := RequireOrchestrator(repoRoot); err != nil {
		return OrchestrateRun{}, err
	}
	switch level {
	case OrchestrateAuto:
		if cap <= 0 {
			return OrchestrateRun{}, fmt.Errorf("level auto needs --cap N, a whole number above 0")
		}
	case OrchestrateAsk, OrchestrateStop:
		if cap != 0 {
			return OrchestrateRun{}, fmt.Errorf("--cap goes with level auto only")
		}
	default:
		return OrchestrateRun{}, fmt.Errorf("unknown level %q; pass ask, auto or stop", level)
	}
	return updateOrchestrateRun(repoRoot, func(r *OrchestrateRun) error {
		r.Level, r.Cap = level, cap
		if level == OrchestrateAuto {
			r.Used = 0
		}
		return nil
	})
}
