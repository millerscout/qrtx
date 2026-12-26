package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	// CompactPointsFile holds, per model, the last context sizes at which
	// Claude Code compacted a conversation. It sits in the state folder.
	CompactPointsFile = "compact-points.json"
	// compactPointsKeep is how many sizes are kept per model.
	compactPointsKeep = 5
	// compactPointsWait is how long RecordCompactPoint waits for the lock
	// before it drops the size.
	compactPointsWait = 200 * time.Millisecond
)

func readCompactPoints(dir string) map[string][]int {
	raw, err := os.ReadFile(filepath.Join(dir, CompactPointsFile))
	if err != nil {
		return nil
	}
	var m map[string][]int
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
	return CompactPointOf(readCompactPoints(StateDir(root))[model])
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

// RecordCompactPoint appends size to the sizes kept for model, keeping the
// last five. It waits at most 200 ms for the lock and drops the size when the
// lock stays busy; an error is returned for the caller to ignore.
func RecordCompactPoint(root, model string, size int) error {
	if size <= 0 {
		return nil
	}
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		return err
	}
	unlock, err := lockWithin(filepath.Join(dir, "compact-points.lock"), compactPointsWait)
	if err != nil {
		return err
	}
	defer unlock()
	m := readCompactPoints(dir)
	if m == nil {
		m = map[string][]int{}
	}
	sizes := append(m[model], size)
	if len(sizes) > compactPointsKeep {
		sizes = sizes[len(sizes)-compactPointsKeep:]
	}
	m[model] = sizes
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, CompactPointsFile), append(raw, '\n'))
}

// EnsureStateDir makes the state folder as the other state files do and
// returns it.
func EnsureStateDir(root string) (string, error) {
	return ensureTrackerStateDir(root)
}
