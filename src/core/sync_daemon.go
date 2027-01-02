package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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
	if daemonDisabled() {
		return false, nil
	}
	if daemonRunning(dir) {
		return replaceOldDaemon(repoRoot, dir)
	}
	prog, args, err := DaemonCommand()
	if err != nil {
		return false, err
	}
	if err := startDaemonProcess(repoRoot, dir, prog, args); err != nil {
		return false, err
	}
	return true, nil
}

// envSuccessor marks a daemon started to take another one's place: it keeps a
// stop file that is already there.
const envSuccessor = "QRTX_DAEMON_SUCCESSOR"

// startDaemonProcess starts a detached daemon for repoRoot, logging to dir's
// sync.log. Tests replace it.
var startDaemonProcess = func(repoRoot, dir, prog string, args []string, extraEnv ...string) error {
	logf, err := openSyncLog(dir)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(prog, args...)
	cmd.Dir = repoRoot
	cmd.Env = append(append(os.Environ(), EnvRepo+"="+repoRoot), extraEnv...)
	cmd.Stdout, cmd.Stderr = logf, logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func openSyncLog(dir string) (*os.File, error) {
	path := filepath.Join(dir, syncLogFile)
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// daemonProto is written to every daemon.json. A daemon from before it wrote
// no proto, which is how one is recognised.
const daemonProto = 1

const unknownVersion = "unknown"

// DaemonInfo is daemon.json.
type DaemonInfo struct {
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	Root    string    `json:"root"`
	Proto   int       `json:"proto"`
	Version string    `json:"version"`
	Exe     string    `json:"exe"`
}

// readDaemonInfo reads daemon.json. exists is false only when there is none;
// err is set when there is one that cannot be read.
func readDaemonInfo(dir string) (info DaemonInfo, exists bool, err error) {
	b, err := os.ReadFile(filepath.Join(dir, daemonInfoFile))
	if os.IsNotExist(err) {
		return info, false, nil
	}
	if err != nil {
		return info, true, err
	}
	err = json.Unmarshal(b, &info)
	return info, true, err
}

// writeFileRename replaces path in one step, so no reader sees half a file.
func writeFileRename(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// takeDaemonLock tries daemon.lock once, if allow (nil: always) says so under
// the same hold of daemon.guard. When it gets it, it replaces the files a
// former daemon left, so whoever sees this daemon running sees its own
// daemon.json or none.
func takeDaemonLock(dir string, info DaemonInfo, keepStop bool, logf func(string, ...any), allow func() bool) (func(), bool, error) {
	release, err := lockFile(filepath.Join(dir, daemonGuard))
	if err != nil {
		return nil, false, err
	}
	defer release()
	if allow != nil && !allow() {
		return nil, false, nil
	}
	unlock, ok, err := tryLockFile(filepath.Join(dir, daemonLockName))
	if err != nil || !ok {
		return nil, false, err
	}
	if !keepStop {
		_ = os.Remove(filepath.Join(dir, daemonStopFile))
	}
	_ = os.Remove(filepath.Join(dir, daemonReplacedFile))
	_ = os.Remove(filepath.Join(dir, daemonInfoFile))
	b, err := json.Marshal(info)
	if err == nil {
		err = writeFileRename(filepath.Join(dir, daemonInfoFile), b)
	}
	if err != nil {
		logf("write %s: %v", daemonInfoFile, err)
	}
	return unlock, true, nil
}

// daemonHooks lets the watch and poll phases plug into the tick; tests and
// later code may extend it.
type daemonWork func(root string, logw io.Writer)

var daemonRootWork []daemonWork

// daemonScopeWork is work that covers a whole project at once: a pass runs it
// for one live root of each sync scope, before that root's daemonRootWork.
var daemonScopeWork []daemonWork

// daemonSlowWork is per-root work that may wait on a remote for minutes. It
// runs in its own goroutine, so the outbox, watch and poll keep their tick.
var daemonSlowWork []daemonWork

// daemonWakeEvery is the longest the daemon sleeps, however long its tick is:
// each wake reads the ticks again and refreshes the lock. Tests shorten it.
var daemonWakeEvery = 5 * time.Second

// daemonTicks is the last good sync.tick of each live root.
type daemonTicks map[string]time.Duration

// smallest reads the ticks of roots again and returns the smallest over those
// on disk, or present when none is usable. Roots not in roots are forgotten.
func (t daemonTicks) smallest(roots []string, present time.Duration) time.Duration {
	if len(roots) == 0 {
		return present
	}
	live := map[string]bool{}
	var out time.Duration
	for _, r := range roots {
		live[r] = true
		if !rootExists(r) {
			continue
		}
		if d, ok := readSyncTick(r); ok {
			t[r] = d
		}
		if d, ok := t[r]; ok && (out == 0 || d < out) {
			out = d
		}
	}
	for r := range t {
		if !live[r] {
			delete(t, r)
		}
	}
	if out == 0 {
		return present
	}
	return out
}

// RunDaemon is `qrtx sync serve`. It returns at once when another daemon
// holds the lock. While a lease is live it expires leases every tick and, in
// a goroutine that never blocks expiry, drains each live root's outbox and
// runs the registered per-root work. With no live lease (or a stop request)
// it drains once more and, under the sync lock, releases its lock and exits.
func RunDaemon(repoRoot string, logw io.Writer) error {
	// Cleared at once: nothing this daemon starts is a successor.
	successor := os.Getenv(envSuccessor) == "1"
	replaces := os.Getenv(envReplaces) == "1"
	_ = os.Unsetenv(envSuccessor)
	_ = os.Unsetenv(envReplaces)
	return runDaemon(repoRoot, logw, successor, replaces)
}

// runDaemon is RunDaemon for a process started as a successor, or not.
// replaces says an old daemon still runs and is to be waited for.
func runDaemon(repoRoot string, logw io.Writer, successor, replaces bool) error {
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		return err
	}
	lockPath := filepath.Join(dir, daemonLockName)
	logf := func(format string, a ...any) {
		fmt.Fprintf(logw, "%s pid %d: %s\n", time.Now().UTC().Format(time.RFC3339), os.Getpid(), fmt.Sprintf(format, a...))
	}
	// Read once: after a replacement the system's answer for the running
	// program differs from one system to the next.
	prog, args, progErr := DaemonCommand()
	if progErr != nil {
		prog = ""
	}
	repl := &replacement{watch: newProgramWatch(prog, args), dir: dir, wake: make(chan struct{}, 1)}
	defer repl.stop()
	version := currentVersion()
	if version == "" {
		version = unknownVersion
	}
	info := DaemonInfo{PID: os.Getpid(), Started: time.Now().UTC(), Root: canonicalRoot(repoRoot), Proto: daemonProto, Version: version, Exe: prog}
	var unlock func()
	var ok bool
	if replaces {
		unlock, ok, err = waitForOldDaemon(dir, info, logf)
	} else {
		unlock, ok, err = takeDaemonLock(dir, info, successor, logf, nil)
	}
	if err != nil || !ok {
		return err
	}
	released := false
	defer func() {
		if !released {
			unlock()
		}
	}()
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
		halt := func() bool { return stopRequested() || repl.pending.Load() }
		covered := map[string]bool{}
		for _, r := range roots {
			if halt() {
				return
			}
			if !rootExists(r) {
				continue
			}
			drainRoot(r, logf)
			work := daemonRootWork
			// With the state directory: a worktree that lost its .git has the
			// scope of the project it left, but not its state.
			stateDir, _ := trackerStateDir(r)
			if scope := canonicalRoot(stateDir) + "|" + syncScope(r); !covered[scope] {
				covered[scope] = true
				work = append(append([]daemonWork(nil), daemonScopeWork...), work...)
			}
			for _, w := range work {
				if halt() {
					return
				}
				w(r, logw)
			}
		}
	}
	runSlow := func(roots []string) {
		for _, r := range roots {
			for _, w := range daemonSlowWork {
				if stopRequested() || repl.waiting.Load() {
					return
				}
				if rootExists(r) {
					w(r, logw)
				}
			}
		}
	}
	// successorRoot picks, in sorted order, a root a successor can start in.
	successorRoot := func(roots []string) string {
		sort.Strings(roots)
		for _, r := range roots {
			if !rootExists(r) {
				continue
			}
			if d, _ := trackerStateDir(r); canonicalRoot(d) == canonicalRoot(dir) {
				return r
			}
		}
		return ""
	}
	// handOver releases the lock and starts the successor, under the sync
	// lock. gone reports that this daemon must leave.
	handOver := func() (gone bool) {
		lockErr := withSyncDir(repoRoot, dir, time.Now(), 0, func(tx *syncTx) error {
			if stopRequested() {
				return nil // the next turn takes the exit branch
			}
			root := successorRoot(liveRoots(tx))
			if root == "" {
				repl.release()
				return nil
			}
			next, _ := readBinVersion(prog)
			if next == "" {
				next = unknownVersion
			}
			logf("program %s was replaced (running %s, file %s): handing over to a new daemon", prog, version, next)
			_ = os.Remove(filepath.Join(dir, daemonInfoFile))
			unlock()
			released = true
			err := startDaemonProcess(root, dir, prog, args, envSuccessor+"=1")
			if err == nil {
				gone = true
				return nil
			}
			repl.refuse(logf, "cannot start the new daemon: %v; serving on", err)
			again, ok, err := takeDaemonLock(dir, info, true, logf, nil)
			if err != nil || !ok {
				logf("exiting: cannot take %s back (%v)", daemonLockName, err)
				gone = true
				return nil
			}
			unlock, released = again, false
			return nil
		})
		if lockErr != nil && !gone {
			logf("handover: %v", lockErr)
			repl.release()
		}
		return gone
	}
	var known []string
	ticks := daemonTicks{}
	tick := set.Tick
	var last time.Time     // start of the latest tick; zero means one is due
	var ticked os.FileInfo // state.json as it was before the latest tick's transaction
	for {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			logf("exiting: state directory %s is gone", dir)
			return nil
		}
		refreshLock(lockPath)
		stop := stopRequested()
		// Read without the lock, so a root that joins or a shorter tick is
		// heard during a long one.
		state, file := rememberedSyncState(dir)
		onDisk := liveRoots(&syncTx{state: state, now: time.Now()})
		now := ticks.smallest(onDisk, tick)
		if now != tick {
			logf("tick now %s (was %s)", now, tick)
			tick = now
		}
		if stop {
			repl.stop()
		} else if repl.step(&busy, &slowBusy, func() bool { return successorRoot(onDisk) != "" }, logf) {
			if handOver() {
				return nil
			}
			continue
		}
		if wait := time.Until(last.Add(tick)); !stop && wait > 0 {
			sleepUnlessStopped(dir, min(wait, daemonWakeEvery), repl.wake)
			continue
		}
		last = time.Now()
		// The transaction parses the state and the log, so it runs only when it
		// can change something: the file is new to it, or a lease has ended.
		roots := onDisk
		var err error
		if stop || len(onDisk) == 0 || !sameFileState(ticked, file) || leaseEnded(state, last) {
			roots = nil
			err = withSyncDir(repoRoot, dir, time.Now(), 0, func(tx *syncTx) error {
				roots = liveRoots(tx)
				return nil
			})
			if err == nil {
				ticked = file
			}
		}
		if err != nil {
			// Not an exit decision: retry after one tick's sleep.
			logf("tick: %v", err)
			if !stop { // a stop request must reach the exit branch
				last = time.Now()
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
				// Wait a tick. A stop request ends the wait and takes the
				// branch above, so it cannot spin on a failing state.
				logf("exit check: %v", exitErr)
				last = time.Now()
			} else {
				last = time.Time{} // kept serving: a tick is due now
			}
			continue
		}
		if !repl.pending.Load() && atomic.CompareAndSwapInt32(&busy, 0, 1) {
			go func(rs []string) {
				defer func() {
					atomic.StoreInt32(&busy, 0)
					if repl.pending.Load() {
						repl.signal()
					}
				}()
				runRoots(rs)
			}(roots)
		}
		if !repl.waiting.Load() && atomic.CompareAndSwapInt32(&slowBusy, 0, 1) {
			go func(rs []string) {
				defer func() {
					atomic.StoreInt32(&slowBusy, 0)
					if repl.waiting.Load() {
						repl.signal()
					}
				}()
				runSlow(rs)
			}(roots)
		}
	}
}

