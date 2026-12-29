package qrtx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// finish-before-close: a change is finished once origin's default branch holds
// its archive (Rule 2 puts the archive in the PR, so this survives a squash
// merge and a deleted branch).

// ChangeMerged returns nil only when origin's default branch holds the newest
// archive of slug in this checkout, with the same manifest. Otherwise the error
// is one line that says what is pending, or why that cannot be told.
func ChangeMerged(root, slug string) error {
	_, err := checkMerged(root, slug, false)
	return err
}

// archivePin is what a wait records when it starts, so that it needs nothing
// of the checkout it was started from: that one may switch branch or be removed
// once the archive is pushed.
type archivePin struct {
	Slug   string `json:"slug"`
	Folder string `json:"folder"`
	Blob   string `json:"blob"`
	// Project is the project's path inside the repository, "." at its top.
	Project string `json:"project"`
	// Main is the main checkout, or the git directory of a bare repository.
	Main string `json:"main"`
}

// held is the manifest that origin's default branch, as last fetched into the
// main checkout, has in the pinned folder, or "" when it has none. The change
// is merged when it is the pinned one.
func (p archivePin) held() string {
	ref := originDefaultRef(p.Main)
	if ref == "" {
		return ""
	}
	out, err := gitOut(p.Main, "rev-parse", "--verify", "--quiet", ref+":"+path.Join(p.Project, archivedManifest(p.Folder)))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// fetch updates origin's default branch from the main checkout.
func (p archivePin) fetch() error {
	// The null device holds no daemon stop file, which would cancel the fetch.
	return fetchDefaultBranch(p.Main, os.DevNull, originDefaultRef(p.Main))
}

func pinArchive(root, slug, folder, blob string) (*archivePin, error) {
	list, err := listWorktrees(root)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("git names no worktree here")
	}
	main, ok := checkoutOf(list[0].Path)
	if !ok {
		main = list[0].Path
	}
	project, err := filepath.Rel(canonicalRoot(gitToplevel(root)), root)
	if err != nil {
		return nil, err
	}
	return &archivePin{Slug: slug, Folder: folder, Blob: blob, Project: filepath.ToSlash(project), Main: canonicalRoot(main)}, nil
}

// checkMerged is ChangeMerged. With wait it words the pending step for
// `close-self --wait`, and returns a pin, with its error, when the archive is
// pushed and the merge is all that is missing: only then can a wait succeed.
func checkMerged(root, slug string, wait bool) (*archivePin, error) {
	if !ValidChangeSlug(slug) || slug == archiveDirName {
		return nil, fmt.Errorf("invalid change slug %q", slug)
	}
	root = canonicalRoot(root)
	again := ""
	if wait {
		again = fmt.Sprintf(", then run `%s orca close-self --change %s --wait` again", CLIName, slug)
	}
	switch _, err := os.Stat(changeFilePath(root, slug)); {
	case err == nil:
		return nil, fmt.Errorf("%s is not archived: run /sdd-archive %s%s", slug, slug, again)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, unchecked(err)
	}
	folder, err := newestArchive(root, slug)
	if err != nil {
		return nil, unchecked(err)
	}
	if folder == "" {
		return nil, fmt.Errorf("this checkout holds no change %s: switch to its branch or update this one", slug)
	}

	// The null device holds no daemon stop file, which would cancel the fetch.
	fetchErr := fetchDefaultBranch(root, os.DevNull, originDefaultRef(root))
	// A wait retries a failed fetch, so it goes on to tell what is pushed.
	if fetchErr != nil && !wait {
		return nil, unchecked(fetchErr)
	}
	ref := originDefaultRef(root)
	if ref == "" && fetchErr == nil {
		return nil, unchecked(errors.New("origin has no default branch here"))
	}
	blobs, err := blobsOf(root, []string{filepath.Join(root, filepath.FromSlash(archivedManifest(folder)))})
	if err != nil {
		return nil, unchecked(err)
	}
	if fetchErr == nil {
		archives, merged, err := refArchives(root, ref)
		if err != nil {
			return nil, unchecked(err)
		}
		if slices.Contains(archives[slug], folder) && merged[folder] == blobs[0] {
			return nil, nil
		}
	}

	def := strings.TrimPrefix(ref, originRefs)
	holds := func(rev string) bool {
		out, err := gitOut(root, "rev-parse", "--verify", "--quiet", rev+":./"+archivedManifest(folder))
		return err == nil && strings.TrimSpace(out) == blobs[0]
	}
	pending := func(step, waitStep string) error {
		switch {
		case !wait:
			return fmt.Errorf("%s is not merged into origin/%s: %s, after the merge run `%s orca close-self --change %s` again, then `%s change cleanup %s` from the main checkout", slug, def, step, CLIName, slug, CLIName, slug)
		// Nobody can say "not merged" after a failed fetch.
		case fetchErr != nil:
			return fmt.Errorf("%w: %s%s", unchecked(fetchErr), waitStep, again)
		}
		return fmt.Errorf("%s is not merged into origin/%s: %s%s", slug, def, waitStep, again)
	}
	if !holds("HEAD") {
		return nil, pending("commit the archive, push, open the PR and merge it", "commit the archive and push it")
	}
	// The tracking ref of this branch, not @{upstream}: a branch cut from the
	// default branch may track that one.
	branch, _ := gitOut(root, "symbolic-ref", "--quiet", "--short", "HEAD")
	if branch = strings.TrimSpace(branch); branch == "" || !holds(originRefs+branch) {
		return nil, pending("push the branch, open the PR and merge it", "push the branch")
	}
	err = pending("open the PR if there is none, or merge it", "open the PR if there is none, or merge it")
	if !wait {
		return nil, err
	}
	pin, perr := pinArchive(root, slug, folder, blobs[0])
	if perr != nil {
		return nil, unchecked(perr)
	}
	return pin, err
}

// unchecked is the answer when the merge cannot be told, on one line.
func unchecked(err error) error {
	return fmt.Errorf("the merge could not be checked: %s", strings.Join(strings.Fields(err.Error()), " "))
}

// newestArchive is the last dated archive folder of slug here that holds a
// manifest, or "".
func newestArchive(root, slug string) (string, error) {
	ents, err := os.ReadDir(filepath.Join(changesRoot(root), archiveDirName))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// ReadDir sorts by name, and the names start with the date.
	newest := ""
	for _, e := range ents {
		if s, ok := archiveFolderSlug(e.Name()); !ok || s != slug {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(archivedManifest(e.Name())))); err == nil {
			newest = e.Name()
		}
	}
	return newest, nil
}
