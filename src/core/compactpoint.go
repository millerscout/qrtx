package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"
)

const (
	// CompactLimitsFile holds, per model, the last context sizes at which
	// Claude Code compacted a conversation, each with the time of the
	// compaction. It sits in the state folder.
	CompactLimitsFile = "compact-limits.json"
	// compactPointsFile is the store of earlier versions. Its sizes are not
	// read: many came from idle compactions.
	compactPointsFile = "compact-points.json"
	compactLimitsLock = "compact-limits.lock"
	// compactLimitsKeep is how many sizes are kept per model.
	compactLimitsKeep = 5
	// compactLimitsWait is how long RecordCompactPoint waits for the lock.
	compactLimitsWait = 200 * time.Millisecond
	// CompactIdleGap is how long after the last request a compaction says
	// nothing about the size limit: Claude Code then compacts a session for
	// being idle, not for being large.
	CompactIdleGap = 50 * time.Minute
)

// ErrCompactLimitsBusy is returned by RecordCompactPoint when the lock stayed
// held, so the size can be recorded by a later call.
var ErrCompactLimitsBusy = errors.New("compaction limits are busy")

// compactLimit is one compaction. Its time and size are also its key.
type compactLimit struct {
	At     time.Time `json:"at"`
	Tokens int       `json:"tokens"`
}

func readCompactLimits(dir string) map[string][]compactLimit {
	raw, err := os.ReadFile(filepath.Join(dir, CompactLimitsFile))
	if err != nil {
		return nil
	}
	var m map[string][]compactLimit
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

// CompactPoint returns the context size at which Claude Code compacts the
// model: the median of the recorded sizes that lie within 25% of the newest
// one, or DefaultCompactPoint when none is recorded or the file cannot be
// read. It never fails.
func CompactPoint(root, model string) int {
	var sizes []int
	for _, l := range readCompactLimits(StateDir(root))[model] {
		sizes = append(sizes, l.Tokens)
	}
	return CompactPointOf(sizes)
}

// CompactPointOf is CompactPoint for a list of sizes, oldest first.
func CompactPointOf(sizes []int) int {
	if len(sizes) == 0 {
		return DefaultCompactPoint
	}
	newest := sizes[len(sizes)-1]
	if newest <= 0 {
		return DefaultCompactPoint
	}
	var near []int
	for _, s := range sizes {
		d := s - newest
		if d < 0 {
			d = -d
		}
		if s > 0 && d*4 <= newest {
			near = append(near, s)
		}
	}
	sort.Ints(near)
	n := len(near)
	if n == 0 {
		return DefaultCompactPoint
	}
	if n%2 == 1 {
		return near[n/2]
	}
	return (near[n/2-1] + near[n/2]) / 2
}

// RecordCompactPoint stores the size of the compaction of model at the time
// at, keeping the five newest. A compaction already stored, or older than all
// of five stored ones, is left out. It waits at most 200 ms for the lock and
// returns ErrCompactLimitsBusy when the lock stays held.
func RecordCompactPoint(root, model string, at time.Time, size int) error {
	if size <= 0 || at.IsZero() {
		return nil
	}
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		return err
	}
	unlock, err := lockWithin(filepath.Join(dir, compactLimitsLock), compactLimitsWait)
	if errors.Is(err, errLockBusy) {
		return fmt.Errorf("%w: %v", ErrCompactLimitsBusy, err)
	}
	if err != nil {
		return err
	}
	defer unlock()
	m := readCompactLimits(dir)
	if m == nil {
		m = map[string][]compactLimit{}
	}
	limits := m[model]
	if slices.ContainsFunc(limits, func(l compactLimit) bool { return l.Tokens == size && l.At.Equal(at) }) {
		return nil
	}
	if len(limits) >= compactLimitsKeep && at.Before(limits[0].At) {
		return nil
	}
	limits = append(limits, compactLimit{At: at.UTC(), Tokens: size})
	sort.SliceStable(limits, func(i, j int) bool { return limits[i].At.Before(limits[j].At) })
	if len(limits) > compactLimitsKeep {
		limits = limits[len(limits)-compactLimitsKeep:]
	}
	m[model] = limits
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, CompactLimitsFile), append(raw, '\n')); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, compactPointsFile))
	return nil
}

// EnsureStateDir makes the state folder as the other state files do and
// returns it.
func EnsureStateDir(root string) (string, error) {
	return ensureTrackerStateDir(root)
}