// sleepUnlessStopped waits for d, waking early when a stop is requested or
// wake is signalled.
func sleepUnlessStopped(dir string, d time.Duration, wake <-chan struct{}) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(dir, daemonStopFile)); err == nil {
			return
		}
		step := 200 * time.Millisecond
		if rem := time.Until(deadline); rem < step {
			step = rem
		}
		select {
		case <-wake:
			return
		case <-time.After(step):
		}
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

// leaseEnded reports whether st holds a session that expire would drop at now.
func leaseEnded(st *syncState, now time.Time) bool {
	for _, s := range st.Sessions {
		if !s.LeaseUntil.After(now) {
			return true
		}
	}
	return false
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
	if _, err := os.Stat(dir); err != nil {
		return false, nil
	}
	// First: a successor still waiting must not start after this.
	removeDaemonReplaced(dir)
	if !daemonRunning(dir) {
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
	// Worktree, Branch and OrcaChat are the claim's own.
	Worktree, Branch, OrcaChat string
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
			out = append(out, ScopedClaim{Key: c.Key, Session: c.Session, Live: live(c.Session), Worktree: c.Worktree, Branch: c.Branch, OrcaChat: c.OrcaChat})
		}
	}
	return out, nil
}

// SyncStatus is `qrtx sync status --json`.
type SyncStatus struct {
	Enabled  bool                `json:"enabled"`
	Daemon   *DaemonInfo         `json:"daemon"`
	Sessions []SyncSessionStatus `json:"sessions"`
	Claims   []SyncClaimStatus   `json:"claims"`
	Outbox   int                 `json:"outbox"`
	LastPoll map[string]string   `json:"last_poll"`
}

