package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const (
	daemonLockName = "daemon.lock"
	daemonInfoFile = "daemon.json"
	daemonStopFile = "stop"
	daemonGuard    = "daemon.guard"
	syncLogFile    = "sync.log"
)

// NoDaemon is set by --no-daemon; with it (or CI, or QRTX_NO_DAEMON=1) no
// command starts the sync daemon.
var NoDaemon bool

func daemonDisabled() bool {
	return NoDaemon || os.Getenv("CI") != "" || os.Getenv("QRTX_NO_DAEMON") == "1"
}

// daemonRunning reports whether a process holds daemon.lock in dir.
func daemonRunning(dir string) bool {
	// The probe takes daemon.lock for a moment. The guard keeps a daemon that
	// is starting from reading that as another daemon and leaving.
	release, err := lockFile(filepath.Join(dir, daemonGuard))
	if err != nil {
		return false
	}
	defer release()
	unlock, ok, err := tryLockFile(filepath.Join(dir, daemonLockName))
	if err != nil {
		return false
	}
	if ok {
		unlock()
		return false
	}
	return true
}

// DaemonCommand returns the program and arguments that start the daemon.
// Hosts that embed qrtx under another binary may replace it.
var DaemonCommand = func() (string, []string, error) {
	exe, err := os.Executable()
	return exe, []string{"sync", "serve"}, err
}

// ensureDaemonLocked starts the daemon when none runs. The caller holds the
// sync lock, which the daemon also holds while it decides to exit, so a
// heartbeat never sees a daemon that is about to leave.
func ensureDaemonLocked(repoRoot, dir string) (bool, error) {
	if daemonDisabled() || daemonRunning(dir) {
		return false, nil
	}
	prog, args, err := DaemonCommand()
	if err != nil {
		return false, err
	}
	logf, err := openSyncLog(dir)
	if err != nil {
		return false, err
	}
	defer logf.Close()
	cmd := exec.Command(prog, args...)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), EnvRepo+"="+repoRoot)
	cmd.Stdout, cmd.Stderr = logf, logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return false, err
	}
	_ = cmd.Process.Release()
	return true, nil
}

