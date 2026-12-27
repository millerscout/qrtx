package qrtx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"
)

// The watch on the program the daemon was started from. When that file is
// replaced by one that runs, the daemon hands over to a fresh process.

var (
	// runningExecutable and daemonTrial are replaced by tests.
	runningExecutable = os.Executable
	daemonTrial       = runDaemonTrial
	// programRetry is how long a refused file waits for its next trial.
	programRetry = time.Minute
)

type programState int

const (
	programUnchanged programState = iota
	programMissing
	programChanging
	programReady
)

// fileStamp is what tells a replaced program apart: size and modification time.
type fileStamp struct {
	size int64
	mod  time.Time
}

func (a fileStamp) equal(b fileStamp) bool { return a.size == b.size && a.mod.Equal(b.mod) }

func stampFile(path string) (fileStamp, bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return fileStamp{}, false
	}
	return fileStamp{size: fi.Size(), mod: fi.ModTime()}, true
}

// programWatch watches one program file.
type programWatch struct {
	path     string
	off      bool
	recorded fileStamp
	seen     *fileStamp // a new stamp seen at the last check
	refused  *fileStamp
	until    time.Time // when the refused stamp may be tried again
}

// newProgramWatch records path as it is now. It is off unless path and args
// start this same program as `sync serve`, in a setup that may start a daemon.
func newProgramWatch(path string, args []string) *programWatch {
	w := &programWatch{path: path}
	exe, err := runningExecutable()
	if err != nil || path == "" || filepath.Clean(exe) != filepath.Clean(path) ||
		len(args) != 2 || args[0] != "sync" || args[1] != "serve" || daemonDisabled() {
		w.off = true
		return w
	}
	w.recorded, _ = stampFile(path)
	// A file replaced between this process's start and now shows only in
	// the version it holds.
	if running := currentVersion(); running != "" && running != "(devel)" {
		if v, err := readBinVersion(path); err == nil && v != running {
			w.recorded = fileStamp{}
		}
	}
	return w
}

// check looks at the file once. programReady means new content that was the
// same in two checks in a row and is not refused.
func (w *programWatch) check(now time.Time) programState {
	if w.off {
		return programUnchanged
	}
	cur, ok := stampFile(w.path)
	if !ok {
		w.seen = nil
		return programMissing
	}
	if cur.equal(w.recorded) {
		w.seen = nil
		return programUnchanged
	}
	if w.seen == nil || !w.seen.equal(cur) {
		w.seen = &cur
		return programChanging
	}
	if w.refused != nil && w.refused.equal(cur) && now.Before(w.until) {
		return programUnchanged
	}
	return programReady
}

// refuse holds s back for programRetry. It reports whether s is newly
// refused, so it is logged once.
func (w *programWatch) refuse(s fileStamp, now time.Time) bool {
	first := w.refused == nil || !w.refused.equal(s)
	w.refused, w.until = &s, now.Add(programRetry)
	return first
}

// runDaemonTrial runs `<program> help`, to see that the file works.
func runDaemonTrial(ctx context.Context, program, dir string) error {
	ctx, cancel := context.WithTimeout(ctx, selfSmokeLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "help")
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// replacement is the daemon's progress from "the file changed" to "a
// successor may start".
type replacement struct {
	watch *programWatch
	dir   string
	// waiting stops slow passes from the time a replacement is due: a slow step
	// may take minutes, and the other passes go on until it ends.
	waiting atomic.Bool
	// pending stops all passes while a replacement waits for a pass or is tried.
	pending atomic.Bool
	// wake ends the daemon's sleep when a pass or a trial is done.
	wake     chan struct{}
	trialled fileStamp
	result   chan error
	cancel   context.CancelFunc
}

func (r *replacement) signal() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// stop ends a running trial.
func (r *replacement) stop() {
	if r.cancel != nil {
		r.cancel()
	}
}

// step moves the replacement on and reports whether to hand over now. The
// trial takes the slot of a pass (busy), so it waits for the running step, and
// starts only once no slow step runs either.
func (r *replacement) step(busy, slowBusy *int32, eligible func() bool, logf func(string, ...any)) bool {
	if r.result != nil {
		select {
		case err := <-r.result:
			r.result = nil
			r.cancel()
			if err != nil {
				r.refuse(logf, "program %s does not run: %v; serving on", r.watch.path, err)
				return false
			}
			if cur, ok := stampFile(r.watch.path); !ok || !cur.equal(r.trialled) {
				r.release()
				return false
			}
			return true
		default:
			return false
		}
	}
	if r.watch.check(time.Now()) != programReady || !eligible() {
		r.release()
		return false
	}
	r.waiting.Store(true)
	if atomic.LoadInt32(slowBusy) == 1 {
		r.pending.Store(false)
		return false
	}
	r.pending.Store(true)
	if !atomic.CompareAndSwapInt32(busy, 0, 1) {
		return false
	}
	r.trialled = *r.watch.seen
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	r.cancel, r.result = cancel, result
	trial, path := daemonTrial, r.watch.path
	go func() {
		err := trial(ctx, path, r.dir)
		atomic.StoreInt32(busy, 0)
		result <- err
		r.signal()
	}()
	return false
}

// refuse holds the trialled file back and lets passes run again.
func (r *replacement) refuse(logf func(string, ...any), format string, a ...any) {
	if r.watch.refuse(r.trialled, time.Now()) {
		logf(format, a...)
	}
	r.release()
}

// release lets every pass run again.
func (r *replacement) release() {
	r.waiting.Store(false)
	r.pending.Store(false)
}
