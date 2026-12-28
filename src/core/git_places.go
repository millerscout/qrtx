package qrtx

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Where a root's repository is. Git is asked once per root and process, and
// its answer is reused while nothing on disk says it could have changed. Only
// "outside any repository" is ever concluded without git, and only git's own
// successful answers are remembered.

// gitPlaces is git's answer for one root.
type gitPlaces struct {
	common string // git common dir as git printed it; "" when git named none
	top    string // top of the work tree; "" when there is none
}

// gitPlacesAge bounds how long an answer is reused: a changed git setting can
// leave no trace in the entries gitEntries looks at.
const gitPlacesAge = 30 * time.Second

// gitDiscoveryEnv changes which repository git finds. With one of them set,
// even to an empty value, git is asked every time.
var gitDiscoveryEnv = []string{
	"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE",
	"GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM",
}

// gitRevParse and gitPlacesNow are variables for tests.
var (
	gitRevParse = func(root string, args ...string) ([]byte, error) {
		cmd := exec.Command("git", append([]string{"rev-parse"}, args...)...)
		cmd.Dir = root
		hideWindow(cmd)
		return cmd.Output()
	}
	gitPlacesNow = time.Now
)

// gitPlacesMemory holds the remembered answers, keyed by the root's real path.
var gitPlacesMemory = struct {
	sync.Mutex
	m map[string]rememberedPlaces
}{m: map[string]rememberedPlaces{}}

type rememberedPlaces struct {
	places  gitPlaces
	entries []gitEntry
	gitdirs []string // folders named by .git files, present when asked
	at      time.Time
}

// gitEntry is what one .git or HEAD path held. info is nil when there was
// nothing there; target is set for a symlink that leads somewhere.
type gitEntry struct {
	info, target os.FileInfo
}

// lookupGitPlaces returns where repoRoot's repository is. real is the root's
// real path, "" when it cannot be resolved.
func lookupGitPlaces(repoRoot string) (places gitPlaces, real string) {
	real = realRoot(repoRoot)
	for _, name := range gitDiscoveryEnv {
		if _, set := os.LookupEnv(name); set {
			places, _ = askGitPlaces(repoRoot)
			return places, real
		}
	}
	if real == "" {
		places, _ = askGitPlaces(repoRoot)
		return places, real
	}
	// Both are taken before git runs: an answer must never be paired with
	// what the disk held after it.
	at := gitPlacesNow().Round(0) // wall clock: it also counts a sleeping machine
	entries, gitdirs, sure := gitEntries(real)
	if sure && !anyPresent(entries) {
		return gitPlaces{}, real
	}

	gitPlacesMemory.Lock()
	old, ok := gitPlacesMemory.m[real]
	gitPlacesMemory.Unlock()
	if ok && sure && old.holds(real, entries, at) {
		return old.places, real
	}

	places, keep := askGitPlaces(repoRoot)
	gitPlacesMemory.Lock()
	defer gitPlacesMemory.Unlock()
	if keep && sure {
		gitPlacesMemory.m[real] = rememberedPlaces{places: places, entries: entries, gitdirs: gitdirs, at: at}
	} else {
		delete(gitPlacesMemory.m, real)
	}
	return places, real
}

// holds reports whether the remembered answer may still be used.
func (r rememberedPlaces) holds(real string, entries []gitEntry, now time.Time) bool {
	if age := now.Sub(r.at); age < 0 || age >= gitPlacesAge {
		return false
	}
	if len(entries) != len(r.entries) {
		return false
	}
	for i := range entries {
		if !sameEntry(r.entries[i].info, entries[i].info) || !sameEntry(r.entries[i].target, entries[i].target) {
			return false
		}
	}
	common := r.places.common
	if !filepath.IsAbs(common) {
		common = filepath.Join(real, common)
	}
	if !isDir(common) {
		return false
	}
	for _, d := range r.gitdirs {
		if !isDir(d) {
			return false
		}
	}
	return true
}

