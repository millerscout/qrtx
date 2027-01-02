package qrtx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/core/tasksmd"
)

func init() {
	daemonScopeWork = append(daemonScopeWork, watchRoot)
	daemonRootWork = append(daemonRootWork, pollRoot)
}

type worktree struct {
	Path   string
	Branch string
	// Head is the commit checked out; Locked is git worktree lock.
	Head   string
	Locked bool
}

// worktreesOf lists the git worktrees of root's repository; outside git it
// is root alone.
func worktreesOf(root string) []worktree {
	list, err := listWorktrees(root)
	if err != nil {
		return []worktree{{Path: canonicalRoot(root)}}
	}
	return list
}

// listWorktrees is worktreesOf with git's failure reported. With -z a path
// that holds a newline is read whole; a git older than 2.36 does not take it.
func listWorktrees(root string) ([]worktree, error) {
	list := func(args ...string) ([]byte, error) {
		cmd := exec.Command("git", append([]string{"worktree", "list", "--porcelain"}, args...)...)
		cmd.Dir = root
		hideWindow(cmd)
		return cmd.Output()
	}
	out, err := list("-z")
	if err == nil {
		return parseWorktrees(string(out), "\x00"), nil
	}
	if out, err = list(); err != nil {
		return nil, err
	}
	return parseWorktrees(string(out), "\n"), nil
}

// parseWorktrees reads git worktree list --porcelain, whose lines end in sep.
func parseWorktrees(out, sep string) []worktree {
	var list []worktree
	var cur *worktree
	for _, line := range strings.Split(out, sep) {
		switch {
		case strings.HasPrefix(line, "worktree "):
			list = append(list, worktree{Path: strings.TrimPrefix(line, "worktree ")})
			cur = &list[len(list)-1]
		case strings.HasPrefix(line, "HEAD ") && cur != nil:
			cur.Head = strings.TrimPrefix(line, "HEAD ")
		case (line == "locked" || strings.HasPrefix(line, "locked ")) && cur != nil:
			cur.Locked = true
		case strings.HasPrefix(line, "branch ") && cur != nil:
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		}
	}
	return list
}

var watchTaskRE = regexp.MustCompile(`^([A-Z]?\d+(?:\.\d+)*[a-z]?)\b`)

func watchTaskID(text string) string {
	if m := watchTaskRE.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	sum := sha256.Sum256([]byte(text))
	return "h" + hex.EncodeToString(sum[:])[:8]
}

var taskIDPartRE = regexp.MustCompile(`\d+|\D+`)

// taskIDLess orders task ids comparing their numbers as numbers, so 1.2
// comes before 1.10.
func taskIDLess(a, b string) bool {
	x, y := taskIDPartRE.FindAllString(a, -1), taskIDPartRE.FindAllString(b, -1)
	for i := 0; i < len(x) && i < len(y); i++ {
		m, errM := strconv.Atoi(x[i])
		n, errN := strconv.Atoi(y[i])
		switch {
		case errM == nil && errN == nil && m != n:
			return m < n
		case (errM != nil || errN != nil) && x[i] != y[i]:
			return x[i] < y[i]
		}
	}
	if len(x) != len(y) {
		return len(x) < len(y)
	}
	return a < b
}

type scannedFile struct {
	path string
	// root is the project root, inside the file's worktree, that holds it.
	root     string
	mtime    int64
	change   string
	worktree worktree
	tasks    map[string]bool
}

func readSyncStateRO(dir string) *syncState {
	st := newSyncState()
	if raw, err := os.ReadFile(filepath.Join(dir, syncStateFile)); err == nil {
		_ = parseSyncState(raw, st)
		st.fill()
	}
	return st
}

// syncStateMemory holds the last state the daemon parsed in each state
// directory, with the file it came from.
var syncStateMemory = struct {
	sync.Mutex
	m map[string]rememberedState
}{m: map[string]rememberedState{}}

type rememberedState struct {
	file  os.FileInfo
	state *syncState
}

