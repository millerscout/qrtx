package qrtx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Auto-land: the sync daemon moves a card that waits in review to Done once
// every change it links is archived on origin's default branch.

// autoLandFile records, in the shared state directory, when each project was
// last checked and which cards were closed. It is not part of state.json: an
// older qrtx rewrites that file and would drop the record.
const autoLandFile = "autoland.json"

// autoLandFetchTimeout bounds the fetch of the default branch.
var autoLandFetchTimeout = time.Minute

func init() {
	// Off the root work: a fetch that hangs must not hold up the outbox.
	daemonSlowWork = append(daemonSlowWork, autoLandRoot)
}

func autoLandRoot(root string, logw io.Writer) {
	if err := autoLand(root, logw); err != nil {
		fmt.Fprintf(logw, "auto-land %s: %v\n", root, err)
	}
}

type autoLandState struct {
	// Run is the last attempt, keyed by syncScope(root).
	Run map[string]time.Time `json:"run"`
	// Closed is keyed by scope, card and the archive folders it was closed for.
	Closed map[string]time.Time `json:"closed"`
}

func readAutoLandState(dir string) (autoLandState, error) {
	var st autoLandState
	raw, err := os.ReadFile(filepath.Join(dir, autoLandFile))
	if err == nil {
		err = json.Unmarshal(raw, &st)
	} else if os.IsNotExist(err) {
		err = nil
	}
	if st.Run == nil {
		st.Run = map[string]time.Time{}
	}
	if st.Closed == nil {
		st.Closed = map[string]time.Time{}
	}
	return st, err
}