func openSyncLog(dir string) (*os.File, error) {
	path := filepath.Join(dir, syncLogFile)
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// DaemonInfo is daemon.json.
type DaemonInfo struct {
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	Root    string    `json:"root"`
}

// daemonHooks lets the watch and poll phases plug into the tick; tests and
// later code may extend it.
type daemonWork func(root string, logw io.Writer)

var daemonRootWork []daemonWork

// daemonSlowWork is per-root work that may wait on a remote for minutes. It
// runs in its own goroutine, so the outbox, watch and poll keep their tick.
var daemonSlowWork []daemonWork

// RunDaemon is `qrtx sync serve`. It returns at once when another daemon
// holds the lock. While a lease is live it expires leases every tick and, in
// a goroutine that never blocks expiry, drains each live root's outbox and
// runs the registered per-root work. With no live lease (or a stop request)
// it drains once more and, under the sync lock, releases its lock and exits.
func RunDaemon(repoRoot string, logw io.Writer) error {
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		return err
	}
	lockPath := filepath.Join(dir, daemonLockName)
	release, err := lockFile(filepath.Join(dir, daemonGuard))
	if err != nil {
		return err
	}
	unlock, ok, err := tryLockFile(lockPath)
	release()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	released := false
	defer func() {
		if !released {
			unlock()
		}
	}()
	logf := func(format string, a ...any) {
		fmt.Fprintf(logw, "%s pid %d: %s\n", time.Now().UTC().Format(time.RFC3339), os.Getpid(), fmt.Sprintf(format, a...))
	}
	_ = os.Remove(filepath.Join(dir, daemonStopFile))
	info, _ := json.Marshal(DaemonInfo{PID: os.Getpid(), Started: time.Now().UTC(), Root: canonicalRoot(repoRoot)})
	_ = os.WriteFile(filepath.Join(dir, daemonInfoFile), info, 0o644)
	set := loadSyncSettings(repoRoot)
	logf("started (tick %s, interval %s)", set.Tick, set.Interval)
	_ = withSyncDir(repoRoot, dir, time.Now(), 0, func(tx *syncTx) error { return trimEventsLocked(tx.dir, tx.now) })

	var busy, slowBusy int32
	working := func() bool { return atomic.LoadInt32(&busy) == 1 || atomic.LoadInt32(&slowBusy) == 1 }
	stopRequested := func() bool {
		_, err := os.Stat(filepath.Join(dir, daemonStopFile))
		return err == nil
	}
	// A pass starts no further step once a stop is requested: StopDaemon
	// waits only a few seconds, and each step starts several git processes.
	runRoots := func(roots []string) {
		for _, r := range roots {
			if stopRequested() {
				return
			}
			if !rootExists(r) {
				continue
			}
			drainRoot(r, logf)
			for _, w := range daemonRootWork {
				if stopRequested() {
					return
				}
				w(r, logw)
			}
		}
	}
	runSlow := func(roots []string) {
		for _, r := range roots {
			for _, w := range daemonSlowWork {
				if stopRequested() {
					return
				}
				if rootExists(r) {
					w(r, logw)
				}
			}
		}
	}
	var known []string
	for {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			logf("exiting: state directory %s is gone", dir)
			return nil
		}
		refreshLock(lockPath)
		stop := stopRequested()
		var roots []string
		err := withSyncDir(repoRoot, dir, time.Now(), 0, func(tx *syncTx) error {
			roots = liveRoots(tx)
			return nil
		})
		if err != nil {
			// Not an exit decision: retry after one tick's sleep.
			logf("tick: %v", err)
			if !stop { // a stop request must reach the exit branch
				sleepUnlessStopped(dir, set.Tick)
				continue
			}
		}
		if len(roots) > 0 {
			known = roots
		}
		if stop || len(roots) == 0 {
			if stop && working() {
				logf("stop requested: waiting for the running step")
			}
			for i := 0; i < 600 && working(); i++ {
				time.Sleep(50 * time.Millisecond)
			}
			for _, r := range known {
				if !rootExists(r) {
					continue
				}
				drainRoot(r, logf)
			}
			exit := false
			exitErr := withSyncDir(repoRoot, dir, time.Now(), 0, func(tx *syncTx) error {
				if !stop && len(liveRoots(tx)) > 0 {
					return nil // a heartbeat arrived meanwhile: keep serving
				}
				exit = true
				_ = os.Remove(filepath.Join(dir, daemonInfoFile))
				_ = os.Remove(filepath.Join(dir, daemonStopFile))
				unlock()
				released = true
				return nil
			})
			if exit {
				if stop {
					logf("exiting: stop requested")
				} else {
					logf("exiting: no live sessions")
				}
				return nil
			}
			if exitErr != nil && stop {
				// A stop request must end the daemon even when the state is
				// unreadable.
				logf("exit check: %v", exitErr)
				_ = os.Remove(filepath.Join(dir, daemonInfoFile))
				_ = os.Remove(filepath.Join(dir, daemonStopFile))
				unlock()
				released = true
				logf("exiting: stop requested")
				return nil
			}
			if exitErr != nil {
				// A plain sleep: sleepUnlessStopped returns at once while a
				// stop file exists, which would spin on a failing state.
				logf("exit check: %v", exitErr)
				time.Sleep(set.Tick)
			}
			continue
		}
		if atomic.CompareAndSwapInt32(&busy, 0, 1) {
			go func(rs []string) {
				defer atomic.StoreInt32(&busy, 0)
				runRoots(rs)
			}(roots)
		}
		if atomic.CompareAndSwapInt32(&slowBusy, 0, 1) {
			go func(rs []string) {
				defer atomic.StoreInt32(&slowBusy, 0)
				runSlow(rs)
			}(roots)
		}
		sleepUnlessStopped(dir, set.Tick)
	}
}

// sleepUnlessStopped waits for d, waking early when a stop is requested.
func sleepUnlessStopped(dir string, d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(dir, daemonStopFile)); err == nil {
			return
		}
		step := 200 * time.Millisecond
		if rem := time.Until(deadline); rem < step {
			step = rem
		}
		time.Sleep(step)
	}
}

// rootExists reports whether a live root is still a directory; a removed
// worktree is skipped, never recreated.
func rootExists(root string) bool {
	fi, err := os.Stat(root)
	return err == nil && fi.IsDir()
}

func liveRoots(tx *syncTx) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range tx.state.Sessions {
		if s.LeaseUntil.After(tx.now) && !seen[s.Root] {
			seen[s.Root] = true
			out = append(out, s.Root)
		}
	}
	return out
}

func drainRoot(root string, logf func(string, ...any)) {
	if _, err := os.Stat(outboxPath(root)); err != nil {
		return
	}
	t, err := OpenTracker(root)
	if err != nil {
		logf("drain %s: %v", root, err)
		return
	}
	rep := DrainOutbox(root, t)
	if rep.Sent > 0 || len(rep.Warnings) > 0 {
		logf("drain %s: sent %d, pending %d %v", root, rep.Sent, rep.Pending, rep.Warnings)
	}
}