// SyncClaimStatus is one claim in SyncStatus: the stored claim plus the name
// Claude Code gives its holder (the name SendMessage takes). The name is
// looked up per call and never stored, so syncClaim stays as persisted.
type SyncClaimStatus struct {
	syncClaim
	Peer       string `json:"peer,omitempty"`
	PeerShared bool   `json:"peer_shared,omitempty"`
	PeerCount  int    `json:"-"`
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
	// Name is the peer name Claude Code gives the session; NameShared says
	// another running session carries it too (see PeerNames).
	Name       string `json:"name,omitempty"`
	NameShared bool   `json:"name_shared,omitempty"`
	// NameCount is how many running sessions carry Name; the text report
	// prints it, the JSON keeps the bool.
	NameCount int `json:"-"`
}

// PeerLabel is the name as the text report prints it, with a marker when
// several running sessions carry it. It is empty when the name is unknown.
func PeerLabel(name string, count int) string {
	if name == "" {
		return ""
	}
	if count > 1 {
		return fmt.Sprintf("%s [name shared by %d running sessions]", name, count)
	}
	return name
}

// ReadSyncStatus reads the state without changing it (expired sessions are
// listed with live false) and creates nothing. Where sync never ran, Enabled
// is false and the daemon and outbox are still reported.
func ReadSyncStatus(repoRoot string, now time.Time) (SyncStatus, error) {
	st := SyncStatus{Sessions: []SyncSessionStatus{}, Claims: []SyncClaimStatus{}, LastPoll: map[string]string{}}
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
		info, exists, err := readDaemonInfo(dir)
		if !exists || err != nil {
			info = DaemonInfo{}
		}
		if info.Proto == 0 || info.Version == "" {
			info.Version = unknownVersion
		}
		st.Daemon = &info
	}
	live := func(id string) bool {
		ss, ok := s.Sessions[id]
		return ok && ss.LeaseUntil.After(now)
	}
	// Claims under old keys are listed once, as the next locked load will
	// keep them. It runs no git (see scopeFromFiles).
	rekeyClaims(s.Claims, live, scopeFromFiles)
	ids := make([]string, 0, len(s.Sessions)+len(s.Claims))
	for id := range s.Sessions {
		ids = append(ids, id)
	}
	for _, c := range s.Claims {
		ids = append(ids, c.Session)
	}
	peers := PeerNames(ids)
	for id, ss := range s.Sessions {
		p := peers[id]
		st.Sessions = append(st.Sessions, SyncSessionStatus{ID: id, Live: live(id), LeaseUntil: ss.LeaseUntil, Worktree: ss.Worktree, Branch: ss.Branch, Unattributed: ss.Unattributed, Name: p.Name, NameShared: p.IsShared(), NameCount: p.Shared})
	}
	for _, c := range s.Claims {
		p := peers[c.Session]
		st.Claims = append(st.Claims, SyncClaimStatus{syncClaim: *c, Peer: p.Name, PeerShared: p.IsShared(), PeerCount: p.Shared})
	}
	for k, v := range s.LastPoll {
		st.LastPoll[k] = v.UTC().Format(time.RFC3339)
	}
	if list, err := ListOutbox(repoRoot); err == nil {
		st.Outbox = len(list)
	}
	return st, nil
}