func writeAutoLandState(dir string, st autoLandState) error {
	out, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, autoLandFile)
	if err := os.WriteFile(path+".tmp", out, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// claimAutoLandRun stamps an attempt and reports whether one is due. The stamp
// is taken before any network work, so worktrees of one project never run the
// same pass twice and a failure waits for the next interval.
func claimAutoLandRun(root, dir, scope string, interval time.Duration) (due bool, err error) {
	err = withStateLock(root, syncLockName, func() error {
		st, err := readAutoLandState(dir)
		if err != nil {
			return err
		}
		now := time.Now()
		if last := st.Run[scope]; !last.IsZero() && now.Sub(last) < interval {
			return nil
		}
		st.Run[scope], due = now, true
		return writeAutoLandState(dir, st)
	})
	return due, err
}

// autoLand is one pass over root's project. It fetches and calls the tracker
// outside the sync lock.
func autoLand(root string, logw io.Writer) error {
	// RunDaemon itself does not ask: only the start of a daemon does.
	if daemonDisabled() {
		return nil
	}
	s, cfg, err := loadTrackerSettings(root)
	if err != nil {
		return err
	}
	if s.ReviewStatus == "" || !s.AutoLand || (s.Backend == fileBackendName && hostTracker == nil) {
		return nil
	}
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		return err
	}
	scope := syncScope(root)
	if due, err := claimAutoLandRun(root, dir, scope, loadSyncSettings(root).Interval); err != nil || !due {
		return err
	}
	repo, ok := originRepo(root)
	if !ok {
		return nil
	}
	roots, err := projectWorktreeRoots(root)
	if err != nil {
		return err
	}
	// One worktree that says no turns it off for all of them.
	for _, r := range roots {
		c, err := LoadRepoConfig(r)
		if err != nil {
			return fmt.Errorf("%s: %w", r, err)
		}
		if v := c.Tracker.AutoLand; v != nil && !*v {
			return nil
		}
	}
	ref := originDefaultRef(root)
	stopped := func() bool {
		_, err := os.Stat(filepath.Join(dir, daemonStopFile))
		return err == nil
	}
	if err := fetchDefaultBranch(root, dir, ref); err != nil {
		fmt.Fprintf(logw, "auto-land %s: %v; using the last known origin\n", root, err)
	}
	if stopped() {
		return nil
	}
	if ref = originDefaultRef(root); ref == "" {
		return nil
	}
	archives, blobs, err := refArchives(root, ref)
	if err != nil || len(archives) == 0 {
		return err
	}

	t, err := OpenTracker(root)
	if err != nil {
		return err
	}
	// Boards may file their review column as not started (a Planka list, a
	// custom Kaneo column), so the status name decides.
	list, err := listWithoutPhases(t.IssueTracker, IssueFilter{Categories: []string{CategoryBacklog, CategoryUnstarted, CategoryStarted}})
	if err != nil {
		return err
	}
	inReview := func(is Issue) bool {
		c := is.Status.Category
		return sameStatus(is.Status.Name, t.ReviewStatus()) && c != CategoryCompleted && c != CategoryCanceled
	}
	list = slices.DeleteFunc(list, func(is Issue) bool { return !inReview(is) })
	if len(list) == 0 {
		return nil
	}
	// Without the place, a scoped ref in a manifest would not hold its card.
	if _, err := t.readScope(); err != nil {
		return err
	}
	holds, err := worktreeHolds(t, roots, archives, blobs)
	if err != nil {
		return err
	}
	match := autoLandMatch{repo: repo, archives: archives, holds: holds,
		// Elsewhere the project name is the folder's, which differs per worktree.
		byProject: scope != "repo:." || strings.TrimSpace(cfg.Project) != "",
	}
	for _, listed := range list {
		if stopped() {
			return nil
		}
		if _, _, ok := match.card(t, listed); !ok {
			continue
		}
		st, err := readAutoLandState(dir)
		if err != nil {
			return err
		}
		// Read again: the card may have moved or gained a link since the list.
		is, err := t.GetIssue(listed.ID)
		if err != nil {
			fmt.Fprintf(logw, "auto-land %s: %s: %v\n", root, listed.ID, err)
			continue
		}
		slugs, folders, ok := match.card(t, is)
		if !ok || !inReview(is) {
			continue
		}
		key := scope + "|" + formatRef(t.Backend, t.Scope(), is.ID) + "|" + strings.Join(folders, ",")
		if _, done := st.Closed[key]; done {
			continue
		}
		card, changes := t.Ref("", "", is.ID), strings.Join(slugs, ", ")
		got, err := t.TransitionIssue(is.ID, CategoryCompleted, t.Native(CategoryCompleted))
		if err != nil {
			fmt.Fprintf(logw, "auto-land %s: %s: %v\n", root, card, err)
			continue
		}
		if got.Status.Category != CategoryCompleted {
			fmt.Fprintf(logw, "auto-land %s: %s: the tracker left it in %q\n", root, card, got.Status.Name)
			continue
		}
		fmt.Fprintf(logw, "auto-land %s: closed %s (%s merged)\n", root, card, changes)
		err = withSync(root, time.Now(), 0, true, func(tx *syncTx) error {
			st, err := readAutoLandState(tx.dir)
			if err != nil {
				return err
			}
			st.Closed[key] = tx.now
			tx.emit(SyncEvent{Kind: EventAutoLand, Root: canonicalRoot(root), Key: card, Change: changes, Detail: is.Title})
			return writeAutoLandState(tx.dir, st)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// projectWorktreeRoots lists this project's root in every worktree that has
// it, root and the other live sessions' roots included: in a submodule or a
// --separate-git-dir checkout git lists the git directory in place of the main
// checkout. A failed listing is an error: without it the other worktrees could
// not hold a card or turn auto-land off.
func projectWorktreeRoots(root string) ([]string, error) {
	list, err := listWorktrees(root)
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	rel, err := filepath.Rel(gitToplevel(root), canonicalRoot(root))
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = "."
	}
	var out []string
	seen := map[string]bool{}
	add := func(r string) {
		if c := canonicalRoot(r); rootExists(c) && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	add(root)
	scope := syncScope(root)
	now := time.Now()
	for _, s := range readSyncStateRO(StateDir(root)).Sessions {
		if s.LeaseUntil.After(now) && rootExists(s.Root) && syncScope(s.Root) == scope {
			add(s.Root)
		}
	}
	for _, wt := range list {
		if top, ok := checkoutOf(wt.Path); ok {
			add(filepath.Join(top, rel))
		}
	}
	return out, nil
}

// checkoutOf is the working tree a `git worktree list` entry stands for. An
// entry that is a git directory stands for its core.worktree (a submodule),
// or for nothing that can be found.
func checkoutOf(path string) (string, bool) {
	if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
		return path, true
	}
	if _, err := os.Stat(filepath.Join(path, "HEAD")); err != nil {
		return "", false
	}
	out, err := gitOut(path, "config", "--get", "core.worktree")
	top := strings.TrimSpace(out)
	if err != nil || top == "" {
		return "", false
	}
	if !filepath.IsAbs(top) {
		top = filepath.Join(path, top)
	}
	return top, true
}

const originRefs = "refs/remotes/origin/"

// originDefaultRef is origin's default branch as last fetched, or "". A local
// branch never counts: it may hold archives that were not pushed.
func originDefaultRef(root string) string {
	exists := func(ref string) bool {
		_, err := gitOut(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		return err == nil
	}
	if out, err := gitOut(root, "symbolic-ref", "--quiet", originRefs+"HEAD"); err == nil {
		if ref := strings.TrimSpace(out); strings.HasPrefix(ref, originRefs) && exists(ref) {
			return ref
		}
	}
	for _, name := range []string{"main", "master"} {
		if exists(originRefs + name) {
			return originRefs + name
		}
	}
	return ""
}

var urlUserRE = regexp.MustCompile(`://[^/@\s]+@`)

// fetchDefaultBranch updates ref from origin ("" fetches what origin is
// configured to). It never prompts, and a stop request ends it.
func fetchDefaultBranch(root, stateDir, ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), autoLandFetchTimeout)
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(filepath.Join(stateDir, daemonStopFile)); err == nil {
				cancel()
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	args := []string{"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "origin"}
	if branch, ok := strings.CutPrefix(ref, originRefs); ok {
		args = append(args, "+refs/heads/"+branch+":"+ref)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	// The variable beats core.sshCommand, so set it only when neither is.
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		if _, err := gitOut(root, "config", "--get", "core.sshCommand"); err != nil {
			cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
		}
	}
	// An ssh child can outlive git and hold the pipe open.
	cmd.WaitDelay = 2 * time.Second
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git fetch: %v %s", err, urlUserRE.ReplaceAllString(strings.TrimSpace(string(out)), "://"))
	}
	return nil
}

// archiveFolderSlug is the slug of an archive/<date>-<slug> folder name.
func archiveFolderSlug(name string) (string, bool) {
	if len(name) < len("2006-01-02-x") || name[10] != '-' {
		return "", false
	}
	if _, err := time.Parse("2006-01-02", name[:10]); err != nil {
		return "", false
	}
	return name[11:], true
}

// refArchives maps each slug archived on ref, under the project root, to its
// dated folder names, and each of those folders to the blob of its manifest.
func refArchives(root, ref string) (found map[string][]string, blobs map[string]string, err error) {
	prefix := changesDirName + "/" + archiveDirName + "/"
	out, err := gitOut(root, "ls-tree", "-r", "-z", ref, "--", prefix)
	if err != nil {
		return nil, nil, fmt.Errorf("git ls-tree %s: %w", ref, err)
	}
	found, blobs = map[string][]string{}, map[string]string{}
	for _, entry := range strings.Split(out, "\x00") {
		// <mode> <type> <object>\t<path>
		meta, p, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		folder, file, ok := strings.Cut(strings.TrimPrefix(p, prefix), "/")
		if !ok || file != changeFileName || len(fields) != 3 {
			continue
		}
		if slug, ok := archiveFolderSlug(folder); ok {
			found[slug] = append(found[slug], folder)
			blobs[folder] = fields[2]
		}
	}
	return found, blobs, nil
}

// blobsOf is the blob git would store for each file, line-ending conversion and
// filters applied. The files are under root.
func blobsOf(root string, files []string) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	// hash-object reads stdin paths, and their attributes, from the top level.
	top := gitToplevel(root)
	var in strings.Builder
	for _, f := range files {
		rel, err := filepath.Rel(canonicalRoot(top), canonicalRoot(f))
		if err != nil {
			return nil, err
		}
		in.WriteString(filepath.ToSlash(rel) + "\n")
	}
	cmd := exec.Command("git", "hash-object", "--stdin-paths")
	cmd.Dir = top
	cmd.Stdin = strings.NewReader(in.String())
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git hash-object in %s: %w", top, err)
	}
	blobs := strings.Fields(string(out))
	if len(blobs) != len(files) {
		return nil, fmt.Errorf("git hash-object in %s: %d answers for %d files", top, len(blobs), len(files))
	}
	return blobs, nil
}

// autoLandHolds is what the worktrees keep open: slugs with work that origin
// lacks, and the cards active changes link.
type autoLandHolds struct {
	slugs, refs map[string]bool
}

func worktreeHolds(t *Tracker, roots []string, archives map[string][]string, blobs map[string]string) (autoLandHolds, error) {
	h := autoLandHolds{slugs: map[string]bool{}, refs: map[string]bool{}}
	// An unreadable manifest may link any card, so it ends the pass.
	holdLinks := func(path string) error {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		man, err := ParseChangeMarkdown(string(raw), path)
		if err != nil {
			return err
		}
		for _, r := range man.Issues {
			h.refs[t.canonicalRef(r)] = true
			h.refs[t.canonicalMoved(r)] = true
		}
		return nil
	}
	for _, root := range roots {
		// hasMerged says this worktree holds an archive of slug that origin has.
		hasMerged := map[string]bool{}
		base := filepath.Join(changesRoot(root), archiveDirName)
		ents, err := os.ReadDir(base)
		if err != nil && !os.IsNotExist(err) {
			return h, err
		}
		// An archive origin lacks is unmerged work: its slug and its cards.
		unmerged := func(slug, path string) error {
			h.slugs[slug] = true
			return holdLinks(path)
		}
		// The same folder name may hold other text: a slug reused that day.
		var same, sameSlugs, sameFolders []string
		for _, ent := range ents {
			slug, ok := archiveFolderSlug(ent.Name())
			if !ok {
				continue
			}
			path := filepath.Join(base, ent.Name(), changeFileName)
			if _, err := os.Stat(path); err != nil {
				continue
			}
			if !slices.Contains(archives[slug], ent.Name()) {
				if err := unmerged(slug, path); err != nil {
					return h, err
				}
				continue
			}
			hasMerged[slug] = true
			same, sameSlugs, sameFolders = append(same, path), append(sameSlugs, slug), append(sameFolders, ent.Name())
		}
		have, err := blobsOf(root, same)
		if err != nil {
			return h, err
		}
		for i, blob := range have {
			if blob != blobs[sameFolders[i]] {
				if err := unmerged(sameSlugs[i], same[i]); err != nil {
					return h, err
				}
			}
		}
		active, err := ListChanges(root)
		if err != nil {
			return h, err
		}
		for _, slug := range active {
			merged := len(archives[slug]) > 0
			// The same slug again, next to its merged archive: new work.
			if hasMerged[slug] {
				h.slugs[slug] = true
			}
			// A checkout that has not pulled the archive still holds the change.
			if merged && !hasMerged[slug] {
				continue
			}
			if err := holdLinks(changeFilePath(root, slug)); err != nil {
				return h, err
			}
		}
	}
	return h, nil
}

type autoLandMatch struct {
	repo      string
	byProject bool
	archives  map[string][]string
	holds     autoLandHolds
}

// card reports whether every change is links is merged here, with the slugs
// and the archive folders that show it. Refs with a role are not change links.
func (m autoLandMatch) card(t *Tracker, is Issue) (slugs, folders []string, ok bool) {
	if m.holds.refs[t.Ref("", "", is.ID)] {
		return nil, nil, false
	}
	for _, l := range is.Refs {
		if l.Role != "" {
			continue
		}
		if l.Repo != m.repo || (m.byProject && l.Project != t.Project()) || m.holds.slugs[l.Change] || len(m.archives[l.Change]) == 0 {
			return nil, nil, false
		}
		slugs = append(slugs, l.Change)
		folders = append(folders, m.archives[l.Change]...)
	}
	slices.Sort(slugs)
	slices.Sort(folders)
	return slices.Compact(slugs), slices.Compact(folders), len(slugs) > 0
}
