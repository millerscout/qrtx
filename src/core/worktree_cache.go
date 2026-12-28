package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// listWorktreesFn is listWorktrees; a test counts its calls.
var listWorktreesFn = listWorktrees

// worktreeMemory holds the last worktree list of each repository the daemon
// watches, with the fingerprint of the files git builds that list from.
var worktreeMemory = struct {
	sync.Mutex
	m map[string]rememberedWorktrees
}{m: map[string]rememberedWorktrees{}}

type rememberedWorktrees struct {
	print string
	list  []worktree
}

// worktreesOfCached is worktreesOf for a caller that asks on every tick. It
// runs git only when the files the list comes from changed: the main HEAD,
// the worktrees folder, and each linked worktree's HEAD, gitdir and lock. A
// repository whose layout cannot be read this way is asked every time.
// Path, Branch and Locked stay exact; Head (the commit) can lag a commit made
// since the last change to those files, so a caller that needs it uses
// worktreesOf.
func worktreesOfCached(root string) []worktree {
	places, real := lookupGitPlaces(root)
	common := places.common
	if common != "" && !filepath.IsAbs(common) {
		common = filepath.Join(root, common)
	}
	print := ""
	if real != "" && common != "" {
		print = worktreeFingerprint(common)
	}
	if print == "" {
		return worktreesOf(root)
	}
	worktreeMemory.Lock()
	old, ok := worktreeMemory.m[real]
	worktreeMemory.Unlock()
	if ok && old.print == print {
		return append([]worktree(nil), old.list...)
	}
	list, err := listWorktreesFn(root)
	if err != nil {
		return []worktree{{Path: canonicalRoot(root)}}
	}
	worktreeMemory.Lock()
	worktreeMemory.m[real] = rememberedWorktrees{print: print, list: append([]worktree(nil), list...)}
	worktreeMemory.Unlock()
	return list
}

// worktreeFingerprint names the state of the files `git worktree list` reads,
// or "" when one cannot be read (the caller then asks git).
func worktreeFingerprint(common string) string {
	var b strings.Builder
	stamp := func(label, path string) bool {
		info, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(&b, "%s:-;", label)
			return true
		}
		fmt.Fprintf(&b, "%s:%d:%d;", label, info.ModTime().UnixNano(), info.Size())
		return true
	}
	if _, err := os.Stat(filepath.Join(common, "HEAD")); err != nil {
		return ""
	}
	stamp("head", filepath.Join(common, "HEAD"))
	dir := filepath.Join(common, "worktrees")
	stamp("dir", dir)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, n := range names {
		for _, f := range []string{"HEAD", "gitdir", "locked"} {
			stamp(n+"/"+f, filepath.Join(dir, n, f))
		}
	}
	return b.String()
}
