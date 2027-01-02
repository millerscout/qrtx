package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Cleanup after a merge: land the card of an archived change, release its
// claims and remove its worktree and local branch. It deletes things, so
// PlanCleanup makes every check before RunCleanup writes, and nothing is
// forced.

const (
	// cleanupActiveWindow is how long after its last sign of life another
	// session still counts as working in a worktree.
	cleanupActiveWindow = 15 * time.Minute
	// cleanupProofCommits bounds the commits after the archive commit that a
	// rebase merge may have added.
	cleanupProofCommits = 50
)

// orcaRemoveTimeout bounds a removal through Orca, which runs the archive hook.
// Orca's own CLI waits 5 minutes: 2 for the hook and 3 for the deletion. A
// variable for tests.
var orcaRemoveTimeout = 6 * time.Minute

// leftoverKey is the branch setting that holds the folder Orca was asked to
// remove, so a later run can still name it. It goes with the branch's settings.
const leftoverKey = ".qrtxremoving"

// cleanupMergeTree is the tree a merge of tip into base would give. A variable
// for tests (an old git).
var cleanupMergeTree = func(root, base, tip string) (tree string, conflict bool, err error) {
	out, err := gitOut(root, "merge-tree", "--write-tree", base, tip)
	var exit *exec.ExitError
	switch {
	case err == nil:
		tree, _, _ = strings.Cut(out, "\n")
		return strings.TrimSpace(tree), false, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return "", true, nil
	}
	return "", false, err
}

// CleanupPlan is what `change cleanup` found and will do.
type CleanupPlan struct {
	Slug, Branch string
	// Checks are the lines of what was found, Refusals why nothing may be
	// done, and Steps what RunCleanup does.
	Checks, Refusals, Steps []string

	// main is the project root in the main checkout: the tracker is opened and
	// writes are queued there, because it outlives the worktree.
	root, main string
	who        SessionInfo
	manifest   string // the archived manifest on origin
	sha        string // the branch tip that was checked, "" with no branch
	worktree   string // the worktree to remove, "" for none
	keep       string // why the branch and its checkout stay, "" to delete
	orca       string // the Orca CLI that removes the worktree, "" for git
	left       string // the folder an earlier removal through Orca left, or ""
}

// Refused reports whether a check failed: RunCleanup then does nothing.
func (p *CleanupPlan) Refused() bool { return len(p.Refusals) > 0 }

func (p *CleanupPlan) check(format string, args ...any) {
	p.Checks = append(p.Checks, fmt.Sprintf(format, args...))
}

func (p *CleanupPlan) refuse(format string, args ...any) {
	p.Refusals = append(p.Refusals, fmt.Sprintf(format, args...))
}

// PlanCleanup checks whether slug's worktree and branch (branch, else the one
// named like the slug) can be removed by who. The only thing it writes is the
// fetched ref of origin's default branch.
func PlanCleanup(root, slug, branch string, who SessionInfo) (*CleanupPlan, error) {
	if !ValidChangeSlug(slug) || slug == archiveDirName {
		return nil, fmt.Errorf("invalid change slug %q", slug)
	}
	root = canonicalRoot(root)
	list, err := listWorktrees(root)
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	if branch == "" {
		branch = slug
	}
	p := &CleanupPlan{Slug: slug, Branch: branch, root: root, main: mainProjectRoot(root, list), who: who}

	ref := originDefaultRef(root)
	// The null device holds no daemon stop file, which would cancel the fetch.
	if err := fetchDefaultBranch(root, os.DevNull, ref); err != nil {
		p.refuse("the merge cannot be proven: %v", err)
		return p, nil
	}
	if ref = originDefaultRef(root); ref == "" {
		p.refuse("the merge cannot be proven: origin has no default branch here")
		return p, nil
	}
	def := strings.TrimPrefix(ref, originRefs)

	if out, err := gitOut(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}"); err == nil {
		p.sha = strings.TrimSpace(out)
	}

	archives, blobs, err := refArchives(root, ref)
	if err != nil {
		p.refuse("the merge cannot be proven: %v", err)
		return p, nil
	}
	folders := slices.Sorted(slices.Values(archives[slug]))
	if len(folders) == 0 {
		p.refuse("the merge cannot be proven: origin/%s holds no archive of %s", def, slug)
		return p, nil
	}
	isDefault := branch == def
	if !isDefault {
		if err := symbolicRef(root, branch); err != nil {
			p.refuse("%v", err)
		}
	}
	// The newest archive the branch holds: a slug may have been used before.
	folder := folders[len(folders)-1]
	if p.sha != "" && !isDefault {
		held := ""
		for _, f := range folders {
			if _, err := gitOut(root, "cat-file", "-e", p.sha+":./"+archivedManifest(f)); err == nil {
				held = f
			}
		}
		if held == "" {
			p.refuse("branch %s does not hold the archive of %s", branch, slug)
		} else {
			folder = held
			p.prove(ref, folder, def)
		}
	}
	if p.manifest, err = gitOut(root, "cat-file", "blob", blobs[folder]); err != nil {
		p.refuse("the archived manifest on origin/%s cannot be read: %v", def, err)
	}

	p.findWorktree(list, isDefault)
	if p.sha == "" {
		p.findHolders(list, ref, def, folders)
	}

	p.Steps = append(p.Steps, "land the card of "+slug, "release the claims of "+slug)
	if p.worktree != "" {
		how := "orca worktree rm --run-hooks"
		cli, err := orcaListing(p.worktree)
		if err != nil {
			why := orcaReason(err)
			p.check("Orca is not used: %s", why)
			how = "git worktree remove (" + why + ")"
		} else {
			p.orca = cli
			if err := p.checkOrcaAgents(); err != nil {
				p.refuse("%v", err)
			}
		}
		p.Steps = append(p.Steps, "remove the worktree "+p.worktree+" with "+how)
	} else if p.keep == "" {
		if p.left = p.leftover(); p.left != "" {
			p.Steps = append(p.Steps, "remove the leftover folder "+p.left)
		}
	}
	switch {
	case p.sha == "":
		p.check("no branch %s", branch)
	case p.keep != "":
		p.check("%s", p.keep)
	default:
		p.Steps = append(p.Steps, fmt.Sprintf("delete the branch %s at %s", branch, p.sha))
	}
	// Asked of origin: the tracking ref of a branch deleted on merge stays.
	if !isDefault && remoteHasBranch(root, "refs/heads/"+branch) {
		p.check("the remote branch origin/%s is left as it is", branch)
	}
	return p, nil
}