// sameEntry compares a folder by identity only: its time changes in normal use.
func sameEntry(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.Mode().Type() != b.Mode().Type() || !os.SameFile(a, b) {
		return false
	}
	return a.IsDir() || a.ModTime().Equal(b.ModTime())
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// realRoot is the absolute path of repoRoot with every symlink resolved, or ""
// when that fails. A relative root starts at the real working folder, so that
// ".." means what it means to git.
func realRoot(repoRoot string) string {
	if !filepath.IsAbs(repoRoot) {
		wd, err := os.Getwd()
		if err != nil {
			return ""
		}
		if wd, err = filepath.EvalSymlinks(wd); err != nil {
			return ""
		}
		// Not filepath.Join: it drops "x/.." without following x.
		repoRoot = wd + string(filepath.Separator) + repoRoot
	}
	real, err := filepath.EvalSymlinks(repoRoot)
	if err != nil || !filepath.IsAbs(real) {
		return ""
	}
	return real
}

// gitEntries reads every .git and HEAD path from real up to the top of the
// file system, and the folders its .git files name. sure is false when a path
// could be neither read nor ruled out.
func gitEntries(real string) (entries []gitEntry, gitdirs []string, sure bool) {
	sure = true
	for dir := real; ; {
		for _, name := range []string{".git", "HEAD"} {
			path := filepath.Join(dir, name)
			var e gitEntry
			info, err := os.Lstat(path)
			switch {
			case err == nil:
				e.info = info
				os.SameFile(info, info) // Windows reads the file's identity lazily
				if info.Mode()&fs.ModeSymlink != 0 {
					if t, err := os.Stat(path); err == nil {
						e.target = t
						os.SameFile(t, t)
					}
				}
				if name == ".git" {
					if d := gitdirOf(path); d != "" && isDir(d) {
						gitdirs = append(gitdirs, d)
					}
				}
			case !errors.Is(err, fs.ErrNotExist):
				sure = false
			}
			entries = append(entries, e)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return entries, gitdirs, sure
		}
		dir = parent
	}
}

func anyPresent(entries []gitEntry) bool {
	for _, e := range entries {
		if e.info != nil {
			return true
		}
	}
	return false
}

// headBranch is the branch `git rev-parse --abbrev-ref HEAD` would print, read
// from the git folder without starting git for it. ok is false whenever that is
// not certain, and the caller then asks git.
func headBranch(repoRoot string) (branch string, ok bool) {
	for _, name := range gitDiscoveryEnv {
		if _, set := os.LookupEnv(name); set {
			return "", false
		}
	}
	places, real := lookupGitPlaces(repoRoot)
	// Git can refuse a repository whose HEAD reads fine: trust it only when
	// git named a work tree.
	if real == "" || places.top == "" || places.common == "" {
		return "", false
	}
	gitdir := ""
	for dir := real; ; {
		dot := filepath.Join(dir, ".git")
		if fi, err := os.Stat(dot); err == nil {
			if dir != realRoot(places.top) {
				return "", false
			}
			if fi.IsDir() {
				gitdir = dot
			} else {
				gitdir = gitdirOf(dot)
			}
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if gitdir == "" {
		return "", false
	}
	head := filepath.Join(gitdir, "HEAD")
	if fi, err := os.Lstat(head); err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	raw, err := os.ReadFile(head)
	if err != nil {
		return "", false
	}
	name, found := strings.CutPrefix(strings.TrimRight(string(raw), "\r\n"), "ref: refs/heads/")
	if !found || !plainBranchName(name) {
		return "", false
	}
	common := places.common
	if !filepath.IsAbs(common) {
		common = filepath.Join(real, common)
	}
	packed, err := os.ReadFile(filepath.Join(common, "packed-refs"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	isPacked := map[string]bool{}
	for line := range strings.SplitSeq(string(packed), "\n") {
		if _, ref, found := strings.Cut(strings.TrimRight(line, "\r"), " "); found {
			isPacked[ref] = true
		}
	}
	// absent is true only when neither folder holds anything at rel.
	absent := func(rel string) bool {
		if isPacked[rel] {
			return false
		}
		for _, dir := range []string{gitdir, common} {
			fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
			if err == nil && !fi.IsDir() || err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false
			}
		}
		return true
	}
	// The branch must exist and name a commit: a symbolic ref is followed by
	// git, and an unborn branch is an error there.
	loose, err := os.ReadFile(filepath.Join(common, "refs", "heads", filepath.FromSlash(name)))
	switch {
	case err == nil:
		oid := strings.TrimRight(string(loose), "\r\n")
		if _, err := hex.DecodeString(oid); err != nil || len(oid) != 40 && len(oid) != 64 || strings.Trim(oid, "0") == "" {
			return "", false
		}
	case !errors.Is(err, fs.ErrNotExist) || !isPacked["refs/heads/"+name]:
		return "", false
	}
	// Another ref of the same short name makes git print "heads/<name>".
	for _, other := range []string{name, "refs/" + name, "refs/tags/" + name, "refs/remotes/" + name, "refs/remotes/" + name + "/HEAD"} {
		if !absent(other) {
			return "", false
		}
	}
	return name, true
}

// plainBranchName reports whether git accepts name in a ref. A name it refuses,
// such as "a/../main", would also lead to another file than the one it spells.
func plainBranchName(name string) bool {
	if strings.ContainsAny(name, " ~^:?*[\\\x7f") || strings.Contains(name, "..") ||
		strings.Contains(name, "@{") || strings.HasSuffix(name, ".") ||
		strings.ContainsFunc(name, func(r rune) bool { return r < ' ' }) {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// gitdirOf is the folder a .git file's "gitdir:" line names, "" for anything
// else.
func gitdirOf(path string) string {
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	dir, ok := strings.CutPrefix(strings.TrimRight(string(raw), "\r\n"), "gitdir: ")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(filepath.Dir(path), dir)
	}
	return dir
}

// askGitPlaces asks git, with one command for both answers. keep is true only
// when git named the common folder.
func askGitPlaces(repoRoot string) (places gitPlaces, keep bool) {
	out, err := gitRevParse(repoRoot, "--git-common-dir", "--show-toplevel")
	if len(out) == 0 {
		return gitPlaces{}, false // refused, outside git, or no git
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if err == nil && len(lines) == 2 {
		places = gitPlaces{common: strings.TrimSpace(lines[0]), top: strings.TrimSpace(lines[1])}
		return places, places.common != ""
	}
	// A normal failure after one line: there is no work tree.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.Exited() && len(lines) == 1 {
		places = gitPlaces{common: strings.TrimSpace(lines[0])}
		return places, places.common != ""
	}
	// The lines cannot be told apart (a path with a line break): ask one at
	// a time.
	one := func(flag string) string {
		out, err := gitRevParse(repoRoot, flag)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	return gitPlaces{common: one("--git-common-dir"), top: one("--show-toplevel")}, false
}

// gitCommonDir is the path of repoRoot's git common dir, "" when git names
// none. A relative answer is joined to the root as given, unless that names
// another folder than joining it to the root's real path, as happens when the
// root is a symlink to a subfolder.
func gitCommonDir(repoRoot string) string {
	places, real := lookupGitPlaces(repoRoot)
	common := places.common
	if common == "" || filepath.IsAbs(common) {
		return common
	}
	given := filepath.Join(repoRoot, common)
	if real == "" {
		return given
	}
	resolved := filepath.Join(real, common)
	a, errA := os.Stat(given)
	b, errB := os.Stat(resolved)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		return given
	}
	return resolved
}
