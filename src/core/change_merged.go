package qrtx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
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
	if !ValidChangeSlug(slug) || slug == archiveDirName {
		return fmt.Errorf("invalid change slug %q", slug)
	}
	root = canonicalRoot(root)
	switch _, err := os.Stat(changeFilePath(root, slug)); {
	case err == nil:
		return fmt.Errorf("%s is not archived: run /sdd-archive %s", slug, slug)
	case !errors.Is(err, fs.ErrNotExist):
		return unchecked(err)
	}
	folder, err := newestArchive(root, slug)
	if err != nil {
		return unchecked(err)
	}
	if folder == "" {
		return fmt.Errorf("this checkout holds no change %s: switch to its branch or update this one", slug)
	}

	ref := originDefaultRef(root)
	// The null device holds no daemon stop file, which would cancel the fetch.
	if err := fetchDefaultBranch(root, os.DevNull, ref); err != nil {
		return unchecked(err)
	}
	if ref = originDefaultRef(root); ref == "" {
		return unchecked(errors.New("origin has no default branch here"))
	}
	blobs, err := blobsOf(root, []string{filepath.Join(root, filepath.FromSlash(archivedManifest(folder)))})
	if err != nil {
		return unchecked(err)
	}
	archives, merged, err := refArchives(root, ref)
	if err != nil {
		return unchecked(err)
	}
	if slices.Contains(archives[slug], folder) && merged[folder] == blobs[0] {
		return nil
	}

	def := strings.TrimPrefix(ref, originRefs)
	holds := func(rev string) bool {
		out, err := gitOut(root, "rev-parse", "--verify", "--quiet", rev+":./"+archivedManifest(folder))
		return err == nil && strings.TrimSpace(out) == blobs[0]
	}
	pending := func(step string) error {
		return fmt.Errorf("%s is not merged into origin/%s: %s, after the merge run `%s orca close-self --change %s` again, then `%s change cleanup %s` from the main checkout", slug, def, step, CLIName, slug, CLIName, slug)
	}
	if !holds("HEAD") {
		return pending("commit the archive, push, open the PR and merge it")
	}
	// The tracking ref of this branch, not @{upstream}: a branch cut from the
	// default branch may track that one.
	branch, _ := gitOut(root, "symbolic-ref", "--quiet", "--short", "HEAD")
	if branch = strings.TrimSpace(branch); branch == "" || !holds(originRefs+branch) {
		return pending("push the branch, open the PR and merge it")
	}
	return pending("open the PR if there is none, or merge it")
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