func archivedManifest(folder string) string {
	return changesDirName + "/" + archiveDirName + "/" + folder + "/" + changeFileName
}

// mainProjectRoot is root's project in the main checkout, or root where there
// is none (a bare repository, a project the main checkout does not hold).
func mainProjectRoot(root string, list []worktree) string {
	rel, err := filepath.Rel(gitToplevel(root), root)
	if err != nil || strings.HasPrefix(rel, "..") || len(list) == 0 {
		return root
	}
	if top, ok := checkoutOf(list[0].Path); ok {
		if main := filepath.Join(top, rel); rootExists(main) {
			return canonicalRoot(main)
		}
	}
	return root
}

// prove refuses unless the branch is merged, by a squash or merge commit or by
// a rebase, around the commit that brought the archive to origin.
func (p *CleanupPlan) prove(ref, folder, def string) {
	out, err := gitOut(p.root, "log", "--first-parent", "--diff-merges=first-parent", "--no-renames", "--diff-filter=A", "--format=%H", ref, "--", archivedManifest(folder))
	commit, _, _ := strings.Cut(out, "\n")
	if commit = strings.TrimSpace(commit); err != nil || commit == "" {
		p.refuse("the merge cannot be proven: no commit of origin/%s adds %s", def, folder)
		return
	}
	if _, err := gitOut(p.root, "rev-parse", "--verify", "--quiet", commit+"^1"); err != nil {
		p.refuse("the merge cannot be proven: the commit that adds %s has no parent here", folder)
		return
	}
	merged, err := p.squashed(ref, folder, commit)
	if err == nil && !merged {
		merged, err = p.rebased(ref, commit)
	}
	switch {
	case err != nil:
		p.refuse("the merge cannot be proven: %v", err)
	case !merged:
		p.refuse("branch %s has changes that the merge %.12s does not hold", p.Branch, commit)
	default:
		p.check("branch %s is merged by %.12s", p.Branch, commit)
	}
}

// mergedTree is the tree of merging tip into base, "" on a conflict.
func (p *CleanupPlan) mergedTree(base, tip string) (string, error) {
	tree, conflict, err := cleanupMergeTree(p.root, base, tip)
	if err != nil {
		return "", fmt.Errorf("git merge-tree --write-tree failed (git 2.38 or later is needed): %w", err)
	}
	if conflict {
		return "", nil
	}
	return tree, nil
}