// StopDaemon asks a running daemon to exit and waits up to wait for it.
// It returns false when no daemon was running.
func StopDaemon(repoRoot string, wait time.Duration) (bool, error) {
	dir, _ := trackerStateDir(repoRoot)
	if _, err := os.Stat(dir); err != nil || !daemonRunning(dir) {
		return false, nil
	}
	if err := os.WriteFile(filepath.Join(dir, daemonStopFile), nil, 0o644); err != nil {
		return true, err
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if !daemonRunning(dir) {
			return true, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true, fmt.Errorf("sync daemon did not stop within %s", wait)
}

// ScopedClaim is one claim of this project's sync scope and whether its
// session's lease is live.
type ScopedClaim struct {
	Key     string
	Session string
	Live    bool
}

// ReadScopedClaims lists the claims made in repoRoot's sync scope, from any
// worktree of the project, without changing or creating anything. Where sync
// never ran it returns none.
func ReadScopedClaims(repoRoot string, now time.Time) ([]ScopedClaim, error) {
	dir, _ := trackerStateDir(repoRoot)
	raw, err := os.ReadFile(filepath.Join(dir, syncStateFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := newSyncState()
	if err := json.Unmarshal(raw, s); err != nil {
		return nil, err
	}
	s.fill()
	live := func(id string) bool {
		ss, ok := s.Sessions[id]
		return ok && ss.LeaseUntil.After(now)
	}
	rekeyClaims(s.Claims, live, scopeFromFiles)
	prefix := syncScope(repoRoot) + "|"
	var out []ScopedClaim
	for k, c := range s.Claims {
		if strings.HasPrefix(k, prefix) {
			out = append(out, ScopedClaim{Key: c.Key, Session: c.Session, Live: live(c.Session)})
		}
	}
	return out, nil
}

// SyncStatus is `qrtx sync status --json`.
type SyncStatus struct {
	Enabled  bool                `json:"enabled"`
	Daemon   *DaemonInfo         `json:"daemon"`
	Sessions []SyncSessionStatus `json:"sessions"`
	Claims   []syncClaim         `json:"claims"`
	Outbox   int                 `json:"outbox"`
	LastPoll map[string]string   `json:"last_poll"`
}

// SyncSessionStatus is one session in SyncStatus.
type SyncSessionStatus struct {
	ID         string    `json:"id"`
	Live       bool      `json:"live"`
	LeaseUntil time.Time `json:"lease_until"`
	Worktree   string    `json:"worktree,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	// Unattributed says the session gave no id (see ResolveSession).
	Unattributed bool `json:"unattributed,omitempty"`
}

// ReadSyncStatus reads the state without changing it (expired sessions are
// listed with live false) and creates nothing. Where sync never ran, Enabled
// is false and the daemon and outbox are still reported.
func ReadSyncStatus(repoRoot string, now time.Time) (SyncStatus, error) {
	st := SyncStatus{Sessions: []SyncSessionStatus{}, Claims: []syncClaim{}, LastPoll: map[string]string{}}
	dir, _ := trackerStateDir(repoRoot)
	s := newSyncState()
	raw, err := os.ReadFile(filepath.Join(dir, syncStateFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, s); err != nil {
			return st, err
		}
		s.fill()
		st.Enabled = true
	case !os.IsNotExist(err):
		return st, err
	}
	// Probing creates the lock files, so without state probe only where a
	// daemon has left its lock.
	_, lockErr := os.Stat(filepath.Join(dir, daemonLockName))
	if (st.Enabled || lockErr == nil) && daemonRunning(dir) {
		var info DaemonInfo
		if b, err := os.ReadFile(filepath.Join(dir, daemonInfoFile)); err == nil && json.Unmarshal(b, &info) == nil {
			st.Daemon = &info
		} else {
			st.Daemon = &DaemonInfo{}
		}
	}
	live := func(id string) bool {
		ss, ok := s.Sessions[id]
		return ok && ss.LeaseUntil.After(now)
	}
	// Claims under old keys are listed once, as the next locked load will
	// keep them. It runs no git (see scopeFromFiles).
	rekeyClaims(s.Claims, live, scopeFromFiles)
	for id, ss := range s.Sessions {
		st.Sessions = append(st.Sessions, SyncSessionStatus{ID: id, Live: live(id), LeaseUntil: ss.LeaseUntil, Worktree: ss.Worktree, Branch: ss.Branch, Unattributed: ss.Unattributed})
	}
	for _, c := range s.Claims {
		st.Claims = append(st.Claims, *c)
	}
	for k, v := range s.LastPoll {
		st.LastPoll[k] = v.UTC().Format(time.RFC3339)
	}
	if list, err := ListOutbox(repoRoot); err == nil {
		st.Outbox = len(list)
	}
	return st, nil
}