// rememberedSyncState is readSyncStateRO for the daemon, which asks several
// times a tick: it parses state.json only when it is another file than last
// time. Every writer replaces the file by rename, so a write always gives
// another one. The state is shared between goroutines: a caller must not change
// it. file is nil, and the state empty, when the file is missing or unreadable.
func rememberedSyncState(dir string) (st *syncState, file os.FileInfo) {
	path := filepath.Join(dir, syncStateFile)
	// Before the read: a write in between makes the next call parse again.
	info, err := os.Stat(path)
	if err != nil {
		return newSyncState(), nil
	}
	syncStateMemory.Lock()
	defer syncStateMemory.Unlock()
	if old, ok := syncStateMemory.m[dir]; ok && sameFileState(old.file, info) {
		return old.state, info
	}
	delete(syncStateMemory.m, dir)
	raw, err := os.ReadFile(path)
	if err != nil {
		return newSyncState(), nil
	}
	st = newSyncState()
	if err := parseSyncState(raw, st); err != nil {
		return newSyncState(), nil
	}
	st.fill()
	syncStateMemory.m[dir] = rememberedState{file: info, state: st}
	return st, info
}

// sameFileState reports whether a and b are one file with nothing written to it
// in between.
func sameFileState(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size()
}

// watchEntryGone reports whether the stored entry of a path that a scan did not
// see is to be dropped. A file under no listed worktree goes only once it is
// gone: another subproject's entries must stay.
func watchEntryGone(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

// watchDiffers reports whether a scan holds anything the stored entries do not:
// a new or changed file (its tasks were read), another root, or an entry to drop.
func watchDiffers(stored map[string]*watchEntry, scanned []scannedFile, prefixes []string) bool {
	seen := make(map[string]bool, len(scanned))
	for _, sf := range scanned {
		seen[sf.path] = true
		if e, ok := stored[sf.path]; !ok || sf.tasks != nil || e.Root != sf.root {
			return true
		}
	}
	for path := range stored {
		if !seen[path] && watchEntryGone(path, prefixes) {
			return true
		}
	}
	return false
}

// watchRoot snapshots the task checkboxes of root's changes in every
// worktree and appends task_progress for each checkbox that changed since
// the stored snapshot. Only a change's task files count (see taskFiles). New
// files are snapshotted silently; vanished files are dropped silently, also
// those of removed worktrees. It covers every root of root's sync scope, and
// takes the sync lock only when something differs.
func watchRoot(root string, logw io.Writer) {
	dir, _ := trackerStateDir(root)
	rel, err := filepath.Rel(gitToplevel(root), canonicalRoot(root))
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = "."
	}
	old, _ := rememberedSyncState(dir)
	var scanned []scannedFile
	var prefixes []string
	// Path and Branch are all the snapshot reads, and this runs every tick.
	for _, wt := range worktreesOfCached(root) {
		wroot := filepath.Join(wt.Path, rel)
		fileRoot := canonicalRoot(wroot)
		prefixes = append(prefixes, filepath.Join(wroot, "sdd", "changes")+string(filepath.Separator))
		dirs, _ := filepath.Glob(filepath.Join(wroot, "sdd", "changes", "*"))
		var files []scannedFile
		for _, d := range dirs {
			change := filepath.Base(d)
			if change == archiveDirName {
				continue
			}
			paths, _ := taskFiles(wroot, change)
			for _, p := range paths {
				files = append(files, scannedFile{path: p, root: fileRoot, change: change, worktree: wt})
			}
		}
		for _, sf := range files {
			f := sf.path
			info, err := os.Stat(f)
			if err != nil {
				continue
			}
			sf.mtime = info.ModTime().UnixNano()
			if e, ok := old.Watch[f]; !ok || e.Mtime != sf.mtime {
				sf.tasks = map[string]bool{}
				for _, it := range tasksmd.ParseTasksMD(f).Items {
					sf.tasks[watchTaskID(it.Text)] = it.Done
				}
			}
			scanned = append(scanned, sf)
		}
	}
	if !watchDiffers(old.Watch, scanned, prefixes) {
		return
	}
	err = withSync(root, time.Now(), 0, true, func(tx *syncTx) error {
		seen := map[string]bool{}
		for _, sf := range scanned {
			seen[sf.path] = true
			e, ok := tx.state.Watch[sf.path]
			if !ok {
				tx.state.Watch[sf.path] = &watchEntry{Root: sf.root, Mtime: sf.mtime, Change: sf.change, Tasks: sf.tasks}
				continue
			}
			// Older versions stored the root that scanned the file.
			e.Root = sf.root
			if e.Mtime == sf.mtime || sf.tasks == nil {
				continue
			}
			ids := make([]string, 0, len(sf.tasks))
			for id := range sf.tasks {
				ids = append(ids, id)
			}
			sort.Slice(ids, func(i, j int) bool { return taskIDLess(ids[i], ids[j]) })
			for _, id := range ids {
				done := sf.tasks[id]
				was, had := e.Tasks[id]
				if had && was != done {
					d := done
					tx.emit(SyncEvent{Kind: EventTaskProgress, Root: sf.root, Change: sf.change, Task: id, Done: &d, Worktree: sf.worktree.Path, Branch: sf.worktree.Branch})
				}
			}
			e.Mtime, e.Tasks, e.Change = sf.mtime, sf.tasks, sf.change
		}
		for path := range tx.state.Watch {
			if !seen[path] && watchEntryGone(path, prefixes) {
				delete(tx.state.Watch, path)
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(logw, "watch %s: %v\n", root, err)
	}
}

// failedPolls holds when the last poll of a failedPollKey failed. It is not in
// state.json: last_poll there also marks the first poll, whose cards are not
// announced, so a failure must not set it.
var failedPolls sync.Map

// failedPollKey names the project and the settings a poll of root uses. The
// worktrees of a project that share their .sdd.yaml share one wait; one with
// other settings does not hold them back, and edited settings are tried at once.
func failedPollKey(root, dir, scope string) string {
	raw, _ := os.ReadFile(filepath.Join(root, RepoConfigFile))
	sum := sha256.Sum256(raw)
	return canonicalRoot(dir) + "|" + scope + "|" + hex.EncodeToString(sum[:])
}

// pollRoot lists root's remote tracker every sync.interval and appends
// remote_change for each issue whose updated_at changed. The first poll of
// a root only records what it saw. The list runs outside the sync lock. A poll
// that failed is tried again after the same interval.
func pollRoot(root string, logw io.Writer) {
	set := loadSyncSettings(root)
	dir, _ := trackerStateDir(root)
	key := syncScope(root)
	st, _ := rememberedSyncState(dir)
	last := st.LastPoll[key]
	if !last.IsZero() && time.Since(last) < set.Interval {
		return
	}
	failKey := failedPollKey(root, dir, key)
	if at, ok := failedPolls.Load(failKey); ok && time.Since(at.(time.Time)) < set.Interval {
		return
	}
	failed := func(err error) {
		failedPolls.Store(failKey, time.Now())
		fmt.Fprintf(logw, "poll %s: %v\n", root, err)
	}
	t, err := OpenTracker(root)
	if err != nil {
		failed(err)
		return
	}
	if t.Backend == fileBackendName && hostTracker == nil {
		return
	}
	list, err := listWithoutPhases(t.IssueTracker, IssueFilter{Limit: 200})
	if err != nil {
		failed(err)
		return
	}
	failedPolls.Delete(failKey)
	err = withSync(root, time.Now(), 0, true, func(tx *syncTx) error {
		first := tx.state.LastPoll[key].IsZero()
		for _, is := range list {
			ref := t.Ref("", "", is.ID)
			k := key + "|" + ref
			if !first && tx.state.Remote[k] != is.UpdatedAt {
				tx.emit(SyncEvent{Kind: EventRemoteChange, Root: canonicalRoot(root), Key: ref, Detail: is.Title + " [" + is.Status.Category + "]"})
			}
			tx.state.Remote[k] = is.UpdatedAt
		}
		tx.state.LastPoll[key] = tx.now
		return nil
	})
	if err != nil {
		fmt.Fprintf(logw, "poll %s: %v\n", root, err)
	}
}