// git runs a read-only git command of the proof and trims its answer.
func (p *CleanupPlan) git(args ...string) (string, error) {
	out, err := gitOut(p.root, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(out), nil
}

// squashed reports whether commit is a squash or merge commit holding the whole
// branch: merging the branch into its first parent gives exactly its tree. That
// parent must hold none of the branch's commits, or it was a rebase, where a
// merge keeps work the branch has since reverted.
func (p *CleanupPlan) squashed(ref, folder, commit string) (bool, error) {
	base := commit + "^1"
	tree, err := p.mergedTree(base, p.sha)
	if err != nil {
		return false, err
	}
	own, err := p.git("rev-parse", "--verify", commit+"^{tree}")
	if err != nil || tree != own {
		return false, err
	}
	cherry, err := p.git("cherry", base, p.sha)
	if err != nil || strings.HasPrefix(cherry, "-") || strings.Contains(cherry, "\n-") {
		return false, err
	}
	if hidden, err := p.unseen(ref, folder, base, own); err != nil || hidden {
		return false, err
	}
	// A conflict resolved during a rebase changes the patch id, but not who
	// wrote the commit, when and with what subject.
	fork, err := p.git("merge-base", base, p.sha)
	if err != nil {
		return false, err
	}
	const identity = "--format=%an%x09%ae%x09%at%x09%s"
	theirs, err := p.git("log", "--no-merges", identity, fork+".."+base)
	if err != nil {
		return false, err
	}
	ours, err := p.git("log", "--no-merges", identity, base+".."+p.sha)
	if err != nil {
		return false, err
	}
	held := strings.Split(theirs, "\n")
	return !slices.ContainsFunc(strings.Split(ours, "\n"), func(c string) bool {
		return c != "" && slices.Contains(held, c)
	}), nil
}

// unseen reports whether a commit of the branch may have no effect the merge
// into base shows, as one that takes merged work out again: merging an earlier
// state of the branch already gives the tree own. Those states are the parent
// of the last commit and every earlier commit that holds the archive. Commits
// origin has lose nothing and are left out.
func (p *CleanupPlan) unseen(ref, folder, base, own string) (bool, error) {
	out, err := p.git("rev-list", "--topo-order", "--no-merges", p.sha, "^"+base, "^"+ref)
	if err != nil || out == "" {
		return false, err
	}
	commits := strings.Fields(out)
	states := []string{commits[0] + "^1"}
	for _, c := range commits[1:] {
		if _, err := gitOut(p.root, "cat-file", "-e", c+":./"+archivedManifest(folder)); err == nil {
			states = append(states, c)
		}
	}
	for _, s := range states {
		tree, err := p.mergedTree(base, s)
		if err != nil || tree == own {
			return tree == own, err
		}
	}
	return false, nil
}

// rebased reports whether the branch was rebased onto origin: it holds no merge
// commit, origin has every patch, and, because patch ids ignore whitespace,
// replaying its n commits' worth from n commits before a commit of origin gives
// exactly that commit's tree.
func (p *CleanupPlan) rebased(ref, commit string) (bool, error) {
	span := ref + ".." + p.sha
	merges, err := p.git("rev-list", "--merges", span)
	if err != nil || merges != "" {
		return false, err
	}
	cherry, err := p.git("cherry", ref, p.sha)
	if err != nil || strings.HasPrefix(cherry, "+") || strings.Contains(cherry, "\n+") {
		return false, err
	}
	n, err := p.git("rev-list", "--count", span)
	if err != nil {
		return false, err
	}
	after, err := p.git("rev-list", "--first-parent", "--reverse", commit+".."+ref)
	if err != nil {
		return false, err
	}
	ends := append([]string{commit}, strings.Fields(after)...)
	if len(ends) > cleanupProofCommits+1 {
		ends = ends[:cleanupProofCommits+1]
	}
	for _, end := range ends {
		base, err := gitOut(p.root, "rev-parse", "--verify", "--quiet", end+"~"+n+"^{commit}")
		if err != nil {
			continue // fewer than n commits before it
		}
		tree, err := p.mergedTree(strings.TrimSpace(base), p.sha)
		if err != nil {
			return false, err
		}
		own, err := p.git("rev-parse", "--verify", end+"^{tree}")
		if err != nil {
			return false, err
		}
		if tree == own {
			return true, nil
		}
	}
	return false, nil
}

// findWorktree looks for the checkouts of the branch and checks the one that
// would be removed.
func (p *CleanupPlan) findWorktree(list []worktree, isDefault bool) {
	if isDefault {
		p.keep = p.Branch + " is the default branch: it and its checkout stay"
	}
	if at := busyWith(list, p.Branch); at != "" && !isDefault {
		p.refuse("worktree %s is rebasing or bisecting %s", at, p.Branch)
	}
	var at []int
	for i, w := range list {
		if w.Branch == p.Branch {
			at = append(at, i)
		}
	}
	switch {
	case len(at) == 0 || isDefault || p.sha == "":
		return
	case len(at) > 1:
		p.refuse("%s is checked out in %d worktrees", p.Branch, len(at))
		return
	case at[0] == 0:
		p.keep = p.Branch + " is checked out in the main checkout " + list[0].Path + ": both stay"
		return
	}
	w := list[at[0]]
	p.worktree = w.Path
	if w.Locked {
		p.refuse("worktree %s is locked", w.Path)
	}
	if runsInside(p.root, w.Path) {
		p.refuse("this command runs inside the worktree %s: run it from the main checkout", w.Path)
	}
	if _, err := os.Stat(w.Path); err != nil {
		p.refuse("%s", missingFolder(w.Path, err))
		return
	}
	lost, ignored, err := worktreeLosses(p.root, w.Path)
	switch {
	case err != nil:
		p.refuse("worktree %s cannot be checked: %v", w.Path, err)
	case len(lost) > 0:
		p.refuse("worktree %s %s", w.Path, lostWork(p.root, lost, ignored))
	default:
		p.check("worktree %s is clean", w.Path)
	}
	if id := activeElsewhere(p.root, w.Path, p.who.ID, time.Now()); id != "" {
		p.refuse("session %s was active in %s in the last %s", id, w.Path, cleanupActiveWindow)
	}
}

// findHolders refuses, when there is no branch to check, while another branch
// or a detached worktree added the change's archive and origin lacks that. A
// branch cut after the merge holds the archive too, but did not add it.
func (p *CleanupPlan) findHolders(list []worktree, ref, def string, folders []string) {
	paths := make([]string, len(folders))
	for i, f := range folders {
		paths[i] = archivedManifest(f)
	}
	added := func(tip string) (bool, error) {
		args := append([]string{"log", "--no-renames", "--diff-filter=A", "--format=%H", ref + ".." + tip, "--"}, paths...)
		out, err := gitOut(p.root, args...)
		return strings.TrimSpace(out) != "", err
	}
	out, err := gitOut(p.root, "for-each-ref", "--format=%(refname)", "refs/heads")
	if err != nil {
		p.refuse("the other branches cannot be listed: %v", err)
		return
	}
	for _, name := range strings.Fields(out) {
		b := strings.TrimPrefix(name, "refs/heads/")
		if b == def {
			continue
		}
		switch has, err := added(name); {
		case err != nil:
			p.refuse("branch %s cannot be checked: %v", b, err)
		case has:
			p.refuse("branch %s holds the archive of %s and is not on origin/%s: pass --branch %s", b, p.Slug, def, b)
		}
	}
	for _, w := range list {
		if w.Branch != "" || w.Head == "" {
			continue
		}
		switch has, err := added(w.Head); {
		case err != nil:
			p.refuse("worktree %s cannot be checked: %v", w.Path, err)
		case has:
			p.refuse("the detached worktree %s holds the archive of %s and is not on origin/%s: check out a branch there and pass --branch", w.Path, p.Slug, def)
		}
	}
}

// busyWith names a worktree in the middle of a rebase or bisect of branch: git
// lists it as detached, and the branch must not go.
func busyWith(list []worktree, branch string) string {
	for _, w := range list {
		out, err := gitOut(w.Path, "rev-parse", "--absolute-git-dir")
		if err != nil {
			continue
		}
		dir := strings.TrimSpace(out)
		for file, want := range map[string]string{
			"rebase-merge/head-name": "refs/heads/" + branch,
			"rebase-apply/head-name": "refs/heads/" + branch,
			"BISECT_START":           branch,
		} {
			if raw, err := os.ReadFile(filepath.Join(dir, file)); err == nil && strings.TrimSpace(string(raw)) == want {
				return w.Path
			}
		}
	}
	return ""
}

// pathWithin reports whether path is dir or lies under it, comparing the
// folders themselves so that symlinks and letter case do not matter.
func pathWithin(path, dir string) bool {
	if path == "" {
		return false
	}
	want, err := os.Stat(dir)
	if err != nil {
		rel, err := filepath.Rel(canonicalRoot(dir), canonicalRoot(path))
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	for p := canonicalRoot(path); ; p = filepath.Dir(p) {
		if fi, err := os.Stat(p); err == nil && os.SameFile(fi, want) {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

func runsInside(root, dir string) bool {
	wd, err := os.Getwd()
	return pathWithin(root, dir) || err == nil && pathWithin(wd, dir)
}

// stateDirName reports whether a folder name holds qrtx's own state.
func stateDirName(name string) bool { return name == ".sdd" || name == "."+CLIName }

// cleanupEntry returns the path a cleanup_ignore entry names, without its
// folder slash, and whether cleanup honours it: one that is empty, absolute,
// "." or holds ".." allows nothing.
func cleanupEntry(a string) (string, bool) {
	entry := strings.TrimSuffix(strings.TrimSpace(a), "/")
	if entry == "" || entry == "." || strings.HasPrefix(entry, "/") || slices.Contains(strings.Split(entry, "/"), "..") {
		return "", false
	}
	return entry, true
}

// cleanupIgnored reports whether the ignored path name, as git status gives it
// (a folder ends in "/"), is one of allowed, the cleanup_ignore list: a path
// from the repository root, or a folder of it when the entry ends in "/".
func cleanupIgnored(name string, allowed []string) bool {
	for _, a := range allowed {
		entry, ok := cleanupEntry(a)
		if ok && (strings.HasPrefix(name, entry+"/") || name == entry && entry == strings.TrimSpace(a)) {
			return true
		}
	}
	return false
}

// worktreeLosses lists what removing the worktree at path would destroy:
// changed, untracked and ignored files (qrtx's own ignored state and the
// ignored paths of the cleanup_ignore list of root aside), files git was told
// not to look at, and submodules. ignored reports whether an ignored file is one
// of them.
func worktreeLosses(root, path string) (lost []string, ignored bool, err error) {
	// An unreadable config allows nothing.
	cfg, _ := LoadRepoConfig(root)
	// The flags are explicit: a setting may hide untracked files.
	out, err := gitOut(path, "status", "--porcelain", "-z", "--untracked-files=all", "--ignored=matching", "--ignore-submodules=none")
	if err != nil {
		return nil, false, fmt.Errorf("git status: %w", err)
	}
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		code, name := e[:2], e[3:]
		if code == "!!" {
			parts := strings.Split(name, "/")
			// The last part is the file, or "" after a folder.
			if !slices.ContainsFunc(parts[:len(parts)-1], stateDirName) && !cleanupIgnored(name, cfg.CleanupIgnore) {
				lost = append(lost, name+" (ignored)")
				ignored = true
			}
			continue
		}
		lost = append(lost, name)
		if strings.ContainsAny(code, "RC") {
			i++ // the name it came from
		}
	}

	// git neither reports nor protects a change to a file marked
	// assume-unchanged or skip-worktree.
	staged, err := gitOut(path, "ls-files", "-s", "-z")
	if err != nil {
		return nil, false, fmt.Errorf("git ls-files: %w", err)
	}
	flagged, err := gitOut(path, "ls-files", "-v", "-z")
	if err != nil {
		return nil, false, fmt.Errorf("git ls-files: %w", err)
	}
	hidden := map[string]bool{}
	for _, e := range strings.Split(flagged, "\x00") {
		if len(e) > 2 && (e[0] == 'S' || e[0] >= 'a' && e[0] <= 'z') {
			hidden[e[2:]] = true
		}
	}
	for _, e := range strings.Split(staged, "\x00") {
		meta, name, _ := strings.Cut(e, "\t")
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			continue
		}
		file := filepath.Join(path, filepath.FromSlash(name))
		if fields[0] == "160000" {
			if _, err := os.Lstat(filepath.Join(file, ".git")); err == nil {
				lost = append(lost, name+" (submodule)")
			}
			continue
		}
		if !hidden[name] {
			continue
		}
		if _, err := os.Lstat(file); os.IsNotExist(err) {
			continue // a sparse checkout
		}
		blob, err := gitOut(path, "hash-object", "--", name)
		if err != nil || strings.TrimSpace(blob) != fields[1] {
			lost = append(lost, name+" (changed, hidden from git status)")
		}
	}
	return lost, ignored, nil
}

// lostWork is the refusal for a worktree that holds lost. With an ignored file
// in it, it names the setting of root that lets cleanup delete such files.
func lostWork(root string, lost []string, ignored bool) string {
	msg := "holds work that would be lost: " + nameSome(lost)
	if !ignored {
		return msg
	}
	return msg + fmt.Sprintf(". To have cleanup delete ignored files such as build output without asking, list their paths from the repository root under cleanup_ignore in %s: run `%s config set cleanup_ignore <path>,<folder>/` in %s (it writes the whole list; edit a multi-line list by hand). An agent asks the user before adding a path",
		filepath.Join(root, RepoConfigFile), CLIName, root)
}

func nameSome(names []string) string {
	const most = 5
	if len(names) <= most {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
}

// activeElsewhere names a session other than self that was active in dir within
// cleanupActiveWindow, or "".
func activeElsewhere(root, dir, self string, now time.Time) string {
	state := StateDir(root)
	st := readSyncStateRO(state)
	recent := map[string]bool{}
	for id, s := range st.Sessions {
		if id == self {
			continue
		}
		seen := s.LastSeen
		// A debounced heartbeat leaves only its marker's time.
		if fi, err := os.Stat(markerPath(state, id)); err == nil && fi.ModTime().After(seen) {
			seen = fi.ModTime()
		}
		if now.Sub(seen) >= cleanupActiveWindow {
			continue
		}
		recent[id] = true
		if pathWithin(s.Worktree, dir) || pathWithin(s.Root, dir) {
			return id
		}
	}
	// A session that runs elsewhere may still have claimed from this worktree.
	for _, c := range st.Claims {
		if recent[c.Session] && (pathWithin(c.Worktree, dir) || pathWithin(c.Root, dir)) {
			return c.Session
		}
	}
	events, _ := readEvents(state)
	for _, e := range events {
		if recent[e.Session] && now.Sub(e.At) < cleanupActiveWindow && (e.Kind == EventClaim || e.Kind == EventRelease) &&
			(pathWithin(e.Worktree, dir) || pathWithin(e.Root, dir)) {
			return e.Session
		}
	}
	return ""
}

// RunCleanup does the steps of a plan that was not refused, printing one line
// for each. It may be run again after a failure: a step that is done says so.
func RunCleanup(p *CleanupPlan, stdout io.Writer) error {
	if p.Refused() {
		return fmt.Errorf("change cleanup %s: refused", p.Slug)
	}
	var failed []string
	say := func(step, format string, args ...any) {
		fmt.Fprintf(stdout, "%s: %s\n", step, fmt.Sprintf(format, args...))
	}
	fail := func(step, format string, args ...any) {
		say(step, "failed: "+format, args...)
		failed = append(failed, step)
	}

	// The plan may be old: nothing is written when it no longer holds.
	if p.worktree != "" {
		if _, err := p.checkWorktree(); err != nil {
			fail("worktree", "%v", err)
			say("branch", "kept: the worktree was not removed")
			return fmt.Errorf("change cleanup %s: failed: %s", p.Slug, strings.Join(failed, ", "))
		}
	}
	if p.sha != "" && p.keep == "" {
		if err := symbolicRef(p.main, p.Branch); err != nil {
			fail("branch", "%v", err)
			return fmt.Errorf("change cleanup %s: failed: %s", p.Slug, strings.Join(failed, ", "))
		}
		if out, err := gitOut(p.main, "rev-parse", "--verify", "--quiet", "refs/heads/"+p.Branch+"^{commit}"); err == nil && strings.TrimSpace(out) != p.sha {
			fail("branch", "%s moved since it was checked", p.Branch)
			return fmt.Errorf("change cleanup %s: failed: %s", p.Slug, strings.Join(failed, ", "))
		}
	}

	man, err := ParseChangeMarkdown(p.manifest, archiveDirName+"/"+p.Slug)
	var issues []string
	if err != nil {
		fail("card", "%v", err)
	} else {
		issues = man.Issues
	}
	var t *Tracker
	if len(issues) > 0 {
		if t, err = OpenTracker(p.main); err != nil {
			fail("card", "%v", err)
		} else {
			p.land(t, issues, say, fail)
		}
	} else if man != nil {
		say("card", "none linked")
	}

	p.releaseClaims(t, issues, say, fail)

	removed := true
	if p.worktree != "" {
		note, err := p.removeWorktree(say)
		var left leftFolder
		switch {
		case errors.As(err, &left):
			// git no longer lists the worktree, so the branch can go.
			fail("worktree", "%v", err)
		case err != nil:
			fail("worktree", "%v", err)
			removed = false
		default:
			say("worktree", "removed %s%s", p.worktree, note)
		}
	} else if p.left != "" {
		if err := removeStateFolder(p.left); err != nil {
			fail("worktree", "%v", err)
		} else {
			say("worktree", "removed %s", p.left)
		}
	} else if p.keep == "" {
		say("worktree", "already done: %s has none", p.Branch)
	}

	switch {
	case p.sha == "":
		say("branch", "already done: there is no %s", p.Branch)
	case p.keep != "":
		say("branch", "kept: %s", p.keep)
	case !removed:
		say("branch", "kept: the worktree was not removed")
	default:
		if err := p.deleteBranch(); err != nil {
			fail("branch", "%v", err)
		} else {
			say("branch", "deleted %s, which was at %s (restore: git branch %s %s)", p.Branch, p.sha, p.Branch, p.sha)
			if err := p.dropBranchConfig(); err != nil {
				fail("branch", "%v", err)
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("change cleanup %s: failed: %s", p.Slug, strings.Join(slices.Compact(failed), ", "))
	}
	return nil
}

type cleanupSay func(step, format string, args ...any)

// land moves the cards the archived manifest links to their final status, from
// the main checkout so that a write that cannot be sent now is sent later.
func (p *CleanupPlan) land(t *Tracker, issues []string, say, fail cleanupSay) {
	others, err := linkedElsewhere(p.main, t, p.Slug)
	if err != nil {
		fail("card", "%v", err)
		return
	}
	landed := 0
	seen := map[string]bool{}
	for _, issue := range issues {
		r, err := t.ResolveRef(issue)
		if err != nil {
			fail("card", "%s: %v", issue, err)
			continue
		}
		ref := t.Ref(r.Backend, r.Scope, r.ID)
		if seen[ref] {
			continue
		}
		seen[ref] = true
		if by := others[ref]; by != "" {
			say("card", "%s left: another active change links it (%s)", ref, by)
			continue
		}
		status := func() (string, bool) {
			impl, err := t.For(r.Backend, r.Scope)
			if err != nil {
				return "", false
			}
			is, err := impl.GetIssue(r.ID)
			if err != nil {
				return "", false
			}
			c := is.Status.Category
			return is.Status.Name, c == CategoryCompleted || c == CategoryCanceled
		}
		if name, closed := status(); closed {
			say("card", "%s already done (%s)", ref, name)
			landed++
			continue
		}
		e, err := landEntry(p.main, t, p.Slug, ref, r)
		if err != nil {
			fail("card", "%s: %v", ref, err)
			continue
		}
		queued := func() (OutboxEntry, bool) {
			list, _ := ListOutbox(p.main)
			i := slices.IndexFunc(list, func(o OutboxEntry) bool { return o.Key == e.Key })
			if i < 0 {
				return OutboxEntry{}, false
			}
			return list[i], true
		}
		// An earlier write that was refused would keep this one out.
		if old, ok := queued(); ok && old.Failed {
			if err := DropOutboxEntry(p.main, old.Seq); err != nil {
				fail("card", "%s: %v", ref, err)
				continue
			}
		}
		if _, err := appendOutbox(p.main, []OutboxEntry{e}); err != nil {
			fail("card", "%s: %v", ref, err)
			continue
		}
		rep := DrainOutbox(p.main, t)
		for _, w := range rep.Warnings {
			say("card", "warning: %s", w)
		}
		switch left, ok := queued(); {
		case ok && left.Failed:
			fail("card", "%s: %s (see %s tracker outbox)", ref, left.LastError, CLIName)
		case ok:
			say("card", "%s queued under %s; a later %s tracker command sends it", ref, p.main, CLIName)
			landed++
		default:
			if name, closed := status(); closed {
				say("card", "%s landed (%s)", ref, name)
				landed++
			} else {
				fail("card", "%s was not moved", ref)
			}
		}
	}
	if landed == 0 {
		fail("card", "no card was landed")
	}
}

// linkedElsewhere maps each card that an active change other than slug links,
// in any worktree of the project, to that change and its root. A manifest that
// cannot be read is an error: the card may be its too.
func linkedElsewhere(main string, t *Tracker, slug string) (map[string]string, error) {
	roots, err := projectWorktreeRoots(main)
	if err != nil {
		return nil, err
	}
	others := map[string]string{}
	for _, root := range roots {
		slugs, err := ListChanges(root)
		if err != nil {
			return nil, err
		}
		for _, other := range slugs {
			if other == slug {
				continue
			}
			man, err := ParseChangeFile(root, other)
			if err != nil {
				return nil, fmt.Errorf("the cards of change %s cannot be read: %w", other, err)
			}
			for _, r := range man.Issues {
				by := "change " + other + " in " + root
				others[t.canonicalRef(r)] = by
				others[t.canonicalMoved(r)] = by
			}
		}
	}
	return others, nil
}

// releaseClaims drops the claims on the change's tasks and issues, leaving
// those another live session holds.
func (p *CleanupPlan) releaseClaims(t *Tracker, issues []string, say, fail cleanupSay) {
	moved := func(key string) string {
		if t == nil || !isIssueKey(key) {
			return key
		}
		return t.canonicalMoved(key)
	}
	want := map[string]bool{}
	for _, issue := range issues {
		want[moved(strings.TrimSpace(issue))] = true
	}
	scope := syncScope(p.main)
	// A lookup may call the tracker plugin, so it is not made under the lock.
	now := map[string]string{}
	for _, c := range readSyncStateRO(StateDir(p.main)).Claims {
		now[c.Key] = moved(c.Key)
	}
	released := 0
	var held []string
	err := withSync(p.main, time.Now(), syncLockWait, false, func(tx *syncTx) error {
		for full, c := range tx.state.Claims {
			if !strings.HasPrefix(full, scope+"|") || !strings.HasPrefix(c.Key, p.Slug+"/") && !want[c.Key] && !want[now[c.Key]] {
				continue
			}
			if c.Session != p.who.ID && tx.live(c.Session) {
				held = append(held, c.Key+" (session "+c.Session+")")
				continue
			}
			delete(tx.state.Claims, full)
			tx.emit(SyncEvent{Session: c.Session, Kind: EventRelease, Root: c.Root, Key: c.Key, Worktree: c.Worktree, Branch: c.Branch})
			released++
		}
		return nil
	})
	if err != nil && !errors.Is(err, errSyncDisabled) {
		fail("claims", "%v", err)
		return
	}
	if len(held) > 0 {
		slices.Sort(held)
		say("claims", "left to another live session: %s", strings.Join(held, ", "))
	}
	if released > 0 {
		say("claims", "released %d", released)
	} else if len(held) == 0 {
		say("claims", "already done: none held")
	}
}

// checkWorktree repeats the checks of the worktree that may no longer hold
// since the plan was made, and reports whether git still lists it.
func (p *CleanupPlan) checkWorktree() (bool, error) {
	list, err := listWorktrees(p.main)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(list, func(w worktree) bool { return w.Path == p.worktree })
	if i < 0 {
		return false, nil
	}
	w := list[i]
	if w.Branch != p.Branch || w.Head != p.sha {
		return false, fmt.Errorf("%s changed since it was checked", p.worktree)
	}
	if w.Locked {
		return false, fmt.Errorf("%s is locked", p.worktree)
	}
	if _, err := os.Stat(p.worktree); err != nil {
		return false, errors.New(missingFolder(p.worktree, err))
	}
	lost, ignored, err := worktreeLosses(p.root, p.worktree)
	if err != nil {
		return false, err
	}
	if len(lost) > 0 {
		return false, fmt.Errorf("%s %s", p.worktree, lostWork(p.root, lost, ignored))
	}
	if id := activeElsewhere(p.main, p.worktree, p.who.ID, time.Now()); id != "" {
		return false, fmt.Errorf("session %s is active in %s", id, p.worktree)
	}
	if p.orca != "" {
		if err := p.checkOrcaAgents(); err != nil {
			return false, err
		}
	}
	return true, nil
}

// orcaListing returns the Orca CLI when Orca lists dir as a worktree it can
// remove, else why git removes it. It never opens Orca.
func orcaListing(dir string) (string, error) {
	cli, _ := findOrcaCLI()
	if cli == "" {
		return "", errors.New("the Orca CLI is not found")
	}
	raw, err := runOrca(cli, orcaCallTimeout, "worktree", "show", "--worktree", "path:"+dir)
	if err != nil {
		return "", err
	}
	var shown struct {
		Worktree *struct {
			Path           string `json:"path"`
			IsMainWorktree bool   `json:"isMainWorktree"`
		} `json:"worktree"`
	}
	if err := json.Unmarshal(raw, &shown); err != nil || shown.Worktree == nil || shown.Worktree.Path == "" {
		return "", fmt.Errorf("orca worktree show: unreadable answer: %s", raw)
	}
	if shown.Worktree.IsMainWorktree {
		return "", errors.New("Orca lists it as the main worktree")
	}
	return cli, nil
}

// checkOrcaAgents refuses an agent at work in the worktree, and a list that
// cannot be read. An agent whose checkout cannot be read is not this one's.
func (p *CleanupPlan) checkOrcaAgents() error {
	busy, err := orcaBusyAgent(p.orca)
	if err != nil {
		return err
	}
	dir := canonicalRoot(p.worktree)
	for _, a := range busy {
		if a.path == dir {
			return fmt.Errorf("an agent is %s in %s (%s)", a.state, p.worktree, a.title)
		}
	}
	return nil
}

// orcaReason is err on one short line: Orca's error code in place of its whole
// error object, which lists every selector form it takes.
func orcaReason(err error) string {
	why := err.Error()
	if head, object, ok := strings.Cut(why, ": {"); ok {
		var said struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Error   struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte("{"+object), &said) == nil {
			for _, s := range []string{said.Code, said.Error.Code, said.Message} {
				if s != "" {
					why = head + ": " + s
					break
				}
			}
		}
	}
	return truncateRunes(strings.Join(strings.Fields(why), " "), 200)
}

// leftover is the folder an earlier run asked Orca to remove, when it is still
// there and git no longer lists it as a worktree.
func (p *CleanupPlan) leftover() string {
	out, err := gitOut(p.main, "config", "--local", "--get", "branch."+p.Branch+leftoverKey)
	dir := strings.TrimSpace(out)
	if err != nil || !filepath.IsAbs(dir) {
		return ""
	}
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	list, err := listWorktrees(p.main)
	if err != nil || slices.ContainsFunc(list, func(w worktree) bool { return w.Path == dir }) {
		return ""
	}
	return dir
}

// leftFolder says that the worktree is gone from git but its folder stays.
type leftFolder struct{ error }

// missingFolder says why a listed worktree whose folder cannot be read is not
// removed: it may have moved, or its disk may not be mounted.
func missingFolder(path string, err error) string {
	return fmt.Sprintf("the folder of worktree %s cannot be read (%v): bring it back, run git worktree repair from where it moved to, or git worktree prune if it is deleted for good", path, err)
}

// removeWorktree checks the worktree again, because git deletes ignored files
// without asking, and removes it without force, through Orca when it lists it.
// note is what the result line adds.
func (p *CleanupPlan) removeWorktree(say cleanupSay) (note string, err error) {
	listed, err := p.checkWorktree()
	switch {
	case err != nil:
		return "", err
	case p.orca != "" && !listed:
		return "", p.removeLeftFolder()
	case p.orca != "":
		return p.removeThroughOrca(say)
	case !listed:
		return "", nil
	}
	return "", p.removeThroughGit()
}

// removeThroughOrca asks Orca to remove the worktree and run its archive hook.
// After an error git is not asked to remove it: the hook may have run.
func (p *CleanupPlan) removeThroughOrca(say cleanupSay) (string, error) {
	if p.sha != "" {
		if out, err := gitRun(p.main, "config", "--local", "branch."+p.Branch+leftoverKey, p.worktree); err != nil {
			return "", fmt.Errorf("git config: %s", out)
		}
	}
	raw, err := runOrca(p.orca, orcaRemoveTimeout, "worktree", "rm", "--worktree", "path:"+p.worktree, "--run-hooks")
	if err == nil {
		var answer struct {
			Removed bool `json:"removed"`
		}
		if json.Unmarshal(raw, &answer) != nil || !answer.Removed {
			err = fmt.Errorf("orca worktree rm: unreadable answer: %s", raw)
		}
	}
	if err == nil {
		return " (Orca, hooks run)", removeStateFolder(p.worktree)
	}
	list, lerr := listWorktrees(p.main)
	if lerr != nil || slices.ContainsFunc(list, func(w worktree) bool { return w.Path == p.worktree }) {
		return "", err
	}
	say("worktree", "warning: %v", err)
	return "", p.removeLeftFolder()
}

// removeLeftFolder removes what is left of a worktree git no longer lists.
func (p *CleanupPlan) removeLeftFolder() error {
	if err := removeStateFolder(p.worktree); err != nil {
		return leftFolder{err}
	}
	return nil
}

func (p *CleanupPlan) removeThroughGit() error {
	out, err := gitRun(p.main, "worktree", "remove", p.worktree)
	if err == nil {
		return removeStateFolder(p.worktree)
	}
	// A removal that failed partway has already dropped the registration, so
	// this is the only run that can still name the folder.
	list, lerr := listWorktrees(p.main)
	if lerr != nil || slices.ContainsFunc(list, func(w worktree) bool { return w.Path == p.worktree }) {
		return fmt.Errorf("git worktree remove: %s", out)
	}
	if left := removeStateFolder(p.worktree); left != nil {
		return fmt.Errorf("git worktree remove: %s; %w", out, left)
	}
	return nil
}

// removeStateFolder removes dir when all it holds is qrtx state, which a hook
// or the daemon may write while git removes the worktree.
func removeStateFolder(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || !stateDirName(e.Name()) {
			return fmt.Errorf("the folder %s is left: it holds %s", dir, e.Name())
		}
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(dir)
}

// deleteBranch deletes the branch only at the commit that was checked. git
// update-ref, unlike git branch -d, does not mind a checkout, so that is
// looked for first.
func (p *CleanupPlan) deleteBranch() error {
	list, err := listWorktrees(p.main)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(list, func(w worktree) bool { return w.Branch == p.Branch }); i >= 0 {
		return fmt.Errorf("%s is checked out in %s", p.Branch, list[i].Path)
	}
	if at := busyWith(list, p.Branch); at != "" {
		return fmt.Errorf("worktree %s is rebasing or bisecting %s", at, p.Branch)
	}
	if err := symbolicRef(p.main, p.Branch); err != nil {
		return err
	}
	if out, err := gitRun(p.main, "update-ref", "--no-deref", "-d", "refs/heads/"+p.Branch, p.sha); err != nil {
		return fmt.Errorf("git update-ref: %s", out)
	}
	return nil
}

// symbolicRef refuses a branch that only points at another, which deleting
// would follow, or one that cannot be told apart from that.
func symbolicRef(root, branch string) error {
	out, err := gitOut(root, "symbolic-ref", "--quiet", "refs/heads/"+branch)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return fmt.Errorf("%s is a symbolic ref to %s", branch, strings.TrimSpace(out))
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return nil
	}
	return fmt.Errorf("git symbolic-ref %s: %w", branch, err)
}

// dropBranchConfig removes the settings of a deleted branch, when it has any.
func (p *CleanupPlan) dropBranchConfig() error {
	out, err := gitOut(p.main, "config", "--local", "--null", "--name-only", "--list")
	if err != nil {
		return fmt.Errorf("git config --list: %w", err)
	}
	section := "branch." + p.Branch
	if !slices.ContainsFunc(strings.Split(out, "\x00"), func(key string) bool {
		i := strings.LastIndexByte(key, '.')
		return i >= 0 && key[:i] == section
	}) {
		return nil
	}
	if out, err := gitRun(p.main, "config", "--local", "--remove-section", section); err != nil {
		return fmt.Errorf("git config --remove-section %s: %s", section, out)
	}
	return nil
}
