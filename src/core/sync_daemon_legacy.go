package qrtx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Replacing a daemon from before daemon.json carried proto: such a daemon
// cannot replace itself, so a heartbeat or claim does it.

const (
	daemonReplacedFile = "daemon.replaced"
	// envReplaces marks a successor started while the old daemon still runs:
	// it waits for that one to leave.
	envReplaces = "QRTX_DAEMON_REPLACES"
)

var (
	// daemonLegacyWait is how long a successor waits for the old daemon;
	// tests shorten it.
	daemonLegacyWait = 2 * time.Minute
	// daemonAskAgain is how old a request must be before the same old daemon
	// is asked to leave again.
	daemonAskAgain = 2 * time.Minute
)

// daemonReplaced is daemon.replaced: a note about one request to leave.
type daemonReplaced struct {
	// The daemon that was asked.
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	// The program that asked.
	Exe     string    `json:"exe"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
	At      time.Time `json:"at"`
}

// readDaemonReplaced reads daemon.replaced. exists is false only when there is
// none; err is set when there is one that cannot be read.
func readDaemonReplaced(dir string) (rec daemonReplaced, exists bool, err error) {
	b, err := os.ReadFile(filepath.Join(dir, daemonReplacedFile))
	if os.IsNotExist(err) {
		return rec, false, nil
	}
	if err != nil {
		return rec, true, err
	}
	err = json.Unmarshal(b, &rec)
	return rec, true, err
}

func (r daemonReplaced) asked(info DaemonInfo) bool {
	return r.PID == info.PID && r.Started.Equal(info.Started)
}

// mayAsk applies the two rules for an existing record.
func (r daemonReplaced) mayAsk(next daemonReplaced) bool {
	if r.PID == next.PID && r.Started.Equal(next.Started) {
		return next.At.Sub(r.At) > daemonAskAgain
	}
	return r.Exe != next.Exe || r.Size != next.Size || !r.ModTime.Equal(next.ModTime)
}

// removeDaemonReplaced cancels a waiting successor. The guard keeps it from
// taking the lock between reading the record and its removal.
func removeDaemonReplaced(dir string) {
	path := filepath.Join(dir, daemonReplacedFile)
	if _, err := os.Stat(path); err != nil {
		return
	}
	if release, err := lockFile(filepath.Join(dir, daemonGuard)); err == nil {
		defer release()
	}
	_ = os.Remove(path)
}

// replaceOldDaemon asks a running daemon without proto to leave, after
// starting a successor that waits for it. It never waits itself: the caller
// holds the sync lock, which the old daemon needs to leave. The caller has
// seen a daemon running.
//
// A failure goes to sync.log and not to the caller: the old daemon still
// serves, and an error would drop the heartbeat's or claim's own change.
func replaceOldDaemon(repoRoot, dir string) (bool, error) {
	started, err := startReplacement(repoRoot, dir)
	if err != nil {
		if logw, logErr := openSyncLog(dir); logErr == nil {
			defer logw.Close()
			fmt.Fprintf(logw, "%s pid %d: replacing the old daemon: %v\n", time.Now().UTC().Format(time.RFC3339), os.Getpid(), err)
		}
	}
	return started, nil
}

// startReplacement does the work of replaceOldDaemon. started is true once the
// successor runs, also when the stop file could not be written after it.
func startReplacement(repoRoot, dir string) (started bool, err error) {
	info, exists, err := readDaemonInfo(dir)
	if !exists || err != nil || info.Proto != 0 || info.PID == 0 {
		return false, nil // a new daemon, or one nothing is known about
	}
	prog, args, err := DaemonCommand()
	if err != nil {
		return false, err
	}
	next := daemonReplaced{PID: info.PID, Started: info.Started, Exe: prog, At: time.Now().UTC()}
	if stamp, ok := stampFile(prog); ok {
		next.Size, next.ModTime = stamp.size, stamp.mod
	}
	if rec, exists, err := readDaemonReplaced(dir); exists && err == nil && !rec.mayAsk(next) {
		return false, nil
	}
	b, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	record := filepath.Join(dir, daemonReplacedFile)
	if err := writeFileRename(record, b); err != nil {
		return false, err
	}
	if err := startDaemonProcess(repoRoot, dir, prog, args, envSuccessor+"=1", envReplaces+"=1"); err != nil {
		_ = os.Remove(record)
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, daemonStopFile), nil, 0o644); err != nil {
		return true, err
	}
	return true, nil
}

// waitForOldDaemon takes daemon.lock once the daemon of daemon.replaced has
// left. It gives up when the request was cancelled, when a new daemon runs, or
// after daemonLegacyWait.
func waitForOldDaemon(dir string, info DaemonInfo, logf func(string, ...any)) (func(), bool, error) {
	deadline := time.Now().Add(daemonLegacyWait)
	for {
		cancelled := false
		info.Started = time.Now().UTC()
		unlock, ok, err := takeDaemonLock(dir, info, true, logf, func() bool {
			rec, exists, err := readDaemonReplaced(dir)
			if !exists {
				cancelled = true
				return false
			}
			cur, has, curErr := readDaemonInfo(dir)
			// While daemon.json names the old daemon it lives, even when its
			// lock looks stale (Windows takes over an unrefreshed one).
			return err == nil && curErr == nil && !(has && rec.asked(cur))
		})
		if err != nil || ok || cancelled {
			return unlock, ok, err
		}
		if cur, has, err := readDaemonInfo(dir); has && err == nil && cur.Proto > 0 && daemonRunning(dir) {
			return nil, false, nil
		}
		if time.Now().After(deadline) {
			logf("the old daemon still runs after %s: leaving it to the next heartbeat or claim", daemonLegacyWait)
			return nil, false, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}
